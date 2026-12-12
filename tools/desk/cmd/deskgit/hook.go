package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Run the configured hook once per destination before requesting a token.
// Git resolves core.hooksPath and runs the hook from the worktree root. Use
// the last local tracking tip for its remote field, or zeros for a new branch.
// The server still decides whether the update is a fast forward.
func runPushGuard(dir, branch, repo string, dests []string) error {
	git, err := deskkit.SystemGit()
	if err != nil {
		return deskkit.Unverifiable("cannot resolve git for pre-push", err)
	}
	ref := "refs/heads/" + branch
	sha, err := runGit(dir, "rev-parse", "--verify", ref)
	if err != nil {
		return deskkit.Unverifiable("cannot identify the pre-push commit", nil)
	}
	old, err := runGit(dir, "rev-parse", "--verify", "refs/remotes/origin/"+branch)
	if err != nil {
		old = strings.Repeat("0", len(sha))
	}
	for _, dest := range dests {
		cmd := execCommand(git, "hook", "run", "--ignore-missing", "--to-stdin=/dev/stdin", "pre-push", "--", "origin", deskkit.RedactRemoteUserinfo(dest))
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + deskkit.DeskPath, "HOME=" + os.Getenv("HOME"), "GIT_TERMINAL_PROMPT=0", "KUBECONFIG=" + os.DevNull}
		cmd.Stdin = strings.NewReader(fmt.Sprintf("%s %s %s %s\n", ref, sha, ref, old))
		// Neither stream belongs in an audit record.
		if err := cmd.Run(); err != nil {
			return deskkit.Refused("pre-push guard did not approve this update")
		}
	}
	// core.hooksPath does not disable hooks declared by event in config.
	// A credential-bearing push requires those to be absent.
	keys, err := runGit(dir, "config", "--includes", "--null", "--name-only", "--list")
	if err != nil {
		return deskkit.Unverifiable("cannot check configured hook events", nil)
	}
	for _, key := range strings.Split(keys, "\x00") {
		if strings.HasPrefix(strings.ToLower(key), "hook.") && strings.HasSuffix(strings.ToLower(key), ".event") {
			return deskkit.Refused("authenticated push requires file-based hooks")
		}
	}
	current, err := runGit(dir, "rev-parse", "--verify", ref)
	if err != nil || current != sha {
		return deskkit.Refused("branch changed during pre-push")
	}
	checked, err := resolveDestinations(dir, repo, true)
	if err != nil || !slices.Equal(checked, dests) {
		return deskkit.Refused("destination changed during pre-push")
	}
	return nil
}
