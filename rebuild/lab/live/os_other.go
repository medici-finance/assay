//go:build !linux

package main

import (
	"errors"
	"os"
	"syscall"
)

// Only here so that the program builds and can say that it does not work on this system: see install.
var detached = &syscall.SysProcAttr{}

func yield()       {}
func keepIgnored() {}
func ownFiles()    {}

func takeInput() (*os.File, error) { return nil, errors.ErrUnsupported }
