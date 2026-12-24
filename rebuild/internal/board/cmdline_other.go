//go:build !windows

package board

import "os/exec"

func plainCommandLine(*exec.Cmd, []string) {}
