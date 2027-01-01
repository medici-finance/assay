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
		"and nobody can tell when that was": {func(w *world, b *tree.Brief) {
			part(w, b, code)
			w.state(b, fact.Implemented)
			w.state(b, fact.Todo)
			delete(w.Git.Records, written(b.Events[len(b.Events)-1].Src))
			here(w, b, page)
		}, fact.Unknown, "landed after the brief was taken back is not known"},
		"the date of a part is wrong": {func(w *world, b *tree.Brief) { part(w, b, code).At = w.at(500); here(w, b, page) }, fact.Pass, ""},
		"all of it landed elsewhere": {func(w *world, b *tree.Brief) {
			b.Files = append(b.Files, "../other/"+page)
			covers(b, "other#"+strconv.Itoa(there(w, b, "docs/b.md").PR))
			covers(b, "other#"+strconv.Itoa(there(w, b, code).PR))
			there(w, b, page)
		}, fact.Pass, ""},
		"a part that only the record names": {func(w *world, b *tree.Brief) {
			m := here(w, b, code)
			m.Subject, m.Briefs, w.Forge.PRs[m.PR].Briefs, w.Git.Delivered[b.ID] = "the code (partial)", nil, nil, nil
			w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: fact.Imported, Delivery: &fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash}}, writer)
			here(w, b, page)
		}, fact.Pass, ""},
		"two parts elsewhere that only the record names": {func(w *world, b *tree.Brief) {
			for _, file := range []string{"docs/b.md", code} {
				covers(b, "other#"+strconv.Itoa(there(w, b, file).PR))
				x := &w.There[len(w.There)-1]
				x.Briefs = nil
				w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: fact.Imported, Delivery: &fact.Delivery{Repo: x.Repo, PR: x.PR, Merge: x.Hash}}, writer)
			}
			here(w, b, page)
		}, fact.Pass, ""},
		"only parts, elsewhere": {func(w *world, b *tree.Brief) { covers(b, "other#"+strconv.Itoa(there(w, b, code).PR)) }, fact.Held, ""},
		"one part elsewhere and one here": {func(w *world, b *tree.Brief) {
			covers(b, "other#"+strconv.Itoa(there(w, b, page).PR))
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
			got := New(w.Tree).Handed(b)
			want := c.want
			if want == fact.Pass && len(w.There) > 0 {
				want = fact.Unknown
			} else if want == fact.Held {
				want = fact.Fail
			}
			if got.Result != want {
				t.Errorf("who builds on it hears %s (%s), want %s", got.Result, got.Detail, want)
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

// What landed for a brief is what names it, and what is on record for it, each once.
func TestWhatLandedForABrief(t *testing.T) {
	const far = "acme/other"
	on := func(w *world, b *tree.Brief, basis fact.Basis, d fact.Delivery) {
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: basis, Delivery: &d}, writer)
	}
	silent := func(w *world, b *tree.Brief) *tree.Commit {
		c := w.merge(b, builder)
		c.Briefs, w.Forge.PRs[c.PR].Briefs, w.Git.Delivered[b.ID] = nil, nil, nil
		return c
	}
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief) int
		want int
	}{
		"nothing":                              {func(*world, *tree.Brief) int { return 0 }, 0},
		"a merge that names it, on record too": {func(w *world, b *tree.Brief) int { return w.deliver(b, builder).PR }, 1},
		"one that only the record names": {func(w *world, b *tree.Brief) int {
			m := silent(w, b)
			on(w, b, fact.Imported, fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash})
			return m.PR
		}, 1},
		"it is on record twice": {func(w *world, b *tree.Brief) int {
			m := silent(w, b)
			on(w, b, fact.Imported, fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash})
			on(w, b, fact.Imported, fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash})
			return m.PR
		}, 1},
		"the record is a guess": {func(w *world, b *tree.Brief) int {
			m := silent(w, b)
			on(w, b, fact.Inferred, fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash})
			return 0
		}, 0},
		"the record names no known merge": {func(w *world, b *tree.Brief) int {
			on(w, b, fact.Imported, fact.Delivery{Repo: repo, PR: 7, Merge: hash(777)})
			on(w, b, fact.Recorded, fact.Delivery{Repo: repo, PR: 7, Merge: hash(777)})
			return 0
		}, 0},
		"elsewhere, not at hand": {func(w *world, b *tree.Brief) int {
			on(w, b, fact.Imported, fact.Delivery{Repo: far, PR: 7, Merge: "f7"})
			on(w, b, fact.Imported, fact.Delivery{Repo: far, PR: 7, Merge: "f7"})
			return 7
		}, 1},
		"elsewhere, and it names the brief": {func(w *world, b *tree.Brief) int {
			w.There = []tree.Landing{{Cite: tree.Cite{Repo: far, PR: 7}, Hash: "f7", At: w.at(1), Authors: []fact.Actor{builder}, Briefs: []fact.ID{b.ID}, Work: true}}
			on(w, b, fact.Imported, fact.Delivery{Repo: far, PR: 7, Merge: "f7"})
			return 7
		}, 1},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		pr := c.do(w, b)
		got := New(w.Tree).subject(b).landed()
		if len(got) != c.want || c.want > 0 && got[0].number != pr {
			t.Errorf("%s: %d landed, %+v, want %d of #%d", name, len(got), got, c.want, pr)
		}
	}
}

// Without the forge nobody says that its list is missing; with it, a list that broke off is named.
func TestAListOfTheForgeThatWasNotRead(t *testing.T) {
	for why, want := range map[string]int{"": 0, tree.NotAsked: 0, "timeout": 1} {
		w := newWorld()
		b := w.brief("1", nil)
		w.merge(b, builder)
		if why != "" {
			w.Forge.Missing["prs"] = why
		}
		out, unsure, unlisted := New(w.Tree).subject(b).tied(false, func(merge) bool { return false })
		if len(out) != 1 || len(unsure) != 0 || len(unlisted) != want {
			t.Errorf("%q: %d merges, unsure %+v, unlisted %+v", why, len(out), unsure, unlisted)
		}
	}
}
