package forge

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func TestWhoMadeACommit(t *testing.T) {
	const bot, flow = `{"login":"v[bot]","id":11,"type":"Bot"}`, `{"login":"web-flow","id":19864447,"type":"User"}`
	good := map[string]string{
		"commit": `{"schema":1,"commits":[
			{"repo":"acme/app","sha":"a1","verified":true,"author":` + bot + `,"committer":` + flow + `,"changes":[]},
			{"repo":"acme/app","sha":"b2","verified":true,"author":` + bot + `,"committer":` + flow + `,"changes":[{"number":9,"mergeCommitSha":"b2","author":` + bot + `}]},
			{"repo":"acme/app","sha":"c3","verified":false,"reason":"unsigned","author":null,"committer":null,"changes":[{"number":4,"author":` + bot + `}]},
			{"repo":"acme/app","sha":"x","verified":false,"author":` + bot + `,"committer":` + flow + `,"changes":[{"number":3,"mergeCommitSha":"x","author":` + bot + `}]},
			{"repo":"acme/app","sha":"stray","verified":true,"changes":[]}],
			"partial":[{"repo":"acme/app","sha":"d4","reason":"gone"}]}`,
		"change-commits": `{"schema":1,"items":[{"repo":"acme/app","number":9,"changeCommits":{"shas":["x"],"complete":true,"commits":[{"sha":"x","verified":true,"author":` + bot + `,"committer":` + flow + `}]}},
			{"repo":"acme/app","number":3,"changeCommits":{"shas":["b2"],"complete":true,"commits":[{"sha":"b2","verified":true,"author":` + bot + `,"committer":` + flow + `}]}}]}`,
	}
	load := func(change func(map[string]string)) (*tree.Forge, []string) {
		a := maps.Clone(good)
		change(a)
		var asked []string
		return Load(context.Background(), Need{Repo: "acme/app", Commits: []string{"d4", "a1", "b2", "c3", "a1"}, Run: fake(&asked, a)}), asked
	}
	v, w := fact.Actor{Login: "v[bot]", UID: 11, Kind: "app"}, fact.Actor{Login: "web-flow", UID: 19864447, Kind: "human"}
	f, asked := load(func(map[string]string) {})
	want := map[string]*tree.Signed{
		"a1": {SHA: "a1", Verified: true, Author: v, Committer: w, Changes: tree.Read[tree.Change]()},
		"b2": {SHA: "b2", Verified: true, Author: v, Committer: w, Changes: tree.Read(tree.Change{Number: 9, Merge: "b2", Opener: v}),
			Parts: tree.Read(tree.Signed{SHA: "x", Verified: true, Author: v, Committer: w})},
		// a part that is a squash itself, of a pull request into the branch
		"x": {SHA: "x", Author: v, Committer: w, Changes: tree.Read(tree.Change{Number: 3, Merge: "x", Opener: v}),
			Parts: tree.Read(tree.Signed{SHA: "b2", Verified: true, Author: v, Committer: w})},
		"c3": {SHA: "c3", Changes: tree.Read(tree.Change{Number: 4, Opener: v})},
	}
	if !reflect.DeepEqual(f.Commits, want) || f.Missing["commit d4"] != "gone" || len(lost(f)) != 1 {
		t.Errorf("%+v, missing %v", f.Commits, lost(f))
	}
	if len(asked) != 4 || asked[1] != "deskread change-commits --change acme/app#9" || asked[2] != "deskread commit --repo acme/app --sha x" {
		t.Errorf("asked %q", asked)
	}
	if raw, err := Encode("acme/app", f); err != nil || !strings.Contains(string(raw), `"Parts"`) {
		t.Errorf("%v %s", err, raw)
	}

	for name, c := range map[string]struct {
		sha    string // whose answer is lost
		change func(map[string]string)
	}{
		"nothing answers": {"a1", func(m map[string]string) { delete(m, "commit") }},
		"no word on the pull requests": {"a1", func(m map[string]string) {
			m["commit"] = strings.Replace(m["commit"], `,"changes":[]}`, `}`, 1)
		}},
		"no word on the signature": {"c3", func(m map[string]string) {
			m["commit"] = strings.Replace(m["commit"], `"verified":false,`, ``, 1)
		}},
		"of another repository": {"a1", func(m map[string]string) {
			m["commit"] = strings.Replace(m["commit"], "acme/app", "else/where", 1)
		}},
	} {
		if f, _ := load(c.change); f.Commits[c.sha] != nil || f.Missing["commit "+c.sha] == "" {
			t.Errorf("%s: %+v, missing %v", name, f.Commits[c.sha], lost(f))
		}
	}
	for name, change := range map[string]func(map[string]string){
		"parts refused": func(m map[string]string) { delete(m, "change-commits") },
		"parts cut off": func(m map[string]string) {
			m["change-commits"] = strings.Replace(m["change-commits"], `"complete":true`, `"complete":false`, 1)
		},
		"parts without a word on a signature": func(m map[string]string) {
			m["change-commits"] = strings.Replace(m["change-commits"], `"verified":true,`, ``, 1)
		},
		"parts without who made them": func(m map[string]string) {
			m["change-commits"] = strings.Replace(m["change-commits"], `"commits":`, `"other":`, 1)
		},
	} {
		f, _ := load(change)
		if _, read := f.Commits["b2"].Parts.All(); read || f.Missing["change-commits change 9"] == "" {
			t.Errorf("%s: the parts count as read, missing %v", name, lost(f))
		}
	}
}

