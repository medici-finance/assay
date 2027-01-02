package deskkit

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/domain"
	"github.com/medici-finance/assay/workflow/contract"
)

// graphadmission.go binds one admission decision to the dispatch boundary for an opted-in cohort.
//
// It decides nothing of its own. The instance and its eligibility come from workflow/contract, the
// currency of the evaluation and the independence of the principals from statusgen/domain, the
// disposition from EvaluateAgenticAdmission, and ownership and budget from the GraphAuthority the
// caller supplies. This file runs them in one order, against one authority state, at every boundary
// where work leaves or returns: Admit, Launch, CheckEffect and Accept.
//
// It is inert until somebody constructs a GraphBinding. No command in this repository does.

// GraphAssignment is what a caller says it holds. Every field is compared with the authority's
// record, so a stale or invented one is refused; it is never a source of facts.
type GraphAssignment struct {
	Work            domain.WorkIdentity `json:"work"`
	Backend         string              `json:"backend"`
	ClaimGeneration uint64              `json:"claim-generation"`
}

// GraphProfiles are the explicit prompt, context and model inputs of a run. They are recorded and
// fingerprinted; nothing here selects or switches one.
type GraphProfiles struct {
	Prompt  string `json:"prompt"`
	Context string `json:"context"`
	Model   string `json:"model"`
}

// GraphFacts is one reading of the sources by the trusted composition. Model output and copied
// reporter text must never fill it.
type GraphFacts struct {
	ObservedAt time.Time
	Contract   contract.DispatchView
	Assessment AgenticAssessment
	// Evaluated is the context the eligibility was computed in; Current is observed independently.
	Evaluated, Current domain.EvaluationContext
	Judged             domain.Assessment
	Claims             []domain.Provenance
	Profiles           GraphProfiles
}

// GraphState is the authority's record of one work item, read inside its transaction.
type GraphState struct {
	Owner             string // the accountable principal the work is assigned to
	Backend           string
	ClaimGeneration   uint64
	LeaseExpires      time.Time
	Stopped           bool
	RevokedOperations []string
	Record            domain.Record // the assigned node and attempt, the current head and acceptance
	ContractDigest    string
	AccessEpoch       uint64
	Entries           []GraphEntry
}

// The states of a journalled dispatch.
const (
	GraphReserved   = "reserved"   // admitted; nothing has started
	GraphLaunched   = "launched"   // the launch was handed over
	GraphFailed     = "failed"     // the launch did not start, or ended with nothing to accept
	GraphUnknown    = "unknown"    // the launch may have started; only the authority can reconcile it
	GraphAccepted   = "accepted"   // the result was accepted
	GraphRevalidate = "revalidate" // the result was kept, not accepted; the work must be judged again
)

// GraphEntry is one journalled dispatch.
type GraphEntry struct {
	Receipt   DispatchReceipt `json:"receipt"`
	State     string          `json:"state"`
	Artifacts []string        `json:"artifacts"`
	Reason    string          `json:"reason"`
}

// GraphTx is one atomic step at the authority. If the step's function returns an error, nothing it
// did is kept.
type GraphTx interface {
	State() GraphState
	// Reserve reserves ownership and budget for the receipt and returns the reservation's reference.
	Reserve(DispatchReceipt) (string, error)
	// Record writes the entry for its receipt's attempt, replacing that attempt's earlier entry.
	Record(GraphEntry) error
}

// GraphAuthority is the existing ownership and budget authority. Transaction must serialize fn
// against every other change to the work, the movement of its head included.
type GraphAuthority interface {
	Transaction(ctx context.Context, work domain.WorkIdentity, fn func(GraphTx) error) error
}

// PredictionRef points at one recorded piece of advice the decision read.
type PredictionRef struct {
	Dimension         AdvisoryDimension `json:"dimension"`
	Digest            string            `json:"digest"`
	ProviderVersion   string            `json:"provider-version"`
	CalibratorVersion string            `json:"calibrator-version"`
	EvidenceRefs      []string          `json:"evidence-refs"`
}

