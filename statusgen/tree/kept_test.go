package tree

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A tree keeps the pages and the lists of checks that it read. Whoever asks, in whatever order and at
// the same time as others, gets the answer of a tree that was asked nothing else.
func TestATreeAnswersLikeANewOne(t *testing.T) {
	r := newRepo(t)
	page := func(id, extra, run string) string {
		return briefText(id, extra) + "\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `" + run + "` | exit 0 |\n\n## Notes\n"
	}
	const dir, script = "docs/streams/a/", "docs/streams/a/verify.d/1.sh"
	put := func(num, extra, run string) { r.write(dir+"brief-"+num+".md", page("a/"+num, extra, run)) }
	r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |", "| 02 | [T](brief-02.md) | 1 | M | todo | | |", "| 03 | [T](brief-03.md) | 1 | M | todo | | |")
	r.commit("start")
	step := func(msg string, do func()) {
		do()
		r.commit(msg)
	}
	step("born alike", func() { put("01", "", "make a"); put("02", "", "make a"); r.write(script, "one\n") })
	step("only the check of one", func() { put("01", "", "make b") })
	step("only a field of the other", func() { put("02", "owner: ada\n", "make a") })
	step("both run the script", func() { put("01", "", "sh "+script); put("02", "owner: ada\n", "bash "+script) })
	step("only the script", func() { r.write(script, "two\n") })
	step("a third with the page of the first", func() { put("03", "", "sh "+script) })
	step("typed checks", func() { put("01", "checks:\n- {id: \"1\", class: ci, run: \"make c\"}\n", "make b") })
	step("the first as it was", func() { put("01", "", "make a") })
	step("no page of the second", func() { r.git("rm", "-q", dir+"brief-02.md") })

	names := []fact.ID{"a/01", "a/02", "a/03"}
	brief := func(id fact.ID) *Brief { return &Brief{ID: id, Path: dir + "brief-" + id.Num() + ".md"} }
	ask := func(tr *Tree, id fact.ID, c *Commit) string {
		b := brief(id)
		before, after, err := tr.ChecksAround(b, c)
		hashes := func(cs []fact.Check) (out []string) {
			for _, c := range cs {
				out = append(out, c.Hash())
			}
			return out
		}
		fields, err2 := tr.fieldsAt(b, c.Hash)
		name, err3 := tr.pageAt(b, c.Hash)
		edits, err4 := tr.PageEdits(b, c)
		var told []string
		for _, e := range edits {
			told = append(told, e.Landing.Hash+" "+strings.Join(e.Fields, " "))
		}
		editors, last, err5 := tr.CheckEditors(b, c, nil)
		for _, e := range editors {
			told = append(told, e.Hash)
		}
		s, err6 := json.Marshal([]any{before, hashes(before), after, hashes(after), fields, name, told, last})
		if err6 != nil {
			t.Error(err6)
		}
		for _, cs := range [][]fact.Check{before, after} { // whoever got the list may write in it
			for i := range cs {
				cs[i].Run = "another"
			}
		}
		return fmt.Sprintln(string(s), err, err2, err3, err4, err5)
	}
	type question struct {
		id fact.ID
		at int
	}
	want, differ := map[question]string{}, map[string]bool{}
	var all []question
	commits := r.load(Options{}).Git.Commits
	for at := range len(commits) - 1 { // the first has no parent
		for _, id := range names {
			tr := r.load(Options{})
			q := question{id, at}
			want[q] = ask(tr, id, tr.Git.Commits[at])
			differ[want[q]] = true
			all = append(all, q)
		}
	}
	if len(differ) < 19 {
		t.Fatalf("only %d answers differ, too few to show a mix-up", len(differ))
	}
	check := func(how string, tr *Tree, q question) {
		if got := ask(tr, q.id, tr.Git.Commits[q.at]); got != want[q] {
			t.Errorf("%s, %s at %q:\n got %swant %s", how, q.id, commits[q.at].Subject, got, want[q])
		}
	}
	one := r.load(Options{})
	for range 2 {
		for _, q := range all {
			check("in order", one, q)
		}
	}
	ahead := r.load(Options{})
	for _, id := range names {
		var hashes []string
		for _, c := range commits {
			hashes = append(hashes, c.Hash)
		}
		ahead.Expect(brief(id), hashes)
	}
	for _, q := range slices.Backward(all) {
		check("read ahead", ahead, q)
	}
	many := r.load(Options{})
	many.Share()
	var wg sync.WaitGroup
	for _, q := range all {
		wg.Go(func() { check("at once", many, q) })
	}
	wg.Wait()
}
