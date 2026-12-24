package handoff

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type Verdict struct {
	Obligation string `json:"obligation"`
	Subject    string `json:"subject"`
	Outcome    string `json:"outcome"`
	Rule       string `json:"rule,omitempty"`
	Reason     string `json:"reason"`
}

type Report struct {
	Receipt  string    `json:"receipt"`
	Current  bool      `json:"current"` // nothing to reconcile and nothing held
	Findings []Finding `json:"findings"`
	Verdicts []Verdict `json:"verdicts"`
	Outcome  string    `json:"outcome"` // pass, refuse or hold
}

// Has says whether any finding is of the class.
func Has(findings []Finding, class string) bool {
	return slices.ContainsFunc(findings, func(f Finding) bool { return f.Class == class })
}

// Check judges each amendment obligation of a handoff: whether it is bound, applies exactly to the brief as it is now,
// keeps history, and lands under no one's active claim. patches are keyed by digest; the manifest may be nil.
func Check(h *Handoff, m *Manifest, patches map[string][]byte, s *Snapshot) (*Report, error) {
	ix := s.index()
	_, findings, err := ix.recheck(h)
	if err != nil {
		return nil, err
	}
	stale, held := Has(findings, Reconcile), Has(findings, Hold)
	rep := &Report{h.Digest(), !stale && !held, append([]Finding{}, findings...), []Verdict{}, "pass"}
	var mismatch error
	entries := map[string]Binding{}
	if m != nil {
		mismatch = m.of(h)
		for _, e := range m.Entries {
			entries[e.Obligation] = e.Binding
		}
	}
	for _, a := range h.Amendments {
		v := Verdict{Obligation: a.ID, Subject: a.Subject, Outcome: "pass", Reason: "binds, applies and preserves history"}
		switch {
		case stale:
			v.refuse("stale-receipt", "the receipt no longer matches the snapshot; recheck and reconcile before checking amendments")
		case mismatch != nil:
			var e *Error
			errors.As(mismatch, &e)
			v.refuse(e.Rule, "%s", e.Error())
		default:
			b := Binding{Patch: a.Candidate}
			if m != nil {
				b = entries[a.ID]
			}
			ix.judge(&v, a, b, h, rep.Receipt, patches)
		}
		rep.Verdicts = append(rep.Verdicts, v)
	}
	has := func(outcome string) bool {
		return slices.ContainsFunc(rep.Verdicts, func(v Verdict) bool { return v.Outcome == outcome })
	}
	if stale || has("refuse") {
		rep.Outcome = "refuse"
	} else if held || has("hold") {
		rep.Outcome = "hold"
	}
	return rep, nil
}

func (v *Verdict) refuse(rule, format string, a ...any) {
	v.Outcome, v.Rule, v.Reason = "refuse", rule, fmt.Sprintf(format, a...)
}

func (ix *index) judge(v *Verdict, a Amendment, bind Binding, h *Handoff, self string, patches map[string][]byte) {
	if ix.unavailable(a.Subject) {
		v.Outcome, v.Reason = "hold", "the brief's source is unavailable: could-not-check"
		return
	}
	if a.Candidate != nil && bind.Patch != nil && *a.Candidate != *bind.Patch {
		v.refuse("manifest-mismatch", "the obligation's candidate patch and its manifest binding name different patches")
		return
	}
	if why := ix.rival(a, self); why != "" {
		v.refuse("incompatible-delta", "%s", why)
		return
	}
	if why := bind.fault(); why != "" {
		v.refuse(ruleUnbound, "%s", why)
		return
	}
	if bind.FollowUp != nil {
		ix.judgeFollowUp(v, a.Subject, *bind.FollowUp)
		return
	}
	b := ix.briefs[a.Subject]
	if b == nil {
		v.refuse("patch-apply", "%s is not a brief in the snapshot, so no patch can apply to it", a.Subject)
		return
	}
	if b.delivered() {
		target := "a new follow-on brief"
		if to, how := ix.next(b); to != "" {
			target = to + " (" + how + ")"
		}
		v.refuse(ruleUnbound, "%s is delivered with populated Evidence; bind the obligation to %s instead of patching it", b.id, target)
		return
	}
	raw, ok := patches[bind.Patch.Digest]
	if !ok {
		v.refuse("patch-apply", "no patch with digest %s was supplied", bind.Patch.Digest)
		return
	}
	if at := blob(b.raw); !strings.HasPrefix(at, bind.Patch.BaseRevision) {
		v.refuse("patch-apply", "the patch is bound to base %s, but %s is now at %s", bind.Patch.BaseRevision, b.id, at)
		return
	}
	p, err := parsePatch(raw)
	if err == nil && p.newPath != b.path {
		err = fmt.Errorf("the patch changes %s, not %s", escape(p.newPath), escape(b.path))
	}
	var deleted, inserted []int
	if err == nil {
		deleted, inserted, err = p.apply(b.raw)
	}
	if err != nil {
		v.refuse("patch-apply", "%v", err)
	} else if why := rewrites(b, deleted, inserted); why != "" {
		v.refuse("history-rewrite", "%s", why)
	} else if why := ix.claimed(a.Subject, h.ActiveWork); why != "" {
		v.refuse("silent-rebind", "%s", why)
	}
}

