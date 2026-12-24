package main

import (
	"fmt"
	"os"
)

func runPinned(path string, _, _ []string) {
	fmt.Fprintf(os.Stderr, "statusgen: refusing to run: the hotfix overlay is not supported on Windows, so the pinned %s is not started in its place\n", path)
}
