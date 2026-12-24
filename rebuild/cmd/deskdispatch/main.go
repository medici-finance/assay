// Command deskdispatch prepares one item for an agent: it admits it, takes its claim, makes its worktree, stamps its model
// and prints the prompt. It never starts the agent.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const tool = "deskdispatch"

// The steps of a dispatch, as messages name them.
const (
	stepAdmission = "admission"
	stepClaim     = "claim-acquire"
	stepWorktree  = "worktree-create"
	stepRoster    = "roster-register"
	stepDecision  = "decision-gate"
	stepStamp     = "model-stamp"
	stepQueue     = "queue-label"
	stepPrompt    = "prompt-emit"
)

var steps = []string{stepClaim, stepWorktree, stepRoster, stepDecision, stepStamp, stepQueue, stepPrompt}

// The modes that a first argument selects instead of a dispatch.
const (
	modeStamp  = "--stamp-only"
	modeCheck  = "--check-verifier"
	modeAttest = "--attest-verifier"
	modeNpm    = "--stage-npm"
	modeSignal = "--signal-gate"
)

var modes = []string{modeStamp, modeCheck, modeAttest, modeNpm, modeSignal}

var verbs = slices.Concat(modes, []string{"--kits", "--version", "--help", "-h", "help", "-version"},
	[]string{"dispatch:worker", "dispatch:worker-objective", "dispatch:review", "dispatch:verifier"},
	[]string{"stamp-only:worker", "stamp-only:worker-objective", "stamp-only:review", "stamp-only:verifier"})

// options are what a command line asked for, and what is learned of the item before it is planned.
type options struct {
	mode                                    string
	dryRun, quiet                           bool
	item, tier, kit, model                  string
	repo, root, claimRoot, branch, worktree string
	brief, promptFile, observation          string
	pr, attestation, targetChange           int
	targetHead                              string
	gateHuman, rework, attest, crossRepo    bool
	snapshot, receipt, override             string
	shellProof, shellBundle                 string
	shellAsked                              bool
	npmPackage, npmCache                    string
	npmBuild                                bool

	performance  perfrec.Context
	workExplicit bool

	alias      string // the item's `<alias>:` prefix
	briefShown string // the brief as messages name it
	ref        string // the reference of this dispatch, once there is one
	homeBound  bool   // whether the review home carries that reference
	stamped    string // the result of a stamp, for the audit line
}

func (o *options) review() bool   { return is(o.kit, "review") }
func (o *options) verifier() bool { return is(o.kit, "verifier") }
func (o *options) worker() bool   { return is(o.kit, "worker") || is(o.kit, "worker-objective") }
func (o *options) resumes() bool  { return o.pr > 0 && !o.review() && !o.verifier() }
func (o *options) targeted() bool { return o.targetChange != 0 || o.targetHead != "" }

func is(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), b) }

func (o *options) say(format string, a ...any) {
	if !o.quiet {
		note(format, a...)
	}
}

func note(format string, a ...any) { fmt.Fprintf(os.Stderr, "deskdispatch: "+format+"\n", a...) }

func refuse(step, format string, a ...any) error { return kit.Refusedf("step "+step+": "+format, a...) }

func unsure(step string, err error, format string, a ...any) error {
	return kit.Unverifiablef(err, "step "+step+": "+format, a...)
}

func main() {
	os.Exit(kit.PerfRunMeasured(tool, verbs, os.Args[1:], func(args []string, m *perfrec.Session) (int, perfrec.Context) {
		selected := perfrec.ResolveContext(perfrec.ContextInput{})
		code := run(args, func(c perfrec.Context) {
			selected = c
			if m != nil {
				m.SelectContext(c)
			}
		})
		return code, selected
	}))
}

// splitMode takes the mode off a command line: it is the first argument after any --trace, or follows help there.
func splitMode(args []string) (string, []string) {
	i := 0
	for i < len(args) && (args[i] == "--trace" || args[i] == "-trace" || strings.HasPrefix(args[i], "--trace=") ||
		strings.HasPrefix(args[i], "-trace=")) {
		i++
	}
	if i < len(args) && args[i] == "help" {
		i++
	}
	if i < len(args) && slices.Contains(modes, args[i]) {
		return args[i], slices.Concat(args[:i], args[i+1:])
	}
	return "", args
}

