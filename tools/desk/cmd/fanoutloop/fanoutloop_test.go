package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// --- test harness -----------------------------------------------------------------------------

// engineTestTimeout bounds every "wait for an async engine condition / wait for the engine to
// exit" deadline in this file. These deadlines are wedge SAFETY NETS, not measurements: the
// conditions they poll (pool fills, all items drain, the engine exits after STOP) are reached in
// milliseconds on an idle machine, so the ceiling is only ever hit on a genuine no-exit bug.
//
// The old 5s ceiling was calibrated to unloaded speed and reddened intermittently under the CPU
// saturation of a whole-module `go test ./...` run (#738): every subtest's goroutines get
// starved and a near-instant condition misses a 5s poll deadline, even though nothing is actually
// wedged. A genuinely load-tolerant ceiling removes that timing/load assumption without weakening
// any assertion — a real wedge still fails, just after a longer, unambiguous wait. Kept well under
// the module's own `-timeout` so a true wedge still surfaces as a readable per-test failure rather
// than a whole-suite kill.
const engineTestTimeout = 60 * time.Second

// setupDeskHome points $HOME at a fresh temp dir (clean desk-tools flag dir), neutralises the
// ambient kill switch, and pins DESK_LOOP to the REGISTERED loop name so the engine's per-loop
// stop guard resolves (an unregistered name is exit-6 could-not-check). Returns the desk-tools dir
// so a test can plant STOP flags.
func setupDeskHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DESK_TOOLS_DISABLED", "")
	t.Setenv("CLAUDE_SESSION_ID", "fanoutloop-test")
	t.Setenv("DESK_LOOP", "worker-desk")
	return filepath.Join(home, ".config", "assay")
}

func newLoopCfg(loop *FanoutLoop, pool int, claims string) loopengine.Config {
	return loopengine.Config{
		PoolSize:     pool,
		IdlePoll:     3 * time.Millisecond,
		ClaimsDir:    claims,
		StaleClaim:   time.Hour,
		RunnerID:     loop.RunnerID, // "" for batch — author!=runner disabled (per-worker authorship)
		WorkEvidence: loop.workEvidence,
	}
}

// runUntil runs the engine in a goroutine and plants a STOP flag once stopWhen() holds, so the
// never-self-exiting engine terminates deterministically.
func runUntil(t *testing.T, cfg loopengine.Config, loop loopengine.Loop, deskDir string, stopWhen func() bool) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- loopengine.Run(cfg, loop) }()
	deadline := time.After(engineTestTimeout)
	planted := false
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			if !planted && stopWhen() {
				planted = true
				if err := os.MkdirAll(deskDir, 0o700); err != nil {
					t.Fatalf("mkdir deskdir: %v", err)
				}
				if err := os.WriteFile(filepath.Join(deskDir, "STOP"), []byte("test stop\n"), 0o600); err != nil {
					t.Fatalf("write STOP: %v", err)
				}
			}
		case <-deadline:
			t.Fatal("engine did not stop within deadline (possible wedge / no-exit bug)")
		}
	}
}

func waitFor(t *testing.T, d time.Duration, cond func() bool, what string) {
	t.Helper()
	deadline := time.After(d)
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-deadline:
			t.Fatalf("timeout waiting for %s", what)
		case <-tick.C:
			if cond() {
				return
			}
		}
	}
}

// dispatchRec is the interim-mode Feeder made deterministic: it records dispatch order and can
// BLOCK a chosen item in flight (via a per-ID gate) so a test can hold the pool in a known state.
type dispatchRec struct {
	mu    sync.Mutex
	order []string
	gates map[string]chan struct{}
}

func (d *dispatchRec) feeder(it loopengine.Item, tier loopengine.Tier, prompt string) (loopengine.Result, error) {
	d.mu.Lock()
	d.order = append(d.order, it.ID)
	g := d.gates[it.ID]
	d.mu.Unlock()
	if g != nil {
		<-g // block in flight until released
	}
	return loopengine.Result{Item: it, Verdict: loopengine.VerdictPass, RunnerID: "worker-app", Artifact: "pr://" + it.ID}, nil
}

func (d *dispatchRec) dispatched() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]string, len(d.order))
	copy(out, d.order)
	return out
}

func (d *dispatchRec) has(id string) bool {
	for _, x := range d.dispatched() {
		if x == id {
			return true
		}
	}
	return false
}

// recordingSink captures what the near-no-op Land does: RecordDispatch (the dispatch log) and
// ReleaseDispatchClaim (branch-as-claim takeover). There is deliberately NO evidence/flip method to
// capture — Land has none, which is the point.
type recordingSink struct {
	mu       sync.Mutex
	recorded []loopengine.Result
	released []string
}

func (s *recordingSink) RecordDispatch(r loopengine.Result) error {
	s.mu.Lock()
	s.recorded = append(s.recorded, r)
	s.mu.Unlock()
	return nil
}

func (s *recordingSink) ReleaseDispatchClaim(it loopengine.Item) error {
	s.mu.Lock()
	s.released = append(s.released, it.ID)
	s.mu.Unlock()
	return nil
}

func (s *recordingSink) landedIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.recorded))
	for _, r := range s.recorded {
		out = append(out, r.Item.ID)
	}
	return out
}

func briefRow(stream, num, effort, execTier, gate string, oo bool) BoardRow {
	return BoardRow{
		Stream: stream, Num: num, Title: "t", Effort: effort, ExecTier: execTier, Gate: gate,
		OutOfRepo: oo, BriefPath: "docs/streams/" + stream + "/brief-" + num + "-x.md",
	}
}

// noRework is the explicit "nothing waiting in Awaiting-implementer-rework" fixture every test
// that does not itself exercise the rework source passes as FanoutLoop.Rework. Without it, an
// unset Rework field falls through to reworkSource's PRODUCTION default (readAwaitingRework,
// which reads the real ambient repo's STATUS.md exactly as boardSource's own default reads
// readNextUp) — hermetic only when every construction site stubs it, the same discipline these
// tests already hold Board to.
func noRework() ([]BoardRow, error) { return nil, nil }

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func indexOf(ss []string, s string) int {
	for i, x := range ss {
		if x == s {
			return i
		}
	}
	return -1
}

// --- Verify row 2: standing pool + refill + orphan-resume priority ----------------------------

