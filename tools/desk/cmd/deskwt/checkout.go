package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// checkout.go — the files of a new worktree, written by several git workers.
//
// Nearly all of `git worktree add` is one process writing every file of the checkout in turn.
// Git can share that between workers (checkout.workers) but does it only when told to.

// checkoutWorkers is how many: past that, a full-size checkout gains little.
const checkoutWorkers = 4

// addCheckout is `git worktree add <args>`.
func addCheckout(dir string, args ...string) error {
	args = append([]string{"worktree", "add"}, args...)
	env := checkoutEnv(dir)
	r := deskkit.Run(deskkit.ToolCall{Name: "git", Args: args, Dir: dir, Start: func(name string, args ...string) *exec.Cmd {
		cmd := execCommand(name, args...)
		if cmd.Env == nil { // a test's stand-in brings its own
			cmd.Env = env
		}
		return cmd
	}})
	return gitFailure(r, args)
}

// checkoutEnv is the environment that has git share the checkout, or nil to leave git alone: the
// operator chose a number, there is one processor, or a hook that the add runs would inherit the
// setting. A command that finds a setting in its environment cannot tell that it changes no
// remote, and the checks of a checkout's origin refuse on that (gitcore.OriginAuthority).
func checkoutEnv(dir string) []string {
	workers := min(checkoutWorkers, runtime.NumCPU())
	if workers < 2 {
		return nil
	}
	if set, err := runGit(dir, "config", "--default", "", "--get", "checkout.workers"); err != nil || set != "" {
		return nil
	}
	hooks, err := runGit(dir, "rev-parse", "--git-path", "hooks/post-checkout", "--git-path", "hooks/reference-transaction", "--git-path", "hooks/post-index-change")
	if err != nil {
		return nil
	}
	for hook := range strings.SplitSeq(hooks, "\n") {
		if !filepath.IsAbs(hook) {
			hook = filepath.Join(dir, hook)
		}
		if _, err := os.Stat(hook); !os.IsNotExist(err) {
			return nil
		}
	}
	// The settings already given this way keep their places; this one comes after them.
	given := 0
	if v := os.Getenv("GIT_CONFIG_COUNT"); v != "" {
		if given, err = strconv.Atoi(v); err != nil || given < 0 {
			return nil
		}
	}
	at := strconv.Itoa(given)
	return append(os.Environ(), "GIT_CONFIG_COUNT="+strconv.Itoa(given+1),
		"GIT_CONFIG_KEY_"+at+"=checkout.workers", "GIT_CONFIG_VALUE_"+at+"="+strconv.Itoa(workers))
}
