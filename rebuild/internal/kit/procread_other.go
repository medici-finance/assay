//go:build !linux

package kit

import "os"

func readKernelFile(path string) ([]byte, error) { return os.ReadFile(path) }
