// deskwt creates, adopts, wires and removes the linked worktrees that sessions work in, and removes one only when nothing
// in it can be lost.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/gitkeep"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

const tool = "deskwt"

var perfVerbs = []string{"add", "remove", "review-exited", "prune", "maintain", "role-init", "role-clean", "stranded", "--version", "--help"}

func main() {
	forge.MintRoleTokens()
	selected := perfrec.ResolveContext(perfrec.ContextInput{})
	os.Exit(kit.PerfRunMeasured(tool, perfVerbs, os.Args[1:], func(args []string, session *perfrec.Session) (int, perfrec.Context) {
		code := cli.Run(func() *cobra.Command { return command(args) }, args, cli.Options{GoFlagCompat: true,
			IO: cli.IO{In: os.Stdin, Out: os.Stdout, Err: os.Stderr},
			Performance: func(c perfrec.Context) {
				if selected = c; session != nil {
					session.SelectContext(c)
				}
			},
			ExitCode: func(err error) int {
				kit.ReportError(os.Stderr, err)
				return kit.ExitCodeOf(err)
			},
		})
		return code, selected
	}))
}

// act is one run of a verb, and the audit row it leaves.
type act struct {
	row  kit.Entry
	args []string
	*cli.Values
}

func (a *act) noop(detail string) { a.row.Result, a.row.Detail = kit.ResultNoop, detail }

type verb struct {
	use, short, long string
	args             cobra.PositionalArgs
	run              func(*act) error
	flags            []cli.Binding
}

func flag(kind cli.Kind, name string, value any, usage string) cli.Binding {
	return cli.Binding{Key: name, Flag: name, Kind: kind, Default: value, Usage: usage}
}

func text(name, usage string) cli.Binding { return flag(cli.String, name, "", usage) }

func on(name, usage string) cli.Binding { return flag(cli.Bool, name, false, usage) }

func roleFlags() []cli.Binding {
	return []cli.Binding{
		text("role", "desk role to provision a worktree for (token role or loop name; may also be given positionally)"),
		text("session", "session id (default $DESK_SESSION, then $CLAUDE_SESSION_ID)"),
		text("repo-root", "checkout of the repo to provision from (default: the working directory)"),
		on("no-fetch", "start from the local origin/main as-is instead of fetching it fresh first"),
	}
}

