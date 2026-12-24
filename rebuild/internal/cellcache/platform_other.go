//go:build !darwin && !linux

package cellcache

import (
	"errors"
	"os"
	"time"
)

const (
	noFollow = 0
	noBlock  = 0
)

var errUnsupported = errors.New("managed Go cache requires macOS or Linux")

func validatePath(string) error                      { return errUnsupported }
func identity(os.FileInfo) (uint64, uint64, error)   { return 0, 0, errUnsupported }
func checkEntry(os.FileInfo, uint64) error           { return errUnsupported }
func diskFree(string) (uint64, error)                { return 0, errUnsupported }
func changeTime(*os.Root, string) (time.Time, error) { return time.Time{}, errUnsupported }
func filesystemName(uint64) string                   { return "unavailable" }
func groupEmpty(int) (bool, error)                   { return false, errUnsupported }
