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

func writeMounts(t *testing.T, proc, mounts string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(proc, "self"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proc, "self", "mountinfo"), []byte(mounts), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScanNeedsProof(t *testing.T) {
	const group = 40
	const mounts = "22 1 0:20 / /proc rw,nosuid - proc proc rw\n"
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
		writeMounts(t, proc, mounts)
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

// Every listing here shows PID 1 and only zombies; what differs is whether the
// mounts could hide a running member.
//
// regression: #9554
func TestScanHiddenMember(t *testing.T) {
	const group = 40
	const root = "21 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw\n"
	const plain = "22 21 0:20 / /proc rw,nosuid shared:5 - proc proc rw\n"
	for _, c := range []struct {
		name, mounts string
		want         bool
	}{
		{"plain", root + plain, true},
		{"hidepid off", root + "22 21 0:20 / /proc rw - proc proc rw,hidepid=off\n", true},
		{"hidepid elsewhere", root + plain + "23 21 0:21 / /jail/proc rw - proc proc rw,hidepid=2\n", true},
		{"hidepid number", root + "22 21 0:20 / /proc rw - proc proc rw,gid=9,hidepid=2\n", false},
		{"hidepid name", root + "22 21 0:20 / /proc rw - proc proc rw,hidepid=invisible\n", false},
		{"hidepid ptraceable", root + "22 21 0:20 / /proc rw - proc proc rw,hidepid=ptraceable\n", false},
		{"hidepid over plain", root + plain + "23 22 0:21 / /proc rw - proc proc rw,hidepid=2\n", false},
		{"hidepid after carriage return", root + "22 21 0:20 / /proc rw - proc a\rb rw,hidepid=2\n", false},
		{"hidepid after no-break space", root + "22 21 0:20 / /proc rw - proc a\u00a0b rw,hidepid=2\n", false},
		{"empty source elsewhere", root + plain + "23 21 0:21 / /mnt rw - tmpfs  rw\n", true},
		{"hidepid after empty source", root + "22 21 0:20 / /proc rw - proc  rw,hidepid=2\n", false},
		{"no proc mount", root, false},
		{"other filesystem", root + "22 21 0:20 / /proc rw - tmpfs tmpfs rw\n", false},
		{"malformed", root + plain + "23 21 0:21\n", false},
	} {
		proc := t.TempDir()
		writeMounts(t, proc, c.mounts)
		for pid, record := range map[string]string{"1": stat("S", 1, 1), "40": stat("Z", group, 1)} {
			if err := os.Mkdir(filepath.Join(proc, pid), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(proc, pid, "stat"), []byte(record), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := scan(proc, group); got != c.want {
			t.Errorf("%s: scan = %t, want %t", c.name, got, c.want)
		}
	}
}
