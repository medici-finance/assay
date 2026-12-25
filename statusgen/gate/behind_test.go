package gate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A commit of the verifier vouches for the content it wrote, and for nothing that has the same name.
func TestASignedCommitVouchesForItsContentOnly(t *testing.T) {
	for name, c := range map[string]struct {
		code string
		do   func(w *world, src string) // after the verifier wrote src, or whatever it touched
	}{
		"its own record": {"", func(w *world, src string) { w.push(verifier, src) }},
		"another content under the name": {"actor-forged", func(w *world, src string) {
			c := w.push(verifier, src)
			c.Wrote[0].Blob = "the genuine one"
			delete(w.Git.Records, written(src))
			w.Git.Records[c.Wrote[0]] = c
			w.push(builder, src)
		}},
		"the name in another brief": {"actor-forged", func(w *world, src string) {
			w.push(verifier, strings.Replace(src, "/1/", "/2/", 1))
			w.push(builder, src)
		}},
		"the verifier took it away": {"actor-forged", func(w *world, src string) {
			w.push(builder, src)
			gone := w.push(verifier, src)
			gone.Wrote, gone.Gone = nil, []tree.Written{written(src)}
			w.push(builder, src)
		}},
		"only taken away": {"event-unlanded", func(w *world, src string) {
			gone := w.push(verifier, src)
			gone.Wrote, gone.Gone = nil, []tree.Written{written(src)}
			delete(w.Git.Records, written(src))
		}},
	} {
		for _, inChange := range []bool{false, true} {
			t.Run(name+", in a change: "+strconv.FormatBool(inChange), func(t *testing.T) {
				w := newWorld()
				b := w.brief("1", nil)
				w.deliver(b, builder)
				e := w.result(b, fact.Pass, w.Git.Head)
				if inChange {
					w = w.branch()
					b = w.ByID["x/1"]
				}
				e.V, e.Brief, e.Basis, e.At = 1, b.ID, fact.Recorded, w.at(w.n)
				e.Src = "docs/streams/x/records/1/late.json"
				e.Blob, e.By.For = written(e.Src).Blob, "ada"
				c.do(w, e.Src)
				b.Events = append(b.Events, e)
				w.fold()
				if c.code == "" {
					allowed(t, w, b.ID, fact.Verified)
				} else {
					refused(t, w, b.ID, fact.Verified, c.code)
				}
			})
		}
	}
}

// Work that no pull request of the merged list explains was made by whoever the forge names, not
// by the address in its commit.
func TestATypedAddressDeliversNothing(t *testing.T) {
	by := func(a fact.Actor) tree.List[tree.Change] {
		return tree.Read(tree.Change{Number: 9, Merge: "the last of them", Opener: a})
	}
	for name, c := range map[string]struct {
		code string
		do   func(w *world, s *tree.Signed)
	}{
		"rebased from the author's own":      {"", func(_ *world, s *tree.Signed) { s.Verified, s.Changes = false, by(builder) }},
		"rebased from the verifier's":        {"own-work", func(_ *world, s *tree.Signed) { s.Verified, s.Changes = false, by(verifier) }},
		"made on main by the author":         {"", func(*world, *tree.Signed) {}},
		"typed on main":                      {"actor-unknown", func(_ *world, s *tree.Signed) { s.Verified = false }},
		"signed on main by the verifier":     {"own-work", func(_ *world, s *tree.Signed) { s.Author = verifier }},
		"signed by the verifier in a change": {"own-work", func(_ *world, s *tree.Signed) { s.Author, s.Changes = verifier, by(verifier) }},
		"opened by nobody known":             {"actor-unknown", func(_ *world, s *tree.Signed) { s.Changes = by(fact.Actor{Login: "ghost"}) }},
		"its pull requests not read":         {"actor-unknown", func(_ *world, s *tree.Signed) { s.Changes = tree.List[tree.Change]{} }},
		"not read":                           {"actor-unknown", func(w *world, s *tree.Signed) { delete(w.Forge.Commits, s.SHA) }},
		"without a forge":                    {"forge-unread", func(w *world, _ *tree.Signed) { w.Forge = nil }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			m := w.merge(b, builder)
			delete(w.Forge.PRs, m.PR)
			m.PR = 0
			w.Forge.Commits[m.Hash].Changes = tree.Read[tree.Change]()
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, Merge: m.Hash}}, writer)
			w.pass(b)
			c.do(w, w.Forge.Commits[m.Hash])
			if w.Forge != nil {
				w.Forge.PRs[9] = &tree.PR{Number: 9, Comments: tree.Read[tree.Comment]()}
			}
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}
}

