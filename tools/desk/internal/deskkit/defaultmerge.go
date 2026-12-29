package deskkit

import "fmt"

// DefaultBranchReader is the only forge read that RequireDefaultBranchMerge makes.
type DefaultBranchReader interface {
	RepoDefaultBranch(repo ForgeRepo) (string, error)
}

// RequireDefaultBranchMerge is the one check a desk tool makes before it lets
// a merged change stand as delivered work: the change must have merged INTO
// the repository's default branch (#8886). A change merged into any other base
// (a stacking branch) has not landed through that merge, so it is refused. A
// change that did not report its base branch, or a repository whose default
// branch cannot be read, is could-not-check, never a pass.
//
// The caller has already established that pr merged; this check adds only the
// base. It reads the default branch through the typed Forge seam.
func RequireDefaultBranchMerge(f DefaultBranchReader, repo ForgeRepo, pr *PullRequest) error {
	if pr == nil {
		return Unverifiable("could-not-check: no change was read, so where it merged is unknown", nil)
	}
	if pr.BaseRef == "" {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: %s#%d did not report the branch it merged into, so whether its merge reached the default branch is unknown",
			repo.Slug(), pr.Number), nil)
	}
	def, err := f.RepoDefaultBranch(repo)
	if err != nil || def == "" {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: cannot read the default branch of %s, so whether #%d's merge reached it is unknown",
			repo.Slug(), pr.Number), err)
	}
	if pr.BaseRef != def {
		return Refused(fmt.Sprintf(
			"refused: %s#%d merged into %q, not the default branch %q. A merge into a side branch has not landed, so it is not a delivery.",
			repo.Slug(), pr.Number, StripControl(pr.BaseRef), StripControl(def)))
	}
	return nil
}
