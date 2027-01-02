//go:build !darwin && !linux

package deskkit

import (
	"os"
	"time"
)

// changeTime has no source on this platform.
func changeTime(os.FileInfo) (time.Time, bool) { return time.Time{}, false }
