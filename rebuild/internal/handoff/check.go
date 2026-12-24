package handoff

import "reflect"

const (
	approved  = "approved"
	ruleTwice = "duplicate-id"
	ruleReady = "readiness"
	ruleBound = "impact-unbound"
)

// check refuses a receipt whose parts do not agree with one another.
func (h *Handoff) check() error {
	for _, step := range []func() *Error{h.Target.check, h.Discovery.check, h.checkImpacts, h.checkWork, h.checkReadiness, h.checkProduct} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (t Target) check() *Error {
	const p = "$.target.approval"
	switch {
	case t.State == approved && t.Approval == nil:
		return refuse(ruleApproval, p, "an approved target records its approval and the approving revision")
	case t.State != approved && t.Approval != nil:
		return refuse(ruleApproval, p, "a %s target carries no approval; approval is a distinct state", t.State)
	case t.Approval != nil && t.Approval.Revision != t.Revision:
		return refuse(ruleApproval, p+".revision",
			"approval is for revision %s, but the target is revision %s; an approval covers exactly the revision it names", t.Approval.Revision, t.Revision)
	}
	return nil
}

func (d Discovery) check() *Error {
	const p, c = "$.discovery", "$.discovery.coverage"
	sources, seen := map[string]Source{}, map[string]string{}
	for i, s := range d.Sources {
		if _, twice := sources[s.ID]; twice {
			return refuse(ruleTwice, at(p+".sources", i)+".id", "source %q is listed twice", s.ID)
		}
		sources[s.ID] = s
	}
	member := func(id, where string) *Error {
		s, ok := sources[id]
		switch {
		case !ok:
			return refuse(ruleCoverage, where, "source %q is not in the source universe", id)
		case s.Membership != "included":
			return refuse(ruleCoverage, where, "source %q is excluded, so it is neither enumerated nor unavailable", id)
		case seen[id] != "":
			return refuse(ruleCoverage, where, "source %q is already accounted for at %s", id, seen[id])
		}
		seen[id] = where
		return nil
	}
	for i, id := range d.Coverage.Enumerated {
		where := at(c+".enumerated", i)
		if err := member(id, where); err != nil {
			return err
		}
		if sources[id].Revision == nil {
			return refuse(ruleCoverage, where, "source %q is enumerated but records no revision; an enumeration is at a revision", id)
		}
	}
	for i, u := range d.Coverage.Unavailable {
		if err := member(u.Source, at(c+".unavailable", i)+".source"); err != nil {
			return err
		}
	}
	for i, s := range d.Sources {
		if s.Membership == "included" && seen[s.ID] == "" {
			return refuse(ruleCoverage, at(p+".sources", i),
				"included source %q is neither enumerated nor listed unavailable; an unread source is a stated gap, never an omission", s.ID)
		}
	}
	if d.Coverage.State != "complete" {
		return nil
	}
	if len(d.Coverage.Unavailable) > 0 {
		return refuse(ruleCoverage, c+".state", "coverage with an unavailable source is partial, not complete")
	}
	for i, q := range d.Queries {
		if q.Truncated {
			return refuse(ruleCoverage, at(p+".queries", i)+".truncated", "query %q was truncated, so coverage is partial, not complete", q.Rule)
		}
	}
	return nil
}

func (h *Handoff) checkImpacts() *Error {
	subjects, ids, unresolved, amended := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]Amendment{}
	for i, im := range h.Impacts {
		if subjects[im.Subject] {
			return refuse(ruleTwice, at("$.impacts", i)+".subject", "impact on %s is listed twice", im.Subject)
		}
		subjects[im.Subject] = true
	}
	for i, a := range h.Amendments {
		where := at("$.amendments", i)
		_, twice := amended[a.Subject]
		switch {
		case ids[a.ID]:
			return refuse(ruleTwice, where+".id", "amendment obligation %q is listed twice", a.ID)
		case twice:
			return refuse(ruleTwice, where+".subject", "%s already has an amendment obligation", a.Subject)
		case !subjects[a.Subject]:
			return refuse(ruleBound, where+".subject", "amendment obligation %q names %s, which has no impact record", a.ID, a.Subject)
		}
		ids[a.ID], amended[a.Subject] = true, a
	}
	for _, u := range h.Readiness.Unresolved {
		unresolved[u] = true
	}
	for i, im := range h.Impacts {
		where := at("$.impacts", i) + ".disposition"
		a, owed := amended[im.Subject]
		switch im.Disposition {
		case "amend", "split", "replace", "retire":
			if !owed {
				return refuse(ruleBound, where, "disposition %q on %s has no amendment obligation", im.Disposition, im.Subject)
			}
			if a.Action != im.Disposition {
				return refuse(ruleBound, where, "disposition %q on %s, but its obligation %q says %q", im.Disposition, im.Subject, a.ID, a.Action)
			}
		case "unresolved":
			if !unresolved[im.Subject] {
				return refuse(ruleReady, where, "%s is unresolved but not listed in readiness.unresolved", im.Subject)
			}
		default:
			if owed {
				return refuse(ruleBound, where, "disposition %q on %s, but obligation %q would change it", im.Disposition, im.Subject, a.ID)
			}
		}
	}
	return nil
}

