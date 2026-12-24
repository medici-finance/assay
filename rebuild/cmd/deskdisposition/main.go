// deskdisposition records and reads what became of an open change.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func main() {
	kit.Main(kit.Command{Name: "deskdisposition", Usage: usage, Run: kit.Named("deskdisposition", run)})
}

func run(args []string) error {
	verb, rest := args[0], args[1:]
	switch verb {
	case "set":
		return set(rest)
	case "read":
		return read(rest)
	case "sweep":
		return sweep(rest)
	}
	fmt.Fprintf(os.Stderr, "deskdisposition: unknown subcommand %q\n\n%s\n", verb, usage)
	return kit.Exit(kit.ExitRefused)
}

func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return kit.Refused(fs.Name() + ": " + err.Error())
	}
	repo := fs.Lookup("R").Value.String()
	switch pr := fs.Lookup("pr"); {
	case strings.TrimSpace(repo) == "":
		return kit.Refused("-R <owner/repo> is required")
	case !kit.IsAllowedRepo(repo):
		return kit.Refusedf("repo %q is outside the desk-tools repo set", kit.StripControl(repo))
	case pr != nil && pr.Value.(flag.Getter).Get().(int) <= 0:
		return kit.Refused(fs.Name() + ": --pr <N> is required")
	}
	return nil
}

func open(repo string) (forge.Forge, forge.Resolution, error) {
	role, _, err := cred.SessionRole("deskdisposition")
	if err != nil {
		role = "worker"
		fmt.Fprintf(os.Stderr, "deskdisposition: no App role resolved for this session — defaulting to the worker App token (%v)\n", err)
	}
	return forge.OpenAs("deskdisposition", role, repo)
}

// record reads a change's labels and the comments of roster accounts.
func record(repo string, pr int, toWrite bool) (change.DispositionRead, error) {
	fail := func(err error) (change.DispositionRead, error) { return change.ReadDisposition(nil, nil, err), err }
	f, res, err := open(repo)
	if err == nil && toWrite && res.Kind != forge.KindGitHub {
		err = kit.Refused("set: the gh writer requires a GitHub change")
	}
	if err != nil {
		return fail(err)
	}
	item, err := f.GetIssueTyped(res.Repo, pr, forge.TargetChange)
	if err != nil {
		return fail(err)
	}
	comments, err := f.ListCommentsTyped(res.Repo, pr, forge.TargetChange)
	if err != nil {
		return fail(err)
	}
	var bodies []string
	for _, c := range comments {
		if !c.Minimized && c.Author.ID > 0 && kit.TrustedAuthorID(c.Author.Login, c.Author.ID) {
			bodies = append(bodies, c.Body)
		}
	}
	return change.ReadDisposition(item.Labels, bodies, nil), nil
}

func set(args []string) error {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	repo := fs.String("R", "", "owner/repo")
	pr := fs.Int("pr", 0, "pull request number")
	verdict := fs.String("verdict", "", "SUPERSEDED | RESOLVED-ELSEWHERE | NEEDS-REBASE")
	evidence := fs.String("evidence", "", "URL or owner/repo#N of the superseding PR / settling issue")
	by := fs.String("by", "", "who recorded this (default: session tag)")
	date := fs.String("date", "", "record date YYYY-MM-DD (default: today, UTC)")
	dryRun := fs.Bool("dry-run", false, "validate and read, then stop before the write")
	if err := parse(fs, args); err != nil {
		return err
	}
	v, err := change.ParseVerdict(*verdict)
	if err != nil {
		return err
	}
	rec := change.Disposition{Verdict: v, Evidence: strings.TrimSpace(*evidence), RecordedBy: strings.TrimSpace(*by), RecordedAt: strings.TrimSpace(*date)}
	if rec.RecordedBy == "" {
		rec.RecordedBy = kit.SessionTag()
	}
	if rec.RecordedAt == "" {
		rec.RecordedAt = time.Now().UTC().Format(time.DateOnly)
	}
	if err := rec.Validate(); err != nil {
		return err
	}
	at := fmt.Sprintf("%s#%d", *repo, *pr)
	audit := func(result, detail string) {
		_ = kit.Log(kit.Entry{Tool: "deskdisposition", Verb: "set", ArgsDigest: kit.ArgsDigest(os.Args[1:]), Repo: *repo, PR: pr,
			Result: result, Detail: kit.StripControl(detail)})
	}
	now, err := record(*repo, *pr, true)
	if kit.IsRefused(err) {
		return err
	}
	if err != nil {
		return kit.Unverifiable("could-not-check: cannot read "+at+" before writing — refusing to write a record whose current state is unknown", err)
	}
	if now.State == change.Recorded && now.Reason == "" && now.Record.Verdict == v && now.Record.Evidence == rec.Evidence {
		fmt.Printf("noop: %s already carries %s (%s)\n", at, v, rec.Evidence)
		audit(kit.ResultNoop, string(v))
		return nil
	}
	if *dryRun {
		fmt.Printf("dry-run: would record %s on %s\n%s\n", v, at, rec.Marker())
		audit(kit.ResultDryRun, string(v))
		return nil
	}
	if err := kit.AllowWrite("deskdisposition", *repo, *pr); err != nil {
		return err
	}
	if err := gh("label", "list", "-R", *repo, "--search", v.Label(), "--limit", "5"); err != nil {
		return kit.Unverifiable("set: cannot read the repo's labels", err)
	}
	_ = gh("label", "create", v.Label(), "-R", *repo,
		"--description", "worker disposition record: "+string(v)+" (see desk-disposition marker comment)", "--color", "BFD4F2")
	if err := gh("pr", "edit", fmt.Sprint(*pr), "-R", *repo, "--add-label", v.Label()); err != nil {
		audit(kit.ResultUnverifiable, "add-label: "+err.Error())
		return kit.Unverifiable("set: cannot add "+v.Label(), err)
	}
	body, err := stage(rec.Marker())
	if err != nil {
		return kit.Unverifiable("set: cannot stage the record body", err)
	}
	defer os.Remove(body)
	if err := gh("pr", "comment", fmt.Sprint(*pr), "-R", *repo, "--body-file", body); err != nil {
		audit(kit.ResultUnverifiable, "comment: "+err.Error())
		return kit.Unverifiable("set: label applied but the record comment failed — re-run to repair", err)
	}
	audit(kit.ResultOK, string(v))
	fmt.Printf("recorded: %s on %s (evidence %s)\n", v, at, rec.Evidence)
	fmt.Println("Only visible markers from roster-pinned accounts count. A marker from an unlisted writer is ignored on the next pass.")
	fmt.Println("queued for deskclose — this tool does not close PRs")
	return nil
}

