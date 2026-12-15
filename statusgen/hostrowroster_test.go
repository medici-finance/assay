package main

import (
	"os"
	"path/filepath"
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
}
