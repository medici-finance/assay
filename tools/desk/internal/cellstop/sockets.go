//go:build darwin || linux

package cellstop

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// listening words where a process accepts connections: a unix socket by its path, anything else by
// its address. A socket inside the run's own scratch, whose path holds the run's id, serves the run.
func listening(address, nonce string) string {
	if filepath.IsAbs(address) && nonce != "" && slices.Contains(strings.Split(address, "/"), nonce) {
		return ""
	}
	if !strings.HasPrefix(address, "TCP port ") {
		address = strconv.Quote(address) // a process chooses its socket's name
	}
	return "accepts connections on " + address
}

// lsofListeners says of each process that `lsof -F pftnT` lists where it accepts connections from
// outside the run. A listed process without any is present with "". One whose files are not
// listed, or where lsof gives an error in place of a file's type, is socketsUnknown.
//
// macOS does not mark a listening unix socket. One bound to a name is shown by that name, and the
// connecting end by "->0x...", so a named one counts as accepting.
func lsofListeners(out, nonce string) map[int]string {
	found := map[int]string{}
	for pid, files := range parseLsof(out) {
		typed, failed := false, false
		where := ""
		for _, f := range files {
			typed, failed = typed || f.kind != "", failed || f.kind == ""
			if where != "" {
				continue
			}
			if f.kind == "unix" && filepath.IsAbs(f.name) {
				path, _, _ := strings.Cut(f.name, " type=")
				where = listening(path, nonce)
			} else if strings.HasPrefix(f.kind, "IP") && f.listen {
				where = listening(f.name, nonce)
			}
		}
		if where == "" && (failed || !typed) {
			where = socketsUnknown
		}
		found[pid] = where
	}
	return found
}
