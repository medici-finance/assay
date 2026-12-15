package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/medici-finance/assay/comms/backend/file"
	"github.com/medici-finance/assay/comms/server"
	"github.com/medici-finance/assay/tools/desk/internal/comms"
	"github.com/medici-finance/assay/tools/desk/internal/commsqueue"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
	"github.com/medici-finance/assay/tools/desk/internal/runnertable"
)

// loop.go — commsloop's loopengine.Loop adapter: the DRAIN half of the cell
// gateway. commsgw accepts and queues; this consumer reads the SAME
// accepted-queue (a separate process/binary, agreeing on disk — see
// internal/commsqueue) and lands every item exactly once.
//
// FROZEN CONTRACT (arch doc §8): Name/SelectQueue/TierPolicy/Dispatch/Land/
// OnIdle, implemented exactly — see the compile-time assertion below.
//
// NO DETERMINISTIC ROUTING (#1767 ruling 3). EVERY accepted message that
// clears the routing-boundary ACL re-check (routing.go) is routed by the
// contained prose consult (decide.go) — there is no deterministic routing
// table and no fast path (a report-verb mechanical shortcut lived here until
// the router landed; it is retired). The consult returns one action from a
// closed set; assign.go's compiled table then resolves (action, class, risk)
// to a dispatch Tier. An invalid/timed-out/budget-exhausted/valve-disabled
// consult resolves to the default action (quarantine), so this loop is
// fail-closed by construction whether or not a decider is even configured.
type Loop struct {
	// Root is the gateway's queue directory (ASSAY_COMMS_QUEUE_DIR).
	Root string
	// Mon is the accepted-queue read surface. Required; see monitor.go.
	Mon Monitor
	// ACL is commsloop's OWN compiled lane ACL — independent of commsgw's copy
	// (routing.go's file doc explains why it is a second instance, not a
	// shared call).
	ACL *comms.ACL
	// GuardFn is the kill-switch check. nil defaults to deskkit.Guard; a test
	// substitutes a fake to prove "STOP flag halts mid-drain" without the real
	// ~/.config/assay state directory.
	GuardFn func() error
	// Filer raises the quarantine issue. nil means "held, no issue filed" —
	// still never a drop, just missing the second half of the silent-desk
	// rule (a real Loop always supplies one; see main.go's construction).
	Filer commsqueue.IssueFiler
	// Router is the inbound prose router (decide.go) consulted for the
	// routing decision on every message that clears the ACL re-check. A nil
	// Router is a valid, fail-closed state: TierPolicy falls back to an
	// ephemeral default (the package Question + shared Budget, no Advisor),
	// which reads as the valve being off — every message quarantines.
	// Production wiring (main.go) always supplies a real one via NewRouter.
	Router *Router
	// Now is a test seam; nil means time.Now (UTC).
	Now func() time.Time

	// --- executor dispatch leg (brief 08) --------------------------
	// Native selects the dispatch MODE for a DISPATCHABLE (non-local) tier reaching
	// Dispatch. false (the zero value, the default) is the interim/rollback position: no
	// production call site sets it, so a session-tier item reaching Dispatch today refuses
	// rather than fire a real session or fabricate a result. true drives the item through a
	// real ACP child process (dispatch_native.go), copying verifyloop's native pattern —
	// see cmd/verifyloop/adapter.go's own Native flag, the precedent this mirrors exactly.
	// The report-class shortcut (TierLocal) is UNCHANGED either way: it never spawns a
	// session, so it is not behind this flag.
	Native bool
	// RunnerTable is the tier->runner map an executor session resolves against. When set
	// it is THE runner surface (RunnerID is derived from the resolved entry); nil falls
	// back to RunnerCmd below. See internal/runnertable and verifyloop's identical field.
	RunnerTable *runnertable.RunnerTable
	// RunnerCmd is the legacy single-runner fallback, kept as the test-injection path. A
	// runner that could reach the network needs an explicit value: native mode with both
	// RunnerTable nil and RunnerCmd empty refuses to dispatch.
	RunnerCmd []string
	// RunnerID is this session's own identity (engine's author!=runner left-hand side),
	// used only when neither RunnerTable nor a resolved entry supplies one.
	RunnerID string
	// NativeEnv is appended to the spawned runner's environment. Empty inherits the
	// parent environment unchanged.
	NativeEnv []string
	// NativeTimeout caps one native dispatch (spawn->initialize->session->prompt->parse).
	// Zero uses defaultNativeTimeout.
	NativeTimeout time.Duration
	// MakeWorktree creates the isolated worktree an executor session runs in, returning
	// its dir and a cleanup. nil uses the real `git worktree add --detach` implementation
	// (gitDetachedWorktreeComms). Injected in tests so the native path never touches a
	// real clone.
	MakeWorktree func(loopengine.Item) (dir string, cleanup func(), err error)

	mu      sync.Mutex
	reasons map[string]string // item ID -> routing rationale, set by TierPolicy, consumed by Land.
}