// The pull request that delivered is the builder's. Whoever else brought work into its branch, with a
// pull request of their own and under a typed address, wrote the delivery too.
func TestWorkBroughtIntoTheBranch(t *testing.T) {
	opened := func(by fact.Actor, merge string) tree.List[tree.Change] {
		return tree.Read(tree.Change{Number: 5, Merge: merge, Opener: by})
	}
	for name, c := range map[string]struct {
		code string
		do   func(w *world, inner *tree.Signed) // what the forge says about the commit from inside
	}{
		"the builder's own":                   {"", func(*world, *tree.Signed) {}},
		"a side pull request of a stranger":   {"", func(_ *world, s *tree.Signed) { s.Changes = opened(ada, "side") }},
		"a side pull request of the verifier": {"own-work", func(_ *world, s *tree.Signed) { s.Changes = opened(verifier, "side") }},
		"the verifier's, squashed":            {"own-work", func(_ *world, s *tree.Signed) { s.Changes = opened(verifier, s.SHA) }},
		"a stranger's squash of the verifier's work": {"own-work", func(w *world, s *tree.Signed) {
			s.Changes = opened(ada, s.SHA)
			s.Parts = tree.Read(tree.Signed{SHA: "deep", Author: builder})
			w.Forge.Commits["deep"] = &tree.Signed{SHA: "deep", Author: builder, Changes: opened(verifier, "another")}
		}},
		"only the list of merges tells": {"own-work", func(w *world, s *tree.Signed) {
			w.Forge.PRs[5] = &tree.PR{Number: 5, Comments: tree.Read[tree.Comment](), State: "closed", Merge: s.SHA, Author: verifier, MergedAt: t0}
		}},
		"its parts not read":         {"actor-unknown", func(_ *world, s *tree.Signed) { s.Changes = opened(ada, s.SHA) }},
		"its pull requests not read": {"actor-unknown", func(_ *world, s *tree.Signed) { s.Changes = tree.List[tree.Change]{} }},
		"on none":                    {"actor-unknown", func(_ *world, s *tree.Signed) { s.Changes = tree.Read[tree.Change]() }},
		"not read":                   {"actor-unknown", func(w *world, s *tree.Signed) { delete(w.Forge.Commits, s.SHA) }},
	} {
		for _, squashed := range []bool{true, false} {
			if squashed && name == "only the list of merges tells" {
				continue // a part of a squash is not in the history
			}
			t.Run(name+", squashed: "+strconv.FormatBool(squashed), func(t *testing.T) {
				w := newWorld()
				b := w.brief("1", nil)
				m := w.deliver(b, builder)
				parts, _ := w.Forge.Commits[m.Hash].Parts.All()
				inner := w.Forge.Commits[parts[0].SHA]
				if !squashed { // a merge commit, and the commit is there to see
					x := &tree.Commit{Hash: inner.SHA, Author: builder, Code: true, Parents: m.Parents}
					w.Git.ByHash[x.Hash] = x
					m.Parents = append(m.Parents, x.Hash)
					delete(w.Forge.Commits, m.Hash)
				}
				w.pass(b)
				c.do(w, inner)
				if c.code == "" {
					allowed(t, w, b.ID, fact.Verified)
				} else {
					refused(t, w, b.ID, fact.Verified, c.code)
				}
			})
		}
	}
}

