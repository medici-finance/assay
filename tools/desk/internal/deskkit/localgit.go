package deskkit

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/gitcore"
)

// localgit.go — what a commit says, from a checkout on this machine.
//
// A commit id fixes its history and its files, so a checkout that has the commit answers for the
// forge, without a request and with no question of freshness. Which commit is meant stays the
// forge's to say: these reads take full ids only and look at no branch. gitcore hashes every
// object again, so a checkout another process writes to cannot give a different answer, only none.
//
// ok is false whenever this machine does not have all of the answer. That says nothing about the
// repository: the caller then asks the forge, as it did before.

// localInterval is what CompareRefs and GetCommit read whole of an interval. One past it is no
// answer here either: a machine with a checkout must not say more than one without.
var localInterval = gitcore.IntervalLimits{Commits: historyPerPage * historyMaxPages, Paths: historyPerPage*commitFileMaxPages - 1}

// localCheckout is one opened checkout. go-git's object reads are not safe side by side.
type localCheckout struct {
	mu   sync.Mutex
	repo *gitcore.Repo
}

var localCheckouts sync.Map // checkout directory → func() *localCheckout

func localCheckoutsOf(repo ForgeRepo) []*localCheckout {
	var dirs []string
	if roots, err := ConfiguredRoots(); err == nil {
		for _, r := range roots {
			if r.Repo == repo.Slug() {
				dirs = append(dirs, r.Path)
			}
		}
	}
	if top, err := gitcore.Toplevel("."); err == nil && !slices.Contains(dirs, top) {
		dirs = append(dirs, top)
	}
	var out []*localCheckout
	for _, dir := range dirs {
		open, _ := localCheckouts.LoadOrStore(dir, sync.OnceValue(func() *localCheckout {
			r, err := gitcore.Open(dir)
			if err != nil {
				return nil
			}
			return &localCheckout{repo: r}
		}))
		if c := open.(func() *localCheckout)(); c != nil {
			out = append(out, c)
		}
	}
	return out
}

func fromLocalCheckout[T any](repo ForgeRepo, read func(*gitcore.Repo) (T, error)) (got T, ok bool) {
	for _, c := range localCheckoutsOf(repo) {
		c.mu.Lock()
		v, err := read(c.repo)
		c.mu.Unlock()
		if err == nil {
			return v, true
		}
	}
	return got, false
}

// LocalIntervalPaths is every path changed by the commits on head's first-parent chain back to
// base, each against its first parent: both paths of a moved file. It is for a backend that serves
// CompareRefs, and answers only within that read's bounds: elsewhere the interval is
// could-not-check, with a checkout or without.
func LocalIntervalPaths(f Forge, repo ForgeRepo, base, head string) (map[string]bool, bool) {
	if _, ok := backendOf(f).(*GitHubForge); !ok || base == head || !immutableCommitRef(base) || !immutableCommitRef(head) {
		return nil, false
	}
	return fromLocalCheckout(repo, func(r *gitcore.Repo) (map[string]bool, error) {
		paths, err := r.FirstParentPaths(base, head, localInterval)
		if err != nil {
			return nil, err
		}
		for path := range paths {
			if !spelledAsForge(path) {
				return nil, fmt.Errorf("the forge may spell %q in another way", path)
			}
		}
		return paths, nil
	})
}

// spelledAsForge reports whether a path from Git objects is sure to be the very string that the
// forge's answers have for it. Callers look for these paths among the forge's, and one spelled in
// two ways is then missed. JSON cannot carry a name that is not UTF-8, and go-gh rewrites control
// characters in an answer, and what looks like one escaped: a backslash in the name can.
func spelledAsForge(path string) bool {
	return utf8.ValidString(path) && !strings.ContainsFunc(path, func(r rune) bool { return r == '\\' || unicode.IsControl(r) })
}

// localHead is the commit that dir's checkout has at HEAD now, as `git rev-parse --verify
// HEAD^{commit}` answers, without starting git. ok is false for a checkout that git may read in
// another way or refuse, and for one that does not read: git then has the word. So dir must be the
// checkout's own root (below it, git takes a folder that is itself a bare repository), it must be
// this user's, and the commit must have the content its id names.
func localHead(dir string) (string, bool) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return "", false
	}
	top, err := gitcore.Toplevel(abs)
	if err != nil || top != abs || !gitTrustsOwner(top, os.Geteuid()) {
		return "", false
	}
	if format, err := gitcore.ObjectFormat(top); err != nil || format != gitcore.BuildObjectFormat() {
		return "", false
	}
	if why, err := gitcore.NativeRepositoryReadReason(top); err != nil || why != "" {
		return "", false
	}
	r, err := gitcore.Open(top)
	if err != nil || r.NativeObjectReadReason() != "" {
		return "", false
	}
	head, err := r.HeadID()
	if err != nil {
		return "", false
	}
	if _, err := r.VerifiedMessage(head); err != nil {
		return "", false
	}
	return head, true
}

// CheckoutHead is the commit a checkout has at HEAD now, read under VerifierReadEnv.
func CheckoutHead(dir string) (string, error) { return revisionProbe(dir) }
