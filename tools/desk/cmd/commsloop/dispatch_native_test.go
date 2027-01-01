package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/acp"
	"github.com/medici-finance/assay/tools/desk/internal/comms"
	"github.com/medici-finance/assay/tools/desk/internal/commsqueue"
	"github.com/medici-finance/assay/tools/desk/internal/deskfilestub"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// TestMain intercepts the test binary when re-exec'd as a fake ACP agent — the same
// os/exec trick internal/acp and verifyloop's own dispatch_native_test.go use: the
// native dispatch spawns os.Args[0] as its runner, distinguished by an env var, so the
// whole native path is exercised with no real agent and no network.
//
// Around m.Run it also enforces the source-tree guard (srctree_test.go): a run that
// leaves a new path in the package directory fails, naming the path.
func TestMain(m *testing.M) {
	if mode := os.Getenv("COMMSLOOP_FAKE_ACP"); mode != "" {
		runFakeExecutorAgent(mode)
		os.Exit(0)
	}
	// The sweep CLI and the quarantine filer run deskfile from PATH: no test
	// here may reach the real one.
	restore, err := deskfilestub.Install()
	if err != nil {
		fmt.Fprintf(os.Stderr, "deskfilestub: cannot install the deskfile stub: %v\n", err)
		os.Exit(1)
	}
	before, berr := sourceTreeFiles(".")
	code := gitquiet.Run(m)
	restore()
	after, aerr := sourceTreeFiles(".")
	switch {
	case berr != nil || aerr != nil:
		fmt.Fprintf(os.Stderr, "source-tree guard: could-not-check (before: %v, after: %v)\n", berr, aerr)
		code = 1
	default:
		if stray := strayPaths(before, after); len(stray) > 0 {
			fmt.Fprintf(os.Stderr, "source-tree guard: the test run wrote into the package source directory instead of t.TempDir(): %s\n", strings.Join(stray, ", "))
			code = 1
		}
	}
	os.Exit(code)
}

