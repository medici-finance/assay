package gate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/cards"
)

// The guide lists every reason that the code can give, and no other.
func TestCodesAreListed(t *testing.T) {
	var listed []string
	given := []string{cards.Yours, sentBack, noAnswer, changed, withWords, tooEarly, elsewhere} // by name, not spelled out in the call
	for _, c := range Codes {
		listed = append(listed, strings.Fields(c.Names)...)
	}
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*ast.File{}
	for _, name := range names {
		if files[name], err = parser.ParseFile(token.NewFileSet(), name, nil, 0); err != nil {
			t.Fatal(err)
		}
	}
	text := func(e ast.Expr) string {
		l, ok := e.(*ast.BasicLit)
		if !ok || l.Kind != token.STRING {
			return ""
		}
		s, _ := strconv.Unquote(l.Value)
		return s
	}
	for name, f := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if f, ok := n.Fun.(*ast.Ident); ok && slices.Contains([]string{"held", "fail", "unknown"}, f.Name) {
					given = append(given, text(n.Args[0]))
				} else if s, ok := n.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "needHuman" {
					given = append(given, text(n.Args[1]))
				} else if ok && s.Sel.Name == "signOff" {
					given = append(given, text(n.Args[0]))
				}
			case *ast.KeyValueExpr:
				if k, ok := n.Key.(*ast.Ident); ok && k.Name == "Rule" && strings.HasPrefix(text(n.Value), "gate-") {
					given = append(given, strings.TrimPrefix(text(n.Value), "gate-"))
				}
			}
			return true
		})
	}
	slices.Sort(listed)
	slices.Sort(given)
	given = slices.DeleteFunc(slices.Compact(given), func(c string) bool { return c == "" })
	if !slices.Equal(listed, given) {
		for _, c := range given {
			if !slices.Contains(listed, c) {
				t.Errorf("%s is not in Codes", c)
			}
		}
		for i, c := range listed {
			if !slices.Contains(given, c) || i > 0 && listed[i-1] == c {
				t.Errorf("Codes lists %s, which the gate does not give, or lists it twice", c)
			}
		}
	}
}

// Only these are about everything, and so stop the step of every brief.
func TestWhatIsAboutTheWholeChange(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "transitions.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if s, ok := call.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "whole" {
			if at, ok := call.Args[0].(*ast.BasicLit); ok && at.Value == `""` {
				got = append(got, call.Args[1].(*ast.CallExpr).Args[0].(*ast.BasicLit).Value)
			}
		}
		return true
	})
	slices.Sort(got)
	if want := []string{`"change-unread"`, `"conversion"`, `"history-unread"`, `"no-base"`}; !slices.Equal(got, want) {
		t.Errorf("about the whole change: %v, want %v", got, want)
	}
}
