package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const toolName = "deskdisposition"

// nowFunc is the clock seam; tests pin it so the recorded date is deterministic.
var nowFunc = time.Now

// requireRepo enforces the allowed-repo set. This tool introduces NO repo list of its
// own: the roster is the single declared source, and an unconfigured roster refuses.
func requireRepo(repo string) error {
	if strings.TrimSpace(repo) == "" {
		return deskkit.Refused("-R <owner/repo> is required")
	}
	if !deskkit.IsAllowedRepo(repo) {
		return deskkit.Refused(fmt.Sprintf("repo %q is outside the desk-tools repo set", deskkit.StripControl(repo)))
	}
	return nil
}

// defaultRecorder is the recorder `set` publishes when --by is empty: the session tag. A
// public target refuses a harness session id, which its reader cannot resolve anyway, so
// there the loop's name stands in for it. The audit row keeps the session tag.
func defaultRecorder(repo string) string {
	who := deskkit.SessionTag()
	if !deskkit.SelfContainApplies(repo) || !deskkit.NamesSession(who) {
		return who
	}
	if loop := strings.TrimSpace(os.Getenv("DESK_LOOP")); loop != "" {
		return loop
	}
	return "unknown"
}

// ---------------------------------------------------------------- set

func cmdSet(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	repo := fs.String("R", "", "owner/repo")
	pr := fs.Int("pr", 0, "pull request number")
	verdict := fs.String("verdict", "", "SUPERSEDED | RESOLVED-ELSEWHERE | NEEDS-REBASE")
	evidence := fs.String("evidence", "", "URL or owner/repo#N of the superseding PR / settling issue")
	by := fs.String("by", "", "who recorded this (default: session tag; on a public repo a session id is replaced by $DESK_LOOP, else \"unknown\")")
	date := fs.String("date", "", "record date YYYY-MM-DD (default: today, UTC)")
	dryRun := fs.Bool("dry-run", false, "validate and read, then stop before the write")
	applyOverride, _ := deskkit.RegisterOutboundOverride(fs, toolName, "set")
	if err := fs.Parse(args); err != nil {
		return deskkit.Refused("set: " + err.Error())
	}
	if err := applyOverride(); err != nil {
		return err
	}
	if err := requireRepo(*repo); err != nil {
		return err
	}
	if *pr <= 0 {
		return deskkit.Refused("set: --pr <N> is required")
	}
	v, err := deskkit.ParseDispositionVerdict(*verdict)
	if err != nil {
		return err
	}
	who := strings.TrimSpace(*by)
	if who == "" {
		who = defaultRecorder(*repo)
	}
	when := strings.TrimSpace(*date)
	if when == "" {
		when = nowFunc().UTC().Format("2006-01-02")
	}
	rec := deskkit.Disposition{Verdict: v, Evidence: strings.TrimSpace(*evidence), RecordedBy: who, RecordedAt: when}
	if err := rec.Validate(); err != nil {
		return err
	}

	// Read the current state first. Idempotency is anchored on the REMOTE, not on the
	// local audit log: this verb is meant to be re-run by every pass over the same PR,
	// and a fresh session with an empty audit log must still no-op.
	existing, readErr := readDispositionViaForge(*repo, *pr, true)
	if deskkit.IsRefused(readErr) {
		return readErr
	}
	if readErr != nil {
		return deskkit.Unverifiable(
			fmt.Sprintf("could-not-check: cannot read %s#%d before writing — refusing to write a "+
				"record whose current state is unknown", *repo, *pr), readErr)
	}
	// Only a matching label and marker form a complete record. A bare
	// NEEDS-REBASE label also has empty evidence and needs repair.
	if existing.State == deskkit.DispositionCheckedFailed && existing.Reason == "" &&
		existing.Record.Verdict == rec.Verdict &&
		existing.Record.Evidence == rec.Evidence {
		fmt.Fprintf(out, "noop: %s#%d already carries %s (%s)\n", *repo, *pr, rec.Verdict, rec.Evidence)
		auditLine(*repo, *pr, "set", deskkit.ResultNoop, string(rec.Verdict))
		return nil
	}

	// The common outbound check, over BOTH writes before the first: `gh` is not the checking
	// Forge, so nothing else runs it, and a refused comment must not leave a label behind.
	body := rec.Marker()
	for _, w := range []deskkit.OutboundWrite{
		{Repo: *repo, Kind: deskkit.OutboundKindLabel, NumberHint: *pr, Fields: []deskkit.OutboundField{
			{Name: "label", Text: v.Label()}, {Name: "description", Text: labelDescription(v)}}},
		{Repo: *repo, Kind: deskkit.OutboundKindComment, NumberHint: *pr, Fields: []deskkit.OutboundField{
			{Name: "body", Text: body}}},
	} {
		if err := deskkit.OutboundCheck(w); err != nil {
			return err
		}
	}

	if *dryRun {
		_, _ = fmt.Fprintf(out, "dry-run: would record %s on %s#%d\n%s\n", rec.Verdict, *repo, *pr, body)
		auditLine(*repo, *pr, "set", deskkit.ResultDryRun, string(rec.Verdict))
		return nil
	}

	// Two outward writes, budgeted as one act: the label and the comment are halves of
	// one record and there is no useful state in which only one was intended.
	if err := deskkit.AllowWrite(toolName, *repo, *pr); err != nil {
		return err
	}

	// LABEL FIRST, comment second. The sweep reads labels; a marker with no label is
	// invisible to it. Ordering the writes this way means a partial failure leaves the
	// PR indexed-but-unevidenced (which `read` reports and a re-run repairs) rather
	// than evidenced-but-unindexed (which the sweep would silently re-dispatch).
	if err := ensureLabel(*repo, v); err != nil {
		return err
	}
	if _, err := gh("pr", "edit", fmt.Sprint(*pr), "-R", *repo, "--add-label", v.Label()); err != nil {
		auditLine(*repo, *pr, "set", deskkit.ResultUnverifiable, "add-label: "+err.Error())
		return deskkit.Unverifiable("set: cannot add "+v.Label(), err)
	}

	f, err := os.CreateTemp("", "desk-disposition-*.md")
	if err != nil {
		return deskkit.Unverifiable("set: cannot stage the record body", err)
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		return deskkit.Unverifiable("set: cannot stage the record body", err)
	}
	f.Close()
	if _, err := gh("pr", "comment", fmt.Sprint(*pr), "-R", *repo, "--body-file", f.Name()); err != nil {
		auditLine(*repo, *pr, "set", deskkit.ResultUnverifiable, "comment: "+err.Error())
		return deskkit.Unverifiable("set: label applied but the record comment failed — re-run to repair", err)
	}

	auditLine(*repo, *pr, "set", deskkit.ResultOK, string(rec.Verdict))
	fmt.Fprintf(out, "recorded: %s on %s#%d (evidence %s)\n", rec.Verdict, *repo, *pr, rec.Evidence)
	_, _ = fmt.Fprintln(out, "Only visible markers from roster-pinned accounts count. A marker from an unlisted writer is ignored on the next pass.")
	fmt.Fprintf(out, "queued for deskclose — this tool does not close PRs\n")
	return nil
}

