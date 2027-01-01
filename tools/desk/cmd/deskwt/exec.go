package main

import (
	"os"
	"os/exec"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// execCommand is the seam for lifecycle git invocations. Maintenance uses the separate
// context-aware maintenanceCommand seam so its total deadline also bounds inventory.
// Production binds it to exec.Command; tests wrap it to RECORD every argv (so the "no --force in
// any git argv" assertion is checked on the real constructed argv) while still
// delegating to a real git process against a scratch fixture. Both seams keep explicit
// argv and have real-Git command-contract tests.
var execCommand = exec.Command

// runGit executes `git <args...>` in dir and returns trimmed stdout. The argv is
// ALWAYS an explicit slice built from literal verbs plus values that have already been
// regex-validated (name/branch/base) or derived from git state — never a shell string
// and never a raw caller flag ("constructed argv only, no caller flag passthrough").
// A `--force` can therefore never reach git through this path.
func runGit(dir string, args ...string) (string, error) {
	stdout, _, err := runGitStreams(dir, args...)
	return stdout, err
}

// pushTransportGate is the PUSH-transport custody gate for `deskwt add`. A worktree
// INHERITS the source checkout's remote, so a worktree cut from an SSH-remoted checkout is
// pre-loaded to push under whatever key this machine's agent holds. Refusing at CREATE time
// — before the branch exists, before a dispatched agent has committed anything into it — is
// cheaper than refusing at push time, when the work is already in the tree.
//
// Both reads (`config --list -z`, `remote get-url --push --all origin`) go through this
// package's ONE argv seam, so the "no --force in any git argv"
// assertion still runs over every git call add makes. See deskkit/pushtransport.go.
func pushTransportGate(dir, verb string) error {
	return deskkit.CheckPushTransport(deskkit.PushTransportInput{
		Tool: "deskwt", Verb: verb, Dir: dir, Remote: "origin",
		ConfigZ: func() (string, error) { return gitConfigZ(dir) },
		// git's own resolution of the push URL, url.<base>.insteadOf / pushInsteadOf rewrites
		// applied, read from local config only (no remote contacted): the gate decides from
		// what git WILL push to, not from the configured string (#884).
		PushURLs: func() (string, error) { return runGit(dir, "remote", "get-url", "--push", "--all", "origin") },
		Stderr:   os.Stderr,
	})
}

// gitConfigZ is every setting git sees in dir, NUL-separated.
func gitConfigZ(dir string) (string, error) { return runGit(dir, "config", "--list", "-z") }

// forEachRef lists the refs under the patterns, one line each, as format spells them.
func forEachRef(dir, format string, patterns ...string) (string, error) {
	return runGit(dir, append([]string{"for-each-ref", "--format=" + format}, patterns...)...)
}

// worktreeList is `git worktree list --porcelain`.
func worktreeList(dir string) (string, error) { return runGit(dir, "worktree", "list", "--porcelain") }

// revList is `git rev-list`, with the revisions on stdin when stdin is not empty.
func revList(dir, stdin string, args ...string) (string, error) {
	out, _, err := runGitStdin(dir, stdin, append([]string{"rev-list"}, args...)...)
	return out, err
}

// runGitStreams is runGit with the STDERR text handed back on success too. Some git verbs
// report the work they did on stderr rather than stdout — `git worktree prune --verbose` is
// one of them — so a caller that reads only stdout sees an empty report and counts zero no
// matter how much was pruned. Callers that need to COUNT what git did use this; everything
// else keeps the simpler runGit. Same single-seam argv discipline: the argv is still an
// explicit slice of literal verbs and validated values.
func runGitStreams(dir string, args ...string) (stdout, stderr string, err error) {
	return runGitCall(deskkit.ToolCall{Args: args, Dir: dir})
}

// runGitStdin is runGitStreams for a command that takes its revisions or its ref updates on
// stdin: thousands of them do not fit an argv.
func runGitStdin(dir, stdin string, args ...string) (stdout, stderr string, err error) {
	return runGitCall(deskkit.ToolCall{Args: args, Dir: dir, Stdin: stdin})
}

// runGitCall is the same with the environment or the command constructor of c.
func runGitCall(c deskkit.ToolCall) (stdout, stderr string, err error) {
	c.Name = "git"
	if c.Start == nil {
		c.Start = execCommand
	}
	// The capture and the exit-status recovery are the shared runner's (deskkit/runtool.go).
	// The recording seam stays LOCAL — ToolCall.Start is execCommand — so the "no --force in
	// any git argv" assertion still runs against the real constructed argv.
	r := deskkit.Run(c)
	if r.Failed() {
		// The message reads `git <argv> failed — git said: <stderr>`, every stderr line joined
		// onto one line (deskkit ToolRun.Said): git prints progress such as `Preparing worktree`
		// ahead of the `fatal:` line that names the cause (#6115). The whole diagnosis also
		// RIDES on the error rather than only being rendered into it: git's exit status, its stderr in full, and the argv as executed, which is
		// what DESK_TRACE prints. Before this, a deskwt failure gave a trace nothing to show.
		//
		// The verdict is deliberately ExitUnverifiable, not ExitRefused. git's own exit
		// codes are not deskkit's: a 128 means "git could not do this", never "a desk
		// control said no". Every caller that turns a git failure into a REFUSAL does so on
		// its own reading of the repository state, above this line — see cmdAdd's branch
		// guard — and that reading is untouched here.
		return r.Stdout, r.Stderr, r.Fail(deskkit.ExitUnverifiable, "git %s", deskkit.RedactRemoteArgv(c.Args))
	}
	return r.Stdout, r.Stderr, nil
}
