package git

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

var toolEnv = strings.Fields("PATH HOME USER LOGNAME SHELL TERM TMPDIR TMP TEMP LANG LANGUAGE TZ SSH_AUTH_SOCK")

// Tool runs the git program for a desk tool, without the variables that could redirect git, and gives its trimmed output.
func Tool(tool, dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, []string{}
	for _, pair := range os.Environ() {
		if name, _, ok := strings.Cut(pair, "="); ok && (slices.Contains(toolEnv, name) || strings.HasPrefix(name, "LC_")) {
			cmd.Env = append(cmd.Env, pair)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		err = errors.New(strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		err = fmt.Errorf("gitexec: %s: git %s: %w", tool, args[0], err)
	}
	return strings.TrimSpace(string(out)), err
}