// TestPool exercises the whole standing-pool contract batch-fanout needs from the engine: fills to
// the standing N, REFILLS on completion, ORPHAN-RESUME PRIORITY preempts fresh dispatch,
// intake/`issue-<NN>` placeholders ARE dispatched (this loop's own work, Procedure 2), and a
// different loop's `review-request` dispatch token is excluded. Subtest names carry the words `refill` and
// `resume-priority` so the brief's Verify row 2 grep (`-run 'Pool' … grep -cE refill resume-priority`)
// observes both were exercised.
func TestPool(t *testing.T) {
	t.Run("fills-to-standing-pool-of-8", func(t *testing.T) {
		deskDir := setupDeskHome(t)
		gate := make(chan struct{})
		dr := &dispatchRec{gates: map[string]chan struct{}{}}
		sink := &recordingSink{}
		var rows []BoardRow
		for i := 0; i < 12; i++ {
			id := fmt.Sprintf("%02d", i)
			rows = append(rows, briefRow("pool", id, "M", "", "model", false))
			dr.gates["pool/"+id] = gate // every item blocks until released
		}
		loop := &FanoutLoop{Board: func() ([]BoardRow, error) { return rows, nil }, Rework: noRework, Feeder: dr.feeder, DispatchSink: sink, Emit: io.Discard}
		cfg := newLoopCfg(loop, 8, t.TempDir())

		errc := make(chan error, 1)
		go func() { errc <- loopengine.Run(cfg, loop) }()

		waitFor(t, engineTestTimeout, func() bool { return len(dr.dispatched()) >= 8 }, "pool to fill to 8")
		time.Sleep(25 * time.Millisecond) // no completion can arrive (gate closed) → pool cannot exceed 8
		if n := len(dr.dispatched()); n != 8 {
			t.Fatalf("standing pool exceeded its cap: %d in flight, want exactly 8", n)
		}
		t.Logf("standing-pool: held exactly 8 workers in flight under 12 eligible")

		close(gate) // release all → they land, freed slots refill with the remaining 4
		waitFor(t, engineTestTimeout, func() bool { return len(sink.landedIDs()) >= 12 }, "all 12 to drain via refill")

		if err := os.MkdirAll(deskDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(deskDir, "STOP"), []byte("stop\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-errc:
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
		case <-time.After(engineTestTimeout):
			t.Fatal("engine did not exit after STOP")
		}
		if n := len(dr.dispatched()); n != 12 {
			t.Fatalf("pool of 8 must refill all 12 through: dispatched %d", n)
		}
	})

	t.Run("refill-on-completion", func(t *testing.T) {
		deskDir := setupDeskHome(t)
		dr := &dispatchRec{gates: map[string]chan struct{}{}}
		var rows []BoardRow
		for i := 0; i < 5; i++ {
			rows = append(rows, briefRow("s", fmt.Sprintf("0%d", i), "M", "", "model", false))
		}
		loop := &FanoutLoop{Board: func() ([]BoardRow, error) { return rows, nil }, Rework: noRework, Feeder: dr.feeder, Emit: io.Discard}
		cfg := newLoopCfg(loop, 2, t.TempDir())

		err := runUntil(t, cfg, loop, deskDir, func() bool { return len(dr.dispatched()) >= 5 })
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if n := len(dr.dispatched()); n != 5 {
			t.Fatalf("a pool of 2 must refill 5 items through on completion; dispatched %d", n)
		}
		t.Logf("refill: a standing pool of 2 drained 5 items by refill-on-completion")
	})

	t.Run("resume-priority-preempts-fresh", func(t *testing.T) {
		deskDir := setupDeskHome(t)
		dr := &dispatchRec{gates: map[string]chan struct{}{}}
		fresh := briefRow("fresh", "01", "S", "", "model", false)
		orphan := OrphanPR{Repo: "medici-finance/assay", Number: 1234, ID: "resume:pr-1234", Branch: "feat/x", Findings: "address review"}
		loop := &FanoutLoop{
			Board:   func() ([]BoardRow, error) { return []BoardRow{fresh}, nil },
			Orphans: func() ([]OrphanPR, error) { return []OrphanPR{orphan}, nil },
			Rework:  noRework,
			Feeder:  dr.feeder, Emit: io.Discard,
		}
		cfg := newLoopCfg(loop, 1, t.TempDir()) // ONE slot: whoever goes first is the priority winner

		err := runUntil(t, cfg, loop, deskDir, func() bool { return dr.has("resume:pr-1234") && dr.has("fresh/01") })
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		order := dr.dispatched()
		if len(order) == 0 || order[0] != "resume:pr-1234" {
			t.Fatalf("resume-priority: orphan resume did not preempt fresh dispatch (order=%v)", order)
		}
		t.Logf("resume-priority: the orphan resume preempted the fresh brief (order=%v)", order)
	})

	t.Run("intake-placeholder-dispatched", func(t *testing.T) {
		// Per the worker-desk dispatch spec (Procedure 2 — "INCLUDE issue-placeholders —
		// `issue-<NN>` rows ARE yours to dispatch"), an unclaimed `todo` issue placeholder on the
		// board IS this loop's work and MUST be dispatched. issue-loop is the single largest work
		// class; dropping it silently ships the loop pre-blinded to it at cutover.
		deskDir := setupDeskHome(t)
		dr := &dispatchRec{gates: map[string]chan struct{}{}}
		rows := []BoardRow{
			{Stream: "intake", Num: "issue-42", Title: "placeholder", BriefPath: "docs/streams/intake/x.md"},
			briefRow("real", "01", "M", "", "model", false),
		}
		loop := &FanoutLoop{Board: func() ([]BoardRow, error) { return rows, nil }, Rework: noRework, Feeder: dr.feeder, Emit: io.Discard}
		cfg := newLoopCfg(loop, 4, t.TempDir())

		err := runUntil(t, cfg, loop, deskDir, func() bool { return dr.has("intake/issue-42") && dr.has("real/01") })
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if !dr.has("intake/issue-42") {
			t.Fatal("an intake/issue-* placeholder was NOT dispatched — per worker-desk Procedure 2, `issue-<NN>` rows ARE this loop's to dispatch")
		}
	})

	t.Run("review-request-token-excluded", func(t *testing.T) {
		// A `review-request` issue is a dispatch token for the review loop (pr-review-desk), NOT
		// worker-desk's work — the issue-loop work-scanner excludes it by its `review-request`
		// label. It must NOT be dispatched here even though it is issue-shaped by number.
		deskDir := setupDeskHome(t)
		dr := &dispatchRec{gates: map[string]chan struct{}{}}
		rows := []BoardRow{
			{Stream: "intake", Num: "issue-77", Title: "review-request: PR #123 — code + security", BriefPath: "docs/streams/intake/rr.md"},
			briefRow("real", "02", "M", "", "model", false),
		}
		loop := &FanoutLoop{Board: func() ([]BoardRow, error) { return rows, nil }, Rework: noRework, Feeder: dr.feeder, Emit: io.Discard}
		cfg := newLoopCfg(loop, 4, t.TempDir())

		err := runUntil(t, cfg, loop, deskDir, func() bool { return dr.has("real/02") })
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if dr.has("intake/issue-77") {
			t.Fatal("a review-request dispatch token was dispatched — those belong to the review loop, not worker-desk")
		}
	})
}

// --- out-of-repo serialization -----------------------------------------------------------------

// TestSerial proves the out-of-repo serialization: at most ONE brief declaring
// `out-of-repo files:` may be in flight across all streams. It is enforced on the engine's existing
// WorkEvidence config seam (a typed check), so the frozen Loop contract is untouched.
func TestSerial(t *testing.T) {
	deskDir := setupDeskHome(t)
	gateA := make(chan struct{})
	dr := &dispatchRec{gates: map[string]chan struct{}{"oo-a/01": gateA}}
	sink := &recordingSink{}
	rows := []BoardRow{
		briefRow("oo-a", "01", "M", "", "model", true),   // out-of-repo A (blocks in flight)
		briefRow("oo-b", "01", "M", "", "model", true),   // out-of-repo B (must be refused while A holds the slot)
		briefRow("plain", "01", "M", "", "model", false), // normal C (dispatches freely)
	}
	loop := &FanoutLoop{Board: func() ([]BoardRow, error) { return rows, nil }, Rework: noRework, Feeder: dr.feeder, DispatchSink: sink, Emit: io.Discard}
	cfg := newLoopCfg(loop, 8, t.TempDir())

	errc := make(chan error, 1)
	go func() { errc <- loopengine.Run(cfg, loop) }()

	// A is in flight and C landed; B must NOT have been dispatched (single out-of-repo slot held by A).
	waitFor(t, engineTestTimeout, func() bool { return dr.has("oo-a/01") && contains(sink.landedIDs(), "plain/01") }, "A in flight and C landed")
	time.Sleep(30 * time.Millisecond) // give a wrongful second out-of-repo dispatch a chance to happen
	if dr.has("oo-b/01") {
		t.Fatal("a SECOND out-of-repo brief dispatched while the first was in flight — out-of-repo serialization broken")
	}

	close(gateA) // A lands → the single out-of-repo slot frees → B becomes dispatchable
	waitFor(t, engineTestTimeout, func() bool { return dr.has("oo-b/01") }, "B to dispatch after A landed")

	order := dr.dispatched()
	if indexOf(order, "oo-a/01") > indexOf(order, "oo-b/01") {
		t.Fatalf("B dispatched before A — serialization must release only after A lands (order=%v)", order)
	}

	if err := os.WriteFile(filepath.Join(deskDir, "STOP"), []byte("stop\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(engineTestTimeout):
		t.Fatal("engine did not exit after STOP")
	}
}

// --- negative test: claim collision via the shared claims dir ---------------------------------

// TestClaimCollisionSharedClaimsDir proves a concurrent claimant holding an item via the SHARED
// claims dir (e.g. an intake dispatcher) blocks this loop from double-dispatching that item —
// the structural no-double-dispatch guarantee, which is engine-owned and inherited unchanged.
func TestClaimCollision_SharedClaimsDir(t *testing.T) {
	deskDir := setupDeskHome(t)
	claims := t.TempDir()
	ok, err := deskkit.Acquire(
		deskkit.ClaimConfig{ClaimsDir: claims, StaleClaim: time.Hour},
		deskkit.Claim{Kind: deskkit.KindDispatch, Item: "hold/01", Owner: "intake-desk"})
	if err != nil || !ok {
		t.Fatalf("preplant concurrent claim: ok=%v err=%v", ok, err)
	}

	dr := &dispatchRec{gates: map[string]chan struct{}{}}
	rows := []BoardRow{
		briefRow("free", "01", "M", "", "model", false),
		briefRow("hold", "01", "M", "", "model", false), // held elsewhere via the shared claims dir
		briefRow("free", "02", "M", "", "model", false),
	}
	loop := &FanoutLoop{Board: func() ([]BoardRow, error) { return rows, nil }, Rework: noRework, Feeder: dr.feeder, Emit: io.Discard}
	cfg := newLoopCfg(loop, 3, claims)

	err = runUntil(t, cfg, loop, deskDir, func() bool { return dr.has("free/01") && dr.has("free/02") })
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if dr.has("hold/01") {
		t.Fatal("an item with a live claim held elsewhere via the shared claims dir was dispatched (double-dispatch)")
	}
}

// --- negative test: cap-starved pool fills remaining slots with orphan resumes ----------------

// TestCapStarvedFillsWithOrphans proves that when the fresh Next-up queue is cap-starved (fewer
// eligible rows than free slots), the remaining slots are filled with orphan resumes BEFORE a slot
// idles — the SKILL's "must never idle a slot" rule, realised through SelectQueue's ordering.
func TestCapStarvedFillsWithOrphans(t *testing.T) {
	deskDir := setupDeskHome(t)
	gate := make(chan struct{})
	dr := &dispatchRec{gates: map[string]chan struct{}{}}
	for _, id := range []string{"capped/01", "resume:1", "resume:2"} {
		dr.gates[id] = gate // hold all three so occupancy is observable
	}
	fresh := briefRow("capped", "01", "M", "", "model", false)
	orphans := []OrphanPR{
		{Repo: "r", Number: 1, ID: "resume:1", Branch: "b1"},
		{Repo: "r", Number: 2, ID: "resume:2", Branch: "b2"},
	}
	loop := &FanoutLoop{
		Board:   func() ([]BoardRow, error) { return []BoardRow{fresh}, nil },
		Orphans: func() ([]OrphanPR, error) { return orphans, nil },
		Rework:  noRework,
		Feeder:  dr.feeder, Emit: io.Discard,
	}
	cfg := newLoopCfg(loop, 3, t.TempDir()) // 3 slots, only 1 fresh brief → 2 must be orphan resumes

	errc := make(chan error, 1)
	go func() { errc <- loopengine.Run(cfg, loop) }()

	waitFor(t, engineTestTimeout, func() bool { return len(dr.dispatched()) >= 3 }, "3 slots to fill (1 fresh + 2 orphan resumes)")
	time.Sleep(20 * time.Millisecond)
	d := dr.dispatched()
	if len(d) != 3 {
		t.Fatalf("want exactly 3 slots filled, got %d: %v", len(d), d)
	}
	for _, want := range []string{"capped/01", "resume:1", "resume:2"} {
		if !dr.has(want) {
			t.Fatalf("slot not filled by %s — orphans must fill before a slot idles (dispatched=%v)", want, d)
		}
	}

	close(gate)
	if err := os.WriteFile(filepath.Join(deskDir, "STOP"), []byte("stop\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(engineTestTimeout):
		t.Fatal("engine did not exit after STOP")
	}
}

// --- TierPolicy: effort × exec-tier, gate:human dispatches normally ---------------------------

func TestTierPolicyEffortAndExecTier(t *testing.T) {
	f := &FanoutLoop{}
	brief := func(effort, execTier, gate string) loopengine.Item {
		return loopengine.Item{Effort: effort, ExecTier: execTier, Gate: gate, Payload: map[string]string{"kind": kindBrief}}
	}
	cases := []struct {
		name string
		it   loopengine.Item
		want loopengine.Tier
	}{
		{"S -> session", brief("S", "", "model"), loopengine.TierSession},
		{"M -> cheap", brief("M", "", "model"), loopengine.TierCheap},
		{"L -> cheap", brief("L", "", "model"), loopengine.TierCheap},
		{"unspecified -> cheap", brief("", "", "model"), loopengine.TierCheap},
		{"exec:strong overrides L -> session", brief("L", "strong", "model"), loopengine.TierSession},
		{"exec:strong overrides S -> session", brief("S", "strong", "model"), loopengine.TierSession},
		{"gate:human dispatches normally (M -> cheap, NOT human)", brief("M", "", "human"), loopengine.TierCheap},
		{"orphan resume -> cheap", loopengine.Item{Payload: map[string]string{"kind": kindOrphan}}, loopengine.TierCheap},
	}
	for _, c := range cases {
		got, err := f.TierPolicy(c.it)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Fatalf("%s: got %v want %v", c.name, got, c.want)
		}
		if got == loopengine.TierHuman {
			t.Fatalf("%s: batch-fanout must NEVER emit TierHuman (gate:human dispatches normally)", c.name)
		}
	}

	// Reachable set is disjoint from verify-desk's on TierLocal — the contract-generalization point.
	reach := f.reachableTiers()
	if len(reach) != 2 || reach[0] != loopengine.TierCheap || reach[1] != loopengine.TierSession {
		t.Fatalf("reachableTiers = %v; want [cheap session]", reach)
	}
	for _, tr := range reach {
		if tr == loopengine.TierLocal || tr == loopengine.TierHuman {
			t.Fatalf("reachable set must exclude TierLocal and TierHuman, got %v", tr)
		}
	}
}

// --- Land is a near-no-op: record + release, no Evidence, no flip -----------------------------

func TestLand_NearNoOp_RecordsAndReleases(t *testing.T) {
	sink := &recordingSink{}
	loop := &FanoutLoop{DispatchSink: sink}
	r := loopengine.Result{
		Item:     loopengine.Item{ID: "fixture/02", Payload: map[string]string{"repo": "medici-finance/assay"}},
		Verdict:  loopengine.VerdictPass,
		RunnerID: "worker-app",
		Artifact: "https://github.com/medici-finance/assay/pull/1",
	}
	if err := loop.Land(r); err != nil {
		t.Fatalf("Land: %v", err)
	}
	if len(sink.recorded) != 1 || sink.recorded[0].Item.ID != "fixture/02" {
		t.Fatalf("Land did not record the handle in the dispatch log: %+v", sink.recorded)
	}
	if len(sink.released) != 1 || sink.released[0] != "fixture/02" {
		t.Fatalf("Land did not release the dispatch claim (branch-as-claim takeover): %v", sink.released)
	}
	// Land marks the item handled so the board's claim-filtering is modelled and the queue drains.
	if !loop.isHandled("fixture/02") {
		t.Fatal("Land did not mark the item handled")
	}
}

// --- the real claim-release command shape (unit, no network) ----------------------------------

// recordingForge is a deskkit.Forge that records the one operation this sink is allowed to
// reach for. Every other method panics: a sink that grew a second forge call would fail here
// rather than quietly acquire reach, which is the property the closed-forge-surface brief is about.
type recordingForge struct {
	deskkit.Forge // embedded nil — any un-overridden method panics on call
	repo          deskkit.ForgeRepo
	ref           string
	calls         int
	err           error
}

func (f *recordingForge) DeleteRef(repo deskkit.ForgeRepo, ref string) error {
	f.repo, f.ref, f.calls = repo, ref, f.calls+1
	return f.err
}

// TestReleaseDispatchClaim_UsesEnumeratedDeleteRef pins the shape of the claim release // the closed-forge-surface brief retired the `gh api -X DELETE repos/<o>/<r>/git/refs/…` passthrough. What is
// asserted is that the sink hands the forge a repo coordinate and a ref INSIDE the dispatch
// namespace — not a REST path — so the reach of this call site is one operation on one ref,
// not the whole API.
func TestReleaseDispatchClaim_UsesEnumeratedDeleteRef(t *testing.T) {
	f := &recordingForge{}
	s, serr := newForgeDispatchSink(io.Discard, staticResolver(f))
	if serr != nil {
		t.Fatalf("newForgeDispatchSink: %v", serr)
	}
	it := loopengine.Item{ID: "fixture/02", Payload: map[string]string{"repo": "medici-finance/assay"}}
	if err := s.ReleaseDispatchClaim(it); err != nil {
		t.Fatalf("ReleaseDispatchClaim: %v", err)
	}
	if f.calls != 1 {
		t.Fatalf("expected exactly one forge call, got %d", f.calls)
	}
	if want := (deskkit.ForgeRepo{Owner: "medici-finance", Name: "assay"}); f.repo != want {
		t.Fatalf("repo coordinate: got %+v want %+v", f.repo, want)
	}
	if want := deskkit.ClaimRefNamespace + "/fixture--02"; f.ref != want {
		t.Fatalf("ref: got %q want %q", f.ref, want)
	}
	// The ref the sink builds must survive the interface's own namespace validation — a ref
	// that ValidateRefPath refuses would mean the sink can never release a claim at all.
	if _, err := deskkit.ValidateRefPath(f.ref); err != nil {
		t.Fatalf("the ref this sink constructs is refused by ValidateRefPath: %v", err)
	}

	// A missing ref (already released) is a no-op, not an error.
	for _, gone := range []error{
		&deskkit.ForgeAPIError{Status: 404, Method: "DELETE", Path: "/x"},
		&deskkit.ForgeAPIError{Status: 422, Method: "DELETE", Path: "/x"},
	} {
		f.err = gone
		if err := s.ReleaseDispatchClaim(it); err != nil {
			t.Fatalf("missing ref (%v) must be a no-op: %v", gone, err)
		}
	}
	// A permission or credential failure is NOT swallowed: reporting a still-held claim as
	// released is how two workers land on one item.
	f.err = &deskkit.ForgeAPIError{Status: 403, Method: "DELETE", Path: "/x"}
	if err := s.ReleaseDispatchClaim(it); err == nil {
		t.Fatal("a 403 on the claim release must surface, not be swallowed as already-gone")
	}
	// A malformed target repo never reaches the forge.
	f.err, f.calls = nil, 0
	bad := loopengine.Item{ID: "fixture/03", Payload: map[string]string{"repo": "notaslug"}}
	if err := s.ReleaseDispatchClaim(bad); err == nil {
		t.Fatal("a repo that is not owner/name must be refused")
	}
	if f.calls != 0 {
		t.Fatalf("a refused repo still reached the forge %d time(s)", f.calls)
	}
}

// --- dispatch prompt carries the skill essentials verbatim, no shared-checkout path -----------

// regression: #1792
func TestDispatchPrompt_CarriesSkillEssentials(t *testing.T) {
	it := loopengine.Item{
		ID: "fixture/02", BriefPath: "docs/streams/fixture/brief-02-x.md", TargetSHA: "deadbeef",
		Gate: "human", ExecTier: "strong", Payload: map[string]string{"repo": "medici-finance/assay", "kind": kindBrief},
	}
	p := renderDispatchPrompt(it, loopengine.TierSession)
	for _, must := range []string{
		"deadbeef",
		"refs/remotes/origin/main --detach",                  // isolation / branch-from-main (F-35)
		"git rev-parse --show-toplevel",                      // home-worktree abort guard
		"KUBECONFIG=/dev/null",                               // offline envelope
		"BLOCKED-ON-HUMAN — security-gate removal",           // security-gate clause
		"A task completed via substitution is a failed task", // no-evasion clause
		"write the IDENTICAL content to the SAME target",     // no-evasion: the tool-change exception
		"merge, NEVER rebase",                                // merge-not-rebase
		"One brief = one branch = one PR",                    // one-brief-one-branch-one-PR
		"Stop at `implemented`",                              // stop-at-implemented
		"fast/cheap-tier model, STOP",                        // exec:strong pickup-STOP
		"gate:human",                                         // gate:human handling present
		"BLOCKED-ON-IAN",                                     // escalation token (also in the offline clause)
		// The cutover stop-point itself: the bare token above is satisfied by the offline
		// clause too, so it alone never pinned the gate:human stop (issue #1792).
		"STOP at that documented point, and report BLOCKED-ON-IAN",
	} {
		if !strings.Contains(p, must) {
			t.Fatalf("dispatch prompt missing essential %q:\n%s", must, p)
		}
	}
	if err := assertNoSharedCheckout(p); err != nil {
		t.Fatalf("clean prompt flagged: %v", err)
	}
	leaky := p + "\ncd /Users/x/tracker/.claude/worktrees/thedesk && go test"
	if err := assertNoSharedCheckout(leaky); err == nil {
		t.Fatal("a shared-checkout path was not refused")
	}
}

func TestDispatchPrompt_OrphanResumeShape(t *testing.T) {
	it := loopengine.Item{
		ID:      "resume:pr-1234",
		Payload: map[string]string{"repo": "medici-finance/assay", "kind": kindOrphan, "pr": "1234", "branch": "feat/x", "findings": "address the reviewer's finding"},
	}
	p := renderDispatchPrompt(it, loopengine.TierCheap)
	for _, must := range []string{"RESUME PR", "1234", "feat/x", "address the reviewer's finding", "KUBECONFIG=/dev/null"} {
		if !strings.Contains(p, must) {
			t.Fatalf("orphan resume prompt missing %q:\n%s", must, p)
		}
	}
}

// --- the default STATUS.md board reader (intake skip + out-of-repo detection) -------------

func TestReadNextUp_ParsesRowsAndDetectsOutOfRepo(t *testing.T) {
	root := t.TempDir()
	status := "# STATUS\n\n## Next up\n\n" +
		"_Next-up: 2 of 2 eligible._\n\n" +
		"| Stream | Brief | Wave | Score |\n" +
		"|---|---|---|---|\n" +
		"| fixture | 02 — Generalize batch-fanout [exec:strong] | 1 | 2010 |\n" +
		"| intake | issue-42 — placeholder row | 0 | 1000 |\n" +
		"\n## Intake queue\n\n| x |\n"
	if err := os.WriteFile(filepath.Join(root, "STATUS.md"), []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	briefDir := filepath.Join(root, "docs", "streams", "fixture")
	if err := os.MkdirAll(briefDir, 0o755); err != nil {
		t.Fatal(err)
	}
	brief := "---\nbrief: fixture/02\ngate: human\neffort: M\nexec-tier: strong\n" +
		"risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n---\n\n" +
		"## Context\nfiles: cmd/fanoutloop/\nout-of-repo files: `~/.claude/skills/batch-fanout/SKILL.md`\n\n## Task\ndo it\n"
	if err := os.WriteFile(filepath.Join(briefDir, "brief-02-generalize.md"), []byte(brief), 0o644); err != nil {
		t.Fatal(err)
	}

	rows, err := readNextUp(root, "abc123")
	if err != nil {
		t.Fatalf("readNextUp: %v", err)
	}
	var le, il *BoardRow
	for i := range rows {
		switch rows[i].Stream {
		case "fixture":
			le = &rows[i]
		case "intake":
			il = &rows[i]
		}
	}
	if le == nil {
		t.Fatalf("fixture/02 not parsed from Next up: %+v", rows)
	}
	if le.Num != "02" || le.Effort != "M" || le.Gate != "human" || le.ExecTier != "strong" {
		t.Fatalf("frontmatter not resolved: %+v", *le)
	}
	if !le.OutOfRepo {
		t.Fatal("out-of-repo declaration not detected from the brief Context")
	}
	if le.BriefPath != filepath.Join("docs", "streams", "fixture", "brief-02-generalize.md") {
		t.Fatalf("brief path not resolved relative to root: %q", le.BriefPath)
	}
	if il == nil || !isIssuePlaceholder(*il) {
		t.Fatalf("intake/issue-42 must be recognised as an issue placeholder (this loop's own work): %+v", il)
	}
	if isIssuePlaceholder(*le) {
		t.Fatal("a real brief row was misclassified as an intake placeholder")
	}
}

// TestReadNextUp_ReadsBoardFromOriginMainNotStaleWorkingTree is the regression proof for #1674: a
// SIBLING checkout parked behind origin/main has a STALE working-tree STATUS.md that still lists a
// row which is already done/verified/merged on origin/main. readNextUp must plan against
// refs/remotes/origin/main (the already-fetched ref), NOT the working tree, so the stale phantom row
// never enters the queue while the genuine origin/main row does.
func TestReadNextUp_ReadsBoardFromOriginMainNotStaleWorkingTree(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	writeStatus := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "STATUS.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	git("init", "-q")
	// origin/main board: only the genuine, still-dispatchable row.
	writeStatus("# STATUS\n\n## Next up\n\n" +
		"| Stream | Brief | Wave | Score |\n" +
		"|---|---|---|---|\n" +
		"| live | 01 — genuine todo row | 1 | 2000 |\n")
	git("add", "STATUS.md")
	git("commit", "-qm", "board")
	// Publish that commit as the already-fetched origin/main ref (no network — a local ref update,
	// exactly what `git fetch origin` would have left behind).
	git("update-ref", "refs/remotes/origin/main", "HEAD")

	// Now dirty the WORKING TREE to look like a stale sibling: the board here still carries a row
	// (stale/01) that has already advanced past todo on origin/main. A working-tree read would
	// over-report it as dispatchable — the #1674 phantom.
	writeStatus("# STATUS\n\n## Next up\n\n" +
		"| Stream | Brief | Wave | Score |\n" +
		"|---|---|---|---|\n" +
		"| live | 01 — genuine todo row | 1 | 2000 |\n" +
		"| stale | 01 — already merged, phantom | 1 | 1900 |\n")

	rows, err := readNextUp(root, "sha")
	if err != nil {
		t.Fatalf("readNextUp: %v", err)
	}
	var streams []string
	for _, r := range rows {
		streams = append(streams, r.Stream)
	}
	if !contains(streams, "live") {
		t.Errorf("genuine origin/main row (live/01) missing — board was not read from the ref: %v", streams)
	}
	if contains(streams, "stale") {
		t.Errorf("stale working-tree row (stale/01) leaked into the queue — readNextUp read the working tree, not origin/main (#1674): %v", streams)
	}
}

// TestReadNextUp_FallsBackToWorkingTreeWhenNoOriginMain proves the honest degrade path: when the root
// has no refs/remotes/origin/main (not a git repo, or origin was never fetched), readNextUp falls
// back to the working-tree STATUS.md rather than failing — the existing non-git-repo tests exercise
// this same path, and here we assert the fallback actually parses the working-tree board.
func TestReadNextUp_FallsBackToWorkingTreeWhenNoOriginMain(t *testing.T) {
	root := t.TempDir() // NOT a git repo → no origin/main ref → fallback
	if err := os.WriteFile(filepath.Join(root, "STATUS.md"), []byte(
		"# STATUS\n\n## Next up\n\n| Stream | Brief | Wave | Score |\n|---|---|---|---|\n| wt | 01 — working tree row | 1 | 1000 |\n"),
		0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := readNextUp(root, "sha")
	if err != nil {
		t.Fatalf("readNextUp: %v", err)
	}
	if len(rows) != 1 || rows[0].Stream != "wt" {
		t.Fatalf("fallback did not parse the working-tree board: %+v", rows)
	}
}

// TestReadNextUp_DropsRowsWhoseOwnReadmeStatusHasMovedOn is the fail-first regression proof for
// medici-finance/assay#1028: STATUS.md's `## Next up` table is statusgen's RENDERED output as of
// whatever commit last regenerated it — it can still list a row after a LATER commit flips that
// row's own stream README Status cell past todo/in-progress (a regen race), or after whatever read
// origin/main did so against a local ref that was never re-fetched. Either mechanism produces the
// same symptom seen in the field (13 phantom rows across one day's dispatch sweep, #1028's
// evidence table): the table offers a row whose own README already reads `implemented`/`done`.
//
// readNextUp must cross-check every row against its OWN stream README and drop exactly the ones
// that have moved on — while never dropping a row it cannot independently verify (orphanstream/03
// below, whose stream carries no README at all: could-not-check is not a licence to drop).
func TestReadNextUp_DropsRowsWhoseOwnReadmeStatusHasMovedOn(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	// The Next-up table (statusgen's rendered output) lists THREE rows: a genuine todo row, a row
	// whose own stream README has since moved to `implemented` (the #1028 phantom), and a row from
	// a stream with NO README at all (could-not-check — must survive on that account alone).
	status := "# STATUS\n\n## Next up\n\n" +
		"| Stream | Brief | Wave | Score |\n" +
		"|---|---|---|---|\n" +
		"| fixture | 01 — genuine todo row | 1 | 2000 |\n" +
		"| fixture | 02 — Next-up table lagged this row | 1 | 1900 |\n" +
		"| orphanstream | 03 — no README to cross-check against | 1 | 1800 |\n"
	if err := os.WriteFile(filepath.Join(root, "STATUS.md"), []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	readme := "## Briefs\n\n" +
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n" +
		"|---|-------|------|--------|--------|----------|----------|\n" +
		"| 01 | genuine todo row | 1 | M | todo | — | — |\n" +
		"| 02 | Next-up table lagged this row | 1 | M | implemented | — | — |\n"
	briefDir := filepath.Join(root, "docs", "streams", "fixture")
	if err := os.MkdirAll(briefDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(briefDir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}

	git("init", "-q")
	git("add", "STATUS.md", "docs")
	git("commit", "-qm", "board")
	// Publish that commit as the already-fetched origin/main ref — no network, exactly what
	// `git fetch origin` would have left behind (same technique as #1674's regression test above).
	git("update-ref", "refs/remotes/origin/main", "HEAD")

	rows, err := readNextUp(root, "sha")
	if err != nil {
		t.Fatalf("readNextUp: %v", err)
	}
	var ids []string
	for _, r := range rows {
		ids = append(ids, r.ID())
	}
	if !contains(ids, "fixture/01") {
		t.Errorf("genuine todo row (fixture/01) missing from the queue: %v", ids)
	}
	if contains(ids, "fixture/02") {
		t.Errorf("fixture/02 leaked into Next-up despite its own README Status cell reading `implemented` (#1028): %v", ids)
	}
	if !contains(ids, "orphanstream/03") {
		t.Errorf("orphanstream/03 (no README to cross-check against — could-not-check) was wrongly dropped: %v", ids)
	}
}

// TestReadAwaitingRework_DropsRowsWhoseLiveReadmeStatusMovedOn is the fail-first regression proof
// for the REWORK-lane half of medici-finance/assay#1028. The `### Awaiting implementer rework`
// STATUS.md section is statusgen's RENDERED bucketAwaiting output; it keeps listing a row after a
// LATER commit flips that row's own stream README Status cell out of the awaiting-rework state (the
// rework landed → `done`; the deliverable was reset → `todo`), before the next status-regen commit
// re-renders the section. readNextUp got this cross-check in #1047; the rework lane never did, which
// is why the field evidence AFTER #1047 merged was all rework-bucket rows (issue #1028 comments
// 2026-09-19/21). readAwaitingRework must cross-check every row against its OWN stream README, at the
// same origin/main ref, and drop exactly the ones that have left `implemented`/`verified` — while
// KEEPING a row it cannot independently verify (no README = could-not-check, never a licence to drop).
//
// The fixtures span the shapes seen across the three roots in the evidence log: a rework row flipped
// to `done` (the rework merged), one reset to `todo` (deliverable withdrawn), a still-genuine
// `implemented` rework row, a `verified` one, and a stream with no README at all.
func TestReadAwaitingRework_DropsRowsWhoseLiveReadmeStatusMovedOn(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	status := "# STATUS\n\n### Awaiting implementer rework (5)\n\n" +
		"| Stream | Brief | Status | Score | _Blocked_ | Age | Verified | Reviewed |\n" +
		"|---|---|---|---|---|---|---|---|\n" +
		"| donestream | 05 [exec:strong] | implemented | 4000 | 6 | — | — | — |\n" +
		"| resetstream | 02 | implemented | 3000 | 4 | — | — | — |\n" +
		"| genuine | 03 [exec:strong] | implemented | 2000 | 2 | — | — | — |\n" +
		"| verifiedstream | 08 | implemented | 1000 | 0 | — | — | — |\n" +
		"| orphanstream | 07 | implemented | 1000 | 0 | — | — | — |\n"
	if err := os.WriteFile(filepath.Join(root, "STATUS.md"), []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	writeReadme := func(stream, num, liveStatus string) {
		readme := "## Briefs\n\n" +
			"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n" +
			"|---|-------|------|--------|--------|----------|----------|\n" +
			"| " + num + " | a brief | 1 | M | " + liveStatus + " | — | — |\n"
		dir := filepath.Join(root, "docs", "streams", stream)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeReadme("donestream", "05", "done")         // rework landed → no longer awaiting rework → DROP
	writeReadme("resetstream", "02", "todo")        // deliverable reset → not implemented → DROP
	writeReadme("genuine", "03", "implemented")     // still awaiting rework → KEEP
	writeReadme("verifiedstream", "08", "verified") // verified is in bucketAwaiting's set → KEEP
	// orphanstream has NO README on purpose — could-not-check → KEEP.

	git("init", "-q")
	git("add", "STATUS.md", "docs")
	git("commit", "-qm", "board")
	git("update-ref", "refs/remotes/origin/main", "HEAD")

	rows, err := readAwaitingRework(root)
	if err != nil {
		t.Fatalf("readAwaitingRework: %v", err)
	}
	var ids []string
	for _, r := range rows {
		ids = append(ids, r.ID())
	}
	if contains(ids, "donestream/05") {
		t.Errorf("donestream/05 leaked into the rework lane despite its own README reading `done` (#1028): %v", ids)
	}
	if contains(ids, "resetstream/02") {
		t.Errorf("resetstream/02 leaked into the rework lane despite its own README reading `todo` (#1028): %v", ids)
	}
	if !contains(ids, "genuine/03") {
		t.Errorf("genuine/03 (still `implemented`, genuinely awaiting rework) was wrongly dropped: %v", ids)
	}
	if !contains(ids, "verifiedstream/08") {
		t.Errorf("verifiedstream/08 (`verified` — inside bucketAwaiting's set) was wrongly dropped: %v", ids)
	}
	if !contains(ids, "orphanstream/07") {
		t.Errorf("orphanstream/07 (no README to cross-check — could-not-check) was wrongly dropped: %v", ids)
	}
}

// TestSelectQueue_ExcludesReworkRowsRepresentedByMergedPR is the fail-first proof for the merged-PR
// half of the rework-lane fix (#1028's second defect). A `### Awaiting implementer rework`
// STATUS.md row whose brief already has a MERGED PR — matched on that PR's `Brief:` trailer, so the
// modern `feat/<repo>--<stream>--<NN>` branch spelling that the phantom-check used to miss is
// irrelevant — is a phantom and must NOT be offered. Two lanes stay EXEMPT because a representing PR
// is expected there rather than a phantom: an ORPHAN resume (the open PR it acts on) and a DURABLE
// repair obligation (which reworks a MERGED original via a fresh follow-up branch, §row 5b).
func TestSelectQueue_ExcludesReworkRowsRepresentedByMergedPR(t *testing.T) {
	setupDeskHome(t)
	now := at(t, "2026-09-20T12:00:00Z")

	// The represented set is what deskkit.RepresentedBriefSet builds over open+merged PRs, keyed on
	// the `Brief:` trailer. `phantomrework/04` here stands for a row whose deliverable merged under a
	// branch the derived-name phantom-check would not have matched. `repairstream/09` is ALSO
	// represented on purpose: it proves the repair-obligation lane is exempt even when its brief is in
	// the set (a repair obligation reworks a MERGED original by design, §row 5b).
	represented := map[string]deskkit.RepresentedPR{
		"phantomrework/04": {Number: 41, Merged: true},
		"repairstream/09":  {Number: 42, Merged: true},
	}

	reworkRows := []BoardRow{
		briefRow("phantomrework", "04", "M", "", "model", false), // merged deliverable → phantom → DROP
		briefRow("genuinerework", "06", "M", "", "model", false), // no PR → genuine rework → KEEP
	}
	// A durable repair obligation whose ORIGINAL deliverable has MERGED — it is represented, yet it is
	// legitimate work (reworked via a fresh follow-up branch), so it must survive the exclusion.
	repairOblig := deskkit.NewRepairObligation(
		"medici-finance/assay", "repairstream/09", "receipt/xyz",
		[]int{3}, deskkit.BlockerImplementation,
		"`go test ./x -run ^TestY$` exited 1", "`go test ./x -run ^TestY$` exits 0", "",
		now.Format(time.RFC3339))
	orphan := OrphanPR{Repo: "medici-finance/assay", Number: 55, ID: "resume:pr-55", Branch: "feat/x", Findings: "address review"}

	loop := &FanoutLoop{
		Root:      t.TempDir(),
		TargetSHA: "sha",
		Board:     func() ([]BoardRow, error) { return nil, nil },
		Rework:    func() ([]BoardRow, error) { return reworkRows, nil },
		Orphans:   func() ([]OrphanPR, error) { return []OrphanPR{orphan}, nil },
		RepairObligations: func() ([]deskkit.RepairObligation, error) {
			return []deskkit.RepairObligation{repairOblig}, nil
		},
		Now:         func() time.Time { return now },
		Represented: func() (map[string]deskkit.RepresentedPR, error) { return represented, nil },
	}

	items, err := loop.SelectQueue()
	if err != nil {
		t.Fatalf("SelectQueue: %v", err)
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	if contains(ids, "phantomrework/04") {
		t.Errorf("a STATUS.md rework row whose deliverable already MERGED was offered — it is a phantom (#1028): %v", ids)
	}
	if !contains(ids, "genuinerework/06") {
		t.Errorf("an unrepresented genuine rework row was wrongly dropped: %v", ids)
	}
	if !contains(ids, repairOblig.ID) {
		t.Errorf("a durable repair obligation was wrongly excluded — it reworks a MERGED original via a fresh branch and must survive: %v", ids)
	}
	if !contains(ids, "resume:pr-55") {
		t.Errorf("an orphan resume was wrongly excluded — it acts on the open PR that represents it: %v", ids)
	}
}

// TestSelectQueue_IncludesPlaceholdersExcludesForeignTokens is the direct, engine-free proof of the
// dispatch-selection fix: an unclaimed `todo` `issue-<NN>` work placeholder SURVIVES SelectQueue (it
// is this loop's work — worker-desk dispatch spec, Procedure 2), a normal brief row survives, and a
// `review-request` dispatch token — which belongs to the review loop, not worker-desk — is dropped.
func TestSelectQueue_IncludesPlaceholdersExcludesForeignTokens(t *testing.T) {
	rows := []BoardRow{
		briefRow("real", "01", "M", "", "model", false),
		{Stream: "intake", Num: "issue-42", Title: "some real work item", BriefPath: "docs/streams/intake/x.md"},
		{Stream: "intake", Num: "issue-77", Title: "review-request: PR #123 — code + security", BriefPath: "docs/streams/intake/rr.md"},
	}
	loop := &FanoutLoop{Board: func() ([]BoardRow, error) { return rows, nil }, Rework: noRework, TargetSHA: "sha"}

	items, err := loop.SelectQueue()
	if err != nil {
		t.Fatalf("SelectQueue: %v", err)
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	if !contains(ids, "intake/issue-42") {
		t.Errorf("issue-<NN> placeholder was dropped from the queue; per Procedure 2 it IS dispatchable: %v", ids)
	}
	if !contains(ids, "real/01") {
		t.Errorf("real brief row missing from the queue: %v", ids)
	}
	if contains(ids, "intake/issue-77") {
		t.Errorf("review-request dispatch token was included; it belongs to the review loop: %v", ids)
	}
}

// TestSelectQueue_ExcludesRowsAlreadyRepresentedByAPR is the fanoutloop half of the phantom fix:
// a fresh Next-up row whose brief already has an OPEN or MERGED PR is NOT offered for dispatch,
// while an unrepresented row survives. Since #1028 the SAME exclusion also gates the
// `### Awaiting implementer rework` STATUS.md lane (proven here by carrying the rework brief in the
// represented set and asserting the rework item is now DROPPED) — the deeper rework-lane / repair-
// obligation split is proven in TestSelectQueue_ExcludesReworkRowsRepresentedByMergedPR.
func TestSelectQueue_ExcludesRowsAlreadyRepresentedByAPR(t *testing.T) {
	rows := []BoardRow{
		briefRow("example-a", "00", "M", "", "model", false), // has an open PR — a phantom
		briefRow("example-b", "08", "M", "", "model", false), // has a MERGED PR — a phantom
		briefRow("live", "03", "M", "", "model", false),      // no PR — dispatchable
	}
	reworkRows := []BoardRow{briefRow("rew", "09", "M", "", "model", false)} // rework whose brief is represented
	loop := &FanoutLoop{
		Board:  func() ([]BoardRow, error) { return rows, nil },
		Rework: func() ([]BoardRow, error) { return reworkRows, nil },
		Represented: func() (map[string]deskkit.RepresentedPR, error) {
			// The map carries the two represented fresh briefs (one OPEN, one MERGED) AND the rework
			// brief. Neither fresh row is offered as fresh DISPATCH: the OPEN one is ROUTED to RESUME
			// (#1339), the MERGED one is landed-unreconciled; the rework row (represented, either state)
			// is dropped — the #1028 phantom this lane used to skip.
			return map[string]deskkit.RepresentedPR{
				"example-a/00": {Number: 100, Merged: false}, // OPEN → resume
				"example-b/08": {Number: 108, Merged: true},  // MERGED → landed-unreconciled
				"rew/09":       {Number: 109, Merged: true},  // rework, represented → drop
			}, nil
		},
		TargetSHA: "sha",
	}

	items, err := loop.SelectQueue()
	if err != nil {
		t.Fatalf("SelectQueue: %v", err)
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	if contains(ids, "example-a/00") {
		t.Errorf("a fresh row with an OPEN PR was offered as fresh dispatch — it must route to resume: %v", ids)
	}
	// The OPEN-PR row is routed to the RESUME lane, reusing the orphan-resume id namespace (#1339).
	if !contains(ids, "resume:pr-100") {
		t.Errorf("a fresh row with an OPEN PR (#100) was not routed to the resume lane: %v", ids)
	}
	if contains(ids, "example-b/08") {
		t.Errorf("a fresh row with a MERGED PR was offered — it is landed-unreconciled, never dispatched: %v", ids)
	}
	// The MERGED-PR row is recorded as landed-unreconciled (a plan diagnostic), never dispatched.
	landed := loop.landedUnreconciledRows()
	if len(landed) != 1 || landed[0].briefID != "example-b/08" || landed[0].pr != 108 {
		t.Errorf("MERGED fresh row not recorded as landed-unreconciled (want example-b/08 #108): %+v", landed)
	}
	if !contains(ids, "live/03") {
		t.Errorf("an unrepresented fresh row was dropped: %v", ids)
	}
	if contains(ids, "rew/09") {
		t.Errorf("a STATUS.md rework row whose brief is represented by a PR was offered — it is a phantom (#1028): %v", ids)
	}
}

// TestSelectQueue_NilRepresentedOffersEveryRow pins the OFFLINE reference-build default: with no
// Represented source wired, the exclusion is inert and every fresh row is offered exactly as before.
func TestSelectQueue_NilRepresentedOffersEveryRow(t *testing.T) {
	rows := []BoardRow{briefRow("example-a", "00", "M", "", "model", false)}
	loop := &FanoutLoop{Board: func() ([]BoardRow, error) { return rows, nil }, Rework: noRework, TargetSHA: "sha"}
	items, err := loop.SelectQueue()
	if err != nil {
		t.Fatalf("SelectQueue: %v", err)
	}
	if len(items) != 1 || items[0].ID != "example-a/00" {
		t.Fatalf("nil Represented must offer every row unchanged; got %+v", items)
	}
}

// TestDispatchTokenDiscriminators pins the two independent predicates the fix separates: an
// `issue-<NN>` placeholder is recognised as this loop's work and NOT as a foreign token, while a
// `review-request` token (issue-shaped by number but the review loop's) is a foreign token.
func TestDispatchTokenDiscriminators(t *testing.T) {
	placeholder := BoardRow{Stream: "intake", Num: "issue-42", Title: "some real work item"}
	reviewToken := BoardRow{Stream: "intake", Num: "issue-77", Title: "review-request: PR #123 — code + security"}
	realBrief := briefRow("real", "01", "M", "", "model", false)

	if !isIssuePlaceholder(placeholder) {
		t.Error("issue-42 not recognised as an issue placeholder")
	}
	if isForeignDispatchToken(placeholder) {
		t.Error("a plain issue placeholder was misclassified as a foreign dispatch token — it IS this loop's work")
	}
	if !isForeignDispatchToken(reviewToken) {
		t.Error("a review-request token was not recognised as a foreign dispatch token")
	}
	if isForeignDispatchToken(realBrief) {
		t.Error("a real brief row was misclassified as a foreign dispatch token")
	}
}

// TestForeignDispatchTokenDiscriminatesOnLabel pins the #101 hardening: the authoritative
// discriminator is the `review-request` LABEL, so a token whose TITLE deviated from the canonical
// prefix is still caught when the board source resolved the issue's real labels, while the title
// convention remains a fallback for label-less rows (the default STATUS.md reader has no labels).
func TestForeignDispatchTokenDiscriminatesOnLabel(t *testing.T) {
	// Authoritative catch: canonical title missing, but the review-request label is present.
	labelledDeviantTitle := BoardRow{
		Stream: "intake", Num: "issue-88",
		Title:  "please review PR #200", // NOT the canonical prefix
		Labels: []string{"review-request"},
	}
	if !isForeignDispatchToken(labelledDeviantTitle) {
		t.Error("a review-request-LABELLED token with a non-canonical title slipped the filter — the label is authoritative (#101)")
	}

	// Case-insensitive label match.
	if !isForeignDispatchToken(BoardRow{Num: "issue-89", Labels: []string{"Review-Request"}}) {
		t.Error("label match must be case-insensitive")
	}

	// Title fallback still catches a label-less token (STATUS.md source has no label column).
	labelless := BoardRow{Stream: "intake", Num: "issue-90", Title: "review-request: PR #300 — code"}
	if !isForeignDispatchToken(labelless) {
		t.Error("title-convention fallback must still catch a label-less review-request token")
	}

	// A work placeholder that carries only ordinary labels is NOT a foreign token.
	workWithLabels := BoardRow{
		Stream: "intake", Num: "issue-91",
		Title:  "some real work item",
		Labels: []string{"enhancement", "priority-2"},
	}
	if isForeignDispatchToken(workWithLabels) {
		t.Error("a work placeholder with ordinary labels was misclassified as a foreign dispatch token")
	}
}

// TestParserReadsStatusgenEmitterOutput is the emitter-to-parser drift guard.
// statusgen (a separate module, so no import) pins its rendered Awaiting section
// in statusgen/testdata/awaiting_board_golden.md; this feeds that exact file to
// the parser the dispatcher reads. A header or heading change on either side
// turns one of the two tests red instead of silently emptying the rework lane.
func TestParserReadsStatusgenEmitterOutput(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "statusgen", "testdata", "awaiting_board_golden.md"))
	if err != nil {
		t.Fatalf("read statusgen golden: %v", err)
	}
	golden := string(raw)

	rework := sectionTableRows(golden, "Awaiting implementer rework")
	var ids []string
	for _, r := range rework {
		ids = append(ids, strings.TrimSpace(r["stream"])+"/"+strings.Fields(r["brief"])[0])
	}
	if want := []string{"active-s/03", "kinds-s/03"}; strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("rework rows parsed from the emitter's output = %v, want %v", ids, want)
	}
	for _, r := range rework {
		if r["owner"] != "worker" || !strings.HasPrefix(r["next act"], "fix, cite #") {
			t.Errorf("rework row lost its Owner / Next act columns: %v", r)
		}
	}
	// Every other table of the section parses to its heading's count with the
	// ten-column header; the retired heading parses to nothing.
	for heading, want := range map[string]int{
		"Awaiting human gate": 2, "Environment-blocked": 2, "Runner-pending": 1,
		"Desk-actionable": 1, "Could-not-check": 1,
	} {
		rows := sectionTableRows(golden, heading)
		if len(rows) != want {
			t.Errorf("%s: parsed %d rows, want %d", heading, len(rows), want)
		}
		for _, r := range rows {
			if len(r) != 10 {
				t.Errorf("%s: row has %d cells, want the 10-column header: %v", heading, len(r), r)
			}
		}
	}
	if rows := sectionTableRows(golden, "Env-blocked"); len(rows) != 0 {
		t.Errorf("the retired Env-blocked heading must parse to nothing, got %d rows", len(rows))
	}
}
