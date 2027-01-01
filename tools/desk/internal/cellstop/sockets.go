package cellstop

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// socketsUnknown is what a listens answer says of a process whose sockets could not be read.
const socketsUnknown = "has sockets that could not be read"

// listening words where a process accepts connections: a unix socket by its path, anything else by
// its address. A socket inside the run's own scratch, whose path holds the run's id, serves the run.
func listening(address, nonce string) string {
	if filepath.IsAbs(address) && nonce != "" && slices.Contains(strings.Split(address, "/"), nonce) {
		return ""
	}
	return "accepts connections on " + address
}

// parseLsof reads `lsof -F pftnT` output: for each process it lists, where it accepts connections
// from outside the run. A listed process without any is present with "". One whose files are not
// listed, or where lsof gives an error in place of a file's type, is socketsUnknown.
//
// macOS does not mark a listening unix socket. One bound to a name is shown by that name, and the
// connecting end by "->0x...", so a named one counts as accepting.
func parseLsof(out, nonce string) map[int]string {
	found := map[int]string{}
	pid, kind, name := 0, "", ""
	file, typed, failed := false, false, false
	flush := func(listen bool) {
		if pid == 0 || !file {
			return
		}
		typed, failed = typed || kind != "", failed || kind == ""
		if found[pid] != "" {
			return
		}
		unix := kind == "unix" && filepath.IsAbs(name)
		inet := strings.HasPrefix(kind, "IP") && listen
		if unix {
			path, _, _ := strings.Cut(name, " type=")
			found[pid] = listening(path, nonce)
		} else if inet {
			found[pid] = listening(name, nonce)
		}
	}
	listen := false
	end := func() {
		flush(listen)
		if pid != 0 && found[pid] == "" && (failed || !typed) {
			found[pid] = socketsUnknown
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		value := line[1:]
		switch line[0] {
		case 'p':
			end()
			pid, kind, name, listen = atoi(value), "", "", false
			file, typed, failed = false, false, false
			if pid > 0 {
				found[pid] = ""
			}
		case 'f':
			flush(listen)
			file, kind, name, listen = true, "", "", false
		case 't':
			kind = value
		case 'n':
			name = value
		case 'T':
			listen = listen || value == "ST=LISTEN"
		}
	}
	end()
	return found
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// hexPort reads a port as /proc/net writes it.
func hexPort(s string) string {
	n, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return s
	}
	return strconv.FormatUint(n, 10)
}
