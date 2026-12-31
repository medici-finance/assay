package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/perfrec"
	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// dispatchCLI keeps parsing/configuration distinct from every domain authority.
// Tests replace the typed handoff, never the custody checks in the domain handlers.
type dispatchCLI struct {
	measurement *perfrec.Session
	performance func(perfrec.Context)
	inputs      cli.Inputs
	before      func() error
	handle      func(string, dispatchOpts, string) error
}

// modeArgs is compatibility normalization only: the existing leading selector is
// not a new verb (which would reserve an otherwise valid item key). All flags and
// positional counts are parsed by Cobra/pflag, once. No values are rewritten.
func modeArgs(args []string) (string, []string) {
	mode := ""
	i := 0
	for i < len(args) && (args[i] == "--trace" || args[i] == "-trace" || strings.HasPrefix(args[i], "--trace=") || strings.HasPrefix(args[i], "-trace=")) {
		i++
	}
	if i < len(args) {
		switch args[i] {
		case "--stamp-only", "--check-verifier", "--attest-verifier", "--run-checks", "--stage-npm", "--signal-gate":
			mode = args[i]
			out := append([]string{}, args[:i]...)
			return mode, append(out, args[i+1:]...)
		case "help":
			if i+1 < len(args) {
				switch args[i+1] {
				case "--stamp-only", "--check-verifier", "--attest-verifier", "--run-checks", "--stage-npm", "--signal-gate":
					mode = args[i+1]
					out := append([]string{}, args[:i+1]...)
					return mode, append(out, args[i+2:]...)
				}
			}
		}
	}
	return mode, append([]string(nil), args...)
}

func dispatchBindings(mode string) []cli.Binding {
	str := func(k, d, u string) cli.Binding {
		return cli.Binding{Key: k, Flag: k, Kind: cli.String, Default: d, Usage: u}
	}
	integer := func(k, u string) cli.Binding {
		return cli.Binding{Key: k, Flag: k, Kind: cli.Int, Default: 0, Usage: u}
	}
	boolean := func(k, u string) cli.Binding {
		return cli.Binding{Key: k, Flag: k, Kind: cli.Bool, Default: false, Usage: u}
	}
	common := []cli.Binding{boolean("trace", "print scrubbed diagnostics for execution (any position)")}
	switch mode {
	case "--check-verifier", "--attest-verifier":
		return append(common, str("root", "", "existing detached verifier worktree (required)"), str("brief", "", "source brief (required for --check-verifier)"), boolean("dry-run", "validate arguments without mutation"))
	case "--run-checks":
		return append(common, str("root", "", "existing detached verifier worktree (required)"), str("brief", "", "source brief (required)"),
			str("rows", "", "comma-separated ids of the checks to run (default: all)"), str("sandbox", "", "sandbox statusgen runs them in (default: statusgen's own)"),
			str("image", "", "container image by digest, for a sandbox that uses one"), str("answers", "", "file outside the worktree with your answers to the checks of class model"),
			str("delivering-commit", "", "commit that delivered the work; its first parent is the code without it (default: the latest on record)"),
			str("input-root", "", "the one folder that every ASSAY_INPUT_* of this call lies in"), str("timeout", "", "limit for one check, like 35m, over the check's own"), boolean("dry-run", "run the checks and print the questions of class model; record nothing"))
	case "--stage-npm":
		return append(common, str("root", "", "existing detached verifier worktree (required)"), str("brief", "", "source brief (default: the run's attested brief)"),
			str("package", "", "home-relative directory holding package.json and package-lock.json (required)"),
			str("cache", "", "npm cache filled before the run, an existing directory outside the home (required)"),
			boolean("build", "also run the package's own build script, staging its dist directory"), boolean("dry-run", "validate arguments without mutation"))
	case "--signal-gate":
		return append(common, str("root", "", "repository root holding spec/workflow-patterns/ (required)"),
			str("pattern", "", "pattern NAME, read from <root>/spec/workflow-patterns/<NAME>-v1.yaml (required)"),
			str("class", "", "signal class id of the run (required)"), str("trigger", "", "trigger that started the run: schedule|push (required)"),
			str("ref", "", "ref the run was started on; read only for push (required)"), str("node", "", "node about to run (required)"),
			str("pattern-sha256", "", "expected sha256 of the pattern file, from outside any root the run can write"),
			str("culprit-class", "", "culprit class from a bound classifier; only exactly mechanical selects mechanical-exit"),
			str("liveness", "", "liveness state observed for this node: live|dead"), str("liveness-source", "", "source the liveness result was observed for"),
			boolean("json", "print the verdict record as JSON"))
	case "--stamp-only":
		return append(common, str("repo", "", "target owner/repo (required)"), integer("pr", "already-open change number (required)"), str("model", "", "exact model selected by the dispatcher (required)"), str("tier", "", "selected execution tier (required)"), str("kit", "worker", "original dispatch kit"), integer("attestation", "worker pre-work attestation record (also read from the change)"), boolean("dry-run", "read and report without mutation"))
	default:
		return append(common,
			str("tier", "any", "execution tier the item demands: strong|any"), str("kit", "worker", "prompt kit: "+joinKits()),
			str("repo", "", "owner/name (default: --root's origin)"), str("root", ".", "item's own repo root"),
			str("claim-root", "", "checkout carrying consumer scripts (default: --root); claims land in --repo, except a cross-repo verifier's, which land in this checkout's origin"),
			str("model", "", "exact model selected by the dispatcher"), str("branch", "", "fresh branch, or verified resume source branch"),
			str("observation", "", "advisory review observation file (review kit only)"),
			str("brief", "", "item specification path (for a brief key, the file must declare the same brief ID)"), boolean("gate-human", "ensure the human decision issue exists"),
			integer("pr", "already-open change to resume"), str("prompt-file", "", "caller task path (never written); emit to a new .emitted.md sibling"),
			boolean("quiet", "suppress per-step OK lines"), boolean("dry-run", "print the plan and prompt; touch nothing"),
			str("worktree", "", "operator-stated existing home, with --dry-run only"), boolean("rework", "follow up a merged delivery on a new branch"),
			boolean("attest-worker", "fresh worker: create, stamp, close and read back pre-work attestation"),
			boolean("cross-repo", "brief homed in tracking repo; deliverable in --repo with Cross-repo-brief trailer"),
			integer("target-change", "verifier kit only: unmerged change whose head the run is admitted at (with --target-head; opted-in repos only)"),
			str("target-head", "", "verifier kit only: exact 40-hex head of --target-change the reviewer App approved; a moved head voids the run"),
			str("context-snapshot", "", "no longer used; refused when given"),
			str("context-receipt", "", "no longer used; refused when given"),
			str("openshell-proof", "", "supplemental OpenShell observation file for the enrolled worker brief (with --openshell-bundle-sha256)"),
			str("openshell-bundle-sha256", "", "operator-supplied bundle digest to compare with --openshell-proof"),
			str(deskkit.ScanOverrideFlag, "", deskkit.OutboundOverrideHelp), boolean("kits", "list embedded prompt kits and exit"))
	}
}

