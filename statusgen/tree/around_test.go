package tree

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestChecksAround(t *testing.T) {
	r := newRepo(t)
	table := func(run string) string {
		return briefText("a/01", "") + "\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `" + run + "` | exit 0 |\n"
	}
	say := func(msg string, files ...string) string {
		for i := 0; i < len(files); i += 2 {
			r.write(files[i], files[i+1])
		}
		return r.commit(msg)
	}
	r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
	root := say("start", "x", "x")
	born := say("born", "docs/streams/a/brief-01.md", table("make a"))
	table2 := say("the table changes", "docs/streams/a/brief-01.md", table("sh docs/streams/a/verify.d/1.sh"), "docs/streams/a/verify.d/1.sh", "exit 1\n")
	script := say("only the script changes", "docs/streams/a/verify.d/1.sh", "exit 0\n")
	r.git("rm", "-q", "docs/streams/a/brief-01.md")
	r.git("mv", "x", "y")
	moved := say("the brief is archived, with checks for a table", "docs/archive/streams/a/brief-01.md", briefText("a/01", "checks:\n- {id: \"1\", class: ci, run: \"make b\"}\n"))

	tr := r.load(Options{})
	if _, _, err := tr.EarlierChecks(tr.ByID["a/01"], "", born, "docs/streams/a/brief-01.md\n"+born+":docs/streams/a/brief-01.md"); err == nil {
		t.Error("two names in one") // and all that is read after it has to be right
	}
	show := func(cs []fact.Check) string {
		if cs == nil {
			return "none"
		}
		var out []string
		for _, c := range cs {
			out = append(out, c.ID+" "+c.Run)
		}
		return strings.Join(out, ", ")
	}
	b := &Brief{ID: "a/01", Path: "docs/archive/streams/a/brief-01.md"}
	const own = "1 sh docs/streams/a/verify.d/1.sh"
	for commit, want := range map[string][2]string{
		born:   {"none", "1 make a"},
		table2: {"1 make a", own},
		script: {own, own},
		moved:  {own, "1 make b"},
	} {
		before, after, err := tr.ChecksAround(b, tr.Git.ByHash[commit])
		if err != nil || show(before) != want[0] || show(after) != want[1] {
			t.Errorf("%s: %s, then %s (%v), want %q", tr.Git.ByHash[commit].Subject, show(before), show(after), err, want)
		} else if commit == script && before[0].Hash() == after[0].Hash() {
			t.Error("a change of the script is a change of the check")
		}
	}
	if _, _, err := tr.ChecksAround(b, tr.Git.ByHash[root]); err == nil {
		t.Error("nothing is known from before the first commit")
	}
	if _, _, err := (&Tree{}).ChecksAround(b, tr.Git.ByHash[born]); err == nil {
		t.Error("a tree without history has no answer")
	}
}
