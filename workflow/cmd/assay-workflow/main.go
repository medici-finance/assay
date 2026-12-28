// Command assay-workflow validates workflow patterns, workflow instances and runtime
// resource records. It reads files and writes nothing.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/medici-finance/assay/workflow/contract"
)

const usage = `usage:
  assay-workflow patterns --lint [--root DIR]...
  assay-workflow instance validate --file PATH [--root DIR] [--prior PATH] [--cell CELL] [--json]
  assay-workflow runtime-resource --lint --adapters FILE [--as-of RFC3339] PATH...
  assay-workflow rules
exit: 0 clean, 1 a rule is broken, 2 could not check
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	commands := map[string]func([]string, io.Writer, io.Writer) int{
		"patterns":         contract.Patterns,
		"instance":         contract.Instance,
		"runtime-resource": contract.RuntimeResource,
		"rules":            contract.Rules,
	}
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	}
	command, ok := commands[args[0]]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "assay-workflow: there is no command %q\n%s", args[0], usage)
		return 2
	}
	return command(args[1:], stdout, stderr)
}