func newDispatchCLI(mode string, env dispatchCLI) *cobra.Command {
	use := "deskdispatch <item-key> [flags]"
	short := "per-item dispatch ceremony (engine seam: DISPATCH)"
	if mode != "" {
		use = "deskdispatch " + mode + " [flags]"
		short = "existing run admission: " + mode
	}
	root := cli.NewRoot(use, short)
	root.Long = short + "\n\nExecution retains domain custody, claims, worktree isolation and rollback.\n" +
		"Modes: --stamp-only, --check-verifier, --attest-verifier, --run-checks, --stage-npm, --signal-gate. Request each mode's --help.\n" +
		"Dispatch steps: " + strings.Join(dispatchSteps, ", ") + ".\n" +
		"Operational reference: docs/desk-tools/deskdispatch.md"
	if mode == "" || mode == "--check-verifier" || mode == "--attest-verifier" {
		root.Long += "\n\n" + verifierTargetHelp
	}
	set := cli.Declare(root, dispatchBindings(mode)...)
	if mode == "" {
		root.Long += "\nAfter an explicit reclaim of an unlaunched lease, run " +
			"deskclaim-ref release <item-key> --repo <owner/name> --token-file <file> in the session that reclaimed it. " +
			"Then repeat the original deskdispatch command with its normal flags. A competing holder stops the dispatch."
		root.Args = cobra.MaximumNArgs(1)
	} else {
		root.Args = cobra.NoArgs
	}
	root.RunE = func(cmd *cobra.Command, args []string) error {
		v, err := set.Resolve(env.inputs)
		if err != nil {
			return deskkit.Refused(err.Error())
		}
		if mode == "" && v.Bool("kits") {
			executionFlag := false
			cmd.Flags().Visit(func(f *pflag.Flag) {
				if f.Name != "kits" && f.Name != "trace" && !strings.HasPrefix(f.Name, "perf-") {
					executionFlag = true
				}
			})
			if len(args) != 0 || executionFlag {
				return &deskkit.DeskError{Code: cli.ExitUsage, Msg: "--kits accepts no execution arguments"}
			}
			for _, k := range kitNames() {
				fmt.Fprintln(cmd.OutOrStdout(), k)
			}
			return nil
		}
		if mode == "" && len(args) == 0 {
			return deskkit.Refused("deskdispatch requires an <item-key>")
		}
		// Kit-qualified attribution from the resolved binding; a no-op unless the
		// outer perf wrapper is armed. Raw kit or item text never reaches a record.
		switch mode {
		case "":
			deskkit.PerfCommand(perfVerbs, perfKitVerb("dispatch", v.String("kit")))
		case "--stamp-only":
			deskkit.PerfCommand(perfVerbs, perfKitVerb("stamp-only", v.String("kit")))
		}
		if v.Source("trace") == cli.Flag {
			deskkit.SetTrace(v.Bool("trace"))
		}
		if env.before != nil {
			if err := env.before(); err != nil {
				return err
			}
		}
		if mode == "--signal-gate" {
			// Every required flag must be given, even with an empty value; a missing one is a
			// usage error with no verdict, so only an admit can exit 0 (parseDispatchCLI makes help
			// and version exit nonzero in this mode).
			for _, k := range signalGateRequired {
				if v.Source(k) != cli.Flag {
					return &deskkit.DeskError{Code: cli.ExitUsage, Msg: "deskdispatch --signal-gate requires --" + k}
				}
			}
			o := dispatchOpts{root: v.String("root"), signal: signalGateOpts{
				pattern: v.String("pattern"), expectedSHA256: v.String("pattern-sha256"), json: v.Bool("json"), out: cmd.OutOrStdout(),
				run: deskkit.SignalRun{
					Class: v.String("class"), Node: v.String("node"), CulpritClass: v.String("culprit-class"),
					Origin:   deskkit.SignalOrigin{Trigger: v.String("trigger"), Ref: v.String("ref")},
					Liveness: deskkit.SignalLiveness{Source: v.String("liveness-source"), State: v.String("liveness")},
				},
			}}
			return env.handle(mode, o, "")
		}
		o := dispatchOpts{dryRun: v.Bool("dry-run")}
		o.performance, _ = cli.PerformanceContext(cmd)
		o.measurement = env.measurement
		o.performanceWorkExplicit = cli.PerformanceInput(cmd).WorkPresent
		if mode != "--stamp-only" {
			o.root = v.String("root")
			o.brief = v.String("brief")
		}
		override := ""
		switch mode {
		case "--check-verifier", "--attest-verifier":
		case "--run-checks":
			o.checks = checkRun{rows: v.String("rows"), sandbox: v.String("sandbox"), image: v.String("image"), answers: v.String("answers"),
				delivery: v.String("delivering-commit"), inputRoot: v.String("input-root"), timeout: v.String("timeout")}
		case "--stage-npm":
			o.npmPackage = v.String("package")
			o.npmCache = v.String("cache")
			o.npmBuild = v.Bool("build")
		case "--stamp-only":
			o.stampOnly = true
			o.repo = v.String("repo")
			o.pr = v.Int("pr")
			o.model = v.String("model")
			o.tier = v.String("tier")
			o.kit = v.String("kit")
			o.attestation = v.Int("attestation")
		default:
			o.observation = v.String("observation")
			o.item = args[0]
			o.tier = v.String("tier")
			o.kit = v.String("kit")
			o.repo = v.String("repo")
			o.claimRoot = v.String("claim-root")
			o.model = v.String("model")
			o.branch = v.String("branch")
			o.gateHuman = v.Bool("gate-human")
			o.pr = v.Int("pr")
			o.promptFile = v.String("prompt-file")
			o.quiet = v.Bool("quiet")
			o.worktree = v.String("worktree")
			o.rework = v.Bool("rework")
			o.attestWorker = v.Bool("attest-worker")
			o.crossRepo = v.Bool("cross-repo")
			o.targetChange = v.Int("target-change")
			o.targetHead = v.String("target-head")
			o.contextSnapshot = v.String("context-snapshot")
			o.contextReceipt = v.String("context-receipt")
			o.openShellProof = v.String("openshell-proof")
			o.openShellBundle = v.String("openshell-bundle-sha256")
			o.openShellRequested = v.Source("openshell-proof") == cli.Flag || v.Source("openshell-bundle-sha256") == cli.Flag
			override = v.String(deskkit.ScanOverrideFlag)
		}
		return env.handle(mode, o, override)
	}
	return root
}

