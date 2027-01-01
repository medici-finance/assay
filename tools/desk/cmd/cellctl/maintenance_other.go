//go:build !darwin && !linux

package main

import (
	"fmt"
	"os"
	"os/exec"
)

func ownSession(*exec.Cmd)                 {}
func endSession(c *exec.Cmd)               { _ = c.Process.Kill() }
func releaseMaintenanceAdmissions()        {}
func holdMaintenanceAdmission(*Cell) error { return nil }
func waitResetAdmission(*Cell) (*os.File, error) {
	return nil, fmt.Errorf("reset unsupported on this platform")
}