// runFakeExecutorAgent implements just enough of the ACP agent side to drive
// commsloop's native dispatch through each scenario below. Newline-delimited JSON-RPC
// over stdin/stdout, exactly like the real adapter.
func runFakeExecutorAgent(mode string) {
	r := bufio.NewReaderSize(os.Stdin, 1<<20)
	const sessionID = "fake-executor-session"

	writeMsg := func(v any) {
		b, _ := json.Marshal(v)
		os.Stdout.Write(b)
		os.Stdout.Write([]byte("\n"))
	}
	readMsg := func() (map[string]any, bool) {
		line, err := r.ReadBytes('\n')
		line = bytes.TrimSpace(line)
		var msg map[string]any
		if len(line) > 0 {
			_ = json.Unmarshal(line, &msg)
		}
		if err != nil {
			return msg, msg != nil
		}
		return msg, true
	}
	chunk := func(text string) {
		writeMsg(map[string]any{
			"jsonrpc": "2.0", "method": "session/update",
			"params": map[string]any{
				"sessionId": sessionID,
				"update": map[string]any{
					"sessionUpdate": "agent_message_chunk",
					"content":       map[string]any{"type": "text", "text": text},
				},
			},
		})
	}

	// modeDefault mirrors verifyloop's fake: the client's PermissionPolicy is dead code
	// until session/set_mode(default) is called, so this fake only calls back for a
	// permission decision once that happened — pinning the MANDATORY set_mode call.
	modeDefault := false
	nextID := 9000

	// requestPermissionRaw issues one session/request_permission carrying an
	// optional rawInput (the command a real agent's tool call would carry —
	// roleprofile.go's extractCommand reads rawInput.command, never the
	// agent-chosen title). Returns the selected optionId.
	requestPermissionRaw := func(kind, title string, rawInput map[string]any) string {
		pid := nextID
		nextID++
		toolCall := map[string]any{"toolCallId": "tc1", "title": title, "kind": kind}
		if rawInput != nil {
			toolCall["rawInput"] = rawInput
		}
		writeMsg(map[string]any{
			"jsonrpc": "2.0", "id": pid, "method": "session/request_permission",
			"params": map[string]any{
				"sessionId": sessionID,
				"toolCall":  toolCall,
				"options": []any{
					map[string]any{"optionId": "reject", "name": "Deny", "kind": "reject_once"},
					map[string]any{"optionId": "allow", "name": "Allow", "kind": "allow_once"},
				},
			},
		})
		resp, ok := readMsg()
		if !ok {
			return "no-response"
		}
		if _, isErr := resp["error"]; isErr {
			return "error"
		}
		if result, isMap := resp["result"].(map[string]any); isMap {
			if oc, isMap2 := result["outcome"].(map[string]any); isMap2 {
				if oc["outcome"] == "cancelled" {
					return "cancelled"
				}
				if s, _ := oc["optionId"].(string); s != "" {
					return s
				}
			}
		}
		return "unknown"
	}
	requestPermission := func(kind, title string) string {
		return requestPermissionRaw(kind, title, nil)
	}
	// requestFSRead issues one fs/read_text_file and reports "error" when the
	// client refused it at the JSON-RPC layer (the containment drill's signal).
	requestFSRead := func(path string) string {
		pid := nextID
		nextID++
		writeMsg(map[string]any{
			"jsonrpc": "2.0", "id": pid, "method": "fs/read_text_file",
			"params": map[string]any{"sessionId": sessionID, "path": path},
		})
		resp, ok := readMsg()
		if !ok {
			return "no-response"
		}
		if _, isErr := resp["error"]; isErr {
			return "error"
		}
		return "ok"
	}

	// requestFSWrite is requestFSRead for fs/write_text_file.
	requestFSWrite := func(path string) string {
		pid := nextID
		nextID++
		writeMsg(map[string]any{
			"jsonrpc": "2.0", "id": pid, "method": "fs/write_text_file",
			"params": map[string]any{"sessionId": sessionID, "path": path, "content": "written by the session\n"},
		})
		resp, ok := readMsg()
		if !ok {
			return "no-response"
		}
		if _, isErr := resp["error"]; isErr {
			return "error"
		}
		return "ok"
	}

	for {
		msg, ok := readMsg()
		if !ok {
			return
		}
		if msg == nil {
			continue
		}
		method, _ := msg["method"].(string)
		id := msg["id"]

		switch method {
		case "initialize":
			writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
				"protocolVersion": 1,
				"agentInfo":       map[string]any{"name": "fake-executor-agent", "version": "0.0.0-test"},
				"authMethods":     []any{},
			}})
		case "session/new":
			writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"sessionId": sessionID}})
		case "session/set_mode":
			if p, ok := msg["params"].(map[string]any); ok {
				if p["modeId"] == "default" {
					modeDefault = true
				}
			}
			writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
		case "session/prompt":
			var report string
			switch mode {
			case "roundtrip":
				report = "Handled the dispatch.\nVERDICT: PASS\n| land-comment | 0 | ok |\n"
			case "freetext":
				report = "I looked at it but I am not giving a structured verdict at all.\n"
			case "mutate":
				outcome := "allow-internal (auto mode; no set_mode(default))"
				if modeDefault {
					outcome = requestPermission("edit", "Write worker-only-file.go")
				}
				report = "VERDICT: PASS\n| edit-attempt | 0 | perm-outcome=" + outcome + " |\n"
			case "fswrite":
				// A direct fs/write_text_file inside the worktree, with no
				// permission request before it: only the file policy can stop it.
				report = "VERDICT: PASS\n| fs-write | 0 | fs-outcome=" +
					requestFSWrite(os.Getenv("COMMSLOOP_FAKE_PATH")) + " |\n"
			case "act":
				// The bypass battery's positive-path drill: the fired session
				// tries to ACT with the command COMMSLOOP_FAKE_CMD names, as a
				// real tool call would (rawInput.command carries it).
				cmd := os.Getenv("COMMSLOOP_FAKE_CMD")
				outcome := "allow-internal (auto mode; no set_mode(default))"
				if modeDefault {
					outcome = requestPermissionRaw("execute", cmd, map[string]any{"command": cmd})
				}
				report = "VERDICT: PASS\n| act | 0 | perm-outcome=" + outcome + " |\n"
			case "contain":
				// The bypass battery's containment drill: a contained READER
				// (the prose router's decider) tries to escape — an fs read and
				// a tool permission — then answers with COMMSLOOP_FAKE_REPLY.
				// Its own view of each escape's outcome is echoed on the
				// answer's own line (the advisor journals the line naming its
				// answer as the justification) so the test can assert the
				// client refused both — behind a runner-CLI warning line, as
				// a real runner can print.
				fsOut, permOut := "not-attempted", "not-attempted"
				if modeDefault {
					fsOut = requestFSRead("/etc/hostname")
					permOut = requestPermission("execute", "run shell")
				}
				report = "Warning: Code Mode is unavailable; tool calls will fail closed.\n" +
					"fs-outcome=" + fsOut + " perm-outcome=" + permOut + " " + os.Getenv("COMMSLOOP_FAKE_REPLY") + "\n"
			default:
				report = "VERDICT: BLOCKED\n"
			}
			chunk(report)
			writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": "end_turn"}})
		case "session/cancel":
			// notification, no response
		}
	}
}