// DispatchReceipt records why a dispatch was admitted and exactly what it was admitted for.
type DispatchReceipt struct {
	GraphAssignment
	Reason            string           `json:"reason"` // new-work | retry | revalidation
	Fingerprint       string           `json:"fingerprint"`
	ContractDigest    string           `json:"contract-digest"`
	AcceptanceVersion uint64           `json:"acceptance-version"`
	AcceptanceDigest  string           `json:"acceptance-digest"`
	Candidate         domain.Candidate `json:"candidate"`
	Operations        []string         `json:"operations"`
	Profiles          GraphProfiles    `json:"profiles"`
	// Admission is the policy's decision; the digests identify the policies that made it and the
	// predictions are the advice it read. A lane alone could not be audited later.
	Admission              PolicyResult    `json:"admission"`
	AdmissionPolicyDigest  string          `json:"admission-policy-digest"`
	ContractPolicyRevision string          `json:"contract-policy-revision"`
	EvaluationPolicyDigest string          `json:"evaluation-policy-digest"`
	Predictions            []PredictionRef `json:"predictions"`
	Reservation            string          `json:"reservation"`
}

// The outcomes of Admit.
const (
	GraphUnbound   = "unbound"   // outside the cohort: the caller's existing path applies unchanged
	GraphLaunch    = "launch"    // admitted and reserved
	GraphCoalesced = "coalesced" // the same inputs are already dispatched or accepted: start nothing
)

// GraphDispatch is Admit's answer. Packet is the role packet projected from the instance.
type GraphDispatch struct {
	Outcome string
	Receipt DispatchReceipt
	Packet  json.RawMessage
}

// GraphResult is what an execution returned: the candidate it speaks for and its artifacts.
type GraphResult struct {
	Candidate domain.Candidate
	Artifacts []string
}

// GraphBinding is the trusted composition for one opted-in cohort. A nil binding admits nothing
// into the cohort, which leaves every caller on its existing path.
type GraphBinding struct {
	Policy AdmissionPolicy
	// LaunchAt is the most restrictive disposition that may still launch. Empty means
	// bounded-agent-work; supervised-agent is the only other value accepted.
	LaunchAt AdmissionDisposition
	// Duties are the selected duty policies. The one for the node's own duty must be present.
	Duties   []domain.DutyPolicy
	Selector domain.Selector
	// Assignment returns the assignment this caller holds for item, as it was given to the caller
	// and not as the authority has it now. enrolled=false puts the item outside the cohort.
	Assignment func(ctx context.Context, item string) (a GraphAssignment, enrolled bool, err error)
	Facts      func(ctx context.Context, a GraphAssignment) (GraphFacts, error)
	Authority  GraphAuthority
	Now        func() time.Time
}

func graphHold(code, detail string) error {
	return Refused("graph admission holds: " + code + ": " + detail)
}

// graphGap reports a check that could not be made, with the age of its source.
func graphGap(code string, observed, now time.Time, cause error) error {
	age := "source never observed"
	if !observed.IsZero() {
		age = "source observed " + now.Sub(observed).Round(time.Second).String() + " ago"
	}
	msg := "graph admission holds: could-not-check " + code + ": " + age
	if cause != nil {
		msg += ": " + cause.Error()
	}
	return Unverifiable(msg, cause)
}

func graphDigest(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(b)), nil
}

// graphFloor maps an artifact only a human may produce to the operation that produces it.
var graphFloor = map[string]string{"merge-commit": "merge", "release": "release", "deployment": "deploy"}

// graphOperations derives the operations to admit from what the node does, never from what the
// assessment says it does. A floor artifact among the outputs or effect targets adds its human
// operation whatever effect kind was declared for it.
func graphOperations(effects []contract.DispatchEffect, outputs []string) []string {
	ops := []string{}
	add := func(op string) {
		if op != "" && !slices.Contains(ops, op) {
			ops = append(ops, op)
		}
	}
	floor := func(artifact string) { add(graphFloor[strings.ToLower(strings.TrimSpace(artifact))]) }
	for _, e := range effects {
		add(e.Kind)
		floor(e.Target)
	}
	for _, o := range outputs {
		floor(o)
	}
	if len(ops) == 0 {
		add("read")
	}
	slices.Sort(ops)
	return ops
}

