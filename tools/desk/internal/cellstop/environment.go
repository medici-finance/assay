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
