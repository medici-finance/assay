package tree

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A file that somebody laid beside the page, with the checks that the work brings, is not taken for
// what the page was before. Another title in the name changes nothing; under another number the page is
// not found.
func TestAnotherFileIsNotTheOldPage(t *testing.T) {
	const was, title, number = "docs/streams/a/brief-01.md", "docs/streams/a/brief-01-new.md", "docs/streams/a/brief-02.md"
	const own, other = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	row := func(n string) string { return "| " + n + " | `true` | exit 0 |\n" }
	page := func(brief, id, rows string) string {
		return briefText(brief, "id: "+id+"\n") + "\n## Verify\n| # | Command | Expect |\n|---|---|---|\n" + rows + strings.Repeat("Some more words, so that git sees a rename.\n", 20)
	}
	note := strings.Replace(page("a/01", own, row("1")+row("2")), "schema: brief-v2\n", "", 1)
	both := row("1") + row("2")
	for name, c := range map[string]struct {
		file, text    string
		to            string
		moves         bool // the page gets its new name by a rename of its own; else the other file does
		before, after int
	}{
		"a note is renamed":                 {"docs/notes/draft.md", page("a/01", own, both), title, false, 1, 2},
		"a note in a directory of the name": {"docs/notes/a/brief-01-new.md", page("a/01", own, both), title, true, 1, 2},
		"a draft of the stream":             {"docs/streams/a/draft.md", page("a/01", own, both), title, false, 1, 2},
		"a page in the archive":             {"docs/archive/a/brief-01-new.md", page("a/01", own, both), title, true, 1, 2},
		"a note with the number":            {"docs/streams/a/brief-01-a.md", note, title, true, 1, 2},
		"a second page with the number":     {"docs/streams/a/brief-01-a.md", page("a/01", own, both), title, true, 0, 0},
		"a draft, and another number":       {"docs/streams/a/draft.md", page("a/02", own, both), number, false, 0, 2},
		"archived, and another number":      {"docs/archive/a/brief-09.md", page("a/02", own, both), number, false, 0, 2},
		"archived with that number":         {"docs/archive/a/brief-02.md", page("a/02", own, both), number, false, 0, 2},
		"another brief had that number":     {"docs/streams/a/brief-02-b.md", page("a/02", other, both), number, false, 0, 2},
		"only another number":               {"x", "x", number, true, 0, 2},
	} {
		r := newRepo(t)
		r.write("y", "y")
		r.commit("start")
		r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |")
		r.write(was, page("a/01", own, row("1")))
		r.write(c.file, c.text)
		r.commit("laid beside")
		if c.moves {
			r.git("mv", was, c.to)
		} else {
			r.git("rm", "-q", was)
			r.git("mv", c.file, c.to)
		}
		id := "a/01"
		if c.to == number {
			id = "a/02"
		}
		r.write(c.to, page(id, own, both))
		work := r.commit("the work")
		tr := r.load(Options{})
		before, after, err := tr.ChecksAround(&Brief{ID: fact.ID(id), UUID: own, Path: c.to}, tr.Git.ByHash[work])
		if err != nil || len(before) != c.before || len(after) != c.after {
			t.Errorf("%s: %d checks, then %d (%v)", name, len(before), len(after), err)
		}
	}
}

