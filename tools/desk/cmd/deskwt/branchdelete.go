package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// branchdelete.go — proven branches deleted together.
//
// One holder read before each delete is the whole checked-out guard (branchgc.go), and what
// counts is the time between that read and the delete. A batch therefore does its slow part,
// locking every ref and checking its value, first: git holds the prepared transaction, the
// holders are read, and only the commit is left to do.

// branchDeleteBatch is how many proven branches go in one ref transaction.
const branchDeleteBatch = 100

// deleteTogether deletes the branches in one transaction and reports whether it did. Each delete
// is deleteProvenBranch's: only at the proven sha, never through a symref. false means nothing
// was deleted: git refused one of them, a worktree holds one now, or who holds what could not be
// read. The caller then takes them one at a time.
func deleteTogether(dir string, branches []localBranch) bool {
	if len(branches) < 2 {
		return false
	}
	cmd := execCommand("git", "update-ref", "--stdin")
	cmd.Dir = dir
	in, ierr := cmd.StdinPipe()
	out, oerr := cmd.StdoutPipe()
	if ierr != nil || oerr != nil || cmd.Start() != nil {
		return false
	}
	answers := bufio.NewReader(out)
	say := func(text, want string) bool {
		if _, err := io.WriteString(in, text); err != nil {
			return false
		}
		line, _ := answers.ReadString('\n')
		return strings.TrimSpace(line) == want
	}
	var deletes strings.Builder
	for _, b := range branches {
		fmt.Fprintf(&deletes, "option no-deref\ndelete %s %s\n", b.ref, b.sha)
	}
	done := say("start\n", "start: ok") && say(deletes.String()+"prepare\n", "prepare: ok") &&
		noneHeld(dir, branches) && say("commit\n", "commit: ok")
	_ = in.Close() // a transaction that was not committed ends here, with every ref as it was
	_ = cmd.Wait()
	return done
}

// noneHeld is the holder read, made now.
func noneHeld(dir string, branches []localBranch) bool {
	holders, err := listBranchHolders(dir)
	for _, b := range branches {
		if _, held := holders[b.ref]; held {
			return false
		}
	}
	return err == nil
}
