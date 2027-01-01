//go:build !unix

package cellstop

import "os/exec"

const keptOpenFlags = 0

func ownGroup(*exec.Cmd) {}
