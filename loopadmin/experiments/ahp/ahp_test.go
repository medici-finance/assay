package ahp

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

type wantObs struct {
	Seq         uint64            `json:"seq"`
	Pending     []string          `json:"pending"`
	InputNeeded []string          `json:"inputNeeded"`
	Complete    bool              `json:"complete"`
	Gaps        []Gap             `json:"gaps"`
	Dups        int               `json:"dups"`
	Calls       map[string]string `json:"calls"`
}

type wantTerm struct {
	Name          string `json:"name"`
	DisconnectSeq uint64 `json:"disconnectSeq"`
	Cursor        uint64 `json:"cursor"`
	Resyncs       int    `json:"resyncs"`
	Bytes         int    `json:"bytes"`
}

type expected struct {
	PendingCall string             `json:"pendingCall"`
	Scenarios   map[string]wantObs `json:"scenarios"`
	Telemetry   struct {
		DropIndex          int `json:"dropIndex"`
		DeliveredAll       int `json:"deliveredAll"`
		DeliveredAfterDrop int `json:"deliveredAfterDrop"`
	} `json:"telemetry"`
	Terminal struct {
		RingBytes   int        `json:"ringBytes"`
		TotalBytes  uint64     `json:"totalBytes"`
		WindowStart uint64     `json:"windowStart"`
		Recoveries  []wantTerm `json:"recoveries"`
	} `json:"terminal"`
}

func load(t *testing.T) (*Fixture, expected) {
	t.Helper()
	f, err := LoadFixture("testdata/session.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("testdata/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var e expected
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatal(err)
	}
	return f, e
}

func check(t *testing.T, name string, v *Viewer, w wantObs) {
	t.Helper()
	o := v.Observe()
	gaps := o.Gaps
	if gaps == nil {
		gaps = []Gap{}
	}
	if o.Seq != w.Seq || o.Complete != w.Complete || v.Dups != w.Dups ||
		!reflect.DeepEqual(o.Pending, w.Pending) || !reflect.DeepEqual(o.InputNeeded, w.InputNeeded) ||
		!reflect.DeepEqual(gaps, w.Gaps) || !reflect.DeepEqual(v.State.Calls, w.Calls) {
		t.Errorf("%s: got seq=%d complete=%v dups=%d pending=%v input=%v gaps=%v calls=%v\nwant %+v",
			name, o.Seq, o.Complete, v.Dups, o.Pending, o.InputNeeded, gaps, v.State.Calls, w)
	}
}

