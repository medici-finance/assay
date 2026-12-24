//go:build !linux && !darwin

package main

import (
	"io/fs"
	"time"
)

const ctimeKnown = false

func ctime(fs.FileInfo) time.Time { return time.Time{} }