// ensureLabel creates the disposition label when the repo does not have it yet. A repo
// that has never carried a disposition would otherwise fail every first `set`.
// Failure here is NOT fatal on its own: the add-label call that follows is the real
// gate, and it reports the actionable error.
func ensureLabel(repo string, v deskkit.DispositionVerdict) error {
	if _, err := gh("label", "list", "-R", repo, "--search", v.Label(), "--limit", "5"); err != nil {
		return deskkit.Unverifiable("set: cannot read the repo's labels", err)
	}
	// `label create` is idempotent-enough for this purpose: an existing label makes it
	// exit non-zero, which is why the error is deliberately swallowed. The add-label
	// call is what decides success.
	_, _ = gh("label", "create", v.Label(), "-R", repo,
		"--description", labelDescription(v),
		"--color", "BFD4F2")
	return nil
}

func labelDescription(v deskkit.DispositionVerdict) string {
	return "worker disposition record: " + string(v) + " (see desk-disposition marker comment)"
}

// ---------------------------------------------------------------- read

// readDispositionViaForge reads the complete PR thread for both read and set.
// Filter before parsing so the last visible, roster-authored marker wins.
// The typed thread supplies account IDs, so a missing ID cannot use login-only trust.
func readDispositionViaForge(repo string, pr int, forSet bool) (deskkit.DispositionRead, error) {
	fg, resolution, ferr := forgeForFn(repo)
	if ferr == nil && forSet && resolution.Kind != deskkit.ForgeGitHub {
		ferr = deskkit.Refused("set: the gh writer requires a GitHub change")
	}
	fr := resolution.Repo
	if ferr != nil {
		return deskkit.ReadDisposition(nil, nil, ferr), ferr
	}
	// The disposition record lives on a PR, so the label read names that kind (#6264).
	iss, err := fg.GetIssueTyped(fr, pr, deskkit.TargetChange)
	if err != nil {
		return deskkit.ReadDisposition(nil, nil, err), err
	}
	comments, err := fg.ListCommentsTyped(fr, pr, deskkit.TargetChange)
	if err != nil {
		return deskkit.ReadDisposition(nil, nil, err), err
	}
	bodies := make([]string, 0, len(comments))
	for _, c := range comments {
		if !c.Minimized && c.Author.ID > 0 && deskkit.TrustedAuthorID(c.Author.Login, c.Author.ID) {
			bodies = append(bodies, c.Body)
		}
	}
	return deskkit.ReadDisposition(iss.Labels, bodies, nil), nil
}

