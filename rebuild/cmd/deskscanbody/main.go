// deskscanbody derives the issue-loop scan PR title and body from the branch diff.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const usage = `deskscanbody — derive the issue-loop scan PR title/body from the branch diff.

USAGE:
  deskscanbody emit  [--base origin/main] [--dir docs/streams/issue-loop] [--date YYYY-MM-DD]
                     [--format both|title|body]
  deskscanbody check --text-file <f> [--base origin/main] [--dir ...]
  deskscanbody --version

emit  — print the DERIVED title and/or body. --format title prints one line (pipe it to
        ` + "`gh pr edit --title`" + `); --format body prints the body (pipe it to --body-file -);
        --format both prints the title, a blank line, then the body. Run it on EVERY push
        to the coalesced scan branch — that is the whole mechanism.

check — read a title/body from --text-file and REFUSE (exit 5) when the counts it states
        disagree with the diff. Text stating no counts passes: absence is not drift.

The counts come from ` + "`git diff <merge-base(--base, HEAD)>..HEAD -- <dir>`" + `. A created
placeholder is a new .md file under <dir>; a retired one is a file whose diff adds
` + "`status: done`" + ` or that is renamed into <dir>/done/.

Exit: 0 ok · 3 disabled · 5 refused · 6 unverifiable.`

func main() {
	kit.Main(kit.Command{Name: "deskscanbody", Usage: usage, NoStartup: true, Report: kit.PrintError, Run: run})
}

func run(args []string) error {
	log := func(verb, result, detail string) {
		_ = kit.Log(kit.Entry{Tool: "deskscanbody", Verb: verb, ArgsDigest: kit.ArgsDigest(args), Result: result, Detail: detail})
	}
	verb, ok := map[string]func([]string) error{"emit": emit, "check": check}[args[0]]
	if !ok {
		fmt.Fprintf(os.Stderr, "deskscanbody: unknown subcommand %q\n\n%s\n", args[0], usage)
		log("unknown", kit.ResultRefused, "unknown subcommand")
		return kit.Exit(kit.ExitRefused)
	}
	err := verb(args[1:])
	if err == nil {
		log(args[0], kit.ResultDryRun, "derived")
		return nil
	}
	fmt.Fprintln(os.Stderr, "deskscanbody:", err.Error())
	log(args[0], kit.ResultForError(err), kit.StripControl(err.Error()))
	return kit.Exit(kit.ExitCodeOf(err))
}

type scope struct{ base, dir string }

func newFlags(verb string) (*flag.FlagSet, *scope) {
	fs, s := flag.NewFlagSet(verb, flag.ContinueOnError), &scope{}
	fs.SetOutput(os.Stderr)
	fs.StringVar(&s.base, "base", "refs/remotes/origin/main", "base ref; the diff is taken from its merge-base with HEAD")
	fs.StringVar(&s.dir, "dir", scan.PlaceholderDir, "repo-relative directory the scan is scoped to")
	return fs, s
}

func emit(args []string) error {
	fs, s := newFlags("emit")
	format := fs.String("format", "both", "both | title | body")
	date := fs.String("date", "", "scan date for the title (default: today, UTC)")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("emit: " + err.Error())
	}
	counts, base, err := s.derive()
	if err != nil {
		return err
	}
	day := strings.TrimSpace(*date)
	if day == "" {
		day = time.Now().UTC().Format("2006-01-02")
	}
	title, body := counts.Title(day), counts.Body(day, base)
	switch *format {
	case "title":
		fmt.Println(title)
	case "body":
		fmt.Print(body)
	case "both":
		fmt.Printf("%s\n\n%s", title, body)
	default:
		return kit.Refusedf("emit: unknown --format %q (both | title | body)", *format)
	}
	return nil
}

func check(args []string) error {
	fs, s := newFlags("check")
	textFile := fs.String("text-file", "", "file holding the PR title and/or body to check")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("check: " + err.Error())
	}
	if strings.TrimSpace(*textFile) == "" {
		return kit.Refused("check: --text-file is required")
	}
	text, err := os.ReadFile(*textFile)
	if err != nil {
		return kit.Unverifiable("could-not-check: cannot read --text-file", err)
	}
	counts, _, err := s.derive()
	if err != nil {
		return err
	}
	if err := counts.Drift(string(text)); err != nil {
		return err
	}
	fmt.Printf("checked-clean: stated counts agree with the diff (%d created, %d retired)\n", len(counts.Created), len(counts.Retired))
	return nil
}

// derive counts what the branch adds and retires since it left the base, and names that commit.
func (s scope) derive() (counts scan.ScanCounts, base string, err error) {
	repo, err := git.Open(".")
	if err != nil {
		return counts, "", kit.Unverifiable("could-not-check: not a git repository", err)
	}
	if base, err = repo.MergeBase(s.base, "HEAD"); err != nil {
		return counts, "", kit.Unverifiable("could-not-check: cannot resolve the merge-base of "+s.base+" and HEAD", err)
	}
	diff, err := repo.Diff(base, "HEAD", 0)
	if err != nil {
		return counts, "", kit.Unverifiable("could-not-check: cannot take the diff of "+base+"..HEAD", err)
	}
	return scan.ParseScanDiff(diff, s.dir), base, nil
}
