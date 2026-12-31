package cellscratch

import "golang.org/x/sys/unix"

// bootID identifies the running kernel's boot. It is an identity, not a time: a clock
// that was stepped cannot make one boot look like another.
func bootID() (string, error) { return unix.Sysctl("kern.bootsessionuuid") }

// pidSpace identifies the set of processes this process can see. A Linux container on
// the same Mac shares files with it, never processes.
func pidSpace() string { return "darwin" }
