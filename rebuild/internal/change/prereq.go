package change

import (
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

var clearedPrereq = markLine("Cleared-Prereq", anyText)

// Prereq is something outside the change that a rejection waits for: Object names it.
type Prereq struct{ ID, Object string }

// PrereqState is what the forge says of a Prereq now. Ref and At are empty until it is satisfied.
type PrereqState struct {
	Readable bool
	Revoked  bool // no reader reports this yet: a merged change stays merged
	Ref      string
	At       time.Time
}

// PrereqRejection is a rejection that says it waits for such things and nothing else.
type PrereqRejection struct {
	Conditions []Prereq
	review     forge.Review
	head       string
	content    bool
	err        error
}

func ReadPrereqRejection(r forge.Review, head string) *PrereqRejection {
	p := &PrereqRejection{review: r, head: head}
	var findings []Finding
	findings, _, p.err = ParseFindings(r.Body)
	for _, f := range findings {
		switch {
		case !f.Standing(head):
		case f.Blocker == "code-content":
			p.content = true
		case f.Blocker == "external-prerequisite":
			p.Conditions = append(p.Conditions, Prereq{strings.TrimSpace(f.ID), strings.TrimSpace(f.SharedRepair)})
		}
	}
	return p
}

// Stands says why the rejection still blocks the head it was given at, or "". approvals are the reviewer's later
// correctness approvals of that head, securityFailed and openDefect what else its reviews say.
func (p *PrereqRejection) Stands(approvals []forge.Review, now map[string]PrereqState, securityFailed, openDefect bool) string {
	switch {
	case p.err != nil:
		return "the CR's typed finding block is unreadable (" + p.err.Error() + ") — an unreadable declaration is could-not-check, never a clearance"
	case p.content:
		return "the CR declares External-Prereq-Only but its finding block also carries a blocking " +
			"code/content finding — a mixed rejection is never external-prerequisite-only"
	case openDefect:
		return "a blocking code/content finding still stands in the review ledger — mixed findings block; " +
			"only an external-prerequisite-only rejection may clear at an unchanged head"
	case len(p.Conditions) == 0:
		return "the CR declares External-Prereq-Only but enumerates no external-prerequisite blocker in a " +
			"typed finding block — legacy free text cannot qualify"
	case securityFailed:
		return "a standing `Security-Review: fail` is unsatisfied — a security retraction blocks the clearance " +
			"whatever the external prerequisites say"
	case p.head == "":
		return "the same-head exemption requires the CR and the clearing APPROVE at one unchanged head (CR head , approve head )"
	}
	cited := map[string][]string{} // by id: the object, and the ref that satisfies it
	for _, r := range approvals {
		for _, v := range forge.MarkValues(r.Body, clearedPrereq, true) {
			if f := strings.Fields(v); len(f) >= 3 {
				cited[f[0]] = f[1:3]
			}
		}
	}
	for _, c := range p.Conditions {
		if why := c.stands(cited[c.ID], now[c.ID], CommitTime(p.review.SubmittedAt)); why != "" {
			return why
		}
	}
	return ""
}

func (c Prereq) stands(cited []string, now PrereqState, rejected time.Time) string {
	show := func(t time.Time) string {
		if t.IsZero() {
			return "(no time)"
		}
		return t.UTC().Format(time.RFC3339)
	}
	switch {
	case cited == nil:
		return "condition " + c.ID + " is declared but no APPROVE at this head cites `Cleared-Prereq: " + c.ID + " …` — an uncited prerequisite is not cleared"
	case !now.Readable:
		return "no fresh independent evidence could be read for " + c.ID + " (" + c.Object + ") — could-not-check never clears a standing rejection"
	case !strings.EqualFold(c.Object, cited[0]):
		return "the evidence for " + c.ID + " names object " + c.Object + " / cited " + cited[0] +
			", not the declared prerequisite " + c.Object + " — an unrelated object cannot clear it"
	case now.Revoked:
		return "the prerequisite " + c.ID + " (" + c.Object + ") was later revoked — a revocation re-blocks the rejection"
	case now.Ref == "" || now.Ref != cited[1]:
		return "the cited satisfying ref for " + c.ID + " (" + cited[1] + ") does not match the independently observed " + now.Ref + " — wrong revision"
	case rejected.IsZero() || !now.At.After(rejected):
		return "the prerequisite " + c.ID + " was satisfied at " + show(now.At) + ", not AFTER the rejection at " + show(rejected) +
			" — a fact the reviewer already had when they blocked cannot re-verify"
	}
	return ""
}

// OpenDefect reports that the finding blocks of a reviewer's reviews leave a blocking finding about the change's own
// content open, or do not say plainly that they do not. laneOf names the lane that a review speaks for.
func OpenDefect(reviews []forge.Review, laneOf func(body string) string) bool {
	last := map[string]Finding{}
	for _, r := range reviews {
		findings, present, err := ParseFindings(r.Body)
		if err != nil || present && (CheckFindings(r.Body, false) != nil || strings.TrimSpace(r.CommitID) == "") {
			return true
		}
		lane := laneOf(r.Body)
		for _, f := range findings {
			stated := norm(f.Lane)
			resolvedElsewhere := f.Severity == "blocking" && f.State == "resolved" && f.EvidenceHead != "" && f.EvidenceHead != r.CommitID
			if stated != "" && stated != lane || resolvedElsewhere {
				return true
			}
			last[lane+"/"+f.ID] = f
		}
	}
	for _, f := range last {
		if f.Severity == "blocking" && f.Blocker == "code-content" && f.State != "resolved" {
			return true
		}
	}
	return false
}
