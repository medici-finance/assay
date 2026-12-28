// Package leak fails for a reason of its own behind a test that was refused.
package leak

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	code := m.Run()
	fmt.Println("leak check: 3 temporary folders were left behind")
	os.Exit(code)
}

func TestRefused(t *testing.T) {
	t.Fatal("no sandbox on this machine, and ASSAY_TEST_SANDBOX=required: could not start the sandbox: fork/exec /proc/self/exe: read-only file system")
}