// var _ loopengine.Loop = (*Loop)(nil) pins the frozen contract at compile
// time — Verify row 5.
var _ loopengine.Loop = (*Loop)(nil)

func (l *Loop) clock() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now().UTC()
}

func (l *Loop) guard() error {
	if l.GuardFn != nil {
		return l.GuardFn()
	}
	return deskkit.Guard()
}

// Name implements loopengine.Loop.
func (l *Loop) Name() string { return "commsloop" }

// envelopeItemKey is the map key under Item.Payload the parsed envelope's JSON
// is stored at (SelectQueue writes it; TierPolicy/Land read it back — this
// package's ONE encoding of "an accepted message, carried as a loopengine
// Item").
const envelopeItemKey = "envelope"

// SelectQueue implements loopengine.Loop: a deterministic read of the
// accepted-queue, gated by the kill switch FIRST (so an armed STOP halts the
// drain before a single item is even read this cycle — Verify row 6).
func (l *Loop) SelectQueue() ([]loopengine.Item, error) {
	d, err := l.drain()
	if err != nil {
		return nil, err
	}
	items, err := d.Select()
	if err != nil {
		return nil, err
	}
	out := make([]loopengine.Item, 0, len(items))
	for _, it := range items {
		li, err := toLoopItem(it)
		if err != nil {
			return nil, fmt.Errorf("commsloop: cannot carry accepted message %s as a drain item: %w", it.Envelope.ID, err)
		}
		out = append(out, li)
	}
	return out, nil
}

func toLoopItem(it commsqueue.AcceptedItem) (loopengine.Item, error) {
	raw, err := json.Marshal(it.Envelope)
	if err != nil {
		return loopengine.Item{}, err
	}
	return loopengine.Item{
		ID:     "commsmsg/" + it.Envelope.ID,
		Gate:   "model",
		Effort: "S",
		Payload: map[string]string{
			envelopeItemKey: string(raw),
			"from":          it.Envelope.From.Cell + "/" + it.Envelope.From.Role,
			"to":            it.Envelope.To.Cell + "/" + it.Envelope.To.Role,
			"verb":          it.Envelope.Verb,
		},
	}, nil
}

func envelopeFromItem(item loopengine.Item) (*comms.Envelope, error) {
	raw, ok := item.Payload[envelopeItemKey]
	if !ok || raw == "" {
		return nil, fmt.Errorf("commsloop: item %s carries no envelope payload", item.ID)
	}
	var env comms.Envelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return nil, fmt.Errorf("commsloop: item %s envelope payload does not parse: %w", item.ID, err)
	}
	return &env, nil
}

func (l *Loop) setReason(itemID, reason string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.reasons == nil {
		l.reasons = make(map[string]string)
	}
	l.reasons[itemID] = reason
}

func (l *Loop) takeReason(itemID string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.reasons[itemID]
	delete(l.reasons, itemID)
	return r
}

// router returns l.Router, or an ephemeral fail-closed default when none is
// wired: the package Question and the shared package Budget, no Advisor.
// That default reads exactly like the valve being off (no advisor -> every
// consult resolves to the default action, quarantine) — a Loop built without
// an explicit Router (e.g. an older test fixture) stays fail-closed rather
// than panicking or silently allow-listing.
func (l *Loop) router() *Router {
	if l.Router != nil {
		return l.Router
	}
	return &Router{Question: routerQuestion, Budget: routerBudget}
}

// normalizeClass defaults an absent envelope class to "routine" — the
// least-severe of the two known classes. ParseEnvelope already refuses any
// OTHER unrecognised class at parse time (comms.KnownClass), so an accepted
// message's Class is either "", "routine", or "sensitive"; only the empty
// case needs a default here so Assign() always receives a class it accepts.
func normalizeClass(class string) string {
	if class == "" {
		return "routine"
	}
	return class
}

