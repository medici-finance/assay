// deskflip marks a draft pull request ready for its human merger, once every condition of the gate holds.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

func main() {
	kit.Main(kit.Command{Name: "deskflip", Usage: usage, NeedsLoop: true, Report: kit.PrintError, Run: run})
}

func run(args []string) error {
	fs := flag.NewFlagSet("deskflip", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	g := gate{}
	fs.StringVar(&g.repo, "repo", "", "")
	root := fs.String("root", ".", "")
	fs.BoolVar(&g.quiet, "quiet", false, "")
	fs.BoolVar(&g.dry, "dry-run", false, "")
	override, _ := scan.RegisterOverride(fs, "deskflip", "flip")

	n, err := strconv.Atoi(args[0])
	if err != nil || n <= 0 {
		return kit.Refused("deskflip: first argument must be a positive PR number, got " + args[0])
	}
	if err := fs.Parse(args[1:]); err != nil {
		return kit.Refused("deskflip: bad flags: " + err.Error())
	}
	if err := override(); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return kit.Refused("deskflip: unexpected extra arguments after <N>: " + strings.Join(fs.Args(), " "))
	}
	g.number = n
	row := kit.Entry{Tool: "deskflip", Verb: "flip", Result: kit.ResultOK, Detail: fmt.Sprintf("flipped PR #%d", n), Title: fmt.Sprintf("%s#%d", g.repo, n)}
	if g.dry {
		row.Detail = fmt.Sprintf("dry-run PR #%d", n)
	}
	err = g.run(*root)
	log := kit.Log
	switch {
	case kit.IsRefused(err):
		row.Result, row.Detail = kit.ResultRefused, firstLine(err.Error())
	case err != nil:
		row.Result, row.Detail = kit.ResultUnverifiable, firstLine(err.Error())
	case g.flipped:
		log = kit.LogOutwardAct
	}
	if err := log(row); err != nil {
		note("WARNING: could not write audit line: %v", err)
	}
	return err
}

func note(format string, args ...any) { fmt.Fprintf(os.Stderr, "deskflip: "+format+"\n", args...) }

// say tells the progress that --quiet leaves out.
func (g *gate) say(format string, args ...any) {
	if !g.quiet {
		note(format, args...)
	}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if s == "" {
		return "(no output)"
	}
	return strings.TrimSpace(s)
}

func short(sha string) string { return sha[:min(8, len(sha))] }

func refuse(condition, format string, args ...any) error {
	return kit.Refused("condition " + condition + ": " + fmt.Sprintf(format, args...))
}

func unknown(condition string, err error, format string, args ...any) error {
	return kit.Unverifiable("condition "+condition+": "+fmt.Sprintf(format, args...), err)
}

// repoOf is --repo, or the repository that root's origin names.
func repoOf(repo, root string) (string, error) {
	if repo = strings.TrimSpace(repo); repo != "" {
		return repo, nil
	}
	cmd := exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		var said string
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			said = string(exit.Stderr)
		}
		return "", kit.Unverifiable(fmt.Sprintf("cannot read origin's URL in %s (%s) — pass --repo <owner/name>.", root, firstLine(said)), err)
	}
	url := strings.TrimSpace(string(out))
	path := strings.TrimSuffix(url, ".git")
	if _, rest, ok := strings.Cut(path, "://"); ok {
		path = strings.Trim(rest[strings.Index(rest, "@")+1:], "/")
	} else if user, rest, ok := strings.Cut(path, ":"); ok && strings.Contains(user, "@") {
		path = rest
	} else {
		path = strings.Trim(path, "/")
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return "", kit.Unverifiable(fmt.Sprintf(
			"origin %q does not parse to an owner/name — pass --repo <owner/name>.", forge.RedactUserinfo(url)), nil)
	}
	return parts[len(parts)-2] + "/" + parts[len(parts)-1], nil
}
