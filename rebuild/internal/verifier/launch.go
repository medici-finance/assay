package verifier

import (
	"os"
	"runtime"
	"slices"
	"strings"
)

// launchVars keep every Git configuration but the repository's own from a Verify command.
var launchVars = []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=0", "GIT_TERMINAL_PROMPT=0"}

func dropped(kv string) bool {
	key, _, _ := strings.Cut(kv, "=")
	return strings.HasPrefix(strings.ToUpper(key), "GIT_") || key == "SSH_ASKPASS" ||
		runtime.GOOS == "windows" && strings.EqualFold(key, "SSH_ASKPASS")
}

// LaunchEnv is the environment a Verify command runs in.
func LaunchEnv() []string { return append(slices.DeleteFunc(os.Environ(), dropped), launchVars...) }

// LaunchShell sets up the same environment in a POSIX shell.
func LaunchShell() string {
	return `for v in $(env | sed -n 's/^\([Gg][Ii][Tt]_[A-Za-z0-9_]*\)=.*/\1/p') SSH_ASKPASS; do unset "$v"; done` +
		"\nexport " + strings.Join(launchVars, " ")
}
