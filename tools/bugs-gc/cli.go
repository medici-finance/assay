package main

// cli.go is bugs-gc's command line: a Cobra root command that parses, validates and
// renders help, and a small declared-settings layer that resolves its two settings
// through a fresh Viper instance per invocation. It follows the suite's CLI contract
// (docs/streams/desktools-v2/cli-contract.md). bugs-gc is a standalone module, so it
// uses Cobra and Viper directly rather than the desk module's adapter.
//
// The contract points this file keeps:
//
//   - Help and version run before any setting is resolved and before the sweep, so they
//     never read bugs/, call gh or delete a carrier.
//   - bugs-gc has no configuration and reads no environment: --root, --dry-run and their
//     defaults are the only sources. There is no config file search, AutomaticEnv or
//     global Viper.
//   - The Go flag package's spellings (-root x, -root=x, -dry-run, -dry-run=false, -help,
//     -version) keep working, because bugs-gc's parser was Go's flag package and its
//     callers use them.
//   - Parse errors and positional arguments exit 2 before the sweep runs, so a mistyped
//     command line never reaches gh or a deletion; the sweep keeps its own exits.

import (
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// exitUsage is the exit code for a usage error, as Go's flag package used.
const exitUsage = 2

// options are the parsed, typed settings the sweep runs with.
type options struct {
	Root   string
	DryRun bool
}

// cliEnv is everything one invocation may reach beyond its arguments: the environment
// lookup (only declared names are ever passed to it) and the sweep. Tests swap both to
// count effects; main passes the process environment and the real sweep.
type cliEnv struct {
	lookupEnv func(string) (string, bool)
	sweep     func(options, io.Writer, io.Writer) int
	// observe, when set, sees the resolved settings before the sweep runs.
	observe func(*settingValues)
}

// sweepMain is the sweep itself, unchanged: run reads bugs/ under the root, resolves each
// carrier's issue state and deletes closed-issue carriers unless DryRun.
func sweepMain(o options, _, _ io.Writer) int {
	return run(o.Root, o.DryRun)
}

// exitError carries the sweep's own non-zero exit code out of Cobra.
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
	_, _ = fmt.Fprintf(stderr, "bugs-gc: %v\nRun 'bugs-gc --help' for usage.\n", err)
	return exitUsage
}

// toolVersion is the module version the binary was built at, or (devel) for a local build.
func toolVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "(devel)"
}

func newRootCmd(env cliEnv) *cobra.Command {
	root := &cobra.Command{
		Use:   "bugs-gc [--root DIR] [--dry-run]",
		Short: "prune bugs/<N>.md carriers whose GitHub issue has closed",
		Long: "bugs-gc reads bugs/*.md under --root, asks gh for each carrier's issue state and deletes\n" +
			"the carriers of closed issues (README.md is never pruned). --dry-run prints the same\n" +
			"prune/keep report and deletes nothing.\n\n" +
			"exit 0 = swept (or nothing to sweep); 1 = bugs/ unreadable or a delete failed; 2 = usage error.",
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		Version:           toolVersion(),
		Args:              cobra.NoArgs,
	}
	// Declared before Cobra would add its own, so there is no -v shorthand.
	root.Flags().Bool("version", false, "print the version and exit")
	root.SetVersionTemplate("{{.Version}}\n")
	s := declare(root,
		setting{key: "dry-run", kind: kindBool, flag: "dry-run", def: false, usage: "print prune/keep, delete nothing"},
		setting{key: "root", kind: kindString, flag: "root", def: ".", usage: "repository root"},
	)
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		v, err := s.resolve(env.lookupEnv)
		if err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "bugs-gc: %v\n", err)
			return exitError{exitUsage}
		}
		if env.observe != nil {
			env.observe(v)
		}
		return exitWith(env.sweep(options{Root: v.str("root"), DryRun: v.boolean("dry-run")}, cmd.OutOrStdout(), cmd.ErrOrStderr()))
	}
	refuseCompletionRequests(root)
	return root
}

// refuseCompletionRequests makes Cobra's hidden shell-completion entrypoints (__complete
// and __completeNoDesc) refuse like any other argument. Cobra registers them whatever
// CompletionOptions say; bugs-gc has never offered completion.
func refuseCompletionRequests(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:                cobra.ShellCompRequestCmd,
		Aliases:            []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:             true,
		DisableFlagParsing: true,
		Args: func(cmd *cobra.Command, _ []string) error {
			return fmt.Errorf("unknown command %q for %q", cmd.CalledAs(), "bugs-gc")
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
// sources. bugs-gc has no configuration file, so there is no config source.
type setting struct {
	key   string
	kind  settingKind
	flag  string // "" = no flag
	env   string // "" = no environment variable
	def   any    // nil = no default; its type matches kind
	usage string
}

type settings struct {
	cmd  *cobra.Command
	decl []setting
}

// declare registers each setting's flag on cmd. A malformed declaration is a programming
// error and panics, so it fails bugs-gc's own tests rather than a caller.
func declare(cmd *cobra.Command, decl ...setting) *settings {
	seen := map[string]bool{}
	for _, d := range decl {
		if d.key == "" || seen[d.key] {
			panic(fmt.Sprintf("bugs-gc: setting %q declared empty or twice", d.key))
		}
		seen[d.key] = true
		if d.flag == "" && d.env == "" && d.def == nil {
			panic(fmt.Sprintf("bugs-gc: setting %q declares no source", d.key))
		}
		if d.flag == "" {
			continue
		}
		switch d.kind {
		case kindString:
			def, _ := d.def.(string)
			cmd.Flags().String(d.flag, def, d.usage)
		case kindBool:
			def, _ := d.def.(bool)
			cmd.Flags().Bool(d.flag, def, d.usage)
		}
	}
	return &settings{cmd: cmd, decl: decl}
}

// settingValues are one invocation's resolved settings.
type settingValues struct {
	vals map[string]resolvedSetting
}

type resolvedSetting struct {
	src settingSource
	v   any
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
			if f := s.cmd.Flags().Lookup(d.flag); f != nil && f.Changed {
				val, err := flagValue(s.cmd.Flags(), d)
				if err != nil {
					return nil, fmt.Errorf("setting %q from flag: not a valid %s", d.key, d.kind)
				}
				v.Set("flag::"+d.key, val)
			}
		}
		if d.env != "" {
			if val, ok := lookupEnv(d.env); ok {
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
			typed, err := convertSetting(d.kind, v.Get(k))
			if err != nil {
				return nil, fmt.Errorf("setting %q from %s: not a valid %s", d.key, src, d.kind)
			}
			out.vals[d.key] = resolvedSetting{src: src, v: typed}
			break
		}
	}
	return out, nil
}

// source reports which source set key, or srcUnset.
func (v *settingValues) source(key string) settingSource { return v.vals[key].src }

func flagValue(fs *pflag.FlagSet, d setting) (any, error) {
	if d.kind == kindBool {
		return fs.GetBool(d.flag)
	}
	return fs.GetString(d.flag)
}

func convertSetting(k settingKind, raw any) (any, error) {
	switch k {
	case kindString:
		if s, ok := raw.(string); ok {
			return s, nil
		}
	case kindBool:
		if b, ok := raw.(bool); ok {
			return b, nil
		}
	}
	return nil, fmt.Errorf("not a %s", k)
}

func (v *settingValues) str(key string) string   { s, _ := v.vals[key].v.(string); return s }
func (v *settingValues) boolean(key string) bool { b, _ := v.vals[key].v.(bool); return b }
