// deskack prints and records a desk's receipt for a message a human typed.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	maxWords  = 12
	exitUsage = 2
)

const usage = `deskack — print and record a desk's receipt for a human-typed message.

USAGE:
  deskack [--repo <repo>] [--session <s>] "<restatement>"
  deskack --version

Prints the one line:  ack <role>@<repo-short>: <restatement>
  role       — this session's desk loop, from $DESK_LOOP (required)
  repo-short — the roster alias for --repo (deskkit.RepoShortLabel); omitted if no --repo
  restatement— the desk's OWN one-line reading of the message, at most 12 words

and appends a {ts, role, repo, restatement} record to this session's roster beacon
(<state>/roster/<session>.json). Run it as the FIRST line of the desk's turn after ANY
human-typed message, then act — it is the one line the silent-output contract permits.

Put flags BEFORE the restatement. Exit 2 writes no receipt: correct the input
and re-run deskack before continuing. Guard and identity failures are not usage errors.

Exit: 0 ok · 2 invalid receipt/flags · 3 disabled · 5 refused · 6 unverifiable.`

func main() {
	kit.Main(kit.Command{Name: "deskack", NoStartup: true, NoGuard: true, Run: run,
		Report: func(w io.Writer, err error) { fmt.Fprintln(w, err) }})
}

func usageError(format string, a ...any) error {
	return &kit.DeskError{Code: exitUsage, Msg: "usage: " + fmt.Sprintf(format, a...)}
}

func run(args []string) error {
	kit.SetToolClass(kit.ClassForTool(false))
	if len(args) == 1 {
		switch args[0] {
		case "--version", "-version":
			fmt.Println(kit.VersionLine("deskack"))
			return nil
		case "-h", "--help", "help":
			fmt.Println(usage)
			return nil
		}
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	fs := flag.NewFlagSet("deskack", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo, session := fs.String("repo", "", ""), fs.String("session", "", "")
	if err := fs.Parse(args); err != nil {
		return usageError("bad flags: %v; correct the flags and re-run deskack", err)
	}
	for _, arg := range fs.Args() {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if strings.HasPrefix(arg, "-") && (name == "repo" || name == "session") {
			return usageError("put --repo and --session BEFORE the quoted restatement; correct the command and re-run deskack")
		}
	}
	restatement := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if restatement == "" {
		return usageError("a restatement is required — the desk's own one-line reading of the " +
			"message (at most 12 words). Supply it and re-run deskack; no receipt was written.")
	}
	if n := len(strings.Fields(restatement)); n > maxWords {
		return usageError("restatement is %d words; the receipt cap is %d. No receipt was written; "+
			"shorten the restatement and re-run deskack before continuing.", n, maxWords)
	}
	role := strings.TrimSpace(os.Getenv("DESK_LOOP"))
	if role == "" {
		return kit.Refused("refused: $DESK_LOOP is unset, so this session has no desk role to acknowledge " +
			"under. Run `export DESK_LOOP=<loop>` in this shell (e.g. worker-desk), then re-run deskack.")
	}
	short, from := "", role
	if slug := strings.TrimSpace(*repo); slug != "" {
		if short = kit.RepoShortLabel(slug); short != "" {
			from += "@" + short
		}
	}
	name := kit.ResolveSessionName(*session)
	if name == "" {
		return kit.Unverifiable("cannot resolve session identity for the receipt beacon: set $DESK_SESSION, "+
			"$CLAUDE_SESSION_ID, or pass --session", nil)
	}
	if _, err := kit.AppendAck(name, kit.AckRecord{Role: role, Repo: short, Restatement: restatement}); err != nil {
		return fmt.Errorf("deskack: %w", err)
	}
	fmt.Println("ack " + from + ": " + restatement)
	return nil
}
