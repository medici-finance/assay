// deskpr pushes a feature branch and opens, updates or edits its pull request.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/readercaps"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

func main() {
	kit.Main(kit.Command{Name: "deskpr", Verbs: []string{"create", "update", "edit", "--version", "--help"},
		NoStartup: true, NoGuard: true, Report: kit.PrintError, Run: run})
}

var verbs = map[string]func(*act, []string) error{"create": (*act).create, "update": (*act).update, "edit": (*act).edit}

func run(args []string) error {
	if !kit.StartupOrHelp(args) {
		return kit.Exit(kit.ExitUnverifiable)
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		fmt.Println(kit.VersionLine("deskpr"))
		return nil
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return kit.Exit(kit.ExitRefused)
	}
	if kit.UsageHelp(args) {
		fmt.Fprintln(os.Stderr, usage)
		return nil
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	if err := readercaps.RefuseTree("deskpr", args, os.Stderr); err != nil {
		return err
	}
	if err := kit.RequireLoopIdentity("deskpr"); err != nil {
		return err
	}
	kit.WarnIfUnpinned(os.Stderr)
	verb, ok := verbs[args[0]]
	if !ok {
		fmt.Fprintf(os.Stderr, "deskpr: unknown subcommand %q\n\n%s\n", args[0], usage)
		return kit.Exit(kit.ExitRefused)
	}
	a := &act{role: "worker", row: kit.Entry{Tool: "deskpr", Verb: args[0], ArgsDigest: kit.ArgsDigest(args), Result: kit.ResultOK}}
	err := verb(a, args[1:])
	if kit.IsHelpRequest(err) {
		fmt.Fprintln(os.Stderr, usage)
		return nil
	}
	kit.MaybeExplain(os.Stderr, a.explain, err)
	a.log(err)
	return err
}

// act is one run of a verb.
type act struct {
	row              kit.Entry
	wrote            bool   // a write to the forge may have happened
	root             string // where a brief trailer's file is looked for
	reason           string // of --force-scan-override
	explain, offline bool
	checkout
	role   string // whose credential it acts with
	forge  forge.Forge
	target forge.Repo
}

func (a *act) log(err error) {
	if err != nil {
		a.row.Detail, a.row.Result = err.Error(), kit.ResultForError(err)
		if a.row.Result == kit.ResultUnverifiable && !a.wrote {
			a.row.Result = kit.ResultUnwritten
		}
	}
	_ = kit.LogOutwardAct(a.row)
}

func (a *act) done(result, detail, format string, args ...any) error {
	a.row.Result, a.row.Detail = result, detail
	fmt.Printf(format+"\n", args...)
	return nil
}

func notice(format string, args ...any) { fmt.Fprintf(os.Stderr, "deskpr: "+format+"\n", args...) }

func (a *act) flags() *flag.FlagSet {
	fs := flag.NewFlagSet(a.row.Verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&a.root, "root", ".", "")
	fs.BoolVar(&a.offline, "check", false, "")
	fs.BoolVar(&a.explain, "explain", false, "")
	return fs
}

func parse(fs *flag.FlagSet, args []string) error {
	err := fs.Parse(args)
	if kit.IsHelpRequest(err) {
		return kit.ErrHelpRequested
	}
	if err != nil {
		return kit.Refused("refused: bad flags: " + err.Error())
	}
	return nil
}

// allowOverride takes the reason of --force-scan-override, which must be one even when it is blank.
func (a *act) allowOverride(apply func() error, reason string) error {
	if a.reason = reason; reason != "" {
		if err := scan.OverrideByFlag.Validate(reason); err != nil {
			return err
		}
	}
	return apply()
}

// scan runs a check over a text, and settles its refusal with the override.
func (a *act) scan(surface, text string, check func(string, []byte) error) error {
	return scan.Override{Tool: "deskpr", Verb: a.row.Verb, Repo: a.row.Repo, Reason: a.reason, Surface: surface,
		Content: []byte(text)}.Handle(check(surface, []byte(text)))
}

// selfContained checks each named text that is not empty. number is an issue known to exist in the repository.
func (a *act) selfContained(number int, texts ...scan.Field) error {
	for _, t := range texts {
		if t.Text == "" {
			continue
		}
		if err := a.scan(t.Name, t.Text, func(surface string, text []byte) error {
			return scan.SelfContain(surface, text, scan.SelfContainOpts{Repo: a.repo, NumberHint: number})
		}); err != nil {
			return err
		}
	}
	return nil
}

// connect opens the forge as the session's own App.
func (a *act) connect() error {
	role, _, err := cred.SessionRole("deskpr")
	if err != nil {
		role = "worker"
		notice("no App role resolved for this session — defaulting to the worker App token (%v)", err)
	}
	a.role = role
	c, err := forge.VerbCredential("deskpr", role, a.repo)
	if err != nil {
		return kit.Unverifiable("cannot mint the App token", err)
	}
	a.target = forge.RepoOf(a.repo)
	a.forge, _, err = c.Open(role, a.repo)
	return err
}

// warnIfConflicting waits for the forge to say whether the change merges, and returns a remark for the audit.
func (a *act) warnIfConflicting(number int) string {
	const polls = 6
	at := fmt.Sprintf("%s#%d", a.repo, number)
	for i := range polls {
		if i > 0 {
			time.Sleep(700 * time.Millisecond)
		}
		pr, err := a.forge.GetPullRequest(a.target, number)
		switch {
		case err != nil:
			notice("WARNING could not read mergeable status for %s — %v", at, err)
			return ""
		case pr.Mergeable == forge.MergeableConflicting:
			notice("WARNING %s is CONFLICTING — the forge will not run "+
				"pull_request checks at this head; merge/rebase the base branch into this PR before expecting CI to fire (#770)", at)
			return " — CONFLICTING, CI will not run until resolved"
		case pr.Mergeable != forge.MergeableUnknown:
			return ""
		}
	}
	notice("WARNING mergeable status for %s did not settle out of UNKNOWN after "+
		"%d polls — GitHub had not finished computing it; re-check the PR's merge state before relying on CI (#1264)", at, polls)
	return ""
}

func readBody(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", kit.Unverifiable("cannot read --body-file", err)
	}
	if len(raw) > maxBody {
		return "", kit.Refusedf("refused: body exceeds %d bytes (%d)", maxBody, len(raw))
	}
	return string(raw), nil
}

