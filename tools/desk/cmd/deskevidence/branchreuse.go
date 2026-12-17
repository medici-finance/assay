package main

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// branchreuse.go — a landing never writes to a branch whose change is already done.
//
// deskevidence writes to a branch the caller cut beforehand and names on the command line, so
// the tool does not derive the name. A caller that derives it from the brief and a date alone
// (verify-desk's `<stream>-<NN>-evidence-<YYYYMMDD>`) lands a second pass on the same brief on
// the same day on the name of a change that already merged. The new commits then share one ref
// with a finished change, and everything keyed on the branch name (claims, stale-branch
// cleanup, review state) can confuse the new change with the merged one.
//
// Defect class: any landing that writes to a branch already backing a merged or closed change.
// Every landing shape (an Evidence file, a verify-outcome record, a superseded-record removal)
// obtains its forge through admitLanding, which calls refuseDoneBranch, so the class has ONE
// choke point rather than one check per shape.

// refuseDoneBranch refuses a landing on a branch that backs a MERGED change, or a CLOSED one
// with no open change beside it. An OPEN change on the branch is the live work a follow-up
// landing belongs to, so a closed change beside an open one does not refuse; a MERGED one
// always does. Forks are ignored: a same-named branch of another repository is not this ref.
//
// main and master are skipped: the main-branch guard owns them, and a closed change from a
// fork's own main is not evidence about this repository's.
//
// The changes are asked of the forge by head branch (deskkit.ChangesOnBranch), so the answer
// covers the branch's whole history however long the repository's is. A read that fails, or
// that could not be finished, refuses.
func refuseDoneBranch(fg deskkit.Forge, fr deskkit.ForgeRepo, branch string) error {
	bare := strings.TrimPrefix(strings.TrimSpace(branch), "refs/heads/")
	if bare == "" || bare == "main" || bare == "master" {
		return nil
	}
	onBranch, err := deskkit.ChangesOnBranch(fg, fr, bare)
	if err != nil {
		return deskkit.Unverifiable("could-not-check: cannot read the changes that used branch "+bare+
			", so a landing cannot be shown to avoid a finished change's branch", err)
	}
	var open bool
	var merged, closed *deskkit.ChangeRef
	for i := range onBranch {
		c := &onBranch[i]
		switch strings.ToUpper(c.State) {
		case "OPEN":
			open = true
		case "MERGED":
			if merged == nil || c.Number > merged.Number {
				merged = c
			}
		case "CLOSED":
			if closed == nil || c.Number > closed.Number {
				closed = c
			}
		}
	}
	if merged != nil {
		return doneBranchRefusal(bare, merged, "merged")
	}
	if closed != nil && !open {
		return doneBranchRefusal(bare, closed, "closed")
	}
	return nil
}

func doneBranchRefusal(branch string, c *deskkit.ChangeRef, state string) error {
	return deskkit.Refused(fmt.Sprintf("refused: branch %s already backs %s change #%d — a merged or closed "+
		"change is done and its branch is never written again. Cut a fresh branch with a suffix unique to this "+
		"pass (a time of day or a pass counter after the date) and land there", branch, state, c.Number))
}
