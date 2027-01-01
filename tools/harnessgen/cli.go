package main

// cli.go is harnessgen's command line: a Cobra command tree that parses, validates and
// renders help, and a small declared-settings layer that resolves each verb's settings
// through a fresh Viper instance per invocation. It follows the suite's CLI contract
// (docs/streams/desktools-v2/cli-contract.md). harnessgen is a standalone module, so it
// uses Cobra and Viper directly rather than the desk module's adapter.
//
// The contract points this file keeps:
//
//   - Help and version run before any setting is resolved and before a generator runs,
//     so they never read the bundle, the plugin manifest or the environment.
//   - harnessgen has no configuration and reads no environment: each verb's flags and
//     their defaults are the only sources. There is no config file search, AutomaticEnv
//     or global Viper.
//   - The Go flag package's spellings (-check, -root x, -root=x, -help, -version) keep
//     working, because harnessgen's parser was Go's flag package.
//   - A missing or unknown verb, an unknown flag, a bad value and a positional argument
//     exit 2 before any generator runs; the generators keep their three-state exits
//     (0 clean, 1 drift, 2 could-not-check).

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// exitUsage is the exit code for a usage error, as the old parser used.
const exitUsage = exitCouldNotCheck

// options are the parsed, typed settings one verb runs with.
type options struct {
	Verb   string // resident, codex or cursor
	Check  bool
	Root   string
	Bundle string // codex and cursor only
}

// cliEnv is everything one invocation may reach beyond its arguments: the environment
// lookup (only declared names are ever passed to it) and the verb handler. Tests swap
// both to count effects; main passes the process environment and the real generators.
type cliEnv struct {
	lookupEnv func(string) (string, bool)
	run       func(options, io.Writer, io.Writer) int
	// observe, when set, sees the resolved settings before the handler runs.
	observe func(*settingValues)
}

// prodEnv is the production environment: the process environment and the generators.
func prodEnv() cliEnv { return cliEnv{lookupEnv: os.LookupEnv, run: runVerb} }

// runVerb dispatches the parsed options to the verb's generator.
func runVerb(o options, stdout, stderr io.Writer) int {
	switch o.Verb {
	case "resident":
		return residentMain(o, stdout, stderr)
	case "codex":
		return codexMain(o, stdout, stderr)
	case "cursor":
		return cursorMain(o, stdout, stderr)
	}
	_, _ = fmt.Fprintf(stderr, "harnessgen: unknown verb %q\n", o.Verb)
	return exitUsage
}

// exitError carries a generator's own non-zero exit code out of Cobra.
type exitError struct{ code int }

func (e exitError) Error() string { return fmt.Sprintf("exit %d", e.code) }

func exitWith(code int) error {
	if code == 0 {
		return nil
	}
	return exitError{code}
}

// runCLI builds a fresh command tree, executes args against it and returns the exit code.
func runCLI(args []string, stdout, stderr io.Writer, env cliEnv) int {
	root := newRootCmd(env)
	root.SetIn(strings.NewReader(""))
	root.SetOut(stdout)
	root.SetErr(stderr)
	if args == nil {
		args = []string{}
	}
	root.SetArgs(normalizeGoFlags(root, args))
	err := root.Execute()
	if err == nil {
		return 0
	}
	var ee exitError
	if errors.As(err, &ee) {
		return ee.code
	}
	_, _ = fmt.Fprintf(stderr, "harnessgen: %v\nRun 'harnessgen --help' for usage.\n", err)
	return exitUsage
}

// toolVersion is the module version the binary was built at, or (devel) for a local build.
func toolVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "(devel)"
}

const exitsHelp = "exit 0 = clean (artifacts written, or --check found them identical);\n" +
	"1 = drift (--check found a committed artifact that differs);\n" +
	"2 = could-not-check (a source missing or unparseable) or a usage error."

func newRootCmd(env cliEnv) *cobra.Command {
	root := &cobra.Command{
		Use:   "harnessgen <verb> [flags]",
		Short: "generate the per-harness delivery artifacts from their single sources",
		Long: "Generates, or with --check byte-compares, the artifacts each harness reads:\n" +
			"  resident   the resident-rules delivery artifacts (hook payload, Codex AGENTS fragment)\n" +
			"  codex      the Codex plugin manifest (.codex-plugin/plugin.json)\n" +
			"  cursor     the Cursor resident-rules rule and manifests (.cursor/rules, .cursor-plugin)\n\n" +
			exitsHelp,
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		Version:           toolVersion(),
		Args:              cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return errors.New("a verb is required: resident, codex or cursor")
		},
	}
	// Declared before Cobra would add its own, so there is no -v shorthand.
	root.Flags().Bool("version", false, "print the version and exit")
	root.SetVersionTemplate("{{.Version}}\n")

	root.AddCommand(
		newVerbCmd(env, "resident", "generate the resident-rules delivery artifacts", false),
		newVerbCmd(env, "codex", "generate the Codex plugin manifest (.codex-plugin/plugin.json)", true),
		newVerbCmd(env, "cursor", "generate the Cursor resident-rules rule and manifests", true),
	)
	refuseCompletionRequests(root)
	return root
}