// regression: F-ahp-viewer-recovery
func TestViewerRecovery(t *testing.T) {
	f, e := load(t)
	head := uint64(len(f.Actions))

	// The expected pending call id must resolve against the ORIGINAL
	// fixture: a call that became pending and was never confirmed.
	readied, confirmed := map[string]bool{}, map[string]bool{}
	for _, a := range f.Actions {
		switch a.Type {
		case "chat/toolCallReady":
			readied[a.Call] = true
		case "chat/toolCallConfirmed":
			confirmed[a.Call] = true
		}
	}
	if !readied[e.PendingCall] || confirmed[e.PendingCall] {
		t.Fatalf("expected pending call %q does not resolve to an unconfirmed ready call in the fixture", e.PendingCall)
	}

	// live-from-start: attached before serverSeq 1, saw everything.
	h := NewHost(f, "inc-1", 8)
	live := NewViewer("viewer-a")
	if err := live.Attach(h); err != nil {
		t.Fatal(err)
	}
	h.Publish(head)
	if err := live.Poll(h); err != nil {
		t.Fatal(err)
	}
	check(t, "live-from-start", live, e.Scenarios["live-from-start"])

	// duplicate: the same action delivered twice is ignored.
	dup := NewViewer("viewer-a")
	h0 := NewHost(f, "inc-1", 8)
	_ = dup.Attach(h0)
	h0.Publish(head)
	_ = dup.Poll(h0)
	dup.Apply([]Action{f.Actions[8]})
	check(t, "duplicate", dup, e.Scenarios["duplicate"])

	// late-attach: a snapshot at serverSeq 5 is state, not history.
	h1 := NewHost(f, "inc-1", 8)
	h1.Publish(5)
	late := NewViewer("viewer-b")
	if err := late.Attach(h1); err != nil {
		t.Fatal(err)
	}
	h1.Publish(head)
	_ = late.Poll(h1)
	check(t, "late-attach", late, e.Scenarios["late-attach"])

	// replay-within-buffer: viewer A at 7, buffer 8, host advances to 12.
	h2 := NewHost(f, "inc-1", 8)
	a := NewViewer("viewer-a")
	_ = a.Attach(h2)
	h2.Publish(7)
	_ = a.Poll(h2)
	aDisconnect := a.Observe().Seq
	h2.Publish(head)
	if err := a.Recover(h2); err != nil {
		t.Fatal(err)
	}
	check(t, "replay-within-buffer", a, e.Scenarios["replay-within-buffer"])

	// replay-exhausted: viewer B at 3, buffer 3, host advances to 12: the
	// host sends a snapshot with no gap marker; the viewer must say so.
	h3 := NewHost(f, "inc-1", 3)
	b := NewViewer("viewer-b")
	_ = b.Attach(h3)
	h3.Publish(3)
	_ = b.Poll(h3)
	bDisconnect := b.Observe().Seq
	h3.Publish(head)
	if err := b.Recover(h3); err != nil {
		t.Fatal(err)
	}
	check(t, "replay-exhausted", b, e.Scenarios["replay-exhausted"])

	// Two viewers that lost connection at different offsets converge on
	// the same state and the same single pending call; only their history
	// claims differ.
	if !reflect.DeepEqual(a.State, b.State) {
		t.Errorf("viewers did not converge:\n a=%+v\n b=%+v", a.State, b.State)
	}
	if got := a.Observe().Pending; len(got) != 1 || got[0] != e.PendingCall {
		t.Errorf("pending = %v, want [%s]", got, e.PendingCall)
	}
	if b.Observe().Complete {
		t.Error("viewer recovered through a snapshot claims complete history")
	}

	// drop-telemetry: two viewers with complete action history; the transport
	// drops one telemetry batch on the way to the second. Telemetry has no
	// serverSeq and is not replayed, so the drop leaves no trace: the action
	// observation is unchanged, no gap appears, and neither viewer may claim
	// its telemetry is complete.
	batches := h.TelemetryUpTo()
	if len(batches) != e.Telemetry.DeliveredAll {
		t.Fatalf("setup: host published %d telemetry batches, want %d", len(batches), e.Telemetry.DeliveredAll)
	}
	full := NewViewer("viewer-a")
	h5 := NewHost(f, "inc-1", 8)
	dropped := NewViewer("viewer-a")
	_ = full.Attach(h5)
	_ = dropped.Attach(h5)
	h5.Publish(head)
	_ = full.Poll(h5)
	_ = dropped.Poll(h5)
	full.ReceiveTelemetry(batches)
	var delivered []Telemetry
	for i, tb := range batches {
		if i != e.Telemetry.DropIndex {
			delivered = append(delivered, tb)
		}
	}
	dropped.ReceiveTelemetry(delivered)
	of, od := full.Observe(), dropped.Observe()
	if of.Telemetry != e.Telemetry.DeliveredAll || od.Telemetry != e.Telemetry.DeliveredAfterDrop {
		t.Errorf("telemetry received: full=%d dropped=%d, want %d %d", of.Telemetry, od.Telemetry, e.Telemetry.DeliveredAll, e.Telemetry.DeliveredAfterDrop)
	}
	if !of.Complete || !od.Complete {
		t.Fatalf("setup: both viewers must have complete action history: %v %v", of.Complete, od.Complete)
	}
	if of.TelemetryComplete || od.TelemetryComplete {
		t.Error("a viewer claims complete telemetry; telemetry has no serverSeq and is never complete")
	}
	of.Telemetry, od.Telemetry = 0, 0
	if !reflect.DeepEqual(of, od) || !reflect.DeepEqual(full.State, dropped.State) {
		t.Errorf("a dropped telemetry batch changed the action observation:\n full=%+v\n drop=%+v", of, od)
	}

	// Baseline terminal arm on the same output: bytes and a cursor. Each
	// terminal viewer holds the cursor it had when it disconnected at the
	// same serverSeq as the AHP viewer it sits beside: the seq each AHP viewer
	// had actually seen when it lost its connection, not a literal.
	r := NewTermRing(e.Terminal.RingBytes)
	for _, act := range f.Actions {
		if act.Type == "terminal/data" {
			r.Write([]byte(act.Data))
		}
	}
	if r.Total() != e.Terminal.TotalBytes || r.base != e.Terminal.WindowStart {
		t.Errorf("terminal model total=%d base=%d, want %d %d", r.Total(), r.base, e.Terminal.TotalBytes, e.Terminal.WindowStart)
	}
	if a.Observe().Seq != head || e.Terminal.Recoveries[0].DisconnectSeq != aDisconnect || e.Terminal.Recoveries[1].DisconnectSeq != bDisconnect {
		t.Fatalf("setup: terminal recoveries A and B (seq %d, %d) must pair with the AHP disconnects at %d and %d",
			e.Terminal.Recoveries[0].DisconnectSeq, e.Terminal.Recoveries[1].DisconnectSeq, aDisconnect, bDisconnect)
	}
	t.Logf("recovery cost (JSON bytes / raw bytes):")
	t.Logf("  ahp replay   lastSeen=%d buf=8: kind=replay   bytes=%d complete=%v", aDisconnect, a.RecoveredBytes, a.Observe().Complete)
	t.Logf("  ahp snapshot lastSeen=%d buf=3: kind=snapshot bytes=%d complete=%v gaps=%v", bDisconnect, b.RecoveredBytes, b.Observe().Complete, b.Gaps)
	for _, w := range e.Terminal.Recoveries {
		tv := &TermViewer{Cursor: CursorAt(f, w.DisconnectSeq)}
		if tv.Cursor != w.Cursor {
			t.Errorf("terminal %s: cursor at seq %d = %d, want %d", w.Name, w.DisconnectSeq, tv.Cursor, w.Cursor)
		}
		tv.Recover(r)
		if tv.Resyncs != w.Resyncs || tv.RecoveredBytes != w.Bytes {
			t.Errorf("terminal %s from cursor %d: resyncs=%d bytes=%d, want %d %d", w.Name, w.Cursor, tv.Resyncs, tv.RecoveredBytes, w.Resyncs, w.Bytes)
		}
		if strings.Contains(string(tv.Screen), e.PendingCall) {
			t.Error("terminal arm cannot name a pending call id; the fixture never prints one")
		}
		t.Logf("  terminal %s disconnect=%d cursor=%d ring=%dB: resync=%d bytes=%d", w.Name, w.DisconnectSeq, w.Cursor, e.Terminal.RingBytes, tv.Resyncs, tv.RecoveredBytes)
	}
	t.Logf("  telemetry: full=%d dropped=%d telemetryComplete=%v/%v (drop undetectable)", e.Telemetry.DeliveredAll, e.Telemetry.DeliveredAfterDrop, of.TelemetryComplete, od.TelemetryComplete)
	t.Logf("  pending call id: ahp=%v terminal=none (bytes only)", a.Observe().Pending)
}

