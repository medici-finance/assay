package main

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// A flag is refused when it abbreviates or extends one of these names, as git would accept the abbreviation.
type namedFlags struct {
	flags  [][2]string // name, why
	format string
}

var pushFlags = namedFlags{[][2]string{
	{"force", "would overwrite the remote ref non-fast-forward — deskgit push only fast-forwards the current branch"},
	{"delete", "would delete the remote ref — deskgit push only advances the current branch's own ref"},
	{"prune", "would delete remote refs absent locally — deskgit push touches only the current branch"},
	{"mirror", "would force every local ref onto the remote — deskgit push touches only the current branch"},
	{"tags", "would push tags — deskgit push moves only the current branch's ref"},
	{"no-verify", "would skip the pre-push hook (deskpushguard) — deskgit never bypasses it"},
}, "refused: %q names the option --%s, which %s. deskgit push builds a fixed argv " +
	"and passes no caller flag to git; the option is refused by name as well"}

var programFlags = namedFlags{[][2]string{{"receive-pack"}, {"upload-archive"}, {"exec"}, {"exec-path"}, {"config-env"}},
	"refused: %q names the transport-exec/config-injection option --%s, " +
		"which makes git execute a caller-chosen program — the issue #1555 " +
		"vector. deskgit never passes a caller flag to git; the option is " +
		"refused by name as well%s"}

func refuseNamed(args []string, named namedFlags) error {
	for _, arg := range args {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if arg == "-" || arg == "--" || !strings.HasPrefix(arg, "-") || name == "" {
			continue
		}
		if name == "C" && named.format == programFlags.format {
			return kit.Refused("refused: -C is not accepted — it changes git's working directory, which would move the act off the verified worktree (issue #1555)")
		}
		for _, f := range named.flags {
			if strings.HasPrefix(f[0], name) || strings.HasPrefix(name, f[0]) {
				return kit.Refused(fmt.Sprintf(named.format, arg, f[0], f[1]))
			}
		}
	}
	return nil
}
