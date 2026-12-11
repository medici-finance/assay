package evaluation

// handoff.go — the handoff edge (graph-execution/45).
//
// A producer brief may declare `handoffs:`: each entry names one consumer brief,
// what it builds on, and the producer Verify row (the contract) that proves it.
// The consumer's depends: edge on that producer is then satisfied by a valid
// consumer receipt (spec: consumer-receipt-v1) even before the producer is
// verified. The receipt is derived by the caller (statusgen/consumerreceipt) and
// reaches this pure evaluator as an observation; nothing here reads a forge.
//
// The rule is narrow on purpose. It applies only to a depends: edge, only when
// the target declares a handoff naming this very consumer, and only while the
// target is not already done/verified. A gates: entry, a feathers: entry, a
// human gate and a milestone or release gate are never satisfied by a receipt.

// Handoff is one declared `handoffs:` entry on a producer brief.
type Handoff struct {
	// Consumer is the consumer brief as "<stream>/<NN>".
	Consumer string
	// Needs is the one line naming what the consumer builds on.
	Needs string
	// Contract is the producer Verify row id that proves it.
	Contract string
}

// The five typed hold codes a handoff edge can carry, and their owners.
const (
	HoldAwaitingDelivery     = "awaiting-delivery"
	HoldAwaitingContractRun  = "awaiting-contract-run"
	HoldContractFailed       = "contract-failed"
	HoldReceiptStale         = "receipt-stale"
	HoldReceiptWrongConsumer = "receipt-wrong-consumer"
)

// ReasonReceiptUnavailableOffline is the could-not-check reason of a handoff
// edge for which the caller derived no receipt observation.
const ReasonReceiptUnavailableOffline = "receipt-unavailable-offline"

// HoldOwner names who clears each hold code.
func HoldOwner(code string) string {
	switch code {
	case HoldAwaitingDelivery:
		return "producer's worker"
	case HoldAwaitingContractRun:
		return "verifier"
	case HoldContractFailed:
		return "producer's repair"
	case HoldReceiptStale:
		return "producer"
	case HoldReceiptWrongConsumer:
		return "producer's author"
	}
	return ""
}

// HoldNextAct is the next act that clears each hold code.
func HoldNextAct(code string) string {
	switch code {
	case HoldAwaitingDelivery:
		return "land the producer's delivery"
	case HoldAwaitingContractRun:
		return "record the contract row at the landing commit or a later mainline commit that leaves the delivery unchanged"
	case HoldContractFailed:
		return "repair the producer through the verifier blocker route"
	case HoldReceiptStale:
		return "re-derive after the version bump, revert or later delivery"
	case HoldReceiptWrongConsumer:
		return "correct the producer's handoffs:"
	}
	return ""
}

// The next acts of an admitted or could-not-check handoff edge.
const (
	NextActAdmitted      = "pick up; the first consumer test runs against the landing commit"
	NextActOffline       = "derive receipts with --consumer-receipts --forge"
	NextActCouldNotCheck = "fix the named reason, then re-derive"
)

// ReceiptKey keys EligibilityInput.Receipts.
func ReceiptKey(producer, consumer string) string { return producer + "->" + consumer }

// ReceiptObservation is the caller's derivation of one consumer receipt.
type ReceiptObservation struct {
	// State is satisfied (a valid receipt), unsatisfied (Hold names why) or
	// could-not-check (Reason names why; never satisfies, carries no hold).
	State  EligibilityState
	Hold   string
	Reason string
	// Digest, Landing and Result describe the valid receipt (State satisfied).
	Digest  string
	Landing string
	Result  string
	// Why is extra detail for a hold or could-not-check.
	Why string
}

// HandoffVerdict is one handoff edge as the evaluator decided it.
type HandoffVerdict struct {
	Producer string           `json:"producer"`
	Consumer string           `json:"consumer"`
	Needs    string           `json:"needs"`
	Contract string           `json:"contract"`
	State    EligibilityState `json:"state"`
	Hold     string           `json:"hold,omitempty"`
	Owner    string           `json:"owner,omitempty"`
	Reason   string           `json:"reason,omitempty"`
	Digest   string           `json:"digest,omitempty"`
	Landing  string           `json:"landing_commit,omitempty"`
	Result   string           `json:"result,omitempty"`
	Next     string           `json:"next,omitempty"`
	Why      string           `json:"-"`
}

// edge renders a not-satisfied handoff as the depends: hold it is.
func (h HandoffVerdict) edge() EdgeVerdict {
	reason := h.Reason
	if h.Hold != "" {
		reason = "handoff: " + h.Hold
	}
	return EdgeVerdict{Ref: h.Producer, Type: "build-dep", Reason: reason, State: h.State, Hold: h.Hold, Owner: h.Owner, Why: h.Why}
}

// handoffTo returns the handoff the depends: target dep declares to consumer.
func handoffTo(streams []Stream, dep, consumer string) (Handoff, bool) {
	b, ok := findBrief(streams, dep)
	if !ok {
		return Handoff{}, false
	}
	for _, h := range b.Handoffs {
		if h.Consumer == consumer {
			return h, true
		}
	}
	return Handoff{}, false
}

func findBrief(streams []Stream, id string) (Brief, bool) {
	for _, s := range streams {
		for _, b := range s.Briefs {
			if s.Name+"/"+b.Num == id {
				return b, true
			}
		}
	}
	return Brief{}, false
}

// resolveHandoff decides one handoff edge from the caller's observation.
func resolveHandoff(in EligibilityInput, producer, consumer string, h Handoff) HandoffVerdict {
	v := HandoffVerdict{Producer: producer, Consumer: consumer, Needs: h.Needs, Contract: h.Contract}
	obs, ok := in.Receipts[ReceiptKey(producer, consumer)]
	switch {
	case !ok:
		v.State, v.Reason = StateCouldNotCheck, ReasonReceiptUnavailableOffline
		v.Next = NextActOffline
	case obs.State == StateSatisfied && obs.Digest != "":
		v.State, v.Digest, v.Landing, v.Result = StateSatisfied, obs.Digest, obs.Landing, obs.Result
		v.Next = NextActAdmitted
	case obs.State == StateUnsatisfied && HoldOwner(obs.Hold) != "":
		v.State, v.Hold, v.Owner, v.Next, v.Why = StateUnsatisfied, obs.Hold, HoldOwner(obs.Hold), HoldNextAct(obs.Hold), obs.Why
	default:
		// Anything else — could-not-check, an unknown hold code, a "satisfied"
		// observation without a digest — never satisfies and carries no code.
		v.State, v.Reason, v.Why = StateCouldNotCheck, obs.Reason, obs.Why
		if v.Reason == "" {
			v.Reason = "receipt observation is not a valid receipt or hold"
		}
		v.Next = NextActCouldNotCheck
	}
	return v
}
