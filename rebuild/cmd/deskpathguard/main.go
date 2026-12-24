// deskpathguard labels a change that edits the checks it is judged by together with the work they judge.
package main

import (
	"fmt"
	"os"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func main() {
	kit.Main(kit.Command{Name: "deskpathguard", Usage: usage, Report: kit.PrintError, Run: func(args []string) error {
		var err error
		switch args[0] {
		case "check":
			err = check(args[1:])
		case "rederive":
			err = rederive(args[1:])
		default:
			fmt.Fprintf(os.Stderr, "deskpathguard: unknown subcommand %q\n\n%s\n", args[0], usage)
			return kit.Exit(kit.ExitRefused)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "deskpathguard:", err)
			return kit.Exit(kit.ExitCodeOf(err))
		}
		return nil
	}})
}
