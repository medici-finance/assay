package ahp

import "errors"

// Refusals from the answer gate.
var (
	ErrRevoked        = errors.New("ahp: authority revoked")
	ErrStaleIdentity  = errors.New("ahp: request names a previous desk incarnation")
	ErrNotPending     = errors.New("ahp: call is not pending")
	ErrWrongSession   = errors.New("ahp: request names a different session")
	ErrOutcomeUnknown = errors.New("ahp: write outcome unknown; never retried")
)

// Answer is an operator's answer to a pending tool-call confirmation, bound
// to what the operator was looking at when they answered.
type Answer struct {
	Operator    string
	URI         string
	Incarnation string
	Call        string
	Approve     bool
}

// Authority is the operator's current right to answer, re-read at the moment
// of the write (deskd re-validates after its wait the same way).
type Authority interface {
	Allowed(operator string) bool
}

// Grants is a revocable set of operators.
type Grants map[string]bool

// Allowed reports a current grant.
func (g Grants) Allowed(op string) bool { return g[op] }

// FakeExecutor stands in for the agent: it counts the writes that reach it.
// Nothing in this package can write anywhere else.
type FakeExecutor struct {
	Writes []Answer
}

// Execute records a write and confirms it on the host.
func (f *FakeExecutor) Execute(h *Host, a Answer) {
	f.Writes = append(f.Writes, a)
	h.Confirm(a.Call, a.Approve)
}

// Gate admits an answer only if, at the moment of the write, the operator
// still holds authority, the request names the host's current session URI
// AND incarnation, and the call is still pending. This mirrors deskd's
// WaitThenSend: bind to the handle epoch, re-check authority after the wait.
type Gate struct {
	Auth Authority
	Exec *FakeExecutor
}

// Answer applies the checks in order and executes at most once.
func (g *Gate) Answer(h *Host, a Answer) error {
	if !g.Auth.Allowed(a.Operator) {
		return ErrRevoked
	}
	if a.URI != h.URI {
		return ErrWrongSession
	}
	if a.Incarnation != h.Incarnation {
		return ErrStaleIdentity
	}
	if !h.Pending(a.Call) {
		return ErrNotPending
	}
	g.Exec.Execute(h, a)
	return nil
}

// NaiveGate is the negative control: it binds an answer to the session URI
// and call id only, as a client that trusts AHP's client-chosen session URI
// as identity would. A replacement desk under the same URI fools it.
type NaiveGate struct {
	Exec *FakeExecutor
}

// Answer checks only URI and pending state.
func (g *NaiveGate) Answer(h *Host, a Answer) error {
	if a.URI != h.URI {
		return ErrWrongSession
	}
	if !h.Pending(a.Call) {
		return ErrNotPending
	}
	g.Exec.Execute(h, a)
	return nil
}
