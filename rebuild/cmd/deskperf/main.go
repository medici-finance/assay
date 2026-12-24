// deskperf summarises the local performance history and counts verification reruns.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return kit.ExitRefused
	}
	switch args[0] {
	case "--version", "-version", "version":
		if len(args) == 1 {
			fmt.Println(kit.VersionLine("deskperf"))
			return kit.ExitOK
		}
	case "-h", "--help", "help":
		fmt.Fprintln(os.Stderr, usage)
		return kit.ExitOK
	}
	err := kit.Guard()
	if err == nil {
		verb, known := map[string]func([]string) error{"report": report, "boot": boot, "reruns": reruns}[args[0]]
		if !known {
			fmt.Fprintf(os.Stderr, "deskperf: unknown subcommand %q\n\n%s\n", args[0], usage)
			return kit.ExitRefused
		}
		err = verb(args[1:])
	}
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, usage)
		return kit.ExitOK
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "deskperf:", err)
	}
	return kit.ExitCodeOf(err)
}

func parse(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return err
	} else if err != nil {
		return kit.Refused("bad flags: " + err.Error())
	}
	if fs.NArg() != 0 {
		return kit.Refused("unexpected arguments: " + strings.Join(fs.Args(), " "))
	}
	return nil
}

func checkWindow(days int) error {
	const most = perfrec.RetentionDays
	if days < 1 {
		return kit.Refusedf("--days %d: must be at least 1", days)
	}
	if days > most {
		return kit.Refusedf("--days %d: the perf history keeps %d UTC days and no more, "+
			"so there is no day %d to read — ask for --days %d or fewer", days, most, most+1, most)
	}
	return nil
}

func noMatch(what string) error {
	return kit.Refused("perf history present but no record matches " + what)
}

// asRefusal turns a reducer's error into a refusal with the same text.
func asRefusal(err error) error {
	if err == nil {
		return nil
	}
	return kit.Refused(err.Error())
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return kit.Unverifiable("cannot encode the JSON report", err)
	}
	return nil
}

// page is the text report. A table that cannot be written ends it; a lost line of prose does not.
type page struct{ err error }

func (p *page) Write(b []byte) (int, error) {
	if p.err != nil {
		return 0, p.err
	}
	return os.Stdout.Write(b)
}

func (p *page) line(format string, a ...any) { fmt.Fprintf(p, format+"\n", a...) }

func (p *page) table(head string, rows func(row func(format string, a ...any))) {
	tw := tabwriter.NewWriter(p, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, head)
	rows(func(format string, a ...any) { fmt.Fprintf(tw, format+"\n", a...) })
	if err := tw.Flush(); err != nil && p.err == nil {
		p.err = kit.Unverifiable("cannot write the report", err)
	}
}

func (p *page) skipped(n int) {
	if n > 0 {
		p.line("note: %d unparseable line(s) skipped (a truncated final line or a foreign schema)", n)
	}
}

// orDash shows a figure nothing was measured for.
func orDash(has bool, v any) any {
	if has {
		return v
	}
	return "-"
}
