package cellscratch

import (
	"os"
	"testing"
)

// A kernel that does not number mounts in a file's status shows them in /proc; both agree.
//
// regression: #5353
func TestMountNumber(t *testing.T) {
	dir, err := os.Open(t.TempDir())
	must(t, err)
	t.Cleanup(func() { must(t, dir.Close()) })
	want, err := volumeOf(dir, ".")
	must(t, err)
	if got, err := mountNumber(int(dir.Fd()), "."); err != nil || got == 0 || got != want.mount {
		t.Fatal(got, want, err)
	}
	proc, err := os.Open("/proc")
	must(t, err)
	t.Cleanup(func() { must(t, proc.Close()) })
	if other, err := mountNumber(int(proc.Fd()), "."); err != nil || other == want.mount {
		t.Fatal(other, err)
	}
}