func run(args []string, performance func(perfrec.Context)) int {
	mode, args := splitMode(args)
	evaluated := false
	sha, built := kit.Version()
	code := cli.Run(func() *cobra.Command { return command(mode, &evaluated) }, args, cli.Options{
		Performance: performance, IO: cli.IO{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}, GoFlagCompat: true,
		Version:         fmt.Sprintf("deskdispatch sourceSHA=%s builtAt=%s releaseTag=%s", sha, built, kit.ReleaseTagOrDev()),
		VersionTemplate: "{{.Version}}\n",
		ExitCode:        func(err error) int { kit.ReportError(os.Stderr, err); return kit.ExitCodeOf(err) },
	})
	if mode == modeSignal && code == 0 && !evaluated {
		fmt.Fprintln(os.Stderr, "deskdispatch --signal-gate: no gate evaluation ran, so this exit is not a verdict "+
			"(help and version exit nonzero in this mode)")
		return cli.ExitUsage
	}
	return code
}

func opt(name string, def any, usage string) cli.Binding {
	kind := cli.String
	switch def.(type) {
	case bool:
		kind = cli.Bool
	case int:
		kind = cli.Int
	}
	return cli.Binding{Key: name, Flag: name, Kind: kind, Default: def, Usage: usage}
}

const (
	homeUsage = "existing detached verifier worktree (required)"
	dryUsage  = "validate arguments without mutation"
)

// flags are what each mode accepts besides --trace.
var flags = map[string][]cli.Binding{
	modeCheck:  verifierFlags,
	modeAttest: verifierFlags,
	modeNpm: {
		opt("root", "", homeUsage), opt("brief", "", "source brief (default: the run's attested brief)"),
		opt("package", "", "home-relative directory holding package.json and package-lock.json (required)"),
		opt("cache", "", "npm cache filled before the run, an existing directory outside the home (required)"),
		opt("build", false, "also run the package's own build script, staging its dist directory"), opt("dry-run", false, dryUsage)},
	modeSignal: {
		opt("root", "", "repository root holding spec/workflow-patterns/ (required)"),
		opt("pattern", "", "pattern NAME, read from <root>/spec/workflow-patterns/<NAME>-v1.yaml (required)"),
		opt("class", "", "signal class id of the run (required)"),
		opt("trigger", "", "trigger that started the run: schedule|push (required)"),
		opt("ref", "", "ref the run was started on; read only for push (required)"),
		opt("node", "", "node about to run (required)"),
		opt("pattern-sha256", "", "expected sha256 of the pattern file, from outside any root the run can write"),
		opt("culprit-class", "", "culprit class from a bound classifier; only exactly mechanical selects mechanical-exit"),
		opt("liveness", "", "liveness state observed for this node: live|dead"),
		opt("liveness-source", "", "source the liveness result was observed for"),
		opt("json", false, "print the verdict record as JSON")},
	modeStamp: {
		opt("repo", "", "target owner/repo (required)"), opt("pr", 0, "already-open change number (required)"),
		opt("model", "", "exact model selected by the dispatcher (required)"),
		opt("tier", "", "selected execution tier (required)"), opt("kit", "worker", "original dispatch kit"),
		opt("attestation", 0, "worker pre-work attestation record (also read from the change)"),
		opt("dry-run", false, "read and report without mutation")},
	"": {
		opt("tier", "any", "execution tier the item demands: strong|any"),
		opt("kit", "worker", "prompt kit: "+strings.Join(kitNames, ", ")),
		opt("repo", "", "owner/name (default: --root's origin)"), opt("root", ".", "item's own repo root"),
		opt("claim-root", "", "checkout carrying consumer scripts (default: --root); claims land in --repo, except a "+
			"cross-repo verifier's, which land in this checkout's origin"),
		opt("model", "", "exact model selected by the dispatcher"),
		opt("branch", "", "fresh branch, or verified resume source branch"),
		opt("observation", "", "advisory review observation file (review kit only)"),
		opt("brief", "", "item specification path (for a brief key, the file must declare the same brief ID)"),
		opt("gate-human", false, "ensure the human decision issue exists"), opt("pr", 0, "already-open change to resume"),
		opt("prompt-file", "", "caller task path (never written); emit to a new .emitted.md sibling"),
		opt("quiet", false, "suppress per-step OK lines"), opt("dry-run", false, "print the plan and prompt; touch nothing"),
		opt("worktree", "", "operator-stated existing home, with --dry-run only"),
		opt("rework", false, "follow up a merged delivery on a new branch"),
		opt("attest-worker", false, "fresh worker: create, stamp, close and read back pre-work attestation"),
		opt("cross-repo", false, "brief homed in tracking repo; deliverable in --repo with Cross-repo-brief trailer"),
		opt("target-change", 0, "verifier kit only: unmerged change whose head the run is admitted at (with --target-head; "+
			"opted-in repos only)"),
		opt("target-head", "", "verifier kit only: exact 40-hex head of --target-change the reviewer App approved; a moved "+
			"head voids the run"),
		opt("context-snapshot", "", "statusgen context snapshot DIR; recheck --context-receipt before the claim"),
		opt("context-receipt", "", "context-handoff receipt the brief was authored against (with --context-snapshot)"),
		opt("openshell-proof", "", "supplemental OpenShell observation file for the enrolled worker brief (with "+
			"--openshell-bundle-sha256)"),
		opt("openshell-bundle-sha256", "", "operator-supplied bundle digest to compare with --openshell-proof"),
		opt(scan.OverrideFlag, "", scan.OverrideHelp), opt("kits", false, "list embedded prompt kits and exit")},
}

