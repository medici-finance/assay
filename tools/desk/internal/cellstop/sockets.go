//go:build darwin || linux

package cellstop

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// unixListener words where a process accepts connections on a unix socket. A process chooses that
// path, so it is always quoted, whatever it looks like. A socket inside the run's own scratch, whose
// path holds the run's id, serves the run: "".
func unixListener(path, nonce string) string {
	if filepath.IsAbs(path) && nonce != "" && slices.Contains(strings.Split(path, "/"), nonce) {
		return ""
	}
	return "accepts connections on " + strconv.Quote(path)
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
				where = unixListener(path, nonce)
			} else if strings.HasPrefix(f.kind, "IP") && f.listen {
				where = "accepts connections on " + strconv.Quote(f.name)
			}
		}
		if where == "" && (failed || !typed) {
			where = socketsUnknown
		}
		found[pid] = where
	}
	return found
}
