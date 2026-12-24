// deskpins validates an .assay-versions pin file against its published contract.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const help = `deskpins — validate an .assay-versions pin file against its published contract.

  deskpins --check [--root <dir>]   validate <dir>/.assay-versions (default <dir> = ".")

exit: 0 checked-clean · 1 checked-failed · 2 could-not-check · 3 malformed · 5 refused (bad command line)

The contract is docs/distribution.md § The ` + "`.assay-versions`" + ` pin file.`

func main() {
	os.Exit(kit.PerfRun("deskpins", nil, os.Args[1:], func(args []string) int {
		return cli.Run(command, args, cli.Options{
			IO: cli.IO{Out: os.Stdout, Err: os.Stderr}, Version: kit.VersionLine("deskpins"), VersionTemplate: "{{.Version}}\n",
			UsageExit: kit.ExitRefused, GoFlagCompat: true,
		})
	}))
}

func command() *cobra.Command {
	root := cli.NewRoot("deskpins", "validate an .assay-versions pin file against its published contract")
	root.Long = help
	set := cli.Declare(root,
		cli.Binding{Key: "check", Kind: cli.Bool, Flag: "check", Default: false, Usage: "validate <root>/.assay-versions"},
		cli.Binding{Key: "root", Kind: cli.String, Flag: "root", Default: ".", Usage: "the `dir` whose .assay-versions is checked"})
	root.Args = func(_ *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("unknown argument %q", args[0])
		}
		return nil
	}
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		v, err := set.Resolve(cli.Inputs{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "deskpins: refused: %v\n", err)
			return kit.Exit(kit.ExitRefused)
		}
		if !v.Bool("check") {
			if cmd.Flags().NFlag() > 0 {
				fmt.Fprintln(os.Stderr, "deskpins: nothing to do — pass --check")
			}
			cmd.SetOut(os.Stderr)
			_ = cmd.Help()
			return kit.Exit(kit.ExitRefused)
		}
		return check(v.String("root"))
	}
	root.AddCommand(cli.VersionCommand(kit.VersionLine("deskpins")))
	return root
}

func check(root string) error {
	res := kit.CheckPins(root)
	out := os.Stdout
	if res.State != kit.PinCheckedClean {
		out = os.Stderr
	}
	fmt.Fprintln(out, res.Summary)
	for _, r := range res.Reasons {
		fmt.Fprintln(out, "  "+r)
	}
	return kit.Exit(res.State)
}