func cmdRead(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("read", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	repo := fs.String("R", "", "owner/repo")
	pr := fs.Int("pr", 0, "pull request number")
	asJSON := fs.Bool("json", false, "emit the record as JSON")
	if err := fs.Parse(args); err != nil {
		return deskkit.Refused("read: " + err.Error())
	}
	if err := requireRepo(*repo); err != nil {
		return err
	}
	if *pr <= 0 {
		return deskkit.Refused("read: --pr <N> is required")
	}

	r, readErr := readDispositionViaForge(*repo, *pr, false)

	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(struct {
			Repo string `json:"repo"`
			PR   int    `json:"pr"`
			deskkit.DispositionRead
			DispatchEligible bool `json:"dispatchEligible"`
		}{*repo, *pr, r, r.DispatchEligible()}); err != nil {
			return deskkit.Unverifiable("read: cannot encode", err)
		}
	} else {
		fmt.Fprintf(out, "%s#%d\t%s\t%s\tdispatch-eligible=%t\n", *repo, *pr, r.State, r.Record.Verdict, r.DispatchEligible())
		if r.Record.Evidence != "" {
			fmt.Fprintf(out, "evidence: %s (recorded %s by %s)\n", r.Record.Evidence, r.Record.RecordedAt, r.Record.RecordedBy)
		}
		if r.Reason != "" {
			fmt.Fprintf(out, "note: %s\n", r.Reason)
		}
	}
	if r.State == deskkit.DispositionCouldNotCheck {
		return deskkit.Unverifiable("read: could-not-check", readErr)
	}
	return nil
}

// ---------------------------------------------------------------- sweep

