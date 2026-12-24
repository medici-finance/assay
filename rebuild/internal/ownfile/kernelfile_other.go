//go:build !linux

package ownfile

import "os"

func readKernelFile(path string) ([]byte, error) { return os.ReadFile(path) }
