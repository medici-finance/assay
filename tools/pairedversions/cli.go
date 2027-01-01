package main

// cli.go is pairedversions' command line: a Cobra command tree that parses, validates
// and renders help, and a small declared-settings layer that resolves each command's
// settings through a fresh Viper instance per invocation. It follows the suite's CLI
// contract (docs/streams/desktools-v2/cli-contract.md). pairedversions is a standalone
// module, so it uses Cobra and Viper directly rather than the desk module's adapter.
//
// The contract points this file keeps:
//
//   - Help and version run before any setting is resolved and before a check runs, so
//     they never read the manifests, the environment, or the network.
//   - The command line binds only declared flags and their defaults; it reads no
//     environment and no configuration file, and no credential passes through argv.
//     The online check's GitHub API client keeps its own environment reads
//     (github.go), which run only inside the check, never before help.
//   - The Go flag package's spellings (-root x, -root=x, -paths, -help, -version) keep
//     working, because pairedversions' parser was Go's flag package.
//   - An unknown flag, a missing value and a positional argument exit 2 before any
//     check runs; the checks keep their own exits (0 consistent, 1 not or
//     could-not-check, 2 a usage error such as a --root that is not a directory).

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
const exitUsage = 2

// options are the parsed, typed settings one command runs with.
type options struct {
	Verb      string // "" (the online root check), "stamp-candidate" or "offline"
	Root      string
	Record    string // stamp-candidate only
	Checksums string // stamp-candidate only
	Paths     bool   // stamp-candidate only
}

// cliEnv is everything one invocation may reach beyond its arguments: the environment
// lookup (only declared names are ever passed to it) and the command handler. Tests swap
// both to count effects; main passes the process environment and the real handlers.
type cliEnv struct {
	lookupEnv func(string) (string, bool)
	run       func(options, io.Writer, io.Writer) int
	// observe, when set, sees the resolved settings before the handler runs.
	observe func(*settingValues)
}

// prodEnv is the production environment: the process environment and the handlers.
func prodEnv() cliEnv { return cliEnv{lookupEnv: os.LookupEnv, run: runCommand} }

// runCommand dispatches the parsed options to the command's handler.
func runCommand(o options, stdout, stderr io.Writer) int {
	switch o.Verb {
	case "stamp-candidate":
		return stampMain(o, stdout, stderr)
	case "offline":
		return offlineMain(o.Root, stdout, stderr)
	}
	return checkMain(o.Root, stdout, stderr)
}

// exitError carries a handler's own non-zero exit code out of Cobra.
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
	_, _ = fmt.Fprintf(stderr, "pairedversions: %v\nRun 'pairedversions --help' for usage.\n", err)
	return exitUsage
}

// toolVersion is the module version the binary was built at, or (devel) for a local build.
func toolVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "(devel)"
}

// runWith resolves s and runs the handler for verb with the typed options.
func runWith(env cliEnv, s *settings, verb string) func(*cobra.Command, []string) error {
	return func(c *cobra.Command, _ []string) error {
		v, err := s.resolve(env.lookupEnv)
		if err != nil {
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "pairedversions: %v\n", err)
			return exitError{exitUsage}
		}
		if env.observe != nil {
			env.observe(v)
		}
		o := options{Verb: verb, Root: v.str("root"), Record: v.str("record"), Checksums: v.str("checksums"), Paths: v.boolean("paths")}
		return exitWith(env.run(o, c.OutOrStdout(), c.ErrOrStderr()))
	}
}

