package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/perfrec"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
)

// The command tree (desktools-v2/16). Cobra owns argv: flag spelling, help, version and parse
// errors. Viper (through internal/cli Declare/Resolve) owns the resolution of every declared
// setting from its allowed sources. Neither owns an ADMISSION decision: every refusal that grants
// or withholds authority — a kind the cell is not provisioned for, the Opus rule, a policy that
// forbids --set, a harness outside the closed set, a container cell's host-only flags — stays in
// the domain code the handlers call (desk.go, up.go, down.go, cell.go, policy*.go), which runs
// the same checks whoever built the typed options. A parser that selects the wrong option can
// therefore be refused below it, and TestCLIAdmissionBoundary (cli_contract_test.go) proves that
// with the adapter bypassed.
//
// Handlers still end by panicking an exitCode (die / exitWith), recovered once in runTree, so the
// deferred lock and lease cleanup under them keeps running exactly as before.

//go:embed help/concepts.txt
var helpConcepts string

// versionLine is what --version and `version` print.
func versionLine() string { return versionString(cellctlVersion, readBuildInfo) }

// hookVerb reports whether args (after a leading --cells-root selector) are a runtime
// model-policy hook line, whose every non-zero exit must be the BLOCKING status. Every line a
// launch installs is `model-policy hook ...` (policy_enforce.go); a `model-policy` line without
// `hook` is no hook a harness runs, and its handler still exits 2 on its own (decision entry 7
// names the hook line).
func hookVerb(args []string) bool {
	a := commandArgs(args)
	return len(a) > 1 && a[0] == "model-policy" && a[1] == "hook"
}

// flaglessVerb reports the verbs whose words the legacy parser read by position only (a cell,
// then for check a CLAUDE_CONFIG_DIR, every further word ignored), so a flag-shaped word after
// the cell is one of their words, as it was, never a flag refused by the parser.
func flaglessVerb(w string) bool { return w == "check" || w == "deskd" }

// helpAmong reports a help flag among words before the first `--`.
func helpAmong(words []string) bool {
	for _, w := range words {
		if w == "--" {
			return false
		}
		if w == "-h" || w == "--help" {
			return true
		}
	}
	return false
}

// dropTerminator removes the first bare `--` (decision entry 4: accepted by every non-raw verb).
func dropTerminator(words []string) []string {
	for i, w := range words {
		if w == "--" {
			return append(append([]string{}, words[:i]...), words[i+1:]...)
		}
	}
	return words
}

// legacyWords rebuilds the words a verb that compared exact words read (cadence, cache, comms:
// `--confirm-stopped` only as the one word after the action or role), from the line as given:
// the parser accepts a repeated boolean and intersperses it, which those comparisons never
// did. `--flag=V` with a true V as the last word is the flag's word (decision entry 4); in any
// other place, or with any other V, it stays a word the comparison refuses in its own words.
// The first bare `--` is dropped (entry 4) unless a literal flag word follows it, which then
// stays an argument, as it was, and never confirms anything.
func legacyWords(words []string, flag string) []string {
	out, rest := append([]string{}, words...), []string(nil)
	for i, w := range out {
		if w == "--" {
			out, rest = out[:i:i], append([]string{}, out[i+1:]...)
			break
		}
	}
	if n := len(out); n > 0 {
		if v, ok := strings.CutPrefix(out[n-1], flag+"="); ok {
			if b, err := strconv.ParseBool(v); err == nil && b {
				out[n-1] = flag
			}
		}
	}
	if rest != nil && valueIn(flag, rest) {
		out = append(out, "--")
	}
	return append(out, rest...)
}

// verbWords are the words after the verb as given (the selector already off): what the verbs
// that compare exact words read, in place of the parser's positionals.
var verbWords []string
var maintenanceCommand string

// rawVerb reports the internal entrypoints whose arguments are an opaque argv, never flags.
func rawVerb(args []string) bool {
	a := commandArgs(args)
	if len(a) == 0 {
		return false
	}
	switch a[0] {
	case "model-policy", "cache-run", "container-run", "defaults", "hotfix", "comms-reader", "scrubbed-run":
		return true
	}
	return false
}

// endRun is the one reset every in-process entry runs on exit: it releases the admissions the run
// took, then clears the verb and the verb words, so a later loadCell outside any run (a test, a
// helper) starts from the state a fresh process has and cannot take a cell's admission lock or
// leave .reset.lock behind (#6217). The release comes first because it reads the verb.
func endRun() {
	releaseMaintenanceAdmissions()
	maintenanceCommand = ""
	verbWords = nil
}

// runTree executes one invocation against a fresh tree and returns its exit code. It is the
// only place that turns the exit panic into a code.
func runTree(args []string) int { return runTreeSelected(args, nil) }

func runTreeSelected(args []string, sink func(perfrec.Context)) (code int) {
	maintenanceCommand = ""
	defer endRun()
	rawSelector, rawSelected, verbWords, cellsRootSelected = "", false, nil, ""
	hook := hookVerb(args)
	defer func() {
		if r := recover(); r != nil {
			ec, ok := r.(exitCode)
			if !ok {
				panic(r)
			}
			code = ec.code
		}
		// Fail closed. A parse failure of the hook's own argv exits with the usage code (3),
		// which Claude Code treats as a NON-blocking hook error and lets the action through.
		// Whatever stopped the hook, a non-zero result is the blocking status.
		if code != 0 && hook {
			code = hookBlockExit
		}
	}()
	// The legacy parser refused a relative selector first, on every line (help and version
	// included), after the roster echo. As on current main, deskd defers all roster reads
	// until it enters the cell's custody, so its selector refusal skips that echo.
	if len(args) >= 2 && args[0] == "--cells-root" && !filepath.IsAbs(args[1]) {
		if rest := commandArgs(args); len(rest) == 0 || rest[0] != "deskd" {
			echoRoster()
		}
		die("--cells-root requires an absolute registry path and a command")
	}
	// Preparation preserves its former argparse usage exit. Other cellctl verbs
	// retain their existing usage code.
	usageExit := 3
	if i := verbIndex(args); i < len(args) && args[i] == "compat-prepare" {
		usageExit = 2
	}
	// The pre-migration command-line shape, checked before anything parses or echoes.
	if err := legacyShape(buildRoot(), args); err != nil {
		fmt.Fprintf(os.Stderr, "cellctl: %v\nRun 'cellctl --help' for usage.\n", err)
		return usageExit
	}
	i := verbIndex(args)
	if i < len(args) {
		switch args[i] {
		case "", "-h", "--help":
			// An empty word, -h or --help where the verb goes printed the usage, exit 0, whatever
			// followed, before the migration; Cobra would skip an empty word and run the next one
			// as the verb, and would parse the words after a help flag.
			args = append(append([]string{}, args[:i]...), "--help")
		}
	}
	flagless := i < len(args) && flaglessVerb(args[i])
	if flagless && helpAmong(args[i+1:]) {
		// A flag-less verb parses no flags; its help (decision entry 5) is the help verb's.
		args, flagless = append(append([]string{}, args[:i]...), "help", args[i]), false
	}
	if i+2 == len(args) && (args[i] == "defaults" || args[i] == "hotfix") && (args[i+1] == "-h" || args[i+1] == "--help") {
		// defaults reads its words by exact comparison, so the tree parses no flags for it and
		// Cobra never sees its help flag. Its sole help word is the help verb's, which reads no
		// roster (decision entries 1 and 9); any other line keeps the verb's own comparison.
		args = append(append([]string{}, args[:i]...), "help", args[i])
	}
	if i < len(args) {
		verbWords = append([]string{}, args[i+1:]...)
		args = wholeLineScans(args, i)
	}
	raw := rawVerb(args) || flagless
	if raw && args[0] == "--cells-root" {
		// The selector is taken off here, where only its leading position counts: past the verb,
		// Cobra hands a flag-less command its words with the verb name removed, so a selector
		// before the verb and the same words after it would otherwise look alike to the verb.
		rawSelector, rawSelected = args[1], true
		args = args[2:]
	}
	return cli.Run(buildRoot, args, cli.Options{
		Performance:     sink,
		IO:              cli.IO{In: os.Stdin, Out: os.Stdout, Err: os.Stderr},
		Version:         versionLine(),
		VersionTemplate: "{{.Version}}\n",
		UsageExit:       usageExit,
		// Single-dash long flags are the Go flag package's spelling, which only scratch read.
		GoFlagCompat: scratchLine(args),
	})
}

