//go:build !darwin && !linux

package cellstop

import (
	"errors"
	"fmt"
)

// errNoTable is a variable, so that a caller's error check is not a constant here.
var errNoTable = fmt.Errorf("process inspection requires macOS or Linux: %w", errors.ErrUnsupported)

// A Windows desk runs in a job object, which ends everything the desk started.
func processTable() (map[int]row, error) {
	return nil, errNoTable
}
func processFacts(int) facts  { return facts{} }
func bootID() (string, error) { return "", errors.New("unsupported") }
