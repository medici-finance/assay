package domain

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/workref"
)

// Every field that says who, what or where is refused when it has another shape.
func TestProvenanceShapes(t *testing.T) {
	for _, c := range []struct {
		code string
		edit func(*Provenance)
	}{
		{"unsupported-schema", func(p *Provenance) { p.Schema += "0" }},
		{"requires-missing", func(p *Provenance) { p.Requires = nil }},
		{"work-identity", func(p *Provenance) { p.Work.Brief = "build/07" }},
		{"candidate-shape", func(p *Provenance) { p.Candidate.Repository = "one" }},
		{"candidate-shape", func(p *Provenance) { p.Candidate.ManifestDigest = "none" }},
		{"contract-shape", func(p *Provenance) { p.Contract.Version = 0 }},
		{"contract-shape", func(p *Provenance) { p.Contract.Digest = "none" }},
		{"evidence-shape", func(p *Provenance) { p.Duty = "An author" }},
		{"evidence-shape", func(p *Provenance) { p.Evidence = "none" }},
		{"actor-shape", func(p *Provenance) { p.Requester.ID = "ann" }},
		{"unsupported-actor-kind", func(p *Provenance) { p.Capture.Actor.Kind = "ghost" }},
		{"principal-shape", func(p *Provenance) { p.Responsible = "ann" }},
		{"principal-shape", func(p *Provenance) { p.Sponsor = "ann" }},
		{"principal-shape", func(p *Provenance) { p.Issuer = "ann" }},
		{"principal-shape", func(p *Provenance) { p.Key = "ann" }},
		{"lineage-shape", func(p *Provenance) { p.Delegation = nil }},
		{"lineage-shape", func(p *Provenance) { p.Delegation = []string{"ann"} }},
		{"lineage-shape", func(p *Provenance) { p.Delegation = []string{"principal:carol", "principal:carol"} }},
		{"capture-shape", func(p *Provenance) { p.Capture.Source = "" }},
		{"capture-shape", func(p *Provenance) { p.Capture.ObservedAt = "yesterday" }},
		{"capture-shape", func(p *Provenance) { p.Capture.ObservedAt = "2026-01-02T03:04:05+01:00" }},
		{"environment-shape", func(p *Provenance) { p.Environment.ManifestDigest = "none" }},
		{"unsupported-proof-class", func(p *Provenance) { p.DeclaredProof = "certain" }},
		{"unsupported-corroboration", func(p *Provenance) { p.Corroboration.Custody = "maybe" }},
	} {
		p := provFixture(t, "valid/author")
		c.edit(&p)
		requireCode(t, p.Validate(), c.code)
		// what the trusted source itself holds is not believed either
		if _, err := Corroborate(p, newSource(p)); err == nil {
			t.Errorf("%s: the source's own record is taken unread", c.code)
		}
	}
}

func TestDutyPolicyShapes(t *testing.T) {
	r, a := currentAssessment(t)
	author := provFixture(t, "valid/author")
	for name, p := range map[string]DutyPolicy{
		"no duty":              {Duty: "", Against: []string{}, MinProof: "attested"},
		"an unknown proof":     {Duty: "author", Against: []string{}, MinProof: "certain"},
		"no list of others":    {Duty: "author", MinProof: "attested"},
		"another without name": {Duty: "author", Against: []string{""}, MinProof: "attested"},
		"against itself":       {Duty: "author", Against: []string{"author"}, MinProof: "attested"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := EvaluateDuty(r, a, p, newSource(author), []Provenance{author})
			requireCode(t, err, "duty-policy")
		})
	}
}

// Evidence counts for the work, the instance and the definition that the record is about.
func TestDutyEvidenceOfAnotherSubject(t *testing.T) {
	r, a := currentAssessment(t)
	for name, edit := range map[string]func(*Provenance){
		"another brief": func(p *Provenance) { p.Work.Brief = "example:widgets:build:09" },
		"another instance": func(p *Provenance) {
			p.Work.Instance, p.Work.Node, p.Work.Attempt = "inst-other", "inst-other.author", "inst-other.author.a1"
		},
		"another version": func(p *Provenance) { p.Contract.Version++ },
		"another digest":  func(p *Provenance) { p.Contract.Digest = "sha256:" + strings.Repeat("0", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			p := provFixture(t, "valid/author")
			edit(&p)
			if err := p.Validate(); err != nil {
				t.Fatal(err)
			}
			_, err := EvaluateDuty(r, a, DutyPolicy{Duty: "author", Against: []string{}, MinProof: "attested"}, newSource(p), []Provenance{p})
			requireCode(t, err, "provenance-subject")
		})
	}
}