// rawSelector is the leading `--cells-root <value>` runTree took off a raw entrypoint's line.
var (
	rawSelector string
	rawSelected bool
)

// selectCellsRoot applies the --cells-root selector. As for the legacy parser it is accepted only
// as the first word (legacyShape refuses it anywhere else), with the same absolute-path refusal.
func selectCellsRoot(path string) {
	if !filepath.IsAbs(path) {
		die("--cells-root requires an absolute registry path and a command")
	}
	if err := os.Setenv("CELLS_ROOT", path); err != nil {
		die("cannot select cell registry: %v", err)
	}
	cellsRootSelected = path
}

// selectorSpan is how many leading tokens of args spell the --cells-root selector: 2 for the
// separated form (--cells-root <abs>), 1 for the = form, 0 when args do not start with one. Only
// the separated form is accepted (legacyShape refuses the others); the hook's fail-closed exit and
// its deadline still recognize every spelling, so no refused spelling can make the hook non-blocking.
func selectorSpan(args []string) int {
	if len(args) == 0 {
		return 0
	}
	for _, name := range []string{"--cells-root", "-cells-root"} {
		if args[0] == name {
			return 2
		}
		if strings.HasPrefix(args[0], name+"=") {
			return 1
		}
	}
	return 0
}

// rawArgs applies the leading --cells-root selector runTree took off a flag-less command's line
// (Cobra parses no flags for it) and returns the command's own argv untouched: a selector spelled
// after the verb is one of the verb's words, as it was for the legacy parser.
func rawArgs(args []string) []string {
	if rawSelected {
		selectCellsRoot(rawSelector)
	}
	return args
}

const noEcho = "cellctl/no-roster-echo"

// leadingArgsKey annotates a verb with the number of fixed positionals it reads before any flag.
const leadingArgsKey = "cellctl/leading-args"

// bStr, bBool and friends keep the declarations below to one line each.
func bStr(key, usage string, env ...string) cli.Binding {
	return cli.Binding{Key: key, Kind: cli.String, Flag: key, Usage: usage, Env: env}
}
func bBool(key, usage string) cli.Binding {
	return cli.Binding{Key: key, Kind: cli.Bool, Flag: key, Usage: usage}
}
func bDef(key, usage, def string) cli.Binding {
	return cli.Binding{Key: key, Kind: cli.String, Flag: key, Usage: usage, Default: def}
}

// procEnv looks a variable up in the process environment; an empty value is unset, which is how
// every legacy reader (c.Env.Get, os.Getenv) already treated it.
func procEnv(k string) (string, bool) {
	v := os.Getenv(k)
	return v, v != ""
}

// resolve reads the command's declared settings. env is the layer the Env source reads: the
// loaded cell's environment (process env with cell.env overlaid) when there is a cell, else the
// process environment.
func resolve(set *cli.Set, c *Cell) *cli.Values {
	look := procEnv
	if c != nil {
		look = func(k string) (string, bool) { v := c.Env.Get(k); return v, v != "" }
	}
	v, err := set.Resolve(cli.Inputs{LookupEnv: look})
	if err != nil {
		die("%v", err)
	}
	return v
}

// flagOnly is the value a setting took from the command line, "" otherwise: the form `up`
// threads onto each role window, where the cell.env pin is re-read by that window's own desk.
func flagOnly(v *cli.Values, key string) string {
	if v.Source(key) == cli.Flag {
		return v.String(key)
	}
	return ""
}

// needValue preserves the legacy refusal of a flag given an EMPTY value.
func needValue(v *cli.Values, key, msg string) {
	if v.Source(key) == cli.Flag && v.String(key) == "" {
		die("%s", msg)
	}
}

// wholeLineScans keeps two readings the legacy parser made by scanning a verb's whole line ahead
// of its flag loop, which a flag parser cannot make on its own:
//   - new: -h or --help anywhere on the line printed new's usage, exit 0, nothing written, also
//     as another flag's value or after a bare `--`;
//   - a value flag standing last with no value: new took it as empty, and desk, up and show
//     skipped a later --kind unread or refused the only one in kindScan's words. The parser
//     would refuse it as a missing argument, so it is given `=` and an empty value, which the
//     verb then reads as the old loop did.
func wholeLineScans(args []string, i int) []string {
	verb, words := args[i], args[i+1:]
	switch verb {
	case "new":
		for _, w := range words {
			if w == "-h" || w == "--help" {
				return append(append([]string{}, args[:i+1]...), "--help")
			}
		}
	case "desk", "up", "show":
	default:
		return args
	}
	cmd, _, err := buildRoot().Find([]string{verb})
	if err != nil {
		return args
	}
	j := trailingValueFlag(cmd, words)
	if j < 0 || (verb != "new" && words[j] != "--kind") {
		return args
	}
	out := append([]string{}, args...)
	out[i+1+j] += "="
	return out
}

// trailingValueFlag is the index of a value flag of cmd that stands last among words with no
// value after it, or -1. The words are walked as the parser walks them: a value flag takes the
// next word, whatever it is, and a bare `--` ends the flags.
func trailingValueFlag(cmd *cobra.Command, words []string) int {
	for i := 0; i < len(words); i++ {
		w := words[i]
		if w == "--" {
			return -1
		}
		if !strings.HasPrefix(w, "--") || strings.Contains(w, "=") {
			continue
		}
		f := cmd.Flags().Lookup(w[2:])
		if f == nil || f.NoOptDefVal != "" {
			continue
		}
		if i == len(words)-1 {
			return i
		}
		i++
	}
	return -1
}

