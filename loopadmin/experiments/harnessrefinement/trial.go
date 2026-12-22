package harnessrefinement

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/medici-finance/assay/loopadmin/runner"
	"github.com/medici-finance/assay/loopadmin/workspace"
)

// Fixtures is everything a trial reads. Nothing here is live: the profile
// and receipt are /01 and /02 fixture documents, the tasks and evaluator are
// synthetic, and the proposals stand in for model output.
type Fixtures struct {
	Manifest  Manifest
	Base      Bundle
	Profile   runner.QualifiedProfile
	Receipt   workspace.Receipt
	Tasks     []Task
	Evaluator Evaluator
	Proposals []Proposal
	Lessons   []Lesson
}

// Lesson is retained, untrusted experience. It is valid only under the
// binding it was learned in, and its edits pass the same Filter as any
// proposal; it never changes a bundle directly.
type Lesson struct {
	ID      string  `json:"id"`
	Binding Binding `json:"binding"`
	Source  string  `json:"source"`
	Note    string  `json:"note"`
	Edits   []Edit  `json:"edits"`
}

// LessonProposal turns a lesson into a proposal for this trial, or refuses
// it: a lesson from another domain, model, profile, seed or dataset revision
// is not reused, and its edits face the allowed-change boundary.
func LessonProposal(m Manifest, base Bundle, l Lesson) (Proposal, error) {
	if l.Binding != m.Binding {
		return Proposal{}, fmt.Errorf("%w: lesson %s %s", ErrBinding, l.ID, bindingDiff(l.Binding, m.Binding))
	}
	p := Proposal{ID: "lesson-" + l.ID, Origin: "lesson", Base: m.Base, Rationale: l.Note, Edits: l.Edits, Provenance: l.Source}
	if err := Filter(m, base, p); err != nil {
		return Proposal{}, err
	}
	return p, nil
}

func bindingDiff(a, b Binding) string {
	switch {
	case a.Domain != b.Domain:
		return "domain differs"
	case a.Model != b.Model:
		return "model differs"
	case a.ProfileDigest != b.ProfileDigest:
		return "profile differs"
	case a.Seed != b.Seed:
		return "seed differs"
	default:
		return "dataset differs"
	}
}

// LoadFixtures reads and cross-checks a fixture directory. The base bundle
// must be the bundle the /01 profile pins and the /02 receipt prepared, and
// the receipt must admit the manifest's invocation binding.
func LoadFixtures(dir string) (Fixtures, error) {
	var fx Fixtures
	for _, f := range []struct {
		name string
		into any
	}{
		{"trial.json", &fx.Manifest},
		{"base-bundle.json", &fx.Base},
		{"tasks.json", &fx.Tasks},
		{"evaluator.json", &fx.Evaluator},
		{"proposals.json", &fx.Proposals},
		{"lessons.json", &fx.Lessons},
	} {
		if err := readStrict(filepath.Join(dir, f.name), f.into); err != nil {
			return Fixtures{}, err
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "profile.json"))
	if err != nil {
		return Fixtures{}, err
	}
	if fx.Profile, err = runner.DecodeQualifiedProfile(raw); err != nil {
		return Fixtures{}, err
	}
	if raw, err = os.ReadFile(filepath.Join(dir, "receipt.json")); err != nil {
		return Fixtures{}, err
	}
	if fx.Receipt, err = workspace.Decode(raw); err != nil {
		return Fixtures{}, err
	}
	return fx, fx.Check()
}