// GitHub signs a squash for its opener, whoever wrote the parts. One that it ties to no pull request
// looks like a commit the opener made, unless it is on main itself and no known merge made it.
func TestASquashThatTheForgeDoesNotName(t *testing.T) {
	for name, c := range map[string]struct {
		side, listed, unread bool
		code                 string
	}{
		"made on main":                        {code: ""},
		"made on main, the list was not read": {unread: true, code: "runner-unread"},
		"made on main by a merge in the list": {listed: true, code: "runner-unconfirmed"},
		"on a side branch":                    {side: true, code: "runner-unconfirmed"},
		"on a side branch, in the list":       {side: true, listed: true, code: "runner-unconfirmed"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			main := w.Git.Head
			w.pass(b)
			s := w.Git.ByHash[w.Git.Head]
			if c.side {
				m := w.push(ada)
				m.Parents = []string{main, s.Hash}
			}
			if c.listed {
				w.Forge.PRs[77] = &tree.PR{Number: 77, Comments: tree.Read[tree.Comment](), State: "closed", Merge: s.Hash, Author: verifier, MergedAt: s.At}
			}
			if c.unread {
				w.Forge.Missing = map[string]string{"prs": "the forge did not answer"}
			}
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}
}

// Nothing is decided by a digest that one person could find two texts for.
func TestDigestsAreLongEnough(t *testing.T) {
	const least = 40 // hex characters
	e := fact.Event{V: 1, Kind: fact.KNote, Note: "x"}
	name := strings.TrimSuffix(e.FileName(), ".json")
	for what, d := range map[string]string{
		"digest": fact.Digest("x"), "text": fact.Sum([]byte("x")), "check": testCheck("1").Hash(), "checks": ChecksDigest([]fact.Check{testCheck("1")}),
		"hold": tree.Hold{ID: "a"}.Digest(), "holds": tree.HoldsDigest([]tree.Hold{{ID: "a"}}), "record": recordDigest(&e),
		"file name": name[strings.LastIndexByte(name, '-')+1:], "neighbour": strings.TrimPrefix(fact.Beside{Repo: "a"}.Sealed().Seal, "sha256:"),
	} {
		if len(d) < least || strings.Trim(d, "0123456789abcdef") != "" {
			t.Errorf("%s: %q is too short", what, d)
		}
	}

	// A shortened id is for people to read: it stands in no comparison and names nothing.
	shortened := func(e ast.Expr) bool {
		s, ok := e.(*ast.SliceExpr)
		if !ok || s.High == nil || s.Low != nil {
			return false
		}
		n, ok := s.High.(*ast.BasicLit)
		if !ok || n.Kind != token.INT {
			return false
		}
		size, _ := strconv.Atoi(n.Value)
		of := ""
		switch x := s.X.(type) {
		case *ast.CallExpr:
			switch f := x.Fun.(type) {
			case *ast.SelectorExpr:
				of = f.Sel.Name
			case *ast.Ident:
				of = f.Name
			}
		case *ast.SelectorExpr:
			of = x.Sel.Name
		case *ast.Ident:
			of = x.Name
		}
		of = strings.ToLower(of)
		for _, w := range []string{"hash", "sha", "commit", "digest", "sum", "merge", "blob", "head"} {
			if strings.Contains(of, w) {
				return size < least
			}
		}
		return false
	}
	// The one exception, "cr1-" and sum[:12] in board/eligibility.go: deskdispatch and the dispatch
	// record take exactly 24 hex digits. It is only recorded: what may start is decided from the
	// delivery, the check and the run themselves, and nothing compares or computes it again. A program
	// that ever compares it needs the full length.
	receipt := func(n *ast.BinaryExpr) ast.Expr {
		form, ok := n.X.(*ast.BasicLit)
		call, isCall := n.Y.(*ast.CallExpr)
		if !ok || !isCall || n.Op != token.ADD || form.Value != `"cr1-"` || len(call.Args) != 1 {
			return nil
		}
		s, ok := call.Args[0].(*ast.SliceExpr)
		if !ok {
			return nil
		}
		of, isName := s.X.(*ast.Ident)
		if n, ok := s.High.(*ast.BasicLit); !ok || n.Value != "12" || !isName || of.Name != "sum" {
			return nil
		}
		return s
	}
	seen, receipts := 0, 0
	for _, dir := range []string{"fact", "tree", "gate", "rules", "record", "forge", "convert", "author", "cli", "runner", "board", "cards"} {
		files, err := filepath.Glob(filepath.Join("..", dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range files {
			if strings.HasSuffix(p, "_test.go") {
				continue
			}
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			set := token.NewFileSet()
			f, err := parser.ParseFile(set, p, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			seen++
			var allowed ast.Expr
			bad := func(e ast.Expr) {
				if e != allowed && shortened(e) {
					t.Errorf("%s: something is decided by the start of a digest", set.Position(e.Pos()))
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.BinaryExpr:
					if r := receipt(n); r != nil && filepath.ToSlash(p) == "../board/eligibility.go" {
						allowed = r
						receipts++
					}
					if n.Op != token.ADD { // joined to a text for people
						bad(n.X)
						bad(n.Y)
					}
				case *ast.IndexExpr:
					bad(n.Index)
				case *ast.KeyValueExpr:
					bad(n.Key)
				case *ast.SwitchStmt:
					if n.Tag != nil {
						bad(n.Tag)
					}
				case *ast.CallExpr:
					if s, ok := n.Fun.(*ast.SelectorExpr); ok {
						switch s.Sel.Name {
						case "HasPrefix", "HasSuffix", "Contains", "EqualFold", "Equal", "Compare", "EncodeToString", "Index", "CutPrefix":
							for _, a := range n.Args {
								bad(a)
							}
						}
					}
				}
				return true
			})
		}
	}
	if seen < 30 {
		t.Errorf("only %d files were looked at", seen)
	}
	if receipts != 1 {
		t.Errorf("the one digest of a handoff that may be short was found %d times", receipts)
	}
}
