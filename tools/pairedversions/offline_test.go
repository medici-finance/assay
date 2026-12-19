package main

// Tests for `pairedversions offline`, the Go port of the four offline assertions that
// check-paired-versions.sh carried in shell (desktools-v2/49). Fixtures copy the real
// committed files into a temp root and mutate the copy, the way the script's own suite
// does, so a reshaping of the real manifest cannot leave these testing a stale shape.

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const offlineRepo = "../.."

// offlineFixture copies the three files the assertions read into a fresh root.
func offlineFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, rel := range []string{offlinePairedPath, offlineManifestPath, offlineDockerfile} {
		b, err := os.ReadFile(filepath.Join(offlineRepo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// offlineEdit rewrites one fixture file through re -> repl (first match only when once).
func offlineEdit(t *testing.T, root, rel, re, repl string, once bool) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	rx := regexp.MustCompile(re)
	var out string
	if once {
		loc := rx.FindStringIndex(string(b))
		if loc == nil {
			t.Fatalf("%s: %s matched nothing", rel, re)
		}
		out = string(b[:loc[0]]) + rx.ReplaceAllString(string(b[loc[0]:loc[1]]), repl) + string(b[loc[1]:])
	} else {
		out = rx.ReplaceAllString(string(b), repl)
		if out == string(b) {
			t.Fatalf("%s: %s changed nothing", rel, re)
		}
	}
	if err := os.WriteFile(p, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runOffline(root string) (int, string, string) {
	var so, se bytes.Buffer
	rc := offlineMain(root, &so, &se)
	return rc, so.String(), se.String()
}

// regression: #2111
func TestOfflineCommittedTreeOK(t *testing.T) {
	rc, so, se := runOffline(offlineRepo)
	if rc != 0 || se != "" {
		t.Fatalf("committed tree: exit %d stderr %q", rc, se)
	}
	for _, want := range []string{"ok   pairing: plugin ", "ok   single tag: every section and pin line names v",
		"ok   hash shape: ", "ok   image agreement: containers/base/Dockerfile DESK_TOOLS_IMAGE == harness ",
		"check-paired-versions: OK\n"} {
		if !strings.Contains(so, want) {
			t.Errorf("stdout lacks %q:\n%s", want, so)
		}
	}
}

// regression: #2111
func TestOfflineRefusesDrift(t *testing.T) {
	sha := `[0-9a-f]{64}`
	cases := []struct {
		name string
		edit func(t *testing.T, root string)
		say  string
	}{
		{"pairing", func(t *testing.T, r string) {
			offlineEdit(t, r, offlinePairedPath, `(?m)^plugin: .*$`, `plugin: "0.4.0"`, true)
		}, "FAIL pairing drift: paired-versions.yaml plugin=0.4.0 but plugin.json version="},
		{"second-tag", func(t *testing.T, r string) {
			offlineEdit(t, r, offlinePairedPath, `(statusgen-linux-amd64 +)v[0-9]\S*`, "${1}v0.24.0", true)
		}, "FAIL pins span 2 tags, must be exactly one: v0.24.0 v"},
		{"short-sha", func(t *testing.T, r string) {
			offlineEdit(t, r, offlinePairedPath, `(statusgen-darwin-arm64 v\S* )`+sha, "${1}deadbeef", true)
		}, "FAIL sha256 is not 64 lowercase hex: deadbeef\n"},
		{"five-fields", func(t *testing.T, r string) {
			offlineEdit(t, r, offlinePairedPath, `(statusgen-darwin-arm64 v\S* `+sha+`)`, "${1} extra", true)
		}, "FAIL pin line has 5 fields, expected 4 (<platform>: <artifact> <tag> <sha256>):"},
		{"no-plugin-key", func(t *testing.T, r string) {
			offlineEdit(t, r, offlinePairedPath, `(?m)^plugin: .*\n`, "", true)
		}, "FAIL paired-versions.yaml has no top-level `plugin:` key\n"},
		{"no-pin-lines", func(t *testing.T, r string) {
			offlineEdit(t, r, offlinePairedPath, `(?m)^[ \t]+[a-z0-9-]+:[ \t]+[A-Za-z0-9._-]+[ \t]+v[0-9].*\n`, "", false)
		}, "FAIL paired-versions.yaml declares no per-platform pin lines — could-not-check\n"},
		{"image-drift", func(t *testing.T, r string) {
			offlineEdit(t, r, offlineDockerfile, `(?m)^(ARG DESK_TOOLS_IMAGE=[^:\n]*):v[^@\n]*@`, "${1}:v0.1.0@", true)
		}, "FAIL image drift: containers/base/Dockerfile DESK_TOOLS_IMAGE="},
		{"no-dockerfile", func(t *testing.T, r string) {
			if err := os.Remove(filepath.Join(r, filepath.FromSlash(offlineDockerfile))); err != nil {
				t.Fatal(err)
			}
		}, "FAIL could not read containers/base/Dockerfile — could-not-check is a failure, not a pass\n"},
		{"no-manifest", func(t *testing.T, r string) {
			if err := os.Remove(filepath.Join(r, filepath.FromSlash(offlinePairedPath))); err != nil {
				t.Fatal(err)
			}
		}, "FAIL could not read plugins/assay/paired-versions.yaml — could-not-check is a failure, not a pass\n"},
	}
	for _, c := range cases {
		root := offlineFixture(t)
		c.edit(t, root)
		rc, _, se := runOffline(root)
		if rc != 1 || !strings.Contains(se, c.say) || (c.name != "no-manifest" && !strings.HasSuffix(se, "check-paired-versions: FAILED\n")) {
			t.Errorf("%s: exit %d stderr %q, want 1 and %q", c.name, rc, se, c.say)
		}
	}

	// A commented-out tag is not a pin: comments are stripped before the tag scan.
	root := offlineFixture(t)
	p := filepath.Join(root, filepath.FromSlash(offlinePairedPath))
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, append(b, []byte("\n# tag: v9.9.9 commented\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if rc, _, se := runOffline(root); rc != 0 {
		t.Errorf("commented tag: exit %d stderr %q, want 0", rc, se)
	}
}