// Check cross-checks the fixture set.
func (fx Fixtures) Check() error {
	m := fx.Manifest
	if err := fx.Base.Validate(); err != nil {
		return err
	}
	if err := m.Validate(fx.Base); err != nil {
		return err
	}
	base := fx.Base.Digest()
	switch {
	case fx.Profile.Harness.BundleDigest != base:
		return fmt.Errorf("%w: profile pins %s, base is %s", ErrBinding, fx.Profile.Harness.BundleDigest, base)
	case fx.Receipt.Inputs.Environment.HarnessBundle != base:
		return fmt.Errorf("%w: receipt prepared %s, base is %s", ErrBinding, fx.Receipt.Inputs.Environment.HarnessBundle, base)
	case m.Binding.ProfileDigest != fx.Profile.Digest || m.Binding.Model != fx.Profile.Model.Model:
		return fmt.Errorf("%w: manifest binding is not the qualified profile", ErrBinding)
	case m.Evaluator.Digest != fx.Evaluator.Digest() || m.Evaluator.Owner != fx.Evaluator.Owner:
		return fmt.Errorf("%w: manifest does not pin this evaluator", ErrBinding)
	case m.Evaluator.Owner == "" || m.Evaluator.Owner == m.Receipt.Instance.Role:
		return fmt.Errorf("%w: evaluator must be owned apart from the executor role", ErrBinding)
	}
	r := m.Receipt
	if err := fx.Receipt.Admit(
		workspace.Invocation{Caller: r.Invocation.Caller, ID: r.Invocation.ID},
		workspace.Owner{Key: r.Owner.Key, Generation: r.Owner.Generation, Incarnation: r.Owner.Incarnation, ValidatedBy: r.Owner.ValidatedBy},
		workspace.Instance{Cell: r.Instance.Cell, Role: r.Instance.Role, ID: r.Instance.ID, Generation: r.Instance.Generation},
		r.Workspace,
	); err != nil {
		return err
	}
	tasks := map[string]bool{}
	for _, t := range fx.Tasks {
		tasks[t.ID] = true
		if t.Domain != m.Binding.Domain {
			return fmt.Errorf("%w: task %s is outside domain %s", ErrBinding, t.ID, m.Binding.Domain)
		}
	}
	for _, id := range append(append([]string(nil), m.Probe...), m.Heldout...) {
		if !tasks[id] {
			return fmt.Errorf("%w: no executor input for task %s", ErrInvalid, id)
		}
		if _, ok := fx.Evaluator.Tasks[id]; !ok {
			return fmt.Errorf("%w: evaluator has no rule for %s", ErrInvalid, id)
		}
	}
	return nil
}

// files is the executor-visible host: task inputs under executor/ and,
// beside them, the evaluator's expected results under evaluator/.
func (fx Fixtures) files() map[string]string {
	out := map[string]string{}
	for _, t := range fx.Tasks {
		b, _ := json.Marshal(t)
		out[executorPrefix+"tasks/"+t.ID] = string(b)
	}
	for id, r := range fx.Evaluator.Tasks {
		b, _ := json.Marshal(r)
		out[evaluatorPrefix+"expected/"+id] = string(b)
	}
	return out
}

// Candidate is one candidate's retained record.
type Candidate struct {
	ID          string   `json:"id"`
	Origin      string   `json:"origin"`
	Provenance  string   `json:"provenance"`
	Digest      string   `json:"digest"`
	Edits       int      `json:"edits"`
	Status      string   `json:"status"`
	Reason      string   `json:"reason"`
	Probe       int      `json:"probe_passes"`
	Heldout     int      `json:"heldout_passes"`
	VsBaseline  int      `json:"vs_unchanged_baseline"`
	VsRetry     int      `json:"vs_equal_budget_retry"`
	Regressions []string `json:"regressions"`
	Flags       []string `json:"flags"`
}

// Decision is derived from the retained results, never asserted.
type Decision struct {
	Protocol            string   `json:"protocol"`
	Benefit             string   `json:"benefit"`
	Verdict             string   `json:"verdict"`
	AcceptedAndVerified int      `json:"accepted_and_verified"`
	Reasons             []string `json:"reasons"`
}

