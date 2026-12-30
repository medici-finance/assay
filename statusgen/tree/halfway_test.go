package tree

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Several gits read for one tree, and each of them may die in the middle of what it says. What it
// would have said is then not known. It must never look as if there were nothing.
func TestAGitThatDiesHalfwayLeavesNothingOut(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	up := t.TempDir()
	dir := func(name string) repo {
		r := newRepo(t)
		if err := os.Rename(r.dir, filepath.Join(up, name)); err != nil {
			t.Fatal(err)
		}
		return repo{t, filepath.Join(up, name)}
	}
	here, far := dir("here"), dir("far")
	far.write("src/a.go", "package a\n")
	far.commit("first (#1)")
	far.write("src/b.go", "package a\n")
	far.commit("work (#2)\n\nBrief: a/02")
	far.write("src/c.go", "package a\n")
	far.commit("more (#3)\n\nBrief: a/03")

	const at = "docs/streams/a/"
	page := func(num, extra, run string) {
		here.write(at+"brief-"+num+".md", briefText("a/"+num, extra+"checks:\n- {id: \"1\", class: ci, run: \""+run+"\"}\n"))
	}
	imported := func(num string) {
		here.write(at+"records/"+num+"/import.jsonl", `{"v":1,"kind":"state","brief":"a/`+num+`","at":"2026-01-01T00:00:00Z","basis":"imported","state":{"to":"todo"}}`+"\n")
	}
	here.stream("a")
	here.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\nself: h\ncell: c\nrepos:\n  h: {repo: o/n}\n  f: {repo: o/far}\n")
	page("01", "", "make a")
	page("02", "delivery: [{in: f#2, covers: full}]\n", "sh check.sh")
	page("03", "", "make a")
	here.write("check.sh", "one\n")
	here.commit("the plan")
	imported("01")
	imported("02")
	imported("03")
	conversion := here.commit("converted (#1)")
	page("01", "", "make b")
	base := here.commit("other checks (#2)\n\nBrief: a/01")
	here.git("branch", "theirs")
	here.write("code.go", "package x\n")
	here.write("check.sh", "two\n")
	page("01", "owner: ada\n", "make c")
	here.commit("the work\n\nBrief: a/01")
	page("02", "delivery: [{in: f#2, covers: full}]\nowner: ada\n", "sh check.sh")
	here.commit("the page")

	say := func(v ...any) string {
		s, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(s)
	}
	type view struct {
		gaps              []string
		blocked           bool
		commits, there    []string
		changed           string
		briefs, questions map[string]string // each an answer, or "unread: " and why
	}
	look := func(rev string) (v view, err error) {
		tr, err := Load(context.Background(), Options{Root: here.dir, Repo: "o/n", Rev: rev, Base: "theirs", Env: private})
		if err != nil {
			return v, err
		}
		v.briefs, v.questions = map[string]string{}, map[string]string{}
		for _, c := range tr.Git.Commits {
			v.commits = append(v.commits, say(c.Hash, c.Files, c.Code, c.Wrote, c.Briefs))
		}
		for _, x := range tr.There {
			v.there = append(v.there, say(x))
		}
		answer := func(k string, err error, a ...any) {
			if v.questions[k] = say(a...); err != nil {
				v.questions[k] = "unread: " + err.Error()
			}
		}
		sides := map[string]*Tree{"now": tr}
		if tr.Base != nil {
			sides["base"] = tr.Base
			v.changed = say(tr.Changed)
		}
		for side, x := range sides {
			for id, b := range x.ByID {
				k := side + " " + string(id)
				v.briefs[k] = say(b.Checks, b.Events, b.State.Status, b.Meta)
				if x.Landed() == nil {
					continue
				}
				for _, c := range x.Landed().Commits {
					if len(c.Parents) == 0 {
						continue
					}
					before, after, err := x.ChecksAround(b, c)
					answer(k+" checks "+c.Subject, err, before, after)
					name, err := x.pageAt(b, c.Hash)
					answer(k+" page "+c.Subject, err, name)
					fields, err := x.fieldsAt(b, c.Hash)
					answer(k+" fields "+c.Subject, err, fields)
					edits, err := x.PageEdits(b, c)
					var told []string
					for _, e := range edits {
						told = append(told, e.Landing.Hash+strings.Join(e.Fields, " "))
					}
					answer(k+" edits "+c.Subject, err, told)
				}
			}
		}
		found, unread := tr.NextDoor()
		answer("next door", nil, found)
		if len(unread) > 0 {
			answer("next door", fmt.Errorf("%q", unread))
		}
		for _, g := range tr.Gaps {
			v.gaps = append(v.gaps, g.Path+": "+g.Why)
			v.blocked = v.blocked || g.Blocks
		}
		return v, nil
	}
	want := map[string]view{}
	for _, rev := range []string{"", "HEAD"} {
		v, err := look(rev)
		if err != nil || v.blocked || v.changed == "" || len(v.commits) != 5 || len(v.there) != 1 || !strings.Contains(v.questions["next door"], "o/far") || len(v.briefs) != 6 {
			t.Fatalf("the healthy one: %v %v %q %d commits, there %q, next door %s, %d briefs, %q", err, v.blocked, v.changed, len(v.commits), v.there, v.questions["next door"], len(v.briefs), v.gaps)
		}
		for k, a := range v.questions {
			if strings.HasPrefix(a, "unread") {
				t.Fatalf("%s: %s", k, a)
			}
		}
		want[rev] = v
	}

	bin, once := t.TempDir(), filepath.Join(t.TempDir(), "died")
	script := "#!/bin/sh\ncase \" $* \" in $DIES) if mkdir \"$DIED\" 2>/dev/null || [ -n \"$ALL_DIE\" ]; then \"" + real + "\" \"$@\" | { dd bs=1 count=\"$DIES_AFTER\" 2>/dev/null; kill -9 $$; }; fi;; esac\nexec \"" + real + "\" \"$@\"\n"
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DIED", once)
	for name, args := range map[string]string{
		"the log":                `*here*" log --format"*`,
		"the files":              `*" diff-tree "*`,
		"the pages":              `*here*" cat-file "*`,
		"the tree of the commit": `*here*" ls-tree -r -z HEAD "*`,
		"the tree of the base":   `*" ls-tree "*` + base + `*`,
		"the tree as converted":  `*" ls-tree "*` + conversion + `*`,
		"the log of the other":   `*far*" log "*--first-parent*`,
		"the files of the other": `*far*" log "*" --raw "*`,
		"the pages of the other": `*far*" ls-tree "*`,
	} {
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(strings.ReplaceAll(script, "$DIES)", args+")")), 0o755); err != nil {
			t.Fatal(err)
		}
		died := 0
		at := []int{0, 300, 2000}
		switch name { // where it ends between a commit and its files, too
		case "the files":
			for n := 100; n < 1800; n += 100 {
				at = append(at, n)
			}
		case "the files of the other":
			for n := 100; n < 400; n += 25 {
				at = append(at, n)
			}
		}
		for i := range 2 * len(at) {
			after, all := at[i/2], []string{"", "yes"}[i%2]
			t.Setenv("ALL_DIE", all)
			for rev, want := range want {
				t.Setenv("DIES_AFTER", fmt.Sprint(after))
				_ = os.Remove(once)
				got, err := look(rev)
				if _, no := os.Stat(once); no != nil {
					continue // this load asks no such git
				}
				died++
				if err != nil {
					continue
				}
				wrong := func(what string) {
					t.Errorf("%s ends after %d bytes, rev %q, all %q: %s", name, after, rev, all, what)
				}
				told := !slices.Equal(got.gaps, want.gaps)
				for i, c := range got.commits {
					if !slices.Contains(want.commits, c) {
						wrong("commit " + fmt.Sprint(i) + " is " + c)
					}
				}
				if len(got.commits) != len(want.commits) && !told {
					wrong("commits are gone and nobody says so")
				}
				if len(got.there) != len(want.there) && !told && name != "the files of the other" { // where a rule finds it missing
					wrong("a landing over there is gone and nobody says so")
				}
				for _, x := range got.there {
					if !slices.Contains(want.there, x) {
						wrong("over there landed " + x)
					}
				}
				if got.changed != want.changed && (got.changed != "" || !got.blocked) {
					wrong("the change is " + got.changed)
				}
				for k, b := range got.briefs {
					if b != want.briefs[k] && !got.blocked {
						wrong(k + " is " + b)
					}
				}
				for k, a := range got.questions {
					if a != want.questions[k] && !strings.HasPrefix(a, "unread") && !got.blocked {
						wrong(k + ": " + a + "\nwant " + want.questions[k])
					}
				}
			}
		}
		t.Logf("%s: %d ended early", name, died)
		if died == 0 {
			t.Errorf("%s: no git that reads this was started", name)
		}
	}
}
