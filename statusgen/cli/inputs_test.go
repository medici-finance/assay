package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ruledAt = "https://github.com/acme/app/issues/5#issuecomment-77"

// ruled is a repository where a person approved a design, and a forge that says so: one file for each
// kind of read, which a test may change. judge asks the gate about the last commit and keeps what it was
// judged on.
func ruled(t *testing.T) (r repo, says repo, judge func() string) {
	r = newRepo(t)
	r.trunk()
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: acme\nrepos:\n  app: {cell: acme, repo: acme/app}\n  lib: {cell: acme, repo: acme/"+filepath.Base(r.dir)+"-lib}\n")
	r.write(one, brief("01", "depends: [\"lib:beta/01\"]\n"))
	r.write("docs/streams/decisions/DR-a-way-to-store.md", "---\nid: DR-a-way-to-store\ndecided-by: \"human:ada\"\nruling: \""+ruledAt+"\"\n---\n")
	r.commit(worker, "link the ruling")
	jobRoster(t)
	t.Setenv("ASSAY_ALLOWED_REPOS", "acme/app:public,acme/"+filepath.Base(r.dir)+"-lib:public")

	says = repo{T: t, dir: t.TempDir()}
	item := func(kind, what string) {
		says.write(kind, `{"schema":1,"items":[{"repo":"acme/app","number":5,`+what+`}],"usage":{"requests":1}}`)
	}
	item("issue", `"issue":{"state":"open","title":"where","body":"which?","labels":[],"author":{"login":"ada","id":20,"type":"User"}}`)
	item("comments", `"comments":[{"databaseId":77,"authorLogin":"ada","authorId":20,"authorType":"User","body":"approve DR-a-way-to-store","createdAt":"2029-12-01T00:00:00Z","updatedAt":"2029-12-01T00:00:00Z"}]`)
	item("trust", `"trust":{"bodyHistoryKnown":true}`)
	item("label-events", `"labelEvents":{"complete":true,"events":[]}`)
	item("issue-states", `"issueStates":{"complete":true,"events":[]}`)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte("#!/bin/sh\necho \"$*\" >> \"$SAYS/asked\"\ncat \"$SAYS/$1\" 2>/dev/null && exit 0\necho \"deskread: refused: $1\" >&2\nexit 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SAYS", says.dir)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return r, says, func() string {
		t.Helper()
		file := filepath.Join(t.TempDir(), "inputs")
		if code, out, errs := r.run("decision-gate", "--decision-gate-base", "HEAD^", "--rev", "HEAD", "--inputs", file); code != Yes {
			t.Fatalf("%d %s%s", code, out, errs)
		}
		return file
	}
}

// regression: #10475
func TestInputsThatDidNotChange(t *testing.T) {
	r, says, judge := ruled(t)
	file := judge()
	if asked := says.read("asked"); !strings.Contains(asked, "comments") {
		t.Fatalf("the ruling was not read, so this shows nothing: %s", asked)
	}
	says.write("comments", strings.Replace(says.read("comments"), `"requests":1`, `"requests":9`, 1)) // what a read costs
	if code, out, errs := r.run("gate-inputs", "--inputs", file); code != Yes || !strings.Contains(out, "unchanged") {
		t.Errorf("%d %s%s", code, out, errs)
	}
}

