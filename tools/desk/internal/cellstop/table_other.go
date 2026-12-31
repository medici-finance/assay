//go:build !darwin && !linux

package cellstop

import "errors"

// A Windows desk runs in a job object, which ends everything the desk started.
func processTable() (map[int]row, error) {
	return nil, errors.New("process inspection requires macOS or Linux")
}
func processFacts(int) facts  { return facts{} }
func bootID() (string, error) { return "", errors.New("unsupported") }
