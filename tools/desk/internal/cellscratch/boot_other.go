//go:build !linux && !darwin

package cellscratch

import (
	"errors"
	"runtime"
	"time"
)

func bootID() (string, error) { return "", errors.New("no boot identity on this platform") }

func machineID() string { return "" }

func pidSpace() string { return runtime.GOOS }

func processClock() string { return "" }

func startedAt(string) (time.Time, bool) { return time.Time{}, false }
