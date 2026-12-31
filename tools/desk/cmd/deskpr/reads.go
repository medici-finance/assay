package main

import (
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// changeReads is a verb's forge reads before its write: the target change and the repository's
// visibility. Neither needs the other, so they are sent together (deskkit.ReadAhead) and each gate
// asks for its own when its turn comes.
type changeReads struct{ *deskkit.ReadAhead }

func startReads(fg deskkit.Forge) changeReads { return changeReads{deskkit.NewReadAhead(fg)} }

func (r changeReads) openChange(fr deskkit.ForgeRepo, branch string) func() (*deskkit.PullRequest, error) {
	return deskkit.Ahead(r.ReadAhead, 1, func() (*deskkit.PullRequest, error) {
		return r.Forge().OpenChangeForBranch(fr, branch)
	})
}

// target reads change number when it is positive, else the open change of branch.
func (r changeReads) target(fr deskkit.ForgeRepo, branch string, number int) func() (*deskkit.PullRequest, error) {
	if number <= 0 {
		return r.openChange(fr, branch)
	}
	return deskkit.Ahead(r.ReadAhead, 1, func() (*deskkit.PullRequest, error) { return r.Forge().GetPullRequest(fr, number) })
}

// wholeChange returns pr with everything the single-change read carries that the verbs judge: its
// title, description, labels, head and which repository the head is in. named says pr came from
// that read. A row from the open-change listing is the same document on GitHub; one that does not
// say where the head lives (GitLab's, or a deleted fork) is read again, singly.
func wholeChange(fg deskkit.Forge, fr deskkit.ForgeRepo, pr *deskkit.PullRequest, named bool) (*deskkit.PullRequest, error) {
	if named || pr.HeadSHA != "" && pr.HeadRef != "" && pr.CrossRepo != "" {
		return pr, nil
	}
	return fg.GetPullRequest(fr, pr.Number)
}
