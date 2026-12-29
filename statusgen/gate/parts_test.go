package gate

import (
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The parts of a brief count together, wherever they landed and whoever says that they are parts. What is
// documentation all told finishes no brief about code, and the gate says what is missing.
func TestThePartsCountTogether(t *testing.T) {
	const far = "acme/other"
	covers := func(b *tree.Brief, in string) {
		list, _ := b.Meta["delivery"].([]any)
		b.Meta = map[string]any{"delivery": append(list, map[string]any{"in": in, "covers": "partial"})}
	}
	here := func(w *world, b *tree.Brief, file string) *tree.Commit {
		m := w.merge(b, builder)
		m.Files, m.Code = []string{file}, strings.HasPrefix(file, "src/")
		return m
	}
	part := func(w *world, b *tree.Brief, file string) *tree.Commit {
		m := here(w, b, file)
		covers(b, repo+"#"+strconv.Itoa(m.PR))
		return m
	}
	there := func(w *world, b *tree.Brief, file string) tree.Landing {
		w.n++
		x := tree.Landing{Cite: tree.Cite{Repo: far, PR: w.n}, Hash: "f" + strconv.Itoa(w.n), At: w.at(w.n), Authors: []fact.Actor{builder}, Briefs: []fact.ID{b.ID}, Work: true, Files: []string{file}}
		w.There = append(w.There, x)
		return x
	}
	const code, page = "src/a.go", "docs/a.md"
	for name, c := range map[string]struct {
		land func(w *world, b *tree.Brief)
		want fact.Result
		says string
	}{
		"code, then its pages": {func(w *world, b *tree.Brief) { part(w, b, code); here(w, b, page) }, fact.Pass, ""},
		"the title calls it a part": {func(w *world, b *tree.Brief) {
			here(w, b, code).Subject = "x/1 (partial): the code"
			here(w, b, page)
		}, fact.Pass, ""},
		"the pull request calls itself one": {func(w *world, b *tree.Brief) {
			w.Forge.PRs[here(w, b, code).PR].Title = "x/1 (partial): the code"
			here(w, b, page)
		}, fact.Pass, ""},
		"the code landed elsewhere": {func(w *world, b *tree.Brief) {
			covers(b, "other#"+strconv.Itoa(there(w, b, code).PR))
			here(w, b, page)
		}, fact.Pass, ""},
		"the pages landed elsewhere": {func(w *world, b *tree.Brief) {
			b.Files = append(b.Files, "../other/"+page)
			part(w, b, code)
			there(w, b, page)
		}, fact.Pass, ""},
		"pages all told": {func(w *world, b *tree.Brief) { part(w, b, "docs/b.md"); here(w, b, page) }, fact.Held, "changes only documentation, and the brief names other files"},
		"only parts":     {func(w *world, b *tree.Brief) { part(w, b, code); part(w, b, page) }, fact.Held, "somebody calls them a part"},
		"pages that it does not name": {func(w *world, b *tree.Brief) { part(w, b, code); here(w, b, "docs/b.md") }, fact.Held,
			"none that the brief names under files"},
		"a part has not landed": {func(w *world, b *tree.Brief) { part(w, b, code); covers(b, repo+"#9999"); here(w, b, page) }, fact.Held,
			repo + "#9999 a part of the work, and no landed change of that number names the brief"},
		"a part came later": {func(w *world, b *tree.Brief) { here(w, b, page); part(w, b, code) }, fact.Held, "it did not land before this"},
		"the code was taken back": {func(w *world, b *tree.Brief) {
			m := part(w, b, code)
			here(w, b, page)
			w.SinceBy(func(_ *tree.Brief, at *tree.Commit) (tree.Since, error) {
				if at == m {
					return tree.Since{Undone: "back"}, nil
				}
				return tree.Since{Revision: 1}, nil
			})
		}, fact.Held, "was taken back"},
		"nobody can tell whether it stands": {func(w *world, b *tree.Brief) {
			part(w, b, code)
			here(w, b, page)
			w.SinceBy(nil)
		}, fact.Unknown, "still stands is not known"},
		"nobody read what the part changes": {func(w *world, b *tree.Brief) { part(w, b, code).Files = nil; here(w, b, page) }, fact.Unknown, "changes was not read"},
		"not every commit of the part is there": {func(w *world, b *tree.Brief) {
			m := part(w, b, "docs/b.md")
			m.Parents = append(m.Parents, "nobody has it")
			here(w, b, page)
		}, fact.Unknown, "changes was not read"},
		"not every commit of the last one is there": {func(w *world, b *tree.Brief) {
			part(w, b, code)
			m := here(w, b, page)
			m.Parents = append(m.Parents, "nobody has it")
		}, fact.Unknown, "not every file that it changes was read"},
		"nobody can find a part": {func(w *world, b *tree.Brief) { part(w, b, code); covers(b, "zz#9"); here(w, b, page) }, fact.Unknown,
			"zz#9 a part of the work, and the register here does not say which repository that is"},
		"the brief was taken back with its code": {func(w *world, b *tree.Brief) {
			part(w, b, code)
			w.state(b, fact.Implemented)
			w.state(b, fact.Todo)
			here(w, b, page)
		}, fact.Held, "no part of the work changes anything else"},
		"and new code came": {func(w *world, b *tree.Brief) {
			part(w, b, code)
			w.state(b, fact.Implemented)
			w.state(b, fact.Todo)
			part(w, b, code)
			here(w, b, page)
		}, fact.Pass, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.Reg.Aliases = map[string]tree.Alias{"other": {Repo: far}}
			w.SinceBy(func(*tree.Brief, *tree.Commit) (tree.Since, error) { return tree.Since{Revision: 1}, nil })
			b := w.brief("1", func(b *tree.Brief) { b.Files = []string{code, "../other/" + code, page} })
			c.land(w, b)

			events, _ := Reconcile(w.Tree, writer)
			moved := false
			for _, e := range events {
				moved = moved || e.State != nil && e.State.To == fact.Implemented
			}
			if moved != (c.want == fact.Pass) {
				t.Errorf("the board's job moves it: %v", moved)
			}
			// The same when somebody recorded every landing already.
			for _, m := range w.Git.Delivered[b.ID] {
				w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash, Author: builder}}, writer)
			}
			for _, x := range w.There {
				w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: x.Repo, PR: x.PR, Merge: x.Hash, Author: builder}}, writer)
			}
			v := Decide(w.Tree, b.ID, fact.Implemented)
			if v.Result != c.want || c.says != "" && !strings.Contains(v.Reasons[0].Detail, c.says) {
				t.Errorf("%s %+v, want %s, %s", v.Result, v.Reasons, c.want, c.says)
			}
			got, _, detail := New(w.Tree).Handed(b)
			want := c.want
			if want == fact.Pass && len(w.There) > 0 {
				want = fact.Unknown
			} else if want == fact.Held {
				want = fact.Fail
			}
			if got != want {
				t.Errorf("who builds on it hears %s (%s), want %s", got, detail, want)
			}
		})
	}
}

