package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// regression: #8722
func TestPlanTextFields(t *testing.T) {
	const raw = "café\nnext\tpart\r\u0085\u202e\u2028!"
	p := &planDoc{
		Multi: true, BaseQueue: "on",
		Roots: []planRoot{
			{Repo: raw, Path: raw, State: rootHealthy, Queue: basePartial, QueueReason: raw},
			{Repo: raw, Reason: raw, State: rootUnreadable},
			{Repo: raw, Path: raw, Reason: raw, State: rootSkipped},
		},
		Items: []planItem{
			{ID: raw, Kind: kindRefused, Reason: raw},
			{ID: raw, Kind: kindTierError, Reason: raw},
			{ID: raw, Kind: kindDispatch, Repo: raw, Root: raw, Tier: "local", Wake: raw, Invocation: raw, Prompt: "table\nrow"},
			{ID: raw, Kind: kindForEvidence, Tier: "local", Reason: raw},
		},
		bucketed: map[disposition][]bucketMember{dispWaitReceipt: {{ID: raw, Reason: raw}}},
	}
	before, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	out := captureStdout(t, func() { renderPlanText(p) })
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "next") || strings.ContainsAny(line, "\t\r\u0085\u202e\u2028") {
			t.Fatalf("plan value escaped its field: %q", line)
		}
	}
	for _, want := range []string{"-- root café", "=== DISPATCH café", "WAIT café", "table\nrow", "wake: café", "=== DISPATCH-FOR-EVIDENCE café"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	after, err := json.Marshal(p)
	if err != nil || string(before) != string(after) || p.Items[2].Invocation != raw {
		t.Fatal("rendering text changed the JSON plan or invocation")
	}
}

// regression: #8722
func TestPlanTextPromptFields(t *testing.T) {
	root := t.TempDir()
	writeFixtureStream(t, root, "sample", briefTable("01", "02"), map[string]string{
		"01": briefBody("no", "model", ""),
		"02": briefBody("no", "human", ""),
	})
	const raw = "abc\nnext\u202e"
	p, err := buildPlan(&VerifyLoop{Root: root, TargetSHA: raw}, planOpts{root: root, sha: raw})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 2 || !strings.Contains(p.Items[0].Prompt, raw) || !strings.Contains(p.Items[1].Prompt, raw) {
		t.Fatal("missing raw prompt")
	}
	out := captureStdout(t, func() { renderPlanText(p) })
	if strings.Contains(out, "\nnext") || strings.ContainsRune(out, '\u202e') || !strings.Contains(out, "\nBrief: ") {
		t.Fatal("prompt field changed the plan layout")
	}
	if !strings.Contains(out, "=== DISPATCH-FOR-EVIDENCE ") || strings.Count(out, `abc\nnext\u202E`) != 2 {
		t.Fatal("missing dispatch or evidence-only prompt fields")
	}
	if !strings.Contains(p.Items[0].Prompt, raw) || !strings.Contains(p.Items[1].Prompt, raw) {
		t.Fatal("structured prompt changed")
	}
}

// regression: #8722
func TestPlanTextTableFields(t *testing.T) {
	const table = "| # | Command | Expect |\n|---|---|---|\n| 1 | go test ./... | café\u202e |"
	it := loopengine.Item{BriefPath: "sample\nfile", Payload: map[string]string{"verify_table": table}}
	display, _ := it.ForPlanText("verify_table")
	out := renderDispatchPrompt(display, loopengine.TierLocal)
	if !strings.Contains(out, strings.Replace(table, "\u202e", `\u202E`, 1)) || !strings.Contains(out, `Brief: sample\nfile`) {
		t.Fatal("missing Verify rows or brief path")
	}
	if it.Payload["verify_table"] != table {
		t.Fatal("display changed Verify rows")
	}
}
