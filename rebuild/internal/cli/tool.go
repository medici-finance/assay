package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Main runs a command tree as this process, with a performance record and nothing else around it.
func Main(tool string, command func() *cobra.Command) {
	os.Exit(kit.PerfRun(tool, nil, os.Args[1:], func(args []string) int {
		return Run(command, args, Options{IO: IO{Out: os.Stdout, Err: os.Stderr}, Version: kit.VersionLine(tool),
			VersionTemplate: "{{.Version}}\n", UsageExit: kit.ExitRefused, GoFlagCompat: true})
	}))
}

// Single is a tool without verbs: flags in, no arguments.
func Single(tool, short, long string, run func(cmd *cobra.Command, v *Values) error, flags ...Binding) *cobra.Command {
	root := NewRoot(tool, short)
	root.Long = long
	set := Declare(root, flags...)
	root.Args = func(_ *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("unknown argument %q", args[0])
		}
		return nil
	}
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		v, err := set.Resolve(Inputs{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: refused: %v\n", tool, err)
			return kit.Exit(kit.ExitRefused)
		}
		return run(cmd, v)
	}
	return root
}

// HelpOnError prints the help on stderr and refuses.
func HelpOnError(cmd *cobra.Command) error {
	cmd.SetOut(os.Stderr)
	_ = cmd.Help()
	return kit.Exit(kit.ExitRefused)
}
