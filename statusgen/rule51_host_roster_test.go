package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// regression: #7304
func TestRule51HostLintRoster(t *testing.T) {
	slForge(t, rrBoundForge())
	root, _ := admittedFixture(t, true)
	if err := os.CopyFS(root, os.DirFS("testdata/goodrepo")); err != nil {
		t.Fatal(err)
	}
	bin := buildStatusgenBinary(t)
	hostHome := t.TempDir()
	roster := filepath.Join(hostHome, ".config", "assay", "roster.env")
	if err := os.MkdirAll(filepath.Dir(roster), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(roster, []byte(fixtureRoster+darFixtureExtra()+"UNUSED_FIXTURE_VALUE=private-fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	useHome(t, hostHome)
	prevMint := runReadCredentialMint
	runReadCredentialMint = func(_, out string) (string, error) {
		if err := os.WriteFile(out+".perms", []byte(rcRead), 0o600); err != nil {
			return "", err
		}
		return out, os.WriteFile(out, []byte(rcMinted), 0o600)
	}
	t.Cleanup(func() { runReadCredentialMint = prevMint })

	dir := t.TempDir()
	log := filepath.Join(dir, "forge-output")
	native := filepath.Join(dir, "pinned-statusgen")
	// Capture the actual configuration refusal on the old implementation.
	// The wrapper forwards the unmodified output and exit code of the built
	// statusgen. The goodrepo fixture has no forge subjects to corroborate.
	script := "#!/bin/sh\n" +
		"test -f \"$HOME/.config/assay/roster.env\" && grep -q 'UNUSED_FIXTURE_VALUE' \"$HOME/.config/assay/roster.env\" && exit 9\n" +
		shellQuoteArg(bin) + " \"$@\" > " + shellQuoteArg(log) + " 2>&1\n" +
		"rc=$?; cat " + shellQuoteArg(log) + "; exit \"$rc\"\n"
	if err := os.WriteFile(native, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	prevExe := rule51Executable
	rule51Executable = func() (string, error) { return native, nil }
	t.Cleanup(func() { rule51Executable = prevExe })
	// Host rows now load the same roster copy (#7103), so the goodrepo lint
	// passes offline. The authored rows reach the companion only when red
	// offline, as an in-class row is when it needs the forge: the statusgen
	// on the rows' PATH models that offline red, and the companion still runs
	// the built binary through the native wrapper above.
	offline := filepath.Join(dir, "offline")
	if err := os.MkdirAll(offline, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(offline, "statusgen"), []byte("#!/bin/sh\necho 'LINT: could-not-check (offline)'\nexit 5\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", offline+string(os.PathListSeparator)+os.Getenv("PATH"))
	brief := filepath.Join(t.TempDir(), "brief.md")
	// An ordinary host row gets the same keys-only copy (#7103), never the
	// host roster's other keys.
	ordinary := "| 2 | `test -f \"$HOME/.config/assay/roster.env\" && ! grep -q UNUSED_FIXTURE_VALUE \"$HOME/.config/assay/roster.env\"` | exit 0 |\n"
	otherLint := "| 3 | `statusgen --lint` | exit 0 |\n"
	putFile(t, brief, "# Fixture\n\n## Verify\n\n"+r51Verify("statusgen --root . --lint")+ordinary+otherLint+"\n## Evidence\n")
	run := func() string {
		_, out := captureVerifyrunOut(t, []string{"--brief", brief, "--root", root, "--rule51", "--dry-run"})
		return out
	}
	out := run()
	if strings.Count(out, "rule51=pass forge-rc=0") != 2 || !strings.Contains(out, "row 2: pass") {
		t.Fatalf("host rule-51 run:\n%s\npinned lint output:\n%s", out, getFile(t, log))
	}
	if strings.Contains(out, rcMinted) || strings.Contains(out, "private-fixture") {
		t.Fatal("private fixture values appeared in witness output")
	}
	if err := os.Remove(roster); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	out = run()
	if strings.Count(out, "rule51=could-not-run forge-rc=-") != 2 || strings.Contains(out, rcMinted) || strings.Contains(out, "private-fixture") {
		t.Fatalf("missing roster must refuse the stamp without printing private values: %s", out)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatalf("pinned lint ran without the qualified host roster: %v", err)
	}
}
