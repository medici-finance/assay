//go:build !darwin && !linux

package cellstop

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func inventory() (map[int]process, error) {
	return nil, fmt.Errorf("cell reset process inspection requires macOS or Linux")
}
func ancestors(map[int]process) map[int]bool { return nil }
func terminate(process, bool) error {
	return fmt.Errorf("cell reset process termination is unsupported")
}

type signalKind int

const (
	sigTerm signalKind = 15
	sigKill signalKind = 9
)

func signalMarked(process, Marker, signalKind) error {
	return fmt.Errorf("cell process termination is unsupported on this platform")
}

// errNoDescendants is a variable, not built at each return, so a caller's error check is not a
// provably constant comparison on this platform (staticcheck SA4023); every call still refuses.
var errNoDescendants = errors.New("could-not-check: listing a session's processes requires macOS or Linux")

// Descendants cannot read the process table here, so it never claims a session started nothing.
func Descendants(Marker, int, []int) ([]Descendant, error) { return nil, errNoDescendants }

// EndDescendants signals nothing here.
func EndDescendants(context.Context, Marker, []Descendant, []int, time.Duration) (ended, hosts []Descendant, err error) {
	return nil, nil, errNoDescendants
}

func inventoryAll() (map[int]process, error) { return inventory() }

// AllMarked cannot list the processes here.
func AllMarked() (map[Marker][]Marked, error) {
	_, err := inventory()
	return nil, err
}