func stage(body string) (path string, err error) {
	f, err := os.CreateTemp("", "desk-disposition-*.md")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.WriteString(body); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// gh writes under the caller's own gh login, as this command always has.
func gh(args ...string) error {
	cmd := exec.Command("gh", args...)
	var errs bytes.Buffer
	cmd.Stderr = &errs
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gh %s: %w (%s)", strings.Join(args, " "), err, kit.StripControl(strings.TrimSpace(errs.String())))
	}
	return nil
}

func read(args []string) error {
	fs := flag.NewFlagSet("read", flag.ContinueOnError)
	repo := fs.String("R", "", "owner/repo")
	pr := fs.Int("pr", 0, "pull request number")
	asJSON := fs.Bool("json", false, "emit the record as JSON")
	if err := parse(fs, args); err != nil {
		return err
	}
	r, readErr := record(*repo, *pr, false)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(struct {
			Repo string `json:"repo"`
			PR   int    `json:"pr"`
			change.DispositionRead
			DispatchEligible bool `json:"dispatchEligible"`
		}{*repo, *pr, r, r.DispatchEligible()}); err != nil {
			return kit.Unverifiable("read: cannot encode", err)
		}
	} else {
		fmt.Printf("%s#%d\t%s\t%s\tdispatch-eligible=%t\n", *repo, *pr, r.State, r.Record.Verdict, r.DispatchEligible())
		if r.Record.Evidence != "" {
			fmt.Printf("evidence: %s (recorded %s by %s)\n", r.Record.Evidence, r.Record.RecordedAt, r.Record.RecordedBy)
		}
		if r.Reason != "" {
			fmt.Printf("note: %s\n", r.Reason)
		}
	}
	if r.State == change.CouldNotCheck {
		return kit.Unverifiable("read: could-not-check", readErr)
	}
	return nil
}

func sweep(args []string) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	repo := fs.String("R", "", "owner/repo")
	limit := fs.Int("limit", 100, "max open changes to print (also clipped by the forge read's own page cap)")
	eligibleOnly := fs.Bool("eligible-only", false, "print only PRs the orphan sweep may dispatch")
	if err := parse(fs, args); err != nil {
		return err
	}
	f, res, err := open(*repo)
	var open *forge.OpenChanges
	if err == nil {
		open, err = f.ListOpenChanges(res.Repo)
	}
	return printSweep(*repo, open, err, *limit, *eligibleOnly)
}

func printSweep(repo string, open *forge.OpenChanges, err error, limit int, eligibleOnly bool) error {
	if err == nil && open == nil {
		err = kit.Unverifiable("sweep: the forge returned no open-change result", nil)
	}
	if err != nil {
		fmt.Printf("could-not-check\t%s\topen-change list read failed — this repo's queue is UNKNOWN, not empty\n", repo)
		return kit.Unverifiable("sweep: could-not-check for "+repo, err)
	}
	rows, cut, why := open.Changes, open.TruncatedAtCap, fmt.Sprintf("the forge read's page cap (%d)", open.Cap)
	if limit > 0 && len(rows) > limit {
		rows, cut, why = rows[:limit], true, fmt.Sprintf("--limit %d", limit)
	}
	if cut {
		fmt.Fprintf(os.Stderr, "%s: sweep returned %d results at %s — treat as POSSIBLY TRUNCATED "+
			"and widen the limit rather than claiming this is the whole queue\n", repo, len(rows), why)
	}
	for _, c := range rows {
		if r := change.ReadDispositionLabels(c.Labels, nil); !eligibleOnly || r.DispatchEligible() {
			fmt.Printf("%d\t%s\t%s\t%t\t%s\n", c.Number, r.State, r.Record.Verdict, r.DispatchEligible(), kit.StripControl(c.Title))
		}
	}
	return nil
}