// newVerbCmd builds one generator verb. withBundle adds --bundle, which codex and cursor
// take and resident does not.
func newVerbCmd(env cliEnv, verb, short string, withBundle bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   verb + " [--check] [--root DIR]",
		Short: short,
		Long:  short + ".\n\n" + exitsHelp,
		Args:  cobra.NoArgs,
	}
	decl := []setting{
		{key: "check", kind: kindBool, flag: "check", def: false, usage: "do not write; exit non-zero if the committed artifacts differ from what the source would generate"},
		{key: "root", kind: kindString, flag: "root", def: ".", usage: "repository root the plugins/ paths are resolved against"},
	}
	if withBundle {
		cmd.Use = verb + " [--check] [--root DIR | --bundle DIR]"
		decl = append(decl, setting{key: "bundle", kind: kindString, flag: "bundle", def: "", usage: "bundle dir to read/generate against (default <root>/plugins/assay); overrides --root"})
	}
	s := declare(cmd, decl...)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		v, err := s.resolve(env.lookupEnv)
		if err != nil {
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "harnessgen %s: %v\n", verb, err)
			return exitError{exitUsage}
		}
		if env.observe != nil {
			env.observe(v)
		}
		o := options{Verb: verb, Check: v.boolean("check"), Root: v.str("root"), Bundle: v.str("bundle")}
		return exitWith(env.run(o, c.OutOrStdout(), c.ErrOrStderr()))
	}
	return cmd
}

// refuseCompletionRequests makes Cobra's hidden shell-completion entrypoints (__complete
// and __completeNoDesc) refuse like any other argument. Cobra registers them whatever
// CompletionOptions say; harnessgen has never offered completion.
func refuseCompletionRequests(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:                cobra.ShellCompRequestCmd,
		Aliases:            []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:             true,
		DisableFlagParsing: true,
		Args: func(cmd *cobra.Command, _ []string) error {
			return fmt.Errorf("unknown command %q for %q", cmd.CalledAs(), "harnessgen")
		},
		Run: func(*cobra.Command, []string) {},
	})
}

// normalizeGoFlags rewrites -name and -name=value to --name forms for every long flag the
// tree defines (plus help and version), leaving shorthand clusters, values and everything
// after "--" untouched. A token that is the separate value of a preceding non-boolean
// long flag is never rewritten, so "--root -x" keeps "-x" as the value.
func normalizeGoFlags(root *cobra.Command, args []string) []string {
	long := map[string]bool{"help": false, "version": false} // name -> takes a value
	var collect func(c *cobra.Command)
	collect = func(c *cobra.Command) {
		visit := func(f *pflag.Flag) { long[f.Name] = f.NoOptDefVal == "" }
		c.Flags().VisitAll(visit)
		c.PersistentFlags().VisitAll(visit)
		for _, sub := range c.Commands() {
			collect(sub)
		}
	}
	collect(root)
	out := make([]string, 0, len(args))
	valueNext := false
	for i, a := range args {
		if valueNext {
			out = append(out, a)
			valueNext = false
			continue
		}
		if a == "--" {
			return append(out, args[i:]...)
		}
		name := ""
		switch {
		case strings.HasPrefix(a, "--"):
			name = strings.TrimPrefix(a, "--")
		case strings.HasPrefix(a, "-") && len(a) > 2:
			cand := strings.TrimPrefix(a, "-")
			n := cand
			if j := strings.IndexByte(cand, '='); j >= 0 {
				n = cand[:j]
			}
			if _, ok := long[n]; ok {
				a = "-" + a
				name = cand
			}
		}
		if name != "" && !strings.Contains(name, "=") && long[name] {
			valueNext = true
		}
		out = append(out, a)
	}
	return out
}

// --- declared settings ---------------------------------------------------------------

type settingKind int

const (
	kindString settingKind = iota
	kindBool
)

func (k settingKind) String() string { return [...]string{"string", "bool"}[k] }

// settingSource is where a resolved setting came from, highest precedence last.
type settingSource int

const (
	srcUnset settingSource = iota
	srcDefault
	srcEnv
	srcFlag
)

func (s settingSource) String() string {
	return [...]string{"unset", "default", "env", "flag"}[s]
}

