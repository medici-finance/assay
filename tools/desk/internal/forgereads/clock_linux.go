package forgereads

import (
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// hostNow is nanoseconds since boot. It never steps and is the same for every process.
func hostNow() (int64, bool) {
	var ts unix.Timespec
	if unix.ClockGettime(unix.CLOCK_BOOTTIME, &ts) != nil {
		return 0, false
	}
	return ts.Nano(), true
}

// bootID names the boot hostNow counts from, and the time namespace that may offset it.
func bootID() string {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	id := strings.TrimSpace(string(b))
	if ns, err := os.Readlink("/proc/self/ns/time"); err == nil && id != "" {
		id += " " + ns
	}
	return id
}
