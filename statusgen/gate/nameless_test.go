package gate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// No sentence of the board, the lint or a plan is put together with a login: fact.Actor.Called names an
// app, and says of a person only that it was one. What a command answers to whoever runs it is no such
// page, and neither is a card, which stands beside the names on the forge.
func TestNoSentenceIsMadeWithALogin(t *testing.T) {
	apart := map[string]bool{"cli": true, "cards": true, "forge": true, "main.go": true}
	seen := 0
	err := filepath.WalkDir("..", func(name string, d fs.DirEntry, err error) error {
		part, _, _ := strings.Cut(strings.TrimPrefix(filepath.ToSlash(name), "../"), "/")
		if err != nil || apart[part] || d.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return err
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			return err
		}
		seen++
		for _, at := range loginsInText(f) {
			t.Errorf("%s: a login in a sentence; say it with Called", set.Position(at))
		}
		return nil
	})
	if err != nil || seen < 100 {
		t.Fatalf("%d files read: %v", seen, err)
	}

	for code, want := range map[string]int{
		`"by " + e.By.Login`: 1, `say("%s did", who.login)`: 1, `fmt.Sprintf("%s", cmp.Or(a.Login, "nobody"))`: 1, `"a" + b + ("c" + x.Login)`: 1,
		`strings.EqualFold(a.Login, "ada")`: 0, `a.Login == "ada"`: 0, `"by " + a.Called()`: 0, `m[a.Login]`: 0, `say("%s", pick(func() bool { return a.Login == "x" }))`: 0,
		`func() { x := a.Login }`: 1, `func() { x = cmp.Or(a.Login, "nobody") }`: 1, `func() { x := find(a.Login) }`: 0, `func() { a.Login = x }`: 0,
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\nvar _ = "+code, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(loginsInText(f)); got != want {
			t.Errorf("%s: %d, want %d", code, got, want)
		}
	}
}

// loginsInText are the places where a login goes into a text: added to a string, given to a call
// whose first text has a verb for it, or put into a variable, to be said later.
func loginsInText(f *ast.File) (out []token.Pos) {
	found := map[token.Pos]bool{}
	text := func(e ast.Node, has func(string) bool) bool {
		ok := false
		ast.Inspect(e, func(n ast.Node) bool {
			l, is := n.(*ast.BasicLit)
			ok = ok || is && l.Kind == token.STRING && has(l.Value)
			_, call := n.(*ast.CallExpr)
			return !call
		})
		return ok
	}
	logins := func(e ast.Node) {
		ast.Inspect(e, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BinaryExpr:
				return n.Op == token.ADD
			case *ast.FuncLit, *ast.IndexExpr:
				return false
			case *ast.CallExpr:
				s, ok := n.Fun.(*ast.SelectorExpr)
				return !ok || s.Sel.Name != "EqualFold"
			case *ast.SelectorExpr:
				if strings.EqualFold(n.Sel.Name, "login") && !found[n.Pos()] {
					found[n.Pos()] = true
					out = append(out, n.Pos())
				}
			}
			return true
		})
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			if n.Op == token.ADD && text(n, func(string) bool { return true }) {
				logins(n)
			}
		case *ast.AssignStmt: // to be said later
			for _, a := range n.Rhs {
				if c, ok := a.(*ast.CallExpr); ok {
					if s, ok := c.Fun.(*ast.SelectorExpr); !ok || s.Sel.Name != "Or" {
						continue
					}
				} else if _, ok := a.(*ast.SelectorExpr); !ok {
					continue
				}
				logins(a)
			}
		case *ast.CallExpr:
			for _, a := range n.Args {
				if text(a, func(s string) bool { return strings.Contains(s, "%") }) {
					for _, a := range n.Args {
						logins(a)
					}
				}
			}
		}
		return true
	})
	return out
}

// And of the reasons that speak of somebody, none says the login of a person, whoever it is about.
func TestAReasonNamesNobodysLogin(t *testing.T) {
	bob, person := fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}, fact.Actor{Login: "eve-login", UID: 99, Kind: "human"}
	late := t0.AddDate(0, 0, 40)
	look := func(name string, rs []Reason, code string) {
		t.Helper()
		if !has(rs, code) { // which looks for a login too
			t.Errorf("%s: %s, want %s", name, codes(rs), code)
		}
	}
	w, b := ready()
	w.Now = t0.AddDate(0, 3, 0)
	w.say(b, ada, "reject x/1").At = late
	look("a no", Decide(w.Tree, b.ID, fact.Done).Reasons, "approval-refused")

	w, b = ready()
	w.approval(b, w.say(b, person, "approve x/1 delivery"), scopeDelivery)
	look("a stranger", Decide(w.Tree, b.ID, fact.Done).Reasons, "not-mapped")

	w, b = ready()
	w.approval(b, w.say(b, fact.Actor{Login: "ada-login", UID: 1, Kind: "human", For: "tool"}, "approve x/1 delivery"), scopeDelivery)
	look("software under a login", Decide(w.Tree, b.ID, fact.Done).Reasons, "not-human")

	w, b = ready()
	w.Config.Humans["bob"] = bob
	reviews := &w.Forge.PRs[b.State.Delivery.Delivery.PR].Reviews
	for who, by := range map[string]fact.Actor{"a person of the roster": {Login: bob.Login, UID: bob.UID}, "the reviewer": {Login: reviewer.Login, UID: reviewer.UID}} { // the forge says no kind here
		*reviews = tree.Read(tree.Review{Author: by, State: "CHANGES_REQUESTED", At: late})
		why := Decide(w.Tree, b.ID, fact.Done).Reasons
		look("changes requested", why, "changes-requested")
		if !slices.ContainsFunc(why, func(r Reason) bool { return strings.HasPrefix(r.Detail, who+" asked for changes") }) {
			t.Errorf("%s: %v", who, why)
		}
	}

	w = newWorld()
	b = w.brief("1", func(b *tree.Brief) { b.Design = "DR-a" })
	w.Now = t0.AddDate(0, 3, 0)
	yes := w.say(b, ada, "approve DR-a")
	w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": "human:ada", "ruling": "https://github.com/" + repo + "/issues/7#issuecomment-" + fmtInt(yes.ID)}}}
	w.say(b, ada, "DR-a: no").At = late
	g := New(w.Tree)
	look("a no to a record", g.ruledBy(&w.Reg.Decisions[0], "ada", ref{repo, 7, yes.ID}), "approval-refused")

	w, b = ready()
	s := New(w.Tree).subject(b)
	e := &fact.Event{By: ada, Run: &fact.Run{}}
	look("not the owner's yes", func() []Reason {
		w.Config.Bless = ada
		w.Config.Humans["bob"] = bob
		w.say(b, bob, "approve x/1 unshown "+recordDigest(e))
		_, why := s.takes(e)
		return why
	}(), "not-owner")
	look("nobody of the roster", s.mayRun(person, ""), "actor-unlisted")
}

func TestCalled(t *testing.T) {
	for want, a := range map[string]fact.Actor{
		"builder[bot]":           builder,
		"a person":               ada,
		"some account":           {Login: "eve-login"},
		"nobody the forge names": {},
	} {
		if got := a.Called(); got != want {
			t.Errorf("%+v: %q, want %q", a, got, want)
		}
	}
	if got := (fact.Actor{UID: 9}).Called(); got != "some account" {
		t.Error(got)
	}
}