func TestDutyIsNotSoftened(t *testing.T) {
	// a conflict stays one when a later duty only lacks proof, and no evidence for the duty itself is no pass
	other := provFixture(t, "valid/review-independent")
	other.Duty, other.Corroboration.Lineage = "release", "claimed"
	policy := DutyPolicy{Duty: "review", Against: []string{"author", "release"}, MinProof: "attested"}
	wantDuty(t, evalItems(t, policy, provFixture(t, "valid/author"), provFixture(t, "valid/review-overlap"), other), "unsatisfied", "principal-overlap", "lineage-uncorroborated")
	wantDuty(t, evalItems(t, review("attested"), provFixture(t, "valid/author")), "held", "duty-evidence-missing")

	// one missing proof is said once, however many duties lack it
	policy.Against = []string{"release", "deploy"}
	wantDuty(t, evalItems(t, policy, provFixture(t, "valid/review-independent")), "held", "duty-evidence-missing")

	// a machine that asks for itself and acts for itself is no person
	p := provFixture(t, "valid/author")
	p.Executor.Kind = "provider-app"
	p.Requester, p.Represented = p.Executor, p.Executor
	wantDuty(t, evalItems(t, DutyPolicy{Duty: "author", Against: []string{}, HumanAct: true, MinProof: "attested"}, p), "unsatisfied", "not-human-act")
}

