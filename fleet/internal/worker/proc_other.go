//go:build !linux

package worker

import "errors"

func harden() error { return errors.New("fleet worker runs on Linux only") }

type procInfo struct {
	pid, ppid int
	zombie    bool
}

func alterable(string) bool   { return true }
func deadChild() int          { return 0 }
func ownedByMe(string) bool   { return true }
func (w *worker) ownSignals() {}

func killPod() {}
func kill(int) {}
func reap(int) {}

func removeIPC() error { return nil }

func descendants(map[int]bool) []procInfo { return nil }

func inMemory(string) error { return errors.New("it is not known to be kept in memory") }
