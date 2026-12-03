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
// The read is bounded (ListChanges walks the most recently updated changes to a ceiling).
// A change found is decisive. A change NOT found in a window the walk could not finish is
// reported on stderr as could-not-check, never as a clean bill: the landing proceeds, since
// refusing every landing in a repository whose history exceeds the window would block them
// all. A read that fails refuses.
func refuseDoneBranch(fg deskkit.Forge, fr deskkit.ForgeRepo, branch string) error {
	bare := strings.TrimPrefix(strings.TrimSpace(branch), "refs/heads/")
	if bare == "" || bare == "main" || bare == "master" {
		return nil
	}
	cl, err := fg.ListChanges(fr, deskkit.ChangeStates{Open: true, Merged: true, Closed: true})
	if err != nil {
		return deskkit.Unverifiable("could-not-check: cannot read the changes that used branch "+bare+
			", so a landing cannot be shown to avoid a finished change's branch", err)
	}
	if cl == nil {
		return deskkit.Unverifiable("could-not-check: the change list for branch "+bare+" came back empty-handed", nil)
	}
	var open bool
	var merged, closed *deskkit.ChangeRef
	for i := range cl.Changes {
		c := &cl.Changes[i]
		if c.HeadRef != bare || c.CrossRepo == deskkit.CrossRepoFork {
			continue
		}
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
	if cl.Incomplete && !open {
		_, _ = fmt.Fprintln(stderr, "deskevidence: could-not-check: the change list for "+bare+
			" was cut off at its ceiling, so an older merged or closed change on this branch would not have been seen")
	}
	return nil
}

func doneBranchRefusal(branch string, c *deskkit.ChangeRef, state string) error {
	return deskkit.Refused(fmt.Sprintf("refused: branch %s already backs %s change #%d — a merged or closed "+
		"change is done and its branch is never written again. Cut a fresh branch with a suffix unique to this "+
		"pass (a time of day or a pass counter after the date) and land there", branch, state, c.Number))
}
