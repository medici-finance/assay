package sandboxtest

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"testing"
)

type outcome struct {
	testing.TB
	did string
}

func (o *outcome) Helper()                  {}
func (o *outcome) Context() context.Context { return context.Background() }
func (o *outcome) Fatalf(string, ...any)    { o.did = "failed" }
func (o *outcome) Skipf(_ string, args ...any) {
	if o.did = "skipped"; len(args) == 1 && args[0] == errNone {
		o.did += " with the reason"
	}
}

var errNone = errors.New("none")

func TestNeed(t *testing.T) {
	for _, c := range []struct {
		set  string
		err  error
		want string
	}{
		{"", nil, ""}, {"", errNone, "skipped with the reason"},
		{Required, nil, ""}, {Required, errNone, "failed"},
		{"yes", nil, "failed"}, {"yes", errNone, "failed"},
	} {
		t.Setenv(Var, c.set)
		o := &outcome{TB: t}
		if Need(o, func(context.Context) error { return c.err }); o.did != c.want {
			t.Errorf("%s=%q, sandbox %v: %q, want %q", Var, c.set, c.err, o.did, c.want)
		}
	}
}

// others are the tests that skip for a cause of their own.
var others = map[string]string{
	"runner.TestSealedRefusesANetwork": "it needs a network to refuse",

	"runner.TestContainerLive":               "it needs an image",
	"runner.TestTheFloorHidesNoOtherFailure": "the script is for Linux and macOS",
	"cli.TestInsidePod":                      "it is a part of other tests",
	"cli.asRole":                             "the stand-ins are shell scripts",
	"cli.halves":                             "the stand-ins are shell scripts",
	"cli.TestClaimBridge":                    "the stand-ins are shell scripts",
	"cli.atTerminal":                         "it needs a terminal",
}

func TestNoOtherTestSkipsForWantOfASandbox(t *testing.T) {
	seen := map[string]bool{}
	needed := map[string]int{}
	for _, pkg := range []string{"runner", "cli"} {
		files, err := filepath.Glob(filepath.Join("..", "..", pkg, "*_test.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no tests of %s: %v", pkg, err)
		}
		for _, name := range files {
			f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok {
					continue
				}
				who := pkg + "." + fn.Name.Name
				ast.Inspect(fn, func(n ast.Node) bool {
					s, ok := n.(*ast.SelectorExpr)
					switch {
					case !ok:
					case slices.Contains([]string{"Skip", "Skipf", "SkipNow"}, s.Sel.Name):
						if seen[who] = true; others[who] == "" {
							t.Errorf("%s skips by itself: use sandboxtest.Need, or say here why it skips", who)
						}
					case s.Sel.Name == "Need":
						needed[pkg]++
					}
					return true
				})
			}
		}
		if needed[pkg] == 0 {
			t.Errorf("%s never asks for a sandbox", pkg)
		}
	}
	for who := range others {
		if !seen[who] {
			t.Errorf("%s does not skip any more", who)
		}
	}
}
