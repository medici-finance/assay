package milestone

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/domain"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
)

const msAt = "2026-11-09T12:00:00Z"

type msSelector []domain.Provenance

func (s msSelector) Select(w domain.WorkIdentity, c domain.Candidate, d, e string) (domain.Provenance, bool) {
	for _, p := range s {
		if p.Work == w && p.Candidate == c && p.Duty == d && p.Evidence == e {
			return p, true
		}
	}
	return domain.Provenance{}, false
}

// msComment is a comment and what became of it.
type msComment struct {
	tree.Comment
	gone, elsewhere bool // deleted, or on another issue
}

var msDriver, msOther = fact.Actor{Login: "driver-login", UID: 5, Kind: "human"}, fact.Actor{Login: "other-login", UID: 6, Kind: "human"}

type msSources struct {
	raw           map[domain.EvidencePointer][]byte
	protected     map[domain.EvidencePointer]domain.Completeness
	record        record
	authority     domain.EvidencePointer
	paths         map[string]tree.PathKind
	briefs        []domain.MilestoneBriefObservation
	prerequisites []domain.MilestonePrereqObservation
	comments      map[int64]msComment
	complete      bool
	alone         bool // nobody knows who answers for the person
	unselected    bool // the contract reads, and nobody knows what it selects or what was there with it
	missing       map[domain.EvidencePointer]bool
	asked         []domain.EvidencePointer
}

func (s *msSources) ReadAt(p domain.EvidencePointer) ([]byte, error) {
	s.asked = append(s.asked, p)
	if s.missing[p] {
		return nil, errors.New("unavailable")
	}
	b, ok := s.raw[p]
	if !ok {
		return nil, errors.New("not selected")
	}
	return b, nil
}
func (s *msSources) Protected(p domain.EvidencePointer) domain.Completeness {
	s.asked = append(s.asked, p)
	return s.protected[p]
}
func (s *msSources) Contract(p domain.EvidencePointer) (domain.EvidencePointer, map[string]tree.PathKind, error) {
	s.asked = append(s.asked, p)
	if _, ok := s.raw[p]; !ok || s.unselected {
		return domain.EvidencePointer{}, nil, errors.New("not selected")
	}
	return s.authority, s.paths, nil
}
func (s *msSources) Brief(c domain.MilestoneContributor) (domain.MilestoneBriefObservation, error) {
	for _, o := range s.briefs {
		if o.Contributor.Brief == c.Brief {
			return o, nil
		}
	}
	return domain.MilestoneBriefObservation{}, errors.New("unavailable")
}
func (s *msSources) Prerequisite(p domain.MilestonePrerequisite) (domain.MilestonePrereqObservation, error) {
	for _, o := range s.prerequisites {
		if o.Receipt.Milestone == p.Milestone {
			return o, nil
		}
	}
	return domain.MilestonePrereqObservation{}, errors.New("unavailable")
}
func (s *msSources) Lineage(actor domain.Actor) ([]string, error) {
	if s.alone {
		return nil, errors.New("not known")
	}
	return []string{actor.ID, "principal:driver"}, nil
}
func (s *msSources) Decisions(string, int) (ids []int64, err error) {
	for id, c := range s.comments {
		if !c.elsewhere {
			ids = append(ids, id)
		}
	}
	if !s.complete {
		err = errors.New("the list ends early")
	}
	return ids, err
}

type msFixture struct {
	m   domain.MilestoneManifest
	s   *msSources
	req Receipt
	t   *tree.Tree
}

