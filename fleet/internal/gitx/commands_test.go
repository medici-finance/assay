package gitx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// Every git command of the mirror as a whole: its arguments, its input and what is set for it, and what is made of git's answer. A flag
// that goes missing shows in no other test when it only matters for a repository that somebody else has prepared.
func TestEveryCommandOfTheMirror(t *testing.T) {
	bin, dir := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
printf 'git' >> "$TOLD"; for a in "$@"; do printf ' [%s]' "$a" >> "$TOLD"; done; echo >> "$TOLD"
env | grep '^GIT_\|^LC_ALL' | LC_ALL=C sort | tr '\n' ' ' >> "$TOLD"; echo "in: $(tr '\0\n' '~|')" >> "$TOLD"
n=$(cat "$TOLD.n"); echo $((n+1)) > "$TOLD.n"
[ -f "$TOLD.$n" ] && cat "$TOLD.$n"
[ -f "$TOLD.$n.fails" ] && { echo "fatal: it says why" >&2; exit "$(cat "$TOLD.$n.fails")"; }
exit 0
`
	if err := testprog.Write(filepath.Join(bin, "git"), []byte(script)); err != nil {
		t.Fatal(err)
	}
	for _, e := range os.Environ() {
		if k, _, _ := strings.Cut(e, "="); strings.HasPrefix(k, "GIT_") || k == "LC_ALL" {
			t.Setenv(k, "")
			_ = os.Unsetenv(k)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	r, at := Repo("/mirror"), time.Unix(1700000000, 0)
	a, b, d := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("d", 40)
	const usual = "GIT_CONFIG_NOSYSTEM=1 GIT_TERMINAL_PROMPT=0 LC_ALL=C in: "
	say := func(v any, err error) string { return strings.TrimSpace(fmt.Sprint(v, " ", err)) }
	for i, c := range []struct {
		name    string
		answers string // of the commands in turn, between "---"; "exit N" at the end of one makes it fail
		do      func() string
		told    string // each command, and below it its environment and input if they are not the usual ones
		is      string
	}{
		{"init", "", func() string { return say(Init(t.Context(), dir+"/m.git")) }, "init [-q] [--bare] [--initial-branch=main] [DIR/m.git]\nin: \nin DIR/m.git config [transfer.fsckObjects] [true]\nin DIR/m.git config [gc.auto] [0]\nin DIR/m.git config [core.hooksPath] [/dev/null]\nin DIR/m.git config [http.receivepack] [false]\nin DIR/m.git config [http.uploadpack] [true]", "DIR/m.git <nil>"},
		{"init fails", "nexit 128", func() string { return say(Init(t.Context(), dir+"/m.git")) }, "init [-q] [--bare] [--initial-branch=main] [DIR/m.git]\nin: ", "git init: nfatal: it says why"},
		{"init cannot set", "---exit 4", func() string { return say(Init(t.Context(), dir+"/m.git")) }, "init [-q] [--bare] [--initial-branch=main] [DIR/m.git]\nin: \nin DIR/m.git config [transfer.fsckObjects] [true]", "git config: exit status 4: fatal: it says why"},
		{"has", "x", func() string { return fmt.Sprint(r.Has(t.Context(), a)) }, "rev-parse [--quiet] [--verify] [A^{tree}]", "true"},
		{"has not", "exit 1", func() string { return fmt.Sprint(r.Has(t.Context(), a)) }, "rev-parse [--quiet] [--verify] [A^{tree}]", "false"},
		{"contains", "", func() string { return say(r.Contains(t.Context(), a, b)) }, "merge-base [--is-ancestor] [B] [A]", "true <nil>"},
		{"contains not", "exit 1", func() string { return say(r.Contains(t.Context(), a, b)) }, "merge-base [--is-ancestor] [B] [A]", "false <nil>"},
		{"contains fails", "exit 128", func() string { return say(r.Contains(t.Context(), a, b)) }, "merge-base [--is-ancestor] [B] [A]", "false git merge-base: exit status 128: fatal: it says why"},
		{"parents", "A B D\n", func() string { return say(r.Parents(t.Context(), a)) }, "rev-list [--parents] [-n1] [A]", "[B D] <nil>"},
		{"trailers", "A v w\nB\nD x\n", func() string { return say(r.Trailers(t.Context(), a, b, "K")) }, "log [--first-parent] [--grep=^K: ] [--format=%H %(trailers:key=K,valueonly,separator=%x20)] [B] [^A]", "map[v:A w:A x:D] <nil>"},
		{"trailers from the beginning", "", func() string { return say(r.Trailers(t.Context(), "", b, "K")) }, "log [--first-parent] [--grep=^K: ] [--format=%H %(trailers:key=K,valueonly,separator=%x20)] [B]", "map[] <nil>"},
		{"both", "A\tv w\tx\nB\tv\tx\nB\tz\t\nB\tz\n", func() string { return say(r.Both(t.Context(), b, "K", "L")) }, "log [--first-parent] [--all-match] [--grep=^K: ] [--grep=^L: ] [--format=%H%x09%(trailers:key=K,valueonly,unfold,separator=%x20)%x09%(trailers:key=L,valueonly,unfold,separator=%x20)] [B]", "map[v:A w:A] <nil>"},
		{"set a ref", "", func() string { return say("", r.SetRef(t.Context(), "refs/x", a)) }, "update-ref [refs/x] [A]", "<nil>"},
		{"delete a ref", "exit 1", func() string { r.DelRef(t.Context(), "refs/x"); return "" }, "update-ref [-d] [refs/x]", ""},
		{"unbundle", "------\n---A\n", func() string { return say(r.Unbundle(t.Context(), []byte("head\n\npack\x00\n\nmore"), "refs/x")) }, "bundle [verify] [--quiet] [FILE]\nindex-pack [--stdin] [--fix-thin] [--fsck-objects]\nusual in: pack~||more\nfetch [--quiet] [--no-tags] [--no-write-fetch-head] [FILE] [+refs/heads/result:refs/x]\nrev-parse [--verify] [refs/x^{commit}]", "A <nil>"},
		{"unbundle what does not verify", "exit 1", func() string { return say(r.Unbundle(t.Context(), []byte("x"), "refs/x")) }, "bundle [verify] [--quiet] [FILE]", "git bundle: exit status 1: fatal: it says why"},
		{"unbundle bad objects", "---exit 1", func() string { return say(r.Unbundle(t.Context(), []byte("x"), "refs/x")) }, "bundle [verify] [--quiet] [FILE]\nindex-pack [--stdin] [--fix-thin] [--fsck-objects]", "git index-pack: exit status 1: fatal: it says why"},
		{"unbundle without a result", "------exit 1", func() string { return say(r.Unbundle(t.Context(), []byte("x"), "refs/x")) }, "bundle [verify] [--quiet] [FILE]\nindex-pack [--stdin] [--fix-thin] [--fsck-objects]\nfetch [--quiet] [--no-tags] [--no-write-fetch-head] [FILE] [+refs/heads/result:refs/x]", "git fetch: exit status 1: fatal: it says why"},
		{"changed", "a b\x00ü\x00", func() string { return say(r.Changed(t.Context(), a, b)) }, "diff-tree [-r] [--no-renames] [--name-only] [-z] [A] [B]", "[a b ü] <nil>"},
		{"merge", "T\n---D\n", func() string { return say(r.Merge(t.Context(), a, b, "text\n", at)) }, "merge-tree [--write-tree] [--no-messages] [--merge-base=B^] [A] [B]\ncommit-tree [T] [-p] [A] [-p] [B] [-m] [text\n]\nGIT_AUTHOR_DATE=1700000000 +0000 GIT_AUTHOR_EMAIL=fleet@localhost GIT_AUTHOR_NAME=Assay fleet GIT_COMMITTER_DATE=1700000000 +0000 GIT_COMMITTER_EMAIL=fleet@localhost GIT_COMMITTER_NAME=Assay fleet usual in: ", "D <nil>"},
		{"merge with a conflict", "A\nf\nexit 1", func() string { return say(r.Merge(t.Context(), a, b, "", at)) }, "merge-tree [--write-tree] [--no-messages] [--merge-base=B^] [A] [B]", "merge conflict"},
		{"merge of what is not here", "exit 1", func() string { return say(r.Merge(t.Context(), a, b, "", at)) }, "merge-tree [--write-tree] [--no-messages] [--merge-base=B^] [A] [B]", "git merge-tree: exit status 1: fatal: it says why"},
		{"existing", "a\x00b\x00", func() string { return say(r.Existing(t.Context(), a, []string{"b", "c"})) }, "ls-tree [-r] [-z] [--name-only] [A]", "[b] <nil>"},
		{"entries", "100644 blob x\ta\x00120000 blob x\tb\x00160000 commit x\tc\x00120000 blob x\te\x00", func() string { return say(r.Entries(t.Context(), a, []string{"b", "c", "d"})) }, "ls-tree [-r] [-z] [A]", "map[b:120000 blob x c:160000 commit x] <nil>"},
		{"make a tag", "B\n---A\n", func() string { return say(r.MakeTag(t.Context(), "n", "who <w@w>", "text", at)) }, "hash-object [-w] [--stdin]\nhash-object [-w] [-t] [tag] [--stdin]\nusual in: object B|type blob|tag n|tagger who <w@w> 1700000000 +0000||text", "A <nil>"},
		{"read a tag", "object B\ntag x\ntagger a b <c@d> 17 +0000\n\ntext\n\nmore\n", func() string { m, at, err := r.Tag(t.Context(), a); return fmt.Sprintf("%q %d %v", m, at, err) }, "cat-file [tag] [A]", `"text\n\nmore" 17 <nil>`},
		{"read a tag with half a tagger", "tagger\n\ntext", func() string { m, at, err := r.Tag(t.Context(), a); return fmt.Sprintf("%q %d %v", m, at, err) }, "cat-file [tag] [A]", `"text" 0 <nil>`},
	} {
		log := filepath.Join(dir, fmt.Sprint("told", i))
		t.Setenv("TOLD", log)
		_ = os.WriteFile(log+".n", []byte("0"), 0o644)
		short := strings.NewReplacer("A", a, "B", b, "D", d, "T", d[1:]+"f")
		for k, answer := range strings.Split(c.answers, "---") {
			answer, code, fails := strings.Cut(answer, "exit ")
			_ = os.WriteFile(fmt.Sprintf("%s.%d", log, k), []byte(short.Replace(answer)), 0o644)
			if fails {
				_ = os.WriteFile(fmt.Sprintf("%s.%d.fails", log, k), []byte(code), 0o644)
			}
		}
		is := c.do()
		raw, _ := os.ReadFile(log)
		names := strings.NewReplacer(a, "A", b, "B", d[1:]+"f", "T", d, "D", "\n"+usual+"\n", "\n", usual, "usual in: ", dir, "DIR", "git [-C] [/mirror] [", "", "git [-C] [", "in ", "git [", "")
		told := strings.TrimSuffix(names.Replace(regexp.MustCompile(`\[[^] ]*/bundle-\d+/bundle\]`).ReplaceAllString(string(raw), "[FILE]")), "\n")
		told = regexp.MustCompile(`(?m)^((?:in [^ ]* )?[a-z-]+)\]`).ReplaceAllString(strings.ReplaceAll(told, "m.git] [", "m.git "), "$1")
		if is = names.Replace(is); is != c.is || told != c.told {
			t.Errorf("%s: %q\n%s\nwant %q\n%s", c.name, is, told, c.is, c.told)
		}
	}
}

// Whose fault a failure is: the machine's, so that the same is tried again, or that of what git was given.
func TestWhoseFaultItIs(t *testing.T) {
	failed := exec.Command("false").Run()
	for text, machine := range map[string]bool{
		"index-pack died of signal 9": true, "fatal: Out of memory": true, "malloc failed": true, "error: cannot lock ref 'refs/x'": true, "Unable to create '/m/HEAD.lock': File exists": true,
		"write error: No space left on device": true, "write: Disk quota exceeded": true, "write: File too large": true, "read: Input/output error": true, "open: Read-only file system": true,
		"open: Permission denied": true, "chmod: Operation not permitted": true, "fork: Cannot allocate memory": true, "open: Too many open files": true, "open: Too many open files in system": true,
		"fork: Resource temporarily unavailable": true,
		"open: No such file or directory":        false, "fatal: bad object": false, "": false, "a commit says no space left on device": false,
	} {
		if got := Machine(fmt.Errorf("git x: %w: %s", failed, text)); got != machine {
			t.Errorf("%q: %v", text, got)
		}
	}
	killed := exec.Command("sh", "-c", "kill -9 $$").Run()
	for err, machine := range map[error]bool{nil: false, killed: true, context.DeadlineExceeded: true, errors.New("bad object"): true} {
		if Machine(err) != machine {
			t.Errorf("%v: %v", err, !machine)
		}
	}
}
