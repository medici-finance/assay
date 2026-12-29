package tree

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// known are the lists that come whole with what holds them, each with why that is so.
var known = map[string]string{
	"Forge.PRs":     "an area; ListPRs says whether it is whole",
	"Forge.Issues":  "an area; ListIssues says whether it is whole",
	"Forge.Missing": "what was not read",
	"Forge.Commits": "read one by one; Missing names each that was not",
	"Forge.Down":    "what was not read",
	"Forge.Tips":    "read one by one; a branch without an entry is one whose commit was not read",
	"PR.Labels":     "part of the answer that gives the title",
	"PR.Briefs":     "read from the body; BodyRead says whether its edits are known",
	"Issue.Labels":  "part of the answer that gives the title",

	"Forge.Elsewhere": "no entry is a repository that was not read, and each entry has Lists",
}

// Every list the forge gives must be able to say that nobody read it.
func TestForgeListsSayWhetherTheyWereRead(t *testing.T) {
	var missed []string
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(x reflect.Type) {
		if x.Kind() == reflect.Slice || x.Kind() == reflect.Map || x.Kind() == reflect.Pointer {
			walk(x.Elem())
			return
		}
		if x.Kind() != reflect.Struct || seen[x] {
			return
		}
		seen[x] = true
		if strings.HasPrefix(x.Name(), "List[") {
			f, _ := x.FieldByName("items")
			walk(f.Type)
			return
		}
		for i := range x.NumField() {
			f := x.Field(i)
			if name := x.Name() + "." + f.Name; f.Type.Kind() == reflect.Slice || f.Type.Kind() == reflect.Map {
				if known[name] == "" {
					missed = append(missed, name)
				}
			}
			if x.PkgPath() == reflect.TypeFor[Forge]().PkgPath() {
				walk(f.Type)
			}
		}
	}
	walk(reflect.TypeFor[Forge]())
	if len(missed) > 0 {
		t.Errorf("make these a List, an empty one looks like an unread one: %v", missed)
	}
	if len(seen) < 8 {
		t.Errorf("the walk saw only %d types", len(seen))
	}
}

func TestListKeepsWhetherItWasRead(t *testing.T) {
	type box struct{ L List[string] }
	for name, c := range map[string]struct {
		box  box
		json string
	}{
		"not read": {box{}, `{"L":null}`},
		"empty":    {box{Read[string]()}, `{"L":[]}`},
		"items":    {box{Read("a", "b")}, `{"L":["a","b"]}`},
	} {
		raw, err := json.Marshal(c.box)
		if err != nil || string(raw) != c.json {
			t.Errorf("%s: %s, %v", name, raw, err)
		}
		back := box{Read("old")}
		if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(back, c.box) {
			t.Errorf("%s came back as %+v, %v", name, back, err)
		}
	}
	var none box
	if err := json.Unmarshal([]byte(`{}`), &none); err != nil {
		t.Fatal(err)
	}
	if _, read := none.L.All(); read {
		t.Error("a list the file does not have counts as read")
	}
	if err := json.Unmarshal([]byte(`{"L":"x"}`), &none); err == nil {
		t.Error("a list that is none was read")
	}
}

// takers finds where a file takes a list of the forge and drops the word on whether it was read.
// Whoever has a good reason writes it on the same line.
func takers(fset *token.FileSet, file *ast.File) (out []string) {
	reasons := map[int]bool{}
	for _, g := range file.Comments {
		for _, c := range g.List {
			reasons[fset.Position(c.Pos()).Line] = true
		}
	}
	area := func(x ast.Expr) bool {
		s, ok := x.(*ast.SelectorExpr)
		return ok && (s.Sel.Name == "PRs" || s.Sel.Name == "Issues")
	}
	add := func(n ast.Node, what string) { out = append(out, fset.Position(n.Pos()).String()+": "+what) }
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.RangeStmt:
			if area(n.X) {
				add(n, "ranges over an area; use ListPRs or ListIssues")
			}
		case *ast.CallExpr:
			s, _ := n.Fun.(*ast.SelectorExpr)
			if s == nil || !slices.ContainsFunc(n.Args, area) {
				return true
			}
			if pkg, _ := s.X.(*ast.Ident); pkg != nil && pkg.Name == "maps" {
				add(n, "ranges over an area; use ListPRs or ListIssues")
			}
		case *ast.AssignStmt:
			if len(n.Lhs) != 2 || len(n.Rhs) != 1 {
				return true
			}
			call, _ := n.Rhs[0].(*ast.CallExpr)
			last, _ := n.Lhs[1].(*ast.Ident)
			if call == nil || last == nil || last.Name != "_" {
				return true
			}
			s, _ := call.Fun.(*ast.SelectorExpr)
			if s != nil && slices.Contains([]string{"All", "ListPRs", "ListIssues"}, s.Sel.Name) && !reasons[fset.Position(n.Pos()).Line] {
				add(n, "drops whether the list was read")
			}
		}
		return true
	})
	return out
}

func TestNoReadIsTakenForGranted(t *testing.T) {
	fset, files := token.NewFileSet(), 0
	parse := func(name string, src any) *ast.File {
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, pkg := range []string{"board", "cards", "cli", "convert", "forge", "gate", "intake", "record", "report", "rules", "runner"} {
		err := filepath.WalkDir(filepath.Join("..", pkg), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			files++
			for _, x := range takers(fset, parse(p, nil)) {
				if pkg != "forge" || !strings.Contains(x, "ranges over") { // it fills the areas itself
					t.Error(x)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 40 {
		t.Errorf("only %d files were looked at", files)
	}
	for src, want := range map[string]int{
		"for _, p := range f.PRs { _ = p }":           1,
		"_ = maps.Keys(t.Forge.Issues)":               1,
		"cs, _ := i.Comments.All(); _ = cs":           1,
		"cs, _ = i.Comments.All()":                    1,
		"ps, _ := f.ListPRs() // one is enough":       0,
		"cs, read := i.Comments.All(); use(cs, read)": 0,
	} {
		if got := takers(fset, parse("x.go", "package x\nfunc _() {\n"+src+"\n}\n")); len(got) != want {
			t.Errorf("%s: %v", src, got)
		}
	}
}