// setting declares one setting and every source it may come from: a long flag, one
// environment variable, a default. Precedence is flag > env > default over the declared
// sources. harnessgen has no configuration file, so there is no config source.
type setting struct {
	key   string
	kind  settingKind
	flag  string // "" = no flag
	env   string // "" = no environment variable
	def   any    // nil = no default; its type matches kind
	usage string
	// persistent puts the flag on the command's persistent flags, so its subcommands
	// accept it too.
	persistent bool
}

type settings struct {
	cmd  *cobra.Command
	decl []setting
}

// declare registers each setting's flag on cmd. A malformed declaration is a programming
// error and panics, so it fails harnessgen's own tests rather than a caller.
func declare(cmd *cobra.Command, decl ...setting) *settings {
	seen := map[string]bool{}
	for _, d := range decl {
		if d.key == "" || seen[d.key] {
			panic(fmt.Sprintf("harnessgen: setting %q declared empty or twice", d.key))
		}
		seen[d.key] = true
		if d.flag == "" && d.env == "" && d.def == nil {
			panic(fmt.Sprintf("harnessgen: setting %q declares no source", d.key))
		}
		if d.flag == "" {
			continue
		}
		fs := flagSet(cmd, d)
		switch d.kind {
		case kindBool:
			def, _ := d.def.(bool)
			fs.Bool(d.flag, def, d.usage)
		default:
			def, _ := d.def.(string)
			fs.String(d.flag, def, d.usage)
		}
	}
	return &settings{cmd: cmd, decl: decl}
}

// flagSet is the flag set a setting's flag lives on.
func flagSet(cmd *cobra.Command, d setting) *pflag.FlagSet {
	if d.persistent {
		return cmd.PersistentFlags()
	}
	return cmd.Flags()
}

// settingValues are one invocation's resolved settings.
type settingValues struct {
	vals map[string]resolvedSetting
}

type resolvedSetting struct {
	src settingSource
	v   any
}

// parseKind turns an environment string into the declared kind.
func parseKind(k settingKind, s string) (any, bool) {
	switch k {
	case kindBool:
		switch strings.ToLower(s) {
		case "1", "t", "true":
			return true, true
		case "0", "f", "false":
			return false, true
		}
		return nil, false
	default:
		return s, true
	}
}

// resolve reads every declared setting from its declared sources through a fresh Viper
// instance. Each source lives under its own key prefix, so IsSet answers "did THIS source
// set the key" and a present-but-empty value is told apart from an absent one. Only the
// environment names the declarations list are passed to lookupEnv. Call it inside RunE,
// never before help or version.
func (s *settings) resolve(lookupEnv func(string) (string, bool)) (*settingValues, error) {
	v := viper.NewWithOptions(viper.KeyDelimiter("::"))
	envLayer := map[string]any{}
	for _, d := range s.decl {
		if d.flag != "" {
			fs := flagSet(s.cmd, d)
			if f := fs.Lookup(d.flag); f != nil && f.Changed {
				var val any
				var err error
				if d.kind == kindBool {
					val, err = fs.GetBool(d.flag)
				} else {
					val, err = fs.GetString(d.flag)
				}
				if err != nil {
					return nil, fmt.Errorf("setting %q from flag: not a valid %s", d.key, d.kind)
				}
				v.Set("flag::"+d.key, val)
			}
		}
		if d.env != "" {
			if raw, ok := lookupEnv(d.env); ok {
				val, ok := parseKind(d.kind, raw)
				if !ok {
					return nil, fmt.Errorf("setting %q from %s: not a valid %s", d.key, d.env, d.kind)
				}
				envLayer[d.key] = val
			}
		}
		if d.def != nil {
			v.SetDefault("default::"+d.key, d.def)
		}
	}
	if err := v.MergeConfigMap(map[string]any{"env": envLayer}); err != nil {
		return nil, fmt.Errorf("resolving settings: %v", err)
	}
	out := &settingValues{vals: map[string]resolvedSetting{}}
	for _, d := range s.decl {
		for _, src := range []settingSource{srcFlag, srcEnv, srcDefault} {
			k := src.String() + "::" + d.key
			if !v.IsSet(k) {
				continue
			}
			val := v.Get(k)
			ok := false
			switch d.kind {
			case kindBool:
				_, ok = val.(bool)
			default:
				_, ok = val.(string)
			}
			if !ok {
				return nil, fmt.Errorf("setting %q from %s: not a valid %s", d.key, src, d.kind)
			}
			out.vals[d.key] = resolvedSetting{src: src, v: val}
			break
		}
	}
	return out, nil
}

// source reports which source set key, or srcUnset.
func (v *settingValues) source(key string) settingSource { return v.vals[key].src }

func (v *settingValues) str(key string) string { s, _ := v.vals[key].v.(string); return s }

func (v *settingValues) boolean(key string) bool { b, _ := v.vals[key].v.(bool); return b }