// Everybody who had a hand in the checks since a landing is found: whoever touched the page or a
// script, and whoever merged it and wrote something else.
func TestCheckEditors(t *testing.T) {
	const dir = "docs/streams/a/verify.d/"
	page := func(run string) string {
		return briefText("a/01", "") + "\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `" + run + "` | exit 0 |\n"
	}
	r := newRepo(t)
	r.write("x", "x")
	r.commit("start")
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | implemented | | |")
	r.write(dir+"01.sh", "check it\n")
	r.write("docs/streams/a/brief-01.md", page("bash "+dir+"01.sh"))
	first := r.commit("born")
	r.write("docs/streams/a/brief-01.md", page("bash "+dir+"01.sh")+"\nA remark.\n")
	r.commit("a remark")
	r.write(dir+"01.sh", "true\n")
	script := r.commit("a weaker script")
	r.write("app.go", "package app\n")
	r.commit("work")

	r.git("checkout", "-q", "-b", "side")
	r.write("docs/streams/a/brief-01.md", page("make a"))
	side := r.commit("another command")
	r.git("checkout", "-q", "-")
	r.git("merge", "-q", "--no-ff", "-m", "merge", "side")
	clean := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	editors := func() ([]string, string) {
		tr := r.load(Options{})
		cs, _, err := tr.CheckEditors(tr.ByID["a/01"], tr.Git.ByHash[first], nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range cs {
			out = append(out, c.Hash)
		}
		slices.Sort(out)
		return out, tr.Git.Head
	}
	want := []string{script, side}
	slices.Sort(want)
	if got, head := editors(); !slices.Equal(got, want) || head != clean {
		t.Errorf("got %v, want %v", got, want)
	}

	r.write("docs/streams/a/brief-01.md", page("true"))
	r.git("add", "-A")
	r.git("commit", "-q", "--amend", "--no-edit") // the merge says something that neither side said
	want = append(want, strings.TrimSpace(r.git("rev-parse", "HEAD")))
	slices.Sort(want)
	if got, _ := editors(); !slices.Equal(got, want) {
		t.Errorf("a merge with words of its own: got %v, want %v", got, want)
	}

	// Another title in the name keeps who wrote before; a page that was gone in between does not.
	old := r.load(Options{}).Git.Head
	r.git("mv", "docs/streams/a/brief-01.md", "docs/streams/a/brief-01-new.md")
	r.commit("another name")
	r.write("docs/streams/a/brief-01-new.md", page("make b"))
	edit := r.commit("an edit")
	r.git("mv", "docs/streams/a/brief-01-new.md", "docs/streams/a/brief-01.md")
	r.commit("the old name")
	want = append(want, edit)
	slices.Sort(want)
	if got, _ := editors(); !slices.Equal(got, want) {
		t.Errorf("renamed there and back: got %v, want %v", got, want)
	}
	r.git("reset", "-q", "--hard", old)
	r.git("rm", "-q", "docs/streams/a/brief-01.md")
	r.commit("it is gone")
	r.write("docs/streams/a/brief-01-new.md", page("make b"))
	r.commit("and back under another name")
	tr := r.load(Options{})
	if cs, _, err := tr.CheckEditors(&Brief{ID: "a/01", Path: "docs/streams/a/brief-01-new.md"}, tr.Git.ByHash[first], nil); err == nil {
		t.Errorf("no rename: %d editors", len(cs))
	}

	// Where the page came here after the landing, whoever brought it is the first, if it is what is known of it.
	b, gone := &Brief{ID: "a/01", Path: "docs/streams/a/brief-01-new.md"}, tr.Git.ByHash[tr.Git.ByHash[tr.Git.Head].Parents[0]]
	for _, known := range []bool{true, false} {
		cs, _, err := tr.CheckEditors(b, gone, func(now []fact.Check) error {
			if known && len(now) == 1 && now[0].Run == "make b" {
				return nil
			}
			return errors.New("other checks")
		})
		if known != (err == nil) || known && (len(cs) != 1 || cs[0].Hash != tr.Git.Head) {
			t.Errorf("known %v: %d editors (%v)", known, len(cs), err)
		}
	}
	r.git("reset", "-q", "--hard", old)

	tr = r.load(Options{})
	if _, _, err := tr.CheckEditors(tr.ByID["a/01"], &Commit{}, nil); err == nil {
		t.Error("a landing that is not there")
	}
	if _, _, err := (&Tree{}).CheckEditors(tr.ByID["a/01"], tr.Git.ByHash[first], nil); err == nil {
		t.Error("no history")
	}
}

// The history is read once for every brief that asks. So a second answer is the same as the first, whatever
// was made of that, it knows a page by its old names, and it goes with the history that the tree has now.
func TestTheHistoryIsAskedAgain(t *testing.T) {
	const page, moved, script = "docs/streams/a/brief-01.md", "docs/streams/a/brief-01-x.md", "docs/streams/b/verify.d/1.sh"
	checks := func(run string) string {
		return briefText("a/01", "checks:\n- {id: \"1\", class: ci, run: "+run+", tags: [flow]}\n")
	}
	r := newRepo(t)
	r.stream("a", "| 01 | [T](brief-01-x.md) | 1 | M | todo | | |")
	r.commit("start")
	r.write(page, checks("make a"))
	first := r.commit("born")
	r.write(page, checks("make b"))
	old := r.commit("under the old name")
	r.write(page, checks("[no, command]"))
	bad := r.commit("not to be read")
	r.write(page, checks("make b"))
	r.commit("and back")
	r.write(script, "exit 0\n")
	r.commit("the script of another")
	r.git("mv", page, moved)
	r.commit("another name")

	tr := r.load(Options{})
	b := tr.ByID["a/01"]
	editors := func(since string) string {
		t.Helper()
		cs, _, err := tr.CheckEditors(b, tr.Git.ByHash[since], nil)
		if err != nil {
			return err.Error()
		}
		out := ""
		for _, c := range cs {
			out += c.Subject + "; "
		}
		return out
	}
	for range 2 {
		if got := editors(first); !strings.Contains(got, "cannot unmarshal") {
			t.Errorf("past a page that nobody can read: %s", got)
		}
		if _, _, err := tr.ChecksAround(b, tr.Git.ByHash[bad]); err == nil {
			t.Error("a page that nobody can read has checks")
		}
		before, after, err := tr.ChecksAround(b, tr.Git.ByHash[old])
		if err != nil || len(before) != 1 || len(after) != 1 || before[0].Run != "make a" || after[0].Run != "make b" {
			t.Fatalf("got %v and %v (%v)", before, after, err)
		}
		after[0].Run = "true"
	}

	// Without the page that cannot be read, on a history that goes on after the first answer.
	r.git("reset", "-q", "--hard", old)
	r.git("mv", page, moved)
	r.commit("another name")
	tr = r.load(Options{})
	b = tr.ByID["a/01"]
	for range 2 {
		if got := editors(first); got != "under the old name; " {
			t.Errorf("got %s", got)
		}
	}
	r.git("checkout", "-q", "-b", "side")
	r.write("docs/streams/a/verify.d/1.sh", "exit 0\n")
	r.commit("a script comes")
	r.write(moved, checks("make c"))
	r.commit("one more")
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "-m", "both", "side")
	tr.Git = r.load(Options{}).Git
	if got := editors(first); got != "one more; a script comes; under the old name; " {
		t.Errorf("after a merge: got %s", got)
	}
	next := &Commit{Hash: "next", Parents: []string{tr.Git.Head}}
	tr.Git.Commits = append([]*Commit{next}, tr.Git.Commits...)
	if got := tr.Git.Chain(); len(got) != 6 || got[0] != next || got[1].Subject != "both" {
		t.Errorf("%d landings", len(got))
	}
}

// Two files of a page's names are two texts, wherever a zero byte stands in them.
func TestATextEndsWhereItsFileEnds(t *testing.T) {
	const page, other = "docs/streams/a/brief-01.md", "docs/streams/a/brief-01-x.md"
	checks := func(run string) string {
		return briefText("a/01", "checks:\n- {id: \"1\", class: ci, run: "+run+"}\n")
	}
	r := newRepo(t)
	r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
	r.commit("start")
	r.write(page, "\x00"+checks("make a"))
	r.write(other, checks("make b"))
	first := r.commit("born")
	r.git("rm", "-q", page)
	r.write(other, checks("make a")+"\x00"+checks("make b"))
	r.commit("the checks change")
	r.git("mv", other, page)
	r.commit("back")
	tr := r.load(Options{})
	b := tr.ByID["a/01"]
	if b == nil {
		t.Fatal("no brief")
	}
	cs, _, err := tr.CheckEditors(b, tr.Git.ByHash[first], nil)
	got := ""
	for _, c := range cs {
		got += c.Subject + "; "
	}
	if err != nil || got != "the checks change; " {
		t.Errorf("got %q, %v", got, err)
	}
}
