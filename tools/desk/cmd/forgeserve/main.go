// Command forgeserve is the read-only live copy server: it answers mirror page queries
// for one GitHub repository from PostgreSQL and refills the copy through the shared
// refresh gate, so many readers cause one read of the forge.
//
// OFF BY DEFAULT AND UNQUALIFIED. It starts only with an explicit --config, needs a
// running caller-authority producer whose operational profile has not been accepted,
// and nothing in this repository starts it. It serves on one owner-only local socket,
// holds no signing key, writes to no forge and never creates or widens its own
// database profile. docs/forge-service.md describes the configuration and the open gates.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/serve"
)

const helpLong = `forgeserve — the read-only live copy server (off by default, unqualified).

  forgeserve --config <absolute path>

Serves mirror page queries for one GitHub repository on one owner-only local socket.
It needs a forge-serve-config-v1 file, a running caller-authority producer, a
PostgreSQL profile an operator has already provisioned and a read-only token file.
A missing or malformed input refuses before any database, forge or socket is opened.

Exit codes:
  0  stopped by a signal
  1  refused to start, or the server failed
  2  the command line does not parse`

func main() {
	os.Exit(deskkit.PerfRun("forgeserve", nil, os.Args[1:], func(args []string) int {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return run(ctx, args, os.Stdout, os.Stderr)
	}))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return cli.Run(func() *cobra.Command {
		root := cli.NewRoot("forgeserve", "Serve the read-only live copy of one repository")
		root.Long = helpLong
		root.Args = cobra.NoArgs
		var path string
		root.Flags().StringVar(&path, "config", "", "absolute path of the forge-serve-config-v1 file (required)")
		_ = root.MarkFlagRequired("config")
		root.RunE = func(*cobra.Command, []string) error {
			err := deskkit.Guard()
			var config serve.Config
			if err == nil {
				config, err = serve.LoadConfig(path)
			}
			if err == nil {
				err = serve.Run(ctx, config, stderr, serve.Fixture{})
			}
			if err != nil {
				_, _ = fmt.Fprintln(stderr, err)
			}
			return err
		}
		return root
	}, args, cli.Options{IO: cli.IO{In: nil, Out: stdout, Err: stderr}, ExitCode: func(error) int { return 1 }})
}
