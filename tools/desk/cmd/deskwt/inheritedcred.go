package main

import (
	"errors"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// inheritedcred.go: a role worktree keeps no credential setting it was not given.
//
// `git worktree add` run inside a linked worktree COPIES that tree's config.worktree. Wiring
// the role transport resets the unscoped helper chain and writes one host-scoped helper, but a
// copied credential.<url>.* key under any other spelling of the URL survived both: it kept
// answering in the new worktree, for whichever role it was written, and review retirement held
// every checkout that carried it.

// dropInheritedCredentials removes every credential.* key from the worktree's own config except
// the two the caller is about to replace: credential.helper and own, the host-scoped helper key.
// Those are replaced where they stand. Their order is what makes the role helper answer: an
// empty credential.helper removed here and written again would land after own and reset it away.
// Shared, user and system configuration are not touched.
func dropInheritedCredentials(target, own string) error {
	out, err := runGit(target, "config", "--worktree", "-z", "--name-only", "--get-regexp", `^credential\.`)
	if err != nil {
		var de *deskkit.DeskError
		if errors.As(err, &de) && de.ExitStatus == 1 { // no such key
			return nil
		}
		return deskkit.Unverifiable("cannot list the inherited worktree credential settings at "+target, err)
	}
	done := map[string]bool{}
	for key := range strings.SplitSeq(out, "\x00") {
		if key == "" || key == "credential.helper" || key == own || done[key] {
			continue
		}
		done[key] = true
		if _, err := runGit(target, "config", "--worktree", "--unset-all", key); err != nil {
			return deskkit.Unverifiable("cannot remove the inherited worktree "+key+" at "+target, err)
		}
	}
	return nil
}