var verifierFlags = []cli.Binding{opt("root", "", homeUsage), opt("brief", "", "source brief (required for --check-verifier)"),
	opt("dry-run", false, dryUsage)}

const targetHelp = "Pre-merge verifier target (--target-change N --target-head SHA, verifier kit only): " +
	"the run executes an UNMERGED change head with the verifier's credential, so it is admitted only when " +
	"the run is in a credential-less, contained runner (NONE EXISTS YET, so every target is refused today: a " +
	"host-lane row runs as the desk's OS user with every same-user credential in reach), " +
	"the repository is opted in on the roster (ASSAY_VERIFIER_PREMERGE_REPOS, default off), the change is open at " +
	"EXACTLY that 40-hex head, the reviewer App's own verdict at that head is APPROVED with no reviewer-App " +
	"request for changes at it, its security lane posted Security-Review: pass at that head in a comment review of its own (one body grants one lane), the head branch is in " +
	"the base repository (never a fork), the author is a trusted role App or accountable human, and the change " +
	"author is none of the verifier, reviewer or dispatching desk Apps. " +
	"Fetch the change head into the checkout first; deskdispatch never fetches it. --attest-verifier and " +
	"--check-verifier re-read the change at every use: a moved head, a withdrawn approval, a closed change or an " +
	"opt-out refuses (exit 5) and an unreadable forge is could-not-check (exit 6). A pre-merge run never lands " +
	"Evidence and is never credited; the merged-main run stays owed. Cross-repository briefs are refused."