func (ix *index) judgeFollowUp(v *Verdict, subject, id string) {
	f, b := ix.briefs[id], ix.briefs[subject]
	how := ""
	switch {
	case f == nil:
	case slices.Contains(f.depends, subject), b != nil && slices.Contains(b.unblocks, id):
		how = "linked follow-on"
	case ix.owns(id):
		how = "unfinished owner"
	}
	switch {
	case f == nil && ix.unavailable(id):
		v.Outcome, v.Reason = "hold", "the follow-up brief's source is unavailable: could-not-check"
	case f == nil:
		v.refuse(ruleUnbound, "follow-up %s is not a brief in the snapshot", id)
	case !f.unfinished():
		v.refuse(ruleUnbound, "follow-up %s is %s, not an unfinished brief that can take the obligation", id, f.lifecycle)
	case how == "":
		v.refuse(ruleUnbound, "follow-up %s is not linked to %s: it neither depends on it nor is unblocked by it, and owns no term; "+
			"bind a linked follow-on or an unfinished owner", id, subject)
	default:
		v.Reason = "routed to follow-up " + id + " (" + how + "); " + subject + " is left unchanged"
	}
}

func (ix *index) owns(id string) bool {
	for _, e := range ix.Edges {
		if e.Edge == "owns" && e.Subject == id {
			return true
		}
	}
	return false
}

func rewrites(b *brief, deleted, inserted []int) string {
	for i, r := range b.regions(lines(b.raw)) {
		for _, d := range deleted {
			if d >= r.from && d < r.to {
				return fmt.Sprintf("the patch removes or rewrites line %d of protected %s history (region %d); "+
					"history is corrected by a new record, never edited", d+1, r.kind, i+1)
			}
		}
		for _, at := range inserted {
			if at > r.from && at < r.to {
				return fmt.Sprintf("the patch inserts inside protected %s history (region %d) before line %d; append after it instead", r.kind, i+1, at+1)
			}
		}
	}
	return ""
}

// claimed finds an active claim on the brief that the handoff neither adjusts, acknowledged, nor cancels.
func (ix *index) claimed(subject string, work []ActiveWork) string {
	for _, c := range ix.Claims {
		if c.Subject == subject && !slices.ContainsFunc(work, func(w ActiveWork) bool {
			return w.Subject == subject && w.Claim == c.Claim && (w.Treatment == "adjust" && w.Acknowledged || w.Treatment == "cancel")
		}) {
			return fmt.Sprintf("claim %s by %s is active at brief revision %s; record an acknowledged adjustment or a cancellation "+
				"before changing the brief under it", c.Claim, c.Owner, c.BriefRevision)
		}
	}
	return ""
}

// rival finds an approved proposal that changes the same aspect of the same brief to something else.
func (ix *index) rival(a Amendment, self string) string {
	for i, p := range ix.proposals {
		if p.Target.State != approved || p.Digest() == self {
			continue
		}
		for _, r := range p.Amendments {
			for _, c := range a.Changes {
				if r.Subject == a.Subject && slices.ContainsFunc(r.Changes, func(o Change) bool { return o.Aspect == c.Aspect && o.After != c.After }) {
					return fmt.Sprintf("approved proposal %s changes the %s of %s differently (obligation %s); approved deltas must be reconciled, not merged",
						escape(ix.Proposals[i]), c.Aspect, a.Subject, r.ID)
				}
			}
		}
	}
	return ""
}

// Dispose records a decision on a drift the receipt shows. One made on another receipt or target is refused.
func Dispose(h *Handoff, d ProductDisposition) (*Handoff, error) {
	const p = "$.product.dispositions"
	if h.Product == nil {
		return nil, refuse("disposition-scope", "$.product", "the receipt carries no product binding to decide")
	}
	if want := h.Digest(); d.Basis != want {
		return nil, refuse("stale-disposition", p+".basis",
			"the disposition was prepared on receipt %s, but the receipt is now %s: re-read it and decide again", d.Basis, want)
	}
	full, err := qualified(d.Subject, nil)
	if err != nil {
		return nil, refuse(ruleQualified, p+".subject", "%v", err)
	}
	id := name(full)
	d.Subject = id
	i := slices.IndexFunc(h.Product.Assessments, func(a ProductAssessment) bool { return a.Subject == id && text(a.Outcome) == d.Outcome })
	if i < 0 {
		return nil, refuse("disposition-scope", p+".subject", "%s has no product assessment for %s", id, d.Outcome)
	}
	switch a := h.Product.Assessments[i]; {
	case a.Current == nil:
		return nil, refuse("disposition-scope", p+".expected_revision",
			"%s has no current approved product target (%s): nothing to decide against", d.Outcome, a.Coverage)
	case a.Result != "mismatch" && a.Coverage != "unbound" && a.Coverage != "undiscovered":
		return nil, refuse("disposition-scope", p+".decision", "%s is %s (%s) for %s: there is no drift to decide", id, a.Result, a.Coverage, d.Outcome)
	case d.ExpectedRevision != *a.Current:
		return nil, refuse("stale-disposition", p+".expected_revision",
			"the disposition expects product target %s, but the current approved target is %s: a stale rebinding", d.ExpectedRevision, *a.Current)
	case d.DecidedBy != h.Readiness.DecidingRole:
		return nil, refuse("disposition-scope", p+".decided_by", "%q is not the receipt's deciding role %q", d.DecidedBy, h.Readiness.DecidingRole)
	}
	c, err := Decode(h.Canonical())
	if err != nil {
		return nil, err
	}
	c.Product.Dispositions = append(c.Product.Dispositions, d)
	c.Readiness.Prerequisites = c.Product.rescope(c.Readiness.Prerequisites)
	return Decode(c.Canonical()) // refuses a malformed decision, rationale or role name
}
