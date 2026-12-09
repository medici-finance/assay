package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/consumerreceipt"
)

// handoffedge_test.go — the handoff edge as the board, the drive frontier, the
// flow report and the lint read it (graph-execution/45, Verify rows 3, 5, 7).

const (
	hxDigest  = "cr1-0123456789abcdef01234567"
	hxLanding = "1111111111111111111111111111111111111111"
)

// hxBrief renders one fixture brief. extra is spliced into the frontmatter.
func hxBrief(stream, num, schema, depends, extra string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\n")
	switch schema {
	case "brief-v4":
		fmt.Fprintf(&b, "brief: assay:assay:%s:b-%s\n", stream, num)
	default:
		fmt.Fprintf(&b, "brief: assay:assay:%s:%s\n", stream, num)
	}
	fmt.Fprintf(&b, "title: \"Fixture brief %s\"\nwhy: \"Fixture only.\"\nwave: 0\n", num)
	fmt.Fprintf(&b, "depends: [%s]\nunblocks: []\neffort: S\ngate: model\n", depends)
	fmt.Fprintf(&b, "risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: %s\n", schema)
	switch schema {
	case "brief-v3":
		fmt.Fprintf(&b, "version: 1\nid: 00000000-0000-4000-8000-0000000045%s\n", num)
		fmt.Fprintf(&b, "exec-tier: any\nexec-tier-why: \"Fixture.\"\ndomain: clear\noutcome: none\n")
	case "brief-v4":
		fmt.Fprintf(&b, "version: 1\nid: 00000000-0000-4000-8000-0000000045%s\n", num)
		fmt.Fprintf(&b, "reader-requirements:\n  schema: reader-requirements-v1\n  required:\n    - operation: syntax\n      schemas: [brief-v4]\n      semantics: []\n")
	}
	b.WriteString(extra)
	fmt.Fprintf(&b, "authored: 2026-12-04 fixture\nsources: [\"fixture: graph-execution/45\"]\n---\n\n")
	fmt.Fprintf(&b, "# Brief %s — fixture\n\n## Context\nfiles:\nfacts:\n- nothing\n\n## Task\n1. Nothing.\n\n", num)
	fmt.Fprintf(&b, "## Verify\n| # | Command | Expect |\n|---|---------|--------|\n| 1 | `true` | exit 0 |\n")
	return b.String()
}

// hxHandoffs is a producer `handoffs:` block naming each consumer with contract 1.
func hxHandoffs(consumers ...string) string {
	if len(consumers) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("handoffs:\n")
	for _, c := range consumers {
		fmt.Fprintf(&b, "  - consumer: %s\n    needs: the producer's landed interface\n    contract: 1\n", c)
	}
	return b.String()
}

type hxRow struct{ num, status, depends, extra string }