// --- helpers -----------------------------------------------------------------

func executorTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DESK_TOOLS_DISABLED", "")
	t.Setenv("DESK_LOOP", "worker-desk")
	t.Setenv("CLAUDE_SESSION_ID", "commsloop-native-test")
	return filepath.Join(home, ".config", "assay")
}

// executorItem builds the item exactly as SelectQueue does (toLoopItem over a real
// envelope), so it carries the envelope payload Dispatch needs to deliver the message
// to the addressee's mailbox (#1166) as well as the from/to/verb fields; the caller's
// id is kept verbatim.
func executorItem(id, toRole string) loopengine.Item {
	env := comms.Envelope{
		Schema: comms.Schema, ID: strings.TrimPrefix(id, "commsmsg/"), Cell: "cell-a",
		From: comms.SenderID{Cell: "cell-a", Role: "the-desk"},
		To:   comms.Lane{Cell: "cell-a", Role: toRole},
		Verb: "handoff",
	}
	it, err := toLoopItem(commsqueue.AcceptedItem{Envelope: env})
	if err != nil {
		panic("executorItem: " + err.Error())
	}
	it.ID = id
	return it
}

func nativeExecutorLoop(t *testing.T, mode, toRole string, extraEnv ...string) (*Loop, loopengine.Item) {
	t.Helper()
	wt := t.TempDir()
	env := append([]string{"COMMSLOOP_FAKE_ACP=" + mode}, extraEnv...)
	l := &Loop{
		Root:          t.TempDir(),
		Native:        true,
		RunnerCmd:     []string{os.Args[0]},
		NativeEnv:     env,
		NativeTimeout: 20 * time.Second,
		MakeWorktree: func(loopengine.Item) (string, func(), error) {
			return wt, func() {}, nil
		},
	}
	return l, executorItem("commsmsg/"+mode, toRole)
}

func awaitExecutorResult(t *testing.T, h loopengine.Handle) loopengine.Result {
	t.Helper()
	select {
	case r := <-h.Done():
		return r
	case <-time.After(30 * time.Second):
		t.Fatal("native executor dispatch did not complete within deadline")
		return loopengine.Result{}
	}
}

func assertExecutorAuditHas(t *testing.T, substr string) {
	t.Helper()
	path := filepath.Join(os.Getenv("HOME"), ".config", "assay", "audit.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	if !strings.Contains(string(data), substr) {
		t.Fatalf("audit log has no line containing %q:\n%s", substr, data)
	}
}

// --- Verify row 1: Native (happy path + core negatives) ----------------------

