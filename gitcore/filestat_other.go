//go:build !linux && !darwin

package gitcore

import "os"

// sameOwnerAndChange has no answer here, so git is asked.
func sameOwnerAndChange(*indexEntry, os.FileInfo) bool { return false }