const maxBody = 16 * 1024

// decide writes the decisions of a --decided file into a body.
func (a *act) decide(body, file string) (string, error) {
	if file == "" {
		return body, nil
	}
	if a.row.Verb == "create" && change.HasDecisions(body) {
		return "", kit.Refused("refused: the PR body already carries a hand-written `" + change.DecidedHeading + "` heading — remove it and use " +
			"--decided instead (create refuses a hand-written block and --decided together; a fresh PR has no prior block of its own to replace)")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", kit.Refused("refused: cannot read --decided file: " + err.Error())
	}
	if len(raw) > maxBody {
		return "", kit.Refusedf("refused: --decided file exceeds %d bytes (%d)", maxBody, len(raw))
	}
	ds, err := change.ParseDecisions(string(raw))
	if err != nil {
		return "", kit.Refused("refused: " + err.Error())
	}
	return change.WithDecisions(body, ds), nil
}

// labelDecided is told what has landed already, for its failure.
func (a *act) labelDecided(number int, url, landed string) error {
	_, err := a.forge.ApplyLabels(a.target, number, forge.LabelChange{Target: kit.TargetChange, Add: []forge.LabelSpec{change.DecidedLabel}})
	if err == nil {
		return nil
	}
	return kit.Unverifiable(fmt.Sprintf("%s: %s, but the %s label could NOT be applied: %v — the block is the record; add the label by "+
		"hand, or once the forge is reachable run `deskpr edit --body-file <the PR's current body> "+
		"--decided <the same file>` (an unchanged body is a no-op that still applies the missing label).",
		url, landed, change.DecidedLabel.Name, err), err)
}

// locate names the file and line in a finding about the stripped diff.
func locate(err error, refs []scan.DiffLineRef) error {
	var de *kit.DeskError
	if !errors.As(err, &de) || de.Finding == nil {
		return err
	}
	out, found := *de, *de.Finding
	var ref scan.DiffLineRef
	if found.Line >= 1 && found.Line <= len(refs) {
		ref = refs[found.Line-1]
	}
	at := "unknown file"
	if ref.Path != "" {
		at = kit.DisplayPath(ref.Path)
	}
	if ref.FileLine > 0 {
		at += fmt.Sprintf(":%d", ref.FileLine)
	} else {
		at += " (unknown line)"
	}
	if ref.Side != "" {
		at += " (" + string(ref.Side) + ")"
	}
	found.Line, found.Path, found.Side = ref.FileLine, ref.Path, string(ref.Side)
	hint := ""
	for _, form := range []scan.OverrideForm{scan.OverrideByFlag, scan.OverrideByEnv} {
		if strings.HasSuffix(de.Msg, form.Hint()) {
			hint = form.Hint()
			break
		}
	}
	out.Msg, out.Finding = strings.TrimSuffix(de.Msg, hint)+" — at "+at+hint, &found
	return &out
}
