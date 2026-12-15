package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// hostRowMarker is a value the host's config home holds outside the keys
// statusgen reads. A row that can see it reached more than the roster copy.
const hostRowMarker = "host-row-private-marker"

// regression: #7103
// TestAdmittedHostRowRoster: an admitted host run's rows each get the same
// validated roster copy the container lane installs (rostercopy.go): only the
// keys statusgen reads, as the one file in the row's fresh HOME. A row that
// runs a built `statusgen --lint` then loads its configuration, where before
// it refused it for want of a roster. Nothing else from the invoking HOME
// reaches the row: not the roster's other keys, not a forge CLI login beside
// it, not the invoking HOME's path. With no host roster the rows run as they
// did before, under an empty HOME, and the run says so.
func TestAdmittedHostRowRoster(t *testing.T) {
	root, _ := admittedFixture(t, true)
	bin := buildStatusgenBinary(t)
	lintRoot := t.TempDir()
	if err := os.CopyFS(lintRoot, os.DirFS("testdata/goodrepo")); err != nil {
		t.Fatal(err)
	}
	hostHome := t.TempDir()
	roster := filepath.Join(hostHome, ".config", "assay", "roster.env")
	for _, d := range []string{filepath.Dir(roster), filepath.Join(hostHome, ".config", "gh")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(roster, []byte(fixtureRoster+darFixtureExtra()+"ASSAY_USAGE_DIR=/host/usage\nOTHER_TOKEN="+hostRowMarker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostHome, ".config", "gh", "hosts.yml"), []byte("github.com:\n  user: "+hostRowMarker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	useHome(t, hostHome)

	log := filepath.Join(t.TempDir(), "lint.log")
	tick := "`"
	lintRow := "| 1 | " + tick + shellQuoteArg(bin) + " --root " + shellQuoteArg(lintRoot) + " --lint > " + shellQuoteArg(log) + " 2>&1" + tick + " | exit 0 |\n"
	homeRow := "| 2 | " + tick + `test "$(cd "$HOME" && find . -type f)" = ./.config/assay/roster.env && ! grep -rq 'host-row-''private-marker' "$HOME" && ! grep -q ASSAY_USAGE_DIR "$HOME/.config/assay/roster.env" && test "$HOME" != ` + shellQuoteArg(hostHome) + tick + " | exit 0 |\n"
	brief := filepath.Join(t.TempDir(), "brief.md")
	putFile(t, brief, "# Fixture\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n"+lintRow+homeRow+"\n## Evidence\n")
	run := func() (verifyrunResult, string) {
		return captureVerifyrunOut(t, []string{"--brief", brief, "--root", root, "--dry-run"})
	}

	res, out := run()
	if res.code != verifyrunExitPass {
		t.Fatalf("admitted host rows with a host roster: exit %d\n%s\nlint row output:\n%s", res.code, out, getFile(t, log))
	}
	if !strings.Contains(getFile(t, log), "LINT: PASS") {
		t.Fatalf("the --lint row did not load the roster copy:\n%s", getFile(t, log))
	}
	if strings.Contains(out, hostRowMarker) {
		t.Fatalf("a host value outside the roster copy reached the run's output:\n%s", out)
	}

	// No host roster: the rows keep an empty HOME, and the lint row refuses
	// its configuration as it did before the copy.
	if err := os.Remove(roster); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	res, out = run()
	if res.code == verifyrunExitPass {
		t.Fatalf("admitted host rows passed with no host roster to copy:\n%s", out)
	}
	if !strings.Contains(out, "rows get no roster") {
		t.Fatalf("the run does not say its rows got no roster:\n%s", out)
	}
	if strings.Contains(out, "--roster-copy") {
		t.Fatalf("a host run that took no --roster-copy names that flag in its note:\n%s", out)
	}
}

// regression: #7103
// TestHostRosterWhyNoFlag: the reason an admitted host run gives for leaving
// its rows' HOME empty names no flag, because a host run takes none: every
// refusal renderRosterCopy can return reaches the host lane without the
// --roster-copy prefix, while the open step that does take the flag still
// names it.
func TestHostRosterWhyNoFlag(t *testing.T) {
	cases := []struct {
		name, roster, want string
		mode               os.FileMode
	}{
		{"absent", "", "no host roster at", 0},
		{"does not load", fixtureRoster + "ASSAY_NOT_A_SCHEMA_KEY=1\n", "does not load", 0o600},
	}
	if runtime.GOOS != "windows" {
		// The owner check reads the mode bits on unix only.
		cases = append(cases, struct {
			name, roster, want string
			mode               os.FileMode
		}{"group-writable", fixtureRoster, "refusing the host roster", 0o620})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			if c.roster != "" {
				dir := filepath.Join(home, ".config", "assay")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				f := filepath.Join(dir, "roster.env")
				if err := os.WriteFile(f, []byte(c.roster), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(f, c.mode); err != nil {
					t.Fatal(err)
				}
			}
			useHome(t, home)
			raw, why := admittedRowRoster(false, nil)
			if raw != nil || why == "" {
				t.Fatalf("a refused host roster rendered a copy (%d bytes) or gave no reason", len(raw))
			}
			if strings.Contains(why, "--roster-copy") || !strings.Contains(why, c.want) {
				t.Fatalf("host-lane reason %q: want %q and no --roster-copy", why, c.want)
			}
			if _, err := writeRosterCopy(filepath.Join(t.TempDir(), "copy.env")); err == nil || !strings.HasPrefix(err.Error(), "--roster-copy: ") {
				t.Fatalf("the open step's refusal %v does not name --roster-copy", err)
			}
		})
	}
}
