package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func noticePins(tag string, components ...string) string {
	var b strings.Builder
	for _, c := range components {
		b.WriteString(c + "-" + runtime.GOOS + "-" + runtime.GOARCH + " " + tag + " " + strings.Repeat("a", 64) + "\n")
	}
	return b.String()
}

// noticeRepo is a checkout that has fetched a main pinning tag; its own branch pins nothing.
func noticeRepo(t *testing.T, pins string) *gittest.Fixture {
	t.Helper()
	f := gittest.NewFixture(t)
	for _, args := range [][]string{{"switch", "-q", "-c", "fetched"}, nil,
		{"update-ref", "refs/remotes/origin/main", "fetched"}, {"switch", "-q", "main"}} {
		if args == nil {
			f.CommitFile(t, deskkit.AssayVersionsFile, pins, "pin")
			continue
		}
		if _, err := f.Git(args...); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func fakeNotice(t *testing.T, installed string) (said *[]string, fail *error) {
	t.Helper()
	said, fail = new([]string), new(error)
	oldInstalled, oldShow := installedRelease, showNotice
	t.Cleanup(func() { installedRelease, showNotice = oldInstalled, oldShow })
	installedRelease = func(context.Context) (string, error) { return installed, nil }
	showNotice = func(_ context.Context, title, text string) error {
		*said = append(*said, title+"\n"+text)
		return *fail
	}
	return said, fail
}

func TestInstallNoticeOncePerRelease(t *testing.T) {
	said, fail := fakeNotice(t, "v1.0.9")
	all := []string{"desk-tools", "statusgen", "qualgen"}
	// The first pin is in the spelling that `assay-install.sh pin` writes.
	f := noticeRepo(t, strings.Replace(noticePins("v1.0.10", all...), " ", ".tar.gz ", 1))
	root := t.TempDir()
	one, two := &Cell{Root: root, Repo: f.Dir}, &Cell{Root: root, Repo: f.Dir}

	*fail = errors.New("no notification centre")
	if err := one.installNotice(context.Background()); err == nil {
		t.Fatal("a notice nobody saw must be an error")
	}
	*fail = nil
	for _, c := range []*Cell{one, two, one} {
		_ = c.installNotice(context.Background())
	}
	if len(*said) != 2 { // the failed one, then exactly one
		t.Fatalf("said %d times: %q", len(*said), *said)
	}
	want := "sudo " + deskkit.DefaultDeskToolsBin + "/deskinstall --pinned " + deskkit.ShellQuote(f.Dir)
	if got := (*said)[1]; !strings.Contains(got, "v1.0.10") || !strings.HasSuffix(got, want) {
		t.Errorf("notice %q does not name the release and end with %q", got, want)
	}

	f.CommitFile(t, deskkit.AssayVersionsFile, noticePins("v1.0.11", all...), "next pin")
	if _, err := f.Git("update-ref", "refs/remotes/origin/main", "HEAD"); err != nil {
		t.Fatal(err)
	}
	_ = two.installNotice(context.Background())
	if len(*said) != 3 {
		t.Errorf("the next release was not announced: %q", *said)
	}
}

func TestInstallNoticeStaysQuiet(t *testing.T) {
	for name, c := range map[string]struct{ installed, pins string }{
		"installed is the pin":        {"v1.0.10", noticePins("v1.0.10", "desk-tools", "statusgen", "qualgen")},
		"installed is newer":          {"v1.0.11", noticePins("v1.0.10", "desk-tools", "statusgen", "qualgen")},
		"installed is unknown":        {"dev", noticePins("v1.0.10", "desk-tools", "statusgen", "qualgen")},
		"repository pins only a part": {"v1.0.9", noticePins("v1.0.10", "desk-tools", "statusgen")},
		"pins no desk tools":          {"v1.0.9", noticePins("v1.0.10", "statusgen", "qualgen")},
		"pins two releases":           {"v1.0.9", noticePins("v1.0.10", "desk-tools", "statusgen") + noticePins("v1.0.11", "qualgen")},
	} {
		t.Run(name, func(t *testing.T) {
			said, _ := fakeNotice(t, c.installed)
			_ = (&Cell{Root: t.TempDir(), Repo: noticeRepo(t, c.pins).Dir}).installNotice(context.Background())
			if len(*said) != 0 {
				t.Errorf("said %q", *said)
			}
		})
	}
}

// TestInstallNoticeFixture is a compiled subprocess: a desk supervisor on a machine whose install
// is behind the pin. Its notice is a file.
func TestInstallNoticeFixture(t *testing.T) {
	mode, dir := os.Getenv("CELL_NOTICE_FIXTURE"), os.Getenv("CELL_NOTICE_DIR")
	if mode == "" {
		return
	}
	if mode == "child" {
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}
	installNoticeOS = "darwin"
	installedRelease = func(context.Context) (string, error) { return "v1.0.9", nil }
	showNotice = func(_ context.Context, title, _ string) error {
		return os.WriteFile(filepath.Join(dir, "notice"), []byte(title), 0o600)
	}
	c := &Cell{Name: "fixture", Dir: dir, Root: dir, Repo: os.Getenv("CELL_NOTICE_REPO"), Config: filepath.Join(dir, "config"), Env: &Env{vals: map[string]string{}}}
	l, err := cellcadence.Acquire(c.cadenceDir("worker-desk"))
	if err != nil {
		os.Exit(91)
	}
	c.cadenceLease = l
	env := fixtureProcessEnv("CELL_NOTICE_FIXTURE=child", "ASSAY_SOURCE_REVISION=fixture-revision", "DESK_LOOP=worker-desk")
	argv := []string{os.Args[0], "-test.run=^TestInstallNoticeFixture$"}
	defer func() { os.Exit(0) }()
	if mode == "cadence" {
		c.Cadence = &cadenceOptions{Interval: time.Hour, Budget: 30 * time.Second}
		c.runCadencedHarness("worker-desk", "claude", argv, env, dir)
	}
	c.runInteractiveHarness("worker-desk", argv, env, dir)
}

func TestInstallNoticeWiring(t *testing.T) {
	for _, mode := range []string{"interactive", "cadence"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			must(t, os.MkdirAll(filepath.Join(dir, "run", "scratch"), 0o700))
			must(t, os.MkdirAll(filepath.Join(dir, "config"), 0o700))
			cmd := exec.Command(os.Args[0], "-test.run=^TestInstallNoticeFixture$")
			cmd.Env = fixtureProcessEnv("CELL_NOTICE_FIXTURE="+mode, "CELL_NOTICE_DIR="+dir,
				"CELL_NOTICE_REPO="+noticeRepo(t, noticePins("v1.0.10", "desk-tools", "statusgen", "qualgen")).Dir)
			cmd.Stdout, cmd.Stderr, cmd.WaitDelay = io.Discard, io.Discard, 200*time.Millisecond
			must(t, cmd.Start())
			defer func() {
				_ = cmd.Process.Signal(os.Interrupt)
				timer := time.AfterFunc(10*time.Second, func() { _ = cmd.Process.Kill() })
				_ = cmd.Wait()
				timer.Stop()
			}()
			for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
				if b, _ := os.ReadFile(filepath.Join(dir, "notice")); strings.Contains(string(b), "v1.0.10") {
					return
				}
			}
			t.Error("the supervisor never said that a release can be installed")
		})
	}
}
