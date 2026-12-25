package main

// cli.go is harnesslint's command line: a Cobra command tree that parses, validates and
// renders help, and a small declared-settings layer that resolves the settings through a
// fresh Viper instance per invocation. It follows the suite's CLI contract
// (docs/streams/desktools-v2/cli-contract.md). harnesslint is a standalone module, so it
// uses Cobra and Viper directly rather than the desk module's adapter.
//
// The contract points this file keeps:
//
//   - Help and version run before any setting is resolved and before the lint runs, so
//     they never read the vocabulary README, the banned-token list or a skills tree.
//   - harnesslint has no configuration and reads no environment: --vocab and its default
//     are the only sources. There is no config file search, AutomaticEnv or global Viper.
//   - The Go flag package's spellings (-vocab x, -vocab=x, -help, -version) keep working,
//     because harnesslint's parser was Go's flag package.
//   - A missing or unknown mode, an unknown flag, a missing value and a wrong positional
//     count exit 2 before the lint runs; the lint keeps its three-state exits (0
//     checked-clean, 1 checked-failed, 2 could-not-check).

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

// options are the parsed, typed settings one lint runs with.
type options struct {
	Mode  string // bodies or bindings
	Dir   string // the skills dir (bodies) or the references dir (bindings)
	Vocab string
}

// cliEnv is everything one invocation may reach beyond its arguments: the environment
// lookup (only declared names are ever passed to it) and the lint. Tests swap both to
// count effects; main passes the process environment and the real lint.
type cliEnv struct {
	lookupEnv func(string) (string, bool)
	lint      func(options, io.Writer, io.Writer) int
	// observe, when set, sees the resolved settings before the lint runs.
	observe func(*settingValues)
}

// prodEnv is the production environment: the process environment and the lint.
func prodEnv() cliEnv { return cliEnv{lookupEnv: os.LookupEnv, lint: lintMain} }

// exitError carries the lint's own non-zero exit code out of Cobra.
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
	_, _ = fmt.Fprintf(stderr, "harnesslint: %v\nRun 'harnesslint --help' for usage.\n", err)
	return exitUsage
}

// toolVersion is the module version the binary was built at, or (devel) for a local build.
func toolVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "(devel)"
}

const exitsHelp = "exit: 0 checked-clean · 1 checked-failed · 2 could-not-check / usage."

const bindingsLong = "Assert every capability resolves in every <referencesDir>/*.md and every skill has\n" +
	"a degradation cell in each binding file. A file carrying the one-line declaration\n\n" +
	"  <!-- assay:harnesslint non-matrix-reference — <reason> -->\n\n" +
	"is not a per-harness capability binding: it is excluded from both checks and named\n" +
	"on stderr as skipped. The reason is REQUIRED, and a file with no declaration is always\n" +
	"fully checked."

func newRootCmd(env cliEnv) *cobra.Command {
	root := &cobra.Command{
		Use:   "harnesslint [--vocab <readme>] (bodies <skillsDir> | bindings <referencesDir>)",
		Short: "neutrality + vocabulary-closure lint (harness-portability/04)",
		Long: "harnesslint — neutrality + vocabulary-closure lint (harness-portability/04)\n\n" +
			"  bodies    scan <skillsDir>/*/SKILL.md for banned harness tokens and for\n" +
			"            capability references outside the closed vocabulary.\n" +
			"  bindings  assert every capability resolves in every <referencesDir>/*.md and\n" +
			"            every skill has a degradation cell in each binding file.\n\n" +
			exitsHelp,
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		Version:           toolVersion(),
		Args:              cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return errors.New("a mode is required: bodies or bindings")
		},
	}
	// Declared before Cobra would add its own, so there is no -v shorthand.
	root.Flags().Bool("version", false, "print the version and exit")
	root.SetVersionTemplate("{{.Version}}\n")

	// --vocab is the root's persistent flag, so the consumers' `--vocab X bodies DIR`
	// keeps its place before the mode.
	s := declare(root,
		setting{key: "vocab", kind: kindString, flag: "vocab", def: defaultReadmePath, persistent: true,
			usage: "path to the stream README carrying the closed capability block"})

	root.AddCommand(
		newModeCmd(env, s, "bodies", "<skillsDir>",
			"scan <skillsDir>/*/SKILL.md for banned harness tokens and out-of-vocabulary capabilities",
			"Scan <skillsDir>/*/SKILL.md for banned harness tokens and for capability references\noutside the closed vocabulary."),
		newModeCmd(env, s, "bindings", "<referencesDir>",
			"assert every capability and skill resolves in every per-harness binding file", bindingsLong),
	)
	refuseCompletionRequests(root)
	return root
}

// newModeCmd builds one lint mode; it takes exactly one directory.
func newModeCmd(env cliEnv, s *settings, mode, dirArg, short, long string) *cobra.Command {
	return &cobra.Command{
		Use:   mode + " " + dirArg,
		Short: short,
		Long:  long + "\n\n" + exitsHelp,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			v, err := s.resolve(env.lookupEnv)
			if err != nil {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "could-not-check: %v\n", err)
				return exitError{exitCannot}
			}
			if env.observe != nil {
				env.observe(v)
			}
			o := options{Mode: mode, Dir: args[0], Vocab: v.str("vocab")}
			return exitWith(env.lint(o, c.OutOrStdout(), c.ErrOrStderr()))
		},
	}
}

// refuseCompletionRequests makes Cobra's hidden shell-completion entrypoints (__complete
// and __completeNoDesc) refuse like any other argument. Cobra registers them whatever
// CompletionOptions say; harnesslint has never offered completion.
func refuseCompletionRequests(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:                cobra.ShellCompRequestCmd,
		Aliases:            []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:             true,
		DisableFlagParsing: true,
		Args: func(cmd *cobra.Command, _ []string) error {
			return fmt.Errorf("unknown command %q for %q", cmd.CalledAs(), "harnesslint")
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
// sources. harnesslint has no configuration file, so there is no config source.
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
// error and panics, so it fails harnesslint's own tests rather than a caller.
func declare(cmd *cobra.Command, decl ...setting) *settings {
	seen := map[string]bool{}
	for _, d := range decl {
		if d.key == "" || seen[d.key] {
			panic(fmt.Sprintf("harnesslint: setting %q declared empty or twice", d.key))
		}
		seen[d.key] = true
		if d.flag == "" && d.env == "" && d.def == nil {
			panic(fmt.Sprintf("harnesslint: setting %q declares no source", d.key))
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
