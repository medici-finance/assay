package change

import (
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// RequireDefaultBranchMerge refuses a merged change whose merge did not reach the default branch.
func RequireDefaultBranchMerge(f forge.Reads, repo forge.Repo, pr *forge.PullRequest) error {
	if pr == nil {
		return kit.Unverifiable("could-not-check: no change was read, so where it merged is unknown", nil)
	}
	if pr.BaseRef == "" {
		return kit.Unverifiablef(nil, "could-not-check: %s#%d did not report the branch it merged into, so whether its merge "+
			"reached the default branch is unknown", repo.Slug(), pr.Number)
	}
	def, err := f.RepoDefaultBranch(repo)
	if err != nil || def == "" {
		return kit.Unverifiablef(err, "could-not-check: cannot read the default branch of %s, so whether #%d's merge reached it is unknown",
			repo.Slug(), pr.Number)
	}
	if pr.BaseRef != def {
		return kit.Refusedf("refused: %s#%d merged into %q, not the default branch %q. A merge into a side branch has not landed, "+
			"so it is not a delivery.", repo.Slug(), pr.Number, kit.StripControl(pr.BaseRef), kit.StripControl(def))
	}
	return nil
}
