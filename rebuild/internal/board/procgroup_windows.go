package board

import "os/exec"

// killWithChildren does nothing here: Windows has no group kill, so a hung helper may outlive its git. WaitDelay still ends the wait.
func killWithChildren(*exec.Cmd) {}
