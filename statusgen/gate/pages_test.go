package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A change of pages alone delivers a brief that is about pages, and no other.
func TestPagesDeliverOnlyABriefAboutPages(t *testing.T) {
	for name, c := range map[string]struct {
		files, changed []string
		want           bool
	}{
		"code by a page":                  {[]string{"src/a.go"}, []string{"docs/a.md"}, false},
		"code by a page beside it":        {[]string{"src/a.go"}, []string{"src/testdata/a.md"}, false},
		"code by notes in the stream":     {[]string{"src/a.go"}, []string{"docs/streams/x/notes.md"}, false},
		"code and a page by the page":     {[]string{"src/a.go", "docs/a.md"}, []string{"docs/a.md"}, false},
		"code elsewhere by a page":        {[]string{"../other/src/a.go"}, []string{"docs/a.md"}, false},
		"a directory by a page beside it": {[]string{"src/"}, []string{"README.md"}, false},
		"code by code":                    {[]string{"src/a.go"}, []string{"src/a.go", "docs/a.md"}, true},
		"code by other code":              {[]string{"src/a.go"}, []string{"src/b.go"}, true},
		"a page by a page":                {[]string{"docs/a.md"}, []string{"docs/a.md"}, true},
		"a page by another page":          {[]string{"README.md"}, []string{"docs/a.md"}, true},
		"a page elsewhere by a page":      {[]string{"../other/README.md"}, []string{"docs/a.md"}, true},
		"a script beside the board":       {[]string{"docs/streams/x/verify.d/1.sh"}, []string{"docs/a.md"}, true},
		"a directory by a page in it":     {[]string{"skills/x/"}, []string{"skills/x/SKILL.md"}, true},
		"no files named":                  {nil, []string{"docs/a.md"}, true},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Files = c.files })
		m := w.merge(b, builder)
		m.Files, m.Code = c.changed, false
		events, skips := Reconcile(w.Tree, writer)
		if got := len(events) > 0; got != c.want {
			t.Errorf("%s: %d events, held %v", name, len(events), skips)
		} else if !got && (len(skips) != 1 || !has(skips[0].Verdict.Reasons, "no-delivery")) {
			t.Errorf("%s: nobody is told: %v", name, skips)
		}
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash, Author: builder}}, writer)
		if v := Decide(w.Tree, b.ID, fact.Implemented); (v.Result == fact.Pass) != c.want || !c.want && !has(v.Reasons, "no-delivery") {
			t.Errorf("%s, on record: %s %v", name, v.Result, v.Reasons)
		}
		w = newWorld()
		b = w.brief("1", func(b *tree.Brief) { b.Files = c.files })
		w.There = []tree.Landing{{Cite: tree.Cite{Repo: "acme/other", PR: 3}, Hash: "f3", At: w.at(w.n), Authors: []fact.Actor{builder}, Briefs: []fact.ID{b.ID}, Work: true, Files: c.changed}}
		if events, _ := Reconcile(w.Tree, writer); (len(events) > 0) != c.want {
			t.Errorf("%s, landed in another repository: %d events", name, len(events))
		}
	}
}

// A later change of pages takes nothing from the delivery before it.
func TestPagesAfterTheWork(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Files = []string{"src/a.go"} })
	work := w.deliver(b, builder)
	pages := w.merge(b, builder)
	pages.Files, pages.Code = []string{"docs/a.md"}, false
	w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: pages.PR, Merge: pages.Hash, Author: builder}}, writer)
	allowed(t, w, b.ID, fact.Implemented)
	if d := DeliveredBy(w.Tree, b.ID); d != work {
		t.Errorf("a check is asked to fail before %v, want the change with the work", d)
	}
}

// Of a merge with the work and a later one of pages, neither on record, the one with the work is recorded.
func TestPagesAfterTheWorkAreNotRecorded(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Files = []string{"src/a.go"} })
	work, pages := w.merge(b, builder), w.merge(b, builder)
	work.Files, pages.Files, pages.Code = []string{"src/a.go"}, []string{"docs/a.md"}, false
	events, skips := Reconcile(w.Tree, writer)
	var merges []string
	to := fact.Status("")
	for _, e := range events {
		if e.Delivery != nil {
			merges = append(merges, e.Delivery.Merge)
		} else if e.State != nil {
			to = e.State.To
		}
	}
	if len(merges) != 1 || merges[0] != work.Hash || to != fact.Implemented {
		t.Errorf("recorded %v and moved to %q, want %s alone and implemented; held %v", merges, to, work.Hash, skips)
	}
}

// Where the list of its files is empty, nothing says that a merge is of pages only.
func TestAMergeWithoutAListOfFiles(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Files = []string{"src/a.go"} })
	if m := w.merge(b, builder); len(m.Files) != 0 {
		t.Fatal("it has files")
	}
	if events, skips := Reconcile(w.Tree, writer); len(events) == 0 {
		t.Errorf("held %v", skips)
	}
}

// A change under way that moves the brief is asked the same.
func TestPagesUnderWay(t *testing.T) {
	for _, file := range []string{"docs/a.md", "src/a.go"} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Files = []string{"src/a.go"} })
		w = w.branch()
		b = w.ByID[b.ID]
		w.push(builder, file)
		w.add(b, fact.Event{Kind: fact.KDelivery, By: builder, Delivery: &fact.Delivery{Repo: repo}}, builder)
		w.state(b, fact.Implemented)
		if v := Decide(w.Tree, b.ID, fact.Implemented); (v.Result == fact.Pass) != (file == "src/a.go") {
			t.Errorf("%s: %s %v", file, v.Result, v.Reasons)
		}
	}
}