func msPointer(path string, raw []byte) domain.EvidencePointer {
	return domain.EvidencePointer{Repository: "example-org/widgets", Commit: strings.Repeat("3", 40), Path: path, Digest: domain.ContentDigest(raw)}
}
func msJSON(v any) []byte {
	b, _ := json.Marshal(v)
	var tree any
	_ = json.Unmarshal(b, &tree)
	b, _ = json.Marshal(tree)
	return b
}
func msSetup(t *testing.T) *msFixture {
	t.Helper()
	s := &msSources{raw: map[domain.EvidencePointer][]byte{}, protected: map[domain.EvidencePointer]domain.Completeness{}, complete: true, comments: map[int64]msComment{}, missing: map[domain.EvidencePointer]bool{},
		paths: map[string]tree.PathKind{"src.go": tree.File, "evidence/receipt.json": tree.File}}
	world := &tree.Tree{Repo: "example-org/widgets", Config: &tree.Config{Humans: map[string]fact.Actor{"driver": msDriver, "outsider": msOther}},
		Forge: &tree.Forge{Issues: map[int]*tree.Issue{17: {Number: 17, Body: "<!-- milestone-decision: example:widgets:build:m-01@1 -->"}}}}
	world.Reg.Cell, world.Reg.Self, world.Reg.Aliases = "example", "widgets", map[string]tree.Alias{"widgets": {Cell: "example", Repo: world.Repo}}
	sc, e := scopeOf(world)
	if e != nil {
		t.Fatal(e)
	}
	contract, e := os.ReadFile("../../testdata/milestone-support/06/contract.md")
	if e != nil {
		t.Fatal(e)
	}
	cp := msPointer("docs/streams/build/milestones/m-01-build.md", contract)
	s.raw[cp] = contract
	s.protected[cp] = domain.Present
	policy := domain.MilestoneAuthority{Schema: domain.MilestoneAuthoritySchema, Milestone: "example:widgets:build:m-01@1", DecisionIssue: 17, Humans: []string{"human:driver"}, Duty: domain.DutyPolicy{Duty: "verify", Against: []string{"author"}, MinProof: "attested"}, SeparateAcceptor: true}
	pb := msJSON(policy)
	ap := msPointer("evidence/authority.json", pb)
	s.raw[ap] = pb
	s.protected[ap] = domain.Present
	s.authority = ap
	p := &plan{}
	s.record, _ = parse(p, sc, "build", "milestones/m-01-build.md", string(contract), s.paths)
	if len(p.refused)+len(p.unknown) > 0 {
		t.Fatalf("contract: %+v %+v", p.refused, p.unknown)
	}
	c := domain.Candidate{Repository: "example-org/widgets", BaseCommit: strings.Repeat("1", 40), BaseTree: strings.Repeat("2", 40), Commit: strings.Repeat("3", 40), Tree: strings.Repeat("4", 40), ManifestDigest: domain.ContentDigest([]byte("manifest"))}
	r := domain.Record{Work: domain.WorkIdentity{Instance: "inst-example-07", Node: "inst-example-07.verify", Attempt: "inst-example-07.verify.a1"}, Candidate: c,
		Acceptance: &domain.AcceptanceBinding{Version: 1, Digest: domain.ContentDigest([]byte("definition")), Candidate: c}, Generation: domain.Generation{Requested: 1, Recorded: 1}}
	env := domain.ContentDigest([]byte("environment"))
	m := domain.MilestoneManifest{Schema: domain.MilestoneReceiptSchema, Milestone: s.record.ref(), Contract: cp, Authority: ap, ObservedAt: msAt, Evaluator: "fixture-evaluator@1", Subject: domain.MilestoneSubject{Candidates: []domain.Candidate{r.Candidate}, Artifacts: []string{}, Environment: env, Configuration: domain.ContentDigest([]byte("configuration")), Interface: "build-api@1", Profile: "production"}, Contributors: []domain.MilestoneContributor{}, Criteria: []domain.MilestoneCriterionResult{}, Prerequisites: []domain.MilestonePrerequisite{}}
	for i, pin := range s.record.contributes {
		rr := r
		rr.Work.Brief = pin.Compatibility
		num := pin.Number
		srcRaw := []byte("brief " + num)
		src := msPointer("docs/streams/build/brief-"+num+".md", srcRaw)
		s.raw[src] = srcRaw
		evRaw := []byte("independent verification " + num)
		ep := msPointer("evidence/verify-"+num+".json", evRaw)
		ep.Anchor = "1"
		s.raw[ep] = evRaw
		one := domain.MilestoneContributor{Brief: pin.String(), UUID: "00000000-0000-4000-8000-00000000000" + strconv.Itoa(i+1), Revision: 1, Source: src, Evidence: []domain.EvidencePointer{ep}}
		m.Contributors = append(m.Contributors, one)
		o := domain.Assessment{Work: rr.Work, Candidate: c, Generation: 1, AcceptanceVersion: 1, AcceptanceDigest: rr.Acceptance.Digest}
		verify := domain.Actor{ID: "human:verifier", Kind: "human"}
		p := domain.Provenance{Schema: domain.ProvenanceSchema, Requires: []string{"provenance@1"}, Work: rr.Work, Candidate: rr.Candidate, Contract: domain.ContractBinding{Version: rr.Acceptance.Version, Digest: rr.Acceptance.Digest}, Duty: "verify", Evidence: ep.Digest, Requester: verify, Represented: verify, Executor: verify, Responsible: "principal:verifier", Delegation: []string{}, Sponsor: "principal:sponsor", Issuer: "app:fixture", Key: "key:fixture", Capture: domain.Capture{Actor: verify, Source: "witness", ObservedAt: msAt}, Environment: domain.Environment{ManifestDigest: env}, DeclaredProof: "attested", Corroboration: domain.Corroboration{Attribution: "corroborated", Lineage: "corroborated", Execution: "corroborated", Signature: "claimed", Custody: "missing"}}
		author := p
		author.Duty = "author"
		author.Executor = domain.Actor{ID: "agent:author", Kind: "agent-session"}
		author.Requester = author.Executor
		author.Represented = author.Executor
		author.Responsible = "principal:author"
		author.Capture.Actor = author.Executor
		claims := []domain.Provenance{p, author}
		s.briefs = append(s.briefs, domain.MilestoneBriefObservation{Contributor: one, Status: "done", Record: rr, Assessment: o, Supported: true, Claims: claims, Selector: msSelector(append([]domain.Provenance(nil), claims...))})
		m.Criteria = append(m.Criteria, domain.MilestoneCriterionResult{ID: "C0" + strconv.Itoa(i+1), Result: "pass", ObservedAt: msAt, Verifier: verify, Provenance: ep, Evidence: []domain.EvidencePointer{ep}})
	}
	prereq := domain.MilestonePrerequisite{Milestone: "example:widgets:build:m-02@1", Manifest: domain.ContentDigest([]byte("prerequisite receipt")), Decision: domain.DecisionPointer{Repository: "example-org/widgets", Issue: 18, Comment: 180, Digest: domain.ContentDigest([]byte("prerequisite decision"))}, Environment: env, Interface: m.Subject.Interface, Profile: m.Subject.Profile}
	m.Prerequisites = append(m.Prerequisites, prereq)
	s.prerequisites = []domain.MilestonePrereqObservation{{Receipt: prereq, Historical: true, State: "supported"}}
	f := &msFixture{m: m, s: s, t: world}
	f.req = Receipt{DecisionIssue: 17, Current: domain.MilestoneInputs{CurrentContract: cp, CurrentMilestone: m.Milestone, CurrentSubject: m.Subject, ObservedAt: msAt, ValidUntil: "2026-11-10T12:00:00Z", Evaluator: m.Evaluator, Requirements: readercaps.Requirements{Schema: readercaps.RequirementsSchema, Required: []readercaps.Operation{}}}}
	f.publish()
	f.decision(170, "accept", nil, msDriver)
	return f
}
func (f *msFixture) publish() {
	raw, e := f.m.Canonical()
	if e != nil {
		raw = msJSON(f.m)
	}
	p := msPointer("evidence/receipt.json", raw)
	f.s.raw[p] = raw
	f.req.Manifest = p
}

// rewrite puts other text in the contract, with a receipt and an acceptance that name it.
func (f *msFixture) rewrite(old, text string) {
	raw := []byte(strings.Replace(string(f.s.raw[f.m.Contract]), old, text, 1))
	f.m.Contract = msPointer(f.m.Contract.Path, raw)
	f.s.raw[f.m.Contract], f.s.protected[f.m.Contract], f.req.Current.CurrentContract = raw, domain.Present, f.m.Contract
	f.publish()
	f.decision(170, "accept", nil, msDriver)
}
func (f *msFixture) decision(id int64, disposition string, replaces *domain.DecisionPointer, by fact.Actor) {
	p := domain.MilestoneDecisionPayload{Schema: domain.MilestoneDecisionSchema, Milestone: f.m.Milestone, Contract: f.m.Contract, Manifest: f.req.Manifest.Digest, Disposition: disposition, Replaces: replaces}
	f.s.comments[id] = msComment{Comment: tree.Comment{ID: id, Author: by, Body: string(msJSON(p)), At: time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)}}
}
func (f *msFixture) run(t *testing.T) domain.MilestoneAssessment {
	t.Helper()
	list := tree.Read[tree.Comment]()
	for _, id := range slices.Sorted(maps.Keys(f.s.comments)) {
		if c := f.s.comments[id]; !c.gone && !c.elsewhere {
			list.Add(c.Comment)
		}
	}
	f.t.Forge.Issues[17].Comments = list
	a := ReadReceipt(f.t, f.req, f.s)
	for _, p := range f.s.asked {
		if p.Validate() != nil {
			t.Errorf("the host is asked for %+v, which names no file", p)
		}
	}
	return a
}
func msSupported(t *testing.T, a domain.MilestoneAssessment) {
	t.Helper()
	if a.State != "supported" || len(a.History) != 1 || a.AcceptanceOutstanding {
		t.Fatalf("want supported exact receipt: %+v", a)
	}
}
func msNotSupported(t *testing.T, a domain.MilestoneAssessment) {
	t.Helper()
	if a.State == "supported" {
		t.Fatalf("unsafe acceptance: %+v", a)
	}
}

func msReason(t *testing.T, a domain.MilestoneAssessment, code string) {
	t.Helper()
	msNotSupported(t, a)
	if !slices.Contains(a.Blockers, code) && !slices.Contains(a.Unknowns, code) {
		t.Fatalf("want reason %s: %+v", code, a)
	}
}

