//go:build !linux

package worker

import "errors"

func harden() error { return errors.New("fleet worker runs on Linux only") }

type procInfo struct {
	pid, ppid int
	zombie    bool
}

func alterable(string) bool   { return true }
func ownedByMe(string) bool   { return true }
func (w *worker) ownSignals() {}

func descendants(map[int]bool) []procInfo { return nil }
