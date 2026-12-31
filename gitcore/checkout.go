package gitcore

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
)

// originMain is where a landed checkout records its repository's main.
const originMain = plumbing.ReferenceName("refs/remotes/origin/main")

// CheckoutLocalCommit checks out an exact, already fetched commit into an empty
// disposable directory. Only the new repository's HEAD/index/worktree are written.
// Its object alternate retains the original commit objects and their real history;
// no synthetic commit, copied identity configuration, network or credential is used.
// Only the source origin's repository URL survives, with URL credentials, query and
// fragment removed. Approval readers still require their explicit network opt-in.
// The caller owns dest and its cleanup. Missing history fails rather than falling
// back to the source home's (deliberately frozen) HEAD.
//
// baseline names the source ref holding the landed repository's own main. The
// commit must share history with it, and dest records it as origin/main. A
// caller whose source tracks a different repository fetches that main into a
// private ref first and names it here, rather than the source's origin/main.
func CheckoutLocalCommit(source, dest, commit, baseline string) error {
	return checkoutLocalCommit(source, dest, commit, baseline, true)
}

// CheckoutPinnedCommit is CheckoutLocalCommit for a checkout that must name nothing but
// its pin: of the source's refs it records only baseline, as origin/main, and copies no
// other refs/remotes/* ref, so a reader of the new repository's refs sees one remote-tracking
// ref. Everything else (object alternate, sanitised origin, detached HEAD) is the same.
func CheckoutPinnedCommit(source, dest, commit, baseline string) error {
	return checkoutLocalCommit(source, dest, commit, baseline, false)
}

func checkoutLocalCommit(source, dest, commit, baseline string, allRemotes bool) error {
	if !isFullHex(commit) {
		return fmt.Errorf("gitcore: checkout requires a full commit id")
	}
	if !strings.HasPrefix(baseline, "refs/") || plumbing.ReferenceName(baseline).Validate() != nil {
		return fmt.Errorf("gitcore: checkout requires a full baseline ref name")
	}
	common, err := CommonDir(source)
	if err != nil {
		return err
	}
	if b, err := os.ReadFile(filepath.Join(common, "shallow")); err != nil && !os.IsNotExist(err) {
		return err
	} else if len(b) > 0 {
		return fmt.Errorf("gitcore: checkout requires complete local history")
	}
	if strings.ContainsAny(common, "\r\n") {
		return fmt.Errorf("gitcore: unsupported object alternate path")
	}
	src, err := Open(source)
	if err != nil {
		return err
	}
	// An absent commit is a missing fetch, never a history mismatch: name it first.
	if _, err := src.repo.CommitObject(plumbing.NewHash(commit)); err != nil {
		return fmt.Errorf("gitcore: landed commit unavailable locally; fetch the target branch before publishing: %w", err)
	}
	mainRef, err := src.repo.Reference(plumbing.ReferenceName(baseline), true)
	if err != nil || mainRef.Type() != plumbing.HashReference {
		return fmt.Errorf("gitcore: landed history requires fetched main baseline %s: %w", baseline, err)
	}
	if base, err := src.MergeBase(mainRef.Hash().String(), commit); err != nil || base == "" {
		return fmt.Errorf("gitcore: landed commit has no readable main baseline: %w", err)
	}
	if _, err := git.PlainInit(dest, false); err != nil {
		return err
	}
	info := filepath.Join(dest, ".git", "objects", "info")
	if err := os.MkdirAll(info, 0700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(info, "alternates"), []byte(filepath.Join(common, "objects")+"\n"), 0600); err != nil {
		return err
	}
	r, err := Open(dest)
	if err != nil {
		return err
	}
	// Preserve repository authority for every consumer of this history snapshot.
	// Never copy the source config: helpers, headers, hooks and identity stay home.
	// A reset also masks an inherited global origin when metadata is unavailable.
	// Without it, omitting a local remote could expose another scope's authority.
	urls := []string{""}
	if origin := src.snapshotOrigin(); origin != "" {
		urls = append(urls, origin)
	}
	if _, err := r.repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: urls}); err != nil {
		return err
	}

	landed, err := r.repo.CommitObject(plumbing.NewHash(commit))
	if err != nil {
		return fmt.Errorf("gitcore: landed commit unavailable locally; fetch the target branch before publishing: %w", err)
	}
	tree, err := landed.Tree()
	if err != nil {
		return fmt.Errorf("gitcore: tree of the landed commit: %w", err)
	}
	if err := r.treeComplete(tree); err != nil { // the checkout would leave out the rest without a word
		return err
	}
	if allRemotes {
		if err := copyRemoteRefs(src, r); err != nil {
			return err
		}
	}
	if err := r.repo.Storer.SetReference(plumbing.NewHashReference(originMain, mainRef.Hash())); err != nil {
		return err
	}
	wt, err := r.repo.Worktree()
	if err != nil {
		return err
	}
	return wt.Checkout(&git.CheckoutOptions{Hash: plumbing.NewHash(commit)})
}

// copyRemoteRefs records every refs/remotes/* ref of src in dst.
func copyRemoteRefs(src, dst *Repo) error {
	refs, err := src.repo.References()
	if err != nil {
		return err
	}
	defer refs.Close()
	return refs.ForEach(func(ref *plumbing.Reference) error {
		if strings.HasPrefix(string(ref.Name()), "refs/remotes/") {
			return dst.repo.Storer.SetReference(ref)
		}
		return nil
	})
}
