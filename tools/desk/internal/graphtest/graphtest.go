// Package graphtest is a synthetic world for tests of graph admission: one work item, an in-memory
// authority that serializes its transactions, and a provider that performs effects. The contract,
// context, provenance and admission code it drives is the production code; only the sources and the
// authority are fake.
package graphtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/domain"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/workflow/contract"
)

// Item is the one work item enrolled in the cohort.
const Item = "example-stream--07"

const instance = "inst-example-07-a"

// World holds everything a test can move. Change it through Do once goroutines are running.
type World struct {
	mu       sync.Mutex
	Now      time.Time
	State    deskkit.GraphState
	Facts    deskkit.GraphFacts
	FactsErr error
	Held     deskkit.GraphAssignment // what the callers were given
	Source   map[string]domain.Provenance
	Binding  *deskkit.GraphBinding
	Reserve  func(deskkit.DispatchReceipt) (string, error)
	// BeforeTx runs once, after a caller has read its facts and before its transaction starts.
	BeforeTx func(*World)
	Reserved int
	Effects  []contract.DispatchEffect // what the provider really performed
}

func root(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	for err == nil {
		if _, e := os.Stat(filepath.Join(dir, "workflow", "contract", "testdata")); e == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			break
		}
		dir = filepath.Dir(dir)
	}
	t.Fatal("no repository root above the test")
	return ""
}

func read(t testing.TB, path string, into any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, into)
	}
	if err != nil {
		t.Fatal(err)
	}
}

var views sync.Map

// View reads one instance fixture through the production validator, once for each test binary.
func View(t testing.TB, file, node string) contract.DispatchView {
	t.Helper()
	key := file + "|" + node
	if v, ok := views.Load(key); ok {
		return v.(contract.DispatchView)
	}
	dir := filepath.Join(root(t), "workflow", "contract", "testdata", "instances")
	v, err := contract.ReadDispatchView(filepath.Join(dir, file+".yaml"), filepath.Join(dir, "root"), "example-cell", instance+"."+node, nil)
	if err != nil {
		t.Fatal(err)
	}
	views.Store(key, v)
	return v
}

// Claim reads a provenance fixture and binds it to the world's work, candidate and acceptance.
func (w *World) Claim(t testing.TB, name, node string) domain.Provenance {
	t.Helper()
	var p domain.Provenance
	read(t, filepath.Join(root(t), "statusgen", "testdata", "domain", "provenance", "valid", name+".json"), &p)
	p.Work = w.State.Record.Work
	p.Work.Node = instance + "." + node
	p.Work.Attempt = p.Work.Node + ".a1"
	p.Candidate = w.State.Record.Candidate
	p.Contract.Version, p.Contract.Digest = w.State.Record.Acceptance.Version, w.State.Record.Acceptance.Digest
	return p
}

// New returns a world in which Item's implement node is admissible.
func New(t testing.TB) *World {
	t.Helper()
	w := &World{Now: time.Date(2026, 10, 28, 10, 2, 0, 0, time.UTC), Source: map[string]domain.Provenance{}}
	view := View(t, "valid", "implement")

	var evaluated domain.EvaluationContext
	read(t, filepath.Join(root(t), "statusgen", "testdata", "domain", "context", "valid.json"), &evaluated)
	work := domain.WorkIdentity{Brief: "example-cell:widgets:example-stream:07", Instance: instance, Node: view.Node, Attempt: view.Attempt}
	evaluated.Work, evaluated.Generation, evaluated.Acceptance.Version = work, view.Generation, view.AcceptanceVersion
	current := evaluated
	current.ObservedCutoff = "2026-10-28T10:01:00Z"

	acc := evaluated.Acceptance.AcceptanceBinding
	w.State = deskkit.GraphState{
		Owner: "principal:alice", Backend: view.Backend, ClaimGeneration: view.Generation,
		LeaseExpires: w.Now.Add(5 * time.Minute), ContractDigest: view.ContractDigest, AccessEpoch: evaluated.AccessEpoch,
		Record: domain.Record{Work: work, Candidate: evaluated.Candidate, Acceptance: &acc,
			Generation: domain.Generation{Requested: view.Generation, Recorded: view.Generation}},
	}
	w.Held = deskkit.GraphAssignment{Work: work, Backend: view.Backend, ClaimGeneration: view.Generation}

	admission := filepath.Join(root(t), "tools", "desk", "internal", "deskkit", "testdata", "admission")
	var policy deskkit.AdmissionPolicy
	read(t, filepath.Join(admission, "policy.json"), &policy)
	var fixture struct{ Assessment deskkit.AgenticAssessment }
	read(t, filepath.Join(admission, "advice-absent-default.json"), &fixture)
	as := fixture.Assessment
	as.Subject = evaluated.Candidate.Repository + "#" + work.Brief
	as.SubjectRevision, as.SchemaDigest, as.EnvironmentDigest = evaluated.Candidate.Commit, view.ContractDigest, evaluated.EnvironmentDigest
	as.AssessedAt = w.Now.Add(-time.Minute)
	for i := range as.Facts {
		as.Facts[i].ObservedAt = as.AssessedAt
	}
	w.Facts = deskkit.GraphFacts{
		ObservedAt: as.AssessedAt, Contract: view, Assessment: as, Evaluated: evaluated, Current: current,
		Judged: domain.Assessment{Work: work, Candidate: evaluated.Candidate, AcceptanceVersion: acc.Version,
			AcceptanceDigest: acc.Digest, Generation: view.Generation},
		Profiles: deskkit.GraphProfiles{Prompt: "prompt/example@1", Context: "context/example@1", Model: "model/example@1"},
	}
	author := w.Claim(t, "author", "implement")
	w.Facts.Claims = []domain.Provenance{author}
	w.Trust(author)

	w.Binding = &deskkit.GraphBinding{
		Policy: policy, Selector: w,
		Duties: []domain.DutyPolicy{
			{Duty: "author", Against: []string{}, MinProof: author.DeclaredProof},
		},
		Assignment: func(_ context.Context, item string) (deskkit.GraphAssignment, bool, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			return w.Held, item == Item, nil
		},
		Facts: func(context.Context, deskkit.GraphAssignment) (deskkit.GraphFacts, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			f := w.Facts
			f.Contract.Effects = slices.Clone(f.Contract.Effects)
			return f, w.FactsErr
		},
		Authority: w,
		Now:       func() time.Time { return w.Now },
	}
	return w
}

