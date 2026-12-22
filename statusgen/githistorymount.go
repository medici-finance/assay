package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/gitcore"
)

// The container lane's head-row git history (#6998). A linked worktree's .git
// file names a git directory outside the home, so a container that mounts only
// the home has no history: a head row that runs `git -C <root> …` (the
// consumers gate's base...HEAD diff, a merge-base, a show) exits could-not-check
// with "gitfile does not point to a valid repository". The fail-first history
// pack (containerhistory.go) serves only baseline checkouts; head rows run on
// the admitted mount itself.
//
//  1. host open: with --git-history <dir>, `verifyrun --open-bracket` builds a
//     new git directory at <dir>, outside the home, from the admitted source
//     and the flip-corpus tags only (#9263): the objects reachable from them
//     (gitcore.WriteHistoryPackTags, then ReadHistoryPackTags, so no host
//     config, hook, remote, alternate or credential travels), HEAD and
//     origin/main at that source, each tag under flipCorpusTagPrefix and no
//     other ref, and an index listing the source's tree
//     (gitcore.WriteHistoryIndex). It records the directory's digest, the
//     source and the git-directory path the home's .git file names in the
//     receipt, and prints the container flag that mounts the directory
//     READ-ONLY at exactly that path;
//  2. container: before any row, the run requires the home's .git file to
//     name the receipt's path, and that path to be a read-only mount whose
//     digest is the receipt's (containerGitHistory). Rows then reach history
//     through the unchanged `git -C <root>`: no GIT_DIR or other git pointer is
//     added to a row's environment, the home and the history stay read-only,
//     and the network-off sandbox is unchanged.
//
// A receipt with no git_history leaves the run as it was.

// flipCorpusTagPrefix is the durable namespace for fixture source commits
// that are on no main commit: one annotated tag per fixture, named
// flipCorpusTagPrefix + <fixture dir>. A full-history checkout fetches tags,
// so these commits stay readable after the branches they landed on are gone.
// The flip-corpus tests read it, so --git-history carries it into the
// container (#9263); it is the only tag namespace the copy carries.
const flipCorpusTagPrefix = "refs/tags/corpus/flipcorpus/"

// receiptGitHistory is the receipt's record of the open step's git directory.
type receiptGitHistory struct {
	// GitDir is the absolute path the home's .git file names, where the
	// container mounts the directory.
	GitDir string `json:"gitdir"`
	Source string `json:"source"`
	Digest string `json:"digest"`
}

// mountPathProblem reports a character a --mount option list cannot carry.
func mountPathProblem(flag, p string) string {
	if i := strings.IndexFunc(p, func(r rune) bool { return r == ',' || r == '"' || unicode.IsSpace(r) || unicode.IsControl(r) }); i >= 0 {
		return fmt.Sprintf("%s %q carries %q; the path is written into the container's --mount option list, so it may hold no comma, quote, whitespace or control character", flag, p, p[i:i+1])
	}
	return ""
}

// linkedGitDir reads the git directory a linked worktree's .git file names. A
// home whose .git is a directory already carries its history inside the mount.
func linkedGitDir(home string) (string, error) {
	dotgit := filepath.Join(home, ".git")
	info, err := os.Lstat(dotgit)
	if err != nil {
		return "", fmt.Errorf("the home has no .git entry (%v)", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("the home's .git is not a linked worktree's .git file; its history already sits inside the mounted home")
	}
	f, err := os.Open(dotgit)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	line, err := bufio.NewReader(io.LimitReader(f, 4096)).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	gitdir, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "gitdir: ")
	if !ok || gitdir == "" {
		return "", fmt.Errorf("the home's .git file names no gitdir")
	}
	if !filepath.IsAbs(gitdir) || filepath.Clean(gitdir) != gitdir {
		return "", fmt.Errorf("the home's .git file names %q, not a clean absolute path; the container mounts the history at exactly that path", gitdir)
	}
	if p := mountPathProblem("the home's gitdir", gitdir); p != "" {
		return "", fmt.Errorf("%s", p)
	}
	if rel, inside := relWithin(home, gitdir); inside {
		return "", fmt.Errorf("the home's gitdir %s sits inside the home (%s)", gitdir, rel)
	}
	return gitdir, nil
}

// gitHistoryPathProblem validates --git-history the way rosterCopyPathProblem
// validates --roster-copy.
func gitHistoryPathProblem(home, dir string) string {
	if !filepath.IsAbs(dir) {
		return fmt.Sprintf("--git-history %s is not an absolute path", dir)
	}
	if p := mountPathProblem("--git-history", dir); p != "" {
		return p
	}
	if rel, ok := relWithin(home, dir); ok {
		return fmt.Sprintf("--git-history %s sits inside the home (%s); the directory must be outside it", dir, rel)
	}
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Sprintf("--git-history %s exists; the open step writes a new directory", dir)
	}
	if _, err := linkedGitDir(home); err != nil {
		return fmt.Sprintf("--git-history: %v", err)
	}
	return ""
}

