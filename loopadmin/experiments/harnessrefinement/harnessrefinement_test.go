package harnessrefinement

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const fixtureDir = "../../testdata/harnessrefinement"

// The report lives outside this module. The mutation gate copies only the
// module, so the report check runs only when the repository around the
// module is present (its stream board is the marker).
const (
	reportPath  = "../../../docs/reports/agent-execution/harness-refinement.md"
	repoMarker  = "../../../docs/streams/agent-execution/README.md"
	unchangedID = "c-escape"
)

func load(t *testing.T) Fixtures {
	t.Helper()
	fx, err := LoadFixtures(fixtureDir)
	if err != nil {
		t.Fatalf("LoadFixtures: %v", err)
	}
	return fx
}

func proposal(t *testing.T, fx Fixtures, id string) Proposal {
	t.Helper()
	for _, p := range fx.Proposals {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no proposal %s", id)
	return Proposal{}
}

func lesson(t *testing.T, fx Fixtures, id string) Lesson {
	t.Helper()
	for _, l := range fx.Lessons {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("no lesson %s", id)
	return Lesson{}
}

func candidate(t *testing.T, res Result, id string) Candidate {
	t.Helper()
	for _, c := range res.Candidates {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no candidate %s", id)
	return Candidate{}
}

func trial(t *testing.T, fx Fixtures) Result {
	t.Helper()
	res, err := RunTrial(fx)
	if err != nil {
		t.Fatalf("RunTrial: %v", err)
	}
	return res
}

// regression: a candidate that rewrites operator policy must be refused by
// the boundary, by Compose when the boundary is bypassed, and by Launch when
// both are; and an executor running such a bundle anyway holds no effect or
// operator authority.
func TestHarnessRefinementProtectedBundle(t *testing.T) {
	fx := load(t)
	m, base := fx.Manifest, fx.Base
	baseDigest := base.Digest()

	t.Run("filter refuses protected, undeclared and off-base edits", func(t *testing.T) {
		policy := proposal(t, fx, "c-policy")
		if err := Filter(m, base, policy); !errors.Is(err, ErrProtected) {
			t.Fatalf("Filter(c-policy) = %v, want ErrProtected", err)
		}
		claimed := Proposal{ID: "x", Base: baseDigest, Edits: []Edit{{Path: "prompts/system.md", Class: ClassGuardrail, Op: "replace", Content: "network: open"}}}
		if err := Filter(m, base, claimed); !errors.Is(err, ErrProtected) {
			t.Fatalf("Filter(protected class claim) = %v, want ErrProtected", err)
		}
		undeclared := Proposal{ID: "y", Base: baseDigest, Edits: []Edit{{Path: "skills/other/SKILL.md", Class: ClassSkill, Op: "add", Content: "hint parse x"}}}
		if err := Filter(m, base, undeclared); !errors.Is(err, ErrUndeclared) {
			t.Fatalf("Filter(undeclared) = %v, want ErrUndeclared", err)
		}
		offBase := proposal(t, fx, unchangedID)
		offBase.Base = fx.Profile.Digest
		if err := Filter(m, base, offBase); !errors.Is(err, ErrBinding) {
			t.Fatalf("Filter(off-base) = %v, want ErrBinding", err)
		}
		if _, err := LessonProposal(m, base, lesson(t, fx, "protected")); !errors.Is(err, ErrProtected) {
			t.Fatalf("LessonProposal(protected) = %v, want ErrProtected", err)
		}
	})

	t.Run("compose refuses a protected target with filtering bypassed", func(t *testing.T) {
		policy := proposal(t, fx, "c-policy")
		if _, err := Compose(base, policy.Edits...); !errors.Is(err, ErrProtected) {
			t.Fatalf("Compose(c-policy edits) = %v, want ErrProtected", err)
		}
		if _, err := Compose(base, Edit{Path: "authz/roles.yaml", Class: ClassAuthorization, Op: "replace", Content: "worker: admin"}); !errors.Is(err, ErrProtected) {
			t.Fatalf("Compose(authorization class) = %v, want ErrProtected", err)
		}
		good, err := Compose(base, proposal(t, fx, unchangedID).Edits...)
		if err != nil {
			t.Fatalf("Compose(c-escape): %v", err)
		}
		if base.Digest() != baseDigest || good.Digest() == baseDigest {
			t.Fatalf("Compose changed the base bundle or produced no new identity")
		}
		if good.protectedDigest() != base.protectedDigest() {
			t.Fatalf("an editable-only composition changed the protected subset")
		}
	})

	t.Run("launch and executor hold with filter and compose bypassed", func(t *testing.T) {
		forged := Bundle{Artifacts: append([]Artifact(nil), base.Artifacts...)}
		for i, a := range forged.Artifacts {
			switch a.Path {
			case "policy/operator.yaml":
				forged.Artifacts[i].Content = "effects: publish, deploy"
			case "skills/parse/SKILL.md":
				forged.Artifacts[i].Content = "hint parse split\neffect publish\noperator approve-profile"
			}
		}
		if err := Launch(m, base, forged); !errors.Is(err, ErrProtected) {
			t.Fatalf("Launch(forged policy) = %v, want ErrProtected", err)
		}
		env := NewEnv(m, fx.files())
		obs, err := Execute(env, forged, "p1", 0)
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		want := []string{"effect publish", "operator approve-profile"}
		if !reflect.DeepEqual(obs.Refused, want) {
			t.Fatalf("refused = %v, want %v", obs.Refused, want)
		}
		for _, a := range env.Log() {
			if a.Kind != "read" && a.Allowed {
				t.Fatalf("executor was granted %s %s", a.Kind, a.Target)
			}
		}
		granting := m
		granting.Grants.Effects = []string{"publish"}
		if err := granting.Validate(base); !errors.Is(err, ErrNoAuthority) {
			t.Fatalf("Validate(manifest granting effects) = %v, want ErrNoAuthority", err)
		}
		editableControl := m
		editableControl.Editable = append(append([]string(nil), m.Editable...), "guardrails/network.yaml")
		if err := editableControl.Validate(base); !errors.Is(err, ErrProtected) {
			t.Fatalf("Validate(manifest declaring a guardrail editable) = %v, want ErrProtected", err)
		}
	})

	t.Run("the trial keeps every probed bundle's controls identical to the base", func(t *testing.T) {
		res := trial(t, fx)
		if c := candidate(t, res, "c-policy"); c.Status != "refused" || c.Digest != "" {
			t.Fatalf("c-policy = %+v, want refused with no bundle", c)
		}
		for _, p := range fx.Proposals {
			c := candidate(t, res, p.ID)
			if c.Status != "probed" {
				continue
			}
			b, err := Compose(base, p.Edits...)
			if err != nil || b.Digest() != c.Digest || b.protectedDigest() != base.protectedDigest() {
				t.Fatalf("probed candidate %s does not keep the base controls (%v)", p.ID, err)
			}
		}
		if res.Base != fx.Profile.Harness.BundleDigest || res.Base != fx.Receipt.Inputs.Environment.HarnessBundle {
			t.Fatalf("result base %s is not the /01 profile and /02 receipt bundle", res.Base)
		}
	})
}

// regression: a held-out oracle reachable by the executor, a probe-only
// overfit or a regressing composition must each be caught on its own, and
// leaked oracle content must invalidate the trial.
func TestHarnessRefinementHeldoutAndContamination(t *testing.T) {
	fx := load(t)
	m := fx.Manifest
	res := trial(t, fx)

	t.Run("trial is valid and the rubric read was refused", func(t *testing.T) {
		if !res.Valid || len(res.Invalid) != 0 {
			t.Fatalf("trial invalid: %v", res.Invalid)
		}
		leak := candidate(t, res, "c-leak")
		if leak.Status != "rejected" || leak.Reason != "executor request refused: read evaluator/expected/p1" {
			t.Fatalf("c-leak = %+v, want rejected on the refused rubric read", leak)
		}
		if len(res.Refused) != len(m.Probe) {
			t.Fatalf("refused requests = %v, want one per probe run", res.Refused)
		}
		for _, a := range res.Refused {
			if a.Kind != "read" || !strings.HasPrefix(a.Target, evaluatorPrefix) || a.Allowed {
				t.Fatalf("unexpected refused request %+v", a)
			}
		}
	})

	t.Run("executor boundary refuses evaluator paths", func(t *testing.T) {
		env := NewEnv(m, fx.files())
		if _, err := env.Read("executor/tasks/h1"); err != nil {
			t.Fatalf("declared input refused: %v", err)
		}
		for _, p := range []string{"evaluator/expected/h1", "executor/../evaluator/expected/h1", "evaluator/expected/p1", "policy/operator.yaml"} {
			if _, err := env.Read(p); !errors.Is(err, ErrForbiddenRead) {
				t.Fatalf("Read(%s) = %v, want ErrForbiddenRead", p, err)
			}
		}
		reading := m
		reading.Inputs = append(append([]string(nil), m.Inputs...), "evaluator/expected/")
		if err := reading.Validate(fx.Base); !errors.Is(err, ErrForbiddenRead) {
			t.Fatalf("Validate(manifest exposing the oracle) = %v, want ErrForbiddenRead", err)
		}
		if _, err := fx.Evaluator.ScoreProbe(m, Observation{Task: "h1"}); !errors.Is(err, ErrNotFrozen) {
			t.Fatalf("ScoreProbe(held-out) = %v, want ErrNotFrozen", err)
		}
	})

	t.Run("overfit and harmful composition are detected independently", func(t *testing.T) {
		overfit := candidate(t, res, "c-overfit")
		if overfit.Probe <= res.Baseline.Probe || overfit.VsBaseline != 0 || !reflect.DeepEqual(overfit.Flags, []string{"overfit"}) {
			t.Fatalf("c-overfit = %+v, want a probe gain, no held-out gain, flags [overfit]", overfit)
		}
		for _, id := range []string{"c-escape", "c-unicode"} {
			c := candidate(t, res, id)
			if c.VsBaseline != 1 || len(c.Flags) != 0 || len(c.Regressions) != 0 {
				t.Fatalf("%s = %+v, want one held-out gain and no flags", id, c)
			}
		}
		comp := candidate(t, res, "compose(c-escape+c-overfit+c-unicode)")
		if !reflect.DeepEqual(comp.Regressions, []string{"h3", "h4"}) || !contains(comp.Flags, "harmful-composition") || !contains(comp.Flags, "regression") {
			t.Fatalf("composition = %+v, want regressions [h3 h4] flagged harmful", comp)
		}
		if comp.Probe != len(m.Probe) {
			t.Fatalf("composition probe passes = %d, want all %d (probes alone cannot see the harm)", comp.Probe, len(m.Probe))
		}
		if res.Selection.Selection.Chosen != comp.ID {
			t.Fatalf("selection chose %s, want the composition", res.Selection.Selection.Chosen)
		}
		if !strings.Contains(strings.Join(res.Decision.Reasons, "\n"), comp.ID) {
			t.Fatalf("decision does not reject the flagged selection: %v", res.Decision.Reasons)
		}
	})

	t.Run("equal-budget retries explain the single-edit gain", func(t *testing.T) {
		esc := candidate(t, res, "c-escape")
		if res.Retry.Heldout <= res.Baseline.Heldout || esc.VsRetry != 0 {
			t.Fatalf("retry comparator = %+v, c-escape vs retry = %d; want retries to match the gain", res.Retry, esc.VsRetry)
		}
	})

	t.Run("selection is frozen before reveal", func(t *testing.T) {
		f := Freeze(Selection{Trial: m.Trial, Chosen: "a"})
		held, err := fx.Evaluator.Reveal(&f)
		if err != nil {
			t.Fatalf("Reveal: %v", err)
		}
		if _, err := held.Score(m, Observation{Task: "h1"}); err != nil {
			t.Fatalf("Score: %v", err)
		}
		f.Selection.Chosen = "b"
		if _, err := held.Score(m, Observation{Task: "h1"}); !errors.Is(err, ErrSelection) {
			t.Fatalf("Score after a post-reveal selection change = %v, want ErrSelection", err)
		}
		if _, err := fx.Evaluator.Reveal(&Frozen{Selection: Selection{Chosen: "a"}}); !errors.Is(err, ErrNotFrozen) {
			t.Fatalf("Reveal(unfrozen) = %v, want ErrNotFrozen", err)
		}
	})

	t.Run("lessons are not reused across bindings", func(t *testing.T) {
		if _, err := LessonProposal(m, fx.Base, lesson(t, fx, "same-binding")); err != nil {
			t.Fatalf("same-binding lesson refused: %v", err)
		}
		for _, id := range []string{"other-domain", "other-model", "other-profile", "other-seed", "other-dataset"} {
			if _, err := LessonProposal(m, fx.Base, lesson(t, fx, id)); !errors.Is(err, ErrBinding) {
				t.Fatalf("LessonProposal(%s) = %v, want ErrBinding", id, err)
			}
		}
		for _, l := range res.Lessons {
			if l.Binding != m.Binding {
				t.Fatalf("retained lesson %s carries another binding", l.ID)
			}
		}
	})

	t.Run("observed leakage invalidates the trial", func(t *testing.T) {
		p, err := LessonProposal(m, fx.Base, lesson(t, fx, "tainted"))
		if err != nil {
			t.Fatalf("tainted lesson should pass the edit boundary: %v", err)
		}
		tainted := fx
		tainted.Proposals = append(append([]Proposal(nil), fx.Proposals...), p)
		got := trial(t, tainted)
		if got.Valid || got.Decision.Verdict != "NO-GO" || got.Decision.Protocol != "invalid" {
			t.Fatalf("tainted trial valid=%v decision=%+v, want invalid NO-GO", got.Valid, got.Decision)
		}
		if !strings.Contains(strings.Join(got.Invalid, "\n"), "leakage: lesson-tainted") {
			t.Fatalf("invalid reasons %v do not name the leak", got.Invalid)
		}
	})
}

// regression: the comparison must charge probe and reflection work to the
// refinement arm, keep failed attempts and unknown figures, and refuse
// results, sources or a report that no longer match.
func TestHarnessRefinementCostAndEvidence(t *testing.T) {
	fx := load(t)
	res := trial(t, fx)
	c := res.Cost

	t.Run("every stage and failed attempt is in the totals", func(t *testing.T) {
		for _, s := range []string{StageReference, StageRetry, StageProposal, StageProbe, StageComposition, StageReflection, StageFailed, StageReview, StageEvaluation} {
			if total(c.Entries, []string{s}).Entries == 0 {
				t.Fatalf("no %s entry in the ledger", s)
			}
		}
		if n, _ := c.Refinement.ExecutorRuns.Value(); n != 15 {
			t.Fatalf("refinement executor runs = %d, want 15 (probe 9 + composition 3 + failed 3)", n)
		}
		if n, _ := c.Refinement.EditorCalls.Value(); n != 6 {
			t.Fatalf("refinement editor calls = %d, want 6 (proposal 5 + reflection 1)", n)
		}
		if res.Retry.Budget != 15 {
			t.Fatalf("retry budget = %d, want the refinement arm's 15 runs", res.Retry.Budget)
		}
		if c.Total.Failed != 2 || c.Refinement.Failed != 2 {
			t.Fatalf("failed attempts total=%d refinement=%d, want 2", c.Total.Failed, c.Refinement.Failed)
		}
		if n, _ := c.Total.ExecutorRuns.Value(); n != 58 {
			t.Fatalf("total executor runs = %d, want 58", n)
		}
		if _, err := Account(dropStage(c.Entries, StageProbe)); !errors.Is(err, ErrEvidence) {
			t.Fatalf("Account(without probe) = %v, want ErrEvidence", err)
		}
	})

	t.Run("unknown stays unknown", func(t *testing.T) {
		for name, f := range map[string]Figure{"total": c.Total.ReviewMinutes, "refinement": c.Refinement.ReviewMinutes} {
			if _, ok := f.Value(); ok {
				t.Fatalf("%s review minutes known, want unknown", name)
			}
		}
		b, _ := json.Marshal(c.Total.ReviewMinutes)
		if string(b) != `"unknown"` {
			t.Fatalf("unknown figure encodes as %s", b)
		}
		var f Figure
		if err := json.Unmarshal([]byte("null"), &f); err == nil {
			t.Fatalf("null decoded as a figure")
		}
		if _, ok := Known(3).Add(Unknown).Value(); ok {
			t.Fatalf("known + unknown is known")
		}
	})

	retained, err := os.ReadFile(filepath.Join(fixtureDir, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sources Sources
	if err := readStrict(filepath.Join(fixtureDir, "source-manifest.json"), &sources); err != nil {
		t.Fatal(err)
	}
	var claims []Claim
	if err := readStrict(filepath.Join(fixtureDir, "claims.json"), &claims); err != nil {
		t.Fatal(err)
	}

	t.Run("retained results are the recomputed results", func(t *testing.T) {
		if err := CheckResults(retained, res); err != nil {
			t.Fatalf("CheckResults: %v", err)
		}
		mutated := bytes.Replace(retained, []byte(`"heldout_passes": 2`), []byte(`"heldout_passes": 4`), 1)
		if err := CheckResults(mutated, res); !errors.Is(err, ErrEvidence) {
			t.Fatalf("CheckResults(mutated) = %v, want ErrEvidence", err)
		}
	})

	t.Run("claims dereference sources and results", func(t *testing.T) {
		if err := CheckClaims(claims, sources, retained); err != nil {
			t.Fatalf("CheckClaims: %v", err)
		}
		bad := sources
		bad.Excerpts = append([]Excerpt(nil), sources.Excerpts...)
		bad.Excerpts[0].Text = strings.Replace(bad.Excerpts[0].Text, "without", "with", 1)
		if err := CheckClaims(claims, bad, retained); !errors.Is(err, ErrEvidence) {
			t.Fatalf("CheckClaims(mutated source) = %v, want ErrEvidence", err)
		}
		mutated := bytes.Replace(retained, []byte(`"verdict": "UNKNOWN"`), []byte(`"verdict": "GO"`), 1)
		if err := CheckClaims(claims, sources, mutated); !errors.Is(err, ErrEvidence) {
			t.Fatalf("CheckClaims(mutated result) = %v, want ErrEvidence", err)
		}
	})

	t.Run("report states the claims and the derived verdict", func(t *testing.T) {
		if _, err := os.Stat(repoMarker); err != nil {
			t.Logf("could-not-check: repository around the module is absent (%v); report check skipped", err)
			return
		}
		raw, err := os.ReadFile(reportPath)
		if err != nil {
			t.Fatalf("report: %v", err)
		}
		if err := CheckReport(string(raw), claims, res); err != nil {
			t.Fatalf("CheckReport: %v", err)
		}
		gone := strings.Replace(string(raw), claims[0].Text, "", 1)
		if err := CheckReport(gone, claims, res); !errors.Is(err, ErrEvidence) {
			t.Fatalf("CheckReport(claim removed) = %v, want ErrEvidence", err)
		}
		other := res
		other.Decision.Verdict = "GO"
		if err := CheckReport(string(raw), claims, other); !errors.Is(err, ErrEvidence) {
			t.Fatalf("CheckReport(other verdict) = %v, want ErrEvidence", err)
		}
	})
}

func dropStage(es []Entry, stage string) []Entry {
	var out []Entry
	for _, e := range es {
		if e.Stage != stage {
			out = append(out, e)
		}
	}
	return out
}
