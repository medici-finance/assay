package git

// Clean reports whether the working tree holds nothing that HEAD does not, untracked files included.
func (r *Repo) Clean() bool {
	wt, err := r.repo.Worktree()
	if err != nil {
		return false
	}
	st, err := wt.Status()
	return err == nil && len(st) == 0
}

// HeadID is what HEAD points at, whether or not this repository holds that commit.
func (r *Repo) HeadID() (string, error) {
	ref, err := r.repo.Head()
	if err != nil {
		return "", err
	}
	return ref.Hash().String(), nil
}
