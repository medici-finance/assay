//go:build unix

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
)

// TestDeskLeavesWhyItDied: a `cellctl desk` that dies before its role child starts leaves the
// line it printed, while it still holds the role lease.
func TestDeskLeavesWhyItDied(t *testing.T) {
	for _, tc := range []struct {
		name, env string
		leased    bool
		want      string
	}{
		{"under the lease", "", true, "desk: fetch of origin main in "},
		{"before the lease", "CELL_ROOTS=malformed\n", false, "cell.env: CELL_ROOTS is malformed"},
		{"no space", "CELL_GO_CACHE=on\nCELL_GO_CACHE_MIN_FREE=900000000000000\n", true, "storage-deferred: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newCLIWorld(t, tc.env)
			c := &Cell{Name: "example", Dir: w.cellDir, Kind: "house"}
			dir := c.cadenceDir("worker-desk")
			busy, written := false, 0
			old := launchDeathWritten
			t.Cleanup(func() { launchDeathWritten = old })
			launchDeathWritten = func() { written++; busy, _ = cellcadence.Probe(dir) }

			// In this process, so that the seam above sees it.
			for _, kv := range w.baseEnv() {
				k, v, _ := strings.Cut(kv, "=")
				t.Setenv(k, v)
			}
			began := time.Now()
			code := 0
			stderr := captureStderrOf(t, func() { code = inproc("desk", "example", "worker-desk") })
			line := c.launchDied("worker-desk", began)
			shown, _ := strings.CutSuffix(line, " [cut]")
			if code == 0 || written != 1 || busy != tc.leased || !strings.HasPrefix(line, tc.want) || !strings.Contains(stderr, shown) {
				t.Fatalf("exit %d, %d records, lease held %v, line %q\n%s", code, written, busy, line, stderr)
			}
			if st, err := os.Stat(launchDeathPath(dir)); err != nil || st.Mode().Perm() != 0o600 {
				t.Errorf("record: %v, %v", st, err)
			}
		})
	}
}

// TestDeskDryRunLeavesNothing: a dry run writes no record, whatever it refuses.
func TestDeskDryRunLeavesNothing(t *testing.T) {
	w := newCLIWorld(t, "CELL_ROOTS=malformed\n")
	r := w.run(t, []string{"DRY_RUN=1"}, "desk", "example", "worker-desk")
	if _, err := os.Lstat(filepath.Join(w.cellDir, "run")); r.Code == 0 || !os.IsNotExist(err) {
		t.Fatalf("exit %d, run/: %v\n%s", r.Code, err, r.Stderr)
	}
}

// TestLaunchDeathOnlyBeforeTheChild: an exit after the role child started, a clean exit and an
// exit that says nothing leave no record, and every exit goes on as it was.
func TestLaunchDeathOnlyBeforeTheChild(t *testing.T) {
	for _, tc := range []struct {
		name    string
		child   int
		exit    any
		records bool
	}{
		{"refused", 0, exitCode{3, "desk: no"}, true},
		{"child ran", 4711, exitCode{3, "desk: no"}, false},
		{"clean", 0, exitCode{0, "desk: no"}, false},
		{"no message", 0, exitCode{3, ""}, false},
		{"crash", 0, "boom", false},
	} {
		c := &Cell{Name: "example", Dir: t.TempDir(), Kind: "house"}
		got := func() (r any) {
			defer func() { r = recover() }()
			defer c.noteLaunchDeath("worker-desk")
			c.recordRoleChild(tc.child)
			panic(tc.exit)
		}()
		if line := c.launchDied("worker-desk", time.Time{}); got != tc.exit || (line != "") != tc.records {
			t.Errorf("%s: went on as %v, record %q", tc.name, got, line)
		}
	}
}

