package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFiles lays out files (slash paths relative to root) under root.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// writeMap writes a one-entry mutation map and returns its absolute path.
func writeMap(t *testing.T, m mutation) string {
	t.Helper()
	b, err := json.Marshal([]mutation{m})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "mutations.json")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// depModule is a stdlib-only module the fixture module builds against
// through a filesystem replace directive.
const depModule = "module example.com/dep\n\ngo 1.21\n"
const depSource = "package dep\n\nfunc Val() int { return 1 }\n"

// fixtureModule is the module under mutation. Its build needs example.com/dep,
// which only a filesystem replace (to target) resolves.
func fixtureModule(target string) map[string]string {
	return map[string]string{
		"go.mod": "module example.com/mod\n\ngo 1.21\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => " + target + "\n",
		"a.go":   "package mod\n\nimport \"example.com/dep\"\n\nfunc Get() int { return dep.Val() }\n",
		"a_test.go": "package mod\n\nimport \"testing\"\n\n" +
			"func TestGet(t *testing.T) {\n\tif Get() != 1 {\n\t\tt.Fatal(\"Get changed\")\n\t}\n}\n",
	}
}

// regression: #8143
// TestScratchResolvesReplaces: the scratch copy must resolve every module the
// module under mutation builds against through a filesystem replace whose
// target lies outside the copied tree. The sibling case is the reported
// instance (loopadmin => ../perfrec); the cousin two levels up is the planted
// second instance of the same class.
func TestScratchResolvesReplaces(t *testing.T) {
	for _, tc := range []struct{ name, modDir, depDir, target string }{
		{"sibling", "mod", "dep", "../dep"},
		{"cousin", "a/mod", "lib/dep", "../../lib/dep"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, filepath.Join(root, tc.depDir), map[string]string{"go.mod": depModule, "dep.go": depSource})
			modRoot := filepath.Join(root, tc.modDir)
			writeFiles(t, modRoot, fixtureModule(tc.target))
			mapPath := writeMap(t, mutation{
				Test: "TestGet", Why: "off by one", File: "a.go",
				Old: "return dep.Val()", New: "return dep.Val() + 1",
			})
			t.Chdir(modRoot)
			if err := run(mapPath, ""); err != nil {
				t.Fatalf("a killable mutation of a module with a %s replace was not killed: %v", tc.name, err)
			}
			// The source tree's go.mod is never rewritten: only the copy's is.
			b, err := os.ReadFile(filepath.Join(modRoot, "go.mod"))
			if err != nil || !strings.Contains(string(b), "=> "+tc.target+"\n") {
				t.Fatalf("source go.mod was modified: %q %v", b, err)
			}
		})
	}
}

// regression: #8143
// TestBrokenControlStopsRun: when the unmutated scratch copy does not build,
// the harness is broken. run must say so and score no mutant — not report
// every mutant as one that does not build.
func TestBrokenControlStopsRun(t *testing.T) {
	root := t.TempDir()
	files := fixtureModule("../dep")
	// The sibling is absent: the unmutated module cannot build anywhere.
	writeFiles(t, filepath.Join(root, "mod"), files)
	mapPath := writeMap(t, mutation{
		Test: "TestGet", Why: "off by one", File: "a.go",
		Old: "return dep.Val()", New: "return dep.Val() + 1",
	})
	t.Chdir(filepath.Join(root, "mod"))
	err := run(mapPath, "")
	if err == nil {
		t.Fatal("a module that does not build unmutated was reported clean")
	}
	if !strings.Contains(err.Error(), "control build") || strings.Contains(err.Error(), "not killed") {
		t.Fatalf("want a broken-harness control-build error with no mutant scored, got: %v", err)
	}
}