func TestMilestoneAcceptSubject(t *testing.T) {
	msSupported(t, msSetup(t).run(t))
	cases := map[string]func(*msFixture){
		"no-receipt": func(f *msFixture) { f.s.comments = map[int64]msComment{} },
		"reject":     func(f *msFixture) { f.decision(170, "reject", nil, msDriver) },
		"hold":       func(f *msFixture) { f.decision(170, "hold", nil, msDriver) },
		"profile":    func(f *msFixture) { f.req.Current.CurrentSubject.Profile = "staging" },
		"environment": func(f *msFixture) {
			f.req.Current.CurrentSubject.Environment = domain.ContentDigest([]byte("other environment"))
		},
		"configuration": func(f *msFixture) {
			f.req.Current.CurrentSubject.Configuration = domain.ContentDigest([]byte("other config"))
		},
		"interface": func(f *msFixture) { f.req.Current.CurrentSubject.Interface = "build-api@2" },
		"candidate": func(f *msFixture) {
			f.req.Current.CurrentSubject.Candidates = append([]domain.Candidate(nil), f.m.Subject.Candidates...)
			f.req.Current.CurrentSubject.Candidates[0].Commit = strings.Repeat("7", 40)
		},
		"version":       func(f *msFixture) { f.req.Current.CurrentMilestone = "example:widgets:build:m-01@2" },
		"source-commit": func(f *msFixture) { f.req.Current.CurrentContract.Commit = strings.Repeat("7", 40) },
		"source-path":   func(f *msFixture) { f.req.Current.CurrentContract.Path = "other.md" },
		"prerequisite-profile": func(f *msFixture) {
			f.m.Prerequisites[0].Profile = "staging"
			f.s.prerequisites[0].Receipt = f.m.Prerequisites[0]
		},
		"swapped-criterion-proof": func(f *msFixture) {
			f.m.Criteria[1].Provenance = f.m.Criteria[0].Provenance
			f.m.Criteria[1].Evidence = f.m.Criteria[0].Evidence
		},
		"missing-criterion":   func(f *msFixture) { f.m.Criteria = f.m.Criteria[:1] },
		"extra-criterion":     func(f *msFixture) { c := f.m.Criteria[0]; c.ID = "C03"; f.m.Criteria = append(f.m.Criteria, c) },
		"duplicate-criterion": func(f *msFixture) { f.m.Criteria = append(f.m.Criteria, f.m.Criteria[0]) },
		"failed-criterion":    func(f *msFixture) { f.m.Criteria[0].Result = "fail" },
		"criterion-verifier":  func(f *msFixture) { f.m.Criteria[0].Verifier.ID = "human:outsider" },
		"brief-revision":      func(f *msFixture) { f.m.Contributors[0].Revision++ },
		"brief-uuid":          func(f *msFixture) { f.m.Contributors[0].UUID = "00000000-0000-4000-8000-000000000099" },
		"latest-second-contributor": func(f *msFixture) {
			f.s.briefs[1].Contributor.Evidence = append([]domain.EvidencePointer(nil), f.s.briefs[1].Contributor.Evidence...)
			f.s.briefs[1].Contributor.Evidence[0].Commit = strings.Repeat("8", 40)
		},
		"wrong-prerequisite": func(f *msFixture) { f.m.Prerequisites[0].Manifest = domain.ContentDigest([]byte("other receipt")) },
		"work-remaining":     func(f *msFixture) { f.s.briefs[0].Status = "verified" },
		"withdrawn":          func(f *msFixture) { f.s.briefs[1].Status = "withdrawn" },
		"wrong-actor":        func(f *msFixture) { c := f.s.comments[170]; c.Author = msOther; f.s.comments[170] = c },
		"bot":                func(f *msFixture) { c := f.s.comments[170]; c.Author.Kind = "app"; f.s.comments[170] = c },
		"edited":             func(f *msFixture) { c := f.s.comments[170]; c.Edited = true; f.s.comments[170] = c },
		"deleted":            func(f *msFixture) { c := f.s.comments[170]; c.gone = true; f.s.comments[170] = c },
		"wrong-issue":        func(f *msFixture) { c := f.s.comments[170]; c.elsewhere = true; f.s.comments[170] = c },
		"failed-brief-witness": func(f *msFixture) {
			f.s.briefs[0].Supported = false
		},
		"missing-selector": func(f *msFixture) { f.s.briefs[0].Selector = nil },
		"forged-provenance": func(f *msFixture) {
			f.s.briefs[0].Claims = append([]domain.Provenance(nil), f.s.briefs[0].Claims...)
			f.s.briefs[0].Claims[0].Responsible = "principal:forged"
		},
		"shared-lineage": func(f *msFixture) {
			for i := range f.s.briefs {
				claims := append([]domain.Provenance(nil), f.s.briefs[i].Claims...)
				claims[0].Responsible = claims[1].Responsible
				f.s.briefs[i].Claims = claims
				f.s.briefs[i].Selector = msSelector(claims)
			}
		},
		"acceptor-is-verifier": func(f *msFixture) {
			for i := range f.s.briefs {
				claims := append([]domain.Provenance(nil), f.s.briefs[i].Claims...)
				claims[0].Delegation = []string{"human:driver"}
				f.s.briefs[i].Claims = claims
				f.s.briefs[i].Selector = msSelector(claims)
			}
		},
		"unmerged-policy":    func(f *msFixture) { f.s.protected[f.m.Authority] = domain.Missing },
		"unmerged-contract":  func(f *msFixture) { f.s.protected[f.m.Contract] = domain.Missing },
		"unknown-protection": func(f *msFixture) { delete(f.s.protected, f.m.Contract) },
		"unsupported-semantics": func(f *msFixture) {
			f.req.Current.Requirements.Required = []readercaps.Operation{{Operation: "accept", Schemas: []string{domain.MilestoneReceiptSchema}, Semantics: []string{"future@9"}}}
		},
	}
	expected := map[string]string{"no-receipt": "acceptance-outstanding", "reject": "acceptance-outstanding", "hold": "acceptance-outstanding", "profile": "current-subject", "environment": "current-subject", "configuration": "current-subject", "interface": "current-subject", "candidate": "current-subject", "version": "current-subject", "source-commit": "current-subject", "source-path": "current-subject", "prerequisite-profile": "prerequisite-profile", "swapped-criterion-proof": "criterion-provenance", "missing-criterion": "criterion-missing", "extra-criterion": "contract-set", "duplicate-criterion": "receipt-canonical", "failed-criterion": "criterion-failed", "criterion-verifier": "criterion-provenance", "brief-revision": "contributor-revision", "brief-uuid": "contributor-binding", "latest-second-contributor": "contributor-binding", "wrong-prerequisite": "prerequisite-receipt", "work-remaining": "work-remaining", "withdrawn": "work-remaining", "wrong-actor": "acceptance-outstanding", "bot": "acceptance-outstanding", "edited": "decision-unavailable", "deleted": "decision-unavailable", "wrong-issue": "acceptance-outstanding", "failed-brief-witness": "brief-evidence-support", "missing-selector": "provenance-uncorroborated", "forged-provenance": "provenance-not-selected", "shared-lineage": "principal-overlap", "acceptor-is-verifier": "acceptance-outstanding", "unmerged-policy": "authority-unmerged", "unmerged-contract": "contract-unmerged", "unknown-protection": "contract-protected-source-unknown", "unsupported-semantics": "receipt-capability"}

	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := msSetup(t)
			change(f)
			before := f.s.comments[170]
			f.publish()
			if before.Body != "" && before.Author == msDriver && !before.Edited && !before.gone && !before.elsewhere && name != "reject" && name != "hold" {
				f.decision(170, "accept", nil, msDriver)
			}
			a := f.run(t)
			if expected[name] == "" {
				t.Fatalf("case has no reason assertion: %s", name)
			}
			msReason(t, a, expected[name])
			if name == "bot" || name == "wrong-actor" {
				if len(a.Quarantined) != 1 || slices.Contains(a.Unknowns, "decision-unavailable") {
					t.Fatalf("refusal mapping changed: %+v", a)
				}
			}
			if name == "no-receipt" && !a.AcceptanceOutstanding {
				t.Fatalf("completion became acceptance: %+v", a)
			}
		})
	}
	// Bypass host admission: core must independently retain both protected-source
	// checks even when all producer claims and the upper validation were accepted.
	for _, kind := range []string{"contract", "authority"} {
		t.Run("inner-"+kind, func(t *testing.T) {
			f := msSetup(t)
			in := msCoreInputs(t, f)
			if kind == "contract" {
				in.ContractProtected = domain.Missing
			} else {
				in.AuthorityProtected = domain.Missing
			}
			a := domain.AssessMilestone(f.m, in)
			msReason(t, a, kind+"-unmerged")
			if len(a.History) != 0 {
				t.Fatalf("unmerged source established authority: %+v", a)
			}
		})
	}
	t.Run("inner-policy-subject", func(t *testing.T) {
		f := msSetup(t)
		in := msCoreInputs(t, f)
		in.Policy.Milestone = "example:widgets:build:m-02@1"
		msReason(t, domain.AssessMilestone(f.m, in), "authority-policy")
	})
	t.Run("inner-policy-issue", func(t *testing.T) {
		f := msSetup(t)
		in := msCoreInputs(t, f)
		in.Decisions[0].Pointer.Issue = 99
		msReason(t, domain.AssessMilestone(f.m, in), "decision-binding")
	})
	t.Run("coverage-selection", func(t *testing.T) {
		f := msSetup(t)
		f.req.Manifest.Path = "evidence/unlinked.json"
		f.s.raw[f.req.Manifest] = msJSON(f.m)
		msReason(t, f.run(t), "receipt-not-in-coverage")
	})

	t.Run("inner-missing-lineage", func(t *testing.T) {
		f := msSetup(t)
		in := msCoreInputs(t, f)
		in.Decisions[0].Lineage = nil
		a := domain.AssessMilestone(f.m, in)
		msNotSupported(t, a)
		if !slices.Contains(a.Unknowns, "decision-lineage") {
			t.Fatalf("missing identity lineage treated as independence: %+v", a)
		}
	})
	t.Run("unknown-payload", func(t *testing.T) {
		f := msSetup(t)
		c := f.s.comments[170]
		c.Body = strings.Replace(c.Body, "milestone-decision-v1", "milestone-decision-v9", 1)
		f.s.comments[170] = c
		msReason(t, f.run(t), "decision-binding")
	})
	t.Run("discussion-is-not-accept", func(t *testing.T) {
		f := msSetup(t)
		c := f.s.comments[170]
		c.Body = "Approved example:widgets:build:m-01@1 in discussion"
		f.s.comments[170] = c
		msReason(t, f.run(t), "acceptance-outstanding")
	})
	t.Run("duplicate-payload-key", func(t *testing.T) {
		f := msSetup(t)
		c := f.s.comments[170]
		c.Body = strings.Replace(c.Body, `"disposition":"accept"`, `"disposition":"reject","disposition":"accept"`, 1)
		f.s.comments[170] = c
		msReason(t, f.run(t), "decision-unavailable")
	})
	t.Run("untrusted-current-envelope", func(t *testing.T) {
		f := msSetup(t)
		in := msCoreInputs(t, f)
		f.req.Current = in
		f.s.comments = map[int64]msComment{}
		a := f.run(t)
		msNotSupported(t, a)
		if !a.AcceptanceOutstanding {
			t.Fatal("inherited producer decision")
		}
	})

	t.Run("pointer-path-class", func(t *testing.T) {
		for _, bad := range []string{"..", ".", "../file", "dir/../../file", "/absolute", "dir\\file"} {
			p := msSetup(t).m.Contract
			p.Path = bad
			if e := p.Validate(); e == nil {
				t.Fatalf("unsafe pointer path accepted: %q", bad)
			}
		}
		f := msSetup(t)
		f.m.Contributors[0].Source.Path = ".."
		f.publish()
		msReason(t, f.run(t), "receipt-canonical")
	})

}