// A forge that says nothing of signatures still knows its pull requests. Its silence confirms nobody.
func TestAForgeWithoutSignatures(t *testing.T) {
	var asked []string
	m := maps.Clone(answers)
	m["commit"] = `{"schema":1,"commits":[{"repo":"acme/app","sha":"a1","verified":null,"author":{"login":"checker","id":22},"committer":null,
		"changes":[{"number":9,"mergeCommitSha":"a1","author":{"login":"worker","id":11}}]}]}`
	m["change-commits"] = `{"schema":1,"items":[{"repo":"acme/app","number":9,"changeCommits":{"shas":["x"],"complete":true,"commits":[{"sha":"x","verified":null,"author":null,"committer":null}]}}]}`
	n := need(&asked, m)
	n.Commits = []string{"a1"}
	c := Load(context.Background(), n).Commits["a1"]
	if c == nil {
		t.Fatal("the commit is lost")
	}
	changes, read := c.Changes.All()
	if parts, whole := c.Parts.All(); c.Verified || !c.Mute || !read || len(changes) != 1 || changes[0].Opener.UID != 11 || !whole || len(parts) != 1 || parts[0].Author.UID != 0 {
		t.Errorf("%+v", c)
	}
}

func TestCommitsAreAskedFor(t *testing.T) {
	run := func(basis fact.Basis, r fact.Result, src string) fact.Event {
		return fact.Event{Kind: fact.KRun, Basis: basis, Src: src, Commit: "typed", Run: &fact.Run{Checks: []fact.CheckResult{{ID: "1", Result: r}}}}
	}
	at := func(h string) *tree.Commit { return &tree.Commit{Hash: h} }
	records := "docs/streams/a/records/01/"
	git := &tree.Git{ByHash: map[string]*tree.Commit{"page": at("page"), "p": at("p"), "e": at("e")}, Touched: map[string]*tree.Commit{
		"page.md": at("page"), records + "p.json": at("p"), records + "e.json": at("e"), records + "f.json": at("f"), records + "i.json": at("i")},
		Records: map[tree.Written]*tree.Commit{}}
	for n := range map[string]bool{"p": true, "e": true, "f": true, "i": true} {
		git.Records[tree.Written{Path: records + n + ".json"}] = at(n)
	}
	b := &tree.Brief{ID: "a/01", Path: "page.md", Events: []fact.Event{
		run(fact.Recorded, fact.Pass, records+"p.json"), run(fact.Recorded, fact.Fail, records+"f.json"), run(fact.Imported, fact.Pass, records+"i.json"),
		{Kind: fact.KCheckChange, Basis: fact.Recorded, Src: records + "e.json", Change: &fact.CheckChange{}}}}
	tr := &tree.Tree{Repo: "acme/app", Git: git, Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}}
	got := map[string]bool{}
	for _, h := range NeedOf(tr, nil).Commits {
		got[h] = true
	}
	if want := map[string]bool{"p": true, "e": true}; !reflect.DeepEqual(got, want) {
		t.Errorf("asked for %v, want %v", got, want)
	}
}
