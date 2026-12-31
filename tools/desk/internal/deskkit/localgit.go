package deskkit

import (
	"slices"
	"sync"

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

// localIntervalMax is the longest first-parent interval read here, CompareRefs' own bound.
const localIntervalMax = historyPerPage * historyMaxPages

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
// base, each against its first parent: both paths of a moved file.
func LocalIntervalPaths(repo ForgeRepo, base, head string) (map[string]bool, bool) {
	if base == head || !immutableCommitRef(base) || !immutableCommitRef(head) {
		return nil, false
	}
	return fromLocalCheckout(repo, func(r *gitcore.Repo) (map[string]bool, error) {
		return r.FirstParentPaths(base, head, localIntervalMax)
	})
}

// LocalFileAt is the content of a regular file of at most limit bytes in a commit. A path that the
// commit does not have as one is not ok, like everything else that is not here.
func LocalFileAt(repo ForgeRepo, commit, path string, limit int64) ([]byte, bool) {
	if !immutableCommitRef(commit) {
		return nil, false
	}
	return fromLocalCheckout(repo, func(r *gitcore.Repo) ([]byte, error) {
		return r.VerifiedFile(commit, path, limit)
	})
}
