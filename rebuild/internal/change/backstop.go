package change

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Backstop reads what the forge says of a pull request just after it was marked ready, and returns it to draft when
// the forge would not merge it.
type Backstop struct {
	Forge  forge.Forge
	Repo   forge.Repo
	Number int
	NodeID string
	Head   string
}

const (
	backstopLimit = 30 * time.Second
	backstopEvery = 3 * time.Second

	requirementLead = "Requirement not met: "
	revertOpen      = "<!-- assay:ready-backstop-revert "
	revertClose     = " -->"
	maxReverts      = 3
)

func (b Backstop) comment(body string) error {
	_, err := b.Forge.PostCommentTyped(b.Repo, b.Number, kit.TargetChange, body)
	return err
}

func untilNewline(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

// wait sleeps until the next read, unless that would be after the deadline.
func wait(deadline time.Time) bool {
	if time.Now().Add(backstopEvery).After(deadline) {
		return false
	}
	time.Sleep(backstopEvery)
	return true
}

// Run gives a notice to print when the state could not be checked, and an error when the pull request was returned to
// draft or should have been.
func (b Backstop) Run() (notice string, err error) {
	deadline := time.Now().Add(backstopLimit)
	var state string
	var draft bool
	for {
		var pr *forge.PullRequest
		if pr, err = b.Forge.GetPullRequest(b.Repo, b.Number); err == nil {
			state, draft = strings.ToUpper(strings.TrimSpace(pr.MergeStateStatus)), pr.Draft
			if !draft && state != "UNKNOWN" && state != "DRAFT" {
				break
			}
		}
		if !wait(deadline) {
			break
		}
	}
	bound := " when the " + backstopLimit.String() + " bound ran out"
	why := ""
	switch {
	case err != nil:
		why = "the merge state could not be read (" + untilNewline(err) + ")"
	case draft:
		why = "the change still read as a draft (merge state " + state + ")" + bound
	case slices.Contains([]string{"CLEAN", "HAS_HOOKS", "UNSTABLE", "BEHIND"}, state):
		return "", nil
	case state == "DIRTY":
		return "", b.revert(state, []forge.Unmet{{Cause: forge.CauseMergeable}})
	case state == "BLOCKED":
		unmet, unsettled := b.unmet(deadline)
		if len(unmet) > 0 {
			return "", b.revert(state, unmet)
		}
		why = "the forge reported BLOCKED, which GitHub computes for the reading identity, and every " +
			"merge requirement the check reads is met (no merge conflict, the review decision, the required " +
			"checks at the head); a rule outside those may still hold the merge"
		if unsettled {
			why = "the forge reported BLOCKED, which GitHub computes for the reading identity, and it had " +
				"still not computed whether the change merges cleanly (mergeable UNKNOWN)" + bound +
				"; every other merge requirement the check reads is met"
		}
	case state == "":
		why = "the forge served no merge state for the change"
	case state == "UNKNOWN" || state == "DRAFT":
		why = "the merge state was still " + state + bound
	default:
		why = "the forge reported a merge state this check does not recognise (" + state + ")"
	}
	notice = fmt.Sprintf("could-not-verify: %s#%d stays ready, but its merge verdict could not be checked after the flip: %s.",
		b.Repo.Slug(), b.Number, why)
	if err := b.comment(fmt.Sprintf("Could not check the forge's merge verdict after this change was marked ready, at head "+
		"`%s`: %s.\n\nThe change stays ready. Confirm by hand that the forge reports it mergeable.", b.Head, why)); err != nil {
		notice += fmt.Sprintf(" The could-not-check comment could not be posted: %s.", untilNewline(err))
	}
	return notice, nil
}

// unmet reads the requirements that every reader sees alike. While the forge has not worked out whether the change
// merges, it reads again; at the end that one is left out and reported as unsettled.
func (b Backstop) unmet(deadline time.Time) (unmet []forge.Unmet, unsettled bool) {
	for {
		req, err := b.Forge.MergeRequirements(b.Repo, b.Number)
		if err != nil {
			return []forge.Unmet{{Cause: forge.CauseUnreadable, Line: "the merge requirements could not be read (" + untilNewline(err) + ")"}}, false
		}
		if req != nil && req.HeadSHA != "" && b.Head != "" && !strings.EqualFold(req.HeadSHA, b.Head) {
			return []forge.Unmet{{Cause: forge.CauseUnreadable,
				Line: fmt.Sprintf("the merge requirements were read for head %s, not the flipped head", req.HeadSHA)}}, false
		}
		if !req.Unsettled() {
			return req.Unmet(), false
		}
		if !wait(deadline) {
			return slices.DeleteFunc(req.Unmet(), func(u forge.Unmet) bool { return u.Cause == forge.CauseMergeable }), true
		}
	}
}

func unmetLines(unmet []forge.Unmet) (lines []string) {
	for _, u := range unmet {
		if u.Line != "" {
			lines = append(lines, u.Line)
		}
	}
	return lines
}

func (b Backstop) revert(state string, unmet []forge.Unmet) error {
	change := fmt.Sprintf("%s#%d", b.Repo.Slug(), b.Number)
	lines, because, listed := unmetLines(unmet), "", ""
	if len(lines) > 0 {
		because = " (" + strings.Join(lines, "; ") + ")"
		for _, l := range lines {
			listed += requirementLead + l + ".\n"
		}
		listed += "\n"
	}
	var causes []string
	for _, u := range unmet {
		if !slices.Contains(causes, u.Cause) {
			causes = append(causes, u.Cause)
		}
	}
	if err := b.Forge.ConvertToDraft(b.NodeID); err != nil {
		return kit.Unverifiable(fmt.Sprintf("the ready flip on %s was NOT reverted: the forge reports merge state %s at %s%s, and "+
			"converting the change back to draft failed (%s). The change is READY but not mergeable "+
			"per the forge; return it to draft by hand. Nothing was retried.", change, state, b.Head, because, untilNewline(err)), err)
	}
	msg := fmt.Sprintf("the ready flip on %s was reverted because the forge disagrees: its merge "+
		"state is %s at %s%s, so the change is a draft again", change, state, b.Head, because)
	if err := b.comment(fmt.Sprintf("Returned to draft by the post-flip check: right after this change was marked ready, "+
		"the forge reported its merge state as `%s` at head `%s`.\n\n%s"+
		"Ready means mergeable per the forge, so the flip was reverted. The ready verb's own checks had "+
		"passed, which means they and the forge's merge verdict disagree; the merge state names what the "+
		"forge still requires. Neither deskflip nor deskpost ready will flip this head again while that cause "+
		"holds; a fresh read showing it no longer holds, or a new head, clears that."+
		"\n\n%shead=%s cause=%s%s", state, b.Head, listed, revertOpen, norm(b.Head), strings.Join(causes, ","), revertClose)); err != nil {
		msg += fmt.Sprintf(" (the explaining comment could not be posted: %s)", untilNewline(err))
	}
	return kit.Refused(msg)
}

// revertNote is a comment by which an earlier run returned a head to draft. An old one records no causes.
type revertNote struct {
	at       string
	causes   []string
	recorded bool
}

func revertsAt(comments []forge.Comment, head string) (out []revertNote) {
	for _, c := range comments {
		n, ok := readRevert(c.Body, norm(head))
		if !ok || !kit.TrustedAuthor(c.Author.Login) || namesOnlyState(c.Body) {
			continue
		}
		if n.at = c.URL; n.at == "" {
			n.at = fmt.Sprintf("comment %d", c.DatabaseID)
		}
		out = append(out, n)
	}
	return out
}

func readRevert(body, head string) (n revertNote, ok bool) {
	for line := range strings.SplitSeq(body, "\n") {
		rest, opened := strings.CutPrefix(strings.TrimSpace(line), revertOpen)
		rest, closed := strings.CutSuffix(rest, revertClose)
		f := strings.Fields(rest)
		if !opened || !closed || len(f) < 1 || len(f) > 2 || head == "" || f[0] != "head="+head {
			continue
		}
		if len(f) == 1 {
			return revertNote{}, true
		}
		if causes, ok := strings.CutPrefix(f[1], "cause="); ok {
			return revertNote{causes: strings.Split(causes, ","), recorded: true}, true
		}
	}
	return n, false
}

// namesOnlyState reports a revert that an early release made for BLOCKED alone, which depends on who reads it.
func namesOnlyState(body string) bool {
	_, rest, _ := strings.Cut(body, "reported its merge state as `")
	state, _, ok := strings.Cut(rest, "`")
	if !ok || strings.ToUpper(strings.TrimSpace(state)) != "BLOCKED" {
		return false
	}
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), requirementLead) {
			return false
		}
	}
	return true
}

