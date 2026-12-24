//go:build !linux

package main

import (
	"errors"
	"syscall"
)

// Only here so that the program builds and can say that it does not work on this system: see install.
var detached = &syscall.SysProcAttr{}

func moveInput(_, _, _ int) error { return errors.ErrUnsupported }

func yield() {}