// kindScan is the --kind override of desk, up and show, read as the legacy pre-scan read it:
// the first --kind among the verb's words ahead of a bare `--`, whatever word comes before it,
// so a --kind in another flag's value position is still the kind; refused with no value or an
// unknown one before anything loads (loadCell asserts the kind's own preconditions, so the override has to
// be in force by then). A later --kind is skipped unread. The parsed --kind is never read: the
// kind selects the launched window's confinement class, so no word on the line that names one
// goes unapplied or unvalidated.
//
// --kind=<k> (decision entry 4) is the same occurrence only where the parser reads it as a flag.
// The old pre-scan matched the separate word alone, so a --kind=<k> in another flag's value
// position was that flag's value: it does not kind the cell here either (flagWordAt).
//
// Neither spelling is read after a bare `--` that ends the flags. The old parser refused every
// such `--`, so no line it ran had a --kind there; decision entry 4 accepts the `--`, and a word
// after it is an operand, never a flag, so it never selects the kind.
func kindScan(cmd *cobra.Command, words []string) string {
	isFlag, end := flagWordAt(cmd, words)
	for i, w := range words {
		k, eq := strings.CutPrefix(w, "--kind=")
		switch {
		case i >= end:
			return ""
		case eq && isFlag[i]:
		case eq:
			continue
		case w == "--kind" && i+1 < len(words):
			k = words[i+1]
		case w == "--kind":
			k = ""
		default:
			continue
		}
		if k == "" {
			die("--kind needs a value (%s)", joinPipe(kindValues))
		}
		if !valueIn(k, kindValues) {
			die("--kind must be one of %s, got '%s'", joinPipe(kindValues), k)
		}
		return k
	}
	return ""
}

// flagWordAt marks the words the parser reads as flags, walking them as it does: a value flag
// (long, or a one-letter shorthand) takes the next word whatever it is, and a bare `--` ends the
// flags, so a word in a value position or after the `--` is never a flag. end is the index of
// that `--` (len(words) when there is none); a `--` taken as a flag's value ends nothing.
func flagWordAt(cmd *cobra.Command, words []string) (at []bool, end int) {
	at = make([]bool, len(words))
	for i := 0; i < len(words); i++ {
		w := words[i]
		if w == "--" {
			return at, i
		}
		if !strings.HasPrefix(w, "-") || w == "-" {
			continue
		}
		at[i] = true
		if strings.Contains(w, "=") {
			continue
		}
		var f *pflag.Flag
		if name, long := strings.CutPrefix(w, "--"); long {
			f = cmd.Flags().Lookup(name)
		} else if len(w) == 2 {
			f = cmd.Flags().ShorthandLookup(w[1:])
		}
		if f != nil && f.NoOptDefVal == "" {
			i++
		}
	}
	return at, len(words)
}

func cellArg(pos []string) string { return needCell(pos) }

// echoRoster is P3: the effective roster, once per run, before anything that acts. It is a
// pre-run hook rather than a line in main so help and --version stay pure.
var echoRoster = func() { echoEffectiveConfig() }

// declared records every binding of the tree being built, so a test can prove which sources the
// contract opens (no config-map source, no undeclared environment name). buildRoot resets it.
var declared []cli.Binding

func declare(cmd *cobra.Command, bs ...cli.Binding) *cli.Set {
	declared = append(declared, bs...)
	return cli.Declare(cmd, bs...)
}

// buildRoot builds one fresh tree. Nothing here reads the environment, a file or a cell.
func buildRoot() *cobra.Command {
	declared = nil
	root := cli.NewRoot("cellctl", "start, stop and scaffold an Assay CELL on one laptop")
	root.Long = "cellctl starts, stops and scaffolds an Assay CELL on one laptop (the laptop route).\n\n" +
		"Lifecycle commands take the cell as their first argument; compat-prepare takes --cell.\n\n" + helpConcepts
	root.Example = "  cellctl ls\n  cellctl new mycell --kind house --repo ~/src/repo --roots 'o/r=/abs/path'\n  cellctl up mycell\n  cellctl --cells-root /abs/registry show mycell"
	declare(root, cli.Binding{Key: "cells-root", Kind: cli.String, Flag: "cells-root", Persistent: true,
		Usage: "absolute path of the cell registry to use for this run (overrides CELLS_ROOT)"})
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		maintenanceCommand = cmd.Name()
		// A state-changing invocation (annotated cellop:state-changing) is refused off a
		// terminal and in a desk session before anything else runs (cellop_cli.go).
		gateStateChanging(cmd, args)
		if cmd.Annotations[noEcho] == "1" {
			return nil
		}
		// deskd echoes only after entering the selected cell's custody, in cmdDeskd.
		if cmd.Name() != "deskd" {
			echoRoster()
		}
		if f := cmd.Flag("cells-root"); f != nil && f.Changed {
			selectCellsRoot(f.Value.String())
		}
		return nil
	}
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if f := cmd.Flag("cells-root"); f != nil && f.Changed {
			die("--cells-root requires an absolute registry path and a command")
		}
		return cmd.Help()
	}
	root.AddCommand(
		versionCmd(), lsCmd(), newCmd(), setCmd(), showCmd(), checkCmd(), upgradeCmd(), deskdCmd(), deskCmd(), upCmd(), downCmd(), pauseCmd(), resumeCmd(), drainCmd(), cycleCmd(),
		smokeCmd(), statusCmd(), attachCmd(), compatPrepareCmd(), cadenceCmd(), scratchCmd(), cacheCmd(), gcCmd(), commsCmd(), resetCmd(), modelsCmd(),
		providersCmd(), defaultsCmd(), hotfixCmd(), modelPolicyCmd(), cacheRunCmd(), containerRunCmd(), commsReaderCmd(), scrubbedRunCmd(),
	)
	// The cellopfixture build adds the fixture verb and the stand-ins; the release build adds nothing.
	cellopFixtureCommands(root)
	return root
}

func commsReaderCmd() *cobra.Command {
	return &cobra.Command{Use: "comms-reader", Hidden: true, DisableFlagParsing: true, Annotations: map[string]string{noEcho: "1"}, RunE: func(cmd *cobra.Command, args []string) error { cmdCommsReader(args); return nil }}
}

func resetCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "reset <cell> [--hard]", Short: "stop and reset a cell; hard also refreshes configured repositories", Annotations: map[string]string{leadingArgsKey: "1"}, Args: cobra.ExactArgs(1)}
	set := declare(cmd, bBool("hard", "discard messages, all linked worktrees and local branches; refresh every CELL_ROOTS repository"))
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		v := resolve(set, nil)
		cmdReset(args[0], v.Bool("hard"))
		return nil
	}
	return cmd
}

func modelsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "models reset <cell> [--model-ttl <Nd|duration>]",
		Short: "lower a cell's aged default model pins to the mid tier",
		Long: "The explicit form of the boot-time cheap-default reset. Only a pin recorded as a resettable default\n" +
			"(`cellctl set ... --default`) that has aged past the TTL moves, and only down to the mid tier. --model-ttl\n" +
			"replaces the cell's CELL_MODEL_TTL_DAYS for this run, so it also recovers a cell whose line is malformed.",
		Annotations: map[string]string{leadingArgsKey: "2"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd, bStr("model-ttl", "TTL override for this run (Nd, e.g. 7d)"))
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 || args[0] != "reset" {
			die("models: usage: %s", modelsUsage)
		}
		cmdModels(cellArg(args[1:]), resolve(set, nil))
		return nil
	}
	return cmd
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:         "version",
		Short:       "print the release tag this copy ships at",
		Long:        "Print the release tag this copy ships at (\"dev-<commit>\" for a source checkout), the same contract\n`statusgen --version` uses, so a stale copy is detectable.",
		Annotations: map[string]string{noEcho: "1", leadingArgsKey: "0"},
		Args:        cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println(versionLine())
			return nil
		},
	}
}

