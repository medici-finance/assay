package tree

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// press lands the branch side with the merge button, after more was done to the merge.
func (r repo) press(number int, more func()) string {
	r.Helper()
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "--no-commit", "side")
	more()
	h := r.commit(fmt.Sprintf("Merge pull request #%d from o/side", number))
	r.git("branch", "-q", "-D", "side")
	return h
}

// Whoever asks what landed on the default branch, or who wrote it, is told of a merge commit too when it wrote
// something itself, also where no commit it brought in touched the file.
func TestALandingThatWroteSomethingItself(t *testing.T) {
	const page, other, script = "docs/streams/a/brief-01.md", "docs/other.md", "docs/streams/a/verify.d/01.sh"
	text := func(files, run string) string {
		return briefText("a/01", "files: ["+files+"]\nchecks:\n- {id: \"1\", class: ci, run: "+run+", tags: [flow]}\n")
	}
	for name, c := range map[string]struct {
		branch, merge func(r repo)
		open          func(r repo) // on a branch from there
		edits         bool         // the merge is a change of the page's fields
		editors       []string     // of the checks, by the first word of their message
		newest        bool         // the merge is the newest landing that changed the page
	}{
		"it wrote nothing": {branch: func(r repo) { r.write(other, "x\n") }, merge: func(repo) {}},
		"the page came in as it is": {branch: func(r repo) { r.write(page, text("x, y", "make b")) }, merge: func(repo) {},
			edits: true, editors: []string{"branch"}, newest: true},
		"only the merge wrote the fields": {branch: func(r repo) { r.write(other, "x\n") }, merge: func(r repo) { r.write(page, text("x, y", "make a")) },
			edits: true, newest: true},
		"only the merge wrote the checks": {branch: func(r repo) { r.write(other, "x\n") }, merge: func(r repo) { r.write(page, text("x", "make b")) },
			editors: []string{"Merge"}, newest: true},
		"beside a commit on the page": {branch: func(r repo) { r.write(page, text("x", "make b")+"\nmore\n") }, merge: func(r repo) { r.write(page, text("x", "make c")) },
			editors: []string{"Merge", "branch"}, newest: true},
		"beside a commit that is no change of them": {branch: func(r repo) { r.write(page, text("x", "make a")+"\nmore\n") }, merge: func(r repo) { r.write(page, text("x", "make c")) },
			editors: []string{"Merge", "branch"}, newest: true},
		"only the merge, and an open change of the page": {branch: func(r repo) { r.write(other, "x\n") }, merge: func(r repo) { r.write(page, text("x", "make b")) },
			open: func(r repo) { r.write(page, text("x", "make b")+"\nopen\n") }, editors: []string{"Merge"}, newest: true},
		"only the merge wrote a script": {branch: func(r repo) { r.write(other, "x\n") }, merge: func(r repo) { r.write(script, "true\n") }},
		"a merge on the branch wrote them": {branch: func(r repo) {
			r.write(other, "x\n")
			r.commit("branch")
			r.git("checkout", "-q", "main")
			r.write("z", "z\n")
			r.commit("on main")
			r.git("checkout", "-q", "side")
			r.git("merge", "-q", "--no-ff", "--no-commit", "main")
			r.write(page, text("x", "make b"))
			r.commit("inner")
		}, merge: func(repo) {}, editors: []string{"inner"}, newest: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
			r.write(page, text("x", "make a"))
			r.commit("start")
			r.write("x", "x")
			first := r.commit("work")
			r.git("checkout", "-q", "-b", "side")
			c.branch(r)
			r.commit("branch")
			landed := r.press(8, func() { c.merge(r) })
			o := Options{}
			if c.open != nil {
				r.git("update-ref", "refs/remotes/origin/main", "HEAD")
				r.git("checkout", "-q", "-b", "later")
				c.open(r)
				r.commit("open")
				o.Base = "origin/main"
			}
			tr := r.load(o)
			b := tr.ByID["a/01"]
			at := tr.Landed().ByHash[first]
			edits, err := tr.PageEdits(b, at)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(edits) == 1 && edits[0].Landing.Hash == landed && slices.Equal(edits[0].Fields, []string{"files"}); got != c.edits || !got && len(edits) > 0 {
				t.Errorf("changes of its fields: %+v", edits)
			}
			who, _, err := tr.CheckEditors(b, at, nil)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, w := range who {
				said = append(said, strings.Fields(w.Subject)[0])
			}
			if slices.Sort(said); !slices.Equal(slices.Compact(said), c.editors) {
				t.Errorf("who made its checks: %v, want %v", said, c.editors)
			}
			if n := tr.NewestLanding(page); n == nil || (n.Hash == landed) != c.newest {
				t.Errorf("the newest landing on the page: %+v", n)
			}
		})
	}
}

// What a merge did cannot always be read. Then every question about it is open.
func TestALandingThatNobodyCanRead(t *testing.T) {
	const page = "docs/streams/a/brief-01.md"
	r := newRepo(t)
	r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
	r.write(page, briefText("a/01", "files: [x]\n"))
	first := r.commit("start")
	r.git("checkout", "-q", "-b", "side")
	r.write("x", "x")
	r.commit("branch")
	landed := r.press(8, func() {})
	tr := r.load(Options{})
	m := tr.Git.ByHash[landed]
	if m.Net == nil || tr.Brings(m).IsWork() != true || !tr.Brings(m).HoldsWork() {
		t.Fatalf("%+v", m)
	}
	m.Net = nil
	dark := &Tree{Root: r.dir, Git: tr.Git, ByID: tr.ByID}
	if _, whole := dark.Brings(m).Files(); whole {
		t.Error("all of its files are known")
	}
	if n := dark.NewestLanding(page); n != m {
		t.Errorf("it may have changed the page: %+v", n)
	}
	if cs := dark.pageCommits(tr.ByID["a/01"], false); !slices.Contains(cs, m) {
		t.Errorf("it may have touched the page: %+v, since %s", cs, first)
	}
	quiet := Together(&Commit{Hash: "m", Parents: []string{"a", "b"}}, nil, true)
	if !quiet.IsWork() || quiet.HoldsWork() {
		t.Error("it may be work, and none is seen")
	}
}

