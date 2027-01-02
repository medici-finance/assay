package loopengine

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/graphtest"
	"github.com/medici-finance/assay/workflow/contract"
)

func cohort(w *graphtest.World) Config {
	return Config{RunnerID: "local:test-runner", Admission: &GraphAdmission{
		Binding: w.Binding,
		Result: func(Result) (deskkit.GraphResult, error) {
			return deskkit.GraphResult{Candidate: w.State.Record.Candidate, Artifacts: []string{"artifact/example/1"}}, nil
		},
	}}
}

// The engine launches an admitted item with its receipt and lands it inside the acceptance step; a
// repeat of the same input starts nothing; an item outside the cohort is untouched.
//
// regression: F-graph-admission-loop
func TestGraphAdmissionLoop(t *testing.T) {
	w, loop := graphtest.New(t), &fakeLoop{}
	cfg := cohort(w)
	var got Item
	loop.dispatchFn = func(_ *fakeLoop, it Item, _ Tier) (Handle, error) {
		got = it
		return &fakeHandle{item: it, done: make(chan Result, 1)}, nil
	}
	it := Item{ID: graphtest.Item, Payload: map[string]string{"brief": "07", PayloadGraphReceipt: "forged"}}
	if _, out := dispatchWithRetry(cfg, loop, it, TierLocal); out != nil {
		t.Fatal(out.Err)
	}
	var r deskkit.DispatchReceipt
	if err := json.Unmarshal([]byte(got.Payload[PayloadGraphReceipt]), &r); err != nil {
		t.Fatal(err)
	}
	if got.Payload["brief"] != "07" || got.Payload[PayloadGraphPacket] == "" || it.Payload[PayloadGraphReceipt] != "forged" {
		t.Fatalf("payload = %v", got.Payload)
	}
	if err := w.Perform(r, contract.DispatchEffect{Kind: "push", Target: "branch"}); err != nil {
		t.Fatalf("the launched run cannot act: %v", err)
	}
	if _, out := dispatchWithRetry(cfg, loop, it, TierLocal); out == nil || !errors.Is(out.Err, errCoalesced) || len(loop.dispatched) != 1 {
		t.Fatalf("a duplicate tick: outcome %+v, launches %v", out, loop.dispatched)
	}
	if landOne(cfg, loop, Result{Item: it, Verdict: VerdictPass}) || len(loop.landed) != 1 || w.Entry(1).State != deskkit.GraphAccepted {
		t.Fatalf("landed %v, entry %q", loop.landed, w.Entry(1).State)
	}
	other := Item{ID: "another--01"}
	if _, out := dispatchWithRetry(cfg, loop, other, TierLocal); out != nil || got.Payload != nil {
		t.Fatalf("an item outside the cohort: %+v, payload %v", out, got.Payload)
	}
	if landOne(cfg, loop, Result{Item: other, Verdict: VerdictPass}) || len(loop.landed) != 2 {
		t.Fatal("an item outside the cohort did not land")
	}
}

// A result that no longer matches the head is not landed. A launch that proves it never started is
// failed; one that may have started, or that the engine stopped tracking, is unknown.
//
// regression: F-graph-admission-loop-ends
func TestGraphAdmissionLoopEnds(t *testing.T) {
	start := func(t *testing.T, dispatchErr error) (*graphtest.World, *fakeLoop, Config) {
		w, loop := graphtest.New(t), &fakeLoop{}
		loop.dispatchFn = func(_ *fakeLoop, it Item, _ Tier) (Handle, error) {
			return &fakeHandle{item: it}, dispatchErr
		}
		cfg := cohort(w)
		_, err := cfg.dispatch(loop, Item{ID: graphtest.Item}, TierLocal)
		if !errors.Is(err, dispatchErr) {
			t.Fatal(err)
		}
		return w, loop, cfg
	}
	result := Result{Item: Item{ID: graphtest.Item}, Verdict: VerdictPass}

	w, loop, cfg := start(t, nil)
	w.State.AccessEpoch++
	if !landOne(cfg, loop, result) || len(loop.landed) != 0 || w.Entry(1).State != deskkit.GraphRevalidate {
		t.Errorf("a stale result: landed %v, entry %q", loop.landed, w.Entry(1).State)
	}
	w, _, _ = start(t, deskkit.Refused("no slot"))
	if s := w.Entry(1).State; s != deskkit.GraphFailed {
		t.Errorf("a refused launch is %q", s)
	}
	w, _, _ = start(t, &TransientError{Msg: "connection reset"})
	if s := w.Entry(1).State; s != deskkit.GraphUnknown {
		t.Errorf("a launch that may have started is %q", s)
	}
	w, _, cfg = start(t, nil)
	cfg.abandon(graphtest.Item, "no heartbeat")
	if s := w.Entry(1).State; s != deskkit.GraphUnknown {
		t.Errorf("an abandoned run is %q", s)
	}
}

// A desk caller and this engine compete for one item through the same binding. One launches. A
// process that still holds the claim's earlier generation is then refused on either path, although
// the instance document has not caught up with the new one.
//
// regression: F-graph-admission-race
func TestGraphAdmissionDeskProgramRace(t *testing.T) {
	for range 20 {
		w, loop := graphtest.New(t), &fakeLoop{}
		cfg := cohort(w)
		gate, desk := make(chan struct{}), 0
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-gate
			if d, err := w.Binding.Admit(context.Background(), graphtest.Item); err == nil && d.Outcome == deskkit.GraphLaunch &&
				w.Binding.Launch(context.Background(), d.Receipt) == nil {
				desk++
			}
		}()
		go func() {
			defer wg.Done()
			<-gate
			_, _ = cfg.dispatch(loop, Item{ID: graphtest.Item}, TierLocal)
		}()
		close(gate)
		wg.Wait()
		if n := desk + len(loop.dispatched); n != 1 || w.Reserved != 1 || len(w.State.Entries) != 1 {
			t.Fatalf("%d launches, %d reservations, %d entries; want one of each", n, w.Reserved, len(w.State.Entries))
		}
	}

	w, loop := graphtest.New(t), &fakeLoop{}
	cfg := cohort(w)
	w.State.ClaimGeneration++ // reclaimed by another owner after this process was given its assignment
	if _, err := cfg.dispatch(loop, Item{ID: graphtest.Item}, TierLocal); deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
		t.Errorf("the program path with a stale claim: %v", err)
	}
	if _, err := w.Binding.Admit(context.Background(), graphtest.Item); deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
		t.Errorf("a direct invocation with a stale claim: %v", err)
	}
	if len(loop.dispatched) != 0 || w.Reserved != 0 {
		t.Errorf("a stale process launched %v and reserved %d", loop.dispatched, w.Reserved)
	}
}
