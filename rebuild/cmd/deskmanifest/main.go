// deskmanifest lints the component manifests of a tree.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	exitProblems  = 1
	exitUnchecked = 2

	version = "deskmanifest — component-manifest lint"
	help    = `deskmanifest — the component-manifest lint.

  deskmanifest lint [--root <dir>] [--activation]

lint discovers every component.yaml under --root (default "."), resolves every
inject key to a provides, checks version ranges (and flavour constraints), and
reports cycles and exclusive-key violations (a key components/KEYS.md marks
exclusive: true with more than one ACTIVE provider). --activation additionally
prints every component's computed ACTIVE/INACTIVE state and, when INACTIVE,
why.

Exit codes:
  0  checked-clean    — every required inject resolves, in range, acyclic
  1  checked-failed   — problems found (each is named)
  2  could-not-check  — the lint could not run (root missing/unreadable), or the
                        command line could not be parsed`
)

func main() {
	os.Exit(kit.PerfRun("deskmanifest", nil, os.Args[1:], func(args []string) int {
		return cli.Run(command, args, cli.Options{IO: cli.IO{Out: os.Stdout, Err: os.Stderr}, Version: version,
			VersionTemplate: "{{.Version}}\n", UsageExit: exitUnchecked, GoFlagCompat: true})
	}))
}

func command() *cobra.Command {
	root := cli.NewRoot("deskmanifest", "the component-manifest lint")
	root.Long = help
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		cmd.SetOut(os.Stderr)
		_ = cmd.Help()
		return kit.Exit(exitUnchecked)
	}
	lint := &cobra.Command{Use: "lint", Short: "lint every component.yaml under --root", Args: cobra.NoArgs}
	set := cli.Declare(lint,
		cli.Binding{Key: "root", Kind: cli.String, Flag: "root", Default: ".", Usage: "tree root `dir` to discover component.yaml under"},
		cli.Binding{Key: "activation", Kind: cli.Bool, Flag: "activation", Default: false,
			Usage: "include an ACTIVATION report (§6.1): every component's ACTIVE/INACTIVE state and, when INACTIVE, why"})
	lint.RunE = func(*cobra.Command, []string) error {
		v, err := set.Resolve(cli.Inputs{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "deskmanifest: %v\n", err)
			return kit.Exit(exitUnchecked)
		}
		report, err := lintTree(v.String("root"), v.Bool("activation"))
		if err != nil {
			fmt.Printf("could-not-check: %v\n", err)
			return kit.Exit(exitUnchecked)
		}
		fmt.Print(report.text)
		if report.problems > 0 {
			return kit.Exit(exitProblems)
		}
		return nil
	}
	root.AddCommand(lint, cli.VersionCommand(version))
	return root
}
