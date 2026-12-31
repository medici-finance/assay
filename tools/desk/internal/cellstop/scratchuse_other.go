//go:build !darwin && !linux

package cellstop

import (
	"context"
	"errors"
)

var errNoProcessView = errors.New("process inspection requires macOS or Linux")

func sessionOf(int) int { return 0 }

func scratchFiles(context.Context, map[int]process) (map[int]fileUse, error) {
	return nil, errNoProcessView
}

func processEnvironmentRead(int) (map[string]string, bool, error) {
	return nil, false, errNoProcessView
}
