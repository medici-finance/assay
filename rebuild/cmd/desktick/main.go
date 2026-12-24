// desktick publishes and checks the one summary line that ends a desk's scheduled pass.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/tick"
)

const usage = `desktick — the tick summary-line grammar (references/tick-contract.md).

A desk role invoked in tick mode prints exactly one machine-readable line, as the
LAST line of its output:

  tick role=<role> outcome=<outcome> swept=<n> acted=<n> filed=<n> duration=<s>

  ok               swept numeric, acted numeric and >= 1
  noop             swept numeric, acted == 0
  refused          swept == 0, acted == 0
  could-not-check  swept == -   (the sweep did not complete: its count is unknown)

A count that is genuinely unknown is written -, never 0.

usage:
  desktick regexp                print the published extended regular expression
  desktick validate '<line>'     exit 0 iff that one line satisfies the grammar
  desktick check [< input]       exit 0 iff the LAST line of stdin satisfies it
  desktick --help | --version

exit codes: 0 satisfies · 1 does not (reason on stderr) · 2 usage error
`

func main() { os.Exit(kit.PerfRun("desktick", nil, os.Args[1:], run)) }

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "regexp":
		fmt.Println(tick.Grammar)
	case "validate":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "desktick: validate takes exactly one argument, the candidate line")
			return 2
		}
		return report(tick.Validate(args[1]))
	case "check":
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "desktick: cannot read the pass output: %v\n", err)
			return 1
		}
		return report(tick.Check(string(b)))
	case "--version", "version":
		fmt.Println("desktick 1")
	case "--help", "-h", "help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "desktick: unknown verb %s\n", args[0])
		return 2
	}
	return 0
}

func report(problem []string) int {
	if problem == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, "desktick: "+strings.Join(problem, "\n"))
	return 1
}