// TierPolicy implements loopengine.Loop. EVERY accepted message that clears
// the routing-boundary ACL re-check is routed by the contained prose consult
// (decide.go) — #1767 ruling 3, no deterministic routing table, no fast path.
// The consult's action, plus the envelope's class, resolves through
// assign.go's compiled table to a dispatch Tier; a routing rationale is
// recorded either way (setReason) so Land can explain a quarantine or narrate
// a landed message without re-deriving the decision.
func (l *Loop) TierPolicy(item loopengine.Item) (loopengine.Tier, error) {
	env, err := envelopeFromItem(item)
	if err != nil {
		l.setReason(item.ID, err.Error())
		return loopengine.TierHuman, nil
	}

	// DEFENSE IN DEPTH — see routing.go. A message that somehow bypassed
	// commsgw's own ACL stage is still caught HERE, independently, BEFORE it
	// ever reaches the prose consult.
	if err := checkLaneAtRoutingBoundary(env, l.ACL); err != nil {
		l.setReason(item.ID, fmt.Sprintf("ACL bypass caught at the routing boundary (defense in depth, independent of commsgw's own check): %v", err))
		return loopengine.TierHuman, nil
	}

	action := l.router().Route(context.Background(), env)
	class := normalizeClass(env.Class)
	// Derivation: `risk` is a hardcoded false, and this block is the record of
	// why that is sound TODAY — the underived-literal defect (#1065) is closed
	// by this derivation, and the envelope wiring that would let it be DERIVED
	// instead is tracked as the follow-up issue #1722.
	//
	// Why false is the only value a sender could currently contradict nothing
	// with: the risk signal assign.yaml specifies — "carried on the envelope
	// as an INPUT to model resolution" — does not exist on the wire. cellmsg-v1
	// (comms/contract/envelope.go) has no risk field, and its strict parser
	// (DisallowUnknownFields) REFUSES one at parse, so no sender can produce a
	// risk:yes that would ever reach this call. Reading a field nothing can
	// set would be a derivation of a constant wearing a signal's clothes.
	//
	// Enumerating every class of message this router can see, each is covered
	// without the risk axis firing:
	//  1. Unparseable, unverifiable, oversize, unknown-verb or unknown-class
	//     envelopes — refused upstream (commsgw's pre-checks and
	//     ParseEnvelope's typed refusals); they never reach TierPolicy.
	//  2. An envelope whose item payload does not carry or parse — fail closed
	//     to TierHuman at the top of this function, before the consult.
	//  3. An ACL-violating lane — caught by the routing-boundary re-check
	//     above (defense in depth), fail closed to TierHuman, before the
	//     consult.
	//  4. Unclear, suspicious, or injection-shaped content — the router's own
	//     action choice maps it to quarantine, which assign.yaml routes to
	//     TierHuman ALWAYS, regardless of class or risk.
	//  5. Content needing a human's attention or answer — mapped to
	//     escalate-human-issue (always TierHuman) or file-question-issue
	//     (reaches a human by construction, as a filed issue).
	//  6. A consult failure of any kind — invalid, timed-out, budget-exhausted
	//     or valve-disabled — resolves to the pre-declared default action,
	//     quarantine, hence TierHuman (Decide's contract).
	//  7. The remainder — genuine dispatchable work, review and verify
	//     requests, and pure reports — are the actions risk:yes would narrow.
	//     For these the contained prose consult is the designated carrier of
	//     the risk determination until the envelope grows a mechanical signal,
	//     and assign.yaml's axis only ever NARROWS (risk:yes forces
	//     tier:human; it never grants more autonomy), so a pinned false cannot
	//     grant a message more autonomy than the router's action choice
	//     already gave it — it can only fail to narrow further.
	//
	// The residual gap this record does NOT close: a risk-shaped message the
	// contained reader MIS-routes to a dispatch-class action reaches
	// TierSession unattended, because the backstop that exists to catch
	// exactly that (risk:yes -> tier:human) can never fire on a pinned false.
	// Closing that gap is precisely #1722's scope: grow the envelope signal
	// (or a mechanical derivation of one) so this value is derived rather
	// than asserted. Class 6's consult-failure default cannot be the backstop
	// here: it fires only when the consult itself fails (invalid, timed-out,
	// budget-exhausted or valve-disabled), and the gap above is a consult that
	// SUCCEEDS but mis-routes — a path class 6 never sees. What actually limits
	// the gap today is Dispatch's own Native switch (this file): every
	// production call site leaves Native at its zero value, so a TierSession
	// item never fires a real session — it gets mailbox delivery only, plus a
	// synthesized PASS. If Native is ever enabled for commsloop, that backstop
	// is gone and the only remaining layers are dispatchNative's kill switch
	// and roleprofile.go's role-fenced session; #1722 should land before that
	// switch flips.
	const risk = false
	tier, err := Assign(action, class, risk)
	if err != nil {
		l.setReason(item.ID, fmt.Sprintf("router chose action %q (class=%s) but assignment refused: %v — quarantined (fail closed)", action, class, err))
		return loopengine.TierHuman, nil
	}
	l.setReason(item.ID, fmt.Sprintf("router action=%s class=%s tier=%s", action, class, tierName(tier)))
	return tier, nil
}

