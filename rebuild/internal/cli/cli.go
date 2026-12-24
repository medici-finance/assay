// Package cli runs a cobra command tree the way every desk command needs it: explicit streams, one usage exit
// code, a command's own error passed through unprinted, and settings that say where their value came from.
package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

const ExitUsage = 2

type IO struct {
	In       io.Reader
	Out, Err io.Writer
}

type Options struct {
	IO          IO
	Performance func(perfrec.Context) // told the attribution context once, before any handler runs

	Version         string // adds --version when set
	VersionTemplate string
	UsageExit       int             // 0 means ExitUsage
	ExitCode        func(error) int // nil means the error's ExitCode() method, or 1
	GoFlagCompat    bool            // accept -name for --name, as the flag package does
}

func NewRoot(use, short string) *cobra.Command {
	root := &cobra.Command{Use: use, Short: short}
	BindPerformance(root)
	return root
}

// handlerError marks an error a command returned, as opposed to one cobra raised about the command line.
type handlerError struct{ error }

func (h handlerError) Unwrap() error { return h.error }

// Run executes one invocation and returns its exit code. It prints command-line mistakes; what a handler
// returns is the handler's own to print.
func Run(build func() *cobra.Command, args []string, opts Options) int {
	root := build()
	usageExit := opts.UsageExit
	if usageExit == 0 {
		usageExit = ExitUsage
	}
	stderr := opts.IO.Err
	if stderr == nil {
		stderr = io.Discard
	}
	usageError := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "%s: "+format+"\nRun '%s --help' for usage.\n", append(append([]any{root.Name()}, a...), root.Name())...)
		return usageExit
	}
	root.SetIn(strings.NewReader(""))
	root.SetOut(io.Discard)
	if opts.IO.In != nil {
		root.SetIn(opts.IO.In)
	}
	if opts.IO.Out != nil {
		root.SetOut(opts.IO.Out)
	}
	root.SetErr(stderr)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.CompletionOptions.DisableDefaultCmd = true
	if opts.Version != "" {
		root.Version = opts.Version
		if root.Flags().Lookup("version") == nil {
			root.Flags().Bool("version", false, "print the version and exit")
		}
		if opts.VersionTemplate != "" {
			root.SetVersionTemplate(opts.VersionTemplate)
		}
	}
	root.InitDefaultHelpCmd()
	help, _, err := root.Find([]string{"help"})
	if err != nil || help == root {
		help = nil
	}
	selectPerformance := performanceSelection(root, opts.Performance)
	defer selectPerformance(root)
	wrapHandlers(root, help, selectPerformance)
	refuseCompletionRequests(root)
	args, walked := splitOpaqueArgv(root, args)
	if opts.GoFlagCompat {
		args = normalizeGoFlags(root, args)
	}
	if found, _, err := root.Find(args); err == nil && found != walked {
		if _, opaque := OpaqueAfter(found); opaque {
			return usageError("flags of %q must follow its arguments, not precede them", found.CommandPath())
		}
	}
	root.SetArgs(append([]string{}, args...)) // never nil: cobra reads os.Args for nil
	err = root.Execute()
	var h handlerError
	switch {
	case err == nil:
		return 0
	case !errors.As(err, &h):
		return usageError("%v", err)
	case opts.ExitCode != nil:
		return opts.ExitCode(h.error)
	}
	var coded interface{ ExitCode() int }
	if errors.As(h.error, &coded) {
		return coded.ExitCode()
	}
	return 1
}

func wrapHandlers(c, help *cobra.Command, selectPerformance func(*cobra.Command)) {
	// Persistent hooks do not run for the generated help command: its output is not the tool's work.
	wrap := func(f func(*cobra.Command, []string) error, persistent bool) func(*cobra.Command, []string) error {
		if f == nil {
			return nil
		}
		return func(cmd *cobra.Command, args []string) error {
			selectPerformance(cmd)
			if persistent && cmd == help {
				return nil
			}
			if err := f(cmd, args); err != nil {
				return handlerError{err}
			}
			return nil
		}
	}
	c.PersistentPreRunE = wrap(c.PersistentPreRunE, true)
	c.PreRunE = wrap(c.PreRunE, false)
	c.RunE = wrap(c.RunE, false)
	c.PostRunE = wrap(c.PostRunE, false)
	if run := c.Run; run != nil {
		c.Run = func(cmd *cobra.Command, args []string) {
			selectPerformance(cmd)
			run(cmd, args)
		}
	}
	for _, sub := range c.Commands() {
		wrapHandlers(sub, help, selectPerformance)
	}
}