func executeMode(mode string, o dispatchOpts, override string) error {
	switch mode {
	case "--stamp-only":
		return executeStampOnly(o)
	case "--check-verifier", "--attest-verifier":
		return executeVerifier(mode, o)
	case "--run-checks":
		return executeRunChecks(o)
	case "--stage-npm":
		return executeStageNpm(o)
	case "--signal-gate":
		return executeSignalGate(o)
	default:
		return executeDispatch(o, override)
	}
}

// signalGateRequired are --signal-gate's required flags. --pattern-sha256 is not among them: its
// absence is a verdict (refuse, pattern-revision), not a usage error.
var signalGateRequired = []string{"root", "pattern", "class", "trigger", "ref", "node"}

// signalGateOpts is --signal-gate's input: the pattern it reads and the run it decides.
type signalGateOpts struct {
	pattern        string
	expectedSHA256 string
	run            deskkit.SignalRun
	json           bool
	out            io.Writer
}

// executeSignalGate decides one node of a signal-pattern run (deskkit.SignalGateNamed) and maps the
// verdict to the exit contract: ExitOK on admit, ExitRefused on refuse, ExitUnverifiable on hold.
// Exit 0 is the only proceed, and only an admit exits 0: help, -h, --help and --version evaluate
// nothing and exit nonzero in this mode (parseDispatchCLI).
func executeSignalGate(o dispatchOpts) error {
	v := deskkit.SignalGateNamed(o.root, o.signal.pattern, o.signal.expectedSHA256, o.signal.run)
	out := o.signal.out
	if out == nil {
		out = os.Stdout
	}
	var err error
	if o.signal.json {
		b, merr := json.Marshal(v)
		if merr != nil {
			return deskkit.Unverifiable("signal gate: cannot encode the verdict", merr)
		}
		_, err = fmt.Fprintln(out, string(b))
	} else {
		_, err = fmt.Fprintf(out, "signal-gate: %s reason=%s pattern=%s version=%d digest=%s class=%s trigger=%s ref=%s node=%s exit=%s\n",
			v.Verdict, v.Reason, v.Pattern, v.Version, v.Digest, v.Class, v.Origin.Trigger, v.Origin.Ref, v.Node, v.Exit)
	}
	if err != nil {
		// A caller that cannot read the record holds, even on an admit.
		return deskkit.Unverifiable("signal gate: cannot write the verdict record", err)
	}
	return v.Err()
}

