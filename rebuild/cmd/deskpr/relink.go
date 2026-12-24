package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// relink is a correction of the issue that a pull request links.
type relink struct {
	wanted   bool
	from, to int
	reason   string
	was, now string // the two trailers
}

func (r *relink) check() error {
	if !r.wanted {
		return nil
	}
	r.reason = strings.TrimSpace(r.reason)
	var missing []string
	if r.from <= 0 {
		missing = append(missing, "--relink-from N (the issue number the PR's trailer names now)")
	}
	if r.to <= 0 {
		missing = append(missing, "--relink-to N (the issue number it should name)")
	}
	if r.reason == "" {
		missing = append(missing, "--relink-reason TEXT (why the link is wrong)")
	}
	const maxReason = 500
	switch garble := unprintable(r.reason); {
	case len(missing) > 0:
		return kit.Refused("refused: a link correction names the old number, the new number and a reason, " +
			"all three — missing or invalid: " + strings.Join(missing, "; "))
	case strings.ContainsAny(r.reason, "\r\n"):
		return kit.Refused("refused: --relink-reason must be one line — it is recorded verbatim in the audit comment")
	case garble != "":
		return kit.Refused("refused: --relink-reason carries " + garble + ", which would garble the audit comment " +
			"it is recorded in — write it as plain text")
	case len(r.reason) > maxReason:
		return kit.Refusedf("refused: --relink-reason is %d bytes; keep it to %d", len(r.reason), maxReason)
	}
	return nil
}

func unprintable(s string) string {
	if strings.Contains(s, "<!--") {
		return "an HTML comment opener (<!--)"
	}
	if strings.Contains(s, "`") {
		return "a backtick"
	}
	for _, c := range s {
		if c == '\u2028' || c == '\u2029' || unicode.IsControl(c) {
			return fmt.Sprintf("the control or separator character U+%04X", c)
		}
		if unicode.Is(unicode.Cf, c) {
			return fmt.Sprintf("the invisible format character U+%04X", c)
		}
	}
	return ""
}

func issueLinkOf(body, repo string) (t workref.Trailer, ok bool) {
	t, ok = linkOf(body)
	return t, ok && t.Kind == workref.TrailerIssue && (t.Repo == "" || strings.EqualFold(t.Repo, repo))
}

func (r *relink) checkBody(body, repo string) error {
	if !r.wanted {
		return nil
	}
	t, ok := issueLinkOf(body, repo)
	if !ok {
		return kit.Refused("refused: --relink-* corrects an Issue: or Fixes: link to an issue in this repository; " +
			"the replacement body's trailer is not one")
	}
	if t.Value != strconv.Itoa(r.to) {
		return kit.Refusedf("refused: --relink-to is #%d but the replacement body's trailer is `%s` — "+
			"the flag must name the link the body carries", r.to, t.IssueLink())
	}
	return nil
}

func (r *relink) admit(current, body, repo string) error {
	was, ok := issueLinkOf(current, repo)
	if !ok {
		link, linked := linkLine(current)
		if !linked {
			link = "no link trailer"
		}
		return kit.Refusedf("refused: --relink-from #%d does not match the PR's current trailer (%s) — "+
			"only an Issue: or Fixes: link to an issue in this repository can be corrected", r.from, link)
	}
	now, _ := issueLinkOf(body, repo)
	r.was, r.now = was.IssueLink(), now.IssueLink()
	if was.Value != strconv.Itoa(r.from) {
		hint := "name the number the PR links now"
		if r.was == r.now {
			hint = "the PR already carries the replacement body's link, so the correction has landed; " +
				"re-run without --relink-* if the rest of the body still needs editing"
		}
		return kit.Refusedf("refused: --relink-from #%d does not match the PR's current trailer `%s` — %s", r.from, r.was, hint)
	}
	if r.was == r.now {
		return kit.Refusedf("refused: the replacement body keeps the link `%s` — there is nothing "+
			"for --relink-* to correct; drop the flags", r.was)
	}
	return nil
}

func (r *relink) audit() string {
	return fmt.Sprintf("Link trailer correction by %s: `%s` → `%s`.\n\n"+
		"Reason: `%s`\n\n"+
		"Posted by `deskpr edit --relink-from/--relink-to/--relink-reason` BEFORE the body edit, so the record "+
		"exists for every edit that lands. If the PR body still carries `%[2]s`, the edit did not land. The new "+
		"issue passed the existence, open-state, trust and gate checks.\n", editor(), r.was, r.now, r.reason)
}

// checkRelinkTo admits only an open issue by a trusted or blessed author that waits for no human.
func (a *act) checkRelinkTo(n int) error {
	refuse := func(format string, args ...any) error {
		return kit.Refused(fmt.Sprintf("refused: --relink-to #%d ", n) + fmt.Sprintf(format, args...))
	}
	const notIssue = "is a pull request, not an issue"
	issue, err := a.forge.GetIssueTyped(a.target, n, kit.TargetIssue)
	if err != nil {
		if forge.NotFound(err) {
			return refuse("does not exist in %s", a.repo)
		}
		var de *kit.DeskError
		if errors.As(err, &de) && de.Code == kit.ExitUnverifiable && de.Err == nil && strings.Contains(de.Msg, notIssue) {
			if c, err := a.forge.GetIssueTyped(a.target, n, kit.TargetChange); err == nil && c != nil && c.IsPullRequest {
				return refuse(notIssue)
			}
		}
		return kit.Unverifiable(fmt.Sprintf("cannot read issue #%d (--relink-to)", n), err)
	}
	switch {
	case issue == nil:
		return kit.Unverifiable(fmt.Sprintf("the forge returned no record for issue #%d (--relink-to)", n), nil)
	case issue.IsPullRequest:
		return refuse(notIssue)
	case !strings.EqualFold(strings.TrimSpace(issue.State), "open"):
		return refuse("is %s, not open — a PR links open work", issue.State)
	}
	if !kit.TrustedAuthorID(issue.Author.Login, issue.Author.ID) {
		trust, err := a.forge.IssueTrustEvents(a.target, n)
		if err != nil {
			return kit.Unverifiable(fmt.Sprintf("cannot read trust events for issue #%d (trust gate)", n), err)
		}
		if trust == nil || !trust.Complete || !kit.Blessed(trust.BodyEdited, trust.Events) {
			return refuse("author %q is not a trusted desk identity and the "+
				"issue carries no current blessing (trust gate) — a PR may not be re-pointed at unvetted work", issue.Author.Login)
		}
	}
	why := change.HumanGate(issue.Title, issue.Body, issue.Labels)
	for _, l := range issue.Labels {
		l = strings.ToLower(strings.TrimSpace(l))
		if why == "" && (l == forge.DecisionLegacyPrefix || slices.Contains(change.OneWayLabels, l)) {
			why = "label " + l
		}
	}
	if why == "" && strings.Contains(issue.Body, forge.DecisionGatePrefix+":") {
		why = "a " + forge.DecisionGatePrefix + " marker"
	}
	if why != "" {
		return refuse("is gated (%s) — a desk verb may not re-point a PR at work waiting on a human", why)
	}
	return nil
}
