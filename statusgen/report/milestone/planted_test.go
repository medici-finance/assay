package milestone

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/domain"
)

// Every field of a receipt that says who, what or where is refused when it has another shape.
func TestReceiptShapes(t *testing.T) {
	if err := msSetup(t).m.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		code string
		edit func(*domain.MilestoneManifest)
	}{
		{"milestone-schema", func(m *domain.MilestoneManifest) { m.Schema += "0" }},
		{"milestone-identity", func(m *domain.MilestoneManifest) { m.Milestone = "build" }},
		{"milestone-subject", func(m *domain.MilestoneManifest) { m.Subject.Candidates = nil }},
		{"milestone-subject", func(m *domain.MilestoneManifest) { m.Subject.Artifacts = nil }},
		{"milestone-subject", func(m *domain.MilestoneManifest) { m.Subject.Candidates = []domain.Candidate{} }},
		{"milestone-subject", func(m *domain.MilestoneManifest) { m.Subject.Environment = "x" }},
		{"milestone-subject", func(m *domain.MilestoneManifest) { m.Subject.Configuration = "x" }},
		{"milestone-subject", func(m *domain.MilestoneManifest) { m.Subject.Interface = "" }},
		{"milestone-subject", func(m *domain.MilestoneManifest) { m.Subject.Profile = "" }},
		{"candidate-object", func(m *domain.MilestoneManifest) { m.Subject.Candidates[0].Commit = "1" }},
		{"milestone-subject-duplicate", func(m *domain.MilestoneManifest) {
			m.Subject.Candidates = append(m.Subject.Candidates, m.Subject.Candidates[0])
		}},
		{"milestone-artifact", func(m *domain.MilestoneManifest) { m.Subject.Artifacts = []string{"x"} }},
		{"milestone-artifact", func(m *domain.MilestoneManifest) {
			m.Subject.Artifacts = []string{m.Subject.Environment, m.Subject.Environment}
		}},
		{"milestone-manifest", func(m *domain.MilestoneManifest) { m.Contributors = nil }},
		{"milestone-manifest", func(m *domain.MilestoneManifest) { m.Prerequisites = nil }},
		{"milestone-manifest", func(m *domain.MilestoneManifest) { m.Criteria = nil }},
		{"milestone-manifest", func(m *domain.MilestoneManifest) { m.Criteria = m.Criteria[:0] }},
		{"milestone-manifest", func(m *domain.MilestoneManifest) { m.ObservedAt = "today" }},
		{"milestone-manifest", func(m *domain.MilestoneManifest) { m.Evaluator = "" }},
		{"milestone-contributor", func(m *domain.MilestoneManifest) { m.Contributors[0].Brief = "x" }},
		{"milestone-contributor", func(m *domain.MilestoneManifest) { m.Contributors[0].Brief = "build:b-01" }},
		{"milestone-contributor", func(m *domain.MilestoneManifest) { m.Contributors[0].Brief = "widgets:build:b-01" }},
		{"milestone-contributor", func(m *domain.MilestoneManifest) { m.Contributors[0].Brief += "@1" }},
		{"milestone-contributor", func(m *domain.MilestoneManifest) { m.Contributors[1].Brief = m.Contributors[0].Brief }},
		{"milestone-contributor", func(m *domain.MilestoneManifest) { m.Contributors[0].UUID = "x" }},
		{"milestone-contributor", func(m *domain.MilestoneManifest) { m.Contributors[0].Revision = 0 }},
		{"milestone-contributor", func(m *domain.MilestoneManifest) { m.Contributors[0].Evidence = nil }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Milestone = "x" }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites = append(m.Prerequisites, m.Prerequisites[0]) }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Manifest = "x" }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Environment = "" }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Interface = "" }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Profile = "" }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Decision.Repository = "x" }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Decision.Issue = 0 }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Decision.Comment = 0 }},
		{"milestone-prerequisite", func(m *domain.MilestoneManifest) { m.Prerequisites[0].Decision.Digest = "x" }},
		{"milestone-criterion", func(m *domain.MilestoneManifest) { m.Criteria[0].ID = "1" }},
		{"milestone-criterion", func(m *domain.MilestoneManifest) { m.Criteria[1].ID = m.Criteria[0].ID }},
		{"milestone-criterion", func(m *domain.MilestoneManifest) { m.Criteria[0].ObservedAt = "today" }},
		{"milestone-criterion", func(m *domain.MilestoneManifest) { m.Criteria[0].Verifier.ID = "" }},
		{"milestone-criterion", func(m *domain.MilestoneManifest) { m.Criteria[0].Evidence = nil }},
		{"milestone-criterion", func(m *domain.MilestoneManifest) { m.Criteria[0].Provenance.Anchor = "" }},
		{"milestone-result", func(m *domain.MilestoneManifest) { m.Criteria[0].Result = "probably" }},
		{"", func(m *domain.MilestoneManifest) { m.Criteria[0].Result = "fail" }},
		{"", func(m *domain.MilestoneManifest) { m.Criteria[0].Result = "could-not-check" }},
		{"milestone-pointer", func(m *domain.MilestoneManifest) { m.Contract.Repository = "x" }},
		{"milestone-pointer", func(m *domain.MilestoneManifest) { m.Authority.Commit = "x" }},
		{"milestone-pointer", func(m *domain.MilestoneManifest) { m.Contributors[0].Source.Digest = "x" }},
		{"milestone-pointer", func(m *domain.MilestoneManifest) { m.Contributors[0].Evidence[0].Path = "" }},
		{"milestone-pointer", func(m *domain.MilestoneManifest) { m.Criteria[0].Evidence[0].Path = "/x" }},
		{"milestone-pointer", func(m *domain.MilestoneManifest) { m.Criteria[0].Provenance.Path = "../x" }},
	} {
		m := msSetup(t).m
		c.edit(&m)
		err := m.Validate()
		if (err == nil) != (c.code == "") || err != nil && !strings.HasSuffix(err.Error(), ": "+c.code) {
			t.Errorf("%v, want %q", err, c.code)
		}
	}
}

