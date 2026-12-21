package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// linkGitDir moves the fixture home's git directory outside the home and
// leaves a linked worktree's .git file naming it, as a host linked worktree
// has. It returns that git directory.
func linkGitDir(t *testing.T, home string) string {
	t.Helper()
	gitdir := filepath.Join(canonicalPath(t.TempDir()), "host.git")
	if err := os.Rename(filepath.Join(home, ".git"), gitdir); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(home, ".git"), "gitdir: "+gitdir+"\n")
	return gitdir
}

// regression: #6998
// TestContainerGitHistory: a container-netns head row that reads git history
// (rev-parse of the parent, a clean diff and status against HEAD) fails in the
// container, where a linked worktree's git directory is not mounted. With
// --git-history the open step builds a git directory from the admitted source
// and prints the read-only mount at the gitdir the .git file names; the
// container run refuses a read-write or different mount before any row, and
// otherwise the row passes through the unchanged `git -C <root>`.
func TestContainerGitHistory(t *testing.T) {
	fx := newContainerFixture(t)
	tick := "`"
	row := "git -C " + fx.home + " rev-parse --verify --quiet HEAD~1 && git -C " + fx.home + " diff --quiet HEAD && test -z \"$(git -C " + fx.home + " status --porcelain)\" && touch " + fx.marker
	body := "# Fixture\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | " + tick + row + tick + " | exit 0 |\n\n## Evidence\n\n## Review\n\nnone\n"
	putFile(t, fx.brief, body)
	runGit(t, fx.home, "add", ".")
	runGit(t, fx.home, "commit", "-m", "history row")
	head := gitOutT(t, fx.home, "rev-parse", "HEAD")
	runGit(t, fx.home, "update-ref", remoteMainRef, head)
	check := checkJSON(1, fixtureRun, head, "docs/brief.md", "m")
	putFile(t, fx.check, check)
	hostGit := linkGitDir(t, fx.home)
	stubMountRO(t, true)

	// Open on the host with --git-history.
	history := filepath.Join(t.TempDir(), "history.git")
	res, out := captureVerifyrunOut(t, []string{"--open-bracket", "--root", fx.home, "--brief", fx.brief, "--out", fx.receipt, "--git-history", history})
	if res.code != verifyrunExitPass {
		t.Fatalf("open: exit %d: %s", res.code, out)
	}
	var receipt bracketReceipt
	if err := json.Unmarshal([]byte(getFile(t, fx.receipt)), &receipt); err != nil {
		t.Fatal(err)
	}
	digest, err := gitHistoryDigest(history)
	if err != nil {
		t.Fatal(err)
	}
	if g := receipt.GitHistory; g == nil || g.Digest != digest || g.Source != head || g.GitDir != hostGit {
		t.Fatalf("receipt git_history %+v, want digest %s source %s gitdir %s", g, digest, head, hostGit)
	}
	if !strings.Contains(out, "--mount type=bind,source="+history+",target="+hostGit+",readonly") {
		t.Fatalf("the open step does not print the read-only history mount:\n%s", out)
	}
	if raw, err := os.ReadFile(filepath.Join(history, "config")); err != nil || strings.Contains(string(raw), "fixture@example.invalid") {
		t.Fatalf("host config crossed into the git history: %s %v", raw, err)
	}

	// Container: the host git directory is not mounted, so the row fails.
	if err := os.Rename(hostGit, hostGit+".host"); err != nil {
		t.Fatal(err)
	}
	if res, out := captureVerifyrunOut(t, fx.runArgs()); res.code == verifyrunExitPass {
		t.Fatalf("a history row passed with no git directory mounted:\n%s", out)
	}
	_ = os.Remove(fx.witness)

	// The open step's history "mounted" at the gitdir the .git file names.
	if err := os.Rename(history, hostGit); err != nil {
		t.Fatal(err)
	}
	stubMountRO(t, false)
	before := getFile(t, fx.brief)
	if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code == verifyrunExitPass || !strings.Contains(stderr, "mounted read-write") {
		t.Fatalf("read-write history mount: exit %d stderr %q", res.code, stderr)
	}
	fx.assertNothingRan(t, before)
	stubMountRO(t, true)
	putFile(t, filepath.Join(hostGit, "description"), "another history\n")
	if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code == verifyrunExitPass || !strings.Contains(stderr, "not the "+digest) {
		t.Fatalf("a different history: exit %d stderr %q", res.code, stderr)
	}
	fx.assertNothingRan(t, before)
	_ = os.Remove(filepath.Join(hostGit, "description"))
	if got, _ := gitHistoryDigest(hostGit); got != digest {
		t.Fatalf("restoring the fixture history: digest %s, want %s", got, digest)
	}
	if res, out := captureVerifyrunOut(t, fx.runArgs()); res.code != verifyrunExitPass {
		t.Fatalf("container history row with the git history: exit %d:\n%s", res.code, out)
	}
	if _, err := os.Stat(fx.marker); err != nil {
		t.Fatal("the history row did not run to completion")
	}
}

