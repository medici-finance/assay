//go:build !darwin && !linux

package cellstop

import (
	"errors"
	"fmt"
)

// A Windows desk runs in a job object, which ends everything the desk started.
func processTable() (map[int]row, error) {
	return nil, fmt.Errorf("process inspection requires macOS or Linux: %w", errors.ErrUnsupported)
}
func processFacts(int) facts  { return facts{} }
func bootID() (string, error) { return "", errors.New("unsupported") }