func lsCmd() *cobra.Command {
	return &cobra.Command{
		Use:         "ls",
		Short:       "list the cells under the registry",
		Long:        "List the cells under CELLS_ROOT. No cells yet is a legitimate state: nothing is printed and the exit is 0.",
		Annotations: map[string]string{leadingArgsKey: "0"},
		Args:        cobra.ArbitraryArgs,
		RunE:        func(cmd *cobra.Command, args []string) error { cmdLs(); return nil },
	}
}

func checkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check <cell> [CLAUDE_CONFIG_DIR]",
		Short: "audit the preconditions of a cell",
		Long: "Preconditions per the cell's kind and forge (cell.env, roster, keys or token store, binaries, repo, roots,\n" +
			"plugin). A precondition for the OTHER kind/forge is reported n/a or MISS, never silently skipped. When\n" +
			"CELL_HARNESS=codex it also checks the codex harness block (binary, auth, multi_agent, resident rules,\n" +
			"skills discovery). It prints one \"model pin\" row per role naming that role's harness and its RESOLVED\n" +
			"model; a role with no per-harness pin and no tier match is a MISS here, before boot, not a startup failure.",
		Annotations:        map[string]string{leadingArgsKey: "1"},
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true, // flaglessVerb: words by position, as the legacy parser read them
		RunE: func(cmd *cobra.Command, args []string) error {
			words := dropTerminator(rawArgs(args))
			cell := cellArg(words)
			cfg := ""
			if len(words) > 1 {
				cfg = words[1]
			}
			cmdCheck(cell, cfg)
			return nil
		},
	}
}

func deskdCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "deskd <cell>",
		Short:              "stand the cell's persistent deskd",
		Long:               "Stand the cell's persistent deskd (attended: mints per-org read tokens).",
		Annotations:        map[string]string{leadingArgsKey: "1"},
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true, // flaglessVerb: the cell, every further word ignored, as before
		RunE: func(cmd *cobra.Command, args []string) error {
			words := dropTerminator(rawArgs(args))
			if len(words) == 2 && words[1] == "--setup" {
				cmdInboxSetup(cellArg(words))
				return nil
			}
			cmdDeskd(cellArg(words))
			return nil
		},
	}
}

func statusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status <cell>",
		Short: "report a cell's session state",
		Long: "Scrubbed cell: `running <session>`, `stopped` or `stale-lock <pid>`. House cell: one cadence line per role.\n" +
			"A read: exit 0 unless the cell fails to load.",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.ArbitraryArgs,
		RunE:        func(cmd *cobra.Command, args []string) error { cmdStatus(cellArg(args)); return nil },
	}
}

// launchBindings are the per-run choices `desk` and `up` share. Each may come from its flag or,
// where one is named, from the cell's environment (cell.env overlaid on the process environment);
// the flag wins.
func launchBindings() []cli.Binding {
	return []cli.Binding{
		bStr("model", "model for THIS run only, passed through verbatim to the harness", "DESK_MODEL_OVERRIDE"),
		bBool("set", "persist every override given into cell.env"),
		bStr("provider", "provider for this run (kimi|glm, or a name with CELL_PROVIDER_<NAME>_BASE_URL/_TOKEN_ENV in cell.env)"),
		bStr("harness", "harness for this run ("+joinPipe(harnessValues)+")"),
		bStr("kind", "cell kind for this run ("+joinPipe(kindValues)+")"),
		bStr("cockpit", "cockpit surface ("+joinPipe(cockpitValues)+")"),
		bStr("cadence", "role cadence: a duration, or off", "CELL_CADENCE"),
		bStr("tick-budget", "per-pass tick budget (a duration)", "CELL_TICK_BUDGET"),
	}
}

// launchNeeds are the legacy refusals of an empty flag value, in the legacy words.
func launchNeeds(v *cli.Values) {
	needValue(v, "cadence", "--cadence needs a duration or off")
	needValue(v, "tick-budget", "--tick-budget needs a duration")
	needValue(v, "model", "--model needs a value")
	needValue(v, "provider", "--provider needs a value (kimi|glm, or a name with CELL_PROVIDER_<NAME>_BASE_URL/_TOKEN_ENV in cell.env)")
	needValue(v, "harness", "--harness needs a value (claude|codex)")
	needValue(v, "cockpit", "--cockpit needs a value ("+joinPipe(cockpitValues)+")")
}

// deskInputsFrom lowers the resolved settings to the typed options the launch code takes.
func deskInputsFrom(v *cli.Values, cfgIn string) deskInputs {
	return deskInputs{
		CfgIn:       cfgIn,
		Model:       v.String("model"),
		Provider:    v.String("provider"),
		Harness:     v.String("harness"),
		Cockpit:     v.String("cockpit"),
		Cadence:     v.String("cadence"),
		TickBudget:  v.String("tick-budget"),
		CadenceFlag: flagOnly(v, "cadence"),
		BudgetFlag:  flagOnly(v, "tick-budget"),
		Persist:     v.Bool("set"),
	}
}

// lastBare is the legacy "last bare token is the config directory" rule.
func lastBare(pos []string) string {
	if len(pos) == 0 {
		return ""
	}
	return pos[len(pos)-1]
}

func deskCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "desk <cell> <role> [CLAUDE_CONFIG_DIR]",
		Short: "boot one role window",
		Long: "One role window: its own worktree, the real HOME, the cell's shims.\n\n" +
			"--model overrides the cell.env pin for THIS run only (it wins over DESK_MODEL_<role> and DESK_MODEL_DEFAULT);\n" +
			"DESK_MODEL_OVERRIDE is the equivalent environment form. The the-desk Opus refusal applies to an override\n" +
			"exactly as it does to a pin. --harness overrides CELL_HARNESS for this run only. --set persists every\n" +
			"override given (the model pin, CELL_HARNESS, CELL_PROVIDER, CELL_KIND, CELL_COCKPIT) through the same\n" +
			"one-backup path `cellctl set` uses; an override not given is never re-written. --kind, --cockpit and\n" +
			"--provider override cell.env's CELL_KIND, CELL_COCKPIT and CELL_PROVIDER for this run; a --kind the cell\n" +
			"is not provisioned for is refused naming the missing key.\n\n" +
			"When the role lease is busy the refusal names the lock, its holder and whether the holder is current.\n" +
			"--end-stale-lock-holder lets the launch send SIGTERM (never SIGKILL) to a holder proven to be this cell's\n" +
			"own cellctl for this role whose role child has exited, wait a bounded time, and re-check the lock. Any\n" +
			"other holder is reported and left alone.",
		Annotations: map[string]string{leadingArgsKey: "2"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd, append(launchBindings(),
		bBool("end-stale-lock-holder", "end a proven-stale holder of this role's lease (SIGTERM, bounded wait, re-check)"))...)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cellArg(args)
		if len(args) < 2 || args[1] == "" {
			fmt.Fprintln(os.Stderr, "cellctl: "+deskUsage)
			exitWith(1)
		}
		c := loadCellWithKind(args[0], kindScan(cmd, verbWords))
		// The role is validated before any flag, as the legacy parser ordered it. A retired
		// spelling is folded first (normalizeRole), so it boots the current role's window.
		args[1] = normalizeRole(args[1])
		if !valueIn(args[1], knownRoles) {
			die("unknown role '%s'", args[1])
		}
		v := resolve(set, c)
		launchNeeds(v)
		in := deskInputsFrom(v, lastBare(args[2:]))
		// Reuse the parser-selected invocation recorded by this cellctl process.
		in.Performance, _ = cli.PerformanceContext(cmd)
		in.EndStaleLockHolder = v.Bool("end-stale-lock-holder") // declared on `desk` only, never `up`
		cmdDesk(c, args[1], in)
		return nil
	}
	return cmd
}

func upCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "up <cell> [CLAUDE_CONFIG_DIR]",
		Short: "converge the cell: open a window for every role that is not already up",
		Long: "Converge the cell onto \"every targeted role is running\". Each role is classified first:\n" +
			"  up      its cadence lease is held by a live process: reported already-up, never relaunched, its window\n" +
			"          never touched;\n" +
			"  stale   a running checkpoint with no live holder (a crashed session): plain up never reconciles it, the\n" +
			"          role is reported failed naming the verb that clears its class (up --plan, then up --apply, for a\n" +
			"          dead record; cadence recover --confirm-stopped, then up --role, for any other whose lease is free);\n" +
			"  absent  launched, in the resolved COCKPIT: a tmux session \"<cell>-cell\" (an existing session gets only\n" +
			"          the missing windows), a labelled herdr tab per role, or an orca terminal per role.\n" +
			"A k8s cell has no leases: a role is up when this cell's own desk process for it runs, and absent otherwise.\n" +
			"A house cell opens no deskd window unless DESKD=1. --cockpit overrides cell.env CELL_COCKPIT for this run.\n" +
			"--role <name> (repeatable) limits the run to those roles; --no-the-desk and --with-the-desk stay as aliases.\n\n" +
			"Launches are serialized: role N+1 opens only after role N holds its lease and has passed the scratch\n" +
			"sweep (or has failed), on a k8s cell after its desk process has started; --lease-wait bounds that wait per role. The run ends with one row per targeted role\n" +
			"(up, already-up, reconciled+up, scheduled, failed with the first error line) and exits 0 when no row failed, else 1.\n\n" +
			"--plan writes ONE cell-op plan clearing every stale role among the targeted roles (--role limits them; else the\n" +
			"cell's ROLES) and stale comms state, and changes nothing else; --apply\n" +
			"<plan-id>, on a terminal only, shows it, takes the typed confirm, re-measures and runs it, then launches\n" +
			"the targeted roles. A role that came alive between plan and apply is refused as plan-stale, by name.\n" +
			"--json prints the cell-op-v1 document (one entry per role) and nothing else on stdout.\n\n" +
			"--model, --harness, --kind and --provider override the pin for EVERY role window this run opens (per run,\n" +
			"not persisted, the same precedence as `cellctl desk`). --set persists every override given, with one cell.env\n" +
			"backup first. --automate '<cron>' is an ORCA-only shape: one scheduled automation per role, fronted by an\n" +
			"exit-code precheck, instead of a live terminal. --dry-run (or DRY_RUN=1) prints each role's disposition,\n" +
			"the resolved cockpit and the per-role commands and launches nothing.\n\n" +
			"On a container or scrubbed cell up hands the single desk the same typed options; the host-cockpit flags\n" +
			"(--role, --plan, --apply, --json, --no-the-desk, --with-the-desk, --no-attach, --automate) are refused there.",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.ArbitraryArgs,
	}
	bs := append(launchBindings(),
		bBool("no-the-desk", "do not open the the-desk window"),
		bBool("with-the-desk", "open the the-desk window (the default; accepted for compatibility)"),
		bBool("no-attach", "do not attach to the session after opening it"),
		bStr("automate", "orca only: schedule one automation per role (a 5-field cron string or a preset)"),
		bBool("dry-run", "print each role's disposition, the cockpit and the per-role commands; change and launch nothing (as DRY_RUN=1)"),
		cli.Binding{Key: "role", Kind: cli.StringArray, Flag: "role", Usage: "converge only this role; repeatable"},
		bBool("plan", "write one plan that reconciles every stale targeted role (and stale comms state) and change nothing else"),
		bBool("json", "print the result as cell-op-v1 JSON, one entry per role, and nothing else on stdout"),
		bStr("apply", "apply a stored reconcile plan on this terminal, then launch the targeted roles"),
		cli.Binding{Key: "lease-wait", Kind: cli.Duration, Flag: "lease-wait", Default: upDefaultLeaseWait, Usage: "how long to wait for each launched role to take its lease and pass the scratch sweep, or on a k8s cell for its desk process to start"},
	)
	set := declare(cmd, bs...)
	markStateChangingFlag(cmd, "apply")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cell := cellArg(args)
		c := loadCellWithKind(cell, kindScan(cmd, verbWords))
		v := resolve(set, c)
		if v.Bool("dry-run") {
			c.Env.Put("DRY_RUN", "1")
		}
		launchNeeds(v)
		needValue(v, "automate", "--automate needs a trigger (a 5-field cron string or a preset)")
		if v.Bool("plan") && cmd.Flags().Changed("apply") {
			die("up: --plan and --apply are exclusive")
		}
		if c.kubeSelected() {
			c.kubeUp(cmd, v, lastBare(args[1:]))
			return nil
		}
		if v.Bool("plan") {
			upPlan(cmd, c, c.upTargets(v.Strings("role"), v.Bool("no-the-desk")))
			return nil
		}
		ctl := upControl{cmd: cmd, json: v.Bool("json")}
		if cmd.Flags().Changed("apply") {
			ctl.applyID = cmd.Flags().Lookup("apply").Value.String()
		}
		cmdUp(c, v, lastBare(args[1:]), ctl)
		return nil
	}
	return cmd
}

func downCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "down <cell> [role...]",
		Short: "tear a cell's session down, or stop only the named roles",
		Long: "Tear the session (and this cell's deskd) down. What `up` opened in a non-tmux cockpit is closed where that\n" +
			"cockpit offers a verb for it, and named for you to close by hand where it does not. A container or scrubbed\n" +
			"cell accepts no host cockpit or deskd flags.\n\n" +
			"With role arguments, down stops exactly the named roles (the per-role interim stop). Each must already be\n" +
			"paused or drained; a role that is not is refused role-busy and down never pauses it. For each it stops the\n" +
			"cadence, re-measures the idle signal, re-verifies the surface against its receipt and closes that one\n" +
			"window, tab or terminal, on this terminal's confirm. It never closes the session or a sibling's surface.\n\n" +
			"With --only-desks, down leaves what else is open beside the desks in Herdr or Orca, and the window it is\n" +
			"typed in.",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd,
		bBool("keep-deskd", "leave the cell's deskd running"),
		bBool("only-desks", "leave the other tabs and terminals that are open beside the desks (herdr, orca)"),
		bStr("cockpit", "cockpit surface ("+joinPipe(cockpitValues)+")"),
	)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cell := cellArg(args)
		host := cmd.Flags().Changed("keep-deskd") || cmd.Flags().Changed("cockpit") || cmd.Flags().Changed("only-desks")
		given := len(args) > 1 || host
		c := loadCell(cell)
		if c.kubeSelected() {
			if host {
				die("compatibility down refuses host cockpit/deskd flags")
			}
			c.kubeDown(cmd, args[1:])
			return nil
		}
		if len(args) > 1 && c.Kind != "container" && c.Kind != "scrubbed" {
			// down <cell> <role...>: the per-role interim stop, never the session.
			if host {
				die("down <cell> <role...> stops only the named roles; it takes no --keep-deskd, --only-desks or --cockpit")
			}
			cmdDownRoles(cmd, c, args[1:])
			return nil
		}
		cmdDown(cell, resolve(set, nil), args[1:], given)
		return nil
	}
	return cmd
}

func smokeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "smoke <cell>",
		Short: "one-shot readiness probe of a scrubbed cell",
		Long: "Scrubbed-cell only: a one-shot, tool-free, read-only readiness probe. The harness answers `READY` or the\n" +
			"verb exits 1 naming what it said instead. Never a Verify row on a live harness; DRY_RUN=1 prints the plan\n" +
			"and runs nothing.",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd,
		bStr("harness", "harness to probe (claude|codex)"),
		bStr("model", "model to probe with"),
	)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cell := cellArg(args)
		cmdSmoke(cell, resolve(set, nil), args[1:])
		return nil
	}
	return cmd
}

func showCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "show <cell>",
		Short: "print the effective per-run choices of a cell",
		Long: "A READ: one `[show] KEY=VALUE (flag|cell.env|default)` line per per-run choice (CELL_KIND, CELL_COCKPIT,\n" +
			"CELL_HARNESS, CELL_PROVIDER) and one `[show] model <role>=<m> (source)` line per role: the effective values,\n" +
			"with the flags given applied, so what an invocation would resolve to is greppable before booting it.\n" +
			"Launches and writes nothing.",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd,
		bStr("kind", "cell kind ("+joinPipe(kindValues)+")"),
		bStr("cockpit", "cockpit surface ("+joinPipe(cockpitValues)+")"),
		bStr("harness", "harness ("+joinPipe(harnessValues)+")"),
		bStr("provider", "provider"),
		bStr("model", "model"),
	)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cell := cellArg(args)
		c := loadCellWithKind(cell, kindScan(cmd, verbWords))
		cmdShow(c, resolve(set, nil), args[1:])
		return nil
	}
	return cmd
}

func setCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "set <cell> KEY=VALUE... | <cell> <role> --model <m> | <cell> [flags]",
		Short: "persist a change into a cell's cell.env",
		Long: "Persist a change into <cell>/cell.env in place: rewrite an existing KEY= line or append a new one, comment\n" +
			"lines and ordering otherwise untouched. One backup (cell.env.bak-<ts>) is written before the first edit; a\n" +
			"KEY that is not a known cell.env key is refused unless --force; each key's before/after value is printed;\n" +
			"the the-desk/Opus refusal applies to DESK_MODEL_the_desk.\n\n" +
			"Forms: KEY=VALUE pairs; role-sugar `<cell> <role> [--harness claude|codex] --model <m>`, which computes the\n" +
			"model-pin KEY from the ACTIVE harness (DESK_MODEL_<role> on claude, CODEX_MODEL_<role> on codex); and the\n" +
			"flag form `<cell> [--kind <k>] [--cockpit <c>] [--harness <h>] [--provider <p>]`, sugar for the matching\n" +
			"KEY=VALUE (CELL_KIND / CELL_COCKPIT / CELL_HARNESS / CELL_PROVIDER), validated by the same rules.",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd,
		bBool("force", "write a KEY that is not a known cell.env key"),
		bBool("default", "record the model pin(s) as a resettable default (the cheap-default reset may lower it once it ages past the TTL)"),
		bStr("harness", "harness ("+joinPipe(harnessValues)+")"),
		bStr("model", "model pin (needs a role)"),
		bStr("kind", "CELL_KIND ("+joinPipe(kindValues)+")"),
		bStr("cockpit", "CELL_COCKPIT ("+joinPipe(cockpitValues)+")"),
		bStr("provider", "CELL_PROVIDER"),
	)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cell := cellArg(args)
		cmdSet(cell, resolve(set, nil), args[1:])
		return nil
	}
	return cmd
}

func newCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "new <cell>",
		Short: "scaffold a cell",
		Long: "Scaffold a cell directory under the registry.\n\n" +
			"--kind k8s (default): a full cell with its own deskd, roster and App keys under home/ (--cells-yaml <file>\n" +
			"and the forge custody flags). --forge defaults to github. github: --orgs a,b --deskd-app-pem <pem>\n" +
			"[--deskd-app-id-var VAR] (the PEM is required on the github path only; VAR defaults to DESK_APP_ID).\n" +
			"gitlab: --group <group> [--gitlab-api-base URL] [--gitlab-token-store DIR], no App PEM and no --orgs.\n\n" +
			"--kind house: a LOCAL cell on the operator's laptop; the desks reuse the operator's config home by symlink,\n" +
			"no deskd is required, every role still boots in its own LOCKED worktree. --roots '<owner>/<repo>=<abs path>,...'\n" +
			"[--roles \"<role> ...\"] [--port N] [--forge gitlab [--group G] [--gitlab-api-base URL]] (a gitlab house cell\n" +
			"links no gh config). [--labels-token-file FILE]: ensure the forge label set (one raised-by:/to: row per role\n" +
			"the roster binds) on every --roots repo under that operator credential; without it, or when the forge denies\n" +
			"it, the step prints NOT ENSURED with the deskfleet labels command that finishes it (exit 1 when FILE was given).\n\n" +
			"--kind container: --repo <repo-id> with --launcher <absolute-executable> (an operator-owned launcher, no\n" +
			"credentials copied) or --container-config <absolute JSON file> (the native Go runtime; see docs/cellctl.md).\n\n" +
			"--kind scrubbed: --repo <checkout> --repo-slug <owner/repo> [--roots '...'] [--roles \"...\"], a host-local\n" +
			"cell whose harness runs inside an environment cellctl fully COMPOSES. See docs/cellctl.md.",
		Annotations: map[string]string{leadingArgsKey: "0"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd,
		bDef("kind", "k8s|house|container|scrubbed", "k8s"),
		bStr("container-config", "absolute JSON file for the native container runtime"),
		bStr("launcher", "absolute operator-owned container launcher"),
		bDef("forge", "github|gitlab", "github"),
		bStr("repo", "checkout path (or repo id for a container cell)"),
		bStr("cells-yaml", "this cell's slice of cells.yaml"),
		bStr("orgs", "github: comma-separated orgs"),
		bStr("repo-slug", "scrubbed: <owner>/<repo>"),
		bStr("deskd-app-pem", "github: the deskd App PEM"),
		bDef("deskd-app-id-var", "github: apps.env variable holding the App id", "DESK_APP_ID"),
		bDef("port", "house: deskd port", "8787"),
		bStr("group", "gitlab: group"),
		bStr("gitlab-api-base", "gitlab: API base URL"),
		bStr("gitlab-token-store", "gitlab: role token store directory"),
		bStr("roots", "the DESK_ROOTS map: '<owner>/<repo>=<abs path>,...'"),
		bDef("roles", "space-separated roles", rolesDefault),
		bStr("labels-token-file", "house: FILE holding an operator credential that can write labels; ensures the label set on every --roots repo"),
	)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 1 {
			die("new: unexpected extra argument '%s' (the cell name is '%s')", args[1], args[0])
		}
		v := resolve(set, nil)
		needValue(v, "container-config", "--container-config needs an absolute JSON file")
		needValue(v, "launcher", "--launcher needs an absolute executable")
		needValue(v, "repo-slug", "--repo-slug needs a value (<owner>/<repo>)")
		cell := ""
		if len(args) == 1 {
			cell = args[0]
		}
		cmdNew(cell, v)
		return nil
	}
	return cmd
}

func cadenceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cadence <cell> status|stop|resume|recover [role]",
		Short: "inspect or control a house cell's role cadence",
		Long: "Host role cadence: the foreground Go supervisor, independent of cockpit/harness wake tools.\n\n" +
			"  cellctl up <cell> --cockpit herdr --harness codex --cadence 30m --tick-budget 20m\n" +
			"  cellctl desk <cell> <role> --cadence 30m [--tick-budget 20m]\n" +
			"  cellctl cadence <cell> status|stop|resume [role]\n" +
			"  cellctl cadence <cell> recover <role> --confirm-stopped\n\n" +
			"CELL_CADENCE / CELL_TICK_BUDGET persist the same settings; cadence off disables it. The foreground process\n" +
			"survives model turns. Restart resumes its checkpoint; an unfinished prior child refuses until inspected and\n" +
			"explicitly recovered. No OS startup service is installed.",
		Annotations: map[string]string{leadingArgsKey: "2"},
		Args:        cobra.ArbitraryArgs,
	}
	declare(cmd, bBool("confirm-stopped", "recover only: confirm the prior harness and all its children have stopped"))
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		words := legacyWords(verbWords, "--confirm-stopped")
		cmdCadence(cellArg(words), words[1:])
		return nil
	}
	return cmd
}

func cacheCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache <cell> status|clean|wipe|recover",
		Short: "report or clean a cell's managed Go caches",
		Long: "Managed Go caches (opt-in CELL_GO_CACHE=on in cell.env or defaults.env; macOS/Linux).\n\n" +
			"  cellctl cache <cell> status    dry-run JSON; no cleanup\n" +
			"  cellctl cache <cell> clean     under pressure: inactive caches whole; over 75% of budget: trim build entries\n" +
			"  cellctl cache <cell> wipe      discard build/module caches regardless of pressure (live consumers: build entries past the floor only)\n" +
			"  cellctl cache <cell> recover --confirm-stopped\n\n" +
			"Defaults: 8 GiB logical-byte budget, 10 GiB filesystem free-space floor, 24h compiler-cache trim age,\n" +
			"60% low-water mark, 2h trim safety floor.\n" +
			"Configure CELL_GO_CACHE_ROOT / CELL_GO_CACHE_BYTES / CELL_GO_CACHE_MIN_FREE / CELL_GO_CACHE_BUILD_MAX_AGE /\n" +
			"CELL_GO_CACHE_LOW_WATER_PERCENT / CELL_GO_CACHE_TRIM_MIN_AGE / CELL_GO_TRIMPATH.\n" +
			"A trim (pressure, over 75% of budget, or a wipe with live consumers) removes compiler-cache entries\n" +
			"oldest first down to the low-water mark (a wipe: as far as it can), plus any past the trim age, and\n" +
			"never one younger than the safety floor; module caches, gopath and whole roots stay protected.\n" +
			"Recovery requires external proof ALL cache consumers have stopped. See docs/cellctl-go-cache.md.",
		Annotations: map[string]string{leadingArgsKey: "2"},
		Args:        cobra.ArbitraryArgs,
	}
	declare(cmd, bBool("confirm-stopped", "recover only: confirm every cache consumer has stopped"))
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		words := legacyWords(verbWords, "--confirm-stopped")
		cmdCache(cellArg(words), words[1:])
		return nil
	}
	return cmd
}

func commsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "comms <cell> init|check|run|recover",
		Short: "initialize, check, run or recover a cell's interim comms service",
		Long: "Initialize: cellctl comms <cell> init [--model <pin>] [--repo owner/repo]. Creates private keys and a contained\n" +
			"Codex reader using an existing auth.json login. Both reset modes preserve configuration, keys and login stores;\n" +
			"retained paths overlapping cleanup storage refuse preflight.\n\n" +
			"After a Codex update: cellctl comms <cell> init --repin-reader. Shows the old and new Codex version and\n" +
			"hash, then changes only the reader's executable, hash and version pin. Nothing re-pins without it.\n\n" +
			"Set the manifest: cellctl set <cell> CELL_COMMS_CONFIG=<absolute-path>. `up` opens one configured interim\n" +
			"service window; `down` stops it. `recover` needs --confirm-stopped. See docs/cellctl-comms.md.",
		Annotations: map[string]string{leadingArgsKey: "2"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd, bBool("confirm-stopped", "recover only: confirm the prior gateway, drain and every owned child have stopped"),
		bBool("reader-contained", "attest that an external ACP reader has enforced containment"),
		bStr("reader-cmd", "optional external contained ACP reader as JSON argv"), bStr("reader-pin", "external reader version pin"), bStr("model", "reader model or configured tier (default Codex fast tier)"), bStr("effort", "reader reasoning effort"), bStr("repo", "quarantine issue destination owner/repo"),
		bBool("repin-reader", "init only: pin an existing native reader to the Codex now on PATH; keeps every other setting"))
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 2 && args[1] == "init" {
			cmdCommsInit(args[0], resolve(set, nil))
			return nil
		}
		words := legacyWords(verbWords, "--confirm-stopped")
		cmdComms(cellArg(words), words[1:])
		return nil
	}
	return cmd
}

func gcCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gc <cell> [--role <role>] [--plan [--json] | --run | --apply <plan-id>]",
		Short: "reclaim a cell's disk: scratch, Go cache, worktrees (dry run by default; --run applies)",
		Long: "Bare gc is read-only: it runs each existing reclaim target's dry form and prints one JSON line per\n" +
			"target (target, outcome, bytes measured, items): the scratch sweep, the Go cache's recorded measurement, and\n" +
			"`deskwt prune --dry-run --no-cache` for each CELL_ROOTS checkout. A failed target is reported and the rest\n" +
			"still run; exit 1 when any failed or could not check. --role runs deskwt as that desk's loop (the bare\n" +
			"report only). --plan writes a plan; --run and\n" +
			"--apply <plan-id> are the state-changing forms of spec/cell-op-v1.md: on a terminal, after the typed\n" +
			"confirm, each target runs for real (scratch sweep --apply, cache clean, deskwt prune). `cellctl gc <cell>\n" +
			"--run` is the one command that keeps a cell's disk clean. The scheduled off-terminal apply stays held\n" +
			"(#7280). See docs/cellctl.md, `cellctl gc`.",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.ExactArgs(1),
	}
	set := declare(cmd,
		bStr("role", "the desk role this report is for (deskwt runs as that loop)"),
		bBool("plan", "write a plan and change nothing else; works off a terminal"),
		bBool("json", "print the plan or the result as cell-op-v1 JSON"),
		bBool("run", "plan and apply on this terminal after the typed confirm"),
		bStr("apply", "apply the stored plan with this id, on this terminal, after the typed confirm"))
	markStateChangingFlag(cmd, "apply")
	markStateChangingFlag(cmd, "run")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		v := resolve(set, nil)
		gcRun(cmd, loadCell(args[0]), v.String("role"))
		return nil
	}
	return cmd
}

func scratchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scratch <cell> run|ack|sweep|inventory [flags] [-- command [args]]",
		Short: "managed task scratch and evidence handoff",
		Long: "Managed task scratch and evidence handoff; see docs/cellctl-scratch.md. `run` executes the command after\n" +
			"`--` in a private TMPDIR under a lease; `ack` hands the evidence off; `sweep` removes expired scratch (dry run\n" +
			"unless --apply); `inventory` reads a legacy root.",
		Annotations: map[string]string{leadingArgsKey: "2"},
		Args:        cobra.ArbitraryArgs,
	}
	set := declare(cmd,
		bBool("apply", "apply cleanup; default is dry-run"),
		bBool("ask-servers", "sweep: ask each kept clone's own server, read-only, which commits it has; nothing else uses the network"),
		cli.Binding{Key: "max-age", Kind: cli.Duration, Flag: "max-age", Usage: "diagnostic retention age (default from the cell's scratch policy)"},
		cli.Binding{Key: "max-bytes", Kind: cli.Int, Flag: "max-bytes", Usage: "retained diagnostic byte budget (default from the cell's scratch policy)"},
		bStr("task", "task identity"),
		bStr("session", "session identity", "DESK_SESSION"),
		bStr("source", "source Git checkout (required for run)"),
		bDef("revision", "source revision", "HEAD"),
		bBool("snapshot", "materialize all tracked files, never working-directory copies"),
		cli.Binding{Key: "snapshot-bytes", Kind: cli.Int, Flag: "snapshot-bytes", Usage: "snapshot plus declared input byte limit", Default: 256 * 1024 * 1024},
		cli.Binding{Key: "input", Kind: cli.StringArray, Flag: "input", Usage: "explicit extra source-relative file needed by this task; repeatable"},
		bStr("id", "owned task id", "ASSAY_SCRATCH_ID"),
		bStr("receipt", "canonical evidence destination, after verified handoff"),
		bBool("resumable", "retain for resumption (inactive task only)"),
		bStr("path", "legacy root for read-only inventory"),
	)
	// Everything past <cell> and the action is the command to run, never this verb's flags: the
	// adapter puts the `--` there when the caller did not (the legacy parser stopped at the same
	// word), so a word of the command that spells --source, --task or --help reaches the child.
	cli.OpaqueArgv(cmd, 2)
	cmd.SetHelpFunc(scratchHelp)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		d := cmd.ArgsLenAtDash()
		if d == 0 {
			// A bare `--` where the cell goes was the cell word for the legacy parser, so the line
			// is refused as that cell's, in loadCell's words, as it was.
			loadCell("--")
			die("scratch requires run, ack, sweep, or inventory")
		}
		cell := cellArg(args)
		if len(args) < 2 || d == 1 {
			die("scratch requires run, ack, sweep, or inventory")
		}
		// The command to run is what follows `--`. With no `--` there is no word past the
		// action (OpaqueArgv above would have put one before it), so the command is empty.
		rest, command := args[1:], args[2:]
		if d >= 0 {
			rest, command = args[1:d], args[d:]
		}
		cmdScratch(cell, rest[0], resolve(set, nil), command)
		return nil
	}
	return cmd
}

// scratchHelp answers a help flag on a scratch line. Given before the cell and the action it is
// the verb's help (decision entry 5). Given after them it was a flag of the action, read by the
// Go flag package after the cell and its scratch policy loaded: the action's usage on stderr,
// exit 2. That reading is kept, with the verb's help as the usage text.
func scratchHelp(c *cobra.Command, a []string) {
	pos := c.Flags().Args()
	if d := c.Flags().ArgsLenAtDash(); d >= 0 {
		pos = pos[:d]
	}
	if !c.Flags().Changed("help") || len(pos) < 2 {
		c.Parent().HelpFunc()(c, a)
		return
	}
	if _, err := loadCell(pos[0]).scratchPolicy(); err != nil {
		die("scratch: %v", err)
	}
	c.SetOut(c.ErrOrStderr())
	c.Parent().HelpFunc()(c, a)
	exitWith(2)
}

// defaultsCmd is the machine-wide defaults file's verb. Its words are read as the pre-migration
// parser read them, by exact comparison (cmdDefaults): `init` or `print` as the one word, a sole
// -h/--help for its help (runTree routes it to the help verb, with no roster echo), anything else
// the usage refusal. So the tree parses no flags for it, and
// a leading --cells-root is applied by rawArgs, as for the internal entrypoints.
func defaultsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "defaults init|print",
		Short: "print or create the machine-wide cell defaults file",
		Long: "Machine-wide cell defaults (optional): $CELLS_ROOT/" + cellDefaultsFile + ", in cell.env's grammar.\n" +
			"Order: compiled default < process environment < " + cellDefaultsFile + " < the cell's cell.env. It may not set a\n" +
			"key that names or scopes one cell; `check` says what it read. `new` writes it once, every key commented\n" +
			"out, when there is none; nothing rewrites it. See docs/cellctl.md.\n\n" +
			"  print   the defaults template on stdout, every configurable key with its compiled default\n" +
			"  init    create $CELLS_ROOT/" + cellDefaultsFile + " from it; refuses when the file is already there",
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
	}
	cmd.RunE = func(c *cobra.Command, args []string) error {
		// A sole -h/--help never reaches here: runTree hands it to the help verb.
		cmdDefaults(rawArgs(args))
		return nil
	}
	return cmd
}

// The three internal entrypoints after providersCmd take an opaque argv (a hook's positional
// arguments, a command line to supervise), so Cobra parses no flags for them; rawArgs applies a
// leading --cells-root exactly as the legacy selector did. They are hidden from help. defaults
// (defaultsCmd) is the fourth raw verb, and is documented.

func providersCmd() *cobra.Command {
	return &cobra.Command{
		Use:         "providers init",
		Short:       "create the shared providers.json",
		Long:        "Create CELLS_ROOT/providers.json (per-provider desk models/effort; <cell>/providers.json overrides) without overwriting an existing one.",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.ArbitraryArgs,
		RunE:        func(cmd *cobra.Command, args []string) error { cmdProviders(args); return nil },
	}
}

func modelPolicyCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "model-policy hook <cell-dir> <role> <provider> <requested> <harness> <policy-sha256>",
		Short:              "runtime model-policy hook (internal)",
		Hidden:             true,
		DisableFlagParsing: true,
		RunE:               func(cmd *cobra.Command, args []string) error { cmdModelPolicy(rawArgs(args)); return nil },
	}
}

func cacheRunCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "cache-run <executable> [args...]",
		Short:              "run a command under the cache supervisor (internal)",
		Hidden:             true,
		DisableFlagParsing: true,
		RunE:               func(cmd *cobra.Command, args []string) error { cmdCacheRun(rawArgs(args)); return nil },
	}
}

func containerRunCmd() *cobra.Command {
	return &cobra.Command{
		Use:                "container-run <cell> <role> <a> <b>",
		Short:              "container console entrypoint (internal)",
		Hidden:             true,
		DisableFlagParsing: true,
		RunE:               func(cmd *cobra.Command, args []string) error { cmdContainerRun(rawArgs(args)); return nil },
	}
}