// The last part under way is asked the same, whenever its commit was made.
func TestTheLastPartUnderWay(t *testing.T) {
	for name, want := range map[string]bool{"src/a.go": true, "docs/b.md": false} {
		w := newWorld()
		w.SinceBy(func(*tree.Brief, *tree.Commit) (tree.Since, error) { return tree.Since{Revision: 1}, nil })
		b := w.brief("1", func(b *tree.Brief) { b.Files = []string{"src/a.go", "docs/a.md"} })
		m := w.merge(b, builder)
		m.Files, m.Code = []string{name}, want
		b.Meta = map[string]any{"delivery": []any{map[string]any{"in": repo + "#" + strconv.Itoa(m.PR), "covers": "partial"}}}
		w = w.branch()
		b = w.ByID[b.ID]
		w.push(builder, "docs/a.md").At = m.At.Add(-1)
		w.add(b, fact.Event{Kind: fact.KDelivery, By: builder, Delivery: &fact.Delivery{Repo: repo}}, builder)
		w.state(b, fact.Implemented)
		w.Git.ByHash[w.Git.Head].At = m.At.Add(-1)
		if v := Decide(w.Tree, b.ID, fact.Implemented); (v.Result == fact.Pass) != want {
			t.Errorf("after %s: %s %+v", name, v.Result, v.Reasons)
		}
	}
}
