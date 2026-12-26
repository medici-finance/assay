package cli

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

func receipt(t *testing.T, issue int, briefs, home string, binding map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"Issue": issue, "BriefRoot": briefs, "SourceHome": home, "Binding": binding})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAdmissionOf(t *testing.T) {
	home, briefs := t.TempDir(), t.TempDir()
	one := map[string]any{"Version": 1, "Run": "r", "Source": "s", "Model": "m", "Tier": "any", "Brief": "docs/streams/a/brief-01-x.md"}
	two := maps.Clone(one)
	maps.Copy(two, map[string]any{"Version": 2, "Repo": "acme/app", "SourceRepo": "acme/lib", "TrackingSource": "t"})
	but := func(m map[string]any, key string, v any) map[string]any {
		m = maps.Clone(m)
		m[key] = v
		return m
	}
	const brief = "docs/streams/a/brief-01-x.md"
	for name, c := range map[string]struct {
		raw  []byte
		root string
		want admission
	}{
		"here":                     {receipt(t, 7, "", "", one), home, admission{root: home, brief: brief, commit: "s"}},
		"next door":                {receipt(t, 7, briefs, home, two), home, admission{briefs, brief, "t", "acme/lib", home, "s"}},
		"from the brief's root":    {receipt(t, 7, briefs, home, two), briefs, admission{}},
		"a home that is gone":      {receipt(t, 7, briefs, home+"/gone", two), home + "/gone", admission{}},
		"a relative home":          {receipt(t, 7, briefs, ".", two), ".", admission{}},
		"no checkout of the brief": {receipt(t, 7, "", home, two), home, admission{}},
		"no work":                  {receipt(t, 7, briefs, home, but(two, "SourceRepo", "")), home, admission{}},
		"no issue":                 {receipt(t, 0, "", "", one), home, admission{}},
		"no run":                   {receipt(t, 7, "", "", but(one, "Run", "")), home, admission{}},
		"no tier":                  {receipt(t, 7, "", "", but(one, "Tier", "")), home, admission{}},
		"a brief outside":          {receipt(t, 7, "", "", but(one, "Brief", "../x.md")), home, admission{}},
		"another version":          {receipt(t, 7, briefs, home, but(two, "Version", 3)), home, admission{}},
		"no receipt":               {[]byte("ok"), home, admission{}},
	} {
		got, err := admissionOf(c.raw, c.root)
		if got != c.want || (err == nil) != (c.want.root != "") {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestARunIsHeldToItsAdmission(t *testing.T) {
	home, other := t.TempDir(), t.TempDir()
	in := admission{t.TempDir(), "a.md", "c1", "acme/lib", home, "w1"}
	here := admission{root: "/r", brief: "a.md", commit: "c1"}
	at := func(dir string) map[string]runner.Neighbour {
		return map[string]runner.Neighbour{"lib": {Repo: "acme/lib", Dir: dir}}
	}
	for name, c := range map[string]struct {
		in            admission
		brief, commit string
		pin           string
		near          map[string]runner.Neighbour
		ok            bool
	}{
		"nobody was admitted":     {brief: "b.md", commit: "c2", ok: true},
		"here":                    {in: here, brief: "a.md", commit: "c1", ok: true},
		"another brief":           {in: here, brief: "b.md", commit: "c1"},
		"another commit":          {in: here, brief: "a.md", commit: "c2"},
		"next door":               {in: in, brief: "a.md", commit: "c1", near: at(home), ok: true},
		"next door, pinned":       {in: in, brief: "a.md", commit: "c1", pin: "w1", near: at(home), ok: true},
		"next door, another pin":  {in: in, brief: "a.md", commit: "c1", pin: "w2", near: at(home)},
		"another checkout":        {in: in, brief: "a.md", commit: "c1", near: at(other)},
		"no checkout":             {in: in, brief: "a.md", commit: "c1", near: at("")},
		"another one of its name": {in: in, brief: "a.md", commit: "c1", near: map[string]runner.Neighbour{"lib": {Repo: "else/lib", Dir: home}}},
	} {
		req := runner.Request{Commit: c.commit, At: map[string]string{}}
		if c.pin != "" {
			req.At["lib"] = c.pin
		}
		err := c.in.binds(&tree.Brief{Path: c.brief}, &req, c.near)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
		if err == nil && c.in.repo != "" && req.At["lib"] != "w1" {
			t.Errorf("%s: the work is read at %q", name, req.At["lib"])
		}
	}
}

// Whoever is in a verify loop, or in a home made for a verifier, runs and takes over nothing before
// the answer of deskdispatch; there is none here. Reading the record needs no admission.
func TestAVerifierIsAskedForItsAdmission(t *testing.T) {
	r := newRepo(t)
	asks := func(loop string, args ...string) bool {
		code, out, errs := r.runIn([]string{"DESK_LOOP=" + loop}, args...)
		return code == Unchecked && !strings.Contains(out, "record: ") && strings.Contains(errs, "admitted")
	}
	runs := []string{"verifyrun", "alpha/01", "--sandbox", "none"}
	byPath := []string{"verifyrun", "--brief", "docs/streams/alpha/brief-01-one.md", "--dry-run"}
	for _, args := range [][]string{runs, byPath, {"verifyrun", "alpha/77"}} {
		if !asks("Verify-desk", args...) {
			t.Errorf("a verify loop ran %v", args)
		}
	}
	if asks("worker-desk", runs...) || asks("verify-desk", "verifyrun", "alpha/01", "--check") {
		t.Error("an admission is asked of somebody who needs none")
	}
	r.git("clean", "-qfd")
	r.write(".git/assay-verifier-attestation.json", "{}")
	if !asks("", runs...) {
		t.Error("a home made for a verifier ran without an admission")
	}
	// Not being able to look is not a no: here git answers this one question badly, and works otherwise.
	// The file is gone, so that only the answer of git can hold a run back.
	if err := os.Remove(filepath.Join(r.dir, ".git/assay-verifier-attestation.json")); err != nil {
		t.Fatal(err)
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	path := filepath.Join(r.dir, ".git/assay-verifier-attestation.json")
	for name, c := range map[string]struct {
		does string
		runs bool
	}{
		"one path":       {"echo '" + path + "'", true},
		"a failure":      {"echo broken >&2; exit 128", false},
		"nothing":        {"exit 0", false},
		"an empty line":  {"echo", false},
		"a relative one": {"echo .git/assay-verifier-attestation.json", false},
		"an old git":     {"echo --path-format=absolute; echo .git/assay-verifier-attestation.json", false},
		"two paths":      {"echo '" + path + "'; echo '" + path + "'", false},
	} {
		git := "#!/bin/sh\ncase \"$*\" in *assay-verifier-attestation*) " + c.does + "; exit ;; esac\nexec '" + real + "' \"$@\"\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(git), 0o755); err != nil {
			t.Fatal(err)
		}
		_, out, errs := r.runIn(nil, "verifyrun", "alpha/01", "--dry-run")
		if held := strings.Contains(errs, "no check ran") && !strings.Contains(out, "VERIFY: "); held == c.runs {
			t.Errorf("git answers with %s: %s%s", name, out, errs)
		}
	}
}
