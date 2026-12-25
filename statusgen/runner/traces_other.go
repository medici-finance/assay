//go:build !linux

package runner

import (
	"io/fs"
	"time"
)

type stamp struct {
	mode fs.FileMode
	size int64
	at   time.Time
}

func stampOf(i fs.FileInfo) stamp {
	if i.IsDir() {
		return stamp{mode: i.Mode()}
	}
	return stamp{i.Mode(), i.Size(), i.ModTime()}
}
