package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/itemref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

const (
	skipped      = "not-planned"
	triageMarker = "<!-- desk-triage v1 -->"
)

// triaged is the close of an issue that no change will fix.
type triaged struct {
	*act
	disposition, decision string
	tracker               *itemref.Ref
}

func runTriage(args []string) error {
	c := newCall(triage)
	disposition := c.String("disposition", "",
		"the triage disposition: "+skipped+" (a research-says-skip close, authorized by a "+
			"trusted disposition marker on the issue) | "+humanDecided+" (a recorded human "+
			"decision, authorized by the human's ruling comment on the issue via --decision)")
	tracker := c.String("tracker", "",
		"the EXISTING item recording where residual or decided work lives "+
			"(N | #N | !N | owner/repo#N | owner/repo!N | web URL); verified present, never an authority")
	decision := c.String("decision", "",
		humanDecided+" only: permalink to the human's ruling comment ON this issue, on the forge, "+
			"host and project serving it ("+itemref.CommentForms+") — fetched and its author verified")
	if err := c.item(args); err != nil {
		return err
	}
	t := triaged{act: c.act(), disposition: strings.TrimSpace(*disposition), decision: strings.TrimSpace(*decision)}
	named := strings.TrimSpace(*tracker)
	known := []string{skipped, humanDecided}
	switch {
	case c.kind == kit.TargetChange:
		return kit.Refusedf("refused: %s closes an ISSUE, and the item was stated as a change (`!N` / --kind mr). "+
			"A pull request is not a triage target; state the issue (--kind issue) or omit the kind.", triage)
	case t.disposition == "":
		return kit.Refusedf("refused: %s requires --disposition {%s}", triage, strings.Join(known, "|"))
	case !slices.Contains(known, t.disposition):
		return kit.Refusedf("refused: %s --disposition %q is not a disposition this lane records; the set is CLOSED: %s",
			triage, kit.StripControl(t.disposition), strings.Join(known, " | "))
	case t.disposition == skipped && t.decision != "":
		return kit.Refusedf("refused: --decision is only for --disposition %s (the human's ruling comment). A not-planned "+
			"close is authorized by the trusted disposition marker on the issue, not a decision link.", humanDecided)
	case t.disposition == humanDecided && t.decision == "":
		return kit.Refusedf("refused: --disposition %s requires --decision <url> — the human's ruling comment ON this "+
			"issue, fetched and author-verified. A signed rulings register is a blanket grant, not a "+
			"decision about this issue.", humanDecided)
	case t.disposition == humanDecided && named == "":
		return kit.Refusedf("refused: --disposition %s requires --tracker <ref> — the recorded-decision close must NAME "+
			"the existing brief, PR or issue carrying the remaining work.", humanDecided)
	}
	if named != "" {
		r, err := resolve(c.repo, named, "")
		if err != nil {
			return err
		}
		t.tracker = &r
	}
	return t.run()
}

func (t triaged) run() error {
	it, err := t.read()
	if err != nil {
		return err
	}
	if it.IsPullRequest {
		return t.fail(kit.Refusedf("refused: %s#%d is a pull request, not an issue. %s is the intake front door's ISSUE exit; "+
			"a PR is retired through the superseded / review-request / self-withdraw lanes, on a recorded "+
			"finding, never as a plain triage skip.", t.repo, t.number, triage))
	}
	t.kind = kit.TargetIssue
	if it.closed() {
		t.noop(alreadyClosed, "already closed")
		return nil
	}
	source, rul, err := t.authority(it)
	if err != nil {
		return t.fail(err)
	}
	prose := t.body(source)
	body, status := prose, ""
	var record []byte
	if rul != nil {
		if record, status, err = t.record(it, *rul); err != nil {
			return t.fail(err)
		}
		if record != nil {
			body += "\n" + ruling.RecordBlock(record) + "\n"
		}
	}
	if t.dry {
		t.dryRun(status, "%s\tdisposition=%s", triage, t.disposition)
		if on := it.pending(); len(on) > 0 {
			if _, err := fmt.Printf("labels: %s -> human-decided before close\n", strings.Join(on, ", ")); err != nil {
				return fmt.Errorf("write decision label preview: %w", err)
			}
		}
		t.say("%s", body)
		return nil
	}
	if len(it.pending()) > 0 {
		if err := t.moveLabels(it); err != nil {
			return t.fail(err)
		}
	}
	onForge := record != nil
	if err := t.write("", func() error {
		err := t.comment(body)
		if onForge && outboundRefused(err) {
			onForge = false
			err = t.comment(prose)
		}
		return err
	}); err != nil {
		return err
	}
	t.log(kit.ResultOK, "posted the pre-close comment")
	if err := t.close(notPlanned); err != nil {
		return err
	}
	if record != nil {
		status = keepRecord(record, onForge)
	}
	t.log(kit.ResultOK, joined(fmt.Sprintf("closed as %s via lane %s (disposition %s, %s)", notPlanned, triage, t.disposition,
		kit.StripControl(source)), status))
	t.say("closed\t%s\t%s\tdisposition=%s\treason=%s", t.shown(), triage, t.disposition, notPlanned)
	return nil
}

