package handoff

import "reflect"

// checkHandoff holds a decoded record to what its parts say about each other.
func checkHandoff(h *Handoff) error {
	for _, check := range []func() error{
		func() error { return checkTarget(h.Target) },
		func() error { return checkCoverage(h.Discovery) },
		func() error { return checkImpacts(h) },
		func() error { return checkActiveWork(h.ActiveWork) },
		func() error { return checkReadiness(h) },
		func() error { return checkProduct(h.Product, h.Readiness.DecidingRole) },
	} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func checkTarget(t Target) error {
	const at = "$.target.approval"
	switch {
	case t.State == "approved" && t.Approval == nil:
		return refuse("approval", at, "an approved target records its approval and the approving revision")
	case t.State != "approved" && t.Approval != nil:
		return refuse("approval", at, "a %s target carries no approval; approval is a distinct state", t.State)
	case t.Approval != nil && t.Approval.Revision != t.Revision:
		return refuse("approval", at+".revision",
			"approval is for revision %s, but the target is revision %s; an approval covers exactly the revision it names", t.Approval.Revision, t.Revision)
	}
	return nil
}

func checkCoverage(d Discovery) error {
	const p = "$.discovery"
	fault := func(at, format string, a ...any) error { return refuse("coverage", at, format, a...) }
	sources := map[string]Source{}
	for i, s := range d.Sources {
		if _, dup := sources[s.ID]; dup {
			return refuse("duplicate-id", idx(p+".sources", i)+".id", "source %q is listed twice", s.ID)
		}
		sources[s.ID] = s
	}
	seen := map[string]string{}
	member := func(id, at string) error {
		s, ok := sources[id]
		switch {
		case !ok:
			return fault(at, "source %q is not in the source universe", id)
		case s.Membership != "included":
			return fault(at, "source %q is excluded, so it is neither enumerated nor unavailable", id)
		case seen[id] != "":
			return fault(at, "source %q is already accounted for at %s", id, seen[id])
		}
		seen[id] = at
		return nil
	}
	for i, id := range d.Coverage.Enumerated {
		at := idx(p+".coverage.enumerated", i)
		if err := member(id, at); err != nil {
			return err
		}
		if sources[id].Revision == nil {
			return fault(at, "source %q is enumerated but records no revision; an enumeration is at a revision", id)
		}
	}
	for i, u := range d.Coverage.Unavailable {
		if err := member(u.Source, idx(p+".coverage.unavailable", i)+".source"); err != nil {
			return err
		}
	}
	for i, s := range d.Sources {
		if s.Membership == "included" && seen[s.ID] == "" {
			return fault(idx(p+".sources", i),
				"included source %q is neither enumerated nor listed unavailable; an unread source is a stated gap, never an omission", s.ID)
		}
	}
	if d.Coverage.State != "complete" {
		return nil
	}
	if len(d.Coverage.Unavailable) > 0 {
		return fault(p+".coverage.state", "coverage with an unavailable source is partial, not complete")
	}
	for i, q := range d.Queries {
		if q.Truncated {
			return fault(idx(p+".queries", i)+".truncated", "query %q was truncated, so coverage is partial, not complete", q.Rule)
		}
	}
	return nil
}

func checkImpacts(h *Handoff) error {
	subjects, unresolved, ids := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, im := range h.Impacts {
		if subjects[im.Subject] {
			return refuse("duplicate-id", idx("$.impacts", i)+".subject", "impact on %s is listed twice", im.Subject)
		}
		subjects[im.Subject] = true
	}
	obligations := map[string]Amendment{}
	for i, a := range h.Amendments {
		at := idx("$.amendments", i)
		if ids[a.ID] {
			return refuse("duplicate-id", at+".id", "amendment obligation %q is listed twice", a.ID)
		}
		ids[a.ID] = true
		if _, dup := obligations[a.Subject]; dup {
			return refuse("duplicate-id", at+".subject", "%s already has an amendment obligation", a.Subject)
		}
		if !subjects[a.Subject] {
			return refuse("impact-unbound", at+".subject", "amendment obligation %q names %s, which has no impact record", a.ID, a.Subject)
		}
		obligations[a.Subject] = a
	}
	for _, u := range h.Readiness.Unresolved {
		unresolved[u] = true
	}
	for i, im := range h.Impacts {
		at := idx("$.impacts", i) + ".disposition"
		a, bound := obligations[im.Subject]
		switch im.Disposition {
		case "amend", "split", "replace", "retire":
			if !bound {
				return refuse("impact-unbound", at, "disposition %q on %s has no amendment obligation", im.Disposition, im.Subject)
			}
			if a.Action != im.Disposition {
				return refuse("impact-unbound", at, "disposition %q on %s, but its obligation %q says %q", im.Disposition, im.Subject, a.ID, a.Action)
			}
		case "unresolved":
			if !unresolved[im.Subject] {
				return refuse("readiness", at, "%s is unresolved but not listed in readiness.unresolved", im.Subject)
			}
		default:
			if bound {
				return refuse("impact-unbound", at, "disposition %q on %s, but obligation %q would change it", im.Disposition, im.Subject, a.ID)
			}
		}
	}
	return nil
}

func checkActiveWork(work []ActiveWork) error {
	for i, w := range work {
		if w.Treatment == "adjust" && !w.Acknowledged {
			return refuse("active-work", idx("$.active_work", i)+".acknowledged",
				"an active claim adjusted in place must be acknowledged by its owner (%s) before the amendment lands", w.Owner)
		}
	}
	return nil
}

func checkReadiness(h *Handoff) error {
	const p = "$.readiness"
	r, t := h.Readiness, h.Target
	if r.Facts.ProposalApproved != (t.State == "approved") {
		return refuse("readiness", p+".facts.proposal_approved", "proposal_approved is %t but the target state is %s", r.Facts.ProposalApproved, t.State)
	}
	if r.NextAct != "publish" && r.NextAct != "dispatch" {
		return nil
	}
	if t.State != "approved" {
		return refuse("not-approved", p+".next_act", "next act %q needs an approved target: target is %s, not approved", r.NextAct, t.State)
	}
	if t.Approval == nil || t.Approval.Revision == "" || t.Approval.Revision != t.Revision {
		return refuse("not-approved", p+".next_act",
			"next act %q needs an approved target: target is marked approved but records no approval of revision %s", r.NextAct, t.Revision)
	}
	if len(r.Unresolved) > 0 {
		return refuse("readiness", p+".unresolved", "next act %q with %d unresolved item(s)", r.NextAct, len(r.Unresolved))
	}
	return nil
}

func checkProduct(pr *Product, decidingRole string) error {
	if pr == nil {
		return nil
	}
	const p = "$.product"
	fault := func(at, format string, a ...any) error { return refuse("coverage", at, format, a...) }
	targets, current := map[string]bool{}, map[string]string{}
	for i, t := range pr.Targets {
		k := t.Outcome + "@" + t.Revision
		if targets[k] {
			return refuse("duplicate-id", idx(p+".targets", i), "product target %s is listed twice", k)
		}
		targets[k] = true
		if t.Approval == "approved" {
			current[t.Outcome] = t.Revision
		}
	}
	bindings := map[string]ProductBinding{}
	for i, b := range pr.Bindings {
		at := idx(p+".bindings", i)
		if _, dup := bindings[b.Subject]; dup {
			return refuse("duplicate-id", at+".subject", "%s has more than one product binding", b.Subject)
		}
		bindings[b.Subject] = b
		switch {
		case b.State == "bound" && (b.Outcome == nil || b.Declared == nil || b.Selected == nil):
			return fault(at, "a bound binding names its outcome, its declared revision and its original selection")
		case b.State == "none" && (b.Outcome != nil || b.Declared != nil):
			return fault(at, "outcome none binds no outcome and no revision")
		case b.State == "unbound" && b.Declared != nil:
			return fault(at, "an unbound binding declares no revision")
		}
	}
	seen := map[string]bool{}
	for i, a := range pr.Assessments {
		at := idx(p+".assessments", i)
		if seen[a.key()] {
			return refuse("duplicate-id", at, "%s is assessed twice for the same outcome and relation", a.Subject)
		}
		seen[a.key()] = true
		if a.Current != nil && current[deref(a.Outcome)] != *a.Current {
			return fault(at+".current", "current %s is not the last approved product target of %s in $.product.targets", *a.Current, deref(a.Outcome))
		}
		b, bound := bindings[a.Subject]
		switch a.Result {
		case "aligned", "mismatch":
			if a.Coverage != "covered" || a.Outcome == nil || a.Bound == nil || a.Current == nil {
				return fault(at+".result",
					"%s is an exact comparison: it needs covered coverage, an outcome, a bound revision and a current revision", a.Result)
			}
			if (*a.Bound == *a.Current) != (a.Result == "aligned") {
				return fault(at+".result", "bound %s and current %s do not give %s", *a.Bound, *a.Current, a.Result)
			}
			if a.Relation == "primary" &&
				(!bound || b.State != "bound" || !reflect.DeepEqual(b.Outcome, a.Outcome) || !reflect.DeepEqual(b.Declared, a.Bound)) {
				return fault(at+".result", "%s has no bound binding declaring %s: an absent binding is never %s", a.Subject, *a.Bound, a.Result)
			}
		case "not-applicable":
			if a.Coverage != "covered" || a.Outcome != nil || !bound || b.State != "none" {
				return fault(at+".result", "not-applicable is the covered result of a binding of outcome none")
			}
		case "unknown":
			if a.Coverage == "covered" {
				return fault(at+".coverage", "an unknown result states its coverage gap")
			}
		}
	}
	for i, d := range pr.Dispositions {
		if d.DecidedBy != decidingRole {
			return refuse("disposition-scope", idx(p+".dispositions", i)+".decided_by",
				"%q is not the receipt's deciding role %q", d.DecidedBy, decidingRole)
		}
	}
	return nil
}

func checkEntries(m *Manifest) error {
	seen := map[string]bool{}
	for i, e := range m.Entries {
		at := idx("$.entries", i)
		if seen[e.Obligation] {
			return refuse("duplicate-id", at+".obligation", "obligation %q has more than one entry", e.Obligation)
		}
		seen[e.Obligation] = true
		if why := e.Binding.fault(); why != "" {
			return refuse("amend-unbound", at+".binding", "%q obligation %q is unbound: %s", e.Action, e.Obligation, why)
		}
	}
	return nil
}

func (b Binding) fault() string {
	switch {
	case b.Patch != nil && b.FollowUp != nil:
		return "a binding is exactly one of a patch or a follow-up brief, not both"
	case b.Patch == nil && b.FollowUp == nil:
		return "no patch and no follow-up brief"
	case b.Patch != nil && (!revisionRe.MatchString(b.Patch.BaseRevision) || !digestRe.MatchString(b.Patch.Digest)):
		return "the patch binding needs a base revision (7-64 lower-case hex) and a patch digest (sha256:<64 hex>)"
	case b.Patch != nil:
	case *b.FollowUp == "":
		return "the follow-up reference is empty"
	default:
		if _, _, err := fullID(*b.FollowUp, nil); err != nil {
			return "the follow-up reference is not a four-segment brief ID: " + err.Error()
		}
	}
	return ""
}

// checkManifest holds a manifest to the handoff it says it carries out.
func checkManifest(h *Handoff, m *Manifest) error {
	if err := checkEntries(m); err != nil {
		return err
	}
	fault := func(at, format string, a ...any) error { return refuse("manifest-mismatch", at, format, a...) }
	if d := h.Digest(); m.Handoff != d {
		return fault("$.handoff", "manifest names handoff %s, but the handoff's canonical digest is %s", m.Handoff, d)
	}
	if m.DeclaredBy != h.DeclaredBy {
		return fault("$.declared_by", "manifest is declared by %s, the handoff by %s", m.DeclaredBy, h.DeclaredBy)
	}
	entries, obligations := map[string]int{}, map[string]bool{}
	for i, e := range m.Entries {
		entries[e.Obligation] = i
	}
	for i, a := range h.Amendments {
		obligations[a.ID] = true
		j, ok := entries[a.ID]
		if !ok {
			return fault(idx("$.amendments", i), "amendment obligation %q has no manifest entry", a.ID)
		}
		if e := m.Entries[j]; e.Brief != a.Subject || e.Action != a.Action {
			return fault(idx("$.entries", j), "entry for %q says %s %s, the obligation says %s %s", a.ID, e.Action, e.Brief, a.Action, a.Subject)
		}
	}
	for i, e := range m.Entries {
		if !obligations[e.Obligation] {
			return fault(idx("$.entries", i)+".obligation", "entry names %q, which is not an obligation of this handoff", e.Obligation)
		}
	}
	return nil
}
