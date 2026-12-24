package main

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/loop"
	"github.com/medici-finance/assay/rebuild/internal/repair"
)

const (
	kindBrief  = "brief"
	kindIssue  = "issue"
	kindResume = "resume"
	kindRework = "rework"
)

// item is a piece of work to hand to a worker.
type item struct {
	id, kind, sha string
	brief         brief
	scopes        loop.Scoped
	repo          string // of an issue
	number        int    // of the issue, or of the pull request to resume
	title         string
	findings      string
	owed          *repair.Obligation
}

func (it item) class() string {
	if it.kind == kindResume || it.kind == kindRework {
		return it.kind
	}
	return "fresh"
}

func is(field, want string) bool { return strings.EqualFold(strings.TrimSpace(field), want) }

func (it item) tier() string {
	if is(it.brief.execTier, "strong") || it.kind != kindResume && is(it.brief.effort, "S") {
		return "session"
	}
	return "cheap"
}

// prompt is the instruction for the worker. show turns the text of a repair, which others wrote, into what may be printed.
func (it item) prompt(show func(string) string) string {
	var b strings.Builder
	switch {
	case it.kind == kindResume:
		fmt.Fprintf(&b, "RESUME PR #%d (tier=%s) — finish started work; resume takes priority over fresh dispatch.\n\n"+
			"Open findings to work:\n%s\n\n", it.number, it.tier(), it.findings)
	case it.owed != nil:
		it.repairPrompt(&b, show)
	case it.kind == kindIssue:
		fmt.Fprintf(&b, "IMPLEMENT ISSUE %[1]s#%[2]d (tier=%[3]s) — addressed to:worker inbox item; the issue is the task.\n\n"+
			"Issue: %[1]s#%[2]d (title, display only: %[4]q)\nTarget repo: %[1]s\nDispatch key: %[5]s (PR trailer `Issue: #%[2]d`)\n"+
			"Target SHA (merged main to branch from): %[6]s\n\n", it.repo, it.number, it.tier(), it.title, it.id, it.sha)
	default:
		fmt.Fprintf(&b, "IMPLEMENT %s (tier=%s)\n\nBrief: %s\nTarget SHA (merged main to branch from): %s\n\n", it.id, it.tier(), it.brief.path, it.sha)
	}
	rules := []string{homeWorktree, offline, securityGate, noEvasion, workflow}
	if is(it.brief.execTier, "strong") {
		rules = append([]string{pickupStop}, rules...)
	}
	b.WriteString(strings.Join(rules, "\n\n") + "\n\n")
	if is(it.brief.gate, "human") {
		b.WriteString(gateHuman + "\n")
	}
	return b.String()
}

func (it item) repairPrompt(b *strings.Builder, show func(string) string) {
	o, id := it.owed, show(it.id)
	fmt.Fprintf(b, "REPAIR OBLIGATION %s (tier=%s) — a failed verification owes a durable repair; resume takes priority over fresh dispatch.\n\n",
		id, it.tier())
	for _, f := range []struct{ label, value string }{
		{"Brief: ", o.Brief}, {"Brief file: ", it.brief.path},
		{"Deliverable repo (the fix lands HERE, resolved from the obligation): ", o.Repo},
		{"Failing Verify row(s): ", repair.Joined(o.Rows)}, {"Source failure receipt: ", o.ReceiptID},
		{"Reproduction:\n│ ", o.Reproduction}, {"Expected behaviour:\n│ ", o.Expected},
	} {
		if v := strings.TrimSpace(show(f.value)); v != "" {
			fmt.Fprintf(b, "%s%s\n", f.label, v)
		}
	}
	original := strings.TrimSpace(show(o.OriginalPR))
	if branch := o.FollowUpBranch(); branch != "" {
		fmt.Fprintf(b, "\nThe original deliverable PR %s has MERGED — immutable history. Do NOT resume or push that branch. "+
			"Open a FRESH follow-up branch: %s\n", original, show(branch))
	} else if original != "" {
		fmt.Fprintf(b, "\nThe original deliverable PR is %s (not merged): continue it if it is still open, else open a repair PR.\n", original)
	}
	fmt.Fprintf(b, "\nCarry this obligation id (%s) on your dispatch claim and in your PR workpad; it is the durable key a replacement "+
		"worker resumes on. Your repair does NOT close the obligation — only an INDEPENDENT reverification at the repaired revision "+
		"resolves it.\n\n", id)
}
