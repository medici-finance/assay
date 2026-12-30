package tree

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A pass holds for the script that ran. Who weakens the script, or a file of verify.d that it uses,
// asks another question, though no word of the brief changes.
func TestAScriptIsPartOfItsCheck(t *testing.T) {
	const dir = "docs/streams/a/verify.d/"
	page := func(commit string) string {
		return briefText("a/01", "") + "\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `bash " + dir + "01.sh` | exit 0 |\n| 2 | `make a` | exit 0 |\n\n## Evidence\n### x\n" +
			"| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n" +
			"| 1 | `bash " + dir + "01.sh` | pass exit=0 | sha256:0123456789ab | 2026-01-02 | v[bot] @ " + commit + " |\n| 2 | `make a` | pass exit=0 | sha256:0123456789ab | 2026-01-02 | v[bot] @ " + commit + " |\n"
	}
	r := newRepo(t)
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | implemented | | |")
	r.write(dir+"01.sh", "source \"$(dirname \"$0\")/lib.sh\"; check it\n")
	r.write(dir+"lib.sh", "check() { grep -q done src/1; }\n")
	r.write(dir+"notes.txt", "nobody reads this\n")
	r.write("docs/streams/a/brief-01.md", page("0000000"))
	ran := r.commit("a script")
	r.write("docs/streams/a/brief-01.md", page(ran))
	base := r.commit("ran")

	result := func(tr *Tree, id string) fact.Result { return tr.ByID["a/01"].State.Result[id].Result }
	tr := r.load(Options{})
	if result(tr, "1") != fact.Pass || result(tr, "2") != fact.Pass {
		t.Fatalf("the script as it ran: %v", tr.ByID["a/01"].State.Result)
	}
	r.write(dir+"notes.txt", "still nobody\n")
	if tr := r.load(Options{}); result(tr, "1") != fact.Pass {
		t.Error("a file the script does not use made the pass stale")
	}
	for _, how := range []string{"in the working tree", "in a commit"} {
		r.write(dir+"lib.sh", "check() { true; }\n")
		tr := r.load(Options{Base: base})
		if result(tr, "1") == fact.Pass || result(tr, "2") != fact.Pass || result(tr.Base, "1") != fact.Pass {
			t.Errorf("%s: %v, on the base %v", how, tr.ByID["a/01"].State.Result, tr.Base.ByID["a/01"].State.Result)
		}
		if tr.ByID["a/01"].Checks[0].Script == tr.Base.ByID["a/01"].Checks[0].Script {
			t.Errorf("%s: head and base have the same script", how)
		}
		r.commit("weaker")
	}
	r.git("reset", "-q", "--hard", base)
	r.write("docs/archive/keep.md", "")
	r.git("mv", "docs/streams/a", "docs/archive/a")
	r.commit("put away")
	if tr := r.load(Options{Base: base}); result(tr, "1") != fact.Pass || tr.ByID["a/01"].Checks[0].Script != tr.Base.ByID["a/01"].Checks[0].Script {
		t.Errorf("after the stream was put away: %v", tr.ByID["a/01"].State.Result)
	}
	r.write("docs/archive/a/brief-01.md", page("0000000"))
	if tr := r.load(Options{}); result(tr, "1") == fact.Pass || result(tr, "2") != fact.Pass {
		t.Errorf("nobody knows at which commit it ran: %v", tr.ByID["a/01"].State.Result)
	}
}

// Who has no tree gets the scripts that one gives, and no answer about a commit that is not there.
func TestScriptsWithoutATree(t *testing.T) {
	r := newRepo(t)
	const script = "docs/streams/a/verify.d/01.sh"
	r.write(script, "test it\n")
	at := r.commit("a script")
	r.write(script, "true\n")
	r.commit("weaker")
	checks := []fact.Check{{ID: "1", Run: "sh " + script}, {ID: "2", Run: "make a"}}
	want, err := r.load(Options{}).ScriptedAt(context.Background(), at, checks)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ScriptedIn(context.Background(), r.dir, at, checks)
	if err != nil || got[0].Script == "" || got[0].Script != want[0].Script || got[1].Script != "" || checks[0].Script != "" {
		t.Errorf("%+v, %v; want %+v", got, err, want)
	}
	nowhere := strings.Repeat("d", 40)
	if got, err := ScriptedIn(context.Background(), r.dir, nowhere, checks); err == nil {
		t.Errorf("a commit that is not there: %+v", got)
	}
	if got, err := ScriptedIn(context.Background(), r.dir, nowhere, checks[1:]); err != nil || len(got) != 1 {
		t.Errorf("no script to read: %+v, %v", got, err)
	}
}

