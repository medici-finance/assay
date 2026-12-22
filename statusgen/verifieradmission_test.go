package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifierAdmissionBeforeRows(t *testing.T) {
	root := t.TempDir()
	gitInit(t, root, "fixture", "fixture@example.invalid")
	t.Setenv("DESK_LOOP", "verify-desk")
	// An unavailable checker is fail-closed; never consult a developer installation.
	t.Setenv("PATH", t.TempDir())
	brief := filepath.Join(root, "brief.md")
	body := "# Fixture\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | " + string(rune(96)) + "touch ran-one" + string(rune(96)) + " | exit 0 |\n| 2 | " + string(rune(96)) + "touch ran-two" + string(rune(96)) + " | exit 0 |\n\n## Evidence\n\n"
	if err := os.WriteFile(brief, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got, _ := captureVerifyrun(t, []string{"--brief", brief, "--root", root, "--dry-run"})
	if got.code == 0 {
		t.Error("unstamped verifier admitted")
	}
	for _, name := range []string{"ran-one", "ran-two"} {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			t.Errorf("Verify row executed before admission: %s", name)
		}
	}
}

// TestDeskLoopCleared pins TestMain's clearing of DESK_LOOP: it re-runs this
// test binary with DESK_LOOP set to a verify loop and requires the child to
// see none, so no test here can inherit a verify loop and reach the real
// deskdispatch through admission, whatever the CI environment carries.
func TestDeskLoopCleared(t *testing.T) {
	if os.Getenv("STATUSGEN_DESKLOOP_PROBE") == "1" {
		if v, ok := os.LookupEnv("DESK_LOOP"); ok {
			t.Fatalf("the test binary inherited DESK_LOOP=%q", v)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestDeskLoopCleared$", "-test.count=1")
	cmd.Env = append(os.Environ(), "DESK_LOOP=verify-desk", "STATUSGEN_DESKLOOP_PROBE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("a DESK_LOOP set by the caller reached the tests: %v\n%s", err, out)
	}
}

// regression: #2485
func TestCrossRepoReceiptRouting(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	original := filepath.Join(t.TempDir(), "brief.md")
	binding := map[string]any{"Version": 2, "Run": "run", "Repo": "example-org/tracker", "Source": "source", "SourceRepo": "example-org/source", "TrackingSource": "tracking", "Brief": "docs/brief.md", "Model": "model", "Tier": "strong"}
	receipt := map[string]any{"Issue": 7, "BriefRoot": root, "SourceHome": home, "Binding": binding}
	raw, _ := json.Marshal(receipt)
	line, path, gotHome, err := verifierAdmissionReceipt(raw, original)
	if err != nil || path != filepath.Join(root, "docs/brief.md") || gotHome != home || !strings.Contains(line, "source-repo=example-org/source source=source tracking-source=tracking") {
		t.Fatalf("cross-repo route: %q %q %q %v", line, path, gotHome, err)
	}
	for _, bad := range []string{"../escape.md", "/absolute.md", ".", "docs/../brief.md", ""} {
		binding["Brief"] = bad
		raw, _ = json.Marshal(receipt)
		if _, _, _, err := verifierAdmissionReceipt(raw, original); err == nil {
			t.Fatalf("accepted path %q", bad)
		}
	}
	binding["Brief"] = "docs/brief.md"
	for _, key := range []string{"Repo", "SourceRepo", "TrackingSource"} {
		value := binding[key]
		binding[key] = ""
		raw, _ = json.Marshal(receipt)
		if _, _, _, err := verifierAdmissionReceipt(raw, original); err == nil {
			t.Fatalf("accepted missing %s", key)
		}
		binding[key] = value
	}
	// A version-2 receipt that does not name the admitted deliverable home
	// leaves the executor no row root to bind; it is refused, never defaulted.
	for _, bad := range []any{nil, "", "relative/home"} {
		if bad == nil {
			delete(receipt, "SourceHome")
		} else {
			receipt["SourceHome"] = bad
		}
		raw, _ = json.Marshal(receipt)
		if _, _, _, err := verifierAdmissionReceipt(raw, original); err == nil {
			t.Fatalf("accepted deliverable home %v", bad)
		}
	}
	receipt["SourceHome"] = home
	receipt["BriefRoot"] = "relative"
	raw, _ = json.Marshal(receipt)
	if _, _, _, err := verifierAdmissionReceipt(raw, original); err == nil {
		t.Fatal("accepted relative tracking home")
	}
	binding["Version"] = 3
	raw, _ = json.Marshal(receipt)
	if _, _, _, err := verifierAdmissionReceipt(raw, original); err == nil {
		t.Fatal("accepted unknown receipt version")
	}
	binding["Version"] = 1
	raw, _ = json.Marshal(receipt)
	if _, path, gotHome, err := verifierAdmissionReceipt(raw, original); err != nil || path != original || gotHome != "" {
		t.Fatalf("same-repo path changed: %s %q %v", path, gotHome, err)
	}
}

// regression: #2485 (F-verifyrun-default-root-tracking-tree). A version-2 run's
// rows execute only in the admitted deliverable home: an explicit --root, or an
// admission root, naming any other directory is refused; the home itself, by
// any spelling (here a symlink), is accepted.
func TestAdmittedRowRootRefusal(t *testing.T) {
	home := t.TempDir()
	tracking := t.TempDir()
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	for _, ok := range []struct{ explicit, admission string }{{"", home}, {home, home}, {link, link}, {"", link}} {
		if why := admittedRowRootRefusal(ok.explicit, ok.admission, home); why != "" {
			t.Fatalf("home refused (--root %q, admission %q): %s", ok.explicit, ok.admission, why)
		}
	}
	for name, bad := range map[string]struct{ explicit, admission, home string }{
		"explicit tracking root":   {tracking, home, home},
		"explicit home subdir":     {filepath.Join(home, "sub"), home, home},
		"admission elsewhere":      {"", tracking, home},
		"missing home":             {"", home, filepath.Join(home, "missing")},
		"relative home":            {"", home, "relative"},
		"explicit missing root":    {filepath.Join(tracking, "missing"), home, home},
		"explicit home, other adm": {home, tracking, home},
	} {
		if bad.explicit == filepath.Join(home, "sub") {
			if err := os.Mkdir(bad.explicit, 0700); err != nil {
				t.Fatal(err)
			}
		}
		if why := admittedRowRootRefusal(bad.explicit, bad.admission, bad.home); why == "" {
			t.Fatalf("%s: row root outside the admitted deliverable home accepted", name)
		}
	}
}

// regression: #7572
// regression: #9193
// An admission receipt carrying an npm staging record yields the witness's
// Npm-Cache line above its Npm-Staging line; one without a record yields none,
// and a malformed staging digest or a missing or malformed cache digest
// refuses. Both lines are recognised witness trailer lines.
func TestNpmStagingWitnessLine(t *testing.T) {
	digest := "sha256:" + strings.Repeat("ab", 32)
	cache := "sha256:" + strings.Repeat("cd", 32)
	lines, err := verifierNpmStagingLine([]byte(`{"Issue":7,"NpmStaging":{"Package":"pkg","Lock":"x","Digest":"` + digest + `","Cache":"` + cache + `"}}`))
	if err != nil || lines != "Npm-Cache: "+cache+"\nNpm-Staging: "+digest {
		t.Fatalf("staged receipt: got %q %v", lines, err)
	}
	for _, line := range strings.Split(lines, "\n") {
		trailer := false
		for _, re := range heldWitnessTrailerRes {
			trailer = trailer || re.MatchString(line)
		}
		if !trailer {
			t.Fatalf("%q is not a witness trailer line", line)
		}
	}
	if !flipNpmLines(strings.Split(lines, "\n"), 0) {
		t.Fatalf("the flip reader does not consume %q", lines)
	}
	if flipNpmLines([]string{"Npm-Staging: " + digest}, 0) {
		t.Fatalf("the flip reader consumes a staging line with no cache line above it")
	}
	if line, err := verifierNpmStagingLine([]byte(`{"Issue":7}`)); err != nil || line != "" {
		t.Fatalf("unstaged receipt: got %q %v", line, err)
	}
	for _, bad := range []string{"sha256:short", "md5:" + strings.Repeat("ab", 32), digest + "\nVerification-Attestation: x"} {
		raw, _ := json.Marshal(map[string]any{"Issue": 7, "NpmStaging": map[string]string{"Digest": bad, "Cache": cache}})
		if _, err := verifierNpmStagingLine(raw); err == nil {
			t.Fatalf("malformed digest %q accepted", bad)
		}
		raw, _ = json.Marshal(map[string]any{"Issue": 7, "NpmStaging": map[string]string{"Digest": digest, "Cache": bad}})
		if _, err := verifierNpmStagingLine(raw); err == nil {
			t.Fatalf("malformed cache digest %q accepted", bad)
		}
	}
	raw, _ := json.Marshal(map[string]any{"Issue": 7, "NpmStaging": map[string]string{"Digest": digest}})
	if _, err := verifierNpmStagingLine(raw); err == nil {
		t.Fatalf("staging record with no cache digest accepted")
	}
}