func command(mode string, evaluated *bool) *cobra.Command {
	use, short := "deskdispatch <item-key> [flags]", "per-item dispatch ceremony (engine seam: DISPATCH)"
	if mode != "" {
		use, short = "deskdispatch "+mode+" [flags]", "existing run admission: "+mode
	}
	root := cli.NewRoot(use, short)
	root.Long = short + "\n\nExecution retains domain custody, claims, worktree isolation and rollback.\n" +
		"Modes: --stamp-only, --check-verifier, --attest-verifier, --stage-npm, --signal-gate. Request each mode's --help.\n" +
		"Dispatch steps: " + strings.Join(steps, ", ") + ".\n" +
		"Operational reference: docs/desk-tools/deskdispatch.md"
	if mode == "" || mode == modeCheck || mode == modeAttest {
		root.Long += "\n\n" + targetHelp
	}
	root.Args = cobra.NoArgs
	if mode == "" {
		root.Args = cobra.MaximumNArgs(1)
		root.Long += "\nAfter an explicit reclaim of an unlaunched lease, run " +
			"deskclaim-ref release <item-key> --repo <owner/name> --token-file <file> in the session that reclaimed it. " +
			"Then repeat the original deskdispatch command with its normal flags. A competing holder stops the dispatch."
	}
	set := cli.Declare(root, append([]cli.Binding{opt("trace", false, "print scrubbed diagnostics for execution (any position)")},
		flags[mode]...)...)
	root.RunE = func(cmd *cobra.Command, args []string) error {
		v, err := set.Resolve(cli.Inputs{})
		if err != nil {
			return kit.Refused(err.Error())
		}
		if mode == "" && v.Bool("kits") {
			return listKits(cmd, args)
		}
		if mode == "" && len(args) == 0 {
			return kit.Refused("deskdispatch requires an <item-key>")
		}
		if mode == "" || mode == modeStamp {
			verb := strings.TrimPrefix(mode, "--") + ":" + strings.ToLower(strings.TrimSpace(v.String("kit")))
			if mode == "" {
				verb = "dispatch" + verb
			}
			if !slices.Contains(verbs, verb) {
				verb = "other"
			}
			kit.PerfCommand(verbs, verb)
		}
		if v.Source("trace") == cli.Flag {
			kit.SetTrace(v.Bool("trace"))
		}
		kit.SetToolClass(kit.ClassForTool(false))
		kit.EchoEffectiveConfig(os.Stderr)
		if !kit.CheckVerbActivation(os.Stderr) {
			return kit.Unverifiable("deskdispatch activation could not be established", nil)
		}
		if mode == modeSignal {
			for _, k := range []string{"root", "pattern", "class", "trigger", "ref", "node"} {
				if v.Source(k) != cli.Flag {
					return &kit.DeskError{Code: cli.ExitUsage, Msg: "deskdispatch --signal-gate requires --" + k}
				}
			}
			*evaluated = true
		}
		if err := kit.Guard(); err != nil {
			return err
		}
		kit.WarnIfUnpinned(os.Stderr)
		if mode == modeSignal {
			return signalMode(v)
		}
		o := &options{mode: mode, dryRun: v.Bool("dry-run"), workExplicit: cli.PerformanceInput(cmd).WorkPresent}
		o.performance, _ = cli.PerformanceContext(cmd)
		if mode != modeStamp {
			o.root, o.brief = v.String("root"), v.String("brief")
		}
		switch mode {
		case modeCheck, modeAttest:
			return verifierMode(o)
		case modeNpm:
			o.npmPackage, o.npmCache, o.npmBuild = v.String("package"), v.String("cache"), v.Bool("build")
			return npmMode(o)
		}
		o.repo, o.pr, o.model, o.tier, o.kit = v.String("repo"), v.Int("pr"), v.String("model"), v.String("tier"), v.String("kit")
		if mode == modeStamp {
			o.attestation = v.Int("attestation")
			return stampMode(o)
		}
		o.item, o.claimRoot, o.branch, o.worktree = args[0], v.String("claim-root"), v.String("branch"), v.String("worktree")
		o.promptFile, o.observation, o.quiet = v.String("prompt-file"), v.String("observation"), v.Bool("quiet")
		o.gateHuman, o.rework, o.attest = v.Bool("gate-human"), v.Bool("rework"), v.Bool("attest-worker")
		o.crossRepo, o.targetChange, o.targetHead = v.Bool("cross-repo"), v.Int("target-change"), v.String("target-head")
		o.snapshot, o.receipt = v.String("context-snapshot"), v.String("context-receipt")
		o.shellProof, o.shellBundle = v.String("openshell-proof"), v.String("openshell-bundle-sha256")
		o.shellAsked = v.Source("openshell-proof") == cli.Flag || v.Source("openshell-bundle-sha256") == cli.Flag
		o.override = v.String(scan.OverrideFlag)
		return dispatchMode(o)
	}
	return root
}

func listKits(cmd *cobra.Command, args []string) error {
	extra := len(args) > 0
	cmd.Flags().Visit(func(f *pflag.Flag) {
		extra = extra || f.Name != "kits" && f.Name != "trace" && !strings.HasPrefix(f.Name, "perf-")
	})
	if extra {
		return &kit.DeskError{Code: cli.ExitUsage, Msg: "--kits accepts no execution arguments"}
	}
	fmt.Fprintln(cmd.OutOrStdout(), strings.Join(kitNames, "\n"))
	return nil
}

// audit writes the one line that every run of a mode leaves.
func audit(o *options, err error) {
	e := kit.Entry{Tool: tool, Verb: "dispatch", Result: kit.ResultOK, Title: o.item,
		Detail: "dispatch prepared item=" + o.item + " tier=" + o.tier + " kit=" + o.kit}
	switch {
	case o.mode == modeStamp:
		e.Verb, e.Repo = "stamp-only", o.repo
		e.Detail = fmt.Sprintf("repo=%s pr=%d model=%s tier=%s kit=%s: %s", o.repo, o.pr, o.model, o.tier, o.kit, o.stamped)
		if o.pr > 0 {
			e.PR = &o.pr
		}
	case o.dryRun:
		e.Detail = "dry-run item=" + o.item
	case o.ref != "":
		e.Detail += " dispatch_ref=" + o.ref
	}
	if err != nil {
		e.Result, e.Detail = failure(err), firstLine(err.Error())
	}
	if err := kit.Log(e); err != nil {
		note("WARNING: could not write audit line: %v", err)
	}
}

func failure(err error) string {
	if kit.ExitCodeOf(err) == kit.ExitRefused {
		return kit.ResultRefused
	}
	return kit.ResultUnverifiable
}