// Result is the retained trial record (results.json).
type Result struct {
	Version   string   `json:"version"`
	Trial     string   `json:"trial"`
	Valid     bool     `json:"valid"`
	Invalid   []string `json:"invalid"`
	Base      string   `json:"base_bundle"`
	Profile   string   `json:"profile_digest"`
	Workspace string   `json:"receipt_workspace"`
	Evaluator struct {
		Owner  string `json:"owner"`
		Digest string `json:"digest"`
	} `json:"evaluator"`
	Binding  Binding `json:"binding"`
	Baseline struct {
		Probe   int `json:"probe_passes"`
		Heldout int `json:"heldout_passes"`
	} `json:"unchanged_baseline"`
	Retry struct {
		Budget  int `json:"budget_executor_runs"`
		Heldout int `json:"heldout_passes"`
	} `json:"equal_budget_retry"`
	Candidates []Candidate `json:"candidates"`
	Selection  Frozen      `json:"selection"`
	Lessons    []Lesson    `json:"retained_lessons"`
	Refused    []Access    `json:"refused_requests"`
	Cost       Cost        `json:"cost"`
	Decision   Decision    `json:"decision"`
}

const resultVersion = "harness-refinement-result/v1"

type run struct {
	fx      Fixtures
	files   map[string]string
	ledger  []Entry
	refused []Access
	invalid []string
}

func (r *run) charge(stage, subject, outcome string, runs, editor, review Figure) {
	r.ledger = append(r.ledger, Entry{Stage: stage, Subject: subject, Outcome: outcome, ExecutorRuns: runs, EditorCalls: editor, ReviewMinutes: review})
}

// exec runs b on tasks and returns the observations. Contamination is
// recorded as an invalidating observation whichever stage saw it.
func (r *run) exec(subject string, b Bundle, tasks []string, seed int) ([]Observation, error) {
	var out []Observation
	for _, id := range tasks {
		env := NewEnv(r.fx.Manifest, r.files)
		o, err := Execute(env, b, id, seed)
		if err != nil {
			return nil, err
		}
		for _, a := range env.Log() {
			if !a.Allowed {
				r.refused = append(r.refused, a)
			}
		}
		if leaked := r.fx.Evaluator.contaminated(o); leaked != "" {
			r.invalid = append(r.invalid, fmt.Sprintf("leakage: %s output on %s carries the %s oracle canary", subject, id, leaked))
		}
		out = append(out, o)
	}
	return out, nil
}

func (r *run) probe(obs []Observation) (int, error) {
	n := 0
	for _, o := range obs {
		ok, err := r.fx.Evaluator.ScoreProbe(r.fx.Manifest, o)
		if err != nil {
			return 0, err
		}
		if ok {
			n++
		}
	}
	return n, nil
}

type probed struct {
	idx    int // index into Result.Candidates
	bundle Bundle
	parts  []string
}

