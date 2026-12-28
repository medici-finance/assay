//go:build !unix

package main

import (
	"fmt"
	"os"
)

// getuid mirrors the unix seam so the package's tests compile here; nothing reads it.
var getuid = os.Getuid

// checkPrivate cannot establish a unix mode or owner on this platform, so it refuses: deskkube's
// credential checks are defined in those terms and an unchecked credential is never used. It is a
// func value, matching the unix function's signature, so callers' shared `err != nil` branch is not
// a provably constant comparison on this platform (staticcheck SA4023); every call still refuses.
var checkPrivate = func(path string, _ os.FileInfo, _ bool) error {
	return fmt.Errorf("cannot verify the mode and owner of %s on this platform", path)
}
