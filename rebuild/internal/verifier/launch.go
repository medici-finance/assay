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