func newRootCmd(env cliEnv) *cobra.Command {
	root := &cobra.Command{
		Use:   "pairedversions [--root DIR]",
		Short: "front-door consistency guard for the plugin and statusgen pairing",
		Long: fmt.Sprintf("Asserts that %s and %s agree, that the paired tag is a\n"+
			"published release of its release home, that every pinned sha256 matches that\n"+
			"release's %s, and that no newer release has gone un-pinned past the grace window.\n\n"+
			"Network: reads the GitHub REST API. `pairedversions offline` runs the offline\n"+
			"assertions only.\n\n"+
			"exit 0 = consistent; 1 = a problem or a could-not-check; 2 = usage error.",
			pluginJSONPath, manifestPath, checksumsAsset),
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		Version:           toolVersion(),
		Args:              cobra.NoArgs,
	}
	// Declared before Cobra would add its own, so there is no -v shorthand.
	root.Flags().Bool("version", false, "print the version and exit")
	root.SetVersionTemplate("{{.Version}}\n")
	rs := declare(root,
		setting{key: "root", kind: kindString, flag: "root", def: ".", usage: "path to the repository root to check"})
	root.RunE = runWith(env, rs, "")

	stamp := &cobra.Command{
		Use:   "stamp-candidate --record FILE --checksums FILE [--root DIR] | --paths",
		Short: "re-pin the compatibility desk candidate from a published release's record",
		Long: "Re-pin the compatibility desk candidate. Offline: it reads only the record and\n" +
			"checksums.txt it is handed, which the caller downloads from the published release.\n\n" +
			"exit 0 = stamped or already newer; 1 = refused; 2 = usage.",
		Args: cobra.NoArgs,
	}
	ss := declare(stamp,
		setting{key: "root", kind: kindString, flag: "root", def: ".", usage: "path to the repository root to stamp"},
		setting{key: "record", kind: kindString, flag: "record", def: "", usage: "the release's release-images.json"},
		setting{key: "checksums", kind: kindString, flag: "checksums", def: "", usage: "the same release's checksums.txt"},
		setting{key: "paths", kind: kindBool, flag: "paths", def: false, usage: "print the files a stamp may write, one per line, and exit"},
	)
	stamp.RunE = runWith(env, ss, "stamp-candidate")

	offline := &cobra.Command{
		Use:   "offline [--root DIR]",
		Short: "run the offline pairing, single-tag, hash-shape and image-agreement assertions",
		Long: "Four assertions, all offline and all on the tree as committed (the checks\n" +
			"plugins/assay/scripts/check-paired-versions.sh runs through this command):\n\n" +
			"  A  PAIRING          `plugin:` in paired-versions.yaml == `version` in plugin.json.\n" +
			"  B  SINGLE TAG       every section tag and every per-platform pin line names one tag.\n" +
			"  C  HASH SHAPE       every sha256 is exactly 64 lowercase hex characters.\n" +
			"  D  IMAGE AGREEMENT  containers/base/Dockerfile's DESK_TOOLS_IMAGE default names the\n" +
			"                      harness section's image:tag@digest exactly.\n\n" +
			"Whether the pinned tag is current needs the network: that is the root command's\n" +
			"assertion (d). could-not-check is a failure, never a quiet pass.\n\n" +
			"exit 0 = OK; 1 = a failure or a could-not-check; 2 = usage error.",
		Args: cobra.NoArgs,
	}
	ofs := declare(offline,
		setting{key: "root", kind: kindString, flag: "root", def: ".", usage: "path to the repository root to check"})
	offline.RunE = runWith(env, ofs, "offline")

	root.AddCommand(stamp, offline)
	refuseCompletionRequests(root)
	return root
}

// refuseCompletionRequests makes Cobra's hidden shell-completion entrypoints (__complete
// and __completeNoDesc) refuse like any other argument. Cobra registers them whatever
// CompletionOptions say; pairedversions has never offered completion.
func refuseCompletionRequests(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:                cobra.ShellCompRequestCmd,
		Aliases:            []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:             true,
		DisableFlagParsing: true,
		Args: func(cmd *cobra.Command, _ []string) error {
			return fmt.Errorf("unknown command %q for %q", cmd.CalledAs(), "pairedversions")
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
// sources. pairedversions has no configuration file, so there is no config source.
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
// error and panics, so it fails pairedversions's own tests rather than a caller.
func declare(cmd *cobra.Command, decl ...setting) *settings {
	seen := map[string]bool{}
	for _, d := range decl {
		if d.key == "" || seen[d.key] {
			panic(fmt.Sprintf("pairedversions: setting %q declared empty or twice", d.key))
		}
		seen[d.key] = true
		if d.flag == "" && d.env == "" && d.def == nil {
			panic(fmt.Sprintf("pairedversions: setting %q declares no source", d.key))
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
