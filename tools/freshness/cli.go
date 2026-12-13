package main

// cli.go is freshness's command line: a Cobra root command that parses, validates and
// renders help, and a small declared-settings layer that resolves its three settings
// through a fresh Viper instance per invocation. It follows the suite's CLI contract
// (docs/streams/desktools-v2/cli-contract.md). freshness is a standalone module, so it
// uses Cobra and Viper directly rather than the desk module's adapter.
//
// The contract points this file keeps:
//
//   - Help and version run before any setting is resolved and before the check, so they
//     never read freshness.yaml, run git or read the environment.
//   - freshness has no configuration of its own (freshness.yaml is its input, not its
//     configuration) and reads no environment: --root, --as-of, --only and their defaults
//     are the only sources. There is no config file search, AutomaticEnv or global Viper.
//   - The Go flag package's spellings (-root x, -only=a, -help, -version) keep working,
//     because freshness's parser was Go's flag package. --only stays repeatable and
//     comma-separated, each path trimmed and empty pieces dropped, as before.
//   - Parse errors and positional arguments exit 2 before the check runs; the check keeps
//     its exits (0 fresh, 1 stale, 2 bad manifest, unknown --only path or bad --as-of).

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

// options are the parsed, typed settings the check runs with.
type options struct {
	Root string
	AsOf string
	Only []string
}

// cliEnv is everything one invocation may reach beyond its arguments: the environment
// lookup (only declared names are ever passed to it) and the check. Tests swap both to
// count effects; main passes the process environment and the real check.
type cliEnv struct {
	lookupEnv func(string) (string, bool)
	check     func(options, io.Writer, io.Writer) int
	// observe, when set, sees the resolved settings before the check runs.
	observe func(*settingValues)
}

// exitError carries the check's own non-zero exit code out of Cobra.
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
	_, _ = fmt.Fprintf(stderr, "freshness: %v\nRun 'freshness --help' for usage.\n", err)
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
		Use:   "freshness [--root DIR] [--as-of YYYY-MM-DD] [--only PATH]...",
		Short: "deterministic artifact-staleness checker",
		Long: "freshness reads freshness.yaml under --root and reports each listed artifact (and each of\n" +
			"its claims) FRESH or STALE by its review age and by upstream git commits newer than its\n" +
			"last review. --only scopes the check and its exit code to the named artifact paths.\n\n" +
			"exit 0 = all fresh; 1 = one or more stale; 2 = usage or manifest error.",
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
		setting{key: "as-of", kind: kindString, flag: "as-of", def: "", usage: "Pretend today is this date (YYYY-MM-DD) for testing"},
		setting{key: "only", kind: kindList, flag: "only", def: []string{}, usage: "Scope the check (and exit code) to this artifact path; repeatable or comma-separated"},
		setting{key: "root", kind: kindString, flag: "root", def: ".", usage: "Path to assay root (containing freshness.yaml)"},
	)
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		v, err := s.resolve(env.lookupEnv)
		if err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "freshness: %v\n", err)
			return exitError{exitUsage}
		}
		if env.observe != nil {
			env.observe(v)
		}
		o := options{Root: v.str("root"), AsOf: v.str("as-of"), Only: splitOnly(v.list("only"))}
		return exitWith(env.check(o, cmd.OutOrStdout(), cmd.ErrOrStderr()))
	}
	refuseCompletionRequests(root)
	return root
}

// refuseCompletionRequests makes Cobra's hidden shell-completion entrypoints (__complete
// and __completeNoDesc) refuse like any other argument. Cobra registers them whatever
// CompletionOptions say; freshness has never offered completion.
func refuseCompletionRequests(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:                cobra.ShellCompRequestCmd,
		Aliases:            []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:             true,
		DisableFlagParsing: true,
		Args: func(cmd *cobra.Command, _ []string) error {
			return fmt.Errorf("unknown command %q for %q", cmd.CalledAs(), "freshness")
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
	kindList
)

func (k settingKind) String() string { return [...]string{"string", "list"}[k] }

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
// sources. freshness has no configuration file, so there is no config source.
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
// error and panics, so it fails freshness's own tests rather than a caller.
func declare(cmd *cobra.Command, decl ...setting) *settings {
	seen := map[string]bool{}
	for _, d := range decl {
		if d.key == "" || seen[d.key] {
			panic(fmt.Sprintf("freshness: setting %q declared empty or twice", d.key))
		}
		seen[d.key] = true
		if d.flag == "" && d.env == "" && d.def == nil {
			panic(fmt.Sprintf("freshness: setting %q declares no source", d.key))
		}
		if d.flag == "" {
			continue
		}
		switch d.kind {
		case kindString:
			def, _ := d.def.(string)
			cmd.Flags().String(d.flag, def, d.usage)
		case kindList:
			// A string array keeps each occurrence whole; the comma split is the
			// typed conversion's (splitOnly), never the flag parser's.
			def, _ := d.def.([]string)
			cmd.Flags().StringArray(d.flag, def, d.usage)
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
	if d.kind == kindList {
		return fs.GetStringArray(d.flag)
	}
	return fs.GetString(d.flag)
}

func convertSetting(k settingKind, raw any) (any, error) {
	switch k {
	case kindString:
		if s, ok := raw.(string); ok {
			return s, nil
		}
	case kindList:
		if l, ok := raw.([]string); ok {
			return l, nil
		}
	}
	return nil, fmt.Errorf("not a %s", k)
}

func (v *settingValues) str(key string) string    { s, _ := v.vals[key].v.(string); return s }
func (v *settingValues) list(key string) []string { l, _ := v.vals[key].v.([]string); return l }

// splitOnly is --only's typed conversion, unchanged from the old parser: each occurrence
// is split on commas, each piece trimmed, and empty pieces dropped. Order of first
// appearance is kept for the unknown-path error; duplicates are harmless.
func splitOnly(occurrences []string) []string {
	var paths []string
	for _, v := range occurrences {
		for _, p := range strings.Split(v, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				paths = append(paths, p)
			}
		}
	}
	return paths
}
