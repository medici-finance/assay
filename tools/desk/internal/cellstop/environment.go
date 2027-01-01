//go:build darwin || linux

package cellstop

import "strings"

func relevantEnvironment(entries []string) map[string]string {
	out := map[string]string{}
	for _, entry := range entries {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		switch key {
		case "GOCACHE", "GOMODCACHE", "GOPATH", "DESK_SESSION", "DESK_ROOTS", "HOME", "ASSAY_CONFIG_HOME", "PWD",
			EnvCell, EnvCellDir, EnvCellRole,
			EnvScratchID, EnvScratchParent, EnvOutlivesDesk, envScratchRoot, "TMPDIR", "TMUX", "TMUX_TMPDIR", "STY", envZellij:
			out[key] = value
		}
	}
	return out
}

// anyEntry reports whether an environment was readable at all: a withheld one has no entries.
func anyEntry(entries []string) bool {
	for _, e := range entries {
		if strings.Contains(e, "=") {
			return true
		}
	}
	return false
}

// parseProcargs2 splits macOS's kern.procargs2: the argument count, the executable, padding, the
// arguments, then the environment. env is empty when the kernel withheld it.
func parseProcargs2(b []byte, order func([]byte) uint32) (args, env []string, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	argc := int(order(b[:4]))
	_, rest, found := strings.Cut(string(b[4:]), "\x00")
	if !found {
		return nil, nil, false
	}
	fields := strings.Split(strings.TrimLeft(rest, "\x00"), "\x00")
	if argc < 0 || argc >= len(fields) {
		return nil, nil, false
	}
	return fields[:argc], fields[argc:], true
}