// graphSubject is the admission subject of a work item: the repository, then the brief.
func graphSubject(r domain.Record) string { return r.Candidate.Repository + "#" + r.Work.Brief }

func (b *GraphBinding) check() error {
	if b.Assignment == nil || b.Facts == nil || b.Authority == nil || b.Now == nil {
		return Unverifiable("graph admission holds: the binding is incomplete", nil)
	}
	if b.LaunchAt != "" && b.LaunchAt != AdmitBoundedAgentWork && b.LaunchAt != AdmitSupervisedAgent {
		return graphHold("launch-policy", "only an agent lane can be launched")
	}
	return nil
}

// checkAssignment compares what the caller holds with what the authority records.
func checkAssignment(a GraphAssignment, st GraphState, now time.Time) error {
	switch {
	case a.ClaimGeneration != st.ClaimGeneration:
		return graphHold("claim-generation-stale", fmt.Sprintf("caller holds %d, the claim is at %d", a.ClaimGeneration, st.ClaimGeneration))
	case a.Backend == "" || a.Backend != st.Backend:
		return graphHold("backend-not-assigned", "another backend is assigned this work")
	case a.Work != st.Record.Work:
		return graphHold("assignment-moved", "another node or attempt is assigned")
	case !now.Before(st.LeaseExpires):
		return graphHold("lease-expired", "the lease ended "+st.LeaseExpires.UTC().Format(time.RFC3339))
	}
	return nil
}

// checkContract holds unless the instance is clean, eligible, and about this assignment.
func checkContract(v contract.DispatchView, a GraphAssignment, st GraphState, observed, now time.Time) error {
	if v.State != "checked-clean" {
		if v.State == "checked-failed" {
			return graphHold("contract-refused", strings.Join(v.Findings, "; "))
		}
		return graphGap("contract", observed, now, fmt.Errorf("%s", strings.Join(v.Findings, "; ")))
	}
	if v.Eligibility == nil || v.Eligibility.Verdict == "could-not-check" {
		return graphGap("eligibility", observed, now, fmt.Errorf("%s", v.EligibilityGap))
	}
	if v.Eligibility.Verdict != "eligible" {
		return graphHold("not-eligible", fmt.Sprintf("%s: %v", v.Eligibility.Verdict, v.Eligibility.Holds))
	}
	// A brief identity is cell:repository:stream:number.
	id := strings.Split(a.Work.Brief, ":")
	if len(id) != 4 || v.Cell != id[0] || v.Work != id[2]+"/"+id[3] || v.Instance != a.Work.Instance || v.Node != a.Work.Node {
		return graphHold("contract-subject", "the instance describes other work")
	}
	if v.Role == "" || v.Role == "human" {
		return graphHold("human-node", "no agent is dispatched to this node")
	}
	if v.Attempt != a.Work.Attempt || v.Backend != a.Backend || v.Generation != a.ClaimGeneration {
		return graphHold("contract-assignment", "the instance records another attempt, backend or generation")
	}
	if len(v.Packet) == 0 {
		return graphGap("role-packet", observed, now, fmt.Errorf("%s", v.PacketGap))
	}
	if v.ContractDigest != st.ContractDigest || st.Record.Acceptance == nil || v.AcceptanceVersion != st.Record.Acceptance.Version {
		return graphHold("contract-changed", "the authority records another contract or acceptance")
	}
	return nil
}

// checkContext holds unless the evaluation still stands for this work, head, definition, time and
// access. An earlier eligible answer is not an input: only the comparison authorizes.
func checkContext(f GraphFacts, st GraphState, now time.Time) error {
	c := f.Current
	if c.Work != st.Record.Work || c.Candidate != st.Record.Candidate || st.Record.Acceptance == nil ||
		c.Acceptance.AcceptanceBinding != *st.Record.Acceptance || c.Generation != st.Record.Generation.Requested {
		return graphHold("context-subject", "the evaluation context describes another subject")
	}
	if got := domain.CheckApplicability(f.Evaluated, c, now.UTC().Format(time.RFC3339)); got.State != "reusable" {
		observed, _ := time.Parse(time.RFC3339, c.ObservedCutoff)
		return graphGap(got.Reason, observed, now, nil)
	}
	if c.AccessEpoch != st.AccessEpoch {
		return graphHold("access-epoch", "access changed after the evaluation")
	}
	return nil
}