func cliVersion() string {
	sha, built := deskkit.Version()
	return fmt.Sprintf("deskdispatch sourceSHA=%s builtAt=%s releaseTag=%s", sha, built, deskkit.ReleaseTagOrDev())
}

func parseDispatchCLI(args []string, env dispatchCLI, streams cli.IO) int {
	mode, args := modeArgs(args)
	evaluated := false
	if mode == "--signal-gate" && env.handle != nil {
		handle := env.handle
		env.handle = func(m string, o dispatchOpts, override string) error {
			evaluated = true
			return handle(m, o, override)
		}
	}
	code := cli.Run(func() *cobra.Command { return newDispatchCLI(mode, env) }, args, cli.Options{
		Performance: env.performance, IO: streams, Version: cliVersion(), VersionTemplate: "{{.Version}}\n", GoFlagCompat: true,
		ExitCode: func(err error) int { deskkit.ReportError(streams.Err, err); return deskkit.ExitCodeOf(err) },
	})
	// In --signal-gate mode exit 0 means admit and nothing else. A run that exits 0 without
	// evaluating the gate (help, -h, --help, --version, or any other shared-layer path that
	// returns before the mode runs) is a usage error with no verdict record. Other modes keep
	// the shared layer's exit 0 for help and version.
	if mode == "--signal-gate" && code == 0 && !evaluated {
		if streams.Err != nil {
			_, _ = fmt.Fprintln(streams.Err, "deskdispatch --signal-gate: no gate evaluation ran, so this exit is not a verdict (help and version exit nonzero in this mode)")
		}
		return cli.ExitUsage
	}
	return code
}

// Compatibility entrypoints used by existing direct-domain regression tests. They
// all enter the same Cobra tree; none retains a Go FlagSet or a second parser.
func cmdDispatch(args []string) error {
	var result error
	env := dispatchCLI{handle: func(mode string, o dispatchOpts, override string) error {
		result = executeMode(mode, o, override)
		return result
	}}
	code := parseDispatchCLI(args, env, cli.IO{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
	if result != nil {
		return result
	}
	if code != 0 {
		return &deskkit.DeskError{Code: code, Msg: "deskdispatch: invalid command line"}
	}
	return nil
}
func cmdStampOnly(args []string) error { return cmdDispatch(append([]string{"--stamp-only"}, args...)) }
func cmdVerifierAttestation(mode string, args []string) error {
	return cmdDispatch(append([]string{mode}, args...))
}

func dispatchHelp() string {
	var b bytes.Buffer
	parseDispatchCLI([]string{"--help"}, dispatchCLI{}, cli.IO{Out: &b, Err: &b})
	return b.String()
}
