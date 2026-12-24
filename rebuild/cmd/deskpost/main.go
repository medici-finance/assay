// deskpost posts the reviewer App's verdicts and comments, and marks a reviewed pull request ready.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const (
	misused = 2
	maxWait = 90 * time.Minute
)

// stdout is where a verb's own result goes; finish sends its first step's to stderr.
var stdout io.Writer = os.Stdout

func note(format string, args ...any) { fmt.Fprintf(os.Stderr, "deskpost"+format+"\n", args...) }

func misuse(format string, args ...any) error {
	note(format, args...)
	return kit.Exit(misused)
}

func main() {
	verbs := []string{"review", "security-review", "comment", "ready", "finish", "--version", "--help"}
	kit.Main(kit.Command{Name: "deskpost", Verbs: verbs, NoStartup: true, NoGuard: true, Run: run,
		Report: func(w io.Writer, err error) { fmt.Fprintln(w, "deskpost: "+err.Error()) }})
}

func run(args []string) error {
	asked := args
	if len(args) > 0 && args[0] == "finish" && kit.HelpOnly(args[1:]) {
		asked = args[1:]
	}
	if !kit.StartupOrHelp(asked) {
		return kit.Exit(kit.ExitUnverifiable)
	}
	kit.WarnIfUnpinned(os.Stderr)
	switch {
	case len(args) == 0:
		fmt.Fprint(os.Stderr, usage)
		return kit.Exit(misused)
	case args[0] == "version" || args[0] == "--version" || args[0] == "-v":
		fmt.Println(kit.VersionLine("deskpost"))
		return nil
	case kit.UsageHelp(asked):
		fmt.Fprint(os.Stderr, usage)
		return nil
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	if err := kit.RequireLoopIdentity("deskpost"); err != nil {
		return err
	}
	forge.Minter = func(_ string, repo forge.Repo) (string, error) { return mint(repo.Owner) }
	switch args[0] {
	case "review", "security-review":
		a, err := parseVerdict(args[0], args, nil)
		if err != nil {
			return err
		}
		return kit.Exit(a.reviewOrRecipe())
	case "comment":
		return comment(args)
	case "ready":
		a, err := parse("ready", "<owner/repo> <pr>", "pr", args, nil)
		if err != nil {
			return err
		}
		return kit.Exit(a.run(a.ready))
	case "finish":
		return finish(args)
	}
	note(": unknown subcommand %s", args[0])
	fmt.Fprint(os.Stderr, usage)
	return kit.Exit(misused)
}

// parse reads the target and the flags that every verb takes, and those that define adds.
func parse(verb, takes, noun string, args []string, define func(*flag.FlagSet, *act)) (*act, error) {
	rest := args[1:]
	if len(rest) < 2 {
		fmt.Fprintln(os.Stderr, "usage: deskpost "+verb+" "+takes)
		return nil, kit.Exit(misused)
	}
	owner, name, ok := strings.Cut(rest[0], "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return nil, misuse(": repo must be owner/name, got %s", rest[0])
	}
	n, err := strconv.Atoi(rest[1])
	if err != nil || n < 1 {
		return nil, misuse(": %s must be a positive integer, got %s", noun, rest[1])
	}
	a := &act{args: args, repo: rest[0], target: forge.Repo{Owner: owner, Name: name}, number: n}
	fs := flag.NewFlagSet(verb, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	override, _ := scan.RegisterOverride(fs, "deskpost", verb)
	fs.BoolVar(&a.dry, "dry-run", false, "run every check and STOP before the write; exit 0, audited dryrun, charges neither meter")
	wait := fs.String("wait", "", "on a rate-limit refusal (exit 4), wait up to this long in-tool for the budget to free (e.g. 20m) "+
		"instead of returning exit 4; default: do not wait")
	fs.BoolVar(&a.explain, "explain", false,
		"on a secret-scan refusal, also print a scan-explain line naming the rule id and line number (never the offending span)")
	if define != nil {
		define(fs, a)
	}
	if err := fs.Parse(rest[2:]); err != nil {
		if kit.IsHelpRequest(err) {
			fmt.Fprint(os.Stderr, usage)
			return nil, kit.Exit(kit.ExitOK)
		}
		return nil, kit.Exit(misused)
	}
	if err := override(); err != nil {
		return nil, misuse(": %s", err)
	}
	if *wait != "" {
		if a.wait, err = time.ParseDuration(*wait); err != nil {
			return nil, misuse(": --wait %q is not a duration (e.g. 90s, 20m): %v", *wait, err)
		}
		if a.wait < 0 || a.wait > maxWait {
			return nil, misuse(": --wait %s is out of range — it must be between 0 and %s "+
				"(the write budget is a ROLLING HOUR, so a longer wait is not waiting for this limiter)", a.wait, maxWait)
		}
	}
	if a.dry && a.wait > 0 {
		return nil, misuse(": --dry-run and --wait are mutually exclusive — a dry run makes no " +
			"write, so there is nothing to wait for the budget to permit")
	}
	return a, nil
}

var verdictWords = map[string]string{"review": "approve|request-changes", "security-review": "pass|fail"}

func parseVerdict(verb string, args []string, define func(*flag.FlagSet)) (*act, error) {
	words := verdictWords[verb]
	a, err := parse(verb, "<owner/repo> <pr> --verdict "+words+" --head <full-40-or-64-char-sha> --body-file F", "pr", args,
		func(fs *flag.FlagSet, a *act) {
			fs.StringVar(&a.verdict, "verdict", "", words)
			fs.StringVar(&a.wantHead, "head", "", "the reviewed head SHA — FULL 40- (or 64-) char lowercase hex, not abbreviated (required)")
			fs.StringVar(&a.bodyFile, "body-file", "", "path to the review body file (required)")
			if define != nil {
				define(fs)
			}
		})
	switch {
	case err != nil:
		return nil, err
	case a.verdict == "" || a.wantHead == "" || a.bodyFile == "":
		return nil, misuse(" %s: --verdict, --head and --body-file are all required", verb)
	case !fullHead.MatchString(a.wantHead):
		return nil, misuse(" %s: %s", verb, badHead(a.wantHead))
	}
	if a.body, err = os.ReadFile(a.bodyFile); err != nil {
		return nil, misuse(" %s: cannot read --body-file: %s", verb, err)
	}
	a.shape = shape{verb: verb, flag: a.verdict}
	for _, s := range shapes {
		if s.verb == verb && s.flag == a.verdict {
			a.shape = s
		}
	}
	return a, nil
}

var fullHead = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func badHead(head string) string {
	const want = "--head must be the FULL 40- (or 64-) character lowercase-hex commit SHA " +
		"(`gh pr view <N> --json headRefOid -q .headRefOid`)"
	if len(head) < 40 && strings.Trim(head, "0123456789abcdefABCDEF") == "" {
		return fmt.Sprintf("--head %q is an ABBREVIATED SHA (%d chars) — %s. "+
			"A short SHA can never equal the head GitHub reports, so the verdict would "+
			"be refused as a head mismatch rather than for the reason it actually failed.", head, len(head), want)
	}
	return fmt.Sprintf("--head %q is not a commit SHA — %s.", head, want)
}

func short(sha string) string { return sha[:min(12, len(sha))] }

func firstLine(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return strings.TrimSpace(line)
}