// checkDuty holds unless the principal the work is assigned to is the corroborated executor of the
// node's own duty and that duty's policy is satisfied.
func (b *GraphBinding) checkDuty(f GraphFacts, st GraphState, now time.Time) error {
	i := slices.IndexFunc(f.Claims, func(p domain.Provenance) bool { return p.Work == st.Record.Work })
	if i < 0 {
		return graphGap("principal", f.ObservedAt, now, fmt.Errorf("no provenance names this attempt"))
	}
	own := f.Claims[i]
	j := slices.IndexFunc(b.Duties, func(d domain.DutyPolicy) bool { return d.Duty == own.Duty })
	if j < 0 {
		return graphHold("duty-policy-missing", "no duty policy is selected for this node")
	}
	res, err := domain.EvaluateDuty(st.Record, f.Judged, b.Duties[j], b.Selector, f.Claims)
	if refusal := (*domain.Refusal)(nil); errors.As(err, &refusal) && refusal.State == "checked-failed" {
		return graphHold("duty-refused", refusal.Code)
	}
	if err != nil {
		return graphGap("duty", f.ObservedAt, now, err)
	}
	if res.State != "satisfied" {
		return graphHold("duty-"+res.State, strings.Join(res.Reasons, ", "))
	}
	if own.Executor.ID != st.Owner {
		return graphHold("principal-not-assigned", "the executing principal does not hold the claim")
	}
	return nil
}

// checkAdmission runs the admission policy on operations derived from the node, against the
// authority's current state rather than the state the assessment recorded.
func (b *GraphBinding) checkAdmission(f GraphFacts, st GraphState, now time.Time) (AdmissionResult, error) {
	a := f.Assessment
	a.Operations = graphOperations(f.Contract.Effects, f.Contract.Outputs)
	if a.Subject != graphSubject(st.Record) {
		return AdmissionResult{}, graphHold("assessment-subject", "the assessment describes another subject")
	}
	res := EvaluateAgenticAdmission(b.Policy, a, AdmissionContext{
		Now: now, StopFlag: st.Stopped, SubjectRevision: st.Record.Candidate.Commit,
		SchemaDigest: st.ContractDigest, EnvironmentDigest: f.Current.EnvironmentDigest,
	})
	limit := AdmitBoundedAgentWork
	if b.LaunchAt != "" {
		limit = b.LaunchAt
	}
	if res.Disposition.rank() < 0 || res.Disposition.rank() > limit.rank() {
		why := string(res.Disposition) + ": " + strings.Join(res.Reasons, ", ")
		for _, fact := range a.Facts {
			if slices.Contains(res.Reasons, "hard-stale:"+string(fact.Check)) {
				return res, graphGap(string(fact.Check), fact.ObservedAt, now, fmt.Errorf("%s", why))
			}
		}
		return res, graphHold("admission", why)
	}
	for _, op := range a.Operations {
		if slices.Contains(st.RevokedOperations, op) {
			return res, graphHold("operation-revoked", op)
		}
	}
	return res, nil
}

// decide is the one policy path. Every boundary runs all of it, on facts read for that boundary and
// on the authority state of that boundary's own transaction.
func (b *GraphBinding) decide(a GraphAssignment, f GraphFacts, st GraphState, now time.Time) (AdmissionResult, error) {
	if err := checkAssignment(a, st, now); err != nil {
		return AdmissionResult{}, err
	}
	if age := now.Sub(f.ObservedAt); f.ObservedAt.IsZero() || age < 0 || age > time.Duration(b.Policy.MaxFactAge) {
		return AdmissionResult{}, graphGap("facts-stale", f.ObservedAt, now, nil)
	}
	if err := checkContract(f.Contract, a, st, f.ObservedAt, now); err != nil {
		return AdmissionResult{}, err
	}
	if err := checkContext(f, st, now); err != nil {
		return AdmissionResult{}, err
	}
	if err := b.checkDuty(f, st, now); err != nil {
		return AdmissionResult{}, err
	}
	return b.checkAdmission(f, st, now)
}

