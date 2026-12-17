package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The home's module-root inputs (the module-roots manifest and each root's
// go.mod and go.sum) are read only from regular files the tree digest binds.
// homeTreeDigest binds a symlink by its link text, so a read that follows a
// link in the home reads content the tree binding does not cover.

// linkHome is a home whose module-root inputs are regular files, plus a
// directory outside it that a test links into the home.
func linkHome(t *testing.T) (home, outside string) {
	t.Helper()
	home, outside = t.TempDir(), t.TempDir()
	for path, body := range map[string]string{
		moduleRootsManifest: "tools/desk\n",
		"tools/desk/go.mod": "module example.com/desk\n\ngo 1.27.0\n",
		"tools/desk/go.sum": "",
	} {
		p := filepath.Join(home, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		putFile(t, p, body)
	}
	return home, outside
}

// relink replaces the home-relative path rel with a symlink to target.
func relink(t *testing.T, home, rel, target string) {
	t.Helper()
	p := filepath.Join(home, filepath.FromSlash(rel))
	if err := os.RemoveAll(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
}

// regression: F-modroots-link-read
// TestModRootsHomeLinks: a module-roots manifest, a directory above it, or a
// root's go.mod or go.sum that is a symlink is refused at every home read,
// before any of the linked content is used. A home with regular files, or with
// no manifest, reads as before.
func TestModRootsHomeLinks(t *testing.T) {
	const marker = "outside/only-root"
	mc := &receiptModuleCache{Roots: []string{"tools/desk"}}

	t.Run("regular", func(t *testing.T) {
		home, _ := linkHome(t)
		roots, listed, err := homeModuleRoots(home)
		if err != nil || !listed || !slices.Equal(roots, []string{"tools/desk"}) {
			t.Fatalf("regular manifest: roots %v listed %v err %v", roots, listed, err)
		}
		if _, _, err := snapshotModuleRoots(home, roots, filepath.Join(t.TempDir(), "s")); err != nil {
			t.Fatalf("regular go.mod and go.sum: %v", err)
		}
	})
	t.Run("absent", func(t *testing.T) {
		home := t.TempDir()
		if _, listed, err := homeModuleRoots(home); listed || err != nil {
			t.Fatalf("no manifest: listed %v err %v", listed, err)
		}
		if err := moduleCacheRequirementProblem(home, nil); err != nil {
			t.Fatalf("no manifest and no module cache: %v", err)
		}
	})
	for _, tc := range []struct{ name, rel, file string }{
		{"manifest", moduleRootsManifest, "roots.txt"},
		{"manifest dir", "images", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, outside := linkHome(t)
			target := filepath.Join(outside, "roots.txt")
			if tc.file == "" {
				target = filepath.Join(outside, "images")
				if err := os.MkdirAll(filepath.Join(target, "verify-runner"), 0o755); err != nil {
					t.Fatal(err)
				}
				putFile(t, filepath.Join(target, "verify-runner", "go-module-roots.txt"), marker+"\n")
			} else {
				putFile(t, target, marker+"\n")
			}
			relink(t, home, tc.rel, target)
			err := moduleCacheRequirementProblem(home, mc)
			if err == nil || strings.Contains(err.Error(), "only-root") || !strings.Contains(err.Error(), "symlink") {
				t.Errorf("container and close steps: err %v; want a symlink refusal, not a roots comparison against the linked manifest", err)
			}
			if _, err := prepareModuleCache(home, filepath.Join(t.TempDir(), "c"), []string{"example"}, "", nil); err == nil || strings.Contains(err.Error(), "only-root") || !strings.Contains(err.Error(), "symlink") {
				t.Errorf("open step: err %v; want a symlink refusal", err)
			}
		})
	}
	for _, f := range moduleRootFiles {
		t.Run(f, func(t *testing.T) {
			home, outside := linkHome(t)
			target := filepath.Join(outside, f)
			putFile(t, target, "module example.com/desk\n\ngo 1.27.0\n")
			relink(t, home, "tools/desk/"+f, target)
			if _, _, err := snapshotModuleRoots(home, []string{"tools/desk"}, filepath.Join(t.TempDir(), "s")); err == nil || !strings.Contains(err.Error(), "symlink") {
				t.Errorf("open step snapshot: err %v; want a symlink refusal", err)
			}
			if err := publicAssayReceiptProblem(home, []string{"tools/desk"}, nil); err == nil || !strings.Contains(err.Error(), "symlink") {
				t.Errorf("container and close steps: err %v; want a symlink refusal", err)
			}
		})
	}
}

// homeInputReads returns "file: func" for every read of a home module-root
// input outside modcachehome.go: a call to os.ReadFile, os.Open, os.OpenFile
// or bakedModuleRoots whose arguments derive (through assignments and range
// variables in the same function) from moduleRootsManifest or moduleRootFiles.
func homeInputReads(t *testing.T, files map[string]string) []string {
	t.Helper()
	sinks := map[string]bool{"os.ReadFile": true, "os.Open": true, "os.OpenFile": true, "bakedModuleRoots": true}
	var stray []string
	fset := token.NewFileSet()
	for name, src := range files {
		if name == "modcachehome.go" {
			continue
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			tainted := map[string]bool{"moduleRootsManifest": true, "moduleRootFiles": true}
			mentions := func(n ast.Node) bool {
				hit := false
				ast.Inspect(n, func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok && tainted[id.Name] {
						hit = true
					}
					return !hit
				})
				return hit
			}
			flagged := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					for _, r := range n.Rhs {
						if mentions(r) {
							for _, l := range n.Lhs {
								if id, ok := l.(*ast.Ident); ok {
									tainted[id.Name] = true
								}
							}
						}
					}
				case *ast.RangeStmt:
					if mentions(n.X) {
						for _, v := range []ast.Expr{n.Key, n.Value} {
							if id, ok := v.(*ast.Ident); ok {
								tainted[id.Name] = true
							}
						}
					}
				case *ast.CallExpr:
					callee := callName(n)
					if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
						if x, ok := sel.X.(*ast.Ident); ok {
							callee = x.Name + "." + sel.Sel.Name
						}
					}
					if sinks[callee] && !flagged {
						for _, a := range n.Args {
							if mentions(a) {
								stray = append(stray, name+": "+fn.Name.Name)
								flagged = true
								break
							}
						}
					}
				}
				return true
			})
		}
	}
	slices.Sort(stray)
	return stray
}

// regression: F-modroots-link-read
// TestHomeInputsReadOnce is the class guard: every read of the home's
// module-roots manifest or a root's go.mod or go.sum goes through
// modcachehome.go, which refuses a link. The planted file adds a second
// manifest reader and a second go.mod reader that follow links.
func TestHomeInputsReadOnce(t *testing.T) {
	if stray := homeInputReads(t, modSources(t)); len(stray) > 0 {
		t.Fatalf("a home module-root input read that follows links: %v", stray)
	}
	planted := map[string]string{"planted.go": "package main\nimport (\"os\"; \"path/filepath\")\n" +
		"func rootsAgain(home string) { p := filepath.Join(home, moduleRootsManifest); _, _ = bakedModuleRoots(p) }\n" +
		"func modAgain(dir string) { for _, f := range moduleRootFiles { _, _ = os.ReadFile(filepath.Join(dir, f)) } }\n"}
	want := []string{"planted.go: modAgain", "planted.go: rootsAgain"}
	if stray := homeInputReads(t, planted); !slices.Equal(stray, want) {
		t.Fatalf("guard blind to a planted second reader:\n got %q\nwant %q", stray, want)
	}
}
