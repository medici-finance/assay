package cellstop

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// listeners says for each pid where it accepts connections from outside the run named nonce, ""
// for nowhere, socketsUnknown when that cannot be read.
func listeners(pids []int, nonce string) map[int]string {
	out := map[int]string{}
	spaces := map[string]map[string]string{} // listeningSockets of a network namespace
	for _, pid := range pids {
		out[pid] = socketsUnknown
		dir := fmt.Sprintf("/proc/%d/", pid)
		fds, err := os.ReadDir(dir + "fd")
		if err != nil {
			continue
		}
		var held []string
		for _, fd := range fds {
			target, err := os.Readlink(dir + "fd/" + fd.Name())
			if inode, ok := strings.CutPrefix(target, "socket:["); err == nil && ok {
				held = append(held, strings.TrimSuffix(inode, "]"))
			}
		}
		if len(held) == 0 {
			out[pid] = ""
			continue
		}
		space, err := os.Readlink(dir + "ns/net")
		if err != nil {
			continue
		}
		if spaces[space] == nil {
			table, err := listeningSockets(dir+"net/", nonce)
			if err != nil {
				continue
			}
			spaces[space] = table
		}
		out[pid] = ""
		for _, inode := range held {
			if where := spaces[space][inode]; where != "" {
				out[pid] = where
			}
		}
	}
	return out
}

// listeningSockets words, by inode, where each listening socket of a network namespace accepts
// connections; "" for one that serves the run named nonce.
func listeningSockets(dir, nonce string) (map[string]string, error) {
	found := map[string]string{}
	b, err := os.ReadFile(dir + "unix")
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		// Num RefCount Protocol Flags Type St Inode Path; the flag is SO_ACCEPTCON.
		f := strings.Fields(line)
		if len(f) < 7 || f[3] != "00010000" {
			continue
		}
		found[f[6]] = "accepts connections on an unnamed socket"
		if len(f) > 7 {
			found[f[6]] = unixListener(strings.Join(f[7:], " "), nonce)
		}
	}
	for _, name := range []string{"tcp", "tcp6"} {
		b, err := os.ReadFile(dir + name)
		if os.IsNotExist(err) {
			continue // no IPv6
		}
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 10 || f[3] != "0A" { // LISTEN
				continue
			}
			_, port, _ := strings.Cut(f[1], ":")
			found[f[9]] = "accepts connections on TCP port " + hexPort(port)
		}
	}
	return found, nil
}

// hexPort reads a port as /proc/net writes it.
func hexPort(s string) string {
	n, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return s
	}
	return strconv.FormatUint(n, 10)
}