// staticHandle is an already-resolved loopengine.Handle: Dispatch never fires
// a real session here ("Dispatch stays INTERIM here (emit + await) —
// inert-by-default"; the native dispatch leg is a follow-up deliverable). Its
// Done channel is pre-loaded, so the engine's await returns immediately.
type staticHandle struct {
	item loopengine.Item
	done chan loopengine.Result
}

func (h staticHandle) Done() <-chan loopengine.Result { return h.done }
func (h staticHandle) Item() loopengine.Item          { return h.item }

// Dispatch implements loopengine.Loop. TierHuman is never dispatched by the engine
// itself (its contract routes straight to Land via VerdictRouteHuman); every OTHER tier
// the router's action can resolve to (TierLocal/TierCheap/TierSession) reaches here.
//
// Firing a real worker session is the executor dispatch leg's job (brief 08, inert
// until its own cutover — #1767 ruling 2): with Native enabled, EVERY dispatchable tier
// fires a real, role-fenced ACP session (dispatchNative) — TierLocal included, matching
// the engine's own runner-table vocabulary, where "local" names a cheaper/local runner
// entry, not "no agent" (internal/runnertable's dispatchableTierNames covers exactly
// local/cheap/session).
//
// With Native at its zero value — the interim/rollback position, and what every
// production call site leaves it at today — Dispatch stays exactly as it was before
// this brief: it synthesizes the PASS result directly for every tier, spawning nothing.
// "No session fired" stays true for every message landing this way, whether the router
// even ran or not.
//
// MAILBOX DELIVERY IS THE ALWAYS-ON PATH (#1166). Independently of the executor leg
// — and BEFORE it, so the gate above is unchanged — every message reaching Dispatch is
// placed in the ADDRESSEE role's mailbox (commsqueue.DeliverToMailbox), the mailbox
// `deskcomms poll` reads as that role and `deskcomms ack <id>` clears. Dispatch is the
// right seam because the engine only calls it for a DISPATCHABLE tier: a message the
// routing-boundary ACL re-check refused, or the router quarantined/escalated, resolves
// to TierHuman and lands without ever reaching here — so a refused message is never
// delivered. A delivery that cannot be made refuses the dispatch (could-not-deliver,
// unverifiable) rather than synthesizing a PASS for a message nobody can poll; the
// item stays in the accepted-queue for the engine's retry.
func (l *Loop) Dispatch(item loopengine.Item, tier loopengine.Tier) (loopengine.Handle, error) {
	if err := l.deliverToAddressee(item); err != nil {
		return nil, err
	}
	if l.Native {
		return l.dispatchNative(item, tier)
	}
	ch := make(chan loopengine.Result, 1)
	ch <- loopengine.Result{Item: item, Verdict: loopengine.VerdictPass, RunnerID: "commsloop"}
	close(ch)
	return staticHandle{item: item, done: ch}, nil
}

