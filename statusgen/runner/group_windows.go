//go:build windows

package runner

import (
	"os"
	"os/exec"
)

// ownGroup returns what kills cmd, and only cmd.
//
// Less than on unix: this does not end the whole process group. Windows has none that can be killed.
// What cmd started (a grandchild, such as the git-remote-https of a git fetch) can outlive it and stay behind.
// The caller still gets its answer in time where it sets WaitDelay. A job object that kills on close
// (JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE) would end them all; nothing here makes one yet.
func ownGroup(cmd *exec.Cmd) func() {
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}

// atTerminal does not matter here, where ownGroup makes no group.
func atTerminal(*os.File) bool { return false }
