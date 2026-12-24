package main

import (
	"fmt"
	"os"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/reviewhome"
)

// history is what one sweep reads once: origin/main, the registry of worktrees and the claims.
type history struct {
	*repo
	objects git.Objects
	open    map[string]*git.Repo
	tip     string
	onMain  map[string]bool // nil when it could not be read, for unread
	unread  error
	walked  *git.History
	seen    *index
	claims  claims
}

func (r *repo) history() *history {
	h := &history{repo: r, objects: git.NewObjects(), open: map[string]*git.Repo{}, claims: claims{repo: r}}
	var ids []string
	if ids, h.unread = h.mainline(); h.unread == nil {
		h.onMain = make(map[string]bool, len(ids))
		for _, id := range ids {
			h.onMain[id] = true
		}
	}
	return h
}

func (h *history) mainline() ([]string, error) {
	checkout, err := h.at(h.dir)
	if err != nil {
		return nil, err
	}
	if h.tip, err = checkout.Resolve(mainRef); err != nil {
		return nil, err
	}
	return checkout.Log(h.tip)
}

// at opens a worktree with the objects that the others have read.
func (h *history) at(rt string) (*git.Repo, error) {
	common, err := git.CommonDir(rt)
	if err != nil {
		return nil, err
	}
	if resolved(common) != h.common {
		return nil, kit.Unverifiable("worktree no longer belongs to this sweep's common Git store", nil)
	}
	if checkout := h.open[rt]; checkout != nil {
		return checkout, nil
	}
	checkout, err := git.OpenSharing(rt, h.objects)
	if err == nil {
		h.open[rt] = checkout
	}
	return checkout, err
}

func (h *history) dirty(rt string, untracked bool) (string, error) {
	what := "cannot check the worktree's tracked status"
	if untracked {
		what = "cannot check the worktree's working-tree status"
	}
	checkout, err := h.at(rt)
	if err != nil {
		return "", kit.Unverifiable(what, err)
	}
	out, err := checkout.Dirty(untracked)
	if err != nil {
		return "", kit.Unverifiable(what, err)
	}
	return out, nil
}

// headReaches says whether the HEAD of a worktree is on a ref.
func (h *history) headReaches(rt, ref string) (bool, error) {
	checkout, err := h.at(rt)
	if err != nil {
		return false, err
	}
	head, err := checkout.Resolve("HEAD")
	if err != nil {
		return false, err
	}
	tip, err := checkout.Resolve(ref)
	if err != nil {
		return false, err
	}
	if tip == h.tip {
		if h.onMain == nil {
			return false, kit.Unverifiable("the sweep's mainline history could not be read", h.unread)
		}
		if !checkout.HasCommit(head) {
			return false, kit.Unverifiable("cannot read the ancestry query's HEAD commit", nil)
		}
		return h.onMain[head], nil
	}
	if h.walked == nil {
		base, err := h.at(h.dir)
		if err != nil {
			return false, err
		}
		if h.walked, err = base.HistoryOf("refs/remotes/"); err != nil {
			return false, err
		}
	}
	return h.walked.Reaches(head, tip)
}

// onRemote lists the remote-tracking refs that hold a commit.
func (h *history) onRemote(id string) ([]string, error) {
	base, err := h.at(h.dir)
	if err != nil {
		return nil, err
	}
	return base.RefsContaining(id, "refs/remotes/")
}

func (h *history) registry() *index {
	if h.seen == nil {
		h.seen = h.index()
	}
	return h.seen
}

// age is how long ago a worktree was registered.
func (h *history) age(rt string) (time.Duration, error) {
	admin, err := h.registry().confirm(rt)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(admin)
	if err != nil {
		return 0, kit.Unverifiable("cannot stat the worktree's admin entry", err)
	}
	return time.Since(info.ModTime()), nil
}

// claimFor reads the claim of a worktree. When some other entry spoils the registry, the worktree's own .git file names its.
func (h *history) claimFor(rt string) claim {
	admin, err := h.registry().find(rt)
	if err != nil {
		if h.seen.err == nil || h.seen.ambiguous[rt] {
			return unknownClaim(err.Error())
		}
		var failed error
		if admin, failed = h.ownAdmin(rt); failed != nil {
			return unknownClaim(fmt.Sprintf("%v; own admin entry: %v", err, failed))
		}
	}
	var stamp reviewhome.Stamp
	if stamp, err = readStamp(admin); err != nil {
		return unknownClaim(err.Error())
	}
	return h.claims.of(stamp)
}
