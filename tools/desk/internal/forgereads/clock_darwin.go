package forgereads

import "golang.org/x/sys/unix"

// clockMonotonic is Darwin's CLOCK_MONOTONIC: it counts from boot and goes on during sleep.
const clockMonotonic = 6

func hostNow() (int64, bool) {
	var ts unix.Timespec
	if unix.ClockGettime(clockMonotonic, &ts) != nil {
		return 0, false
	}
	return ts.Nano(), true
}

func bootID() string {
	id, err := unix.Sysctl("kern.bootsessionuuid")
	if err != nil {
		return ""
	}
	return id
}
