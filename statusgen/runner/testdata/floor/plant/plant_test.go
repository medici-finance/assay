// Package plant has the rows that TestTheFloorHidesNoOtherFailure gives to check-floor.sh.
package plant

import (
	"os"
	"testing"
)

const words = "no sandbox on this machine, and ASSAY_TEST_SANDBOX=required: could not start the sandbox: fork/exec /proc/self/exe: read-only file system"

func TestFine(*testing.T) {}

func TestRefused(t *testing.T) { t.Fatal(words) }

func TestFails(t *testing.T) { t.Fatal("got 1, want 2") }

func TestRefusedAndFails(t *testing.T) {
	t.Error(words)
	t.Error("got 1, want 2")
}

func TestPanics(t *testing.T) {
	t.Log(words)
	panic("no map")
}

func TestExits(t *testing.T) {
	t.Log(words)
	os.Exit(1)
}

func TestSkips(t *testing.T) { t.Skip(words) }
