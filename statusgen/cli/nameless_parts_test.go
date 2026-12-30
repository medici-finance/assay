package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The branch of a squashed pull request is not on main. Its commits that name no account are fetched where
// the forge is read, and only then, and nothing but objects comes of it.
func TestThePartsThatNameNobodyAreFetched(t *testing.T) {
	git := func(at string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", at, "-c", "user.name=w", "-c", "user.email=a@b"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	put := func(at, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(at, name), []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(at, "add", "-A")
		git(at, "commit", "-q", "-m", name)
	}
	far := t.TempDir()
	git(far, "init", "-q", "-b", "main")
	git(far, "config", "uploadpack.allowAnySHA1InWant", "true")
	if err := os.MkdirAll(filepath.Join(far, "docs", "streams"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(far, "docs/streams/start")
	git(far, "checkout", "-q", "-b", "work")
	put(far, "work")
	git(far, "checkout", "-q", "main")
	put(far, "main")
	git(far, "checkout", "-q", "work")
	git(far, "merge", "-q", "--no-ff", "-m", "Merge main", "main")
	merge, work := git(far, "rev-parse", "HEAD"), git(far, "rev-parse", "HEAD^1")
	git(far, "checkout", "-q", "main")
	git(far, "update-ref", "refs/pull/1/head", merge)
	git(far, "branch", "-q", "-D", "work")
	git(far, "tag", "there", merge)

	builder := fact.Actor{Login: "builder[bot]", UID: 10, Kind: "app"}
	for name, c := range map[string]struct {
		snapshot, origin string
		author           fact.Actor
		unread, short    bool
		gone             bool // one more is asked for, which the forge no longer has
		want             bool
		says             string
	}{
		"it names nobody":             {want: true},
		"it names an account":         {author: builder},
		"another one is gone":         {gone: true, want: true, says: "stays unknown"},
		"a short clone":               {short: true},
		"nobody read the parts":       {unread: true},
		"the forge is a saved read":   {snapshot: "read.json"},
		"the repository is not there": {origin: filepath.Join(far, "none"), says: "stays unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			here := filepath.Join(t.TempDir(), "clone")
			args := []string{"clone", "-q", "--no-tags"}
			if c.short {
				args = append(args, "--depth=1")
			}
			git(far, append(args, "file://"+far, here)...)
			git(here, "config", "remote.origin.tagOpt", "--tags") // no setting makes it fetch more
			git(here, "config", "fetch.prune", "true")
			if c.short {
				defer func() {
					if err := exec.Command("git", "-C", here, "cat-file", "-e", merge).Run(); err == nil {
						t.Error("it fetched into a history that is cut off, where that settles nothing")
					}
				}()
			}
			if c.origin != "" {
				git(here, "remote", "set-url", "origin", c.origin)
			}
			var said bytes.Buffer
			call := &Call{Ctx: t.Context(), Err: &said, In: strings.NewReader(""), Env: os.Environ()}
			call.Snapshot = c.snapshot
			tr, err := tree.Load(t.Context(), tree.Options{Root: here, Env: []string{}})
			if err != nil {
				t.Fatal(err)
			}
			squash := &tree.Signed{SHA: "s"}
			if !c.unread {
				squash.Parts = tree.Read(tree.Signed{SHA: work, Author: builder}, tree.Signed{SHA: merge, Author: c.author}, tree.Signed{SHA: merge, Author: c.author})
			}
			if c.gone {
				squash.Parts.Add(tree.Signed{SHA: strings.Repeat("0a", 20)})
			}
			tr.Forge = &tree.Forge{Commits: map[string]*tree.Signed{"s": squash}}
			refs := git(here, "for-each-ref")
			call.nameless(tr)
			told := said.String()
			if _, err := tr.Remade(merge); (err == nil) != c.want {
				t.Errorf("wrote nothing, or not: %v", err)
			}
			if now := git(here, "for-each-ref"); now != refs {
				t.Errorf("refs moved:\n%s\n%s", refs, now)
			}
			if _, err := os.Stat(filepath.Join(here, ".git", "FETCH_HEAD")); err == nil {
				t.Error("it left a FETCH_HEAD")
			}
			if c.want { // it is here now, so nothing is fetched again, however far main moved
				git(far, "commit", "-q", "--allow-empty", "-m", "later")
				call.nameless(tr)
				if now := git(here, "for-each-ref"); now != refs {
					t.Errorf("refs moved the second time:\n%s\n%s", refs, now)
				}
			}
			if (c.says == "") != (told == "") || !strings.Contains(told, c.says) || c.says == "" && said.Len() > 0 {
				t.Errorf("it said %q", said.String())
			}
		})
	}
}

// Asking for one after the other takes no more time in all than one read may.
func TestFetchingPartsHasOneLimit(t *testing.T) {
	r := newRepo(t)
	r.git("config", "remote.origin.uploadpack", "sleep 1; false")
	r.git("config", "remote.origin.url", r.dir)
	var commits []string
	for i := range 12 {
		commits = append(commits, fmt.Sprintf("%040x", i+1))
	}
	c := &Call{Ctx: t.Context(), Err: io.Discard, In: strings.NewReader(""), Env: os.Environ()}
	began := time.Now()
	err := c.fetchParts(r.dir, commits, 3*time.Second)
	if took := time.Since(began); err == nil || !strings.Contains(err.Error(), "no answer in 3s") || took < 2*time.Second || took > 6*time.Second {
		t.Errorf("%v after %s", err, took)
	}
}

// A command that reads the forge looks for those commits itself.
func TestTheBoardLooksForThePartsThatNameNobody(t *testing.T) {
	bin := t.TempDir()
	buildInto(t, bin)
	stub := `#!/bin/sh
kind=$1

by='{"login":"builder[bot]","id":10,"type":"Bot"}'
case "$kind" in
commit)
	all=
	while [ $# -gt 0 ]; do
		[ "$1" != --sha ] || all="$all${all:+,}"'{"repo":"acme/app","sha":"'"$2"'","verified":false,"author":'"$by"',"committer":null,"changes":[{"number":7,"mergeCommitSha":"'"$2"'","author":'"$by"'}]}'
		shift
	done
	echo '{"schema":1,"commits":['"$all"']}' ;;
change-commits) echo '{"schema":1,"items":[{"repo":"acme/app","number":7,"changeCommits":{"complete":true,"commits":[{"sha":"'"$PART"'","verified":false,"author":null,"committer":null}]}}]}' ;;
changes) echo '{"schema":1,"repos":[{"repo":"acme/app","incomplete":false,"changes":[]}]}' ;;
issue-list) echo '{"schema":1,"repos":[{"repo":"acme/app","incomplete":false,"issues":[]}]}' ;;
*) echo "deskread: refused: $kind" >&2; exit 5 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	jobRoster(t)
	r.write("src/01.txt", "x\n")
	r.commit(worker, "add it\n\nBrief: alpha/01")
	far := r
	far.dir = filepath.Join(t.TempDir(), "far")
	r.git("clone", "-q", r.dir, far.dir)
	far.git("config", "uploadpack.allowAnySHA1InWant", "true")
	far.git("checkout", "-q", "-b", "side")
	part := far.commit("a@b", "nobody's")
	r.git("config", "--unset-all", "url."+r.dir+".insteadOf")
	r.git("config", "url."+far.dir+".insteadOf", "https://github.com/acme/app.git")
	cmd := exec.Command(filepath.Join(bin, "statusgen"), "--root", r.dir, "board", "--check", "--forge", "--now", "2030-01-02T03:04:05Z")
	cmd.Env = append(os.Environ(), "PART="+part)
	out, _ := cmd.CombinedOutput() // the board is an old one, which is no concern here
	if err := exec.Command("git", "-C", r.dir, "cat-file", "-e", part).Run(); err != nil {
		t.Errorf("the part was not fetched:\n%s", out)
	}
}
