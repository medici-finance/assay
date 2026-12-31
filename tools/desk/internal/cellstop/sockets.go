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
// from outside the run. A listed process without any is present with "".
//
// macOS does not mark a listening unix socket. One bound to a name is shown by that name, and the
// connecting end by "->0x...", so a named one counts as accepting.
func parseLsof(out, nonce string) map[int]string {
	found := map[int]string{}
	pid, kind, name := 0, "", ""
	flush := func(listen bool) {
		if pid == 0 || found[pid] != "" || name == "" {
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
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		value := line[1:]
		switch line[0] {
		case 'p':
			flush(listen)
			pid, kind, name, listen = atoi(value), "", "", false
			if pid > 0 {
				found[pid] = ""
			}
		case 'f':
			flush(listen)
			kind, name, listen = "", "", false
		case 't':
			kind = value
		case 'n':
			name = value
		case 'T':
			listen = listen || value == "ST=LISTEN"
		}
	}
	flush(listen)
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
