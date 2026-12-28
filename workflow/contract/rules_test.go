package contract

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// Every rule tag declared in this package is listed once, and nothing else is.
func TestRulesListsEveryRule(t *testing.T) {
	listed := map[string]int{}
	for _, r := range rules {
		listed[r.Tag]++
	}
	declared := 0
	for _, name := range []string{"pattern.go", "instance.go", "runtimeresource.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			vs, ok := n.(*ast.ValueSpec)
			if !ok || !strings.HasPrefix(vs.Names[0].Name, "rule") || len(vs.Values) == 0 {
				return true
			}
			tag, err := strconv.Unquote(vs.Values[0].(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			declared++
			if listed[tag] != 1 {
				t.Errorf("rule %q is listed %d times", tag, listed[tag])
			}
			return true
		})
	}
	if declared != len(rules) {
		t.Errorf("%d rules declared, %d listed", declared, len(rules))
	}
}
