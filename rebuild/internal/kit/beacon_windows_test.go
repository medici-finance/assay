package kit

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// A reader may forbid the replacement of the file it reads: the old beacon then stays, and no lock or leftover does.
func TestBeaconHeldByAReader(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	write := func(v string) (string, error) {
		return MutateBeacon("s", func(b Beacon) (BeaconAction, error) {
			if b == nil {
				return BeaconKeep, nil
			}
			b["note"] = []byte(`"` + v + `"`)
			return BeaconWrite, nil
		})
	}
	path, err := write("first")
	if err != nil {
		t.Fatal(err)
	}
	const before = `{"session":"s"}`
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	name, _ := windows.UTF16PtrFromString(path)
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := write("second"); err == nil {
		t.Error("replaced a file that a reader held")
	}
	if after, _ := os.ReadFile(path); string(after) != before {
		t.Errorf("changed to %s", after)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".roster-beacon-*")); len(left) > 0 {
		t.Errorf("left %v", left)
	}
	_ = windows.CloseHandle(h)
	if _, err := write("third"); err != nil {
		t.Error(err)
	}
}