func (b *GraphBinding) facts(ctx context.Context, a GraphAssignment) (GraphFacts, error) {
	f, err := b.Facts(ctx, a)
	if err != nil {
		return f, graphGap("facts", f.ObservedAt, b.Now(), err)
	}
	return f, nil
}

func (b *GraphBinding) receipt(a GraphAssignment, f GraphFacts, st GraphState, res AdmissionResult, now time.Time) (DispatchReceipt, error) {
	r := DispatchReceipt{
		GraphAssignment: a, Reason: "new-work", ContractDigest: st.ContractDigest,
		AcceptanceVersion: st.Record.Acceptance.Version, AcceptanceDigest: st.Record.Acceptance.Digest,
		Candidate: st.Record.Candidate, Profiles: f.Profiles,
		Operations:             graphOperations(f.Contract.Effects, f.Contract.Outputs),
		ContractPolicyRevision: f.Contract.PolicyRevision, EvaluationPolicyDigest: f.Current.PolicyDigest,
	}
	var err error
	if r.AdmissionPolicyDigest, err = graphDigest(b.Policy); err != nil {
		return r, err
	}
	for _, adv := range f.Assessment.Advice {
		ref := PredictionRef{Dimension: adv.Dimension, ProviderVersion: adv.Prediction.ProviderVersion,
			CalibratorVersion: adv.Prediction.CalibratorVersion, EvidenceRefs: adv.Prediction.EvidenceRefs}
		if ref.Digest, err = graphDigest(adv); err != nil {
			return r, err
		}
		r.Predictions = append(r.Predictions, ref)
	}
	// The fingerprint covers the inputs of the run. It leaves out the attempt, the owner and every
	// clock reading, so a repeated tick or a renewed lease is not a change.
	same := f.Current
	same.Work.Attempt = same.Work.Node + ".a1"
	inputs, err := same.Fingerprint()
	if err != nil {
		return r, err
	}
	r.Fingerprint, err = graphDigest([]any{inputs, r.ContractDigest, r.Operations, r.Profiles,
		r.AdmissionPolicyDigest, res.Disposition, res.AdviceApplied})
	r.Admission = res.PolicyResult(r.Fingerprint, now.UTC().Truncate(time.Second))
	return r, err
}

// coalesce compares a new receipt with the journal of the same node. It returns the earlier
// receipt when there is nothing new to run, or a hold when running could repeat an effect.
func coalesce(r *DispatchReceipt, entries []GraphEntry) (*DispatchReceipt, error) {
	for i := range entries {
		e := &entries[i]
		if e.Receipt.Work.Node != r.Work.Node {
			continue
		}
		same := e.Receipt.Fingerprint == r.Fingerprint
		owned := e.Receipt.ClaimGeneration == r.ClaimGeneration
		active := owned && (e.State == GraphReserved || e.State == GraphLaunched)
		switch {
		case same && (active || e.State == GraphAccepted):
			return &e.Receipt, nil
		case e.State == GraphUnknown:
			return nil, graphHold("launch-outcome-unknown", "attempt "+e.Receipt.Work.Attempt+" must be reconciled first")
		case e.Receipt.Work.Attempt == r.Work.Attempt:
			return nil, graphHold("attempt-used", "a retry needs a new attempt")
		case active:
			return nil, graphHold("attempt-in-flight", "attempt "+e.Receipt.Work.Attempt+" has not ended")
		case e.State == GraphFailed:
			r.Reason = "retry"
		case e.State == GraphRevalidate:
			r.Reason = "revalidation"
		}
	}
	return nil, nil
}

