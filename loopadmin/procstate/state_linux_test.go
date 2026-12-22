package procstate

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func stat(state string, group, threads int) string {
	return fmt.Sprintf("9 (a) b) %s 1 %d 9 0 -1 0 0 0 0 0 0 0 0 0 20 0 %d 0 77\n", state, group, threads)
}

func TestScanNeedsProof(t *testing.T) {
	const group = 40
	for _, c := range []struct {
		name    string
		records map[string]string // pid to stat; "" is a record that cannot be read
		want    bool
	}{
		{"zombies", map[string]string{"1": stat("S", 1, 1), "40": stat("Z", group, 1), "41": stat("X", group, 1)}, true},
		{"running member", map[string]string{"1": stat("S", 1, 1), "40": stat("Z", group, 1), "41": stat("S", group, 1)}, false},
		{"exited first thread", map[string]string{"1": stat("S", 1, 1), "40": stat("Z", group, 3)}, false},
		{"no member", map[string]string{"1": stat("S", 1, 1)}, false},
		{"unreadable record", map[string]string{"1": stat("S", 1, 1), "40": stat("Z", group, 1), "41": ""}, false},
		{"malformed record", map[string]string{"1": stat("S", 1, 1), "40": stat("Z", group, 1), "41": "41 (x) Z"}, false},
		{"restricted view", map[string]string{"40": stat("Z", group, 1)}, false},
	} {
		proc := t.TempDir()
		for pid, record := range c.records {
			path := filepath.Join(proc, pid, "stat")
			if record == "" {
				// A directory where the record should be fails the read.
				if err := os.MkdirAll(path, 0o700); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(record), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := scan(proc, group); got != c.want {
			t.Errorf("%s: scan = %t, want %t", c.name, got, c.want)
		}
	}
}