// Trust makes the trusted source corroborate p.
func (w *World) Trust(p domain.Provenance) {
	w.Source[p.Work.Attempt+"|"+p.Duty+"|"+p.Evidence] = p
}

// Select is the trusted source: it answers only from records given to Trust.
func (w *World) Select(work domain.WorkIdentity, _ domain.Candidate, duty, evidence string) (domain.Provenance, bool) {
	p, ok := w.Source[work.Attempt+"|"+duty+"|"+evidence]
	return p, ok
}

// Do changes the world while other goroutines use it.
func (w *World) Do(fn func(*World)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	fn(w)
}

// NextAttempt assigns a further attempt of the node under the same claim, as the authority would.
func (w *World) NextAttempt(t testing.TB, n int) {
	t.Helper()
	attempt := fmt.Sprintf("%s.a%d", w.State.Record.Work.Node, n)
	old := w.State.Record.Work.Attempt
	w.State.Record.Work.Attempt = attempt
	w.Held.Work.Attempt = attempt
	w.Facts.Contract.Attempt = attempt
	w.Facts.Evaluated.Work.Attempt, w.Facts.Current.Work.Attempt = attempt, attempt
	w.Facts.Judged.Work.Attempt = attempt
	w.Facts.Claims = slices.Clone(w.Facts.Claims)
	for i := range w.Facts.Claims {
		if w.Facts.Claims[i].Work.Attempt == old {
			w.Facts.Claims[i].Work.Attempt = attempt
			w.Trust(w.Facts.Claims[i])
		}
	}
}

// Transaction implements deskkit.GraphAuthority.
func (w *World) Transaction(_ context.Context, work domain.WorkIdentity, fn func(deskkit.GraphTx) error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if before := w.BeforeTx; before != nil {
		w.BeforeTx = nil
		before(w)
	}
	if work.Instance != w.State.Record.Work.Instance {
		return errors.New("graphtest: unknown work")
	}
	tx := &transaction{w: w, state: w.State}
	tx.state.Entries = slices.Clone(w.State.Entries)
	if err := fn(tx); err != nil {
		return err
	}
	w.State = tx.state
	w.Reserved += tx.reserved
	return nil
}

type transaction struct {
	w        *World
	state    deskkit.GraphState
	reserved int
}

func (tx *transaction) State() deskkit.GraphState { return tx.state }

func (tx *transaction) Reserve(r deskkit.DispatchReceipt) (string, error) {
	if tx.w.Reserve != nil {
		return tx.w.Reserve(r)
	}
	tx.reserved++
	return "reservation/" + r.Work.Attempt, nil
}

func (tx *transaction) Record(e deskkit.GraphEntry) error {
	for i := range tx.state.Entries {
		if tx.state.Entries[i].Receipt.Work.Attempt == e.Receipt.Work.Attempt {
			tx.state.Entries[i] = e
			return nil
		}
	}
	tx.state.Entries = append(tx.state.Entries, e)
	return nil
}

// Perform is the provider: the last boundary before an effect. It asks the authority itself and
// takes nothing from the caller on trust.
func (w *World) Perform(r deskkit.DispatchReceipt, e contract.DispatchEffect) error {
	if err := w.Binding.CheckEffect(context.Background(), r, e); err != nil {
		return err
	}
	w.Do(func(w *World) { w.Effects = append(w.Effects, e) })
	return nil
}

// Entry returns the journal's entry for attempt number n of the implement node.
func (w *World) Entry(n int) deskkit.GraphEntry {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, e := range w.State.Entries {
		if strings.HasSuffix(e.Receipt.Work.Attempt, fmt.Sprintf(".a%d", n)) {
			return e
		}
	}
	return deskkit.GraphEntry{}
}