// regression: #6998
// TestOpenPrintsHostUser: the open step prints --user <uid>:<gid> on a
// non-root POSIX host, so container rows run as the host user and a test that
// chmods a directory 0000 sees it unreadable; a root or uid-less host gets no
// --user line.
func TestOpenPrintsHostUser(t *testing.T) {
	fx := newContainerFixture(t)
	putFile(t, fx.check, validCheck)
	stub := func(uid, gid int) {
		ou, og := osGetuid, osGetgid
		osGetuid = func() int { return uid }
		osGetgid = func() int { return gid }
		t.Cleanup(func() { osGetuid, osGetgid = ou, og })
	}
	stub(501, 20)
	res, out := captureVerifyrunOut(t, fx.openArgs())
	if res.code != verifyrunExitPass || !strings.Contains(out, "container flags: --user 501:20\n") {
		t.Fatalf("non-root host: exit %d, want --user 501:20:\n%s", res.code, out)
	}
	for _, ids := range [][2]int{{0, 0}, {-1, -1}} {
		_ = os.Remove(fx.receipt)
		stub(ids[0], ids[1])
		if res, out := captureVerifyrunOut(t, fx.openArgs()); res.code != verifyrunExitPass || strings.Contains(out, "--user") {
			t.Fatalf("uid %d: exit %d, want no --user:\n%s", ids[0], res.code, out)
		}
	}
}

// regression: #9263
// TestGitHistoryCorpusTags: the history --git-history builds carries the
// flip-corpus tags and every object they reach, so TestFlipCorpusSources and
// TestFlipCorpusReachable answer inside the bracket as on the host. It carries
// no other ref: an unrelated tag, a side branch and the objects only they
// reach stay out.
func TestGitHistoryCorpusTags(t *testing.T) {
	fx := newContainerFixture(t)
	head := gitOutT(t, fx.home, "rev-parse", "HEAD")
	// sideCommit commits name on top of head and resets back, so the commit is
	// reachable only from the ref the caller points at it.
	sideCommit := func(name, content string) string {
		putFile(t, filepath.Join(fx.home, name), content)
		runGit(t, fx.home, "add", name)
		runGit(t, fx.home, "commit", "-q", "-m", name)
		id := gitOutT(t, fx.home, "rev-parse", "HEAD")
		runGit(t, fx.home, "reset", "-q", "--hard", head)
		return id
	}
	corpus := sideCommit("corpus.txt", "landed on a gone branch\n")
	runGit(t, fx.home, "tag", "-a", "-m", "fixture", "corpus/flipcorpus/fx-1", corpus)
	unrelated := sideCommit("unrelated.txt", "not for the bracket\n")
	runGit(t, fx.home, "tag", "-a", "-m", "other", "other/v1", unrelated)
	runGit(t, fx.home, "branch", "side", sideCommit("side.txt", "side\n"))
	runGit(t, fx.home, "update-ref", remoteMainRef, head)
	putFile(t, fx.check, checkJSON(1, fixtureRun, head, "docs/brief.md", "m"))
	linkGitDir(t, fx.home)
	stubMountRO(t, true)

	history := filepath.Join(t.TempDir(), "history.git")
	res, out := captureVerifyrunOut(t, []string{"--open-bracket", "--root", fx.home, "--brief", fx.brief, "--out", fx.receipt, "--git-history", history})
	if res.code != verifyrunExitPass {
		t.Fatalf("open: exit %d: %s", res.code, out)
	}
	git := func(args ...string) (string, error) {
		b, err := exec.Command("git", append([]string{"--git-dir=" + history}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(b)), err
	}
	refs, err := git("for-each-ref", "--format=%(refname)")
	if err != nil {
		t.Fatalf("for-each-ref: %v %s", err, refs)
	}
	want := "refs/heads/verification-source\nrefs/remotes/origin/main\n" + flipCorpusTagPrefix + "fx-1"
	if refs != want {
		t.Fatalf("history refs:\n%s\nwant:\n%s", refs, want)
	}
	if got, err := git("for-each-ref", "--contains", corpus, "--format=%(refname)", flipCorpusTagPrefix); err != nil || got != flipCorpusTagPrefix+"fx-1" {
		t.Fatalf("no corpus tag contains %s in the history: %q %v", corpus, got, err)
	}
	if got, err := git("show", corpus+":corpus.txt"); err != nil || got != "landed on a gone branch" {
		t.Fatalf("the corpus commit's tree is not in the history: %q %v", got, err)
	}
	if got, err := git("cat-file", "-e", unrelated); err == nil {
		t.Fatalf("an object only an unrelated ref reaches crossed into the history: %s", got)
	}
}
