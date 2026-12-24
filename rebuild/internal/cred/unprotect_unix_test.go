//go:build unix

package cred

import (
	"os"
	"testing"
)

func unprotect(t *testing.T, path string) {
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
}