// sweepOpenChanges is the data source `sweep` acts on: the repo's OPEN changes read
// through the RESOLVED forge (ListOpenChanges), never `gh pr list`.
//
// THE DEFECT (#1123). `sweep` shelled `gh pr list -R <owner/name>` whatever forge served
// the repo. On a GitLab project the slug is not a GitHub repository, so the GraphQL call
// came back `Could not resolve to a Repository with the name '<owner/name>'` and the sweep
// reported the whole queue as could-not-check (exit 6) — a GitLab adopter's orphan sweep
// could never look at all. The forge is a property of the REPO, not of the tool, and
// `ListOpenChanges` is the enumerated op that already answers this question on both
// backends: GitHub's open pull requests, GitLab's open merge requests (the degraded shape,
// whose number/title/label fields — the only three this sweep classifies on — are served
// for real). Routing the read there is the same migration deskroster's two display READS
// made: a read under the session's OWN minted token, so no token-custody question is moved
// (`set`'s writes still shell to `gh` under the ambient identity, unchanged).
func sweepOpenChanges(repo string) (*deskkit.OpenChanges, error) {
	fg, resolution, ferr := forgeForFn(repo)
	if ferr != nil {
		return nil, ferr
	}
	return fg.ListOpenChanges(resolution.Repo)
}

func cmdSweep(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	repo := fs.String("R", "", "owner/repo")
	limit := fs.Int("limit", 100, "max open changes to print (also clipped by the forge read's own page cap)")
	eligibleOnly := fs.Bool("eligible-only", false, "print only PRs the orphan sweep may dispatch")
	if err := fs.Parse(args); err != nil {
		return deskkit.Refused("sweep: " + err.Error())
	}
	if err := requireRepo(*repo); err != nil {
		return err
	}

	oc, err := sweepOpenChanges(*repo)
	if err != nil || oc == nil {
		// A sweep that could not look reports could-not-check for the WHOLE repo and
		// exits 6. It must never be read as "this repo has no orphans" — the empty
		// board is the #777 failure this three-state exists to prevent.
		fmt.Fprintf(out, "could-not-check\t%s\topen-change list read failed — this repo's queue is UNKNOWN, not empty\n", *repo)
		if err == nil {
			err = deskkit.Unverifiable("sweep: the forge returned no open-change result", nil)
		}
		return deskkit.Unverifiable("sweep: could-not-check for "+*repo, err)
	}

	// At either cap the page is possibly truncated — the forge's own page ceiling
	// (OpenChanges.TruncatedAtCap) or this verb's --limit. Say so: a sweep that
	// silently truncates reports a short queue as the whole queue (the #80/#79 trap).
	changes := oc.Changes
	truncated, why := oc.TruncatedAtCap, fmt.Sprintf("the forge read's page cap (%d)", oc.Cap)
	advice := "no setting raises it (medici-finance/assay#6041); do not claim"
	if *limit > 0 && len(changes) > *limit {
		changes, truncated, why = changes[:*limit], true, fmt.Sprintf("--limit %d", *limit)
		advice = "widen the limit rather than claiming"
	}
	if truncated {
		fmt.Fprintf(os.Stderr, "%s: sweep returned %d results at %s — treat as POSSIBLY TRUNCATED; "+
			"%s this is the whole queue\n", *repo, len(changes), why, advice)
	}

	for _, ch := range changes {
		r := deskkit.ReadDispositionIndex(ch.Labels, nil)
		if *eligibleOnly && !r.DispatchEligible() {
			continue
		}
		fmt.Fprintf(out, "%d\t%s\t%s\t%t\t%s\n", ch.Number, r.State, r.Record.Verdict,
			r.DispatchEligible(), deskkit.StripControl(ch.Title))
	}
	return nil
}

// ---------------------------------------------------------------- helpers

func auditLine(repo string, pr int, verb, result, detail string) {
	sha, built := deskkit.Version()
	p := pr
	_ = deskkit.Log(deskkit.Entry{
		TS:         nowFunc().UTC().Format(time.RFC3339),
		Tool:       toolName,
		Verb:       verb,
		ArgsDigest: deskkit.ArgsDigest(os.Args[1:]),
		Repo:       repo,
		PR:         &p,
		Result:     result,
		Detail:     deskkit.StripControl(detail),
		SourceSHA:  sha,
		BuiltAt:    built,
		SessionTag: deskkit.SessionTag(),
	})
}
