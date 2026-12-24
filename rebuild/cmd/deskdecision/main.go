// deskdecision files the one decision issue a brief with a human gate needs.
package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func main() {
	os.Exit(kit.PerfRun("deskdecision", []string{"ensure"}, os.Args[1:], func(args []string) int {
		return cli.Run(command, args, cli.Options{IO: cli.IO{Out: os.Stdout, Err: os.Stderr},
			Version: kit.VersionLine("deskdecision"), VersionTemplate: "{{.Version}}\n", UsageExit: kit.ExitRefused})
	}))
}

func command() *cobra.Command {
	root := cli.NewRoot("deskdecision", "the decision-issue gate")
	root.Long = rootLong
	root.Args = func(_ *cobra.Command, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("unknown command %q", args[0])
		}
		return nil
	}
	root.RunE = func(*cobra.Command, []string) error {
		fmt.Fprintln(os.Stderr, "deskdecision: refused: choose a verb: ensure")
		return kit.Exit(kit.ExitRefused)
	}
	cmd := &cobra.Command{Use: "ensure <brief-file>", Short: "File the decision issue for a gate: human brief, once", Long: ensureLong}
	set := cli.Declare(cmd,
		cli.Binding{Key: "repo", Kind: cli.String, Flag: "repo", Default: "",
			Usage: "target `owner/name` (default: the working directory's origin remote)"},
		cli.Binding{Key: "at", Kind: cli.String, Flag: "at", Default: "start", Usage: "calling stage: creation, start or spec"},
		cli.Binding{Key: "held", Kind: cli.Bool, Flag: "held", Default: false, Usage: "file even though the board row already reads done"},
		cli.Binding{Key: "dry-run", Kind: cli.Bool, Flag: "dry-run", Default: false, Usage: "print what would be filed; write nothing"},
		cli.Binding{Key: "as", Kind: cli.String, Flag: "as", Default: "desk", Usage: "`role` whose credential reads and files"})
	cmd.Args = func(_ *cobra.Command, args []string) error {
		switch len(args) {
		case 0:
			return fmt.Errorf("ensure needs a brief file")
		case 1:
			return nil
		}
		return fmt.Errorf("unknown argument %q", args[1])
	}
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		v, err := set.Resolve(cli.Inputs{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "deskdecision: refused: %v\n", err)
			return kit.Exit(kit.ExitRefused)
		}
		if !kit.Startup(os.Stderr) {
			return kit.Exit(kit.ExitUnverifiable)
		}
		return run(&ensure{file: args[0], repo: v.String("repo"), at: v.String("at"), role: v.String("as"),
			held: v.Bool("held"), dryRun: v.Bool("dry-run")})
	}
	root.AddCommand(cmd)
	return root
}

var auditResults = map[string]string{"created": kit.ResultOK, "exists": kit.ResultNoop, "dry-run": kit.ResultDryRun,
	"refused": kit.ResultRefused, "rate-limited": kit.ResultRateLimited, "unverifiable": kit.ResultUnwritten}

func run(e *ensure) error {
	if err := kit.Guard(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return kit.Exit(kit.ExitCodeOf(err))
	}
	kit.WarnIfUnpinned(os.Stderr)
	out := e.run()
	result := auditResults[out.state]
	if result == "" {
		result = kit.ResultLocal
	} else if result == kit.ResultUnwritten && out.attempted {
		result = kit.ResultUnverifiable
	}
	detail := out.state + " " + e.file
	if out.number > 0 {
		detail += " #" + strconv.Itoa(out.number)
	}
	if err := kit.Log(kit.Entry{Tool: "deskdecision", Verb: "ensure", Repo: e.target, Result: result, Detail: detail}); err != nil {
		fmt.Fprintf(os.Stderr, "deskdecision: cannot audit the ensure (%s): %v\n", out.state, err)
		return kit.Exit(kit.ExitUnverifiable)
	}
	return kit.Exit(out.code)
}
