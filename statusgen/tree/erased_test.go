package tree

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const evidencePage = "---\nbrief: a/01\ntitle: One\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n---\n\n# One\n\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n| 2 | `test -f a` | exit 0 |\n\n## Evidence\n%s"

const evidenceHead = "\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n"

func evidenceRow(n, said, day string) string {
	cmd := map[string]string{"1": "true", "2": "test -f a"}[n]
	return "| " + n + " | `" + cmd + "` | " + said + " | sha256:abcdef012345 | " + day + " | v @ abcdef0 |\n"
}

func TestErased(t *testing.T) {
	const file, log, own = "docs/streams/a/brief-01.md", "docs/streams/verify-outcomes.jsonl", "docs/streams/verify-outcomes/a/01-20260903T000000Z-aa.json"
	pass, fail := evidenceRow("1", "pass exit=0", "2026-09-01"), evidenceRow("1", "fail exit=1", "2026-09-02")
	line := `{"ts": "2026-09-03T01:00:00Z", "brief": "a/01", "outcome": "verify-fail", "rows_passed": 1, "rows_total": 2, "sha": "abcdef0"}` + "\n"
	page := func(rows ...string) string { return fmt.Sprintf(evidencePage, evidenceHead+strings.Join(rows, "")) }
	for name, c := range map[string]struct {
		file string
		then []string
		want string // the check, and whether who wrote and who removed it are known
	}{
		"nothing is lost":         {file, []string{page(pass), page(pass, fail)}, ""},
		"another row is added":    {file, []string{page(pass, fail), page(pass, fail, evidenceRow("2", "pass exit=0", "2026-09-04"))}, ""},
		"a pass goes":             {file, []string{page(pass, evidenceRow("1", "pass exit=0", "2026-09-02")), page(pass)}, ""},
		"the row goes":            {file, []string{page(pass, fail), page(pass)}, "1 true true"},
		"it says pass now":        {file, []string{page(pass, fail), page(pass, strings.Replace(fail, "fail exit=1", "pass exit=0", 1))}, "1 true true"},
		"it is hidden":            {file, []string{page(pass, fail), page(pass) + "\n<!--\n" + fail + "-->\n"}, "1 false false"},
		"all of it goes":          {file, []string{page(pass, fail), fmt.Sprintf(evidencePage, "")}, "1 true true"},
		"and comes back":          {file, []string{page(pass, fail), page(pass), page(pass, fail)}, ""},
		"it is written otherwise": {file, []string{page(pass, fail), page(pass, strings.ReplaceAll(fail, " | ", "  | "))}, ""},
		"a line of the log":       {log, []string{line, "\n"}, " true true"},
		"the log says pass":       {log, []string{line, strings.Replace(line, "verify-fail", "verified", 1)}, " true true"},
		"another's line":          {log, []string{strings.Replace(line, "a/01", "a/02", 1), "\n"}, ""},
		"a record says pass":      {own, []string{line, strings.Replace(line, "verify-fail", "verified", 1)}, " true true"},
	} {
		r := newRepo(t)
		r.stream("a", "| 01 | [One](brief-01.md) | 1 | S | verified | | |")
		r.write(file, page(pass))
		r.commit("the page")
		for i, text := range c.then {
			r.write(c.file, text)
			r.commit(fmt.Sprint(i))
		}
		tr := r.load(Options{})
		b := tr.ByID["a/01"]
		if b == nil {
			t.Fatal(tr.Gaps)
		}
		got, err := tr.Erased(b)
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, x := range got {
			said = append(said, fmt.Sprint(x.ID, " ", len(x.Wrote) > 0, " ", len(x.Gone) > 0))
			if n := len(c.then); len(x.Gone) > 0 && (x.Gone[0].Hash != r.git("rev-parse", "HEAD") || x.Wrote[0].Hash != r.git("rev-parse", "HEAD~1")) {
				t.Errorf("%s: written in %s, gone in %s, of %d", name, x.Wrote[0].Hash, x.Gone[0].Hash, n)
			}
		}
		if s := strings.Join(slices.Compact(said), ", "); s != c.want {
			t.Errorf("%s: %q, want %q", name, s, c.want)
		}
	}
}

// Whoever moves the page, or puts the row back for a while, does not become its only writer.
func TestErasedFollowsThePage(t *testing.T) {
	const old = "docs/streams/a/brief-01.md"
	pass, fail := evidenceRow("1", "pass exit=0", "2026-09-01"), evidenceRow("1", "fail exit=1", "2026-09-02")
	page := func(rows ...string) string { return fmt.Sprintf(evidencePage, evidenceHead+strings.Join(rows, "")) }
	for name, c := range map[string]struct {
		do    func(r repo)
		wrote int // how often
	}{
		"a new number": {func(r repo) {
			r.git("mv", old, "docs/streams/a/brief-02.md")
			r.write("docs/streams/a/brief-02.md", strings.Replace(page(pass), "a/01", "a/02", 1))
			r.stream("a", "| 02 | [One](brief-02.md) | 1 | S | verified | | |")
			r.commit("x")
		}, 1},
		"the head was other words for a while": {func(r repo) {
			for _, text := range []string{strings.Replace(page(pass, fail), "Runner", "Who", 1), page(pass, fail), page(pass)} {
				r.write(old, text)
				r.commit("x")
			}
		}, 1},
		"moved in the same commit": {func(r repo) {
			r.git("mv", old, "docs/streams/a/brief-01-new.md")
			r.write("docs/streams/a/brief-01-new.md", page(pass))
			r.commit("x")
		}, 1},
		"moved later": {func(r repo) {
			r.write(old, page(pass))
			r.commit("x")
			r.git("mv", old, "docs/streams/a/brief-01-new.md")
			r.commit("x")
		}, 1},
		"moved and written anew, so that git sees two files": {func(r repo) {
			r.git("rm", "-q", old)
			r.write("docs/streams/a/brief-01-new.md", page(pass)+strings.Repeat("Other words, and many.\n", 400))
			r.commit("x")
		}, 2}, // all lines of the old page are gone, the older ones too
		"put back once": {func(r repo) {
			for _, text := range []string{page(pass), page(pass, fail), page(pass)} {
				r.write(old, text)
				r.commit("x")
			}
		}, 2},
	} {
		r := newRepo(t)
		r.stream("a", "| 01 | [One](brief-01.md) | 1 | S | verified | | |")
		r.write(old, page(pass))
		r.commit("the page")
		r.write(old, page(pass, fail))
		r.commit("a fail")
		c.do(r)
		tr := r.load(Options{})
		b := cmp.Or(tr.ByID["a/01"], tr.ByID["a/02"])
		if b == nil {
			t.Fatal(name, tr.Gaps)
		}
		got, err := tr.Erased(b)
		if err != nil || len(got) == 0 || got[0].ID != "1" || len(got[0].Wrote) != c.wrote || len(got[0].Gone) != 1 {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