func msCoreInputs(t *testing.T, f *msFixture) domain.MilestoneInputs {
	t.Helper()
	in := f.req.Current
	in.Definition = domain.MilestoneDefinition{Milestone: f.m.Milestone, Source: f.m.Contract, Authority: f.m.Authority, Contributors: f.s.record.contributes, Prerequisites: []string{f.m.Prerequisites[0].Milestone}, Criteria: []string{"C01", "C02"}, CoverageKnown: true, CriterionContributors: map[string][]string{"C01": {f.m.Contributors[0].Brief}, "C02": {f.m.Contributors[1].Brief}}}
	if e := json.Unmarshal(f.s.raw[f.m.Authority], &in.Policy); e != nil {
		t.Fatal(e)
	}
	in.Policy.Source = f.m.Authority
	sc, _ := scopeOf(f.t)
	in.Owner, in.Registry = *sc.owner, sc.reg
	in.ContractProtected = domain.Present
	in.AuthorityProtected = domain.Present
	in.Briefs = f.s.briefs
	in.Prerequisites = f.s.prerequisites
	in.DecisionsComplete = true
	for _, p := range domain.MilestoneEvidencePointers(f.m) {
		in.Evidence = append(in.Evidence, domain.MilestoneEvidenceObservation{Pointer: p, State: domain.Present})
	}
	c := f.s.comments[170]
	var payload domain.MilestoneDecisionPayload
	_ = json.Unmarshal([]byte(c.Body), &payload)
	in.Decisions = []domain.MilestoneDecision{{Pointer: domain.DecisionPointer{Repository: "example-org/widgets", Issue: 17, Comment: 170, Digest: domain.ContentDigest([]byte(c.Body))}, Payload: payload, Actor: domain.Actor{ID: "human:driver", Kind: "human"}, Authenticated: true, Lineage: []string{"human:driver", "principal:driver"}}}
	return in
}