func TestOperationShapes(t *testing.T) {
	short := &Candidate{opProduct, strings.Repeat("b", 64), strings.Repeat("d", 40), opHead, strings.Repeat("e", 40), "sha256:" + strings.Repeat("f", 64)}
	for name, c := range map[string]struct {
		code string
		edit func(*OperationObservations)
	}{
		"brief id":              {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.UUID = "1" }},
		"brief version":         {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.Version = 0 }},
		"brief repository":      {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.Repository = "tracker" }},
		"brief path":            {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.Path = "" }},
		"brief path above":      {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.Path = "../brief.md" }},
		"brief path up":         {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.Path = ".." }},
		"brief path of machine": {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.Path = "/brief.md" }},
		"brief path roundabout": {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.Path = "docs/./brief.md" }},
		"brief path with line":  {"brief-revision-unavailable", func(o *OperationObservations) { o.Brief.Path = "docs/brief.md:3" }},
		"another work":          {"work-subject-mismatch", func(o *OperationObservations) { o.Work.LogicalKey = "other" }},
		"another revision":      {"work-revision-mismatch", func(o *OperationObservations) { o.Work.Revision = 2 }},
		"no tracking name":      {"tracking-source-unavailable", func(o *OperationObservations) { o.Tracking.Repository = "" }},
		"no tracking commit":    {"tracking-source-unavailable", func(o *OperationObservations) { o.Tracking.Commit = "" }},
		"another tracker":       {"tracking-source-mismatch", func(o *OperationObservations) { o.Tracking.Repository = opProduct }},
		"another commit":        {"tracking-source-mismatch", func(o *OperationObservations) { o.Tracking.Commit = opHead }},
		"delivery name":         {"delivery-target-shape", func(o *OperationObservations) { o.Delivery.Repository = "product" }},
		"delivery without name": {"delivery-target-shape", func(o *OperationObservations) { o.Delivery.Repository = "" }},
		"candidate":             {"candidate-object-format", func(o *OperationObservations) { o.Delivery.Candidate = short }},
		"another candidate":     {"delivery-candidate-mismatch", func(o *OperationObservations) { o.Delivery.Candidate = opCandidate(opTracker) }},
		"decision elsewhere":    {"decision-target-mismatch", func(o *OperationObservations) { o.Decision.Repository = opProduct }},
		"evidence elsewhere":    {"evidence-destination-mismatch", func(o *OperationObservations) { o.Evidence.Repository = opProduct }},
		"evidence unnamed":      {"evidence-destination-mismatch", func(o *OperationObservations) { o.Evidence.Repository = "" }},
		"another evidence file": {"evidence-destination-mismatch", func(o *OperationObservations) { o.Evidence.Path = "docs/other.md" }},
		"evidence without file": {"evidence-destination-mismatch", func(o *OperationObservations) { o.Evidence.Path = "" }},
		"review number":         {"review-target-shape", func(o *OperationObservations) { o.Review.Number = 0 }},
		"review repository":     {"review-target-shape", func(o *OperationObservations) { o.Review.Repository = "product" }},
		"review head":           {"review-target-shape", func(o *OperationObservations) { o.Review.Head = "main" }},
		"review elsewhere":      {"review-target-mismatch", func(o *OperationObservations) { o.Review.Repository = opTracker }},
		"review of another":     {"review-head-mismatch", func(o *OperationObservations) { o.Review.Head = opBriefCommit }},
		"authoring elsewhere":   {"review-target-mismatch", func(o *OperationObservations) { o.Review.Kind = ReviewAuthoring }},
		"review of no kind":     {"review-kind", func(o *OperationObservations) { o.Review.Kind = "" }},
	} {
		t.Run(name, func(t *testing.T) {
			in := opObservations(t, opProduct)
			c.edit(&in)
			_, err := NewOperationSubject(in)
			requireCode(t, err, c.code)
		})
	}
	for name, edit := range map[string]func(*OperationObservations){
		"a work without a revision":   func(o *OperationObservations) { o.Work.Revision = 0 },
		"a dispatch before a commit":  func(o *OperationObservations) { o.Delivery.Candidate = nil },
		"a delivery not known yet":    func(o *OperationObservations) { o.Delivery, o.Review = DeliveryTarget{}, ReviewTarget{} },
		"no decision and no evidence": func(o *OperationObservations) { o.Decision, o.Evidence = DecisionTarget{}, EvidenceDestination{} },
		"a name in other letters":     func(o *OperationObservations) { o.Tracking.Repository = strings.ToUpper(opTracker) },
	} {
		in := opObservations(t, opProduct)
		edit(&in)
		if _, err := NewOperationSubject(in); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCandidateObjectsOfOneFormat(t *testing.T) {
	long := strings.Repeat("a", 64)
	for name, edit := range map[string]func(*Candidate){
		"base commit": func(c *Candidate) { c.BaseCommit = long },
		"base tree":   func(c *Candidate) { c.BaseTree = long },
		"tree":        func(c *Candidate) { c.Tree = long },
	} {
		c := opCandidate(opProduct)
		edit(c)
		t.Run(name, func(t *testing.T) { requireCode(t, c.Validate(), "candidate-object-format") })
	}
}

// A value of the right length that is no object name is refused in each of the four places.
// regression: #4776
func TestEachCandidateObject(t *testing.T) {
	bad := strings.Repeat("g", 40)
	for name, edit := range map[string]func(*Candidate){
		"base commit": func(c *Candidate) { c.BaseCommit = bad },
		"base tree":   func(c *Candidate) { c.BaseTree = bad },
		"commit":      func(c *Candidate) { c.Commit = bad },
		"tree":        func(c *Candidate) { c.Tree = bad },
	} {
		c := opCandidate(opProduct)
		edit(c)
		t.Run(name, func(t *testing.T) { requireCode(t, c.Validate(), "candidate-object") })
	}
}

func TestGenerationNeedsBoth(t *testing.T) {
	requireCode(t, Generation{Requested: 1}.checkCurrent(), "generation-shape")
	requireCode(t, Generation{Recorded: 1}.checkCurrent(), "generation-shape")
}

// An approved revision met by a reference without one cannot be compared; another brief is refused.
func TestSubjectWithoutARevision(t *testing.T) {
	approved := workref.Subject{LogicalKey: opUUID, Revision: 2}
	requireCode(t, CheckSubject(approved, workref.Subject{LogicalKey: opUUID}), "work-subject")
	if e := CheckSubject(approved, workref.Subject{LogicalKey: opUUID}).(*Refusal); e.State != "could-not-check" {
		t.Errorf("a missing revision is %s", e.State)
	}
	if e := CheckSubject(approved, workref.Subject{LogicalKey: "other"}).(*Refusal); e.State == "could-not-check" {
		t.Error("another brief is only unknown")
	}
}

func TestTheIdentityOfWork(t *testing.T) {
	good := WorkIdentity{Brief: "example:widgets:build:07", Instance: "inst-one", Node: "inst-one.check", Attempt: "inst-one.check.a1"}
	for name, c := range map[string]struct {
		change func(*WorkIdentity)
		good   bool
	}{
		"as it is":                    {func(*WorkIdentity) {}, true},
		"no brief":                    {func(w *WorkIdentity) { w.Brief = "x" }, false},
		"no instance's name":          {func(w *WorkIdentity) { w.Instance, w.Node, w.Attempt = "one", "one.check", "one.check.a1" }, false},
		"a node of another instance":  {func(w *WorkIdentity) { w.Node, w.Attempt = "check", "check.a1" }, false},
		"an attempt of another node":  {func(w *WorkIdentity) { w.Attempt = "1" }, false},
		"an attempt without a number": {func(w *WorkIdentity) { w.Attempt = "inst-one.check.a0" }, false},
	} {
		w := good
		if c.change(&w); (w.Validate() == nil) != c.good {
			t.Errorf("%s: %v", name, w.Validate())
		}
	}
}