func (t triaged) body(source string) string {
	why := "This close propagates the human's own recorded decision ON this issue (fetched and " +
		"author-verified, cited above), not a judgement by the tool that performed it — the tracker " +
		"carrying the remaining work is named above. If it is wrong, reopen it.\n"
	if t.disposition == skipped {
		why = "This is a triage skip — research concluded no brief follows, and a roster-trusted " +
			"disposition record on this issue authorizes the close. Nothing here is irreversible: reopen it " +
			"if the disposition is wrong; the record and any tracker are named above so it is auditable.\n"
	}
	return fmt.Sprintf("Closing via the **%s** lane (disposition: **%s**).\n\n- State reason: %s\n- Authorization: %s\n\n%s",
		triage, t.disposition, notPlanned, kit.StripControl(source), why)
}

// authority finds what allows the close, and the human's ruling when that is what does.
func (t triaged) authority(it item) (source string, rul *forge.Comment, err error) {
	if t.disposition == skipped {
		if err = refuseDecision(t.repo, it); err == nil {
			source, err = t.marker()
		}
	} else {
		if err = t.reserved(it); err == nil {
			source, rul, err = t.ruling()
		}
	}
	if err != nil || t.tracker == nil {
		return source, rul, err
	}
	if _, err := fetch(t.tracker.Repo, t.tracker.Number, t.tracker.Kind); err != nil {
		return "", nil, kit.Unverifiablef(err, "could-not-check: --tracker %s could not be confirmed to exist — a triage close names an EXISTING "+
			"item as where residual/decided work lives, never an unverified reference", t.tracker)
	}
	return source + "; tracker " + t.tracker.String() + " (verified present)", rul, nil
}

func (t triaged) reserved(it item) error {
	if len(it.pending()) == 0 && !it.has(humanDecided) {
		return nil
	}
	if it.has(kit.VerifyGateLabel) || it.has("human-only") {
		return kit.Refused("refused: this issue reserves closure for its human sign-off")
	}
	if r := t.tracker; r != nil && strings.EqualFold(r.Repo, t.repo) && r.Number == t.number && r.Kind != kit.TargetChange {
		return kit.Refused("refused: the decision issue cannot be its own continuing tracker")
	}
	return nil
}

func (t triaged) marker() (string, error) {
	f, repo, err := open(t.repo)
	if err != nil {
		return "", err
	}
	comments, err := f.ListCommentsTyped(repo, t.number, kit.TargetIssue)
	if err != nil {
		return "", kit.Unverifiablef(err, "could-not-check: cannot read the comments on %s#%d to find a triage disposition record "+
			"(%s) — an unreadable thread is not an absent record, so the close is refused", t.repo, t.number, triageMarker)
	}
	why := "no " + triageMarker + " marker comment is present"
	for _, c := range comments {
		if c.Minimized || !strings.Contains(c.Body, triageMarker) {
			continue
		}
		if !kit.TrustedAuthorID(c.Author.Login, c.Author.ID) {
			why = "the only " + triageMarker + " marker present is authored by an untrusted account (or is minimized)"
			continue
		}
		url := c.URL
		if url == "" {
			url = fmt.Sprintf("%s#%d", t.repo, t.number)
		}
		return fmt.Sprintf("recorded triage disposition %s (marker by %s, verified trusted)", kit.StripControl(url), kit.StripControl(c.Author.Login)), nil
	}
	return "", kit.Refusedf("refused: %s#%d has no triage disposition record authorizing a not-planned close — %s. A not-planned "+
		"close is authorized ONLY by a %s marker comment from a roster-trusted account; --tracker names "+
		"residual work but never substitutes for the record. Record the disposition first.", t.repo, t.number, why, triageMarker)
}