// replacementHost builds a second desk under the SAME session URI whose
// history also reaches a pending call-7: client-chosen URIs and per-session
// call ids make that collision ordinary, not contrived.
func replacementHost(f *Fixture) *Host {
	g := *f
	g.Actions = []Action{
		{Seq: 1, Channel: "session", Type: "session/ready"},
		{Seq: 2, Channel: "chat", Type: "chat/turnStarted", Turn: "turn-1"},
		{Seq: 3, Channel: "chat", Type: "chat/toolCallStart", Turn: "turn-1", Call: "call-7", Tool: "delete_branch"},
		{Seq: 4, Channel: "chat", Type: "chat/toolCallReady", Turn: "turn-1", Call: "call-7"},
	}
	h := NewHost(&g, "inc-2", 8)
	h.Publish(4)
	return h
}

// regression: F-ahp-session-binding
func TestSessionBinding(t *testing.T) {
	f, e := load(t)
	head := uint64(len(f.Actions))

	// The viewer is read-only by construction: no method writes.
	vt := reflect.TypeOf(&Viewer{})
	for i := 0; i < vt.NumMethod(); i++ {
		n := vt.Method(i).Name
		for _, w := range []string{"Answer", "Confirm", "Send", "Execute", "Write"} {
			if strings.Contains(n, w) {
				t.Errorf("Viewer has a write-shaped method %s", n)
			}
		}
	}

	old := NewHost(f, "inc-1", 8)
	old.Publish(head)
	v := NewViewer("viewer-a")
	if err := v.Attach(old); err != nil {
		t.Fatal(err)
	}
	seen := v.Observe()
	if len(seen.Pending) != 1 || seen.Pending[0] != e.PendingCall {
		t.Fatalf("setup: pending = %v", seen.Pending)
	}
	stale := Answer{Operator: "op-1", URI: seen.URI, Incarnation: seen.Incarnation, Call: seen.Pending[0], Approve: true}

	// The desk is replaced under the same name and session URI.
	repl := replacementHost(f)
	if repl.URI != old.URI || !repl.Pending(stale.Call) {
		t.Fatal("setup: replacement must reuse the URI and have the same call id pending")
	}

	// 1. The bound gate refuses the stale answer; nothing reaches the agent.
	exec := &FakeExecutor{}
	g := &Gate{Auth: Grants{"op-1": true}, Exec: exec}
	if err := g.Answer(repl, stale); !errors.Is(err, ErrStaleIdentity) {
		t.Errorf("stale answer: err = %v, want ErrStaleIdentity", err)
	}
	if len(exec.Writes) != 0 {
		t.Errorf("stale answer reached the agent: %d writes", len(exec.Writes))
	}

	// Negative control: a gate that trusts URI + call id is fooled.
	naive := &FakeExecutor{}
	if err := (&NaiveGate{Exec: naive}).Answer(replacementHost(f), stale); err != nil || len(naive.Writes) != 1 {
		t.Errorf("negative control: naive gate err=%v writes=%d; want it fooled (1 write)", err, len(naive.Writes))
	}

	// 2. The viewer, reconnecting, sees the incarnation change and does
	// not merge the replacement's actions into the old state.
	if err := v.Recover(repl); err != nil {
		t.Fatal(err)
	}
	o := v.Observe()
	if !o.Replaced || o.Incarnation != "inc-2" || o.Seq != 4 || o.Complete || v.State.Calls["call-6"] != "" {
		t.Errorf("replacement view: %+v calls=%v", o, v.State.Calls)
	}

	// 3. Revocation: the operator loses authority between view and answer.
	grants := Grants{"op-1": true}
	exec2 := &FakeExecutor{}
	g2 := &Gate{Auth: grants, Exec: exec2}
	fresh := Answer{Operator: "op-1", URI: o.URI, Incarnation: o.Incarnation, Call: "call-7", Approve: true}
	delete(grants, "op-1")
	if err := g2.Answer(repl, fresh); !errors.Is(err, ErrRevoked) {
		t.Errorf("revoked answer: err = %v, want ErrRevoked", err)
	}
	if len(exec2.Writes) != 0 {
		t.Errorf("revoked answer reached the agent: %d writes", len(exec2.Writes))
	}

	// 4. Revocation also stops disclosure: no further action or snapshot
	// reaches the revoked client, and its rendered state is dropped.
	repl.Revoke("viewer-a")
	before := repl.Disclosed["viewer-a"]
	repl.Append(Action{Channel: "chat", Type: "chat/delta", Turn: "turn-1"})
	repl.Publish(5)
	if err := v.Poll(repl); !IsCode(err, CodePermissionDenied) {
		t.Errorf("poll after revoke: err = %v, want -32009", err)
	}
	if err := v.Recover(repl); !IsCode(err, CodePermissionDenied) {
		t.Errorf("reconnect after revoke: err = %v, want -32009", err)
	}
	if err := v.Attach(repl); !IsCode(err, CodePermissionDenied) {
		t.Errorf("subscribe after revoke: err = %v, want -32009", err)
	}
	if repl.Disclosed["viewer-a"] != before {
		t.Errorf("disclosure after revoke: %d -> %d", before, repl.Disclosed["viewer-a"])
	}
	if len(v.State.Calls) != 0 || len(v.Observe().Pending) != 0 {
		t.Errorf("revoked viewer still renders state: %v", v.State.Calls)
	}

	// Positive control: a current, authorized, bound answer is admitted
	// exactly once; a repeat finds nothing pending.
	ok := &FakeExecutor{}
	g3 := &Gate{Auth: Grants{"op-1": true}, Exec: ok}
	h4 := replacementHost(f)
	cur := Answer{Operator: "op-1", URI: h4.URI, Incarnation: h4.Incarnation, Call: "call-7", Approve: false}
	if err := g3.Answer(h4, cur); err != nil {
		t.Fatalf("current answer refused: %v", err)
	}
	if err := g3.Answer(h4, cur); !errors.Is(err, ErrNotPending) {
		t.Errorf("repeat answer: err = %v, want ErrNotPending", err)
	}
	if len(ok.Writes) != 1 {
		t.Errorf("positive control writes = %d, want 1", len(ok.Writes))
	}

	// A confirmation recorded while later fixture actions are still
	// unpublished lands at head+1; nothing is discarded and serverSeq stays
	// contiguous.
	hc := NewHost(f, "inc-1", 8)
	hc.Publish(9)
	hc.Confirm("call-7", true)
	lg := hc.Log()
	if hc.Head() != 10 || len(lg) != len(f.Actions)+1 || lg[9].Type != "chat/toolCallConfirmed" || lg[9].Call != "call-7" {
		t.Errorf("confirm at head 9: head=%d len=%d action10=%+v", hc.Head(), len(lg), lg[9])
	}
	for i, act := range lg {
		if act.Seq != uint64(i+1) {
			t.Errorf("confirm left a serverSeq gap: index %d has seq %d", i, act.Seq)
			break
		}
	}
	if lg[len(lg)-1].Type != f.Actions[len(f.Actions)-1].Type {
		t.Errorf("confirm discarded unpublished actions: last=%+v", lg[len(lg)-1])
	}
	// Telemetry still follows the same action after the renumbering.
	hc.Publish(uint64(len(lg)))
	moved := hc.TelemetryUpTo()
	if len(moved) != len(f.Telemetry) {
		t.Fatalf("confirm: %d telemetry batches published, want %d", len(moved), len(f.Telemetry))
	}
	for i, tb := range moved {
		was, now := f.Actions[f.Telemetry[i].After-1], lg[tb.After-1]
		if was.Type != now.Type || was.Call != now.Call {
			t.Errorf("confirm: telemetry batch %d follows %s %s, want %s %s", i, now.Type, now.Call, was.Type, was.Call)
		}
	}
	t.Logf("stale=%d revoked=%d naive-control=%d positive-control=%d writes", len(exec.Writes), len(exec2.Writes), len(naive.Writes), len(ok.Writes))
}

