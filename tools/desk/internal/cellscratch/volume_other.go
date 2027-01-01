//go:build !linux && !darwin

package cellscratch

import (
	"os"
	"time"
)

// volumeOf has nothing to tell apart: Windows shows a volume mounted in a folder as a
// reparse point, which Go does not take for a directory, so a removal unlinks that point
// and never goes through it. No desk runs on any other system.
func volumeOf(*os.File, string) (volume, error) { return volume{}, nil }

// fileMark has nothing to offer here: an interrupted removal is then judged like any other.
func fileMark(os.FileInfo) (number uint64, changed time.Time, ok bool) {
	return 0, time.Time{}, false
}