// Admit decides whether item may be dispatched and, if so, reserves it in the same transaction.
// An error is a hold: nothing was reserved and nothing may start.
func (b *GraphBinding) Admit(ctx context.Context, item string) (GraphDispatch, error) {
	if b == nil {
		return GraphDispatch{Outcome: GraphUnbound}, nil
	}
	if err := b.check(); err != nil {
		return GraphDispatch{}, err
	}
	a, enrolled, err := b.Assignment(ctx, item)
	if err != nil {
		return GraphDispatch{}, graphGap("cohort", time.Time{}, b.Now(), err)
	}
	if !enrolled {
		return GraphDispatch{Outcome: GraphUnbound}, nil
	}
	f, err := b.facts(ctx, a)
	if err != nil {
		return GraphDispatch{}, err
	}
	out := GraphDispatch{Outcome: GraphLaunch, Packet: f.Contract.Packet}
	err = b.Authority.Transaction(ctx, a.Work, func(tx GraphTx) error {
		st, now := tx.State(), b.Now()
		res, err := b.decide(a, f, st, now)
		if err != nil {
			return err
		}
		if out.Receipt, err = b.receipt(a, f, st, res, now); err != nil {
			return graphGap("receipt", f.ObservedAt, now, err)
		}
		prior, err := coalesce(&out.Receipt, st.Entries)
		if err != nil {
			return err
		}
		if prior != nil {
			out = GraphDispatch{Outcome: GraphCoalesced, Receipt: *prior}
			return nil
		}
		ref, err := tx.Reserve(out.Receipt)
		if err != nil || ref == "" {
			return graphGap("reservation", now, now, err)
		}
		out.Receipt.Reservation = ref
		return tx.Record(GraphEntry{Receipt: out.Receipt, State: GraphReserved})
	})
	if err != nil {
		return GraphDispatch{}, err
	}
	return out, nil
}

// journalled returns the entry for r. A receipt the authority did not write is refused, so
// possession of a well-formed receipt is not admission.
func journalled(r DispatchReceipt, st GraphState, now time.Time) (GraphEntry, error) {
	if err := checkAssignment(r.GraphAssignment, st, now); err != nil {
		return GraphEntry{}, err
	}
	want, err := graphDigest(r)
	if err != nil {
		return GraphEntry{}, graphGap("receipt", time.Time{}, now, err)
	}
	for _, e := range st.Entries {
		if got, err := graphDigest(e.Receipt); err == nil && got == want {
			return e, nil
		}
	}
	return GraphEntry{}, graphHold("not-admitted", "the authority has no such dispatch")
}

// receiptCurrent holds when the definition moved since dispatch, or the head did. A node that
// pushes moves its own head, so for it only the repository and base are fixed.
func receiptCurrent(r DispatchReceipt, st GraphState) error {
	acc := st.Record.Acceptance
	if r.ContractDigest != st.ContractDigest || acc == nil || r.AcceptanceVersion != acc.Version || r.AcceptanceDigest != acc.Digest {
		return graphHold("acceptance-moved", "the contract or acceptance changed after dispatch")
	}
	head := st.Record.Candidate
	if slices.Contains(r.Operations, "push") {
		head.Commit, head.Tree, head.ManifestDigest = r.Candidate.Commit, r.Candidate.Tree, r.Candidate.ManifestDigest
	}
	if head != r.Candidate {
		return graphHold("head-moved", "the candidate changed after dispatch")
	}
	return nil
}

// recheck runs the whole decision again for a receipt, inside one transaction.
func (b *GraphBinding) recheck(ctx context.Context, r DispatchReceipt, then func(GraphTx, GraphEntry, GraphFacts) error) error {
	if b == nil {
		return graphHold("not-admitted", "no binding is configured")
	}
	if err := b.check(); err != nil {
		return err
	}
	f, err := b.facts(ctx, r.GraphAssignment)
	if err != nil {
		return err
	}
	return b.Authority.Transaction(ctx, r.Work, func(tx GraphTx) error {
		st, now := tx.State(), b.Now()
		e, err := journalled(r, st, now)
		if err != nil {
			return err
		}
		if _, err := b.decide(r.GraphAssignment, f, st, now); err != nil {
			return err
		}
		if err := receiptCurrent(r, st); err != nil {
			return err
		}
		return then(tx, e, f)
	})
}