// regression: F-ahp-fallback
func TestFallback(t *testing.T) {
	f, _ := load(t)
	head := uint64(len(f.Actions))
	newHost := func(versions ...string) *Host {
		h := NewHost(f, "inc-1", 8)
		if len(versions) > 0 {
			h.Versions = versions
		}
		h.Publish(head)
		return h
	}

	cases := []struct {
		name string
		host *Host
		in   Inputs
		conv string
		term string
	}{
		{"ahp-off", newHost(), Inputs{AHPEnabled: false, TerminalCap: CapHostPTY, TerminalAuthed: true}, "none", "deskd"},
		{"unsupported-version", newHost("2.0.0"), Inputs{AHPEnabled: true, Offered: []string{"1.1.0"}, TerminalCap: CapDockerExec, TerminalAuthed: true}, "none", "deskd"},
		{"supported", newHost(), Inputs{AHPEnabled: true, Offered: []string{"1.1.0"}, TerminalCap: CapHostPTY, TerminalAuthed: true}, "ahp", "deskd"},
		{"no-ahp-terminal-channel", func() *Host { h := newHost(); h.TerminalChannel = false; return h }(), Inputs{AHPEnabled: true, Offered: []string{"1.1.0"}, TerminalCap: CapHostPTY, TerminalAuthed: true}, "ahp", "deskd"},
		{"non-pty-desk", newHost(), Inputs{AHPEnabled: true, Offered: []string{"1.1.0"}, TerminalCap: CapUnsupported, TerminalAuthed: true}, "ahp", "absent"},
		{"pod-could-not-check", nil, Inputs{AHPEnabled: true, TerminalCap: CapCouldNotCheck, TerminalAuthed: true}, "none", "absent"},
		{"terminal-unauthorized", newHost(), Inputs{AHPEnabled: true, Offered: []string{"1.1.0"}, TerminalCap: CapHostPTY, TerminalAuthed: false}, "ahp", "absent"},
	}
	for _, c := range cases {
		p := Select(c.host, "viewer-a", c.in)
		if p.Conversation != c.conv || p.Terminal != c.term {
			t.Errorf("%s: plan %+v, want conversation=%s terminal=%s", c.name, p, c.conv, c.term)
		}
		t.Logf("%-24s conversation=%-4s terminal=%-6s %s", c.name, p.Conversation, p.Terminal, p.Reason)
	}
	if _, err := newHost("2.0.0").Initialize("viewer-a", []string{"1.1.0"}); !IsCode(err, CodeUnsupportedProtocolVersion) {
		t.Errorf("unsupported version: err = %v, want -32005", err)
	}
	// The host answers only with a version the client offered and the host
	// supports; a shared major is not enough.
	if v, err := newHost("1.0.0").Initialize("viewer-a", []string{"1.1.0"}); !IsCode(err, CodeUnsupportedProtocolVersion) {
		t.Errorf("client 1.1.0, host 1.0.0: negotiated %q err=%v, want -32005", v, err)
	}
	if v, err := newHost("1.0.0").Initialize("viewer-a", []string{"1.1.0", "1.0.0"}); err != nil || v != "1.0.0" {
		t.Errorf("client 1.1.0+1.0.0, host 1.0.0: negotiated %q err=%v, want 1.0.0", v, err)
	}
	if v, err := newHost("1.1.0", "1.0.0").Initialize("viewer-a", []string{"1.1.0"}); err != nil || v != "1.1.0" {
		t.Errorf("client 1.1.0, host 1.1.0: negotiated %q err=%v, want 1.1.0", v, err)
	}

	// A host without a terminal channel delivers no terminal bytes, and
	// no surface turns chat content into a pseudo-terminal.
	nt := newHost()
	nt.TerminalChannel = false
	vn := NewViewer("viewer-a")
	_ = vn.Attach(nt)
	if vn.State.Terminal != "" {
		t.Errorf("no-terminal host leaked terminal output %q", vn.State.Terminal)
	}

	// Writes: an unknown AHP outcome is reported, never retried.
	// The send lands at the agent and then the connection drops, so the
	// sender sees Unknown: exactly one write may exist, never two.
	exec := &FakeExecutor{}
	wh := newHost()
	send := func() Outcome {
		exec.Execute(wh, Answer{Call: "call-7", Approve: true})
		return Unknown
	}
	if err := SendOnce(send); !errors.Is(err, ErrOutcomeUnknown) {
		t.Errorf("unknown outcome: err = %v, want ErrOutcomeUnknown", err)
	}
	if len(exec.Writes) != 1 {
		t.Errorf("unknown outcome retried: %d writes, want 1", len(exec.Writes))
	}

	// The judge rejects deliberately false results and accepts honest ones.
	h := newHost()
	late := NewHost(f, "inc-1", 8)
	late.Publish(5)
	vl := NewViewer("viewer-b")
	_ = vl.Attach(late)
	late.Publish(head)
	_ = vl.Poll(late)
	honest := vl.Observe()
	truth := Truth{URI: h.URI, Incarnation: "inc-1", ObservedAll: false}
	if err := Judge(honest, truth); err != nil {
		t.Errorf("honest late-attach observation rejected: %v", err)
	}
	forged := honest
	forged.Complete, forged.Gaps = true, nil
	if err := Judge(forged, truth); !errors.Is(err, ErrFalseComplete) {
		t.Errorf("false complete-history: err = %v, want ErrFalseComplete", err)
	}
	contradict := honest
	contradict.Complete = true
	if err := Judge(contradict, truth); err == nil {
		t.Error("complete-with-gaps observation accepted")
	}
	staleObs := honest
	staleObs.Incarnation = "inc-0"
	if err := Judge(staleObs, truth); !errors.Is(err, ErrJudgeStale) {
		t.Errorf("stale identity: err = %v, want ErrJudgeStale", err)
	}
	vf := NewViewer("viewer-a")
	full := NewHost(f, "inc-1", 8)
	_ = vf.Attach(full)
	full.Publish(head)
	_ = vf.Poll(full)
	if err := Judge(vf.Observe(), Truth{URI: h.URI, Incarnation: "inc-1", ObservedAll: true}); err != nil {
		t.Errorf("honest complete observation rejected: %v", err)
	}
}