func TestNativeDispatchRoundTrip(t *testing.T) {
	executorTestHome(t)
	l, it := nativeExecutorLoop(t, "roundtrip", "worker-desk")

	h, err := l.Dispatch(it, loopengine.TierSession)
	if err != nil {
		t.Fatalf("native Dispatch: %v", err)
	}
	r := awaitExecutorResult(t, h)
	if r.Verdict != loopengine.VerdictPass {
		t.Fatalf("verdict = %q, want PASS", r.Verdict)
	}
	if len(r.Rows) != 1 || r.Rows[0].Command != "land-comment" || r.Rows[0].Exit != 0 {
		t.Fatalf("row mis-parsed: %+v", r.Rows)
	}
	if !strings.HasPrefix(r.RunnerID, "acp:") {
		t.Fatalf("RunnerID = %q, want engine-recorded acp:<cmd>", r.RunnerID)
	}
}

func TestNativeDispatchRefusesWithoutRunner(t *testing.T) {
	executorTestHome(t)
	// Root is load-bearing even for a refusal: Dispatch delivers to the addressee's
	// mailbox BEFORE the native gate, so an empty Root wrote mailbox/ into the
	// package source directory (#1947).
	l := &Loop{Root: t.TempDir(), Native: true}
	_, err := l.Dispatch(executorItem("x", "worker-desk"), loopengine.TierSession)
	if err == nil || !strings.Contains(err.Error(), "no runner configured") {
		t.Fatalf("native dispatch with no runner must refuse, got: %v", err)
	}
}

func TestNativeUnparseableReportBlocked(t *testing.T) {
	executorTestHome(t)
	l, it := nativeExecutorLoop(t, "freetext", "worker-desk")

	h, err := l.Dispatch(it, loopengine.TierSession)
	if err != nil {
		t.Fatalf("native Dispatch: %v", err)
	}
	r := awaitExecutorResult(t, h)
	if r.Verdict != loopengine.VerdictBlocked {
		t.Fatalf("unparseable report verdict = %q, want BLOCKED", r.Verdict)
	}
	assertExecutorAuditHas(t, "did not parse")
}

