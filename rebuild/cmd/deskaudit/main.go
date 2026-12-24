// deskaudit repairs and shows the shared audit log.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const help = `deskaudit — maintenance for the shared audit log (~/.config/assay/audit.jsonl).

  deskaudit recover     quarantine any malformed line(s) into audit.jsonl.corrupt-<ts> and
                        carry every good entry forward, preserving the rate-limit counter and
                        the idempotency store (a plain file move resets both)
  deskaudit tail [N]    print the newest N entries (default 10, max 10000) as the raw
                        lines they are on disk, reading backwards across the daily
                        segments; reads only, locks nothing, writes nothing
  deskaudit --version   print the build stamp
  deskaudit -h | --help this text

exit: 0 ok · 3 disabled (kill switch/stop flag) · 5 refused (bad command line) · 6 unverifiable`

const (
	tailDefault = 10
	tailMax     = 10000
)

func main() { cli.Main("deskaudit", command) }

func command() *cobra.Command {
	root := cli.NewRoot("deskaudit", "maintenance for the shared audit log")
	root.Long = help
	root.Args = cobra.NoArgs
	root.RunE = func(cmd *cobra.Command, _ []string) error { return cli.HelpOnError(cmd) }
	root.AddCommand(&cobra.Command{
		Use: "recover", Short: "quarantine malformed line(s) and carry every good entry forward",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 {
				return errors.New("recover: takes no arguments")
			}
			return nil
		},
		RunE: func(*cobra.Command, []string) error { return guarded(" recover", recoverLog) },
	}, &cobra.Command{
		Use: "tail [N]", Short: fmt.Sprintf("print the newest N entries (default %d, max %d) across segments", tailDefault, tailMax),
		Args: func(_ *cobra.Command, args []string) error {
			_, err := tailCount(args)
			return err
		},
		RunE: func(_ *cobra.Command, args []string) error {
			n, _ := tailCount(args)
			return guarded(" tail", func() error { return tail(n) })
		},
	}, cli.VersionCommand(kit.VersionLine("deskaudit")))
	return root
}

func guarded(verb string, run func() error) error {
	err := kit.Guard()
	if err != nil {
		verb = ""
	} else {
		err = run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "deskaudit"+verb+":", err)
	}
	return kit.Exit(kit.ExitCodeOf(err))
}

func recoverLog() error {
	res, err := kit.RecoverCorruptAudit()
	switch {
	case err != nil:
		return err
	case !res.Rewrote:
		fmt.Printf("deskaudit recover: audit log already clean — %d entries, nothing quarantined\n", res.Carried)
	default:
		fmt.Printf("deskaudit recover: carried %d entries forward, quarantined %d malformed line(s) to %s "+
			"(rate-limit counter and idempotency store preserved)\n", res.Carried, res.Quarantined, res.QuarantinePath)
	}
	return nil
}

func tailCount(args []string) (int, error) {
	if len(args) == 0 {
		return tailDefault, nil
	}
	if len(args) > 1 {
		return 0, errors.New("tail: takes at most one argument")
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("tail: N must be a positive integer, got %q", args[0])
	}
	if n > tailMax {
		return 0, fmt.Errorf("tail: N is capped at %d (asked for %d)", tailMax, n)
	}
	return n, nil
}

func tail(n int) error {
	lines, present, err := kit.TailLines(n)
	if err != nil {
		return err
	}
	if !present {
		fmt.Println("deskaudit tail: no audit history — the ledger does not exist yet")
	} else if len(lines) == 0 {
		fmt.Println("deskaudit tail: audit history present but empty — 0 entries")
	}
	bad := 0
	for _, l := range lines {
		if !json.Valid([]byte(l)) {
			bad++
		}
		fmt.Println(l)
	}
	if bad > 0 {
		fmt.Fprintf(os.Stderr, "deskaudit tail: %d of the %d line(s) above are not valid JSON — run `deskaudit recover`\n", bad, len(lines))
	}
	return nil
}
