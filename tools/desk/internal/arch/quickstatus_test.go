package arch_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// quickStatusCallers lists the non-test Go files below root that name QuickDirtyPorcelain.
func quickStatusCallers(root string) (files []string, err error) {
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name := d.Name(); d.IsDir() && path != root && (name == "testdata" || name == "vendor" || name == "node_modules" || strings.HasPrefix(name, ".")) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		found := false
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			found = found || ok && sel.Sel.Name == "QuickDirtyPorcelain"
			return !found
		})
		if found {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files, err
}

// gitcore's QuickDirtyPorcelain leaves out what is in an ignored folder, so a tool that deletes or
// moves a checkout (deskwt, cellctl) must not ask it. Only deskinbox's gate, which reads, may.
// regression: #10501
func TestQuickStatusIsForTheGateOnly(t *testing.T) {
	const gate = "cmd/deskinbox/gatecheckout.go"
	root, prefix := moduleRoot(t), ""
	if repo, ok := repoRoot(root); ok {
		root, prefix = repo, "tools/desk/"
	}
	got, err := quickStatusCallers(root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, " ") != prefix+gate {
		t.Errorf("QuickDirtyPorcelain is used in %v, want only %s: no deletion may rest on it, use DirtyPorcelain", got, prefix+gate)
	}

	// Positive control: a call and a method value are both found.
	plant := t.TempDir()
	for name, body := range map[string]string{
		"cmd/deskwt/a.go":  "func f(r *gitcore.Repo) { _, _ = r.QuickDirtyPorcelain() }",
		"cmd/cellctl/b.go": "var status = (*gitcore.Repo).QuickDirtyPorcelain",
		"cmd/other/c.go":   "func f(r *gitcore.Repo) { _, _ = r.DirtyPorcelain() }",
	} {
		p := filepath.Join(plant, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package p\n"+body+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := quickStatusCallers(plant); err != nil || strings.Join(got, " ") != "cmd/cellctl/b.go cmd/deskwt/a.go" {
		t.Errorf("positive control: %v, %v", got, err)
	}
}