func verbs() []verb {
	return []verb{
		{"add <name>", "create a sanctioned worktree on a new tracking branch (or --detach)", addLong, cobra.ExactArgs(1), (*act).add, []cli.Binding{
			text("branch", "new branch name for the worktree (default: the worktree name)"),
			on("detach", "check the base out as a DETACHED HEAD — no branch created or touched (the verifier shape)"),
			flag(cli.String, "base", "origin/main", "start-point ref for the new worktree"),
			text("upstream", "with a full commit --base: the fully qualified remote branch to track; its tip must match the commit"),
			text("role", "stamp this desk role's App commit identity (token role or loop name) into the new "+
				"worktree's own config; omitted, the new worktree's user.name/user.email are CLEARED so it can never inherit "+
				"the shared checkout's identity"),
			on("dry-run", "print the lifecycle-hook plan (HOOK after_create: ...) and touch nothing"),
			text("lock-session", "lock the new worktree for this live session id, in role-init's lock-reason format"),
			on("handoff-brief", "with --adopt-run: resume this session's earlier worker checkout for the brief delivered by this PR"),
			text("adopt-run", "with --upstream: adopt an existing home stamped with this run key when it is proven finished "+
				"(registered, unlocked, clean incl. untracked, on --branch at the pinned --base) instead of refusing it"),
			on("verify-parent", "with --detach: place the home in its own per-run parent "+
				"(<repo-root>/.claude/worktrees/verify-<key>/tracker-<name>) so ../<sibling> resolves to that run's snapshots"),
			flag(cli.StringArray, "sibling", []string(nil),
				"with --verify-parent: snapshot this sibling repository's merged main (refs/remotes/origin/main) read-only "+
					"into the per-run parent (`NAME`, repeatable)"),
		}},
		{"remove <path>", "remove a proven-safe worktree (there is no --force)", removeLong, cobra.ExactArgs(1), (*act).remove, []cli.Binding{
			on("dry-run", "print the lifecycle-hook plan (HOOK before_remove: ...) and touch nothing"),
			text("claim-repo", "owner/name of the repository a dispatched home's claim was taken in, for a home "+
				"that predates recorded claim namespaces; it must agree with any namespace the home records"),
		}},
		{"review-exited <checkout> <dispatch-ref>", "acknowledge reviewer exit and saved evidence for a confirmed review",
			reviewExitedLong, cobra.ExactArgs(2), (*act).reviewExited, nil},
		{"prune", "sweep stale worktrees, locks, branches and caches under the safety gates", pruneLong, cobra.NoArgs, (*act).prune, []cli.Binding{
			text("repo", "run against this repo root instead of the current directory"),
			text("interval", "if set (e.g. 30m), loop: sweep every interval instead of once"),
			on("reclaim-stale-locks", "unlock worktree locks PROVEN stale (locking session gone, or older than --lock-ttl) so the normal "+
				"prune rules can apply; default off"),
			flag(cli.String, "lock-ttl", "0", "with --reclaim-stale-locks or --reap-dead-sessions: also treat any lock older than this "+
				"(e.g. 24h) as stale; 0 disables the age test"),
			on("reap-dead-sessions", "remove a worktree no live session owns (dead-session lock, or no lock at all) when it is clean AND "+
				"fully pushed, deleting its stale local branch too; default off"),
			on("dry-run", "report what a sweep would remove and the before_remove hook plan; delete nothing (one-shot only)"),
			flag(cli.String, "singleton-ttl", sweepTTL.String(), "skip the sweep when one completed less than this ago (e.g. 10m); 0 disables "+
				"the recency check (the singleton lock is always taken)"),
			on("no-singleton", "disable the singleton's recency check (equivalent to --singleton-ttl 0); the lock is still taken, so a "+
				"live sweep still holds this one"),
			on("no-branches", "skip the local-branch GC (run the worktree arms only)"),
			on("branches-only", "run ONLY the local-branch GC (skip every worktree arm)"),
			on("no-maintenance", "skip the daily offline object-store maintenance pass"),
			on("no-cache", "skip the cell-cache pressure pass"),
			text("cells-root", "cells root the cache pressure pass sweeps for marked cell Go-cache roots (default: $CELLS_ROOT, then the "+
				"per-user data-directory default)"),
			text("min-idle", "hold any worktree git shows activity in more recently than this (e.g. 2h; default "+minIdle.String()+"); must be positive"),
		}},
		{"maintain", "plan or apply the safe index tasks for the common Git directory", maintainLong, cobra.NoArgs, (*act).maintain, []cli.Binding{
			text("repo", "repository or linked worktree"),
			on("apply", "apply safe index tasks; otherwise read-only plan"),
			flag(cli.Duration, "min-interval", 6*time.Hour, "minimum time between attempts (at least 1h)"),
			flag(cli.Duration, "timeout", 30*time.Second, "total work budget (1s to 5m)"),
		}},
		{"objects", "inventory or apply bounded offline object-store maintenance", objectsLong, cobra.NoArgs, (*act).objects, []cli.Binding{
			text("repo", "repository worktree to inspect (default current directory)"),
			on("apply", "perform bounded offline maintenance when due"),
			on("dry-run", "read-only inventory and task plan (the default)"),
			on("json", "emit the full report as JSON on stdout"),
			flag(cli.Duration, "min-interval", gitkeep.DefaultInterval, "minimum time between attempts for the common Git directory"),
			flag(cli.Duration, "timeout", gitkeep.DefaultTimeout, "total inventory and task time budget"),
		}},
		{"role-init [<role>]", "provision (or reuse) a desk role's own locked, wired worktree; prints its path last", roleLong,
			cobra.MaximumNArgs(1), (*act).roleInit, roleFlags()},
		{"role-clean [<role>]", "unlock and remove a desk role's worktree under remove's guards", roleLong,
			cobra.MaximumNArgs(1), (*act).roleClean, roleFlags()},
		{"wire-role <path>", "give an existing linked worktree a role App's identity, transport and helper; fail closed", wireRoleLong,
			cobra.ExactArgs(1), (*act).wireRole, []cli.Binding{
				text("role", "desk role whose App identity and transport the worktree gets (loop name or role key)")}},
		{"stranded", "report out-of-prefix worktrees with an ownerless lock, and the git commands that clear the clean, pushed ones (read only)",
			strandedLong, cobra.NoArgs, (*act).stranded, []cli.Binding{text("repo", "report on this repo instead of the current directory")}},
	}
}