// regression: #10475
func TestInputsThatChanged(t *testing.T) {
	beside := func(r repo) repo { return repo{T: r.T, dir: r.dir + "-lib"} }
	for name, c := range map[string]struct {
		change func(r, says repo)
		code   int
		out    string
	}{
		"the approval is withdrawn": {func(_, says repo) {
			says.write("comments", `{"schema":1,"items":[{"repo":"acme/app","number":5,"comments":[]}]}`)
		}, No, "comments"},
		"the approval is edited": {func(_, says repo) {
			says.write("comments", strings.Replace(says.read("comments"), `"updatedAt":"2029-12-01`, `"updatedAt":"2029-12-02`, 1))
		}, No, "comments"},
		"the issue is closed": {func(_, says repo) {
			says.write("issue", strings.Replace(says.read("issue"), "open", "closed", 1))
		}, No, "issue"},
		"the forge does not answer": {func(_, says repo) {
			if err := os.Remove(filepath.Join(says.dir, "comments")); err != nil {
				says.Fatal(err)
			}
		}, Unchecked, "comments"},
		"the forge answers in part": {func(_, says repo) {
			says.write("comments", `{"schema":1,"items":[],"partial":[{"repo":"acme/app","number":5,"reason":"unavailable"}]}`)
		}, Unchecked, "comments"},
		"somebody is trusted no more": {func(r, _ repo) { r.Setenv("ASSAY_BLESS_LOGIN", "eve:21") }, No, "roster"},
		"origin is another":           {func(r, _ repo) { r.git("config", "remote.origin.url", "https://github.com/acme/other.git") }, No, "origin"},
		"the board beside it": {func(r, _ repo) {
			beside(r).write("docs/streams/beta/brief-01-one.md", strings.Replace(brief("01", "depends: []\n"), "effort: S", "effort: L", 1))
		}, No, "board"},
		"a clone beside it": {func(r, _ repo) {
			b := beside(r)
			b.me = new(string)
			b.commit(worker, "more")
		}, No, "clone"},
	} {
		t.Run(name, func(t *testing.T) {
			r, says, judge := ruled(t)
			b := beside(r)
			b.me = new(string)
			b.write("docs/streams/beta/README.md", "# Beta\n")
			b.write("docs/streams/beta/brief-01-one.md", brief("01", "depends: []\n"))
			b.git("init", "-q", "-b", "main")
			b.git("config", "remote.origin.url", "https://github.com/acme/"+filepath.Base(b.dir)+".git")
			b.commit(worker, "start")
			if name == "a clone beside it" { // whose pull request the brief waits for
				r.write(one, brief("01", "depends: []\ndelivers: [{in: \"acme/"+filepath.Base(b.dir)+"#3\"}]\n"))
				r.commit(worker, "link the ruling and cite acme/"+filepath.Base(b.dir)+"#3")
			}
			file := judge()
			c.change(r, says)
			if code, out, errs := r.run("gate-inputs", "--inputs", file); code != c.code || !strings.Contains(out+errs, c.out) {
				t.Errorf("%d, want %d with %s: %s%s", code, c.code, c.out, out, errs)
			}
		})
	}
}

// A judgement that was not clean leaves nothing to go by, not even what an earlier one left.
//
// regression: #10475
func TestInputsOfNoCleanJudgement(t *testing.T) {
	r, says, judge := ruled(t)
	file := judge()
	says.write("comments", `{"schema":1,"items":[{"repo":"acme/app","number":5,"comments":[]}]}`)
	if code, out, _ := r.run("decision-gate", "--decision-gate-base", "HEAD^", "--rev", "HEAD", "--inputs", file); code == Yes {
		t.Fatalf("nobody ruled and it is clean: %s", out)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the record of the earlier judgement is still there: %v", err)
	}
	for name, text := range map[string]string{"none": "", "empty": "{}", "other": `{"schema":2}`, "more": `{"schema":1,"judge":"me"}`, "cut": `{"schema":1,`} {
		p := filepath.Join(t.TempDir(), "inputs")
		if name != "none" {
			if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if code, out, _ := r.run("gate-inputs", "--inputs", p); code != Unchecked {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
	for _, args := range []string{"--pr 7", "--forge-snapshot x", "--ci-workflow-token"} {
		if code, out, errs := r.run(append(strings.Fields("decision-gate --decision-gate-base HEAD^ --inputs "+file), strings.Fields(args)...)...); code != Unchecked || !strings.Contains(errs, "--inputs") {
			t.Errorf("%s: %d %s%s", args, code, out, errs)
		}
	}
}
