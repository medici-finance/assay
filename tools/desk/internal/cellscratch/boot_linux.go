package cellscratch

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// bootID identifies the running kernel's boot. It is an identity, not a time: a clock
// that was stepped cannot make one boot look like another.
func bootID() (string, error) {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b)), err
}

// machineID identifies this machine across restarts, "" when it has no identity.
func machineID() string {
	b, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return ""
	}
	return hashMachine(strings.TrimSpace(string(b)))
}

// pidSpace identifies the set of processes this process can see: a pid recorded in
// another pid namespace names something else here. The host's own namespace has the
// same number under every boot; a container's does not.
func pidSpace() string {
	ns, err := os.Readlink("/proc/self/ns/pid")
	if err != nil {
		return "linux"
	}
	return "linux " + ns
}

// startedAt is when a start identity's process began, by the wall clock as it is set now.
func startedAt(start string) (time.Time, bool) {
	ticks, err := strconv.ParseInt(start, 10, 64)
	now, nowErr := strconv.ParseInt(processClock(), 10, 64)
	if err != nil || nowErr != nil || ticks > now {
		return time.Time{}, false
	}
	return time.Now().Add(-time.Duration(now-ticks) * 10 * time.Millisecond), true
}

// processClock is now as a start identity: clock ticks since boot, of which Linux shows
// 100 a second to every program.
func processClock() string {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return ""
	}
	up, _, _ := strings.Cut(string(b), " ")
	seconds, err := strconv.ParseFloat(up, 64)
	if err != nil {
		return ""
	}
	return strconv.FormatInt(int64(seconds*100)+1, 10)
}