// hxTree writes stream hx with the given briefs under schema and returns the root.
func hxTree(t *testing.T, schema string, rows ...hxRow) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "hx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var tbl strings.Builder
	tbl.WriteString("| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|-------|------|--------|--------|----------|----------|\n")
	for _, r := range rows {
		name := "brief-" + r.num + "-b" + r.num + ".md"
		fmt.Fprintf(&tbl, "| %s | [Fixture brief %s](%s) | 0 | S | %s | — | — |\n", r.num, r.num, name, r.status)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(hxBrief("hx", r.num, schema, r.depends, r.extra)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	registry := "schema: graph-repos-v1\ncell: assay\nrepos:\n  assay: {cell: assay, repo: example-org/example-app}\n"
	if err := os.WriteFile(filepath.Join(root, "docs", "streams", "graph-repos.yaml"), []byte(registry), 0o644); err != nil {
		t.Fatal(err)
	}
	readme := "---\nstream: hx\nrepo: example-org/example-app\nstatus: active\npriority: P2\ntrack: platform\n---\n\n# hx — handoff fixture\n\n" + tbl.String()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func hxLoad(t *testing.T, root string) []*Stream {
	t.Helper()
	streams, _, err := loadHydratedStreams(root)
	if err != nil {
		t.Fatal(err)
	}
	return streams
}

// useDeriver installs a fake receipt deriver for the test; nil means offline.
func useDeriver(t *testing.T, d receiptDeriver) {
	t.Helper()
	prev := receiptDeriverForRun
	receiptDeriverForRun = d
	t.Cleanup(func() { receiptDeriverForRun = prev })
}

// validReceipt derives a valid receipt for every handoff it is asked about.
func validReceipt(s *Stream, producerNum, consumer string) consumerreceipt.Outcome {
	return consumerreceipt.Outcome{Receipt: &consumerreceipt.Receipt{
		Schema:   consumerreceipt.Schema,
		Producer: consumerreceipt.Producer{ID: s.Name + "/" + producerNum, Version: "1"},
		Consumer: consumerreceipt.Consumer{ID: consumer},
		Delivery: consumerreceipt.Delivery{PR: 7, LandingCommit: hxLanding},
		Contract: consumerreceipt.Contract{Row: "1", Result: "pass", Source: consumerreceipt.ContractSource},
		Digest:   hxDigest,
	}}
}

// hxEdgeRows is the row-3 fixture: producer hx/01 at implemented hands off to
// 02..05; 06 is a todo brief with no handoff; 08 depends on hx/01 without a
// handoff naming it.
func hxEdgeRows() []hxRow {
	return []hxRow{
		{"01", "implemented", "", hxHandoffs("hx/02", "hx/03", "hx/04", "hx/05")},
		{"02", "todo", `"hx/01"`, ""},
		{"03", "todo", `"hx/01", "hx/06"`, ""},
		{"04", "todo", `"hx/01"`, "gates:\n  - on: \"hx/01\"\n    type: ordering-gate\n    reason: \"hx/01 must be in force before hx/04 starts\"\n"},
		{"05", "todo", `"hx/01"`, "gates:\n  - on: \"#77\"\n    type: human-gate\n    reason: \"the driver decides on #77 before hx/05 starts\"\n"},
		{"06", "todo", "", ""},
		{"08", "todo", `"hx/01"`, ""},
	}
}

// TestEligibilityHandoffEdge is Verify row 3: a receipt satisfies the one
// depends: edge its handoff names, and nothing else.
// regression: graph-execution/45 — a receipt satisfies only the one depends: edge its handoff names
func TestEligibilityHandoffEdge(t *testing.T) {
	root := hxTree(t, "brief-v2", hxEdgeRows()...)

	t.Run("valid receipt satisfies only its edge", func(t *testing.T) {
		useDeriver(t, validReceipt)
		streams := hxLoad(t, root)
		elig := eligibilityForStreams(streams)

		// regression: an edge with a valid receipt observation is satisfied.
		e := elig["hx/02"]
		if e.Verdict != VerdictEligible || len(e.Holds) != 0 {
			t.Fatalf("hx/02 with a valid receipt: want eligible, got %s holds %+v", e.Verdict, e.Holds)
		}
		if len(e.Handoffs) != 1 || e.Handoffs[0].Digest != hxDigest || e.Handoffs[0].Landing != hxLanding {
			t.Fatalf("hx/02 handoff verdict: %+v", e.Handoffs)
		}
		// regression: an edge without a handoff still waits for verified.
		if e := elig["hx/08"]; e.Verdict != VerdictHeld || len(e.Holds) != 1 || e.Holds[0].Ref != "hx/01" || len(e.Handoffs) != 0 {
			t.Fatalf("hx/08 (no handoff names it): want held on hx/01 alone, got %s %+v handoffs %+v", e.Verdict, e.Holds, e.Handoffs)
		}
		// regression: a second unsatisfied edge still holds the consumer.
		if e := elig["hx/03"]; e.Verdict != VerdictHeld || len(e.Holds) != 1 || e.Holds[0].Ref != "hx/06" {
			t.Fatalf("hx/03 (second depends: on todo hx/06): want held on hx/06 alone, got %s %+v", e.Verdict, e.Holds)
		}
		// regression: a gates: entry on the same producer is never satisfied by a receipt.
		if e := elig["hx/04"]; e.Verdict != VerdictHeld || len(e.Holds) != 1 || e.Holds[0].Ref != "hx/01" || e.Holds[0].Type != "ordering-gate" {
			t.Fatalf("hx/04 (gates: on hx/01): want held by the gates: entry, got %s %+v", e.Verdict, e.Holds)
		}
		// regression: an undecided human gate still holds the consumer.
		if e := elig["hx/05"]; e.Verdict != VerdictHeld || len(e.Holds) != 1 || e.Holds[0].Type != "human-gate" {
			t.Fatalf("hx/05 (human-gate on #77): want held by the human gate, got %s %+v", e.Verdict, e.Holds)
		}

		// The drive frontier reads the same verdict.
		drive := Drive{Slug: "hx", Items: []DriveItem{{Kind: "stream", Ref: "hx"}}}
		front := map[string]FrontierItem{}
		for _, it := range driveFrontier(drive, streams, nil, time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)) {
			front[it.Ref] = it
		}
		for id, want := range map[string]string{"hx/02": fsReady, "hx/03": fsBlockedItem, "hx/04": fsBlockedItem, "hx/05": fsBlockedItem, "hx/08": fsBlockedItem} {
			if got := front[id].State; got != want {
				t.Errorf("frontier %s = %q, want %q (it must agree with the eligibility verdict)", id, got, want)
			}
		}

		// The flow reader: hx/02's lead-time clock starts at hx/01's delivery,
		// hx/08's still waits for hx/01's verified transition.
		via := receiptSatisfiedDeps(streams)
		if !via["hx/02"]["hx/01"] || via["hx/08"]["hx/01"] || via["hx/04"]["hx/01"] != true {
			// hx/04's depends: edge IS receipt-satisfied; its gates: entry holds it.
			t.Fatalf("receipt-satisfied deps: %+v", via)
		}
		history := []HistoryEntry{
			{Ts: "2026-12-01T10:00:00Z", Brief: "hx/01", From: "todo", To: "in-progress"},
			{Ts: "2026-12-02T10:00:00Z", Brief: "hx/01", From: "in-progress", To: "implemented"},
		}
		at, ok, why := eligibleAtVia(history, "hx/02", []string{"hx/01"}, via["hx/02"])
		if !ok || !at.Equal(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)) {
			t.Fatalf("flow eligibleAt hx/02: %v %v %s, want the delivery instant", at, ok, why)
		}
		if _, ok, _ := eligibleAtVia(history, "hx/08", []string{"hx/01"}, via["hx/08"]); ok {
			t.Fatal("flow eligibleAt hx/08: an edge without a handoff must still wait for verified")
		}
	})

	t.Run("no observation is could-not-check", func(t *testing.T) {
		useDeriver(t, nil)
		streams := hxLoad(t, root)
		e := eligibilityForStreams(streams)["hx/02"]
		if e.Verdict != VerdictHeld || len(e.Holds) != 1 {
			t.Fatalf("hx/02 offline: want held, got %s %+v", e.Verdict, e.Holds)
		}
		h := e.Holds[0]
		if h.State != StateCouldNotCheck || h.Reason != "receipt-unavailable-offline" || h.Hold != "" {
			t.Fatalf("hx/02 offline hold: %+v, want could-not-check receipt-unavailable-offline with no hold code", h)
		}
		if receiptSatisfiedDeps(streams)["hx/02"]["hx/01"] {
			t.Fatal("flow: an offline edge must not be read as receipt-satisfied")
		}
	})

	t.Run("a hold carries its code and owner", func(t *testing.T) {
		useDeriver(t, func(*Stream, string, string) consumerreceipt.Outcome {
			return consumerreceipt.Outcome{Hold: "awaiting-contract-run", Why: "no verifier row"}
		})
		streams := hxLoad(t, root)
		e := eligibilityForStreams(streams)["hx/02"]
		if e.Verdict != VerdictHeld || len(e.Holds) != 1 || e.Holds[0].Hold != "awaiting-contract-run" || e.Holds[0].Owner != "verifier" {
			t.Fatalf("hx/02 held: %s %+v", e.Verdict, e.Holds)
		}
		drive := Drive{Slug: "hx", Items: []DriveItem{{Kind: "brief", Ref: "hx/02"}}}
		items := driveFrontier(drive, streams, nil, time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
		if len(items) != 1 || items[0].State != fsBlockedItem || items[0].Hold != "awaiting-contract-run" {
			t.Fatalf("frontier hx/02: %+v", items)
		}
	})
}

// hxWaitRows is the row-5 fixture: one consumer admitted, one held, one
// offline-free tree variant without handoffs.
func hxWaitRows(handoffs bool) []hxRow {
	h := ""
	if handoffs {
		h = hxHandoffs("hx/02", "hx/03")
	}
	return []hxRow{
		{"01", "implemented", "", h},
		{"02", "todo", `"hx/01"`, ""},
		{"03", "todo", `"hx/01"`, ""},
	}
}

const deliveryWaitsGolden = "testdata/delivery_waits_board_golden.md"

// boardOf renders the full board for streams.
func boardOf(streams []*Stream) string {
	return emit(streams, nil, nextUp(streams, ClaimView{}, nil), nil, nil, IntakeAlarmResult{}, nil, "")
}

// TestBoardDeliveryWaits is Verify row 5: the board renders each handoff edge
// with its receipt or its hold, and a tree without handoffs renders
// byte-identically whether receipts are derived or not.
// STATUSGEN_UPDATE_GOLDEN=1 rewrites the golden after an intended change.
// regression: graph-execution/45 — the delivery-wait section renders only when a handoff exists
func TestBoardDeliveryWaits(t *testing.T) {
	t.Run("golden", func(t *testing.T) {
		useDeriver(t, func(s *Stream, num, consumer string) consumerreceipt.Outcome {
			if consumer == "hx/03" {
				return consumerreceipt.Outcome{Hold: "receipt-stale", Why: "a later delivery landed"}
			}
			return validReceipt(s, num, consumer)
		})
		got := boardOf(hxLoad(t, hxTree(t, "brief-v2", hxWaitRows(true)...)))
		if os.Getenv("STATUSGEN_UPDATE_GOLDEN") == "1" {
			if err := os.WriteFile(deliveryWaitsGolden, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(deliveryWaitsGolden)
		if err != nil {
			t.Fatalf("read golden: %v", err)
		}
		if got != string(want) {
			t.Errorf("board differs from %s (STATUSGEN_UPDATE_GOLDEN=1 to rewrite after an intended change):\n--- got\n%s\n--- want\n%s", deliveryWaitsGolden, got, want)
		}
		for _, s := range []string{
			"## Waiting on a delivery",
			"| hx/02 | hx/01 | receipt `" + hxDigest + "` @ `1111111` (row 1 pass) |",
			"| hx/03 | hx/01 | `receipt-stale` | producer |",
			"[receipt " + hxDigest + "]",
		} {
			if !strings.Contains(got, s) {
				t.Errorf("board lacks %q", s)
			}
		}
	})

	t.Run("no handoffs is byte-identical", func(t *testing.T) {
		root := hxTree(t, "brief-v2", hxWaitRows(false)...)
		useDeriver(t, nil)
		offline := boardOf(hxLoad(t, root))
		useDeriver(t, func(*Stream, string, string) consumerreceipt.Outcome {
			t.Fatal("no brief declares handoffs: — no receipt may be derived")
			return consumerreceipt.Outcome{}
		})
		online := boardOf(hxLoad(t, root))
		if offline != online {
			t.Fatalf("a tree without handoffs must render byte-identically:\n--- offline\n%s\n--- with receipts\n%s", offline, online)
		}
		if strings.Contains(online, "Waiting on a delivery") || strings.Contains(online, "[receipt ") {
			t.Fatal("a tree without handoffs must carry no delivery section or receipt marker")
		}
	})
}

// hxLint returns the --lint problems for a tree.
func hxLint(t *testing.T, root string) []string {
	t.Helper()
	streams, _, err := loadStreams(root)
	if err != nil {
		t.Fatal(err)
	}
	attachPlaceholders(streams)
	problems, _ := checkBriefFilesMode(streams, streams, false)
	return problems
}

func hxHandoffProblems(problems []string) []string {
	var out []string
	for _, p := range problems {
		if strings.Contains(p, "handoffs") {
			out = append(out, p)
		}
	}
	return out
}

// TestLintHandoffs is Verify row 7: each malformed handoff is one PROBLEM, a
// valid entry is clean under brief-v2, v3 and v4, and a tree without handoffs
// is unchanged.
// regression: graph-execution/45 — lint refuses a handoff the consumer does not depend on, or under brief-v1
func TestLintHandoffs(t *testing.T) {
	for _, schema := range []string{"brief-v2", "brief-v3", "brief-v4"} {
		t.Run("valid under "+schema, func(t *testing.T) {
			// regression: brief-v3 and brief-v4 inherit the key from brief-v2.
			root := hxTree(t, schema, hxWaitRows(true)...)
			if ps := hxLint(t, root); len(ps) != 0 {
				t.Fatalf("a valid handoff under %s must be clean, got:\n%s", schema, strings.Join(ps, "\n"))
			}
		})
	}

	t.Run("without handoffs unchanged", func(t *testing.T) {
		if ps := hxLint(t, hxTree(t, "brief-v2", hxWaitRows(false)...)); len(ps) != 0 {
			t.Fatalf("a tree without handoffs must be clean, got:\n%s", strings.Join(ps, "\n"))
		}
	})

	cases := []struct {
		name string
		rows []hxRow
		want string
	}{
		// regression: a consumer that does not depend on the producer.
		{"consumer does not depend on the producer", []hxRow{
			{"01", "implemented", "", hxHandoffs("hx/02")},
			{"02", "todo", "", ""},
		}, "does not list hx/01 in its depends:"},
		{"missing contract row", []hxRow{
			{"01", "implemented", "", "handoffs:\n  - consumer: hx/02\n    needs: the producer's landed interface\n    contract: 9\n"},
			{"02", "todo", `"hx/01"`, ""},
		}, `names contract row "9"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ps := hxHandoffProblems(hxLint(t, hxTree(t, "brief-v2", c.rows...)))
			if len(ps) != 1 || !strings.Contains(ps[0], c.want) {
				t.Fatalf("want exactly one handoffs PROBLEM containing %q, got:\n%s", c.want, strings.Join(ps, "\n"))
			}
		})
	}

	t.Run("handoffs under brief-v1", func(t *testing.T) {
		root := hxTree(t, "brief-v1", hxWaitRows(true)...)
		path := filepath.Join(root, "docs", "streams", "hx", "brief-01-b01.md")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, _, perr := parseBriefFileBytes(path, raw)
		if perr == nil || strings.Count(perr.Error(), "handoffs:") != 1 || !strings.Contains(perr.Error(), "needs schema brief-v2 or later") {
			t.Fatalf("handoffs: under brief-v1 must be one parse PROBLEM, got %v", perr)
		}
		found := 0
		for _, p := range hxLint(t, root) {
			if strings.Contains(p, "needs schema brief-v2 or later") {
				found++
			}
		}
		if found != 1 {
			t.Fatalf("the lint must report the brief-v1 handoffs: once, got %d", found)
		}
	})
}
