//go:build !darwin && !linux

package cellstop

import (
	"errors"
	"fmt"
)

// errNoInventory is a variable, so that a caller's error check is not a constant here.
var errNoInventory = errors.New("cell reset process inspection requires macOS or Linux")

func inventory() (map[int]process, error) {
	return nil, errNoInventory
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

func inventoryAll() (map[int]process, error) { return inventory() }

// AllMarked cannot list the processes here.
func AllMarked() (map[Marker][]Marked, error) {
	_, err := inventory()
	return nil, err
}
