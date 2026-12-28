// Package testprog helps tests that write a program and start it.
package testprog

import (
	"os"
	"syscall"
)

// Write writes a program that a test starts. No other goroutine can start a process meanwhile: that one would hold the file open for
// writing until its own program runs, and starting this one would fail with "text file busy".
func Write(path string, text []byte) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(path, text, 0o755)
}
