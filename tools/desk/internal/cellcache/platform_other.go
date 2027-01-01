//go:build !darwin && !linux

package cellcache

import (
	"fmt"
	"os"
	"time"
)

const noFollow = 0

// noBlock is inert here: validatePath refuses every candidate on an
// unsupported platform before any metadata read can reach it.
const noBlock = 0

func unsupported() error                           { return fmt.Errorf("managed Go cache requires macOS or Linux") }
func validatePath(string) error                    { return unsupported() }
func identity(os.FileInfo) (uint64, uint64, error) { return 0, 0, unsupported() }
func checkEntry(os.FileInfo, uint64) error         { return unsupported() }
func diskFree(string) (uint64, error)              { return 0, unsupported() }
func changeTime(*os.Root, string) (time.Time, error) {
	return time.Time{}, errNoChangeTime
}
func filesystemName(uint64) string { return "unavailable" }

// errNoGroup is a variable, not a call, so analysis of the shared caller
// does not read its error check as always true on this platform. The caller
// is unreachable here anyway: validatePath refuses first.
var errNoGroup = unsupported()

// errNoChangeTime is a variable for the same reason.
var errNoChangeTime = unsupported()

func groupEmpty(int) (bool, error) { return false, errNoGroup }
