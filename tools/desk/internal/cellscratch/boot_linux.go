package cellscratch

import (
	"os"
	"strings"
)

// bootID identifies the running kernel's boot. It is an identity, not a time: a clock
// that was stepped cannot make one boot look like another.
func bootID() (string, error) {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b)), err
}

// pidSpace identifies the set of processes this process can see: a pid recorded in
// another pid namespace names something else here.
func pidSpace() string {
	ns, err := os.Readlink("/proc/self/ns/pid")
	if err != nil {
		return "linux"
	}
	return "linux " + ns
}
