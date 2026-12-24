//go:build unix

package main

import (
	"fmt"
	"os"
	"syscall"
)

func runPinned(path string, args, env []string) {
	err := syscall.Exec(path, append([]string{path}, args...), env)
	fmt.Fprintf(os.Stderr, "statusgen: could not exec pinned %s: %v\n", path, err)
}
