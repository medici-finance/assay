package cellstop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func processEnvironment(pid int) (map[string]string, error) {
	env, _, err := processEnvironmentRead(pid)
	return env, err
}

// processEnvironmentRead also reports whether any environment entry was readable.
func processEnvironmentRead(pid int) (map[string]string, bool, error) {
	b, err := readAtOnce(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		return nil, false, err
	}
	entries := strings.Split(string(b), "\x00")
	return relevantEnvironment(entries), anyEntry(entries), nil
}

// readAtOnce reads the file in one call. In several, a process that ends between two of them gives
// only the beginning of its environment, which then seems to lack what follows.
func readAtOnce(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	for size := 64 << 10; ; size *= 4 {
		b := make([]byte, size)
		n, err := f.ReadAt(b, 0)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		if n < size {
			return b[:n], nil
		}
	}
}
