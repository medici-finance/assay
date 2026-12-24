package git

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// CheckOutCommit makes dest a checkout of a commit that source holds. It borrows source's objects, detaches HEAD, and has
// one remote-tracking ref: origin/main, at source's baseline ref. Files are written as the commit stores them.
func CheckOutCommit(source, dest, commit, baseline string) error {
	if !kit.IsFullSHA(commit) {
		return errors.New("gitcore: checkout requires a full commit id")
	}
	if !strings.HasPrefix(baseline, "refs/") || ValidRefName(baseline) != nil {
		return errors.New("gitcore: checkout requires a full baseline ref name")
	}
	common, err := CommonDir(source)
	if err != nil {
		return err
	}
	if b, err := os.ReadFile(filepath.Join(common, "shallow")); err != nil && !os.IsNotExist(err) {
		return err
	} else if len(b) > 0 {
		return errors.New("gitcore: checkout requires complete local history")
	}
	if strings.ContainsAny(common, "\r\n") {
		return errors.New("gitcore: unsupported object alternate path")
	}
	src, err := Open(source)
	if err != nil {
		return err
	}
	id := plumbing.NewHash(commit)
	held := func(r *Repo) error {
		if _, err := r.repo.CommitObject(id); err != nil {
			return fmt.Errorf("gitcore: landed commit unavailable locally; fetch the target branch before publishing: %w", err)
		}
		return nil
	}
	if err := held(src); err != nil {
		return err
	}
	main, err := src.repo.Reference(plumbing.ReferenceName(baseline), true)
	if err != nil {
		return fmt.Errorf("gitcore: landed history requires fetched main baseline %s: %w", baseline, err)
	}
	if _, err := src.MergeBase(main.Hash().String(), commit); err != nil {
		return fmt.Errorf("gitcore: landed commit has no readable main baseline: %w", err)
	}
	if _, err := gogit.PlainInit(dest, false); err != nil {
		return err
	}
	info := filepath.Join(dest, ".git", "objects", "info")
	if err := os.MkdirAll(info, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(info, "alternates"), []byte(filepath.Join(common, "objects")+"\n"), 0o600); err != nil {
		return err
	}
	r, err := Open(dest)
	if err != nil {
		return err
	}
	urls := []string{""}
	if origin, err := src.OriginAuthority(); err == nil {
		urls = append(urls, origin)
	}
	if _, err := r.repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: urls}); err != nil {
		return err
	}
	if err := held(r); err != nil {
		return err
	}
	if err := r.repo.Storer.SetReference(plumbing.NewHashReference("refs/remotes/origin/main", main.Hash())); err != nil {
		return err
	}
	wt, err := r.repo.Worktree()
	if err != nil {
		return err
	}
	return wt.Checkout(&gogit.CheckoutOptions{Hash: id})
}
