package cellstop

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// listeners asks lsof, at the fixed path macOS ships it, about all of pids at once. A process the
// answer does not list, or no answer, is socketsUnknown.
func listeners(pids []int, nonce string) map[int]string {
	list := make([]string, len(pids))
	for i, pid := range pids {
		list[i] = strconv.Itoa(pid)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Its exit code is 1 when any one pid is gone, so what it lists is the answer.
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-n", "-P", "-w", "-F", "pftnT", "-p", strings.Join(list, ","))
	cmd.WaitDelay = 500 * time.Millisecond // a helper it started must not keep its output open
	out, _ := cmd.Output()
	if ctx.Err() != nil {
		out = nil // cut short: what is missing would read as "nowhere"
	}
	found := lsofListeners(string(out), nonce)
	for _, pid := range pids {
		if _, ok := found[pid]; !ok {
			found[pid] = socketsUnknown
		}
	}
	return found
}