// regression: #10207
// regression: #10207
func TestMilestoneRevocation(t *testing.T) {
	f := msSetup(t)
	baseline := f.run(t)
	msSupported(t, baseline)
	ptr := baseline.History[0].Decision
	f.decision(171, "revoke", &ptr, msDriver)
	a := f.run(t)
	msNotSupported(t, a)
	if len(a.History) != 1 || !a.History[0].Revoked || a.History[0].Decision != ptr || a.History[0].Manifest != baseline.History[0].Manifest || a.State != "blocked" {
		t.Fatalf("revocation erased history: %+v", a)
	}
	cases := map[string]func(*msFixture){
		"stale":                func(f *msFixture) { f.req.Current.ObservedAt = "2026-11-11T12:00:00Z" },
		"missing-evidence":     func(f *msFixture) { f.s.missing[f.m.Contributors[0].Evidence[0]] = true },
		"changed-profile":      func(f *msFixture) { f.req.Current.CurrentSubject.Profile = "staging" },
		"new-version":          func(f *msFixture) { f.req.Current.CurrentMilestone = "example:widgets:build:m-01@2" },
		"partial-thread":       func(f *msFixture) { f.s.complete = false },
		"unknown-prerequisite": func(f *msFixture) { f.s.prerequisites[0].State = "unknown" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := msSetup(t)
			change(f)
			a := f.run(t)
			msNotSupported(t, a)
			if len(a.History) != 1 || a.History[0].Revoked || a.History[0].Unchecked || len(a.Unknowns) == 0 {
				t.Fatalf("history/current conflated: %+v", a)
			}
		})
	}
	// What cannot be observed now, or no longer holds, takes no acceptance back and proves none.
	for name, c := range map[string]struct {
		code   string
		change func(*msFixture)
	}{
		"contributor-unobserved":  {"contributor-unavailable", func(f *msFixture) { f.s.briefs = f.s.briefs[1:] }},
		"contributor-unsupported": {"brief-evidence-support", func(f *msFixture) { f.s.briefs[0].Supported = false }},
		"contributor-not-done":    {"work-remaining", func(f *msFixture) { f.s.briefs[0].Status = "verified" }},
		"contributor-no-status":   {"contributor-status", func(f *msFixture) { f.s.briefs[0].Status = "" }},
		"no-prerequisite":         {"prerequisite-receipt", func(f *msFixture) { f.s.prerequisites = nil }},
		"no-manifest":             {"receipt-unavailable", func(f *msFixture) { f.s.missing[f.req.Manifest] = true }},
		"no-contract":             {"contract-unavailable", func(f *msFixture) { f.s.missing[f.m.Contract] = true }},
		"contract-not-selected":   {"contract-unavailable", func(f *msFixture) { delete(f.s.raw, f.m.Contract) }},
		"contract-unselected":     {"contract-unavailable", func(f *msFixture) { f.s.unselected = true }},
		"contract-files-unlisted": {"contract-unavailable", func(f *msFixture) { f.s.paths = nil }},
		"no-manifest-unselected": {"contract-unavailable", func(f *msFixture) {
			f.s.missing[f.req.Manifest], f.s.unselected = true, true
		}},
		"no-authority-odd-name": {"authority-unavailable", func(f *msFixture) {
			f.s.missing[f.m.Authority] = true
			f.t.Config.Humans["jos\u00e9"] = fact.Actor{Login: "jose-login", UID: 7, Kind: "human"}
		}},
		"no-authority":         {"authority-unavailable", func(f *msFixture) { f.s.missing[f.m.Authority] = true }},
		"contract-protection":  {"contract-protected-source-unknown", func(f *msFixture) { delete(f.s.protected, f.m.Contract) }},
		"authority-protection": {"authority-protected-source-unknown", func(f *msFixture) { delete(f.s.protected, f.m.Authority) }},
		"no-manifest-no-contract": {"contract-unavailable", func(f *msFixture) {
			f.s.missing[f.req.Manifest] = true
			delete(f.s.raw, f.m.Contract)
		}},
		"no-file-at-all": {"receipt-unavailable", func(f *msFixture) {
			for p := range f.s.raw {
				f.s.missing[p] = true
			}
		}},
	} {
		t.Run("kept-"+name, func(t *testing.T) {
			f := msSetup(t)
			c.change(f)
			a := f.run(t)
			msReason(t, a, c.code)
			if len(a.History) != 1 || a.History[0].Decision != ptr || a.History[0].Manifest != baseline.History[0].Manifest || !a.History[0].Unchecked || a.AcceptanceOutstanding {
				t.Fatalf("the acceptance is gone from the history: %+v", a)
			}
			if said, ok := Accepted(a); ok {
				t.Fatalf("the report is told %+v", said)
			}
			if c.code != "work-remaining" && !slices.Contains(a.Unknowns, c.code) {
				t.Fatalf("nobody could look, and that is no fault: %+v", a)
			}
		})
	}
	// What was seen and speaks against the receipt or the person leaves no history, whatever else is gone.
	outsider := func(f *msFixture) { f.decision(170, "accept", nil, msOther) }
	noContract := func(f *msFixture) { f.s.missing[f.m.Contract] = true }
	noManifest := func(f *msFixture) { f.s.missing[f.req.Manifest] = true }
	for name, change := range map[string]func(*msFixture){
		"outsider-no-manifest":    func(f *msFixture) { outsider(f); noManifest(f) },
		"outsider-no-contract":    func(f *msFixture) { outsider(f); noContract(f) },
		"outsider-no-contributor": func(f *msFixture) { outsider(f); f.s.briefs = nil },
		"unmerged-no-manifest":    func(f *msFixture) { noManifest(f); f.s.protected[f.m.Authority] = domain.Missing },
		"unmerged-no-contract":    func(f *msFixture) { noContract(f); f.s.protected[f.m.Contract] = domain.Missing },
		"failed-no-contract": func(f *msFixture) {
			f.m.Criteria[0].Result = "fail"
			f.publish()
			f.decision(170, "accept", nil, msDriver)
			noContract(f)
		},
		"contributor-no-contract": func(f *msFixture) {
			noContract(f)
			for i := range f.s.briefs {
				f.s.briefs[i].Claims[0].Delegation = []string{"human:driver"}
				f.s.briefs[i].Selector = msSelector(f.s.briefs[i].Claims)
			}
		},
		"other-policy-no-manifest": func(f *msFixture) {
			b := []byte(strings.Replace(string(f.s.raw[f.m.Authority]), "m-01@1", "m-02@1", 1))
			f.s.authority = msPointer("evidence/other.json", b)
			f.s.raw[f.s.authority], f.s.protected[f.s.authority] = b, domain.Present
			noManifest(f)
		},
		"other-receipt-asked":       func(f *msFixture) { noManifest(f); f.req.Manifest.Digest = domain.ContentDigest([]byte("x")) },
		"other-version-no-manifest": func(f *msFixture) { noManifest(f); f.req.Current.CurrentMilestone = "example:widgets:build:m-01@2" },
		"odd-name-no-authority": func(f *msFixture) { // no policy can name this person
			by := fact.Actor{Login: "jose-login", UID: 7, Kind: "human"}
			f.t.Config.Humans["jos\u00e9"], f.s.missing[f.m.Authority] = by, true
			f.decision(170, "accept", nil, by)
		},
		"elsewhere-no-manifest-unselected": func(f *msFixture) {
			f.req.Manifest.Path, f.s.unselected = "evidence/unlinked.json", true
		},
		"no-manifest-odd-contract":   func(f *msFixture) { noManifest(f); f.req.Current.CurrentContract.Path = "../contract.md" },
		"prerequisite-never-had":     func(f *msFixture) { f.s.prerequisites[0].Historical = false },
		"prerequisite-other-receipt": func(f *msFixture) { f.s.prerequisites[0].Receipt.Manifest = domain.ContentDigest([]byte("x")) },
		"proof-of-another": func(f *msFixture) {
			f.s.briefs = f.s.briefs[1:] // the first is unseen, and the second criterion is the second's to prove
			f.m.Criteria[1].Provenance, f.m.Criteria[1].Evidence = f.m.Criteria[0].Provenance, f.m.Criteria[0].Evidence
			f.publish()
			f.decision(170, "accept", nil, msDriver)
		},
	} {
		t.Run("none-"+name, func(t *testing.T) {
			f := msSetup(t)
			change(f)
			a := f.run(t)
			msNotSupported(t, a)
			if len(a.History) != 0 {
				t.Fatalf("an acceptance that never held is in the history: %+v", a)
			}
		})
	}
	// A lost file hides what it says itself and nothing else: a fault that can still be seen counts.
	noAuthority := func(f *msFixture) { f.s.missing[f.m.Authority] = true }
	again := func(f *msFixture) { f.publish(); f.decision(170, "accept", nil, msDriver) }
	late := "2026-11-09T12:00:01Z"
	for name, c := range map[string]struct {
		code   string
		needs  string // what nobody can see it without
		change func(*msFixture)
	}{
		"contributor-uuid": {"contributor-binding", "", func(f *msFixture) {
			f.s.briefs[0].Contributor.UUID = "00000000-0000-4000-8000-000000000099"
		}},
		"brief-candidate":    {"brief-subject", "", func(f *msFixture) { f.s.briefs[0].Record.Candidate.Commit = strings.Repeat("7", 40) }},
		"brief-name":         {"brief-subject", "", func(f *msFixture) { f.s.briefs[0].Record.Work.Brief = "build/99" }},
		"brief-generation":   {"stale-generation", "", func(f *msFixture) { f.s.briefs[0].Assessment.Generation++ }},
		"claim-forged":       {"provenance-not-selected", "", func(f *msFixture) { f.s.briefs[0].Claims[0].Responsible = "principal:forged" }},
		"duty-twice":         {"duty-ambiguous", "", func(f *msFixture) { f.s.briefs[0].Claims = append(f.s.briefs[0].Claims, f.s.briefs[0].Claims[0]) }},
		"prerequisite-never": {"prerequisite-receipt", "", func(f *msFixture) { f.s.prerequisites[0].Historical = false }},
		"prerequisite-other": {"prerequisite-receipt", "", func(f *msFixture) { f.s.prerequisites[0].Receipt.Manifest = domain.ContentDigest([]byte("x")) }},
		"prerequisite-profile": {"prerequisite-profile", "", func(f *msFixture) {
			f.m.Prerequisites[0].Profile = "staging"
			f.s.prerequisites[0].Receipt = f.m.Prerequisites[0]
			again(f)
		}},
		"criterion-late":      {"criterion-after-receipt", "", func(f *msFixture) { f.m.Criteria[0].ObservedAt = late; again(f) }},
		"criterion-verifier":  {"criterion-provenance", "", func(f *msFixture) { f.m.Criteria[0].Verifier.ID = "human:outsider"; again(f) }},
		"criterion-missing":   {"criterion-missing", "contract", func(f *msFixture) { f.m.Criteria = f.m.Criteria[:1]; again(f) }},
		"contributor-missing": {"contributor-missing", "contract", func(f *msFixture) { f.m.Contributors = f.m.Contributors[:1]; again(f) }},
		"contributor-name":    {"contributor-missing", "", func(f *msFixture) { f.m.Contributors[0].Brief = "example:gone:build:b-07"; again(f) }},
		"contributor-revision": {"contributor-revision", "contract", func(f *msFixture) {
			f.m.Contributors[0].Revision++
			f.s.briefs[0].Contributor = f.m.Contributors[0]
			again(f)
		}},
		"prerequisite-missing": {"prerequisite-missing", "contract", func(f *msFixture) { f.m.Prerequisites = f.m.Prerequisites[:0]; again(f) }},
		"proof-of-another": {"criterion-provenance", "contract", func(f *msFixture) {
			f.m.Criteria[1].Provenance, f.m.Criteria[1].Evidence = f.m.Criteria[0].Provenance, f.m.Criteria[0].Evidence
			again(f)
		}},
		"claim-no-selector": {"provenance-uncorroborated", "", func(f *msFixture) { f.s.briefs[0].Selector = nil }},
		"receipt-elsewhere": {"receipt-not-in-coverage", "contract", func(f *msFixture) {
			f.req.Manifest.Path = "evidence/unlinked.json"
			f.s.raw[f.req.Manifest] = msJSON(f.m)
		}},
		"contract-no-record": {"contract-unavailable", "contract", func(f *msFixture) { f.rewrite("## Coverage", "## Other") }},
		"source-elsewhere": {"contract-coverage", "contract", func(f *msFixture) {
			f.rewrite("[src.go]", "[src.go, \"https://example.org/src.go\"]")
		}},
		"coverage": {"contract-coverage", "contract selection files", func(f *msFixture) { delete(f.s.paths, "src.go") }},
		"author-is-verifier": {"principal-overlap", "authority", func(f *msFixture) {
			f.s.briefs[0].Claims[0].Responsible = f.s.briefs[0].Claims[1].Responsible
			f.s.briefs[0].Selector = msSelector(f.s.briefs[0].Claims)
		}},
	} {
		for file, lose := range map[string]func(*msFixture){"nothing": func(*msFixture) {}, "authority": noAuthority, "contract": noContract, "selection": func(f *msFixture) { f.s.unselected = true }, "files": func(f *msFixture) { f.s.paths = nil }} {
			if slices.Contains(strings.Fields(c.needs), file) {
				continue
			}
			t.Run("seen-"+name+"-lost-"+file, func(t *testing.T) {
				f := msSetup(t)
				c.change(f)
				lose(f)
				a := f.run(t)
				msReason(t, a, c.code)
				if len(a.History) != 0 || !a.AcceptanceOutstanding {
					t.Fatalf("an acceptance that never held is in the history: %+v", a)
				}
			})
		}
	}
	t.Run("seen-coverage-lost-manifest", func(t *testing.T) {
		f := msSetup(t)
		delete(f.s.paths, "src.go")
		noManifest(f)
		a := f.run(t)
		msReason(t, a, "contract-coverage")
		if len(a.History) != 0 {
			t.Fatalf("the contract is not whole: %+v", a)
		}
	})
	t.Run("seen-proof-not-listed-unseen-contributor", func(t *testing.T) {
		f := msSetup(t)
		f.m.Criteria[0].Evidence = f.m.Criteria[1].Evidence
		again(f)
		f.s.briefs = f.s.briefs[1:]
		a := f.run(t)
		msReason(t, a, "criterion-provenance")
		if len(a.History) != 0 {
			t.Fatalf("the criterion does not list its own proof: %+v", a)
		}
	})
	// An unseen contributor explains a missing proof only if the receipt lists that proof as its own.
	for name, c := range map[string]struct{ change, lose func(*msFixture) }{
		"another-brief": {func(f *msFixture) {
			f.m.Criteria[0].Provenance, f.m.Criteria[0].Evidence = f.m.Criteria[1].Provenance, f.m.Criteria[1].Evidence
		}, func(*msFixture) {}},
		"another-time-lost-contract": {func(f *msFixture) { f.m.Criteria[1].ObservedAt = "2026-11-09T11:59:59Z" }, noContract},
	} {
		for _, unseen := range []bool{false, true} {
			t.Run("seen-proof-"+name+"-unseen-"+strconv.FormatBool(unseen), func(t *testing.T) {
				f := msSetup(t)
				c.change(f)
				again(f)
				c.lose(f)
				if unseen {
					f.s.briefs = f.s.briefs[1:]
				}
				a := f.run(t)
				msReason(t, a, "criterion-provenance")
				if len(a.History) != 0 || !a.AcceptanceOutstanding {
					t.Fatalf("nobody it is listed for could have proved it: %+v", a)
				}
			})
		}
	}
	// The policy that the receipt names stands in for the one nobody could select, and only then.
	for _, unselected := range []bool{false, true} {
		t.Run("stand-in-policy-"+strconv.FormatBool(unselected), func(t *testing.T) {
			f := msSetup(t)
			b := []byte(strings.Replace(string(f.s.raw[f.m.Authority]), "human:driver", "human:outsider", 1))
			f.m.Authority = msPointer("evidence/other.json", b)
			f.s.raw[f.m.Authority], f.s.protected[f.m.Authority], f.s.unselected = b, domain.Present, unselected
			f.publish()
			f.decision(170, "accept", nil, msOther)
			f.decision(171, "revoke", &domain.DecisionPointer{Repository: "example-org/widgets", Issue: 17, Comment: 170, Digest: domain.ContentDigest([]byte(f.s.comments[170].Body))}, msDriver)
			a := f.run(t)
			if !unselected {
				if msReason(t, a, "contract-source"); len(a.History) != 0 {
					t.Fatalf("the contract selects another policy: %+v", a)
				}
				return
			}
			if msReason(t, a, "contract-unavailable"); len(a.History) != 1 || !a.History[0].Unchecked || a.History[0].Revoked || len(a.Quarantined) != 1 || a.State != "unknown" {
				t.Fatalf("want an unchecked entry, and the revocation set aside: %+v", a)
			}
			if said, ok := Accepted(a); ok {
				t.Fatalf("the report is told %+v", said)
			}
		})
	}
	t.Run("not-done-revoked", func(t *testing.T) {
		f := msSetup(t)
		f.decision(171, "revoke", &ptr, msDriver)
		f.s.briefs[0].Status = "verified"
		a := f.run(t)
		msReason(t, a, "work-remaining")
		if said, _ := Accepted(a); said.State != "revoked" || a.State != "blocked" {
			t.Fatalf("everything was read and it is revoked, yet %+v of %+v", said, a)
		}
	})
	t.Run("unchecked-revoked", func(t *testing.T) {
		f := msSetup(t)
		f.decision(171, "revoke", &ptr, msDriver)
		f.s.missing[f.m.Authority] = true
		a := f.run(t)
		if len(a.History) != 1 || !a.History[0].Revoked || !a.History[0].Unchecked || a.State != "unknown" || !slices.Contains(a.Unknowns, "receipt-revoked") {
			t.Fatalf("the revocation is gone: %+v", a)
		}
		if said, ok := Accepted(a); ok {
			t.Fatalf("nobody could say who may revoke, yet %+v", said)
		}
	})
	for _, disposition := range []string{"revoke", "accept", "supersede"} {
		t.Run("unauthorized-"+disposition, func(t *testing.T) {
			f := msSetup(t)
			f.decision(171, disposition, &ptr, msOther)
			a := f.run(t)
			msSupported(t, a)
			if len(a.Quarantined) != 1 {
				t.Fatalf("unauthorized successor not quarantined: %+v", a)
			}
		})
	}
	t.Run("unauthorized-malformed", func(t *testing.T) {
		f := msSetup(t)
		f.decision(171, "revoke", &ptr, msOther)
		c := f.s.comments[171]
		c.Body = strings.Replace(c.Body, `"disposition":"revoke"`, `"unknown":"revoke"`, 1)
		f.s.comments[171] = c
		msSupported(t, f.run(t))
	})

	for _, disposition := range []string{"revoke", "supersede"} {
		changes := map[string]func(*msComment){
			"edited":         func(c *msComment) { c.Edited = true },
			"edited-content": func(c *msComment) { c.Edited = true; c.Body = "corrected discussion" },
			"deleted":        func(c *msComment) { c.gone = true },
			"malformed": func(c *msComment) {
				c.Body = strings.Replace(c.Body, `"disposition":`, `"unexpected":true,"disposition":`, 1)
			},
			"missing-record": func(c *msComment) {
				c.Body = strings.Replace(c.Body, "example:widgets:build:m-01@1", "example:widgets:build:m-99@1", 1)
			},
		}
		for name, change := range changes {
			t.Run(disposition+"-"+name, func(t *testing.T) {
				f := msSetup(t)
				f.decision(171, disposition, &ptr, msDriver)
				c := f.s.comments[171]
				change(&c)
				f.s.comments[171] = c
				a := f.run(t)
				msReason(t, a, "decision-unavailable")
				if a.State != "unknown" || len(a.History) != 1 || a.History[0].Decision != ptr || a.History[0].Revoked || a.History[0].Superseded {
					t.Fatalf("untrusted successor rewrote acceptance history: %+v", a)
				}
			})
		}
		t.Run(disposition+"-outsider-edited", func(t *testing.T) {
			f := msSetup(t)
			f.decision(171, disposition, &ptr, msOther)
			c := f.s.comments[171]
			c.Edited = true
			f.s.comments[171] = c
			msSupported(t, f.run(t))
		})
		t.Run(disposition+"-overlap", func(t *testing.T) {
			f := msSetup(t)
			in := msCoreInputs(t, f)
			f.decision(171, disposition, &ptr, msDriver)
			c := f.s.comments[171]
			var payload domain.MilestoneDecisionPayload
			_ = json.Unmarshal([]byte(c.Body), &payload)
			successor := in.Decisions[0]
			successor.Pointer.Comment = 171
			successor.Pointer.Digest = domain.ContentDigest([]byte(c.Body))
			successor.Payload = payload
			successor.Lineage = []string{"principal:author"}
			in.Decisions = append(in.Decisions, successor)
			a := domain.AssessMilestone(f.m, in)
			msReason(t, a, "successor-lineage-conflict")
			if a.State != "unknown" || len(a.History) != 1 || a.History[0].Decision != ptr {
				t.Fatalf("overlap restriction erased history: %+v", a)
			}
			wrong := ptr
			wrong.Comment = 999
			in.Decisions[1].Payload.Replaces = &wrong
			msSupported(t, domain.AssessMilestone(f.m, in))
		})
	}
	t.Run("stable-reasons", func(t *testing.T) {
		f := msSetup(t)
		in := msCoreInputs(t, f)
		in.ContractProtected = domain.CouldNotCheck
		in.AuthorityProtected = domain.CouldNotCheck
		in.Evidence = nil
		want := []string{"authority-protected-source-unknown", "contract-protected-source-unknown", "evidence-unavailable"}
		for i := 0; i < 16; i++ {
			a := domain.AssessMilestone(f.m, in)
			if !reflect.DeepEqual(a.Unknowns, want) {
				t.Fatalf("unknown order/duplicates: %+v", a)
			}
		}
		in.ContractProtected = domain.Missing
		in.AuthorityProtected = domain.Missing
		for i := 0; i < 16; i++ {
			a := domain.AssessMilestone(f.m, in)
			if !reflect.DeepEqual(a.Blockers, []string{"authority-unmerged", "contract-unmerged"}) {
				t.Fatalf("blocker order/duplicates: %+v", a)
			}
		}
	})

	t.Run("wrong-target", func(t *testing.T) {
		f := msSetup(t)
		wrong := ptr
		wrong.Comment++
		f.decision(171, "revoke", &wrong, msDriver)
		msSupported(t, f.run(t))
	})
	t.Run("conflicting-successors", func(t *testing.T) {
		f := msSetup(t)
		f.decision(171, "supersede", &ptr, msDriver)
		f.decision(172, "accept", &ptr, msDriver)
		a := f.run(t)
		msNotSupported(t, a)
		if !slices.Contains(a.Unknowns, "conflicting-successors") || len(a.History) != 1 {
			t.Fatalf("conflict not retained: %+v", a)
		}
	})
	t.Run("blocked-and-unknown", func(t *testing.T) {
		f := msSetup(t)
		f.decision(171, "revoke", &ptr, msDriver)
		f.s.complete = false
		a := f.run(t)
		if len(a.Blockers) == 0 || len(a.Unknowns) == 0 || len(a.History) != 1 {
			t.Fatalf("three-state detail lost: %+v", a)
		}
	})
	t.Run("no-mutation", func(t *testing.T) {
		f := msSetup(t)
		before := msJSON(f.m)
		_ = f.run(t)
		if !reflect.DeepEqual(before, msJSON(f.m)) {
			t.Fatal("assessment mutated its manifest")
		}
	})
}

