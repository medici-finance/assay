package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/domain"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	pastRef    = "assay:assay:build:m-03@1"
	pastRecord = "docs/streams/build/milestones/m-03-build-less-brittle.md"
	pastRepo   = "example-org/tracker"
	pastAt     = "2026-07-06T12:00:00Z"
)

// pastGit is a repository of its own, with the dates of its commits given.
type pastGit struct {
	t    *testing.T
	root string
}

func (g pastGit) run(date string, args ...string) string {
	g.t.Helper()
	c := exec.Command("git", append([]string{"-C", g.root}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid", "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	out, err := c.CombinedOutput()
	if err != nil {
		g.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// record commits the milestone record with this text and returns the commit.
func (g pastGit) record(date, text string) string {
	g.t.Helper()
	if err := os.WriteFile(filepath.Join(g.root, pastRecord), []byte(text), 0o644); err != nil {
		g.t.Fatal(err)
	}
	g.run(date, "add", "-A")
	g.run(date, "commit", "-q", "-m", "record")
	return g.run(date, "rev-parse", "HEAD")
}

func (g pastGit) load() *tree.Tree {
	g.t.Helper()
	tr, err := tree.Load(context.Background(), tree.Options{Root: g.root, Now: time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		g.t.Fatal(err)
	}
	return tr
}

func (g pastGit) report() *streamview.MilestoneReport {
	g.t.Helper()
	tr := g.load()
	r, err := milestone.Report(context.Background(), tr, milestone.Request{Milestone: pastRef, Zone: "UTC", AsOf: tr.Now,
		Reads: readercaps.Advertisement{Schema: readercaps.AdvertisementSchema, Provider: "statusgen", Version: "test",
			Operations: []readercaps.Operation{{Operation: "syntax", Schemas: []string{"brief-v4", "milestone-v1"}, Semantics: []string{}}}}})
	if err != nil {
		g.t.Fatal(err)
	}
	return r
}

// pastTotals is the work counted at the end of each day; -1: not known.
func pastTotals(r *streamview.MilestoneReport) map[string]int {
	out := map[string]int{}
	for _, p := range r.Points {
		day, _, _ := strings.Cut(p.Label, " ")
		if out[day] = -1; p.Counts != nil {
			out[day] = p.Counts.TotalWork
		}
	}
	return out
}

// regression: milestone-support/12
func TestMilestoneHistory(t *testing.T) {
	g := pastGit{t, t.TempDir()}
	if err := os.CopyFS(g.root, os.DirFS("testdata/milestone-support/13/tree")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(g.root, pastRecord))
	if err != nil {
		t.Fatal(err)
	}
	swap := func(text string, pairs ...string) string {
		for i := 0; i < len(pairs); i += 2 {
			if !strings.Contains(text, pairs[i]) {
				t.Fatalf("the record has no %s", pairs[i])
			}
			text = strings.Replace(text, pairs[i], pairs[i+1], 1)
		}
		return text
	}
	first := string(raw)
	grown := swap(first, `"assay:assay:build:b-12@2"]`, `"assay:assay:build:b-12@2", "assay:assay:build:b-13"]`,
		"`assay:assay:build:b-12` |", "`assay:assay:build:b-12`, `assay:assay:build:b-13` |")
	if err := os.Remove(filepath.Join(g.root, pastRecord)); err != nil {
		t.Fatal(err)
	}
	g.run("2026-07-01T12:00:00Z", "init", "-q", "-b", "main")
	g.run("2026-07-01T12:00:00Z", "add", "-A")
	g.run("2026-07-01T12:00:00Z", "commit", "-q", "-m", "tree")
	accepted := g.record("2026-07-05T10:00:00Z", first)

	receipt := pastAccept(t, g, accepted)
	before := receipt.read(accepted)
	if before.State != "supported" || len(before.History) != 1 || before.AcceptanceOutstanding {
		t.Fatalf("the receipt is not accepted: %+v", before)
	}
	small := g.report()

	// The work joins on a side branch on 9 July and reaches main on 12 July.
	g.run("2026-07-09T10:00:00Z", "checkout", "-q", "-b", "side")
	side := g.record("2026-07-09T10:00:00Z", grown)
	g.run("2026-07-09T10:00:00Z", "checkout", "-q", "main")
	g.run("2026-07-12T10:00:00Z", "merge", "-q", "--no-ff", "-m", "merge", "side")
	merged := g.run("2026-07-12T10:00:00Z", "rev-parse", "HEAD")
	large := g.report()

	t.Run("a merge counts from the day it reached main", func(t *testing.T) {
		got := pastTotals(large)
		for day, want := range map[string]int{"2026-06-30": -1, "2026-07-07": 4, "2026-07-09": 4, "2026-07-11": 4, "2026-07-12": 5, "2026-07-14": 5} {
			if n, there := got[day]; !there || n != want {
				t.Errorf("%s: total %d, want %d", day, n, want)
			}
		}
		last := large.ScopeChanges[len(large.ScopeChanges)-1]
		if last.Revision != merged || last.Revision == side || !last.At.Equal(time.Date(2026, 7, 12, 10, 0, 0, 0, time.UTC)) ||
			!slices.Equal(last.Added, []string{"assay:assay:build:b-13"}) || len(last.Removed) != 0 {
			t.Errorf("the growth is not dated by the merge %s: %+v", merged, last)
		}
	})
	t.Run("work added later leaves the acceptance and the past alone", func(t *testing.T) {
		if was, is := pastTotals(small), pastTotals(large); was["2026-07-07"] != is["2026-07-07"] || was["2026-07-14"] != 4 || is["2026-07-14"] != 5 {
			t.Errorf("before %v, after %v", was, is)
		}
		if old, now := receipt.read(accepted), receipt.read(merged); !reflect.DeepEqual(old, before) || !reflect.DeepEqual(now.History, before.History) || now.AcceptanceOutstanding {
			t.Errorf("the acceptance was rewritten:\nbefore %+v\nthen   %+v\nnow    %+v", before, old, now)
		} else if now.State == "supported" || !slices.Contains(now.Unknowns, "current-subject") {
			t.Errorf("an acceptance of less work speaks for the grown milestone: %+v", now)
		}
	})
	t.Run("another spelling is the same brief", func(t *testing.T) {
		g.record("2026-07-13T10:00:00Z", swap(grown, `"assay:assay:build:b-11"`, `"build:b-11"`))
		if r := g.report(); !reflect.DeepEqual(r.ScopeChanges, large.ScopeChanges) || !reflect.DeepEqual(pastTotals(r), pastTotals(large)) {
			t.Errorf("the spelling changed the history:\n%+v\n%+v", r.ScopeChanges, large.ScopeChanges)
		}
	})
}

// pastHost is a host that vouches for one receipt.
type pastHost struct {
	g         pastGit
	raw       map[domain.EvidencePointer][]byte
	authority domain.EvidencePointer
	m         domain.MilestoneManifest
	manifest  domain.EvidencePointer
	briefs    []domain.MilestoneBriefObservation
	said      tree.Comment
}

func (h *pastHost) add(commit, path string, raw []byte) domain.EvidencePointer {
	p := domain.EvidencePointer{Repository: pastRepo, Commit: commit, Path: path, Digest: domain.ContentDigest(raw)}
	h.raw[p] = raw
	return p
}
func (h *pastHost) contract(commit string) domain.EvidencePointer {
	c := exec.Command("git", "-C", h.g.root, "show", commit+":"+pastRecord)
	raw, err := c.Output()
	if err != nil {
		h.g.t.Fatal(err)
	}
	return h.add(commit, pastRecord, raw)
}
func (h *pastHost) ReadAt(p domain.EvidencePointer) ([]byte, error) {
	if raw, ok := h.raw[p]; ok {
		return raw, nil
	}
	return nil, errors.New("not there")
}
func (h *pastHost) Protected(domain.EvidencePointer) domain.Completeness { return domain.Present }
func (h *pastHost) Contract(domain.EvidencePointer) (domain.EvidencePointer, map[string]tree.PathKind, error) {
	return h.authority, map[string]tree.PathKind{"docs/spec.md": tree.File, "docs/evidence/c01.md": tree.File}, nil
}
func (h *pastHost) Brief(c domain.MilestoneContributor) (domain.MilestoneBriefObservation, error) {
	for _, o := range h.briefs {
		if o.Contributor.Brief == c.Brief {
			return o, nil
		}
	}
	return domain.MilestoneBriefObservation{}, errors.New("not there")
}
func (h *pastHost) Prerequisite(p domain.MilestonePrerequisite) (domain.MilestonePrereqObservation, error) {
	return domain.MilestonePrereqObservation{Receipt: p, Historical: true, State: "supported"}, nil
}
func (h *pastHost) Decisions(string, int) ([]int64, error) { return []int64{h.said.ID}, nil }
func (h *pastHost) Lineage(a domain.Actor) ([]string, error) {
	return []string{a.ID, "principal:driver"}, nil
}

// Select: the host observed every claim it hands out.
func (h *pastHost) Select(w domain.WorkIdentity, c domain.Candidate, duty, evidence string) (domain.Provenance, bool) {
	for _, o := range h.briefs {
		for _, p := range o.Claims {
			if p.Work == w && p.Candidate == c && p.Duty == duty && p.Evidence == evidence {
				return p, true
			}
		}
	}
	return domain.Provenance{}, false
}

// read judges the receipt while the milestone stands as it does at this commit.
func (h *pastHost) read(commit string) domain.MilestoneAssessment {
	h.g.t.Helper()
	tr := h.g.load()
	driver := fact.Actor{Login: "driver-login", UID: 5, Kind: "human"}
	tr.Repo, tr.Config = pastRepo, &tree.Config{Humans: map[string]fact.Actor{"driver": driver}}
	list := tree.Read[tree.Comment]()
	h.said.Author = driver
	list.Add(h.said)
	tr.Forge = &tree.Forge{Issues: map[int]*tree.Issue{17: {Number: 17, Body: "<!-- milestone-decision: " + pastRef + " -->", Comments: list}}}
	return milestone.ReadReceipt(tr, milestone.Receipt{Manifest: h.manifest, DecisionIssue: 17, Current: domain.MilestoneInputs{
		CurrentContract: h.contract(commit), CurrentMilestone: pastRef, CurrentSubject: h.m.Subject, ObservedAt: pastAt, ValidUntil: "2026-07-20T12:00:00Z",
		Evaluator: h.m.Evaluator, Requirements: readercaps.Requirements{Schema: readercaps.RequirementsSchema, Required: []readercaps.Operation{}}}}, h)
}

func pastJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	var plain any
	if err == nil {
		err = json.Unmarshal(raw, &plain)
	}
	if err == nil {
		raw, err = json.Marshal(plain)
	}
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// pastAccept is an accepted receipt for the milestone as it stood at a commit.
func pastAccept(t *testing.T, g pastGit, commit string) *pastHost {
	t.Helper()
	digest := func(s string) string { return domain.ContentDigest([]byte(s)) }
	h := &pastHost{g: g, raw: map[domain.EvidencePointer][]byte{}}
	h.authority = h.add(commit, "docs/authority.json", pastJSON(t, domain.MilestoneAuthority{Schema: domain.MilestoneAuthoritySchema, Milestone: pastRef, DecisionIssue: 17,
		Humans: []string{"human:driver"}, Duty: domain.DutyPolicy{Duty: "verify", Against: []string{"author"}, MinProof: "attested"}, SeparateAcceptor: true}))
	c := domain.Candidate{Repository: pastRepo, BaseCommit: strings.Repeat("1", 40), BaseTree: strings.Repeat("2", 40), Commit: commit, Tree: strings.Repeat("4", 40), ManifestDigest: digest("manifest")}
	env := digest("environment")
	h.m = domain.MilestoneManifest{Schema: domain.MilestoneReceiptSchema, Milestone: pastRef, Contract: h.contract(commit), Authority: h.authority, ObservedAt: pastAt, Evaluator: "fixture-evaluator@1",
		Subject: domain.MilestoneSubject{Candidates: []domain.Candidate{c}, Artifacts: []string{}, Environment: env, Configuration: digest("configuration"), Interface: "build-api@1", Profile: "production"}}
	verifier, author := domain.Actor{ID: "human:verifier", Kind: "human"}, domain.Actor{ID: "agent:author", Kind: "agent-session"}
	for i, num := range []string{"11", "12"} {
		ev := h.add(commit, "docs/evidence/b-"+num+".md", []byte("verified "+num))
		ev.Anchor = "1"
		h.raw[ev] = []byte("verified " + num)
		one := domain.MilestoneContributor{Brief: "assay:assay:build:b-" + num, UUID: "00000000-0000-4000-8000-0000000013" + num, Revision: uint64(i + 1),
			Source: h.add(commit, "docs/streams/build/brief-"+num+".md", []byte("brief "+num)), Evidence: []domain.EvidencePointer{ev}}
		rec := domain.Record{Work: domain.WorkIdentity{Brief: "assay:assay:build:" + num, Instance: "inst-example-07", Node: "inst-example-07.verify", Attempt: "inst-example-07.verify.a1"}, Candidate: c,
			Acceptance: &domain.AcceptanceBinding{Version: 1, Digest: digest("definition"), Candidate: c}, Generation: domain.Generation{Requested: 1, Recorded: 1}}
		by := func(duty string, who domain.Actor, lineage string) domain.Provenance {
			return domain.Provenance{Schema: domain.ProvenanceSchema, Requires: []string{"provenance@1"}, Work: rec.Work, Candidate: c, Contract: domain.ContractBinding{Version: 1, Digest: rec.Acceptance.Digest},
				Duty: duty, Evidence: ev.Digest, Requester: who, Represented: who, Executor: who, Responsible: lineage, Delegation: []string{}, Sponsor: "principal:sponsor", Issuer: "app:fixture", Key: "key:fixture",
				Capture: domain.Capture{Actor: who, Source: "witness", ObservedAt: pastAt}, Environment: domain.Environment{ManifestDigest: env}, DeclaredProof: "attested",
				Corroboration: domain.Corroboration{Attribution: "corroborated", Lineage: "corroborated", Execution: "corroborated", Signature: "claimed", Custody: "missing"}}
		}
		h.briefs = append(h.briefs, domain.MilestoneBriefObservation{Contributor: one, Status: "done", Record: rec, Supported: true, Selector: h,
			Assessment: domain.Assessment{Work: rec.Work, Candidate: c, Generation: 1, AcceptanceVersion: 1, AcceptanceDigest: rec.Acceptance.Digest},
			Claims:     []domain.Provenance{by("verify", verifier, "principal:verifier"), by("author", author, "principal:author")}})
		h.m.Contributors = append(h.m.Contributors, one)
		if i == 0 {
			h.m.Criteria = []domain.MilestoneCriterionResult{{ID: "C01", Result: "pass", ObservedAt: pastAt, Verifier: verifier, Provenance: ev, Evidence: []domain.EvidencePointer{ev}}}
		}
	}
	for i, ref := range []string{"assay:assay:stream-y:m-01@1", "assay:assay:stream-z:m-02@1"} {
		h.m.Prerequisites = append(h.m.Prerequisites, domain.MilestonePrerequisite{Milestone: ref, Manifest: digest(ref), Environment: env, Interface: h.m.Subject.Interface, Profile: h.m.Subject.Profile,
			Decision: domain.DecisionPointer{Repository: pastRepo, Issue: 18 + i, Comment: int64(180 + i), Digest: digest("decision " + ref)}})
	}
	raw, err := h.m.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	h.manifest = h.add(commit, "docs/evidence/c01.md", raw)
	h.said = tree.Comment{ID: 170, At: time.Date(2026, 7, 6, 12, 0, 0, 0, time.UTC), Body: string(pastJSON(t, domain.MilestoneDecisionPayload{Schema: domain.MilestoneDecisionSchema,
		Milestone: pastRef, Contract: h.m.Contract, Manifest: h.manifest.Digest, Disposition: "accept"}))}
	return h
}