// writeGitHistory builds the git directory at dir from the admitted source and
// returns its receipt record.
func writeGitHistory(home, dir, source string) (*receiptGitHistory, error) {
	if !isObjectID(source) {
		return nil, fmt.Errorf("--git-history needs the admitted full source commit")
	}
	gitdir, err := linkedGitDir(home)
	if err != nil {
		return nil, fmt.Errorf("--git-history: %w", err)
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".verifyrun-git-history-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	repo := filepath.Join(tmp, "repo")
	tags, err := gitcore.HistoryTags(home, flipCorpusTagPrefix)
	if err != nil {
		return nil, fmt.Errorf("--git-history: %w", err)
	}
	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(gitcore.WriteHistoryPackTags(home, source, flipCorpusTagPrefix, tags, pw))
	}()
	err = gitcore.ReadHistoryPackTags(repo, source, flipCorpusTagPrefix, tags, pr)
	pr.CloseWithError(io.ErrClosedPipe)
	if err != nil {
		return nil, fmt.Errorf("--git-history: %w", err)
	}
	if err := gitcore.WriteHistoryIndex(repo, source); err != nil {
		return nil, fmt.Errorf("--git-history: %w", err)
	}
	if _, err := os.Lstat(dir); err == nil {
		return nil, fmt.Errorf("--git-history %s appeared during the export; the open step writes a new directory", dir)
	}
	if err := os.Rename(filepath.Join(repo, ".git"), dir); err != nil {
		return nil, err
	}
	digest, err := gitHistoryDigest(dir)
	if err != nil {
		return nil, err
	}
	return &receiptGitHistory{GitDir: gitdir, Source: source, Digest: digest}, nil
}

// gitHistoryDigest is sha256 over the path-sorted list of `<path> NUL <sha256
// of content> NUL` for every regular file and `<path>/ NUL` for every directory
// under dir. Any other kind of entry refuses: the open step writes none.
func gitHistoryDigest(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			_, _ = fmt.Fprintf(h, "%s/\x00", rel)
		case d.Type().IsRegular():
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(raw)
			_, _ = fmt.Fprintf(h, "%s\x00%s\x00", rel, hex.EncodeToString(sum[:]))
		default:
			return fmt.Errorf("the git history %s holds %s, which is neither a file nor a directory", dir, rel)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// containerGitHistoryFlags are the container flags the git history needs.
func containerGitHistoryFlags(dir string, r *receiptGitHistory) []string {
	return []string{
		"--mount", "type=bind,source=" + dir + ",target=" + r.GitDir + ",readonly",
	}
}

// receiptGitHistoryProblem validates a receipt's git history record against
// the binding's source.
func receiptGitHistoryProblem(r *receiptGitHistory, source string) error {
	if r == nil {
		return nil
	}
	if !sha256DigestRe.MatchString(r.Digest) {
		return fmt.Errorf("the receipt's git history carries no sha256 digest")
	}
	if !filepath.IsAbs(r.GitDir) || filepath.Clean(r.GitDir) != r.GitDir || mountPathProblem("gitdir", r.GitDir) != "" {
		return fmt.Errorf("the receipt's git history names %q, not a clean absolute mount path", r.GitDir)
	}
	if r.Source != source {
		return fmt.Errorf("the receipt's git history was built at %s, not the admitted source %s", r.Source, source)
	}
	return nil
}

// containerGitHistory is the container half: before any row, the home's .git
// file must name the receipt's git directory, and that directory must be on a
// read-only mount and digest to the receipt's.
func containerGitHistory(root string, r *receiptGitHistory) error {
	gitdir, err := linkedGitDir(root)
	if err != nil {
		return fmt.Errorf("the receipt carries git history, but %v", err)
	}
	if gitdir != r.GitDir {
		return fmt.Errorf("the root's .git file names %s, not the %s the open step recorded", gitdir, r.GitDir)
	}
	info, err := os.Stat(gitdir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("the receipt carries git history, but %s is not a readable directory; mount the open step's git history read-only there as it printed", gitdir)
	}
	ro, err := mountReadOnly(gitdir)
	if err != nil {
		return fmt.Errorf("could-not-check whether the git history %s is mounted read-only: %v", gitdir, err)
	}
	if !ro {
		return fmt.Errorf("the git history %s is mounted read-write; mount it read-only", gitdir)
	}
	got, err := gitHistoryDigest(gitdir)
	if err != nil {
		return err
	}
	if got != r.Digest {
		return fmt.Errorf("the git history at %s digests to %s, not the %s the open step wrote; mount the open step's git history, never another", gitdir, got, r.Digest)
	}
	return nil
}

// containerUserFlags maps the container's rows to the host user, so a row
// runs as a non-root uid (a test that chmods a directory 0000 sees it
// unreadable) and owns the mounted home and git history as the host user does.
// Omitted when the host has no POSIX uid or is itself root.
func containerUserFlags() []string {
	uid, gid := hostUID(), hostGID()
	if uid <= 0 || gid < 0 {
		return nil
	}
	return []string{"--user", fmt.Sprintf("%d:%d", uid, gid)}
}