// What the receipt, the contract, the policy and the decision say of one another has to agree.
func TestWhatAReceiptIsHeldAgainst(t *testing.T) {
	f := msSetup(t)
	msSupported(t, domain.AssessMilestone(f.m, msCoreInputs(t, f)))
	type edit = func(*domain.MilestoneManifest, *domain.MilestoneInputs)
	const later = "2026-11-30T12:00:00Z"
	for name, c := range map[string]struct {
		code string
		edit edit
	}{
		"another milestone is defined": {"contract-identity", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Definition.Milestone = "example:widgets:build:m-02@1"
		}},
		"another source":    {"contract-source", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Definition.Source.Path = "x.md" }},
		"another authority": {"contract-source", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Definition.Authority.Path = "x.md" }},
		"another policy":    {"contract-source", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Policy.Source.Path = "x.md" }},
		"the policy of another repository": {"contract-source", func(m *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			m.Authority.Repository = "example-org/other"
			in.Definition.Authority, in.Policy.Source = m.Authority, m.Authority
		}},
		"a policy of another kind":    {"authority-policy", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Policy.Schema += "0" }},
		"a policy without an issue":   {"authority-policy", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Policy.DecisionIssue = 0 }},
		"a policy without people":     {"authority-policy", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Policy.Humans = nil }},
		"whoever verifies may accept": {"authority-policy", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Policy.SeparateAcceptor = false }},
		"an agent among the people": {"authority-human", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Policy.Humans = append(in.Policy.Humans, "agent:x")
		}},
		"no name among the people": {"authority-human", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Policy.Humans = append(in.Policy.Humans, "human:")
		}},
		"a contributor too few": {"contributor-missing", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) { m.Contributors = m.Contributors[:1] }},
		"a contributor too many": {"contract-set", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Definition.Contributors = in.Definition.Contributors[:1]
		}},
		"a prerequisite too few":  {"prerequisite-missing", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) { m.Prerequisites = m.Prerequisites[:0] }},
		"a prerequisite too many": {"contract-set", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Definition.Prerequisites = nil }},
		"a criterion too many": {"contract-set", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Definition.Criteria = in.Definition.Criteria[:1]
		}},
		"another revision is wanted": {"contributor-revision", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Definition.Contributors[0].Revision = 2
		}},
		"nobody knows its state": {"contributor-status", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Briefs[0].Status = "" }},
		"evidence of another brief": {"brief-subject", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Briefs[0].Record.Work.Brief = "example:widgets:build:09"
		}},
		"evidence of other code": {"brief-subject", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Briefs[0].Record.Candidate.Commit = strings.Repeat("9", 40)
		}},
		"a result nobody could check": {"criterion-unknown", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) { m.Criteria[0].Result = "could-not-check" }},
		"checked in another place": {"criterion-provenance", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) {
			m.Subject.Environment = domain.ContentDigest([]byte("x"))
		}},
		"checked at another time": {"criterion-provenance", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) {
			m.Criteria[0].ObservedAt = "2026-11-01T12:00:00Z"
		}},
		"proof that is not listed": {"criterion-provenance", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) {
			m.Criteria[0].Evidence = m.Criteria[1].Evidence
		}},
		"checked after the receipt":      {"criterion-after-receipt", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) { m.Criteria[0].ObservedAt = later }},
		"a prerequisite elsewhere":       {"prerequisite-profile", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) { m.Prerequisites[0].Environment = "x" }},
		"a prerequisite by another door": {"prerequisite-profile", func(m *domain.MilestoneManifest, _ *domain.MilestoneInputs) { m.Prerequisites[0].Interface = "x" }},
		"a prerequisite without proof":   {"prerequisite-receipt", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Prerequisites[0].Historical = false }},
		"a prerequisite that is gone":    {"prerequisite-unavailable", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Prerequisites[0].State = "revoked" }},
		"a decision without a digest":    {"decision-binding", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Decisions[0].Pointer.Digest = "x" }},
		"a decision elsewhere": {"decision-binding", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Decisions[0].Pointer.Repository = "example-org/other"
		}},
		"a decision on another one": {"acceptance-outstanding", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Decisions[0].Payload.Milestone = "example:widgets:build:m-02@1"
		}},
		"a decision on another contract": {"acceptance-outstanding", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Decisions[0].Payload.Contract.Path = "x.md"
		}},
		"a decision on another receipt": {"acceptance-outstanding", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Decisions[0].Payload.Manifest = "x" }},
		"a decision nobody signed":      {"acceptance-outstanding", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Decisions[0].Authenticated = false }},
		"a decision by an agent": {"acceptance-outstanding", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Decisions[0].Actor.Kind = "agent-session"
		}},
		"a decision by nobody listed": {"acceptance-outstanding", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Decisions[0].Actor.ID = "human:eve" }},
		"a line that names nobody": {"decision-lineage", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Decisions[0].Lineage = append(in.Decisions[0].Lineage, "x")
		}},
		"he takes back nothing": {"decision-target", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Decisions[0].Payload.Disposition = "revoke"
		}},
		"he says something else": {"decision-disposition", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Decisions[0].Payload.Disposition = "maybe"
		}},
		"accepted twice": {"conflicting-acceptances", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) {
			in.Decisions = append(in.Decisions, in.Decisions[0])
		}},
		"nobody knows the time":    {"current-applicability", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.ObservedAt = "" }},
		"nobody says until when":   {"current-applicability", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.ValidUntil = "" }},
		"before the receipt":       {"current-applicability", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.ObservedAt = "2026-01-01T12:00:00Z" }},
		"it ended before it began": {"current-applicability", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.ValidUntil = "2026-01-01T12:00:00Z" }},
		"it has ended":             {"current-applicability", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.ObservedAt = later }},
		"another evaluator":        {"current-applicability", func(_ *domain.MilestoneManifest, in *domain.MilestoneInputs) { in.Evaluator = "x" }},
	} {
		f := msSetup(t)
		in := msCoreInputs(t, f)
		in.Definition.Contributors = slices.Clone(in.Definition.Contributors)
		c.edit(&f.m, &in)
		a := domain.AssessMilestone(f.m, in)
		if a.State == "supported" || !slices.Contains(slices.Concat(a.Blockers, a.Unknowns), c.code) {
			t.Errorf("%s: %+v, want %s", name, a, c.code)
		}
	}
}
