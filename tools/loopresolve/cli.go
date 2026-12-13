package main

// cli.go is loopresolve's command line: a Cobra root command that parses, validates and
// renders help, and a small declared-settings layer that resolves its four settings
// through a fresh Viper instance per invocation. It follows the suite's CLI contract
// (docs/streams/desktools-v2/cli-contract.md). loopresolve is a standalone module, so it
// uses Cobra and Viper directly rather than the desk module's adapter.
//
// The contract points this file keeps:
//
//   - Help and version run before any setting is resolved and before the resolve, so they
//     never open cells.yaml or read the environment.
//   - loopresolve has no configuration of its own (cells.yaml is its input, parsed and
//     validated by cellconfig's schema package as before) and reads no environment:
//     --cells, --cell, --role, --prefix and their defaults are the only sources. There is
//     no config file search, AutomaticEnv or global Viper.
//   - The Go flag package's spellings (-cells x, -cell=x, -help, -version) keep working,
//     because loopresolve's parser was Go's flag package.
//   - Parse errors, a missing or empty required flag and positional arguments exit 2
//     before cells.yaml is opened; the resolve keeps its own exits (1 bad file, 2 unknown
//     cell or role) and its single-quoted shell output.

import (
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/medici-finance/assay/cellconfig/config/schema"
)

// options are the parsed, typed settings the resolve runs with.
type options struct {
	Cells, Cell, Role, Prefix string
}

// cliEnv is everything one invocation may reach beyond its arguments: the environment
// lookup (only declared names are ever passed to it) and the resolve. Tests swap both to
// count effects; main passes the process environment and the real resolve.
type cliEnv struct {
	lookupEnv func(string) (string, bool)
	resolve   func(options, io.Writer, io.Writer) int
	// observe, when set, sees the resolved settings before the resolve runs.
	observe func(*settingValues)
}

// resolveMain is the resolve itself, unchanged: load and validate cells.yaml, then print
// the (cell, role) pair as shell-sourceable assignments.
func resolveMain(o options, stdout, stderr io.Writer) int {
	f, err := schema.Load(o.Cells)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "loopresolve: %v\n", err)
		return exitBadFile
	}
	out, err := Resolve(f, o.Cell, o.Role, o.Prefix)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "loopresolve: %v\n", err)
		return exitUsage
	}
	_, _ = fmt.Fprint(stdout, out)
	return exitOK
}

// usageLine is the one-line synopsis the old parser printed on a usage error.
const usageLine = "usage: loopresolve --cells <cells.yaml> --cell <name> --role <role> [--prefix P]"

// exitError carries the resolve's own non-zero exit code out of Cobra.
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
	_, _ = fmt.Fprintf(stderr, "loopresolve: %v\nRun 'loopresolve --help' for usage.\n", err)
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
		Use:   "loopresolve --cells <cells.yaml> --cell <name> --role <role> [--prefix P]",
		Short: "resolve one cell's loop role from cells.yaml as shell-sourceable assignments",
		Long: "loopresolve reads cells.yaml (validated by the cellconfig schema) and prints the named\n" +
			"cell's loop role as single-quoted KEY=VALUE lines for a shell to eval. It is a pure read:\n" +
			"no network call, no credential, no write.\n\n" +
			"exit 0 = resolved; 1 = cells.yaml unreadable or invalid; 2 = usage error, or no such cell or role.",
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
		setting{key: "cell", kind: kindString, flag: "cell", def: "", usage: "cell name to resolve (required)"},
		setting{key: "cells", kind: kindString, flag: "cells", def: "", usage: "path to cells.yaml (required)"},
		setting{key: "prefix", kind: kindString, flag: "prefix", def: "ASSAY_", usage: "prefix for the emitted variable names"},
		setting{key: "role", kind: kindString, flag: "role", def: "", usage: "loop role to resolve within that cell (required)"},
	)
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		v, err := s.resolve(env.lookupEnv)
		if err != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "loopresolve: %v\n", err)
			return exitError{exitUsage}
		}
		if env.observe != nil {
			env.observe(v)
		}
		o := options{Cells: v.str("cells"), Cell: v.str("cell"), Role: v.str("role"), Prefix: v.str("prefix")}
		// Required, as before: absent and empty are both missing, and refused before
		// cells.yaml is opened.
		if o.Cells == "" || o.Cell == "" || o.Role == "" {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), usageLine)
			_, _ = fmt.Fprint(cmd.ErrOrStderr(), cmd.Flags().FlagUsages())
			return exitError{exitUsage}
		}
		return exitWith(env.resolve(o, cmd.OutOrStdout(), cmd.ErrOrStderr()))
	}
	refuseCompletionRequests(root)
	return root
}

// refuseCompletionRequests makes Cobra's hidden shell-completion entrypoints (__complete
// and __completeNoDesc) refuse like any other argument. Cobra registers them whatever
// CompletionOptions say; loopresolve has never offered completion.
func refuseCompletionRequests(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:                cobra.ShellCompRequestCmd,
		Aliases:            []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:             true,
		DisableFlagParsing: true,
		Args: func(cmd *cobra.Command, _ []string) error {
			return fmt.Errorf("unknown command %q for %q", cmd.CalledAs(), "loopresolve")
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
)

func (k settingKind) String() string { return [...]string{"string"}[k] }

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
// sources. loopresolve has no configuration file, so there is no config source.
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
// error and panics, so it fails loopresolve's own tests rather than a caller.
func declare(cmd *cobra.Command, decl ...setting) *settings {
	seen := map[string]bool{}
	for _, d := range decl {
		if d.key == "" || seen[d.key] {
			panic(fmt.Sprintf("loopresolve: setting %q declared empty or twice", d.key))
		}
		seen[d.key] = true
		if d.flag == "" && d.env == "" && d.def == nil {
			panic(fmt.Sprintf("loopresolve: setting %q declares no source", d.key))
		}
		if d.flag != "" {
			def, _ := d.def.(string)
			cmd.Flags().String(d.flag, def, d.usage)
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
				val, err := s.cmd.Flags().GetString(d.flag)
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
			str, ok := v.Get(k).(string)
			if !ok {
				return nil, fmt.Errorf("setting %q from %s: not a valid %s", d.key, src, d.kind)
			}
			out.vals[d.key] = resolvedSetting{src: src, v: str}
			break
		}
	}
	return out, nil
}

// source reports which source set key, or srcUnset.
func (v *settingValues) source(key string) settingSource { return v.vals[key].src }

func (v *settingValues) str(key string) string { s, _ := v.vals[key].v.(string); return s }
