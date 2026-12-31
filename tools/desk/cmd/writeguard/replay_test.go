package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// replayCall is one recorded hook call: the payload the harness sent, an id to report it
// by, what the answer must be ("refuse", "allow" or nothing), and any variables the
// session had. DESK_LOOP and DESK_SESSION default to a worker's.
type replayCall struct {
	ID        string            `json:"id"`
	Expect    string            `json:"expect"`
	Env       map[string]string `json:"env"`
	Cwd       string            `json:"cwd"`
	ToolName  string            `json:"tool_name"`
	ToolInput json.RawMessage   `json:"tool_input"`
}

// replay judges c as the hook would, and runs nothing. why says, for a credential
// refusal, whether the text is no cleared shape ("shape") or something the shape depends
// on did not hold on this machine ("needs").
func replay(t *testing.T, c replayCall) (decision, rule, why string) {
	t.Helper()
	env := map[string]string{"DESK_LOOP": "worker-desk", "DESK_SESSION": "replay", "CLAUDE_PROJECT_DIR": c.Cwd}
	for k, v := range c.Env {
		env[k] = v
	}
	for k, v := range env {
		old, had := os.LookupEnv(k)
		if err := os.Setenv(k, v); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if had {
				_ = os.Setenv(k, old)
			} else {
				_ = os.Unsetenv(k)
			}
		}()
	}
	b, err := json.Marshal(map[string]any{"cwd": c.Cwd, "tool_name": c.ToolName, "tool_input": c.ToolInput})
	if err != nil {
		t.Fatal(err)
	}
	v, err := run(strings.NewReader(string(b)))
	switch {
	case err != nil:
		return "no-decision", "", "" // the harness goes on, as for an allowed call
	case !v.Block:
		return "allow", "", ""
	}
	if v.Rule == ruleForgeCredential {
		var in bashToolInput
		_ = json.Unmarshal(c.ToolInput, &in)
		why = "shape"
		if _, ok := classifyCall(c.ToolName, in.Command, c.Cwd).cl.ForgeClearing(); ok {
			why = "needs"
		}
	}
	return "refuse", v.Rule, why
}

// TestReplayRecordedCalls judges recorded calls offline. WRITEGUARD_REPLAY names a file
// with one replayCall in JSON per line. It writes no ledger or performance row, and
// reports a call by its id alone; WRITEGUARD_REPLAY_OUT names a file for one
// tab-separated row per call. docs/write-policy.md says how to run it.
func TestReplayRecordedCalls(t *testing.T) {
	name := os.Getenv("WRITEGUARD_REPLAY")
	if name == "" {
		t.Skip("WRITEGUARD_REPLAY names no file of recorded calls")
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	deskkit.SetToolClass(deskkit.ClassForTool(false))
	var rows strings.Builder
	counts, lines := map[string]int{}, 0
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 16<<20)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		lines++
		var c replayCall
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil || c.ToolName == "" {
			t.Fatalf("line %d is not a recorded call", lines)
		}
		if c.ID == "" {
			c.ID = fmt.Sprintf("line-%d", lines)
		}
		d, rule, why := replay(t, c)
		fmt.Fprintf(&rows, "%s\t%s\t%s\t%s\t%s\n", c.ID, c.Expect, d, rule, why)
		counts[strings.TrimSpace(fmt.Sprintf("expect=%s got=%s %s %s", c.Expect, d, rule, why))]++
		if c.Expect == "refuse" && d != "refuse" || c.Expect == "allow" && d == "refuse" {
			t.Errorf("%s: want %s, got %s %s", c.ID, c.Expect, d, rule)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("WRITEGUARD_REPLAY_OUT"); out != "" {
		if err := os.WriteFile(out, []byte(rows.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("%6d %s", counts[k], k)
	}
	t.Logf("%6d calls", lines)
}

func TestReplayJudgesLikeTheHook(t *testing.T) {
	home, wt := clearingHome(t)
	call := func(cmd string) replayCall {
		b, _ := json.Marshal(ambientBash(cmd))
		return replayCall{Cwd: wt, ToolName: "Bash", ToolInput: b}
	}
	for cmd, want := range map[string]string{
		"gh auth token":           "refuse forge-credential shape",
		"grep -n token notes.md":  "allow",
		"echo ok":                 "allow",
		"grep token ../elsewhere": "allow",
		`T=$(desktoken worker --repo o/r); GH_TOKEN=$(cat "$T") gh api x; echo token`: "refuse forge-credential needs",
	} {
		d, rule, why := replay(t, call(cmd))
		if got := strings.TrimSpace(d + " " + rule + " " + why); got != want {
			t.Errorf("%s: got %q, want %q", cmd, got, want)
		}
	}
	if _, err := os.Stat(home + "/.config/assay/audit.jsonl"); !os.IsNotExist(err) {
		t.Errorf("a replay wrote to the ledger (stat: %v)", err)
	}
}
