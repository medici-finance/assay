package convert

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	row1  = "| 1 | `make x` | exit 0 | check:ci |"
	row2  = "| 2 | read it | a person | gate:human |"
	page1 = "---\nbrief: a/01\ngate: model\ntitle: One\n---\n# One\n\nIt has to be quick.\nIt has `two` *words*\nmore.\n\n## Verify\n\n| # | Command | Expect | Class |\n|---|---|---|---|\n" + row1 + "\n" + row2 + "\n"
)

var (
	exit0 = []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
	noon  = time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
)

// board is one stream with one brief and one page beside it.
func board(t *testing.T) *tree.Tree {
	s := &tree.Stream{Name: "a", Path: "docs/streams/a"}
	b := &tree.Brief{ID: "a/01", Path: "docs/streams/a/brief-01.md", Stream: s, Gate: "model", Meta: map[string]any{"gate": "model"}, State: fact.State{Status: fact.Todo}, Checks: []fact.Check{
		{ID: "1", Class: "ci", Run: "make x", Expect: exit0}, {ID: "2", Class: "human", Target: "read it", Text: "a person"},
	}}
	s.Briefs = []*tree.Brief{b}
	tr := &tree.Tree{Root: t.TempDir(), Repo: "o/here", Config: &tree.Config{Repos: map[string]string{"o/here": "public"}}, Streams: []*tree.Stream{s}, ByID: map[fact.ID]*tree.Brief{b.ID: b}, Git: &tree.Git{Commits: []*tree.Commit{{At: noon}}}}
	for p, text := range map[string]string{b.Path: page1, "docs/page.md": "---\nstatus: draft\n---\nOld words.\nTwice. Twice.\n\n| a |\n<!-- mark -->\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(tr.Root, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tr.Root, p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return tr
}

func edit(old, now string) Edits { return Edits{{Old: old, New: now}} }

// changeTo is the entry that gives check 1 another command.
func changeTo(run string, more ...func(*Rewrite)) Rewrite {
	e := Rewrite{Brief: "a/01", ID: "1", Src: row1, Do: "command", Class: "ci", Run: run, Expect: exit0, Why: "W."}
	for _, f := range more {
		f(&e)
	}
	return e
}

func TestWhatAListDoes(t *testing.T) {
	split := func(e *Rewrite) {
		e.Do, e.Run, e.Expect, e.Parts = "split", "", nil, []Rewrite{{ID: "1", Class: "ci", Run: "make y", Expect: exit0}, {ID: "1b", Class: "model", Text: "Is it good?"}}
	}
	addition := Rewrite{Brief: "a/01", ID: "3", Src: "It has two words more.", Do: "add", Class: "model", Text: "Two words?"}
	words := Rewrite{Brief: "a/01", ID: "w", Do: "edit", Edit: edit("quick", "fast"), Why: "Said so.", By: 4}
	with := func(e Rewrite, f func(*Rewrite)) Rewrite { f(&e); return e }
	verdict := func(v string) func(*Rewrite) { return func(e *Rewrite) { e.verdict, e.review = v, "r" } }
	withdrawal := Rewrite{Brief: "a/01", ID: "1", Src: row1, Do: "withdraw", Why: "The part\nit tests is gone.", verdict: "ok", review: "r"}
	ruled := Rewrite{Brief: "a/01", ID: "r", Do: "ruling", Issue: 7, Link: "https://github.com/o/here/issues/7#issuecomment-12"}
	var all strings.Builder
	for _, c := range []struct {
		name string
		do   func(*tree.Tree)
		list []Rewrite
	}{
		{"a command", nil, []Rewrite{changeTo("make y")}},
		{"the same command", nil, []Rewrite{changeTo("make x")}},
		{"read, and the reader says ok", nil, []Rewrite{changeTo("make y", verdict("ok"))}},
		{"read, and the reader says fixed", nil, []Rewrite{changeTo("make y", verdict("fixed"))}},
		{"read, and the reader says hold", nil, []Rewrite{changeTo("make y", verdict("hold"))}},
		{"read, and the reader says wrong", nil, []Rewrite{changeTo("make y", verdict("wrong"))}},
		{"read, and the reader says none", nil, []Rewrite{changeTo("make y", verdict("none"))}},
		{"waits for its owner", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Waits = true })}},
		{"the last that fits counts", nil, []Rewrite{changeTo("make y"), changeTo("make z"), changeTo("make q", verdict("hold"))}},
		{"nobody could say", nil, []Rewrite{changeTo("", func(e *Rewrite) { e.Do = "stuck" })}},
		{"nobody could say, then somebody did", nil, []Rewrite{changeTo("", func(e *Rewrite) { e.Do = "stuck" }), changeTo("make y")}},
		{"somebody did, then nobody could say", nil, []Rewrite{changeTo("make y"), changeTo("", func(e *Rewrite) { e.Do = "stuck" })}},
		{"no such brief", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Brief = "a/02" })}},
		{"a brief with records", func(t *tree.Tree) { t.Streams[0].Native = true }, []Rewrite{changeTo("make y")}},
		{"another row", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Src += " " })}},
		{"no row", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Src = "" })}},
		{"no such check", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.ID = "9" })}},
		{"on a decision, and the old one was wrong", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.By, e.Wrong = 4, "It never ran." })}},
		{"on a decision, twice the same", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.By = 4 }), changeTo("make y", func(e *Rewrite) { e.By = 4 })}},
		{"private", nil, []Rewrite{changeTo("make y", func(e *Rewrite) {
			e.Private, e.Wrong, e.Look, e.Edit = true, "Secret.", "Secret.", edit("quick", "fast")
		})}},
		{"in our place", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Repos = []string{"someone/here"} })}},
		{"a part in our place", nil, []Rewrite{changeTo("", split, func(e *Rewrite) { e.Parts[1].Repos = []string{"someone/here"} })}},
		{"tags, needs and a place", nil, []Rewrite{changeTo("make y", func(e *Rewrite) {
			e.Tags, e.Needs, e.Env = []string{"fail-first", "env-bound", "odd", "risk-bearing"}, []string{"forge"}, "host::ASSAY_TEST_A"
		})}},
		{"in another place, said before", func(t *tree.Tree) { t.ByID["a/01"].Checks[0].Env = "host:box" }, []Rewrite{changeTo("make y")}},
		{"nothing expected", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Expect = nil })}},
		{"no class", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Class = "check" })}},
		{"nothing to do with a check", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Do = "drop" })}},
		{"parts without a split", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Parts = []Rewrite{{ID: "1b"}} })}},
		{"for a person", nil, []Rewrite{changeTo("", func(e *Rewrite) { e.Do, e.Class, e.Expect = "person", "human", nil; e.Look = "the page" })}},
		{"for a person, with a command and variables", nil, []Rewrite{changeTo("make y", func(e *Rewrite) {
			e.Do, e.Class, e.Expect = "person", "human", nil
			e.Env, e.Target = "host::ASSAY_TEST_A", "the laptop"
		})}},
		{"for a person, but not", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Do = "person" })}},
		{"for a person, on one machine without a command", nil, []Rewrite{changeTo("", func(e *Rewrite) { e.Do, e.Class, e.Expect = "person", "human", nil; e.Target = "the cluster" })}},
		{"for a model", nil, []Rewrite{changeTo("", func(e *Rewrite) { e.Do, e.Class, e.Expect = "person", "model", nil; e.Text = "Is it good?" })}},
		{"for a model, without words", nil, []Rewrite{changeTo("", func(e *Rewrite) { e.Do, e.Class, e.Expect = "person", "model", nil })}},
		{"for a model, with a command and nothing expected", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Class, e.Expect = "model", nil })}},
		{"for a model, with a command", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Class = "model" })}},
		{"for a model, without a command and something expected", nil, []Rewrite{changeTo("", func(e *Rewrite) { e.Class, e.Text = "model", "Is it good?" })}},
		{"in words only", nil, []Rewrite{changeTo("", func(e *Rewrite) { e.Expect, e.Text = nil, "It builds." })}},
		{"in new words", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Text = "It builds." })}},
		{"on one machine", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Target = "the cluster" })}},
		{"what a person judges stays his", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.ID, e.Src = "2", row2 })}},
		{"what a person judges, in other words", nil, []Rewrite{changeTo("", func(e *Rewrite) {
			e.ID, e.Src = "2", row2
			e.Do, e.Class, e.Expect = "person", "human", nil
			e.Text = "Read it twice."
		})}},
		{"in two", nil, []Rewrite{changeTo("", split)}},
		{"in one", nil, []Rewrite{changeTo("", split, func(e *Rewrite) { e.Parts = e.Parts[:1] })}},
		{"in two of one name", nil, []Rewrite{changeTo("", split, func(e *Rewrite) { e.Parts[1].ID = "1" })}},
		{"in two, one with the name of another check", nil, []Rewrite{changeTo("", split, func(e *Rewrite) { e.Parts[1].ID = "2" })}},
		{"in two, one for nobody", nil, []Rewrite{changeTo("", split, func(e *Rewrite) { e.Parts[1].Class, e.Parts[1].Text = "ci", "" })}},
		{"in two, one still without a command", nil, []Rewrite{changeTo("", split, func(e *Rewrite) { e.Parts[1].Class = "ci" })}},
		{"in two, one with nothing expected", nil, []Rewrite{changeTo("", split, func(e *Rewrite) { e.Parts[1].Class, e.Parts[1].Run = "ci", "make q" })}},
		{"in two, neither with the old name", nil, []Rewrite{changeTo("", split, func(e *Rewrite) { e.Parts[0].ID = "1a" })}},
		{"in two, and one part again", nil, []Rewrite{changeTo("", split), changeTo("make z", func(e *Rewrite) { e.ID, e.Why = "1b", "V." })}},
		{"a person's in two, and a part again", nil, []Rewrite{changeTo("", split, func(e *Rewrite) {
			e.ID, e.Src = "2", row2
			e.Parts = []Rewrite{{ID: "2", Class: "human", Text: "Read."}, {ID: "2b", Class: "human", Text: "Look."}}
		}), changeTo("make z", func(e *Rewrite) { e.ID, e.Src = "2b", row2 })}},
		{"in two, and one part taken over by the other", nil, []Rewrite{changeTo("", split), changeTo("", func(e *Rewrite) { e.ID, e.Do, e.Into, e.Why = "1b", "merged", "1", "V." }), changeTo("make y", func(e *Rewrite) { e.Why = "U." })}},
		{"in three, and one part taken over by another", nil, []Rewrite{changeTo("", split, func(e *Rewrite) {
			e.Parts = append(e.Parts, Rewrite{ID: "1c", Class: "ci", Run: "make q", Expect: exit0})
		}), changeTo("make z", func(e *Rewrite) { e.ID, e.Why = "1c", "U." }), changeTo("", func(e *Rewrite) { e.ID, e.Do, e.Into, e.Why = "1b", "merged", "1c", "V." })}},
		{"a part again, said before the split", nil, []Rewrite{changeTo("make z", func(e *Rewrite) { e.ID = "1b" }), changeTo("", split)}},
		{"taken over", nil, []Rewrite{changeTo("make y && make z"), {Brief: "a/01", ID: "2", Src: row2, Do: "merged", Into: "1", Why: "V."}}},
		{"taken over by a check nobody rewrote", nil, []Rewrite{{Brief: "a/01", ID: "2", Src: row2, Do: "merged", Into: "1", Why: "V."}}},
		{"taken over by one that is held", nil, []Rewrite{changeTo("make y", verdict("hold")), {Brief: "a/01", ID: "2", Src: row2, Do: "merged", Into: "1", Why: "V."}}},
		{"taken over by one that does not fit", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Expect = []fact.Expect{{Kind: "nonsense", Value: "0"}} }), {Brief: "a/01", ID: "2", Src: row2, Do: "merged", Into: "1", Why: "V."}}},
		{"taken over by itself", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Do, e.Into = "merged", "1" })}},
		{"taken over by none", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Do, e.Into = "merged", "8" })}},
		{"taken over by one that the brief does not have", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.ID = "8" }), {Brief: "a/01", ID: "2", Src: row2, Do: "merged", Into: "8", Why: "V."}}},
		{"withdrawn", nil, []Rewrite{withdrawal}},
		{"withdrawn, though an earlier list changed it", nil, []Rewrite{changeTo("make y"), withdrawal}},
		{"withdrawn, and it was the last", func(t *tree.Tree) { b := t.ByID["a/01"]; b.Checks = b.Checks[:1] }, []Rewrite{withdrawal}},
		{"withdrawn without a reason", nil, []Rewrite{with(withdrawal, func(e *Rewrite) { e.Why = " " })}},
		{"withdrawn, and nobody else read it", nil, []Rewrite{with(withdrawal, func(e *Rewrite) { e.verdict, e.review = "", "" })}},
		{"withdrawn, and its reader says hold", nil, []Rewrite{with(withdrawal, verdict("hold"))}},
		{"withdrawn, though a person judges it", nil, []Rewrite{with(withdrawal, func(e *Rewrite) { e.ID, e.Src = "2", row2 })}},
		{"withdrawn, though it asks for another", nil, []Rewrite{{Brief: "a/01", ID: "2", Src: row2, Do: "merged", Into: "1", Why: "V."}, changeTo("make y"), withdrawal}},
		{"a part withdrawn", nil, []Rewrite{changeTo("", split), with(withdrawal, func(e *Rewrite) { e.ID = "1b" })}},
		{"withdrawn from a brief that is done", func(t *tree.Tree) { t.ByID["a/01"].State.Status = fact.Done }, []Rewrite{withdrawal}},
		{"added", nil, []Rewrite{addition}},
		{"added with a reason", nil, []Rewrite{with(addition, func(e *Rewrite) { e.Why, e.By = "Because.", 4 })}},
		{"added to a brief that is done", func(t *tree.Tree) { t.ByID["a/01"].State.Status = fact.Done }, []Rewrite{addition}},
		{"added to a brief that is withdrawn", func(t *tree.Tree) { t.ByID["a/01"].State.Status = fact.Withdrawn }, []Rewrite{addition}},
		{"added to a brief that is verified", func(t *tree.Tree) { t.ByID["a/01"].State.Status = fact.Verified }, []Rewrite{addition}},
		{"added without a name", nil, []Rewrite{with(addition, func(e *Rewrite) { e.ID = " " })}},
		{"added under a name in use", nil, []Rewrite{with(addition, func(e *Rewrite) { e.ID = "2" })}},
		{"added as a command", nil, []Rewrite{with(addition, func(e *Rewrite) { e.Run = "make y" })}},
		{"added with an expectation", nil, []Rewrite{with(addition, func(e *Rewrite) { e.Expect = exit0 })}},
		{"added for a person", nil, []Rewrite{with(addition, func(e *Rewrite) { e.Class = "human" })}},
		{"added without words", nil, []Rewrite{with(addition, func(e *Rewrite) { e.Text = " " })}},
		{"added from words that are gone", nil, []Rewrite{with(addition, func(e *Rewrite) { e.Src = "It has three words more." })}},
		{"words", nil, []Rewrite{words}},
		{"words of a check", nil, []Rewrite{changeTo("make y", func(e *Rewrite) {
			e.Edit = Edits{{Old: "quick", New: "fast"}, {New: "say more"}, {Old: row1, New: "a row"}, {Old: "nowhere", New: "x"}}
		})}},
		{"words of a check, and an edit of its own", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Edit = edit("quick", "fast") }), with(words, func(e *Rewrite) { e.ID, e.Edit = "1", edit("quick", "swift") })}},
		{"words of a check, and an edit for another", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.Edit = edit("quick", "fast") }), with(words, func(e *Rewrite) { e.ID, e.Edit = "2", edit("more", "less") })}},
		{"words that are held", nil, []Rewrite{with(words, verdict("hold"))}},
		{"words that are not there", nil, []Rewrite{with(words, func(e *Rewrite) { e.Edit = edit("slow", "fast") })}},
		{"words that are there twice", nil, []Rewrite{with(words, func(e *Rewrite) { e.Edit = edit("It has", "x") })}},
		{"a title", nil, []Rewrite{with(words, func(e *Rewrite) { e.Edit = edit("title: One", "title: Two") })}},
		{"no title", nil, []Rewrite{with(words, func(e *Rewrite) { e.Edit = edit("title: One\n", "") })}},
		{"a gate", nil, []Rewrite{with(words, func(e *Rewrite) { e.Edit = edit("gate: model", "gate: human") })}},
		{"a field that cannot be read", nil, []Rewrite{with(words, func(e *Rewrite) { e.Edit = edit("title: One", "title: : :") })}},
		{"an end of the fields", nil, []Rewrite{with(words, func(e *Rewrite) { e.Edit = edit("title: One\n---\n", "title: One\n") })}},
		{"a row", nil, []Rewrite{with(words, func(e *Rewrite) { e.Edit = edit("make x", "make q") })}},
		{"a page", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/page.md"; e.Edit = edit("Old", "New") })}},
		{"a page, twice there", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/page.md"; e.Edit = edit("Twice", "Once") })}},
		{"a page's fields", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/page.md"; e.Edit = edit("draft", "approved") })}},
		{"a page's table", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/page.md"; e.Edit = edit("| a |", "| b |") })}},
		{"a page's mark", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/page.md"; e.Edit = edit("<!-- mark -->", "") })}},
		{"a page that is gone", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/none.md" })}},
		{"a brief as a page", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/streams/a/brief-01.md" })}},
		{"code as a page", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/x.go" })}},
		{"a page outside", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "docs/../../x.md" })}},
		{"a page beside docs", nil, []Rewrite{with(words, func(e *Rewrite) { e.File = "README.md" })}},
		{"a page of a check", nil, []Rewrite{changeTo("make y", func(e *Rewrite) { e.File, e.Edit = "docs/page.md", edit("Old", "New") })}},
		{"a ruling", nil, []Rewrite{ruled}},
		{"a ruling that is held", nil, []Rewrite{with(ruled, verdict("hold"))}},
		{"a ruling on another issue", nil, []Rewrite{with(ruled, func(e *Rewrite) { e.Issue = 8 })}},
		{"a ruling elsewhere", nil, []Rewrite{with(ruled, func(e *Rewrite) { e.Link = strings.Replace(e.Link, "o/here", "o/there", 1) })}},
		{"a ruling in no comment", nil, []Rewrite{with(ruled, func(e *Rewrite) { e.Link = strings.TrimSuffix(e.Link, "12") })}},
		{"a ruling with more behind it", nil, []Rewrite{with(ruled, func(e *Rewrite) { e.Link += "x" })}},
		{"a ruling where one is", func(t *tree.Tree) { t.ByID["a/01"].Meta["ruling"] = "x" }, []Rewrite{ruled}},
		{"a ruling where an issue is", func(t *tree.Tree) { t.ByID["a/01"].Meta["decision-issue"] = 3 }, []Rewrite{ruled}},
		{"without a history", func(t *tree.Tree) { t.Git = nil }, []Rewrite{changeTo("make y")}},
		{"with an empty history", func(t *tree.Tree) { t.Git.Commits = nil }, []Rewrite{changeTo("make y")}},
		{"after the last event", func(t *tree.Tree) {
			t.ByID["a/01"].Events = []fact.Event{{Kind: fact.KCheckChange, At: noon.Add(time.Hour), Change: &fact.CheckChange{Check: "2"}}, {Kind: fact.KCheckChange, At: noon.Add(-time.Hour), Change: &fact.CheckChange{Check: "2"}}}
		}, []Rewrite{changeTo("make y")}},
	} {
		tr, rep := board(t), &Report{Tags: map[string]int{}, Decided: map[int][]string{}, Unknown: map[string]int{}}
		if c.do != nil {
			c.do(tr)
		}
		fmt.Fprintf(&all, "# %s\n%s\n\n", c.name, outcome(t, tr, c.list, rep))
	}
	sameAs(t, "testdata/lists.txt", all.String())
}

// sameAs compares with a file that WRITE_LISTS=1 writes anew: read what changed in it.
func sameAs(t *testing.T, file, got string) {
	if os.Getenv("WRITE_LISTS") != "" {
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want, now := strings.Split(string(raw), "\n# "), strings.Split(got, "\n# ")
	for i := range max(len(want), len(now)) {
		if i >= len(want) || i >= len(now) || want[i] != now[i] {
			t.Fatalf("%s says otherwise from here on:\n# %s", file, strings.Join(now[min(i, len(now)):min(i+1, len(now))], ""))
		}
	}
}

// outcome is what a list did, one thing a line; nothing of what stays as it was.
func outcome(t *testing.T, tr *tree.Tree, list []Rewrite, rep *Report) string {
	b := tr.ByID["a/01"]
	was := map[string]string{}
	for _, c := range b.Checks {
		was[c.ID] = fmt.Sprintf("%+v", c)
	}
	texts, err := rewrite(tr, list, rep)
	if err != nil {
		return "error: " + err.Error()
	}
	var out []string
	for _, c := range b.Checks {
		if fmt.Sprintf("%+v", c) != was[c.ID] {
			l := []string{c.ID, c.Class}
			for _, x := range [][2]string{{"run", c.Run}, {"target", c.Target}, {"text", c.Text}, {"env", c.Env}, {"tags", strings.Join(c.Tags, ",")}, {"needs", strings.Join(c.Needs, ",")}, {"repos", strings.Join(c.Repos, ",")}} {
				if x[1] != "" {
					l = append(l, x[0]+"="+strings.ReplaceAll(x[1], "\n", "/"))
				}
			}
			out = append(out, strings.Join(l, " "))
		}
		delete(was, c.ID)
	}
	for id := range was {
		out = append(out, "gone "+id)
	}
	for _, e := range b.Events {
		old, now := "none", "none"
		if e.Change.Old != "" {
			old = "old"
		}
		if e.Change.New != "" {
			now = "new"
		}
		out = append(out, fmt.Sprintf("event %s %s-%s %s %s", e.Change.Check, old, now, e.At.Format("15:04"), e.Change.Why))
	}
	for p, text := range texts {
		if raw, _ := os.ReadFile(filepath.Join(tr.Root, p)); string(raw) != text {
			out = append(out, "wrote "+p)
		}
	}
	for k, ls := range map[string][]string{"left": rep.Left, "by hand": rep.Edits, "edited": rep.Edited, "linked": rep.Linked, "decision 4": rep.Decided[4]} {
		for _, l := range ls {
			out = append(out, k+": "+l)
		}
	}
	out = append(out, fmt.Sprintf("%d rewritten, %d added, %d stuck, %d unread", rep.Rewritten, rep.Added, rep.Stuck, rep.Unread))
	slices.Sort(out)
	return strings.Join(out, "\n")
}

func TestHoldsThatDoNotFit(t *testing.T) {
	h := tree.Hold{ID: "Q1", Why: "to be quick", State: tree.HoldOpen}
	good := Held{Brief: "a/01", Src: "It has to be quick.", Holds: []tree.Hold{h}}
	for name, c := range map[string]struct {
		do   func(*tree.Brief, *Held)
		want string // of the error; "" = it holds, "-" = it was there
	}{
		"good":                  {func(*tree.Brief, *Held) {}, ""},
		"there already":         {func(b *tree.Brief, _ *Held) { b.Holds = []tree.Hold{h} }, "-"},
		"others there":          {func(b *tree.Brief, _ *Held) { b.Holds = []tree.Hold{{ID: "Q9"}}; b.Meta["holds"] = 1 }, "has other holds"},
		"with records":          {func(b *tree.Brief, _ *Held) { b.Stream.Native = true }, "is converted"},
		"of a brief not here":   {func(_ *tree.Brief, e *Held) { e.Brief = "a/09" }, "no such brief"},
		"no lines":              {func(_ *tree.Brief, e *Held) { e.Src = "" }, "no longer has the lines"},
		"other lines":           {func(_ *tree.Brief, e *Held) { e.Src += " " }, "no longer has the lines"},
		"no id":                 {func(_ *tree.Brief, e *Held) { e.Holds[0].ID = "" }, "not an id"},
		"one id twice":          {func(_ *tree.Brief, e *Held) { x := e.Holds[0]; x.ID = "q1"; e.Holds = append(e.Holds, x) }, "not an id"},
		"another state":         {func(_ *tree.Brief, e *Held) { e.Holds[0].State = "closed" }, "has the state"},
		"not looked into":       {func(_ *tree.Brief, e *Held) { e.Holds[0].State = tree.HoldUnchecked }, ""},
		"no words":              {func(_ *tree.Brief, e *Held) { e.Holds[0].Why = " " }, "does not quote"},
		"words of another line": {func(_ *tree.Brief, e *Held) { e.Holds[0].Why = "more." }, "does not quote"},
		"asked":                 {func(_ *tree.Brief, e *Held) { e.Holds[0].Ask = "Is it quick?" }, ""},
		"asked nothing":         {func(_ *tree.Brief, e *Held) { e.Holds[0].Ask = " " }, "not one line"},
		"asked twice":           {func(_ *tree.Brief, e *Held) { e.Holds[0].Ask = "a\nb" }, "not one line"},
		"typed, on no card":     {func(b *tree.Brief, e *Held) { b.Gate, e.Holds[0].Typed = "human", true }, "answered on a card"},
		"typed, under no plain id": {func(b *tree.Brief, e *Held) {
			b.Gate = "human"
			x := &e.Holds[0]
			x.ID, x.Typed, x.OnCard = "Q 1", true, true
		}, "answered on a card"},
		"typed":                     {func(b *tree.Brief, e *Held) { b.Gate = "human"; x := &e.Holds[0]; x.Typed, x.OnCard = true, true }, ""},
		"on a card that nobody has": {func(_ *tree.Brief, e *Held) { e.Holds[0].OnCard = true }, "no person signs off"},
	} {
		tr, e := board(t), good
		e.Holds = slices.Clone(good.Holds)
		c.do(tr.ByID["a/01"], &e)
		got, err := heldBriefs(tr, []Held{e}, newReport(tr))
		if c.want == "" || c.want == "-" {
			if err != nil || (len(got["a/01"]) > 0) != (c.want == "") {
				t.Errorf("%s: %v %v", name, got, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	tr := board(t)
	if _, err := heldBriefs(tr, []Held{good, good}, newReport(tr)); err == nil {
		t.Error("one brief twice")
	}
}

func TestWhatIsDeclared(t *testing.T) {
	const dsn = "ASSAY_TEST_POSTGRES_DSN"
	for name, c := range map[string]struct {
		check fact.Check
		want  string // repos, in, needs, env
	}{
		"nothing":                     {fact.Check{Class: "ci", Run: "make x"}, "[]  [] "},
		"for a person":                {fact.Check{Class: "human", Run: "ls ../near"}, "[]  [] "},
		"no command":                  {fact.Check{Class: "ci"}, "[]  [] "},
		"beside":                      {fact.Check{Class: "ci", Run: "ls ../near"}, "[near]  [] "},
		"beside, said already":        {fact.Check{Class: "ci", Run: "ls ../near", Repos: []string{"o/near@0123456789012345678901234567890123456789"}}, "[o/near@0123456789012345678901234567890123456789]  [] "},
		"beside, not in the register": {fact.Check{Class: "ci", Run: "ls ../far"}, "[o/far]  [] "},
		"said by its short name":      {fact.Check{Class: "ci", Run: "ls ../far", Repos: []string{"far"}}, "[o/far]  [] "},
		"known to nobody":             {fact.Check{Class: "ci", Run: "ls ../lost"}, "[]  [] "},
		"no folder beside":            {fact.Check{Class: "ci", Run: "ls ./x a../y"}, "[]  [] "},
		"started in the other":        {fact.Check{Class: "ci", Run: "sh tool/there.sh"}, "[near] near [] "},
		"started here":                {fact.Check{Class: "ci", Run: "sh tool/here.sh"}, "[]  [] "},
		"started here and there":      {fact.Check{Class: "ci", Run: "sh tool/both.sh"}, "[]  [] "},
		"started in the other, with another said": {fact.Check{Class: "ci", Run: "sh tool/there.sh", Repos: []string{"o/far"}}, "[o/far]  [] "},
		"started nowhere":                         {fact.Check{Class: "ci", Run: "sh tool/lost.sh"}, "[]  [] "},
		"a forge":                                 {fact.Check{Class: "ci", Run: "gh api x"}, "[]  [forge] "},
		"a forge, said already":                   {fact.Check{Class: "ci", Run: "gh api x", Needs: []string{"forge"}}, "[]  [forge] "},
		"a database":                              {fact.Check{Class: "host", Env: "tree", Run: "x $" + dsn}, "[]  [] service:disposable-postgres:" + dsn},
		"a database in ci":                        {fact.Check{Class: "ci", Env: "tree", Run: "x $" + dsn}, "[]  [] tree"},
		"a database elsewhere":                    {fact.Check{Class: "host", Env: "host:box", Run: "x $" + dsn}, "[]  [] host:box"},
	} {
		n := neighbours{names: []string{"far", "near"}, slugs: map[string]string{"far": "o/far"}, here: places([]string{"tool/here.sh", "tool/both.sh"}), holds: map[string]map[string]bool{"near": places([]string{"tool/there.sh", "tool/both.sh"})}}
		c.check.ID = "1"
		run := fact.Event{V: 1, Kind: fact.KRun, At: noon, Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: c.check.Hash(), Result: fact.Pass}, {ID: "0", Hash: "other"}}}}
		change := fact.Event{V: 1, Kind: fact.KCheckChange, At: noon, Change: &fact.CheckChange{Check: "1", New: c.check.Hash()}}
		other := fact.Event{V: 1, Kind: fact.KCheckChange, At: noon, Change: &fact.CheckChange{Check: "0", New: "other"}}
		b, rep := &tree.Brief{ID: "a/01", Checks: []fact.Check{c.check}, Events: []fact.Event{run, change, other}}, &Report{Unknown: map[string]int{}}
		n.declare(b, rep)
		got, now := b.Checks[0], b.Checks[0].Hash()
		if s := fmt.Sprintf("%v %s %v %s", got.Repos, got.In, got.Needs, got.Env); s != c.want {
			t.Errorf("%s: %q, want %q", name, s, c.want)
		}
		if (rep.Declared == 1) != (now != c.check.Hash()) || len(rep.Unknown) > 0 != (name == "known to nobody") {
			t.Errorf("%s: %d declared, unknown %v", name, rep.Declared, rep.Unknown)
		}
		if e := b.Events; e[0].Run.Checks[0].Hash != now || e[0].Run.Checks[1].Hash != "other" || e[1].Change.New != now || e[2].Change.New != "other" || run.Run.Checks[0].Hash != c.check.Hash() {
			t.Errorf("%s: an old answer does not follow its check: %+v", name, e)
		}
	}
}

func TestTheDeliveryIsTakenFromTheRunner(t *testing.T) {
	for name, c := range map[string]struct {
		check fact.Check
		want  string
	}{
		"the commit":            {fact.Check{Class: "ci", Run: "git show $DELIVERY_SHA ${DELIVERY_BASE}"}, "git show $ASSAY_DELIVERY_SHA ${ASSAY_DELIVERY_BASE_SHA}"},
		"for a person":          {fact.Check{Class: "human", Run: "git show $DELIVERY_SHA"}, ""},
		"for a model":           {fact.Check{Class: "model", Run: "git show $DELIVERY_SHA"}, "git show $ASSAY_DELIVERY_SHA"},
		"of another repository": {fact.Check{Class: "ci", Run: "git show $DELIVERY_SHA", Repos: []string{"near"}}, ""},
		"in another folder":     {fact.Check{Class: "ci", Run: "cd ../near && git show $DELIVERY_SHA"}, ""},
		"is it this checkout":   {fact.Check{Class: "ci", Run: `[ "$(git rev-parse HEAD)" = "$DELIVERY_SHA" ]`}, ""},
		"readers of a checkout": {fact.Check{Class: "ci", Run: "statusgen --consumers --base $DELIVERY_BASE"}, ""},
		"readers of a range":    {fact.Check{Class: "ci", Run: "statusgen --consumers --base $DELIVERY_BASE --delivery $DELIVERY_SHA"}, "statusgen --consumers --base $ASSAY_DELIVERY_BASE_SHA --delivery $ASSAY_DELIVERY_SHA"},
		"a longer name":         {fact.Check{Class: "ci", Run: "x $DELIVERY_SHAPE"}, ""},
	} {
		if got := delivered(c.check); got != c.want && (c.want != "" || got != c.check.Run) {
			t.Errorf("%s: %s", name, got)
		}
	}
	tr := board(t)
	b := tr.ByID["a/01"]
	b.Checks[0].Run = "x $DELIVERY_SHA"
	was := b.Checks[0].Hash()
	mine := func(f func(*fact.Event)) fact.Event {
		e := fact.Event{V: 1, Kind: fact.KCheckChange, Basis: fact.Imported, At: noon, Change: &fact.CheckChange{Check: "1", New: was, Why: "W."}}
		f(&e)
		return e
	}
	state := fact.Event{V: 1, Kind: fact.KNote, At: noon}
	for name, c := range map[string]struct {
		event fact.Event
		whys  int // events that tell the renaming, beside the one that was there
	}{
		"joined":       {mine(func(*fact.Event) {}), 0},
		"by hand":      {mine(func(e *fact.Event) { e.Basis = fact.Recorded }), 1},
		"of another":   {mine(func(e *fact.Event) { e.Change.Check = "2" }), 1},
		"to old words": {mine(func(e *fact.Event) { e.Change.New = "x" }), 1},
	} {
		b.Events = []fact.Event{state, c.event}
		now := b.Checks[0]
		now.Run = "x $ASSAY_DELIVERY_SHA"
		got := amend(b, tr, b.Checks[0], now)
		last := got[len(got)-1].Change
		if len(got) != 2+c.whys || last.New != now.Hash() || !strings.HasSuffix(last.Why, whyDelivery) || strings.HasPrefix(last.Why, "W. ") != (c.whys == 0) || c.event.Change.New == now.Hash() {
			t.Errorf("%s: %d events, %+v", name, len(got), last)
		}
	}
	for status, want := range map[fact.Status]int{fact.Todo: 1, fact.Implemented: 1, fact.Done: 0, fact.Withdrawn: 0} {
		b.Events, b.State.Status = nil, status
		rep := &Report{}
		b.Checks[0].Run = "x $DELIVERY_SHA"
		if renames(tr, rep); len(rep.Renamed) != want {
			t.Errorf("%s: %v", status, rep.Renamed)
		}
	}
	b.State.Status, tr.Streams[0].Native, b.Checks[0].Run = fact.Todo, true, "x $DELIVERY_SHA"
	if rep := (&Report{}); true {
		if renames(tr, rep); len(rep.Renamed) > 0 {
			t.Error("a stream with records was changed")
		}
	}
}

func TestPagesOfOtherKinds(t *testing.T) {
	const drill = "## Drill rows\n\n| # | Drill | Evidence |\n|---|---|---|\n| 1 | stop it | seen |\n"
	tr := board(t)
	pages := map[string]string{
		"docs/streams/a/spec.md":         "# Spec\n\n**Status:** draft\n",
		"docs/proposals/p.md":            "---\r\nx: 1\r\n---\r\n# P\r\n\r\n**Status:** approved\r\n",
		"docs/other.md":                  "# O\n\n**Status:** draft\n",
		"docs/streams/a/said.md":         "---\nstatus: draft\n---\n# S\n\n**Status:** draft\n",
		"docs/streams/a/otherwise.md":    "---\nstatus: routed\n---\n# S\n\n**Status:** draft\n",
		"docs/streams/a/odd.md":          "# O\n\n**Status:** finished\n",
		"docs/streams/a/README.md":       "---\nx: 1\n---\n# A\n\n**Status:** draft\n",
		"docs/streams/a/broken.md":       "---\nx: [\n---\n# B\n\n**Status:** draft\n",
		"docs/streams/a/notes.txt":       "**Status:** draft\n",
		"docs/streams/a/none.md":         "# N\n",
		"docs/streams/deploys/RUN.md":    drill,
		"docs/streams/deploys/BROKEN.md": strings.Replace(drill, "| Evidence |", "| Proof |", 1),
		"docs/streams/a/drills.md":       drill,
	}
	tr.Paths = map[string]tree.PathKind{"docs/streams/a/brief-01.md": tree.File}
	for p, text := range pages {
		tr.Paths[p] = tree.File
		if err := os.MkdirAll(filepath.Dir(filepath.Join(tr.Root, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tr.Root, p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	texts := map[string]string{"docs/streams/a/brief-01.md": "x", "docs/streams/a/README.md": pages["docs/streams/a/README.md"], "docs/page.md": "edited\n", "docs/streams/a/none.md": "# N\n\n**Status:** routed\n"}
	rep := newReport(tr)
	out, err := documents(tr, rep, texts)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"docs/streams/a/spec.md":      "---\nstatus: draft\n---\n\n" + pages["docs/streams/a/spec.md"],
		"docs/proposals/p.md":         strings.Replace(pages["docs/proposals/p.md"], "x: 1\r\n", "x: 1\r\nstatus: approved\r\n", 1),
		"docs/page.md":                "edited\n",
		"docs/streams/a/none.md":      "---\nstatus: routed\n---\n\n# N\n\n**Status:** routed\n",
		"docs/streams/deploys/RUN.md": string(out["docs/streams/deploys/RUN.md"]),
	}
	for p := range tr.Paths {
		if string(out[p]) != want[p] {
			t.Errorf("%s: %q", p, out[p])
		}
	}
	if got := want["docs/streams/deploys/RUN.md"]; !strings.HasPrefix(got, "---\ndrills:\n") || !strings.HasSuffix(got, drill) || string(out["docs/page.md"]) != "edited\n" || len(out) != len(want) {
		t.Errorf("%d pages, the drills are %q", len(out), got)
	}
	if d, s := rep.Tables["drill rows"], rep.Tables["document status lines"]; *d != (Tally{Clean: 1, Unread: 1}) || *s != (Tally{Clean: 3, Unread: 3}) {
		t.Errorf("drills %+v, states %+v, %v", d, s, rep.Problems)
	}
}

func TestReportForAPerson(t *testing.T) {
	var all strings.Builder
	all.WriteString("# of nothing\n" + (&Report{}).String())
	var s tree.Stream
	tr := &tree.Tree{}
	c := change{stream: &s, source: map[fact.ID]string{}}
	brief := func(status fact.Status, verdicts []fact.Result, gaps ...string) *tree.Brief {
		b := &tree.Brief{ID: fact.ID(fmt.Sprintf("a/%02d", len(s.Briefs)+1)), State: fact.State{Status: status}, Meta: map[string]any{"files": 1}}
		b.Path = "docs/" + string(b.ID)
		for _, v := range verdicts {
			b.Events = append(b.Events, fact.Event{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: v}})
			b.State.LastRun = &b.Events[len(b.Events)-1]
		}
		for _, g := range gaps {
			tr.Gaps = append(tr.Gaps, tree.Gap{Path: b.Path, Why: g})
		}
		s.Briefs = append(s.Briefs, b)
		return b
	}
	pass, fail := []fact.Result{fact.Pass}, []fact.Result{fact.Pass, fact.Fail}
	every := []string{"outcome-disagrees: x", "verdict-over-several-runs: x", "run-undated: x", "verified-cell: x"}
	for _, status := range []fact.Status{fact.Todo, fact.Implemented, fact.Verified, fact.Done} {
		brief(status, nil)
		brief(status, pass)
		brief(status, fail)
		brief(status, []fact.Result{fact.Unknown})
		brief(status, pass, "reviewed-cell: x", "two words: x", "no-colon")
		for i := range every {
			brief(status, pass, every[i])
		}
		brief(status, pass, every...)
	}
	b := brief(fact.Todo, nil)
	b.Meta = nil
	c.source[b.ID] = "## Context\n\nfiles:\n- `x/a.go`\n"
	b.Checks = []fact.Check{{ID: "1", Run: "x", Expect: exit0}, {ID: "2"}}
	b.Events = []fact.Event{{Kind: fact.KDelivery, Basis: fact.Inferred}, {Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{Result: fact.Pass, Hash: "x"}, {}}}}}
	brief(fact.Todo, nil).Meta = nil
	rep := newReport(tr)
	rep.add(c)
	all.WriteString("\n# of one stream\n" + rep.String())
	all.WriteString("\n# of one with lists\n" + (&Report{Skipped: 2, Declared: 3, Unknown: map[string]int{"lost": 2}, Beside: "Read near.\n", Rewritten: 4, Added: 5, Stuck: 6, Tags: map[string]int{"odd": 1}, Unread: 2, Edits: []string{"E"}, Answers: 7,
		Edited: []string{"F"}, Linked: []string{"L"}, Decided: map[int][]string{3: {"D"}}, Renamed: []string{"a/01 1"}, Left: []string{"X"}}).String())
	for _, r := range []Report{{Rewritten: 1}, {Added: 1}, {Stuck: 1}, {Left: []string{"X"}}, {Elsewhere: 1}} {
		all.WriteString("\n# of one thing\n" + after(r.String(), "thing they need.\n"))
	}
	sameAs(t, "testdata/report.txt", all.String())
}

func after(s, mark string) string {
	_, rest, _ := strings.Cut(s, mark)
	return rest
}

// What was private in the list stays so, whatever the reader's own entry says.
func TestAReaderDoesNotMakeAnEntryPublic(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for private, want := range map[string]bool{`"private": true, `: true, "": false} {
		list := put("list.json", `[{`+private+`"brief": "a/01", "id": "1", "do": "command", "decision": 4}]`)
		got, err := ReadChecks(list + "=" + put("read.json", `[{"brief": "a/01", "id": "1", "verdict": "fixed", "entry": {"brief": "a/01", "id": "1", "do": "command", "run": "make y"}}]`))
		if err != nil || len(got) != 1 || got[0].Run != "make y" || got[0].Private != want || got[0].By != 4 {
			t.Errorf("%q: %+v %v", private, got, err)
		}
	}
	if _, err := ReadChecks(put("list.json", `[{"brief": "a/01", "id": "1"}]`) + "=" + put("read.json", `[{"brief": "a/01", "id": "1", "verdict": "fixed", "entry": {"brief": "a/01", "id": "2"}}]`)); err == nil {
		t.Error("an entry about another check was taken")
	}
}

func TestAnswersWithoutAPlace(t *testing.T) {
	a := Answer{Repo: "here", Brief: "a/01", ID: "Q1", Question: "So?", Answer: "Yes."}
	for name, c := range map[string]struct {
		do   func(*tree.Tree, *Answer)
		want string // answers, elsewhere, left
	}{
		"good":           {func(*tree.Tree, *Answer) {}, "1 0 0"},
		"elsewhere":      {func(_ *tree.Tree, a *Answer) { a.Repo = "there" }, "0 1 0"},
		"no such brief":  {func(_ *tree.Tree, a *Answer) { a.Brief = "a/09" }, "0 0 1"},
		"no file":        {func(t *tree.Tree, _ *Answer) { t.ByID["a/01"].Path = "" }, "0 0 1"},
		"no stream":      {func(t *tree.Tree, _ *Answer) { t.ByID["a/01"].Stream = nil }, "0 0 1"},
		"with records":   {func(t *tree.Tree, _ *Answer) { t.Streams[0].Native = true }, "0 0 1"},
		"no answer":      {func(_ *tree.Tree, a *Answer) { a.Answer = " " }, "0 0 1"},
		"nameless":       {func(t *tree.Tree, _ *Answer) { t.Repo = "" }, "refused"},
		"a name guessed": {func(t *tree.Tree, _ *Answer) { t.Assumed = true }, "refused"},
	} {
		tr, a, rep := board(t), a, &Report{}
		c.do(tr, &a)
		got := "refused"
		if err := answers(tr, []Answer{a}, rep); err == nil {
			got = fmt.Sprintf("%d %d %d", rep.Answers, rep.Elsewhere, len(rep.Left))
		}
		if got != c.want || len(tr.ByID["a/01"].Events) != rep.Answers {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestClosing(t *testing.T) {
	for raw, want := range map[string]int{"---\na: 1\n---\nx": 9, "---\n---": 4, "a: 1\n---\nx": -1, "---\na: 1\n": -1, "---": -1, "": -1} {
		if got := closing(raw); got != want {
			t.Errorf("%q: %d, want %d", raw, got, want)
		}
	}
}