// deliverToAddressee places the item's envelope in (To.Cell, To.Role)'s mailbox as a
// Notice — the wire shape `deskcomms poll` returns, field-for-field from the envelope
// (Class normalised exactly as TierPolicy routed it). The write is atomic and keyed by
// message id, so a retried Dispatch re-places the SAME unacked notice (idempotent); a
// notice the addressee has already acked is left acked, never resurrected.
func (l *Loop) deliverToAddressee(item loopengine.Item) error {
	env, err := envelopeFromItem(item)
	if err != nil {
		return err
	}
	d, err := l.drain()
	if err != nil {
		return err
	}
	err = d.Deliver(*env, normalizeClass(env.Class))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, server.ErrMailboxUnreadable):
		return deskkit.Unverifiable(fmt.Sprintf("commsloop: could-not-deliver %s to %s/%s mailbox", env.ID, env.To.Cell, env.To.Role), err)
	default:
		return deskkit.Unverifiable(fmt.Sprintf("commsloop: could-not-deliver %s to %s/%s mailbox (item stays queued, nothing landed)", env.ID, env.To.Cell, env.To.Role), err)
	}
}

// Land implements loopengine.Loop: exactly ONE tracked exit per accepted
// message — landed (done + journal line) or quarantined (held + filed issue)
// — and the accepted-queue entry is retired either way, so a message is never
// left both "accepted" and "done"/"held" at once.
func (l *Loop) Land(result loopengine.Result) error {
	env, err := envelopeFromItem(result.Item)
	if err != nil {
		return err
	}
	now := l.clock()
	d, err := l.drain()
	if err != nil {
		return err
	}

	switch result.Verdict {
	case loopengine.VerdictRouteHuman:
		reason := l.takeReason(result.Item.ID)
		if reason == "" {
			reason = "quarantined (no reason recorded — see TierPolicy)"
		}
		return d.Hold(*env, reason, now)

	case loopengine.VerdictPass:
		reason := l.takeReason(result.Item.ID)
		if reason == "" {
			reason = "no routing rationale recorded — see TierPolicy"
		}
		return d.Land(*env, reason, now)

	default:
		return fmt.Errorf("commsloop: unexpected verdict %q for message %s", result.Verdict, env.ID)
	}
}

// drain builds the shared drain service over this loop's ports: the kill
// switch as Stop, the Assay quarantine filer as Quarantine, and the file
// backend at Root with the Monitor as its queue read. commsloop is the
// supervised adapter around it: loopengine supervises the cycle, the router
// and assignment table decide each message's exit, and the drain carries it
// out.
func (l *Loop) drain() (*server.Drain, error) {
	return server.NewDrain(server.DrainConfig{
		Stop:       server.StopFunc(func() error { return guardErr(l.guard()) }),
		Quarantine: loopQuarantine{root: l.Root, filer: l.Filer},
		Backend:    loopBackend{DrainStore: server.DrainStore{Store: file.Store{Root: l.Root}}, mon: l.Mon},
	})
}

// guardErr keeps the kill-switch error's historical "commsloop:" prefix.
func guardErr(err error) error {
	if err != nil {
		return fmt.Errorf("commsloop: %w", err)
	}
	return nil
}

// loopBackend reads the accepted queue through the Monitor, so a nil or
// unreachable Monitor refuses instead of reading as an empty queue.
type loopBackend struct {
	server.DrainStore
	mon Monitor
}

func (b loopBackend) ListAccepted() ([]file.AcceptedItem, error) { return readMonitor(b.mon) }

// loopQuarantine is the Assay quarantine-filing port: it holds the message
// and files its issue. A held message whose issue failed to file is still
// held, so ErrQuarantined is informational here (see isExpectedQuarantineErr).
type loopQuarantine struct {
	root  string
	filer commsqueue.IssueFiler
}

func (q loopQuarantine) Quarantine(env comms.Envelope, reason string, now time.Time) error {
	// commsqueue.Quarantine never returns nil: a held message always comes
	// back as ErrQuarantined, so only a non-ErrQuarantined error propagates.
	if err := commsqueue.Quarantine(q.root, env, reason, now, q.filer); !isExpectedQuarantineErr(err) {
		return err
	}
	return nil
}

// isExpectedQuarantineErr reports whether err is commsqueue.Quarantine's
// EXPECTED informational return (ErrQuarantined — the message IS held, this
// is not a failure to propagate as a Land error) as opposed to a genuine
// failure (the held-mailbox write itself failed, which commsqueue.Quarantine
// does NOT wrap in ErrQuarantined — see its doc).
func isExpectedQuarantineErr(err error) bool {
	return errors.Is(err, commsqueue.ErrQuarantined)
}

// OnIdle implements loopengine.Loop. There is no separate state to refresh
// between cycles — the accepted-queue itself is re-read on the next
// SelectQueue call, and the kill switch is re-checked there too.
func (l *Loop) OnIdle() error { return nil }