// What the report is told: never "accepted" while something about the receipt is open.
func TestMilestoneAccepted(t *testing.T) {
	ptr := func(f *msFixture) *domain.DecisionPointer {
		return &domain.DecisionPointer{Repository: "example-org/widgets", Issue: 17, Comment: 170, Digest: domain.ContentDigest([]byte(f.s.comments[170].Body))}
	}
	for want, change := range map[string]func(*msFixture){
		streamview.AcceptanceAccepted:    func(*msFixture) {},
		streamview.AcceptanceOutstanding: func(f *msFixture) { f.s.comments = map[int64]msComment{} },
		"revoked":                        func(f *msFixture) { f.decision(171, "revoke", ptr(f), msDriver) },
		"superseded":                     func(f *msFixture) { f.decision(171, "supersede", ptr(f), msDriver) },
		"":                               func(f *msFixture) { f.s.complete = false },
	} {
		f := msSetup(t)
		change(f)
		if a, ok := Accepted(f.run(t)); a.State != want || ok != (want != "") {
			t.Errorf("%+v %t, want %q", a, ok, want)
		}
	}
	if a, ok := Accepted(domain.MilestoneAssessment{State: "unsupported"}); ok || a.State != "" {
		t.Errorf("nothing says that only the word is missing, yet %+v", a)
	}
	f := msSetup(t)
	f.s.comments, f.s.briefs[0].Supported = map[int64]msComment{}, false
	if a, ok := Accepted(f.run(t)); ok {
		t.Errorf("a brief nobody could check, yet %+v", a)
	}
}

