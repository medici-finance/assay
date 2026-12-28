package main

// evidenceverdict_test.go — the planner reads a brief's held state from its Evidence verdict
// (docs/verifyloop-evidence-verdict.md). A brief whose Evidence already ends BLOCKED or FAIL, or
// whose only residual is an online-lane row, is never re-dispatched to reproduce the same
// non-verdict; an empty Evidence still dispatches. A wake receipt hashes the brief WITHOUT its own
// ## Evidence section, so an Evidence append never wakes it while a Verify-table edit still does.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const evBriefPath = "docs/streams/example-stream/brief-01-x.md"

const evOfflineRow = "| 1 | `go test -run T1` | exit 0 |\n"
const evOnlineRow = "| 2 | `kubectl get pods` against the live cluster | Running |\n"

// evBrief is a risk-clear gate:model brief with the given Verify rows and Evidence body.
func evBrief(verifyRows, evidence string) string {
	return "---\nbrief: x\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\neffort: S\n---\n\n" +
		"# Brief\n\n## Context\n\nfiles:\n- `pkg/x.go`\n\n## Verify\n\n| # | Command | Expect |\n|---|---------|--------|\n" + verifyRows +
		"\n## Evidence\n<!-- appended at verification time -->\n" + evidence
}

// evClassify plans one brief (no receipt unless the caller wrote one) and returns its disposition.
func evClassify(t *testing.T, root string, issues deskkit.IssueStateSource) (disposition, string, map[string]string) {
	t.Helper()
	v := &VerifyLoop{Root: root, Issues: issues, Now: fixedClock("2026-12-02T12:00:00Z")}
	items, err := v.SelectQueue()
	if err != nil {
		t.Fatalf("SelectQueue: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("want one item, got %d", len(items))
	}
	tier, err := v.TierPolicy(items[0])
	if err != nil {
		t.Fatal(err)
	}
	d, r := classifyItem(items[0], tier)
	return d, r, items[0].Payload
}

func evRoot(t *testing.T, brief string) string {
	t.Helper()
	root := planFixtureRoot(t, map[string]string{"01": brief})
	if err := os.MkdirAll(filepath.Join(root, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pkg", "x.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// writeLegacyOutcome records a plain (non-wake) outcome for example-stream/01: the verifier
// landed and recorded the run, but wrote no verify-wake-v1 receipt.
func writeLegacyOutcome(t *testing.T, root, outcome string) {
	t.Helper()
	line := `{"ts":"2026-12-01T00:00:00Z","brief":"example-stream/01","outcome":"` + outcome + `","sha":"0000abc"}` + "\n"
	if err := os.WriteFile(filepath.Join(root, "docs", "streams", "verify-outcomes.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
}

// regression: evidence-verdict held state (BLOCKED Evidence, no receipt)
func TestEvBlockedNoRecordHeld(t *testing.T) {
	root := evRoot(t, evBrief(evOfflineRow, "| 1 | could-not-check: toolchain absent |\n\n**VERIFY: BLOCKED** — 2026-12-01, toolchain absent\n"))
	d, r, _ := evClassify(t, root, openIssues)
	if d == dispDispatch {
		t.Fatalf("BLOCKED Evidence with no record dispatched (reason %q); a re-run reproduces BLOCKED", r)
	}
	if d != dispCouldNotCheck || !strings.Contains(r, "BLOCKED") {
		t.Fatalf("got %v %q; want could-not-check naming the unrecorded BLOCKED verdict", d, r)
	}
}

// regression: evidence-verdict held state (BLOCKED Evidence with a recorded outcome)
func TestEvBlockedRecordedHeld(t *testing.T) {
	root := evRoot(t, evBrief(evOfflineRow, "| 1 | could-not-check: toolchain absent |\n\n**VERIFY: BLOCKED** — 2026-12-01, toolchain absent\n"))
	writeLegacyOutcome(t, root, "blocked")
	d, r, _ := evClassify(t, root, openIssues)
	if d != dispWaitReceipt || !strings.Contains(r, "BLOCKED") {
		t.Fatalf("got %v %q; want WAIT naming the BLOCKED verdict", d, r)
	}
}

// regression: evidence-verdict held state (FAIL Evidence, outcome recorded and filed)
func TestEvFailFiledHeld(t *testing.T) {
	root := evRoot(t, evBrief(evOfflineRow, "| 1 | FAIL: exit 1 |\n\n**VERIFY: FAIL** — 2026-12-01, filed #100\n"))
	writeLegacyOutcome(t, root, "verify-fail")
	d, r, _ := evClassify(t, root, openIssues)
	if d != dispWaitReceipt || !strings.Contains(r, "FAIL") {
		t.Fatalf("got %v %q; want WAIT naming the FAIL verdict", d, r)
	}
}

// regression: evidence-verdict held state (FAIL Evidence, no outcome record)
func TestEvFailNoRecordHeld(t *testing.T) {
	root := evRoot(t, evBrief(evOfflineRow, "| 1 | FAIL: exit 1 |\n\n**VERIFY: FAIL** — 2026-12-01\n"))
	d, r, _ := evClassify(t, root, openIssues)
	if d != dispWaitReceipt || !strings.Contains(r, "FAIL") || !strings.Contains(r, "implementer") {
		t.Fatalf("got %v %q; want WAIT for the implementer, as the board has it: a failure is no could-not-check", d, r)
	}
}

// regression: evidence-verdict held state (online-only could-not-check residual)
func TestEvOnlineResidualLane(t *testing.T) {
	root := evRoot(t, evBrief(evOfflineRow+evOnlineRow,
		"| # | Result |\n|---|--------|\n| 1 | PASS exit 0 |\n| 2 | could-not-check — online lane, no cluster from this runner |\n\n2026-12-01: offline rows green; row 2 is online-only.\n"))
	d, r, _ := evClassify(t, root, openIssues)
	if d != dispAwaitingOnlineLane || !strings.Contains(r, "2: online lane (cluster)") {
		t.Fatalf("got %v %q; want awaiting-online-lane naming row 2", d, r)
	}
}

// Control: an offline row left could-not-check is not an online-only residual — the planner keeps
// dispatching it, exactly as before.
func TestEvOfflineResidualDispatch(t *testing.T) {
	root := evRoot(t, evBrief(evOfflineRow+evOnlineRow,
		"| # | Result |\n|---|--------|\n| 1 | could-not-check: runner gone |\n| 2 | could-not-check — online lane |\n"))
	if d, r, _ := evClassify(t, root, openIssues); d != dispDispatch {
		t.Fatalf("got %v %q; want DISPATCH (an offline row is still unrun)", d, r)
	}
}

// Control: an empty Evidence MUST still dispatch.
func TestEvEmptyEvidenceDispatch(t *testing.T) {
	root := evRoot(t, evBrief(evOfflineRow, ""))
	if d, r, _ := evClassify(t, root, openIssues); d != dispDispatch {
		t.Fatalf("got %v %q; want DISPATCH for an empty Evidence", d, r)
	}
}

// Control: a quoted or struck-through verdict is not the live verdict.
func TestEvQuotedVerdictDispatch(t *testing.T) {
	root := evRoot(t, evBrief(evOfflineRow, "> an earlier run read **VERIFY: FAIL**\n\n~~**VERIFY: BLOCKED**~~ superseded\n"))
	if d, r, _ := evClassify(t, root, openIssues); d != dispDispatch {
		t.Fatalf("got %v %q; want DISPATCH (no live verdict)", d, r)
	}
}

// evReceiptRoot lands a FAIL Evidence and its wake receipt together, the way deskevidence lands
// them: the receipt is built over the brief exactly as landed, blocker #100 open.
func evReceiptRoot(t *testing.T) (string, map[string]string) {
	t.Helper()
	brief := evBrief(evOfflineRow, "| 1 | FAIL: exit 1 |\n\n**VERIFY: FAIL** — 2026-12-01, filed #100\n")
	root := evRoot(t, brief)
	line := `{"ts":"2026-12-01T00:00:00Z","brief":"example-stream/01","outcome":"verify-fail","sha":"0000abc",` +
		`"blocker_kind":"implementation","blocker_ref":"#100"}`
	out, err := deskkit.BuildOutcomeRecord([]byte(line), deskkit.OutcomeReceiptInput{
		BriefPath: evBriefPath, LandedBrief: []byte(brief), ToolVersion: deskkit.ReleaseTagOrDev(), Repo: "example-org/tracker",
	}, mapTree{evBriefPath: brief, "pkg/x.go": "package x\n"})
	if err != nil {
		t.Fatalf("BuildOutcomeRecord: %v", err)
	}
	rec, ok := deskkit.ParseWakeReceipt(out)
	if !ok || !rec.Complete() {
		t.Fatalf("writer output is not a complete receipt: %s", out)
	}
	writeReceipts(t, root, rec)
	return root, rec.Inputs
}

func evRewriteBrief(t *testing.T, root string, edit func(string) string) {
	t.Helper()
	p := filepath.Join(root, evBriefPath)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	next := edit(string(b))
	if next == string(b) {
		t.Fatal("edit changed nothing")
	}
	if err := os.WriteFile(p, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
}

var evOpen100 = refIssues{"example-org/tracker#100": deskkit.BlockerOpen}

// Control for the inference: the receipt landed WITH its Evidence holds — the landing itself
// does not wake it (both are hashed at the same bytes).
func TestEvReceiptLandedHolds(t *testing.T) {
	root, _ := evReceiptRoot(t)
	d, r, p := evClassify(t, root, evOpen100)
	if d != dispWaitReceipt {
		t.Fatalf("got %v %q (wake %q); want WAIT on open #100", d, r, p["wake_reason"])
	}
}

// regression: evidence-verdict held state (an Evidence-only append woke the receipt)
func TestEvEvidenceAppendHolds(t *testing.T) {
	root, _ := evReceiptRoot(t)
	evRewriteBrief(t, root, func(s string) string {
		return s + "\n| 1 | could-not-check: second runner offline |\n\n**VERIFY: FAIL** — 2026-12-02, unchanged, still #100\n"
	})
	d, r, p := evClassify(t, root, evOpen100)
	if d != dispWaitReceipt {
		t.Fatalf("Evidence-only append: got %v %q (wake %q); want WAIT — the brief's own Evidence is not a receipt input", d, r, p["wake_reason"])
	}
}

// A Verify-table edit still wakes the receipt: everything in the brief but its Evidence is hashed.
func TestEvVerifyEditFires(t *testing.T) {
	root, _ := evReceiptRoot(t)
	evRewriteBrief(t, root, func(s string) string {
		return strings.Replace(s, "`go test -run T1` | exit 0", "`go test -run T1 -count=1` | exit 0", 1)
	})
	d, r, p := evClassify(t, root, evOpen100)
	if d != dispDispatch || !strings.Contains(p["wake_reason"], "inputs changed: "+evBriefPath) {
		t.Fatalf("Verify edit: got %v %q (wake %q); want DISPATCH on the changed brief", d, r, p["wake_reason"])
	}
}
