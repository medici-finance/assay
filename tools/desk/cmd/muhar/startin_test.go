package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// dirAssignments returns "file:line" for every assignment to a `.Dir` field in
// the parsed file f outside func startIn. startIn is the one place a command's
// working directory is set: it also sets PWD, which os/exec leaves as the
// parent's own whenever Env is explicit. A command given a Dir any other way,
// with an explicit Env, makes the go command name the tree by its physical
// path; under a symlinked TMPDIR that misses every overlay key muhar built
// from the symlinked one, and a schemata build runs pristine (#7819, #8092).
func dirAssignments(fset *token.FileSet, f *ast.File) []string {
	var hits []string
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "startIn" {
			continue
		}
		ast.Inspect(d, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for _, l := range as.Lhs {
				if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == "Dir" {
					p := fset.Position(as.Pos())
					hits = append(hits, filepath.Base(p.Filename)+":"+strconv.Itoa(p.Line))
				}
			}
			return true
		})
	}
	return hits
}

// Every command this package starts, tests included, gets its working
// directory from startIn, so none can see the tree by a different path from
// the one muhar built its overlay from.
// regression: #8092
func TestCmdDirOnlyViaStartIn(t *testing.T) {
	// Positive control: the guard must flag a planted direct assignment, or a
	// matcher that stopped matching would report the package clean.
	const plant = "package p\n\nimport \"os/exec\"\n\nfunc f() {\n\tc := exec.Command(\"go\")\n\tc.Dir = \"x\"\n\tc.Dir, c.Env = \"y\", nil\n}\n\n" +
		"func startIn(cmd *exec.Cmd, dir string) {\n\tcmd.Dir = dir\n}\n"
	pset := token.NewFileSet()
	pf, err := parser.ParseFile(pset, "plant.go", plant, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(dirAssignments(pset, pf), " "); got != "plant.go:7 plant.go:8" {
		t.Fatalf("positive control: guard flagged %q, want %q", got, "plant.go:7 plant.go:8")
	}

	paths, err := filepath.Glob("*.go")
	if err != nil || len(paths) == 0 {
		t.Fatalf("could not list the package sources: %v", err)
	}
	var hits []string
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		hits = append(hits, dirAssignments(fset, f)...)
	}
	sort.Strings(hits)
	if len(hits) > 0 {
		t.Fatalf("a command's Dir is set outside startIn (use startIn(cmd, dir) after setting Env): %s", strings.Join(hits, ", "))
	}
}
