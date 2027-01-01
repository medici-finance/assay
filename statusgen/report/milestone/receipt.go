package milestone

import (
	"bytes"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/domain"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Sources is what an authorized host knows and a receipt cannot say about itself. Nothing in this
// repository installs one, so for every milestone it could not be checked whether it was accepted.
type Sources interface {
	// ReadAt reads exactly this repository, commit and path, and cannot leave the repository.
	ReadAt(domain.EvidencePointer) ([]byte, error)
	// Protected: the commit can be reached from the protected default branch. Missing: it cannot.
	Protected(domain.EvidencePointer) domain.Completeness
	// Contract gives the policy that the record's "Acceptance authority" selects, and what the repository held at that commit.
	// Without an error, nil paths say that the policy is known and the files are not.
	Contract(domain.EvidencePointer) (authority domain.EvidencePointer, paths map[string]tree.PathKind, err error)
	Brief(domain.MilestoneContributor) (domain.MilestoneBriefObservation, error)
	// Prerequisite gives an error where that receipt's own acceptance is Unchecked: nobody can say then
	// whether it holds. Historical is false only if it was seen that it was never accepted.
	Prerequisite(domain.MilestonePrerequisite) (domain.MilestonePrereqObservation, error)
	// Decisions lists the comments the host knows were posted there: one that is gone may have been
	// a no, and the forge does not say so. An error means that the list may lack some.
	Decisions(repository string, issue int) ([]int64, error)
	// Lineage names everybody who answers for what this person does.
	Lineage(domain.Actor) ([]string, error)
}

// Receipt selects one receipt. Current says what is asked about and nothing else: whatever carries
// trust in it is replaced.
type Receipt struct {
	Manifest      domain.EvidencePointer
	DecisionIssue int
	Current       domain.MilestoneInputs
}

// ReadReceipt judges one receipt with the comments on its decision issue. It observes and allows nothing.
func ReadReceipt(t *tree.Tree, sel Receipt, src Sources) domain.MilestoneAssessment {
	held := func(reason string) domain.MilestoneAssessment {
		return domain.MilestoneAssessment{State: "unknown", AcceptanceOutstanding: true, Unknowns: []string{reason}}
	}
	if src == nil || sel.Manifest.Validate() != nil || sel.DecisionIssue < 1 {
		return held("receipt-selection")
	}
	exactly := func(p domain.EvidencePointer) ([]byte, bool) {
		if p.Validate() != nil {
			return nil, false // the host is asked for files only
		}
		raw, err := src.ReadAt(p)
		return raw, err == nil && domain.ContentDigest(raw) == p.Digest
	}
	protected := func(p domain.EvidencePointer) domain.Completeness {
		if p.Validate() != nil {
			return domain.CouldNotCheck
		}
		return src.Protected(p)
	}
	var lost domain.MilestoneLost
	in := sel.Current
	var m domain.MilestoneManifest
	raw, ok := exactly(sel.Manifest)
	if !ok {
		lost.Manifest = true
		// It is looked for as the receipt of what is asked about.
		m.Milestone, m.Contract = in.CurrentMilestone, in.CurrentContract
		m.Authority.Repository = m.Contract.Repository
		if m.Contract.Validate() != nil {
			return held("receipt-selection")
		}
	} else if payload(raw, &m) != nil {
		return held("receipt-payload")
	} else if canonical, err := m.Canonical(); err != nil || !bytes.Equal(raw, canonical) {
		return held("receipt-canonical")
	}
	if sel.Manifest.Repository != m.Contract.Repository {
		return held("receipt-canonical")
	}
	sc, bad := scopeOf(t)
	if bad != nil {
		return held("contract-unavailable")
	}
	authority, paths, err := src.Contract(m.Contract)
	if err != nil {
		authority, paths = m.Authority, nil
	}
	lost.Selection = paths == nil
	if lost.Manifest {
		m.Authority = authority
	}
	contract, ok := exactly(m.Contract)
	p, r, defined := &plan{}, record{}, m.Milestone
	if !ok {
		lost.Contract = true
	} else if r, ok = parse(p, sc, path.Base(path.Dir(path.Dir(m.Contract.Path))), m.Contract.Path, string(contract), paths); !ok {
		return held("contract-unavailable")
	} else if !slices.Contains(r.evidence, sel.Manifest.Path) {
		return held("receipt-not-in-coverage")
	} else {
		defined = r.ref()
	}
	in.Owner, in.Registry = *sc.owner, sc.reg
	in.ContractProtected, in.AuthorityProtected = protected(m.Contract), protected(authority)
	in.Definition = domain.MilestoneDefinition{Milestone: defined, Source: m.Contract, Authority: authority, Contributors: r.contributes,
		CoverageKnown:         len(p.unknown) == p.unlisted, // the rest is lost.Selection: nobody listed the files
		CriterionContributors: map[string][]string{}}
	for _, q := range r.requires {
		in.Definition.Prerequisites = append(in.Definition.Prerequisites, pin(q))
	}
	for _, c := range r.criteria {
		in.Definition.Criteria = append(in.Definition.Criteria, c.id)
		in.Definition.CriterionContributors[c.id] = c.contributors
	}
	in.Policy = domain.MilestoneAuthority{}
	if raw, ok = exactly(authority); !ok {
		lost.Authority = true
		// Nobody can say who may decide, so everybody known is heard and nothing they say is proof.
		in.Policy = domain.MilestoneAuthority{Schema: domain.MilestoneAuthoritySchema, Milestone: m.Milestone, DecisionIssue: sel.DecisionIssue, SeparateAcceptor: true}
		if t.Config != nil {
			for name := range t.Config.Humans {
				if id := "human:" + name; domain.HumanPrincipal(id) { // no policy can name another
					in.Policy.Humans = append(in.Policy.Humans, id)
				}
			}
		}
	} else if payload(raw, &in.Policy) != nil {
		return held("authority-payload")
	}
	in.Policy.Source = authority
	if sel.DecisionIssue != in.Policy.DecisionIssue {
		return held("authority-decision-issue")
	}
	in.Briefs, in.Prerequisites, in.Evidence = nil, nil, nil
	for _, c := range m.Contributors {
		if o, err := src.Brief(c); err == nil {
			in.Briefs = append(in.Briefs, o)
		}
	}
	for _, q := range m.Prerequisites {
		if o, err := src.Prerequisite(q); err == nil {
			in.Prerequisites = append(in.Prerequisites, o)
		}
	}
	for _, e := range domain.MilestoneEvidencePointers(m) {
		o := domain.MilestoneEvidenceObservation{Pointer: e, State: domain.CouldNotCheck}
		if _, ok := exactly(e); ok {
			o.State = domain.Present
		}
		in.Evidence = append(in.Evidence, o)
	}
	in.Decisions, in.DecisionsComplete = decisions(t, m, in.Policy, src)
	return domain.RecordedMilestone(m, sel.Manifest.Digest, in, lost)
}

// decisions are what was said on the decision issue, and whether that is all of it. One comment is
// one decision, as JSON and nothing beside it. Talk is none. A comment of somebody who may decide
// that was edited, or that begins as a decision and does not read, may have been a no.
func decisions(t *tree.Tree, m domain.MilestoneManifest, policy domain.MilestoneAuthority, src Sources) (out []domain.MilestoneDecision, complete bool) {
	if !strings.EqualFold(m.Contract.Repository, t.Repo) {
		return nil, false // only this repository was read from the forge
	}
	body, said, why := gate.New(t).Rulings(policy.DecisionIssue)
	if why != nil || !strings.Contains(body, "<!-- milestone-decision: "+m.Milestone+" -->") {
		return nil, false
	}
	for _, c := range said {
		who := domain.Actor{ID: "human:" + c.Name, Kind: "human"}
		d := domain.MilestoneDecision{Pointer: domain.DecisionPointer{Repository: m.Contract.Repository, Issue: policy.DecisionIssue, Comment: c.ID, Digest: domain.ContentDigest([]byte(c.Body))}, Actor: who}
		may, typed := c.Why == nil && slices.Contains(policy.Humans, who.ID), strings.Contains(c.Body, "milestone-decision-")
		switch {
		case c.Why != nil:
			d.Unavailable = c.Why[0].Result == fact.Unknown
		case c.Edited || c.Internal || typed && !strings.Contains(c.Body, m.Milestone):
			d.Unavailable = may
		case !typed:
			continue
		default:
			d.Authenticated = true
			d.Lineage, _ = src.Lineage(who)
			d.Unavailable = payload([]byte(c.Body), &d.Payload) != nil
		}
		out = append(out, d)
	}
	known, err := src.Decisions(m.Contract.Repository, policy.DecisionIssue)
	for _, id := range known {
		if !slices.ContainsFunc(said, func(c gate.Spoken) bool { return c.ID == id }) {
			out = append(out, domain.MilestoneDecision{Pointer: domain.DecisionPointer{Repository: m.Contract.Repository, Issue: policy.DecisionIssue, Comment: id}, Unavailable: true})
		}
	}
	return out, err == nil
}

// payload reads a JSON value in which no key is twice, unknown, missing or in another spelling.
func payload(raw []byte, v any) error {
	if err := fact.Strict(raw, v); err != nil {
		return err
	}
	if err := readercaps.Unique(raw, nil); err != nil {
		return err
	}
	typed, err := domain.Canonical(v)
	if err != nil {
		return err
	}
	plain, err := domain.Canonical(json.RawMessage(raw))
	if err != nil {
		return err
	}
	if !bytes.Equal(typed, plain) {
		return errors.New("not in its exact form")
	}
	return nil
}

// Accepted is the answer in the words of the report. It says nothing where that could not be checked.
func Accepted(a domain.MilestoneAssessment) (Acceptance, bool) {
	out := Acceptance{Blockers: a.Blockers}
	open := slices.ContainsFunc(a.Unknowns, func(why string) bool { return why != "acceptance-outstanding" })
	switch {
	case a.State == "supported" && !a.AcceptanceOutstanding && len(a.History) > 0:
		out.State = streamview.AcceptanceAccepted
	case a.AcceptanceOutstanding && !open:
		out.State = streamview.AcceptanceOutstanding
	}
	for _, h := range a.History {
		if h.Unchecked && open {
			continue // who may say so, or to what, is itself in doubt
		}
		if h.Revoked {
			out.State = "revoked"
			break
		}
		if h.Superseded {
			out.State = "superseded"
		}
	}
	return out, out.State != ""
}
