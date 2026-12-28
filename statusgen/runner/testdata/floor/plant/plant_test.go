// Package plant has the rows that TestTheFloorHidesNoOtherFailure gives to check-floor.sh.
package plant

import (
	"fmt"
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

func TestRefusedPrintsAndFails(t *testing.T) {
	t.Error(words)
	fmt.Println("some output")
	t.Error("got 1, want 2")
}

func TestRefusedAndCleanupFails(t *testing.T) {
	t.Cleanup(func() { t.Error("got 1, want 2") })
	t.Cleanup(func() { fmt.Println("some output") })
	t.Fatal(words)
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