// RevertStands reports whether an earlier return to draft still holds a head, and why or why not. shown is the head as
// the caller prints it. With no such return it gives "".
func (b Backstop) RevertStands(comments []forge.Comment, shown string) (reason string, held bool) {
	reverts := revertsAt(comments, b.Head)
	if len(reverts) == 0 {
		return "", false
	}
	hold := func(n revertNote, why string) (string, bool) {
		return fmt.Sprintf("the post-flip check already returned PR #%d to draft at %s (%s)%s A new head clears this condition.",
			b.Number, shown, n.at, why), true
	}
	if n := len(reverts); n >= maxReverts {
		return hold(reverts[n-1], fmt.Sprintf(", %d times at this head: each re-flip followed a read showing the recorded cause "+
			"cleared and was reverted again, so no re-read clears it now.", n))
	}
	req, err := b.Forge.MergeRequirements(b.Repo, b.Number)
	const fresh = ", and the fresh merge-requirement read "
	switch {
	case err != nil:
		return hold(reverts[0], fresh+"that could show its cause cleared failed ("+untilNewline(err)+"), so it still holds.")
	case req == nil:
		return hold(reverts[0], fresh+"that could show its cause cleared returned nothing, so it still holds.")
	case norm(req.HeadSHA) != norm(b.Head):
		return hold(reverts[0], fresh+fmt.Sprintf("describes head %q, not this one, so it still holds.", req.HeadSHA))
	}
	unmet := req.Unmet()
	var cleared []string
	for _, n := range reverts {
		if why := n.stands(unmet); why != "" {
			return hold(n, ": "+why+", so flipping it again would be reverted again.")
		}
		if n.recorded {
			cleared = append(cleared, "cause "+strings.Join(n.causes, ",")+", which no longer holds")
		} else {
			cleared = append(cleared, "no recorded cause, and every merge requirement now reads met")
		}
	}
	return fmt.Sprintf("the post-flip check returned PR #%d to draft at %s for %s; a fresh merge-requirement "+
		"read shows that cleared, so the revert no longer holds this head", b.Number, shown, strings.Join(cleared, "; ")), false
}

var knownCauses = []string{forge.CauseMergeable, forge.CauseReview, forge.CauseChecks, forge.CauseRules, forge.CauseCoverage, forge.CauseUnreadable}

func (n revertNote) stands(unmet []forge.Unmet) string {
	for _, c := range n.causes {
		if !slices.Contains(knownCauses, c) {
			return fmt.Sprintf("its marker records a cause this release does not recognise (%q), so it cannot be shown to have cleared", c)
		}
	}
	lead := "the cause it recorded still holds: "
	if !n.recorded || slices.Contains(n.causes, forge.CauseUnreadable) {
		lead = "its marker records no cause (it predates recorded causes)"
		if n.recorded {
			lead = "it was reverted because the merge requirements could not be read"
		}
		lead += ", so it clears only on a fresh read showing every merge requirement met, and the read shows: "
	} else {
		unmet = slices.DeleteFunc(slices.Clone(unmet), func(u forge.Unmet) bool { return !slices.Contains(n.causes, u.Cause) })
	}
	if len(unmet) == 0 {
		return ""
	}
	return lead + strings.Join(unmetLines(unmet), "; ")
}