// refuseCompletionRequests takes over cobra's hidden completion commands, which would otherwise answer.
func refuseCompletionRequests(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:                cobra.ShellCompRequestCmd,
		Aliases:            []string{cobra.ShellCompNoDescRequestCmd},
		Hidden:             true,
		DisableFlagParsing: true,
		Args: func(cmd *cobra.Command, _ []string) error {
			return fmt.Errorf("unknown command %q for %q", cmd.CalledAs(), root.CommandPath())
		},
		Run: func(*cobra.Command, []string) {},
	})
}

const opaqueArgvKey = "cli/opaque-argv-after"

// OpaqueArgv declares that everything after cmd's n-th positional belongs to another program's command line.
func OpaqueArgv(cmd *cobra.Command, n int) {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[opaqueArgvKey] = strconv.Itoa(n)
}

func OpaqueAfter(cmd *cobra.Command) (int, bool) {
	n, err := strconv.Atoi(cmd.Annotations[opaqueArgvKey])
	return n, err == nil
}

// splitOpaqueArgv puts "--" in front of an opaque tail, and returns the command it walked to.
func splitOpaqueArgv(root *cobra.Command, args []string) ([]string, *cobra.Command) {
	cur, pos := root, 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return args, cur
		}
		if len(a) > 1 && a[0] == '-' {
			if flagTakesValue(cur, a) {
				i++
			}
			continue
		}
		if n, ok := OpaqueAfter(cur); ok {
			if pos == n {
				return append(append(append([]string{}, args[:i]...), "--"), args[i:]...), cur
			}
		} else if pos == 0 {
			if sub := subcommand(cur, a); sub != nil {
				cur = sub
				continue
			}
		}
		pos++
	}
	return args, cur
}

func subcommand(c *cobra.Command, a string) *cobra.Command {
	for _, s := range c.Commands() {
		if s.Name() == a || s.HasAlias(a) {
			return s
		}
	}
	return nil
}

func flagTakesValue(c *cobra.Command, a string) bool {
	name := strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-")
	short := len(name) == 1 && !strings.HasPrefix(a, "--")
	sets := []*pflag.FlagSet{c.Flags()}
	for p := c; p != nil; p = p.Parent() {
		sets = append(sets, p.PersistentFlags())
	}
	for _, fs := range sets {
		f := fs.Lookup(name)
		if f == nil && short {
			f = fs.ShorthandLookup(name)
		}
		if f != nil {
			return f.NoOptDefVal == ""
		}
	}
	return false
}

// normalizeGoFlags rewrites -name to --name for every long flag of the tree, leaving flag values alone.
func normalizeGoFlags(root *cobra.Command, args []string) []string {
	takesValue := map[string]bool{"help": false, "version": false}
	var collect func(c *cobra.Command)
	collect = func(c *cobra.Command) {
		visit := func(f *pflag.Flag) { takesValue[f.Name] = f.NoOptDefVal == "" }
		c.Flags().VisitAll(visit)
		c.PersistentFlags().VisitAll(visit)
		for _, sub := range c.Commands() {
			collect(sub)
		}
	}
	collect(root)
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(out, args[i:]...)
		}
		name, _, hasValue := strings.Cut(strings.TrimPrefix(a, "-"), "=")
		if _, known := takesValue[name]; known && len(a) > 2 && a[0] == '-' {
			a = "-" + a
		}
		out = append(out, a)
		if long, ok := strings.CutPrefix(a, "--"); ok && !hasValue && takesValue[long] && i+1 < len(args) {
			i++
			out = append(out, args[i])
		}
	}
	return out
}

// VersionCommand is the hidden "version" verb, for tools whose --version prints the same text.
func VersionCommand(text string) *cobra.Command {
	return &cobra.Command{Use: "version", Short: "print the version", Hidden: true, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), text)
			return err
		}}
}
