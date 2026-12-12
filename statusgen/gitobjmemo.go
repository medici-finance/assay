package main

import (
	"path/filepath"
	"strings"
	"sync"
)

// A per-process memo for git reads whose answer full object ids fix (#8639).
//
// The acceptance-transition, protected-closure and verify-flip checks read the
// same few things over and over: one brief file at a handful of commits, the
// merge bases of a handful of commit pairs, and one first-parent range. One
// transition check spawned git 276 times in a measured fixture; only 37 of
// those calls were distinct.
//
// Why serving a repeat from memory returns what git would print:
//
//   - `git show <id>:./<file>` names a blob through a commit's tree. The commit
//     id is a hash of its content, its tree id included, and the tree id is a
//     hash of the tree's entries. So the same id and path name the same bytes in
//     every repository that holds them.
//   - `git merge-base --all <a> <b>` and `git rev-list --first-parent <a> ^<b>`
//     walk the parents of commits. Each commit's parent list is part of its
//     hashed content. The two ways to change what a walk sees are switched off
//     for every provenance read: --no-replace-objects ignores refs/replace/, and
//     GIT_GRAFT_FILE=/dev/null ignores .git/info/grafts (historyGitEnv). A
//     shallow boundary is the one thing left that can move, and only a fetch
//     moves it. statusgen fetches only at the start of a run (newbrief,
//     mergecheck --fetch), before any of these reads.
//
// Rules the memo keeps:
//
//   - It is used only when every revision operand is a full object id
//     (isObjectID). A ref such as HEAD can move, so its reads always run git.
//   - Only a successful read is stored. A failure (missing object, path not in
//     the tree, git error) runs git again on the next call, so an object that
//     arrives later is seen.
//   - The key holds the absolute repository directory. historyGitEnv strips the
//     variables that would let anything other than -C name the repository. Two
//     paths to one repository (a symlink, say) are two keys: that costs a
//     repeat read, never a wrong one.
//   - The memo holds at most gitObjMemoMaxBytes, each entry charged its output
//     plus gitObjMemoEntryCost, so the entry count is bounded too. Past that,
//     reads run git as before; nothing is evicted.
//   - Every caller gets its own copy, so no caller can change what another reads.
//   - resetReadMemo clears it, alongside the file memo.
//
// Lifetime: one process. Unlike the cat-file session in gitbatch.go, the memo is
// not tied to run(): checks called outside a run (the unit tests among them) use
// it too. That rests on the shallow-boundary point above: the statusgen CLI does
// one run per process and fetches only at its start. A caller that runs again in
// the same process after a fetch that deepens a shallow clone must call
// resetReadMemo first.
var (
	gitObjMemoMu    sync.Mutex
	gitObjMemoOut   = map[gitObjKey][]byte{}
	gitObjMemoBases = map[gitObjKey][]string{}
	gitObjMemoBytes int
)

// gitObjMemoMaxBytes caps what the memo holds: room for many thousand briefs.
const gitObjMemoMaxBytes = 64 << 20

// gitObjMemoEntryCost is charged per entry on top of its output, so entries
// with little or no output (an empty merge-base result) still use up the cap.
const gitObjMemoEntryCost = 256

// gitObjKey names one read: its kind, the absolute repository directory and
// its two operands.
type gitObjKey struct{ op, dir, a, b string }

// gitObjDir returns dir as an absolute path for a memo key, or "" when it
// cannot be resolved (and then nothing is memoized).
func gitObjDir(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	return abs
}

// memoOutput serves key from the memo, or calls read and stores a successful
// result.
func memoOutput(key gitObjKey, read func() ([]byte, error)) ([]byte, error) {
	gitObjMemoMu.Lock()
	b, ok := gitObjMemoOut[key]
	gitObjMemoMu.Unlock()
	if ok {
		return append([]byte(nil), b...), nil
	}
	out, err := read()
	if err != nil {
		return out, err
	}
	gitObjMemoMu.Lock()
	if _, dup := gitObjMemoOut[key]; !dup && gitObjMemoBytes+len(out)+gitObjMemoEntryCost <= gitObjMemoMaxBytes {
		gitObjMemoOut[key] = append([]byte(nil), out...)
		gitObjMemoBytes += len(out) + gitObjMemoEntryCost
	}
	gitObjMemoMu.Unlock()
	return out, nil
}

// memoBlobAt answers a read of file at rev in dir. When rev is a full object id
// and the same read already succeeded in this process, it returns those bytes.
// Otherwise it calls readBlob, which must be the caller's own git command for
// that read, and stores a successful result.
func memoBlobAt(dir, rev, file string, readBlob func() ([]byte, error)) ([]byte, error) {
	abs := gitObjDir(dir)
	if abs == "" || !isObjectID(rev) || strings.ContainsRune(file, 0) {
		return readBlob()
	}
	return memoOutput(gitObjKey{"blob", abs, rev, file}, readBlob)
}

// memoBlobKnown reports whether a read of file at rev in dir already succeeded
// in this process. A caller that would otherwise run `git cat-file -e` to test
// for the blob can skip that call when this is true.
func memoBlobKnown(dir, rev, file string) bool {
	abs := gitObjDir(dir)
	if abs == "" || !isObjectID(rev) {
		return false
	}
	gitObjMemoMu.Lock()
	_, ok := gitObjMemoOut[gitObjKey{"blob", abs, rev, file}]
	gitObjMemoMu.Unlock()
	return ok
}

// memoFirstParents answers `git rev-list --first-parent tip ^exclude` in dir
// when both are full object ids. readRange must be the caller's own git
// command for that read.
func memoFirstParents(dir, tip, exclude string, readRange func() ([]byte, error)) ([]byte, error) {
	abs := gitObjDir(dir)
	if abs == "" || !isObjectID(tip) || !isObjectID(exclude) {
		return readRange()
	}
	return memoOutput(gitObjKey{"first-parent", abs, tip, exclude}, readRange)
}

// memoMergeBases answers `git merge-base --all a b` in dir. a and b must
// already be full object ids (flipMergeBases refuses anything else before it
// gets here). A successful result, empty included, is stored.
func memoMergeBases(dir, a, b string, readBases func() ([]string, error)) ([]string, error) {
	abs := gitObjDir(dir)
	if abs == "" || !isObjectID(a) || !isObjectID(b) {
		return readBases()
	}
	key := gitObjKey{"merge-base", abs, a, b}
	gitObjMemoMu.Lock()
	bases, ok := gitObjMemoBases[key]
	gitObjMemoMu.Unlock()
	if ok {
		return append([]string(nil), bases...), nil
	}
	out, err := readBases()
	if err != nil {
		return out, err
	}
	gitObjMemoMu.Lock()
	if _, dup := gitObjMemoBases[key]; !dup {
		size := gitObjMemoEntryCost
		for _, s := range out {
			size += len(s)
		}
		if gitObjMemoBytes+size <= gitObjMemoMaxBytes {
			gitObjMemoBases[key] = append([]string(nil), out...)
			gitObjMemoBytes += size
		}
	}
	gitObjMemoMu.Unlock()
	return out, nil
}

// resetGitObjMemo empties the memo. resetReadMemo calls it.
func resetGitObjMemo() {
	gitObjMemoMu.Lock()
	gitObjMemoOut = map[gitObjKey][]byte{}
	gitObjMemoBases = map[gitObjKey][]string{}
	gitObjMemoBytes = 0
	gitObjMemoMu.Unlock()
}