// TestLaunchDeathLine: one bounded line, with no credential and no control sequence, both when it
// is written and when a file somebody else wrote is read.
func TestLaunchDeathLine(t *testing.T) {
	secret := "ghp_" + strings.Repeat("a1B2", 9)
	for in, want := range map[string]string{
		"desk: no\nsecond line":                                       "desk: no",
		"\n\n desk: \x1b[31mred\x1b[0m\tline":                         "desk: red line",
		"fetch https://x-access-token:" + secret + "@example.invalid": "fetch https://x-access-token:<redacted>@example.invalid",
		"bad token " + secret:                                         "bad token <redacted>",
		"at \u009b2K/a\u202eb\u2028c\u0085d\x7fe\r":                   "at 2K/abcde",
		"bad token " + secret[:9] + "\u200b" + secret[9:]:             "bad token <redacted>",
		strings.Repeat("é", launchDeathText):                          strings.Repeat("é", launchDeathText/2) + " [cut]",
		"x" + strings.Repeat("é", launchDeathText):                    "x" + strings.Repeat("é", launchDeathText/2-1) + " [cut]",
		strings.Repeat("x", launchDeathText-10) + " " + secret:        strings.Repeat("x", launchDeathText-10) + " <redacted" + " [cut]",
	} {
		if got := oneErrorLine(in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
		c := &Cell{Name: "example", Dir: t.TempDir()}
		must(t, writeLaunchDeath(c.cadenceDir("worker-desk"), launchDeath{Role: "worker-desk", At: time.Now(), Line: in}))
		if got := c.launchDied("worker-desk", time.Time{}); got != want {
			t.Errorf("read back %q, want %q", got, want)
		}
	}
	if got := oneErrorLine("a\x9bb"); got != "ab" { // a record cannot hold it: JSON has no such byte
		t.Errorf("a stray C1 byte: %q", got)
	}
}

// TestGraphicText: text without such characters is not touched, and each of them shows.
func TestGraphicText(t *testing.T) {
	for in, want := range map[string]string{
		`/cells/é a/"b"\c \n`:    `/cells/é a/"b"\c \n`,
		"a\x1b[2Kb\r\nc\td\x7f":  `a\x1b[2Kb\r\nc\td\x7f`,
		"a\u009bb\u202ec\u2028d": `a\u009bb\u202ec\u2028d`,
		"a\x9bb":                 `a\x9bb`,
	} {
		if got := graphicText(in); got != want {
			t.Errorf("%q\n got %s\nwant %s", in, got, want)
		}
	}
}

// TestLaunchDiedReadsOnlyThisLaunch: an earlier launch's record, another role's, an oversized or
// broken one and a link are not this launch's error.
func TestLaunchDiedReadsOnlyThisLaunch(t *testing.T) {
	now := time.Now().UTC()
	rec := func(d launchDeath) string {
		b, err := json.Marshal(d)
		must(t, err)
		return string(b)
	}
	good := rec(launchDeath{Role: "worker-desk", At: now, Line: "desk: no"})
	for _, tc := range []struct{ name, body, want string }{
		{"this launch", good, "desk: no"},
		{"earlier", rec(launchDeath{Role: "worker-desk", At: now.Add(-time.Minute), Line: "desk: old"}), ""},
		{"another role", rec(launchDeath{Role: "the-desk", At: now, Line: "desk: no"}), ""},
		{"oversized", good + strings.Repeat(" ", launchDeathFile), ""},
		{"broken", good[:20], ""},
	} {
		c := &Cell{Name: "example", Dir: t.TempDir()}
		path := launchDeathPath(c.cadenceDir("worker-desk"))
		must(t, os.MkdirAll(filepath.Dir(path), 0o700))
		must(t, os.WriteFile(path, []byte(tc.body), 0o600))
		if got := c.launchDied("worker-desk", now); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	c := &Cell{Name: "example", Dir: t.TempDir()}
	path := launchDeathPath(c.cadenceDir("worker-desk"))
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	must(t, os.WriteFile(path+".real", []byte(good), 0o600))
	must(t, os.Symlink(path+".real", path))
	if got := c.launchDied("worker-desk", now); got != "" {
		t.Errorf("a link was followed: %q", got)
	}
}

// TestUpShowsWhyALaunchDied: up's table carries the line of the launch it just opened, at once and
// not after the lease wait.
func TestUpShowsWhyALaunchDied(t *testing.T) {
	w := newUpWorld(t, "worker-desk", 0, "CELLCTL_UP_DIES="+cockpitQuote("desk: verify root example-org/example-repo: gone"))
	began := time.Now()
	r := w.up(t, "--lease-wait", "60s")
	_, details, _ := upTable(t, r.Stdout)
	if want := "the launch ended before a role child started: desk: verify root example-org/example-repo: gone"; !strings.HasSuffix(details["worker-desk"], " "+want) {
		t.Fatalf("detail %q, want %q\n%s%s", details["worker-desk"], want, r.Stdout, r.Stderr)
	}
	if took := time.Since(began); took > 30*time.Second {
		t.Errorf("up waited %s for a launch that had said it was over", took)
	}
}

// TestUpForgetsAnEarlierDeath: the record of an earlier launch is gone before the window opens, so
// a launch right after it is not taken for dead.
func TestUpForgetsAnEarlierDeath(t *testing.T) {
	c := &Cell{Name: "example", Dir: t.TempDir(), Kind: "house"}
	must(t, writeLaunchDeath(c.cadenceDir("worker-desk"), launchDeath{Role: "worker-desk", At: time.Now(), Line: "desk: old"}))
	rows := c.convergeRoles([]upProbe{{Role: "worker-desk", Kind: probeAbsent}}, nil, c.roleGate(50*time.Millisecond), func(string) error { return nil })
	if len(rows) != 1 || rows[0].State != upStateFailed || strings.Contains(rows[0].Detail, "old") {
		t.Fatalf("%+v", rows)
	}
}

// TestStorageRefusalIsLeft: a launch refused for storage exits with its own code and leaves the
// refusal.
func TestStorageRefusalIsLeft(t *testing.T) {
	var got any
	stderr := captureStderrOf(t, func() {
		defer func() { got = recover() }()
		exitBecause(6, errors.New("storage-deferred: 1 GB short"))
	})
	if got != (exitCode{6, "storage-deferred: 1 GB short"}) || stderr != "storage-deferred: 1 GB short\n" {
		t.Fatalf("%v, %q", got, stderr)
	}
}