// A result that only the merge itself wrote, or took away, has that merge as its writer and its taker.
func TestAResultThatOnlyAMergeTouched(t *testing.T) {
	const own = "docs/streams/verify-outcomes/a/01-20260903T000000Z-aa.json"
	line := `{"ts": "2026-09-03T01:00:00Z", "brief": "a/01", "outcome": "verify-fail", "rows_passed": 1, "rows_total": 2, "sha": "abcdef0"}` + "\n"
	better := strings.Replace(line, "verify-fail", "verified", 1)
	for name, c := range map[string]struct {
		before, branch, merge, after string // what the file says there, "" for nothing and "=" for no change
		wrote, gone                  string // the first word of the message
	}{
		"commits wrote it and took it away": {line, "", "=", "=", "start", "branch"},
		"only the merge wrote it":           {"", "=", line, better, "Merge", "after"},
		"only the merge took it away":       {line, "=", "", "=", "start", "Merge"},
		"the merge says pass":               {line, "=", better, "=", "start", "Merge"},
		"it took an older one back":         {line, better, line, better, "start", "after"},
		"nor did it take anything":          {line, better, "=", "=", "start", "branch"},
		"nothing is lost":                   {line, "=", "=", "=", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			put := func(text string) {
				switch text {
				case "=":
				case "":
					r.git("rm", "-q", "-f", "--ignore-unmatch", own)
				default:
					r.write(own, text)
				}
			}
			r.stream("a", "| 01 | [One](brief-01.md) | 1 | S | verified | | |")
			r.write("docs/streams/a/brief-01.md", fmt.Sprintf(evidencePage, evidenceHead+evidenceRow("1", "pass exit=0", "2026-09-01")))
			put(c.before)
			t.Setenv("GIT_COMMITTER_DATE", "2026-09-04T00:00:00Z")
			r.commit("start")
			r.git("checkout", "-q", "-b", "side")
			r.write("x", "x")
			put(c.branch)
			t.Setenv("GIT_COMMITTER_DATE", "2026-09-05T00:00:00Z")
			r.commit("branch")
			t.Setenv("GIT_COMMITTER_DATE", "2026-09-06T00:00:00Z")
			r.press(8, func() { put(c.merge) })
			put(c.after)
			t.Setenv("GIT_COMMITTER_DATE", "2026-09-07T00:00:00Z")
			r.commit("after")
			tr := r.load(Options{})
			got, err := tr.Erased(tr.ByID["a/01"])
			if err != nil {
				t.Fatal(err)
			}
			first := func(cs []*Commit) string {
				if len(cs) != 1 {
					return fmt.Sprint(len(cs))
				}
				return strings.Fields(cs[0].Subject)[0]
			}
			if c.wrote == "" && len(got) == 0 {
				return
			}
			if len(got) != 1 || first(got[0].Wrote) != c.wrote || first(got[0].Gone) != c.gone {
				t.Errorf("%+v, want written by %s and gone by %s", got, c.wrote, c.gone)
				for _, x := range got {
					t.Error(first(x.Wrote), first(x.Gone))
				}
			}
		})
	}
}

// So does a merge on the branch, and a landing that brings two branches together says nothing of the other one.
func TestAResultThatAMergeOnTheBranchTook(t *testing.T) {
	const own = "docs/streams/verify-outcomes/a/01-20260903T000000Z-aa.json"
	line := `{"ts": "2026-09-03T01:00:00Z", "brief": "a/01", "outcome": "verify-fail", "rows_passed": 1, "rows_total": 2, "sha": "abcdef0"}` + "\n"
	r, day := newRepo(t), 0
	commit := func(message string) {
		day++
		t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("2026-09-%02dT00:00:00Z", 10+day))
		r.commit(message)
	}
	r.stream("a", "| 01 | [One](brief-01.md) | 1 | S | verified | | |")
	r.write("docs/streams/a/brief-01.md", fmt.Sprintf(evidencePage, evidenceHead+evidenceRow("1", "pass exit=0", "2026-09-01")))
	r.write(own, line)
	commit("start")
	r.git("checkout", "-q", "-b", "side")
	r.write("x", "x")
	commit("branch")
	r.git("checkout", "-q", "main")
	r.write("z", "z")
	commit("on main")
	r.git("checkout", "-q", "side")
	r.git("merge", "-q", "--no-ff", "--no-commit", "main")
	r.git("rm", "-q", own)
	commit("inner")
	day++
	t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("2026-09-%02dT00:00:00Z", 10+day))
	r.press(8, func() {})
	tr := r.load(Options{})
	got, err := tr.Erased(tr.ByID["a/01"])
	if err != nil || len(got) != 1 || len(got[0].Gone) != 1 || got[0].Gone[0].Subject != "inner" || got[0].Wrote[0].Subject != "start" {
		t.Errorf("%+v %v", got, err)
	}
}