func (t triaged) ruling() (string, *forge.Comment, error) {
	link, err := itemref.ParseComment(t.decision)
	if err != nil {
		return "", nil, kit.Refused("refused: --decision must be a comment permalink (" + itemref.CommentForms + ") naming " +
			"the human's ruling comment on this issue — a link to a thread is not an authorization. " +
			"Reading the link: " + strings.TrimPrefix(err.Error(), "refused: "))
	}
	if !strings.EqualFold(link.Item.Repo, t.repo) || link.Item.Number != t.number ||
		link.Forge == kit.ForgeGitLab && link.Item.Kind != kit.TargetIssue {
		return "", nil, kit.Refusedf("refused: --decision names a comment on %s, but the close targets %s — the recorded human "+
			"decision must be ON the issue being closed, never a ruling from elsewhere reused here.", shownLink(link), t.shown())
	}
	c, err := readComment(link, t.decision, kit.TargetIssue)
	if err == nil {
		err = requireHuman(c, "the recorded human decision (--decision)")
	}
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("recorded human decision %s (by %s, verified blessing authority)", kit.StripControl(c.URL), kit.StripControl(c.Author.Login)), &c, nil
}

// record composes the decision record. An issue from the decision queue must have one, and its answer must stand.
func (t triaged) record(it item, rul forge.Comment) (line []byte, status string, err error) {
	history, err := t.queueHistory(it)
	if err != nil {
		return nil, "", err
	}
	line, status, err = t.compose(it, rul, history)
	if err == nil && history != nil && line == nil {
		err = kit.Unverifiable("could-not-check queued decision: "+status, nil)
	}
	return line, status, err
}

func (t triaged) compose(it item, rul forge.Comment, history *forge.LabelHistory) (line []byte, status string, err error) {
	without := func(why string) ([]byte, string, error) { return nil, "decision-record: " + why, nil }
	f, repo, err := open(t.repo)
	if err != nil {
		return without("unrecorded (forge unresolved)")
	}
	comments, err := f.ListCommentsTyped(repo, t.number, kit.TargetIssue)
	if err != nil {
		return without("unrecorded (comment thread unreadable)")
	}
	at := ruling.IndexOf(comments, rul)
	if at < 0 {
		return without("unrecorded (the ruling is not in the re-read thread)")
	}
	c := ruling.Case{Repo: t.repo, Issue: t.number, Body: it.Body, CreatedAt: it.CreatedAt, Comments: comments, Ruling: rul, Now: time.Now()}
	if t.tracker != nil {
		c.Tracker = t.tracker.String()
	}
	if events, err := f.IssueTrustEvents(repo, t.number); err == nil && events != nil && events.BodyHistoryKnown {
		c.BodyEditKnown = true
		if !events.BodyEdited.IsZero() {
			c.BodyEditedAt = events.BodyEdited.UTC().Format(time.RFC3339)
		}
	}
	record := ruling.Compose(c)
	if history != nil {
		if err := requireOwnAnswer(it, rul, comments, at, record); err != nil {
			return nil, "", err
		}
		if err := t.requireLatestRound(f, repo, record.RuledAt, history); err != nil {
			return nil, "", err
		}
	}
	if line, err = record.Encode(); err != nil {
		var bad *ruling.InvalidRecord
		if errors.As(err, &bad) {
			return without("invalid (" + bad.Field + ")")
		}
		return without("invalid (encoding)")
	}
	return line, "decision-record: forge copy in the close comment", nil
}

// keepRecord adds the record to the local file, and says which copies of it exist.
func keepRecord(line []byte, onForge bool) string {
	err := ruling.AppendRecord(line)
	why, status := "", ""
	if err != nil {
		why = kit.StripControl(err.Error())
	}
	switch {
	case err == nil && onForge:
		return "decision-record: forge+local"
	case err == nil:
		return "decision-record: local only (the outbound check refused the block)"
	case onForge:
		status = "decision-record: local-unwritten (" + why + "; the close comment's block holds the record)"
	default:
		status = "decision-record: unrecorded (the outbound check refused the block; local-unwritten) (" + why + ")"
	}
	fmt.Fprintln(os.Stderr, "deskclose: "+status)
	return status
}