func (h *Handoff) checkWork() *Error {
	for i, w := range h.ActiveWork {
		if w.Treatment == "adjust" && !w.Acknowledged {
			return refuse("active-work", at("$.active_work", i)+".acknowledged",
				"an active claim adjusted in place must be acknowledged by its owner (%s) before the amendment lands", w.Owner)
		}
	}
	return nil
}

func (h *Handoff) checkReadiness() *Error {
	const p = "$.readiness"
	r, state := h.Readiness, h.Target.State
	if r.Facts.ProposalApproved != (state == approved) {
		return refuse(ruleReady, p+".facts.proposal_approved", "proposal_approved is %t but the target state is %s", r.Facts.ProposalApproved, state)
	}
	if r.NextAct != "publish" && r.NextAct != "dispatch" {
		return nil
	}
	if state != approved { // that an approved one has its approval was checked before
		return refuse("not-approved", p+".next_act", "next act %q needs an approved target: target is %s, not approved", r.NextAct, state)
	}
	if n := len(r.Unresolved); n > 0 {
		return refuse(ruleReady, p+".unresolved", "next act %q with %d unresolved item(s)", r.NextAct, n)
	}
	return nil
}

func (h *Handoff) checkProduct() *Error {
	if h.Product == nil {
		return nil
	}
	const p = "$.product"
	listed, assessed, current, bindings := map[string]bool{}, map[string]bool{}, map[string]string{}, map[string]ProductBinding{}
	for i, t := range h.Product.Targets {
		k := t.Outcome + "@" + t.Revision
		if listed[k] {
			return refuse(ruleTwice, at(p+".targets", i), "product target %s is listed twice", k)
		}
		listed[k] = true
		if t.Approval == approved {
			current[t.Outcome] = t.Revision
		}
	}
	for i, b := range h.Product.Bindings {
		where := at(p+".bindings", i)
		if _, twice := bindings[b.Subject]; twice {
			return refuse(ruleTwice, where+".subject", "%s has more than one product binding", b.Subject)
		}
		bindings[b.Subject] = b
		switch {
		case b.State == "bound" && (b.Outcome == nil || b.Declared == nil || b.Selected == nil):
			return refuse(ruleCoverage, where, "a bound binding names its outcome, its declared revision and its original selection")
		case b.State == "none" && (b.Outcome != nil || b.Declared != nil):
			return refuse(ruleCoverage, where, "outcome none binds no outcome and no revision")
		case b.State == "unbound" && b.Declared != nil:
			return refuse(ruleCoverage, where, "an unbound binding declares no revision")
		}
	}
	for i, a := range h.Product.Assessments {
		where := at(p+".assessments", i)
		if assessed[a.key()] {
			return refuse(ruleTwice, where, "%s is assessed twice for the same outcome and relation", a.Subject)
		}
		assessed[a.key()] = true
		if a.Current != nil {
			if now, ok := current[text(a.Outcome)]; !ok || now != *a.Current {
				return refuse(ruleCoverage, where+".current", "current %s is not the last approved product target of %s in $.product.targets",
					*a.Current, text(a.Outcome))
			}
		}
		b, bound := bindings[a.Subject]
		covered := a.Coverage == "covered"
		where += ".result"
		switch a.Result {
		case "aligned", "mismatch":
			if !covered || a.Outcome == nil || a.Bound == nil || a.Current == nil {
				return refuse(ruleCoverage, where, "%s is an exact comparison: it needs covered coverage, an outcome, a bound revision and a current revision", a.Result)
			}
			if (*a.Bound == *a.Current) != (a.Result == "aligned") {
				return refuse(ruleCoverage, where, "bound %s and current %s do not give %s", *a.Bound, *a.Current, a.Result)
			}
			if a.Relation == "primary" && (!bound || b.State != "bound" || !same(b.Outcome, a.Outcome) || !same(b.Declared, a.Bound)) {
				return refuse(ruleCoverage, where, "%s has no bound binding declaring %s: an absent binding is never %s", a.Subject, *a.Bound, a.Result)
			}
		case "not-applicable":
			if !covered || a.Outcome != nil || !bound || b.State != "none" {
				return refuse(ruleCoverage, where, "not-applicable is the covered result of a binding of outcome none")
			}
		case "unknown":
			if covered {
				return refuse(ruleCoverage, at(p+".assessments", i)+".coverage", "an unknown result states its coverage gap")
			}
		}
	}
	for i, d := range h.Product.Dispositions {
		if d.DecidedBy != h.Readiness.DecidingRole {
			return refuse("disposition-scope", at(p+".dispositions", i)+".decided_by", "%q is not the receipt's deciding role %q",
				d.DecidedBy, h.Readiness.DecidingRole)
		}
	}
	return nil
}

func (a ProductAssessment) key() string {
	return a.Subject + "\x00" + text(a.Outcome) + "\x00" + a.Relation
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func same(a, b any) bool { return reflect.DeepEqual(a, b) }