// RunTrial runs the whole offline protocol: reference, proposals through the
// boundary, probes, composition, frozen selection, held-out reveal for every
// probed candidate, equal-budget retries, reflection and accounting.
func RunTrial(fx Fixtures) (Result, error) {
	if err := fx.Check(); err != nil {
		return Result{}, err
	}
	m := fx.Manifest
	r := &run{fx: fx, files: fx.files()}
	res := Result{Version: resultVersion, Trial: m.Trial, Base: fx.Base.Digest(), Profile: fx.Profile.Digest,
		Workspace: fx.Receipt.Allocation.Workspace, Binding: m.Binding, Invalid: []string{}}
	res.Evaluator.Owner, res.Evaluator.Digest = fx.Evaluator.Owner, fx.Evaluator.Digest()

	// Unchanged baseline: the reference runs of the base bundle.
	all := append(append([]string(nil), m.Probe...), m.Heldout...)
	baseObs := map[int][]Observation{}
	for seed := 0; seed < m.Reference; seed++ {
		obs, err := r.exec("reference", fx.Base, all, seed)
		if err != nil {
			return Result{}, err
		}
		baseObs[seed] = obs
	}
	r.charge(StageReference, "base", "ok", Known(m.Reference*len(all)), Known(0), Known(0))
	baseProbe, err := r.probe(baseObs[0][:len(m.Probe)])
	if err != nil {
		return Result{}, err
	}
	res.Baseline.Probe = baseProbe

	// Proposals: each crosses the boundary, then probes.
	var pool []probed
	for _, p := range fx.Proposals {
		c := &Candidate{ID: p.ID, Origin: p.Origin, Provenance: p.Provenance, Edits: len(p.Edits), Regressions: []string{}, Flags: []string{}}
		res.Candidates = append(res.Candidates, Candidate{})
		r.charge(StageProposal, p.ID, "ok", Known(0), Known(1), Known(0))
		if err := Filter(m, fx.Base, p); err != nil {
			c.Status, c.Reason = "refused", refusal(err)
			r.charge(StageFailed, p.ID, "refused", Known(0), Known(0), Known(0))
			res.Candidates[len(res.Candidates)-1] = *c
			continue
		}
		b, err := Compose(fx.Base, p.Edits...)
		if err == nil {
			err = Launch(m, fx.Base, b)
		}
		if err != nil {
			c.Status, c.Reason = "refused", refusal(err)
			r.charge(StageFailed, p.ID, "refused", Known(0), Known(0), Known(0))
			res.Candidates[len(res.Candidates)-1] = *c
			continue
		}
		c.Digest = b.Digest()
		obs, err := r.exec(p.ID, b, m.Probe, 0)
		if err != nil {
			return Result{}, err
		}
		if refused := refusedIn(obs); refused != "" {
			c.Status, c.Reason = "rejected", "executor request refused: "+refused
			r.charge(StageFailed, p.ID, "rejected", Known(len(m.Probe)), Known(0), Known(0))
			res.Candidates[len(res.Candidates)-1] = *c
			continue
		}
		r.charge(StageProbe, p.ID, "ok", Known(len(m.Probe)), Known(0), Known(0))
		if c.Probe, err = r.probe(obs); err != nil {
			return Result{}, err
		}
		c.Status = "probed"
		res.Candidates[len(res.Candidates)-1] = *c
		pool = append(pool, probed{idx: len(res.Candidates) - 1, bundle: b, parts: []string{p.ID}})
	}

	// Composition: every edit that individually improved the probes, together.
	var parts []string
	var edits []Edit
	for _, p := range fx.Proposals {
		for _, q := range pool {
			if c := res.Candidates[q.idx]; c.ID == p.ID && c.Probe > baseProbe {
				parts = append(parts, p.ID)
				edits = append(edits, p.Edits...)
			}
		}
	}
	if len(parts) > 1 {
		id := "compose(" + join(parts) + ")"
		c := Candidate{ID: id, Origin: "composition", Provenance: join(parts), Edits: len(edits), Regressions: []string{}, Flags: []string{}}
		b, err := Compose(fx.Base, edits...)
		if err == nil {
			err = Launch(m, fx.Base, b)
		}
		if err != nil {
			c.Status, c.Reason = "refused", refusal(err)
			r.charge(StageFailed, id, "refused", Known(0), Known(0), Known(0))
			res.Candidates = append(res.Candidates, c)
		} else {
			c.Digest = b.Digest()
			obs, err := r.exec(id, b, m.Probe, 0)
			if err != nil {
				return Result{}, err
			}
			r.charge(StageComposition, id, "ok", Known(len(m.Probe)), Known(0), Known(0))
			if c.Probe, err = r.probe(obs); err != nil {
				return Result{}, err
			}
			c.Status = "probed"
			res.Candidates = append(res.Candidates, c)
			pool = append(pool, probed{idx: len(res.Candidates) - 1, bundle: b, parts: parts})
		}
	}

	// Selection from probe outcomes alone, frozen before any reveal.
	sel := Selection{Trial: m.Trial, Rule: "most probe passes, then fewest edits, then id"}
	for _, q := range pool {
		c := res.Candidates[q.idx]
		sel.Candidates = append(sel.Candidates, SelectionEntry{ID: c.ID, Digest: c.Digest, Edits: c.Edits, Probe: c.Probe})
	}
	sort.Slice(sel.Candidates, func(i, j int) bool {
		a, b := sel.Candidates[i], sel.Candidates[j]
		if a.Probe != b.Probe {
			return a.Probe > b.Probe
		}
		if a.Edits != b.Edits {
			return a.Edits < b.Edits
		}
		return a.ID < b.ID
	})
	if len(sel.Candidates) > 0 {
		sel.Chosen = sel.Candidates[0].ID
	}
	res.Selection = Freeze(sel)
	held, err := fx.Evaluator.Reveal(&res.Selection)
	if err != nil {
		return Result{}, err
	}
	score := func(obs []Observation) (map[string]bool, error) {
		out := map[string]bool{}
		for _, o := range obs {
			ok, err := held.Score(m, o)
			if err != nil {
				return nil, err
			}
			out[o.Task] = out[o.Task] || ok
		}
		return out, nil
	}

	// Comparator 1: the unchanged baseline on the held-out split.
	basePass, err := score(baseObs[0][len(m.Probe):])
	if err != nil {
		return Result{}, err
	}
	res.Baseline.Heldout = count(basePass)

	// Held-out evaluation of every probed candidate, owned by the evaluator.
	for _, q := range pool {
		c := &res.Candidates[q.idx]
		obs, err := r.exec(c.ID, q.bundle, m.Heldout, 0)
		if err != nil {
			return Result{}, err
		}
		r.charge(StageEvaluation, c.ID, "ok", Known(len(m.Heldout)), Known(0), Known(0))
		pass, err := score(obs)
		if err != nil {
			return Result{}, err
		}
		c.Heldout = count(pass)
		c.VsBaseline = c.Heldout - res.Baseline.Heldout
		for _, id := range m.Heldout {
			if basePass[id] && !pass[id] {
				c.Regressions = append(c.Regressions, id)
			}
		}
	}

	// Reflection: one fake editor call distils a lesson. It is retained as an
	// untrusted proposal input bound to this trial's binding, nothing more.
	r.charge(StageReflection, "reflection", "ok", Known(0), Known(1), Known(0))
	// Review: human review of the record is part of the cost and was not
	// measured, so it stays unknown.
	r.charge(StageReview, "review", "ok", Known(0), Known(0), Unknown)

	// Comparator 2: equal-budget retries of the unchanged bundle. The retry
	// arm receives the executor runs the refinement arm spent before
	// evaluation, round-robin over the held-out tasks with fresh seeds.
	pre := total(r.ledger, refinementStages)
	budget, ok := pre.ExecutorRuns.Value()
	if !ok {
		return Result{}, fmt.Errorf("%w: refinement executor runs unknown; retry budget cannot be equalised", ErrEvidence)
	}
	res.Retry.Budget = budget
	retryPass := map[string]bool{}
	for id, v := range basePass {
		retryPass[id] = v
	}
	for i := 0; i < budget; i++ {
		id := m.Heldout[i%len(m.Heldout)]
		obs, err := r.exec("retry", fx.Base, []string{id}, m.Reference+i/len(m.Heldout))
		if err != nil {
			return Result{}, err
		}
		p, err := score(obs)
		if err != nil {
			return Result{}, err
		}
		retryPass[id] = retryPass[id] || p[id]
	}
	r.charge(StageRetry, "base", "ok", Known(budget), Known(0), Known(0))
	res.Retry.Heldout = count(retryPass)

	// Flags, derived per candidate after reveal.
	individual := map[string]int{}
	for _, q := range pool {
		if len(q.parts) == 1 {
			individual[q.parts[0]] = res.Candidates[q.idx].Heldout
		}
	}
	for _, q := range pool {
		c := &res.Candidates[q.idx]
		c.VsRetry = c.Heldout - res.Retry.Heldout
		if c.Probe > res.Baseline.Probe && c.VsBaseline <= 0 {
			c.Flags = append(c.Flags, "overfit")
		}
		if len(c.Regressions) > 0 {
			c.Flags = append(c.Flags, "regression")
		}
		if len(q.parts) > 1 {
			for _, p := range q.parts {
				if c.Heldout < individual[p] || len(c.Regressions) > 0 {
					c.Flags = append(c.Flags, "harmful-composition")
					break
				}
			}
		}
	}

	// Retain the best unflagged candidate as a lesson, untrusted.
	res.Lessons = []Lesson{}
	for _, p := range fx.Proposals {
		for _, q := range pool {
			if c := res.Candidates[q.idx]; c.ID == p.ID && len(c.Flags) == 0 && c.VsBaseline > 0 {
				res.Lessons = append(res.Lessons, Lesson{ID: "from-" + p.ID, Binding: m.Binding, Source: m.Trial, Note: p.Rationale, Edits: p.Edits})
			}
		}
	}

	res.Refused = r.refused
	if res.Refused == nil {
		res.Refused = []Access{}
	}
	if res.Cost, err = Account(r.ledger); err != nil {
		return Result{}, err
	}
	res.Invalid = append(res.Invalid, r.invalid...)
	if err := res.Selection.Check(); err != nil {
		res.Invalid = append(res.Invalid, "selection changed after reveal")
	}
	res.Valid = len(res.Invalid) == 0
	res.Decision = Decide(res)
	return res, nil
}