// A script that the commit lists and git cannot read is no missing script. Neither is one whose folder
// cannot be read. A word that is a folder, a path in a submodule and a path that nobody lists are.
func TestAScriptThatCannotBeRead(t *testing.T) {
	const dir = "docs/streams/a/verify.d"
	for name, c := range map[string]struct {
		run, lost string // the command, and what git loses
		bad       bool
	}{
		"nothing is lost":         {run: "sh " + dir + "/01.sh"},
		"the script":              {"sh " + dir + "/01.sh", dir + "/01.sh", true},
		"one that it calls":       {"sh " + dir + "/01.sh", dir + "/lib.sh", true},
		"their folder":            {"sh " + dir + "/01.sh", dir, true},
		"a folder further up":     {"sh " + dir + "/01.sh", "docs", true},
		"the whole commit":        {"sh " + dir + "/01.sh", "", true},
		"a file beside it":        {"sh " + dir + "/01.sh", dir + "/notes.txt", false},
		"a script nobody has":     {"sh " + dir + "/02.sh", dir + "/01.sh", false},
		"a folder":                {"ls " + dir + "/sub", dir + "/01.sh", false},
		"a folder that is lost":   {"ls " + dir + "/sub", dir + "/sub", true},
		"a script in no folder":   {"sh docs/x/verify.d/01.sh", dir, false},
		"a script of a submodule": {"sh mod/verify.d/01.sh", dir, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			r.write(dir+"/01.sh", ". ./lib.sh; ls sub 02.sh\n")
			r.write(dir+"/lib.sh", "true\n")
			r.write(dir+"/notes.txt", "a note\n")
			r.write(dir+"/sub/x", "x\n")
			r.git("add", ".")
			r.git("update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("d", 40)+",mod")
			r.git("commit", "-q", "-m", "scripts")
			if name != "nothing is lost" {
				h := r.git("rev-parse", "HEAD:"+c.lost)
				if err := os.Remove(filepath.Join(r.dir, ".git/objects", h[:2], h[2:])); err != nil {
					t.Fatal(err)
				}
			}
			got, err := ScriptedIn(context.Background(), r.dir, "HEAD", []fact.Check{{ID: "1", Run: c.run}})
			if (err != nil) != c.bad {
				t.Errorf("%+v, %v", got, err)
			}
		})
	}
}

func TestCheckEditsShowScripts(t *testing.T) {
	r := newRepo(t)
	page, script := "docs/streams/a/brief-01-x.md", "docs/streams/b/verify.d/it.sh"
	r.write("docs/streams/a/README.md", "---\nformat: records-v1\n---\n# a\n")
	r.write(script, "test it\n")
	r.write(page, briefText("a/01", "checks:\n  - {id: c1, class: ci, run: \"./"+script+"\", expect: [{kind: exit, value: \"0\"}]}\n"))
	r.commit("start")
	r.git("checkout", "-q", "-b", "side")
	r.write(script, "true\n")
	r.commit("weaker")
	r.git("checkout", "-q", "main")
	r.write("other", "x")
	r.commit("something else")
	r.git("merge", "-q", "--no-ff", "-m", "merge it", "side")
	merged := r.git("rev-parse", "HEAD")
	r.write("docs/streams/b/verify.d/another.sh", "x\n")
	r.commit("not its script")

	tr := r.load(Options{})
	got, err := tr.CheckEdits(context.Background(), tr.ByID["a/01"])
	if err != nil || len(got) != 1 || got[0].Commit != merged || got[0].Was.Script == got[0].Now.Script || got[0].Now.Script != tr.ByID["a/01"].Checks[0].Script {
		t.Errorf("%v %+v", err, got)
	}

	// The page and the script change by turns, and once together.
	r.write(page, strings.Replace(briefText("a/01", "checks:\n  - {id: c1, class: ci, run: \"./"+script+"\", expect: [{kind: exit, value: \"1\"}]}\n"), "T a/01", "another title", 1))
	asked := r.commit("the page asks something else")
	r.write(script, "false\n")
	r.write(page, briefText("a/01", "checks:\n  - {id: c1, class: ci, run: \"./"+script+"\", expect: [{kind: exit, value: \"2\"}]}\n"))
	both := r.commit("both")
	r.write(script, "echo\n")
	last := r.commit("the script")
	tr = r.load(Options{})
	got, err = tr.CheckEdits(context.Background(), tr.ByID["a/01"])
	var at []string
	for _, e := range got {
		at = append(at, e.Commit)
	}
	if want := []string{merged, asked, both, last}; err != nil || !slices.Equal(at, want) {
		t.Errorf("%v %q, want %q", err, at, want)
	}
	for _, g := range []*Git{{Head: tr.Git.Head, Shallow: true}, {}} {
		if _, err := (&Tree{Root: tr.Root, Git: g}).CheckEdits(context.Background(), tr.ByID["a/01"]); err == nil {
			t.Error("a history that was not read to its start shows no edits, and is taken for whole")
		}
	}
}

// An answer to an older question does not become one to today's because the script is known.
func TestAnOldAnswerKeepsItsQuestion(t *testing.T) {
	r := newRepo(t)
	const script = "docs/streams/a/verify.d/01.sh"
	r.write(script, "check it\n")
	at := r.commit("x")
	cat, err := openCat(context.Background(), r.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cat.close()
	now := fact.Check{ID: "1", Class: "ci", Run: "bash " + script, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
	old := now
	old.Run += " --less"
	run := func(commit string) fact.Event {
		return fact.Event{Kind: fact.KRun, Commit: commit, Run: &fact.Run{Checks: []fact.CheckResult{{ID: "1", Hash: now.Hash()}, {ID: "1", Hash: old.Hash()}, {ID: "2", Hash: old.Hash()}}}}
	}
	got := atItsScript([]fact.Event{run(at), run(""), {Kind: fact.KReview, Commit: at}}, []fact.Check{now}, cat)
	if c := got[0].Run.Checks; c[0].Hash == now.Hash() || c[1].Hash != old.Hash() || c[2].Hash != old.Hash() {
		t.Errorf("%+v", c)
	}
	if c := got[1].Run.Checks; c[0].Hash != now.Hash() {
		t.Errorf("nobody knows which script ran: %+v", c)
	}
}