func command(argv []string) *cobra.Command {
	root := cli.NewRoot(tool, "safe worktree lifecycle and coordinated offline Git maintenance")
	root.Long = rootLong
	root.Args = cobra.NoArgs
	global := cli.Declare(root, cli.Binding{Key: "trace", Flag: "trace", Kind: cli.Bool, Default: false, Persistent: true,
		Usage: "print the full cause chain and every child process (any position; DESK_TRACE=1 is the same switch)"})
	version := root.Flags().Bool("version", false, "print the version and exit")
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		if *version {
			sha, built := kit.Version()
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "deskwt sourceSHA=%s builtAt=%s releaseTag=%s\n", sha, built, kit.ReleaseTagOrDev())
			return err
		}
		cmd.SetOut(cmd.ErrOrStderr())
		_ = cmd.Help()
		return kit.Refused("deskwt: a verb is required")
	}
	var maintain *cobra.Command
	for _, v := range verbs() {
		c := &cobra.Command{Use: v.use, Short: v.short, Long: v.long, Args: v.args}
		set, name := cli.Declare(c, v.flags...), c.Name()
		parent := root
		switch name {
		case "maintain":
			maintain = c
		case "objects":
			parent, name = maintain, "maintain"
		}
		c.RunE = func(_ *cobra.Command, args []string) error {
			if parent != root && !nested(root, argv) {
				return &kit.DeskError{Code: cli.ExitUsage, Msg: "deskwt: `maintain objects` takes its flags after objects, never between the " +
					"two words\nRun 'deskwt --help' for usage."}
			}
			globals, err := global.Resolve(cli.Inputs{})
			if err != nil {
				return kit.Refused(err.Error())
			}
			values, err := set.Resolve(cli.Inputs{})
			if err != nil {
				return kit.Refused(err.Error())
			}
			kit.PerfCommand(perfVerbs, name)
			if globals.Source("trace") == cli.Flag {
				kit.SetTrace(globals.Bool("trace"))
			}
			return (&act{row: kit.Entry{Tool: tool, Verb: name}, args: args, Values: values}).start(v.run)
		}
		parent.AddCommand(c)
	}
	return root
}

func (a *act) start(run func(*act) error) error {
	kit.SetToolClass(kit.ClassForTool(false))
	kit.EchoEffectiveConfig(os.Stderr)
	if !kit.CheckVerbActivation(os.Stderr) {
		return kit.Unverifiable("deskwt activation could not be established", nil)
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	kit.WarnIfUnpinned(os.Stderr)
	a.row.Result, a.row.ArgsDigest = kit.ResultOK, kit.ArgsDigest(os.Args[1:])
	err := run(a)
	if err != nil {
		a.row.Result, a.row.Detail = kit.ResultForError(err), err.Error()
	}
	_ = kit.Log(a.row)
	return err
}

// nested says whether objects follows maintain with only the root's own flags between them.
func nested(root *cobra.Command, argv []string) bool {
	at := slices.Index(argv, "maintain")
	if at < 0 {
		return false
	}
	for rest := argv[at+1:]; len(rest) > 0; rest = rest[1:] {
		word := rest[0]
		if word == "objects" {
			return true
		}
		name := strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-")
		if name == word || name == "" || name[0] == '-' {
			return false
		}
		name, _, inline := strings.Cut(name, "=")
		f := root.PersistentFlags().Lookup(name)
		if f == nil {
			return false
		}
		if !inline && f.NoOptDefVal == "" && len(rest) > 1 {
			rest = rest[1:]
		}
	}
	return false
}
