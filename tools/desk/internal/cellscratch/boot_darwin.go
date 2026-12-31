package cellscratch

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

// bootID identifies the running kernel's boot. It is an identity, not a time: a clock
// that was stepped cannot make one boot look like another.
func bootID() (string, error) { return unix.Sysctl("kern.bootsessionuuid") }

// machineID identifies this machine across restarts, "" when it cannot be read.
func machineID() string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output()
	if err != nil {
		return ""
	}
	return hashMachine(platformUUID(string(out)))
}

// pidSpace identifies the set of processes this process can see. A Linux container on
// the same Mac shares files with it, never processes.
func pidSpace() string { return "darwin" }

// startedAt is not needed here: a start identity is a wall-clock time (wallStart).
func startedAt(string) (time.Time, bool) { return time.Time{}, false }

// processClock is now as a start identity, which macOS takes from the wall clock.
func processClock() string {
	now := time.Now()
	return fmt.Sprintf("%d.%06d", now.Unix(), now.Nanosecond()/1000)
}
