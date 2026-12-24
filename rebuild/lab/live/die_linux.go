package main

import (
	"os/exec"
	"syscall"
)

// dieWithParent keeps a hard kill of the recorder a hard kill of the command, as it would be without the recorder.
func dieWithParent(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} }