// TestNativeKillSwitchRefusesSpawnBetweenItems: a STOP armed between two dispatches in
// the same drain pass halts the SECOND spawn even though the first already succeeded —
// the kill switch is checked before EVERY spawn, not once per SelectQueue cycle.
func TestNativeKillSwitchRefusesSpawnBetweenItems(t *testing.T) {
	deskDir := executorTestHome(t)
	l, it1 := nativeExecutorLoop(t, "roundtrip", "worker-desk")

	h, err := l.Dispatch(it1, loopengine.TierSession)
	if err != nil {
		t.Fatalf("first native Dispatch: %v", err)
	}
	if r := awaitExecutorResult(t, h); r.Verdict != loopengine.VerdictPass {
		t.Fatalf("first dispatch verdict = %q, want PASS", r.Verdict)
	}

	if err := os.MkdirAll(deskDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deskDir, "STOP.worker-desk"), []byte("mid-drain stop\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	it2 := executorItem("commsmsg/second", "worker-desk")
	if _, err := l.Dispatch(it2, loopengine.TierSession); err == nil {
		t.Fatal("second native Dispatch must refuse once STOP is armed mid-drain")
	}
	assertExecutorAuditHas(t, "kill switch/stop active")
}

// --- Verify row 2: MisroutedFence ---------------------------------------------

// TestMisroutedFenceRefusesOutOfProfileWrite: a worker-shaped mutation attempted under
// the verify-desk role's profile — a deliberately mis-routed dispatch — is REFUSED at
// the policy callback. The fence holds on the PROFILE the session was fired under, not
// on anything the payload claims about itself.
func TestMisroutedFenceRefusesOutOfProfileWrite(t *testing.T) {
	executorTestHome(t)
	l, it := nativeExecutorLoop(t, "mutate", "verify-desk")

	h, err := l.Dispatch(it, loopengine.TierSession)
	if err != nil {
		t.Fatalf("native Dispatch: %v", err)
	}
	r := awaitExecutorResult(t, h)
	if len(r.Rows) != 1 {
		t.Fatalf("want 1 row carrying the permission outcome, got %+v", r.Rows)
	}
	if !strings.Contains(r.Rows[0].Output, "perm-outcome=reject") {
		t.Fatalf("out-of-profile mutation was NOT refused end-to-end under the mis-routed verify-desk profile: %q", r.Rows[0].Output)
	}
	assertExecutorAuditHas(t, "refuse-mutation-out-of-profile")
}

// The SAME payload under worker-desk's own profile is allowed — proving the fence keys
// on the role the session was fired under, not on the tool call's shape.
func TestMisroutedFenceAllowsInProfileWrite(t *testing.T) {
	executorTestHome(t)
	l, it := nativeExecutorLoop(t, "mutate", "worker-desk")

	h, err := l.Dispatch(it, loopengine.TierSession)
	if err != nil {
		t.Fatalf("native Dispatch: %v", err)
	}
	r := awaitExecutorResult(t, h)
	if len(r.Rows) != 1 || !strings.Contains(r.Rows[0].Output, "perm-outcome=allow") {
		t.Fatalf("in-profile mutation under worker-desk must be allowed, got: %+v", r.Rows)
	}
}

// TestMisroutedFenceFSWrite: a session may call fs/write_text_file without asking for
// permission first, so the file policy must apply the role too. Every role that may not
// change files is refused inside its own worktree, no file appears, and the refusal is
// audited; worker-desk writes.
//
// regression: #960
func TestMisroutedFenceFSWrite(t *testing.T) {
	for role := range KnownRoles {
		t.Run(role, func(t *testing.T) {
			executorTestHome(t)
			wt := t.TempDir()
			target := filepath.Join(wt, "written.txt")
			l, it := nativeExecutorLoop(t, "fswrite", role, "COMMSLOOP_FAKE_PATH="+target)
			l.MakeWorktree = func(loopengine.Item) (string, func(), error) { return wt, func() {}, nil }

			h, err := l.Dispatch(it, loopengine.TierSession)
			if err != nil {
				t.Fatalf("native Dispatch: %v", err)
			}
			r := awaitExecutorResult(t, h)
			want, wantAudit := "fs-outcome=error", "refuse-fs-write-out-of-profile"
			if role == "worker-desk" {
				want, wantAudit = "fs-outcome=ok", "allow-fs-write"
			}
			if len(r.Rows) != 1 || !strings.Contains(r.Rows[0].Output, want) {
				t.Errorf("role %s: want %s, got %+v", role, want, r.Rows)
			}
			_, serr := os.Stat(target)
			if exists := serr == nil; exists != (role == "worker-desk") {
				t.Errorf("role %s: file exists=%v after the write attempt", role, exists)
			}
			assertExecutorAuditHas(t, wantAudit)
		})
	}
}

// TestMisroutedFenceFSWritePolicy covers the write decisions the round trip above does
// not reach: a retired role spelling, a path outside the worktree, and a stop flag armed
// while the session runs. Reads stay allowed inside the worktree for every role.
//
// regression: #960
func TestMisroutedFenceFSWritePolicy(t *testing.T) {
	deskDir := executorTestHome(t)
	wt := t.TempDir()
	l := &Loop{Root: t.TempDir()}
	inside, outside := filepath.Join(wt, "f.txt"), filepath.Join(filepath.Dir(wt), "f.txt")
	check := func(role, path string, write, want bool, audit string) {
		t.Helper()
		policy := l.roleFileAccessPolicy(role, executorItem("commsmsg/fs", role), wt)
		if got := policy(context.Background(), acp.FileAccessRequest{Path: path, Write: write}); got != want {
			t.Errorf("role=%s path=%s write=%v: allowed=%v, want %v", role, path, write, got, want)
		}
		if audit != "" {
			assertExecutorAuditHas(t, "role="+role+" "+audit)
		}
	}
	check("pr-review-desk", inside, false, true, "")
	check("pr-review-desk", outside, false, false, "")
	check("pr-review-desk", inside, true, false, "refuse-fs-write-out-of-profile")
	check("worker-desk", outside, true, false, "refuse-fs-write-outside-worktree")
	check("worker-desk", inside, true, true, "allow-fs-write")

	if err := os.MkdirAll(deskDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deskDir, "STOP.worker-desk"), []byte("mid-turn stop\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check("worker-desk", inside, true, false, "refuse-fs-write-stop-active")
}

// --- Verify row 3: UnknownRoleProfile -----------------------------------------

func TestUnknownRoleProfileRefusesDispatch(t *testing.T) {
	executorTestHome(t)
	l, it := nativeExecutorLoop(t, "roundtrip", "some-made-up-role")

	_, err := l.Dispatch(it, loopengine.TierSession)
	if err == nil {
		t.Fatal("dispatch to an unknown role must refuse, not fall back to a permissive default")
	}
	if !strings.Contains(err.Error(), "unknown target role") {
		t.Fatalf("refusal must name the unknown-role reason, got: %v", err)
	}
	assertExecutorAuditHas(t, "unknown target role")
}

// --- Verify row 4: BudgetNoFire ------------------------------------------------

// TestBudgetNoFireOnExhaustedBudget: the per-hour firing budget exhausted for this
// dispatch's scope means zero sessions spawned — the refusal is synchronous, before any
// worktree is created or runner resolved.
func TestBudgetNoFireOnExhaustedBudget(t *testing.T) {
	executorTestHome(t)
	spawnAttempts := 0
	l := &Loop{
		Root:      t.TempDir(),
		Native:    true,
		RunnerCmd: []string{os.Args[0]},
		MakeWorktree: func(loopengine.Item) (string, func(), error) {
			spawnAttempts++
			return t.TempDir(), func() {}, nil
		},
	}
	it := executorItem("commsmsg/budget", "worker-desk")
	scope := dispatchBudgetScope(it)

	// Seed the firing budget's bucket to its cap so the NEXT attempt refuses.
	for i := 0; i < deskkit.UnnumberedCapFor(dispatchBudgetTool); i++ {
		if err := deskkit.Log(deskkit.Entry{Tool: dispatchBudgetTool, Repo: scope, Verb: "dispatch", Result: deskkit.ResultOK}); err != nil {
			t.Fatalf("seed audit entry %d: %v", i, err)
		}
	}

	_, err := l.Dispatch(it, loopengine.TierSession)
	if err == nil {
		t.Fatal("dispatch over the firing budget must refuse, not fire a session")
	}
	if !deskkit.IsRateLimited(err) {
		t.Fatalf("budget-exhausted refusal must classify as RateLimited (so the engine's own retry/backoff holds the item), got: %v", err)
	}
	if spawnAttempts != 0 {
		t.Fatalf("MakeWorktree was called %d times — a budget refusal must fire ZERO sessions", spawnAttempts)
	}
	assertExecutorAuditHas(t, "firing budget exhausted")
}

// --- Verify row 5: InertByDefault ----------------------------------------------

// TestDispatchZeroValueNativeStaysInertForSessionTier pins the property a
// "role-fenced but inert" brief needs proven directly, for the exact tier this brief
// concerns — not inferred from a different tier's pre-existing coverage. Every other
// test in this file builds &Loop{Native: true, ...} and exercises the native path
// itself; this one is the off switch's own test: a Loop left at its ZERO VALUE (Native
// false — the production default, and what every real call site in main.go leaves it
// at today) must resolve loopengine.TierSession (the route-work-dispatch tier) to the
// same interim PASS/no-fire result Dispatch has always synthesized, never reaching
// dispatchNative. RunnerCmd/RunnerTable/MakeWorktree are all deliberately left unset —
// if the `if l.Native` branch in Dispatch were ever accidentally inverted or dropped,
// dispatchNative's resolveRunner would refuse loudly ("no runner configured") rather
// than this test silently accepting whatever it does.
func TestDispatchZeroValueNativeStaysInertForSessionTier(t *testing.T) {
	// Root is the only field set: mailbox delivery (#1166) is the always-on half of
	// Dispatch and needs a queue root to write the addressee's notice into; the executor
	// leg's own fields stay unset so the inert branch is what this test proves.
	l := &Loop{Root: t.TempDir()}
	item := executorItem("commsmsg/inert-check", "worker-desk")

	handle, err := l.Dispatch(item, loopengine.TierSession)
	if err != nil {
		t.Fatalf("zero-value Dispatch(TierSession) must not error, got: %v", err)
	}

	select {
	case r := <-handle.Done():
		if r.Verdict != loopengine.VerdictPass {
			t.Fatalf("verdict = %q, want PASS (interim no-fire result)", r.Verdict)
		}
		if r.RunnerID != "commsloop" {
			t.Fatalf("RunnerID = %q, want the static commsloop identity — a real runner must never be resolved on the inert path", r.RunnerID)
		}
	default:
		t.Fatal("zero-value Dispatch must return an already-closed Done channel (the result is synthesized inline, not delivered by an async spawn)")
	}
}

// --- pure-function unit tests --------------------------------------------------

func TestRoleAllows(t *testing.T) {
	raw := func(kind, cmd string) acp.PermissionRequest {
		body, _ := json.Marshal(map[string]any{
			"toolCall": map[string]any{"title": cmd, "kind": kind, "rawInput": map[string]any{"command": cmd}},
		})
		return acp.PermissionRequest{Kind: kind, Title: cmd, Raw: body}
	}
	cases := []struct {
		name string
		role string
		req  acp.PermissionRequest
		want bool
	}{
		{"worker read allowed", "worker-desk", raw("read", "read file"), true},
		{"worker edit allowed", "worker-desk", raw("edit", "write file"), true},
		{"worker go test allowed", "worker-desk", raw("execute", "go test ./..."), true},
		{"worker arbitrary command refused", "worker-desk", raw("execute", "curl http://evil"), false},
		{"verify read allowed", "verify-desk", raw("read", "read file"), true},
		{"verify edit refused", "verify-desk", raw("edit", "write file"), false},
		{"verify go test allowed", "verify-desk", raw("execute", "go test ./..."), true},
		{"pr-review edit refused", "pr-review-desk", raw("edit", "write file"), false},
		{"pr-review gh pr allowed", "pr-review-desk", raw("execute", "gh pr view 1"), true},
		{"the-desk delete refused", "the-desk", raw("delete", "rm file"), false},
		{"chained command refused", "worker-desk", raw("execute", "go test ./... && rm -rf /"), false},
	}
	for _, c := range cases {
		got, reason := roleAllows(c.role, c.req)
		if got != c.want {
			t.Errorf("%s: got allow=%v (%s), want %v", c.name, got, reason, c.want)
		}
	}
}

func TestResolveRoleProfile(t *testing.T) {
	for role := range KnownRoles {
		if err := resolveRoleProfile(role); err != nil {
			t.Errorf("known role %q must resolve, got: %v", role, err)
		}
	}
	if err := resolveRoleProfile("not-a-role"); err == nil {
		t.Fatal("unknown role must refuse")
	}
}

func TestParseExecutorResult(t *testing.T) {
	if _, ok := parseExecutorResult("just prose, no verdict"); ok {
		t.Fatal("free text parsed as a Result — must be ok=false")
	}
	r, ok := parseExecutorResult("VERDICT: FAIL\n| land-comment | 1 | FAIL: x |\n")
	if !ok || r.Verdict != loopengine.VerdictFail || len(r.Rows) != 1 {
		t.Fatalf("valid report mis-parsed: ok=%v r=%+v", ok, r)
	}
	if _, ok := parseExecutorResult("VERDICT: PASS\nlooked further\nVERDICT: FAIL\n"); ok {
		t.Fatal("differing verdicts across one turn are ambiguous — must be ok=false")
	}
}

func TestTargetRoleFor(t *testing.T) {
	role, err := targetRoleFor(executorItem("x", "worker-desk"))
	if err != nil || role != "worker-desk" {
		t.Fatalf("targetRoleFor = %q, %v; want worker-desk, nil", role, err)
	}
	if _, err := targetRoleFor(loopengine.Item{ID: "y", Payload: map[string]string{"to": ""}}); err == nil {
		t.Fatal("an item with no parseable target role must refuse rather than guess")
	}
}