func TestMilestoneReceiptUnread(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*msFixture)
		want   string
	}{
		"no manifest":         {func(f *msFixture) { f.req.Manifest.Digest = "" }, "receipt-selection"},
		"no issue":            {func(f *msFixture) { f.req.DecisionIssue = 0 }, "receipt-selection"},
		"another issue":       {func(f *msFixture) { f.req.DecisionIssue = 18 }, "authority-decision-issue"},
		"no receipt":          {func(f *msFixture) { f.s.missing[f.req.Manifest] = true }, "receipt-unavailable"},
		"other receipt bytes": {func(f *msFixture) { f.s.raw[f.req.Manifest] = []byte("{}") }, "receipt-unavailable"},
		"receipt no JSON":     {func(f *msFixture) { f.replace([]byte("{")) }, "receipt-payload"},
		"receipt in another order": {func(f *msFixture) {
			b, _ := json.Marshal(f.m)
			f.replace(b)
		}, "receipt-canonical"},
		"receipt of another repository": {func(f *msFixture) {
			raw := f.s.raw[f.req.Manifest]
			f.req.Manifest.Repository = "example-org/other"
			f.s.raw[f.req.Manifest] = raw
		}, "receipt-canonical"},
		"contract not read":      {func(f *msFixture) { f.s.missing[f.m.Contract] = true }, "contract-unavailable"},
		"contract not selected":  {func(f *msFixture) { delete(f.s.raw, f.m.Contract) }, "contract-unavailable"},
		"contract no record":     {func(f *msFixture) { f.s.raw[f.m.Contract] = []byte("no record") }, "contract-unavailable"},
		"no names":               {func(f *msFixture) { f.t.Reg.Aliases = nil }, "contract-unavailable"},
		"a source is gone":       {func(f *msFixture) { delete(f.s.paths, "src.go") }, "contract-coverage"},
		"policy not read":        {func(f *msFixture) { f.s.missing[f.m.Authority] = true }, "authority-unavailable"},
		"policy with other text": {func(f *msFixture) { f.s.raw[f.m.Authority] = []byte("{}") }, "authority-unavailable"},
		"another policy": {func(f *msFixture) {
			b := append([]byte(" "), f.s.raw[f.m.Authority]...)
			f.s.authority = msPointer("evidence/other.json", b)
			f.s.raw[f.s.authority] = b
		}, "contract-source"},
		"policy no JSON": {func(f *msFixture) {
			f.s.authority = msPointer("evidence/other.json", []byte("{"))
			f.s.raw[f.s.authority] = []byte("{")
		}, "authority-payload"},
		"forge not read": {func(f *msFixture) { f.t.Forge.Missing = map[string]string{"comments issue 17": "no answer"} }, "decision-coverage"},
		"not its decision issue": {func(f *msFixture) {
			f.t.Forge.Issues[17].Body = "<!-- milestone-decision: example:widgets:build:m-01@2 -->"
		}, "decision-coverage"},
		"another repository":     {func(f *msFixture) { f.t.Repo = "example-org/other" }, "decision-coverage"},
		"a person without an id": {func(f *msFixture) { f.t.Config.Humans["driver"] = fact.Actor{Login: "driver-login"} }, "decision-unavailable"},
		"no lineage":             {func(f *msFixture) { f.s.alone = true }, "decision-lineage"},
		"no contributor":         {func(f *msFixture) { f.s.briefs = nil }, "contributor-unavailable"},
		"no prerequisite":        {func(f *msFixture) { f.s.prerequisites = nil }, "prerequisite-receipt"},
	} {
		t.Run(name, func(t *testing.T) {
			f := msSetup(t)
			c.change(f)
			msReason(t, f.run(t), c.want)
		})
	}
	f := msSetup(t)
	msReason(t, ReadReceipt(f.t, f.req, nil), "receipt-selection")
}

// replace puts other bytes in the receipt's place, with a digest that fits them.
func (f *msFixture) replace(raw []byte) {
	f.req.Manifest.Digest = domain.ContentDigest(raw)
	f.s.raw[f.req.Manifest] = raw
}

func TestPayload(t *testing.T) {
	const good = `{"repository":"o/r","issue":1,"comment":2,"digest":"<&>"}`
	for raw, want := range map[string]bool{
		good: true,
		`{ "digest": "<&>", "comment": 2, "issue": 1, "repository": "o/r" }`: true,
		good + good: false,
		strings.Replace(good, `"issue"`, `"Issue"`, 1):               false,
		strings.Replace(good, `"issue":1`, `"issue":1,"issue":1`, 1): false,
		strings.Replace(good, `"issue":1`, `"Issue":3,"issue":1`, 1): false,
		strings.Replace(good, `"issue":1,`, ``, 1):                   false,
		strings.Replace(good, `"issue":1`, `"issue":1,"more":1`, 1):  false,
		`[]`: false,
		``:   false,
	} {
		var p domain.DecisionPointer
		if err := payload([]byte(raw), &p); (err == nil) != want {
			t.Errorf("%s: %v", raw, err)
		}
	}
}
