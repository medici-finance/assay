package tree

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	if _, whole := Together(tr.Git.ByHash[first], nil, false).Files(); whole {
		t.Error("not all that it brought in was read, and yet all of its files are known")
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
		before, branch, merge, after string // what the file says there, "" for nothing and "=" for no change; "+": another file too
		wrote, gone                  string // the first word of the message
	}{
		"commits wrote it and took it away": {line, "", "=", "=", "start", "branch"},
		"only the merge wrote it":           {"", "=", line, better, "Merge", "after"},
		"only a merge ever wrote it":        {"", "=", line, "", "Merge", "after"},
		"only the merge took it away":       {line, "=", "", "=", "start", "Merge"},
		"the merge says pass":               {line, "=", better, "=", "start", "Merge"},
		"it wrote another file":             {line, "", "+", "=", "start", "branch"},
		"it took an older one back":         {line, better, line, better, "start", "after"},
		"nor did it take anything":          {line, better, "=", "=", "start", "branch"},
		"nothing is lost":                   {line, "=", "=", "=", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			put := func(text string) {
				switch text {
				case "=":
				case "+":
					r.write("y", "y")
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

// Of a result that came and went with merges of which none wrote anything, nobody is known. No list has a gap.
func TestAResultOfNobody(t *testing.T) {
	const own = "docs/streams/verify-outcomes/a/01-20260903T000000Z-aa.json"
	r := newRepo(t)
	r.stream("a", "| 01 | [One](brief-01.md) | 1 | S | verified | | |")
	r.write("docs/streams/a/brief-01.md", fmt.Sprintf(evidencePage, evidenceHead+evidenceRow("1", "pass exit=0", "2026-09-01")))
	r.commit("start")
	for i, do := range []func(){
		func() {
			r.write(own, `{"ts": "2026-09-03T01:00:00Z", "brief": "a/01", "outcome": "verify-fail", "rows_passed": 1, "rows_total": 2, "sha": "abcdef0"}`+"\n")
		},
		func() { r.git("rm", "-q", "-f", own) },
	} {
		r.git("checkout", "-q", "-B", "side")
		r.write("x", fmt.Sprint(i))
		r.commit("branch")
		r.press(8+i, do)
	}
	tr := r.load(Options{})
	tr.RemadeBy(func(sha string) (sides, own []string, err error) { return tr.Git.ByHash[sha].Parents, nil, nil })
	got, err := tr.Erased(tr.ByID["a/01"])
	if err != nil || len(got) != 1 || len(got[0].Wrote)+len(got[0].Gone) != 0 {
		t.Errorf("%+v, %v", got, err)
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

// On a branch that merged main, a record that only a landing merge wrote still has that one as its writer.
func TestAResultOfALandingSeenFromABranch(t *testing.T) {
	const own = "docs/streams/verify-outcomes/a/01-20260903T000000Z-aa.json"
	line := `{"ts": "2026-09-03T01:00:00Z", "brief": "a/01", "outcome": "verify-fail", "rows_passed": 1, "rows_total": 2, "sha": "abcdef0"}` + "\n"
	for _, again := range []bool{false, true} { // another merge wrote it once more
		r, day := newRepo(t), 0
		next := func() {
			day++
			t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("2026-09-%02dT00:00:00Z", 10+day))
		}
		commit := func(message string) { next(); r.commit(message) }
		r.stream("a", "| 01 | [One](brief-01.md) | 1 | S | verified | | |")
		r.write("docs/streams/a/brief-01.md", fmt.Sprintf(evidencePage, evidenceHead+evidenceRow("1", "pass exit=0", "2026-09-01")))
		commit("start")
		r.git("branch", "later")
		r.git("checkout", "-q", "-b", "side")
		r.write("x", "x")
		commit("branch")
		next()
		r.press(8, func() { r.write(own, line) })
		want := []string{"Merge"}
		if again {
			want = append(want, "Merge")
			r.git("rm", "-q", own)
			commit("away")
			r.git("checkout", "-q", "-b", "side")
			r.write("y", "y")
			commit("branch")
			next()
			r.press(9, func() { r.write(own, line) })
		}
		r.git("update-ref", "refs/remotes/origin/main", "HEAD")
		r.git("checkout", "-q", "later")
		r.write("z", "z")
		commit("open")
		next()
		r.git("merge", "-q", "--no-ff", "-m", "Take in main", "main")
		r.git("rm", "-q", own)
		commit("gone")
		for _, o := range []Options{{}, {Base: "origin/main"}} {
			tr := r.load(o)
			got, err := tr.Erased(tr.ByID["a/01"])
			if err != nil || len(got) != 1 || len(got[0].Gone) != 1 || got[0].Gone[0].Subject != "gone" {
				t.Fatalf("%+v %v", got, err)
			}
			var by []string
			for _, c := range got[0].Wrote {
				by = append(by, strings.Fields(c.Subject)[0])
			}
			if !slices.Equal(by, want) {
				t.Errorf("from %q it was written by %q, want %q", o.Base, by, want)
			}
		}
	}
}

// Where main and the branch each wrote a record, whoever settled that dropped the other one. What git put
// together of both is nobody's.
func TestAResultOfTwoSides(t *testing.T) {
	const own = "docs/streams/verify-outcomes/a/01-20260903T000000Z-aa.json"
	record := func(outcome, sha string) string {
		return "{\"ts\": \"2026-09-03T01:00:00Z\", \"brief\": \"a/01\",\n\n\n\n\"outcome\": \"" + outcome + "\",\n\n\n\n\"rows_passed\": 1, \"rows_total\": 2, \"sha\": \"" + sha + "\"}\n"
	}
	for name, c := range map[string]struct {
		branch, main string
		settle       string // "": git does
		wrote, gone  string
	}{
		"settled for main":  {record("verify-fail", "abcdef1"), record("verified", "abcdef2"), record("verified", "abcdef2"), "branch", "Merge"},
		"git puts together": {record("verify-fail", "abcdef0"), record("verified", "abcdef2"), "", "", "after"},
	} {
		t.Run(name, func(t *testing.T) {
			r, day := newRepo(t), 0
			next := func() { day++; t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("2026-09-%02dT00:00:00Z", 10+day)) }
			r.stream("a", "| 01 | [One](brief-01.md) | 1 | S | verified | | |")
			r.write("docs/streams/a/brief-01.md", fmt.Sprintf(evidencePage, evidenceHead+evidenceRow("1", "pass exit=0", "2026-09-01")))
			r.write(own, record("verified", "abcdef0"))
			next()
			r.commit("start")
			r.git("checkout", "-q", "-b", "side")
			r.write(own, c.branch)
			next()
			r.commit("branch")
			r.git("checkout", "-q", "main")
			r.write(own, c.main)
			next()
			r.commit("on main")
			next()
			if c.settle == "" {
				r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #8 from o/side", "side")
				r.write(own, record("verified", "abcdef3"))
				next()
				r.commit("after")
			} else {
				r.try("merge", "-q", "--no-ff", "--no-commit", "side")
				r.write(own, c.settle)
				r.commit("Merge pull request #8 from o/side")
			}
			tr := r.load(Options{})
			got, err := tr.Erased(tr.ByID["a/01"])
			if err != nil {
				t.Fatal(err)
			}
			first := func(cs []*Commit) string {
				if len(cs) == 0 {
					return ""
				}
				return strings.Fields(cs[0].Subject)[0]
			}
			if !slices.ContainsFunc(got, func(x Erased) bool { return len(x.Wrote) < 2 && first(x.Wrote) == c.wrote && first(x.Gone) == c.gone }) {
				for _, x := range got {
					t.Errorf("written by %q and gone by %q", first(x.Wrote), first(x.Gone))
				}
				t.Errorf("want %q and %q", c.wrote, c.gone)
			}
		})
	}
}

// What a merge changed is known of each on the way of the default branch, whatever its message says, also
// where an open change came by another way.
func TestTheFilesOfAnyLanding(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
	r.commit("start")
	r.git("branch", "later")
	r.git("checkout", "-q", "-b", "side")
	r.write("docs/x.md", "x")
	r.commit("branch")
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "--no-commit", "side")
	r.write("app.go", "package app\n")
	landed := r.commit("bring it in")
	files := func(tr *Tree) []string { return tr.Landed().ByHash[landed].Net }
	want := []string{"app.go", "docs/x.md"}
	tr := r.load(Options{})
	if got := files(tr); !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
	work := []string{}
	for _, l := range tr.Git.landings() {
		work = append(work, l.work...)
	}
	if !slices.Equal(work, []string{"docs/x.md", "app.go"}) {
		t.Errorf("the work that landed: %v", work)
	}
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "later")
	r.write("z", "z")
	r.commit("open")
	r.git("merge", "-q", "--no-ff", "-m", "Merge main", "main")
	if got := files(r.load(Options{Base: "origin/main"})); !slices.Equal(got, want) {
		t.Errorf("from an open change: %v", got)
	}
}

// The same goes for what landed in another repository.
func TestTheMergeOfALandingNextDoor(t *testing.T) {
	up := t.TempDir()
	at := func(name string) repo {
		r := newRepo(t)
		dir := filepath.Join(up, name)
		if err := os.Rename(r.dir, dir); err != nil {
			t.Fatal(err)
		}
		return repo{t, dir}
	}
	here, far := at("here"), at("far")
	far.write("src/a.go", "package a\n")
	far.commit("first (#1)")
	for number, own := range map[int]string{2: "", 3: "src/own.go"} {
		far.git("checkout", "-q", "-b", "side")
		far.write(fmt.Sprintf("docs/streams/z/brief-0%d.md", number), "x\n")
		far.commit("words\n\nBrief: h/a/01")
		far.press(number, func() {
			if own != "" {
				far.write(own, "package a\n")
			}
		})
	}
	here.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |")
	here.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\nself: h\ncell: c\nrepos:\n  h: {repo: o/n}\n  f: {repo: o/far}\n")
	here.write("docs/streams/a/brief-01.md", briefText("a/01", "delivery: [{in: f#2, covers: partial}, {in: f#3, covers: partial}]\n"))
	here.commit("the plan")
	var got []string
	for _, x := range here.load(Options{Repo: "o/n"}).There {
		got = append(got, fmt.Sprintf("#%d %t %d %v", x.PR, x.Work, len(x.Authors), slices.Contains(x.Files, "src/own.go")))
	}
	if slices.Sort(got); !slices.Equal(got, []string{"#2 false 1 false", "#3 true 2 true"}) {
		t.Errorf("%q", got)
	}
}

// Before 2.40 git cannot be told where two sides parted, and finds it itself.
func TestAGitThatCannotBeToldWhereTheyParted(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("no shell to stand in for an older git")
	}
	r := newRepo(t)
	r.write("a", twentyLines)
	r.commit("start")
	r.git("checkout", "-q", "-b", "side")
	r.write("a", twentyLines+"21\n")
	r.commit("branch")
	r.git("checkout", "-q", "main")
	r.write("a", "0\n"+twentyLines)
	r.commit("on main")
	r.git("merge", "-q", "--no-ff", "-m", "Merge side", "side")
	r.write("../old/git", "#!/bin/sh\nfor a; do case $a in --merge-base=*) echo \"unknown option\" >&2; exit 129;; esac; done\nexec '"+real+"' \"$@\"\n")
	if err := os.Chmod(filepath.Join(r.dir, "../old/git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(r.dir, "../old")+string(os.PathListSeparator)+os.Getenv("PATH"))
	tr := &Tree{Root: r.dir, Git: readHistory(t.Context(), r.dir, "HEAD")}
	tr.objects = objectsOf(r.dir)
	if j := tr.joining()(tr.Git.Head); j.tree == "" {
		t.Fatalf("git is not needed for this one: %+v", j)
	}
	if sides, _, err := tr.remake(t.Context())(tr.Git.Head); err != nil || len(sides) != 2 {
		t.Errorf("%v %v", sides, err)
	}
}