// Launch is called immediately before the run is started. It succeeds once for each receipt.
func (b *GraphBinding) Launch(ctx context.Context, r DispatchReceipt) error {
	return b.recheck(ctx, r, func(tx GraphTx, e GraphEntry, _ GraphFacts) error {
		if e.State != GraphReserved {
			return graphHold("not-reserved", "this dispatch is "+e.State)
		}
		e.State = GraphLaunched
		return tx.Record(e)
	})
}

// CheckEffect is the provider side's own check, made where the effect happens. It does not trust
// the caller to have been admitted: it looks for the launched dispatch at the authority.
func (b *GraphBinding) CheckEffect(ctx context.Context, r DispatchReceipt, effect contract.DispatchEffect) error {
	for _, op := range graphOperations([]contract.DispatchEffect{effect}, nil) {
		if isHumanFloor(op) {
			return graphHold("human-floor:"+op, "no agent performs this operation")
		}
	}
	return b.recheck(ctx, r, func(_ GraphTx, e GraphEntry, f GraphFacts) error {
		if e.State != GraphLaunched {
			return graphHold("not-launched", "this dispatch is "+e.State)
		}
		if !slices.Contains(f.Contract.Effects, effect) {
			return graphHold("effect-undeclared", "the node does not declare this effect")
		}
		return nil
	})
}

// Settle records a dispatch that ended with nothing to accept. unknown=true means the run may
// have started: it is never replayed, and only the authority can reconcile it.
func (b *GraphBinding) Settle(ctx context.Context, r DispatchReceipt, unknown bool, reason string) error {
	return b.Authority.Transaction(ctx, r.Work, func(tx GraphTx) error {
		e, err := journalled(r, tx.State(), b.Now())
		if err != nil {
			return err
		}
		if e.State != GraphReserved && e.State != GraphLaunched {
			return graphHold("already-settled", "this dispatch is "+e.State)
		}
		e.State, e.Reason = GraphFailed, reason
		if unknown {
			e.State = GraphUnknown
		}
		return tx.Record(e)
	})
}

// Accept admits a result. commit makes it durable and runs inside the transaction that compared the
// claim generation, head and acceptance, so none of them can move between the check and the write.
// When something moved, the artifacts are kept, the work is queued for revalidation, and Accept
// returns the hold.
func (b *GraphBinding) Accept(ctx context.Context, r DispatchReceipt, res GraphResult, commit func() error) error {
	if b == nil {
		return graphHold("not-admitted", "no binding is configured")
	}
	if err := b.check(); err != nil {
		return err
	}
	f, factsErr := b.facts(ctx, r.GraphAssignment)
	var held error
	err := b.Authority.Transaction(ctx, r.Work, func(tx GraphTx) error {
		st, now := tx.State(), b.Now()
		e, err := journalled(r, st, now)
		if err != nil {
			return err // a caller that lost the claim writes nothing, not even a mark
		}
		if held = b.resultCurrent(r, res, e, f, factsErr, st, now); held != nil {
			if e.State != GraphLaunched && e.State != GraphUnknown {
				return held
			}
			e.State, e.Artifacts, e.Reason = GraphRevalidate, res.Artifacts, held.Error()
			return tx.Record(e)
		}
		e.State, e.Artifacts = GraphAccepted, res.Artifacts
		if err := tx.Record(e); err != nil {
			return err
		}
		return commit()
	})
	if err != nil {
		return err
	}
	return held
}

func (b *GraphBinding) resultCurrent(r DispatchReceipt, res GraphResult, e GraphEntry, f GraphFacts, factsErr error, st GraphState, now time.Time) error {
	if e.State != GraphLaunched {
		return graphHold("not-launched", "this dispatch is "+e.State)
	}
	if factsErr != nil {
		return factsErr
	}
	if _, err := b.decide(r.GraphAssignment, f, st, now); err != nil {
		return err
	}
	if err := receiptCurrent(r, st); err != nil {
		return err
	}
	if res.Candidate != st.Record.Candidate {
		return graphHold("head-moved", "the result speaks for another candidate")
	}
	return nil
}
