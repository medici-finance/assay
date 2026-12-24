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

func main() { cli.Main("deskpins", command) }

func command() *cobra.Command {
	root := cli.Single("deskpins", "validate an .assay-versions pin file against its published contract", help, run,
		cli.Binding{Key: "check", Kind: cli.Bool, Flag: "check", Default: false, Usage: "validate <root>/.assay-versions"},
		cli.Binding{Key: "root", Kind: cli.String, Flag: "root", Default: ".", Usage: "the `dir` whose .assay-versions is checked"})
	root.AddCommand(cli.VersionCommand(kit.VersionLine("deskpins")))
	return root
}

func run(cmd *cobra.Command, v *cli.Values) error {
	if !v.Bool("check") {
		if cmd.Flags().NFlag() > 0 {
			fmt.Fprintln(os.Stderr, "deskpins: nothing to do — pass --check")
		}
		return cli.HelpOnError(cmd)
	}
	res := kit.CheckPins(v.String("root"))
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
