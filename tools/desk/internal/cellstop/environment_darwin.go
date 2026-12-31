package cellstop

import (
	"encoding/binary"
	"fmt"
	"golang.org/x/sys/unix"
)

func processEnvironment(pid int) (map[string]string, error) {
	env, _, err := processEnvironmentRead(pid)
	return env, err
}

// processEnvironmentRead also reports whether the environment was actually readable: macOS
// returns the arguments of its platform binaries with the environment withheld, which is not
// the same thing as an empty environment.
func processEnvironmentRead(pid int) (map[string]string, bool, error) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, false, err
	}
	_, env, ok := parseProcargs2(b, binary.NativeEndian.Uint32)
	if !ok {
		return nil, false, fmt.Errorf("process arguments unavailable")
	}
	return relevantEnvironment(env), anyEntry(env), nil
}