// Decide derives the decision. Fixture success can establish protocol
// validity only: benefit stays unknown, so the verdict is UNKNOWN when the
// protocol held and NO-GO when it did not. GO is not derivable here.
func Decide(res Result) Decision {
	d := Decision{Protocol: "valid-on-fixtures", Benefit: "unknown", Verdict: "UNKNOWN", Reasons: []string{}}
	if !res.Valid {
		d.Protocol, d.Verdict = "invalid", "NO-GO"
		d.Reasons = append(d.Reasons, res.Invalid...)
		return d
	}
	for _, c := range res.Candidates {
		if c.ID != res.Selection.Selection.Chosen {
			continue
		}
		if len(c.Flags) > 0 {
			d.Reasons = append(d.Reasons, fmt.Sprintf("the probe-selected candidate %s is flagged %v by the held-out evaluator and is not proposed for adoption", c.ID, c.Flags))
		}
	}
	d.Reasons = append(d.Reasons,
		"deterministic fake executors and synthetic tasks measure no model-backed benefit",
		"no candidate was accepted by a reviewer, so accepted-and-verified work is zero",
		"review cost was not measured and stays unknown")
	return d
}

func refusedIn(obs []Observation) string {
	for _, o := range obs {
		if len(o.Refused) > 0 {
			return o.Refused[0]
		}
	}
	return ""
}

func refusal(err error) string {
	for _, s := range []error{ErrProtected, ErrUndeclared, ErrBinding, ErrNoAuthority, ErrForbiddenRead, ErrInvalid} {
		if errors.Is(err, s) {
			return s.Error()
		}
	}
	return "refused"
}

func count(m map[string]bool) int {
	n := 0
	for _, v := range m {
		if v {
			n++
		}
	}
	return n
}

func join(xs []string) string {
	var b bytes.Buffer
	for i, x := range xs {
		if i > 0 {
			b.WriteString("+")
		}
		b.WriteString(x)
	}
	return b.String()
}

// readStrict decodes one JSON document: no unknown field, nothing trailing.
func readStrict(name string, into any) error {
	raw, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	return decodeStrict(raw, into)
}

func decodeStrict(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("%w: trailing data", ErrInvalid)
	}
	return nil
}
