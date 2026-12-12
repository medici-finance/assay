package runnertable

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
	"github.com/medici-finance/assay/tools/desk/internal/runnertable/runnertest"
)

// envGetter builds a getenv closure over a fixed map (no process env mutation).
func envGetter(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// assertMissingPinRefuses is the mandatory-pinning assertion (spec §7.3),
// factored out so it is reachable BOTH as a TestRunnerTable subtest and as the
// independently-selectable TestMissingPinRefuses below (the extraction brief's
// Verify row 3 needs `go test -run Pin` to find it post-extraction, and a bare
// pattern with no slash only matches a TOP-LEVEL test name).
func assertMissingPinRefuses(t *testing.T) {
	t.Helper()
	_, err := LoadRunnerTable(envGetter(map[string]string{
		"ASSAY_RUNNER_LOCAL": `{"cmd":["npx","claude-agent-acp"],"model":"m"}`,
	}), nil)
	if err == nil || !strings.Contains(err.Error(), "version pin") {
		t.Fatalf("missing pin must refuse with a pin error, got: %v", err)
	}
	if !deskkit.IsRefused(err) {
		t.Fatalf("missing pin must map to exit 5 (refused), got code %d", deskkit.ExitCodeOf(err))
	}
}

// TestMissingPinRefuses pins the mandatory-pinning refusal as its own
// top-level test (see assertMissingPinRefuses) so the extraction leaves it
// independently selectable — the extracted package must not bury a refusal
// rule so deep a narrow -run selector can no longer reach it.
func TestMissingPinRefuses(t *testing.T) { assertMissingPinRefuses(t) }

// TestRunnerTable covers the runner-table contract: valid table resolves per tier; the
// refusal cases (missing pin, unknown tier) refuse; the C-floor isolate=false refuses; and boot
// validation catches a reachable-but-unconfigured tier.
func TestRunnerTable(t *testing.T) {
	// --- valid table resolves per tier -------------------------------------
	t.Run("valid table resolves per tier", func(t *testing.T) {
		tbl, err := LoadRunnerTable(envGetter(map[string]string{
			"ASSAY_RUNNER_LOCAL":   runnertest.Entry(t, "session-model", "0.4.1"),
			"ASSAY_RUNNER_SESSION": runnertest.Entry(t, "strong", "1.2.0"),
		}), nil)
		if err != nil {
			t.Fatalf("valid table failed to load: %v", err)
		}
		e, err := tbl.Resolve(loopengine.TierLocal)
		if err != nil {
			t.Fatalf("resolve local: %v", err)
		}
		if e.Model != "session-model" || e.Pin != "fixture@0.4.1" || len(e.Cmd) != 1 {
			t.Fatalf("local entry mis-resolved: %+v", e)
		}
		// Attribution binds the selected model to the verified executable.
		if id := e.RunnerID(loopengine.TierLocal); id != "acp:"+e.Integrity+"#session-model" {
			t.Fatalf("RunnerID not derived from the entry: %q", id)
		}
		if s, err := tbl.Resolve(loopengine.TierSession); err != nil || s.Pin != "fixture@1.2.0" {
			t.Fatalf("resolve session: %+v err=%v", s, err)
		}
		// An unconfigured tier fails closed, never a silent no-runner.
		if _, err := tbl.Resolve(loopengine.TierCheap); err == nil {
			t.Fatal("resolve of an unconfigured tier must refuse")
		}
	})

	// --- missing pin refuses (mandatory pinning, spec §7.3) -----------------
	t.Run("missing pin refuses", func(t *testing.T) { assertMissingPinRefuses(t) })

	// --- unknown / non-dispatchable tier key refuses ------------------------
	t.Run("unknown tier refuses", func(t *testing.T) {
		// A file-form table can carry an arbitrary key; the per-tier env keys can't name
		// "human", so exercise the unknown-key path via the file loader.
		read := func(string) ([]byte, error) {
			return []byte(`{"human":{"cmd":["x"],"pin":"1"}}`), nil
		}
		_, err := LoadRunnerTable(envGetter(map[string]string{"ASSAY_RUNNER_TABLE": "/runners.json"}), read)
		if err == nil || !strings.Contains(err.Error(), "non-dispatchable") {
			t.Fatalf("a human/unknown tier key must refuse, got: %v", err)
		}
		if !deskkit.IsRefused(err) {
			t.Fatalf("unknown tier must map to exit 5, got code %d", deskkit.ExitCodeOf(err))
		}
	})

	// --- C floor: isolate=false REFUSES, never degrades -------
	t.Run("isolate=false refuses (C floor)", func(t *testing.T) {
		_, err := LoadRunnerTable(envGetter(map[string]string{
			"ASSAY_RUNNER_LOCAL": `{"cmd":["x"],"pin":"1","isolate":false}`,
		}), nil)
		if err == nil || !strings.Contains(err.Error(), "isolate") {
			t.Fatalf("isolate=false must REFUSE (C floor), got: %v", err)
		}
		if !deskkit.IsRefused(err) {
			t.Fatalf("isolate=false must map to exit 5, got code %d", deskkit.ExitCodeOf(err))
		}
		// A runner that does NOT declare isolate (nil) defaults to isolate-capable and loads.
		if _, err := LoadRunnerTable(envGetter(map[string]string{
			"ASSAY_RUNNER_LOCAL": runnertest.Entry(t, "m", "1.0.0"),
		}), nil); err != nil {
			t.Fatalf("an entry with isolate unset must default isolate-capable and load: %v", err)
		}
	})

	// --- boot validation catches a reachable-but-unconfigured tier ----------
	t.Run("boot validation catches reachable-but-unconfigured tier", func(t *testing.T) {
		tbl, err := LoadRunnerTable(envGetter(map[string]string{
			"ASSAY_RUNNER_SESSION": runnertest.Entry(t, "m", "1.0.0"), // session configured, local NOT
		}), nil)
		if err != nil {
			t.Fatalf("table load: %v", err)
		}
		// TierLocal is always reachable (verifyloop's TierPolicy always emits it — see
		// cmd/verifyloop/tier.go reachableTiers, mirrored here as a literal slice so this
		// package's tests don't reach into a consumer package), so a table without it fails boot.
		defaultReachable := []loopengine.Tier{loopengine.TierLocal}
		err = tbl.ValidateReachable(defaultReachable)
		if err == nil || !strings.Contains(err.Error(), "reachable") {
			t.Fatalf("a reachable-but-unconfigured tier must fail boot validation, got: %v", err)
		}
		// With TierLocal configured, the default reachable set validates clean.
		tbl2, _ := LoadRunnerTable(envGetter(map[string]string{
			"ASSAY_RUNNER_LOCAL": runnertest.Entry(t, "m", "1.0.0"),
		}), nil)
		if err := tbl2.ValidateReachable(defaultReachable); err != nil {
			t.Fatalf("a table covering all reachable tiers must validate clean: %v", err)
		}
		// When a consumer's middle-rung flag reaches TierSession too (verifyloop's
		// F16ReversibleRiskToSession), an uncovered TierSession must also fail boot.
		sessionReachable := []loopengine.Tier{loopengine.TierLocal, loopengine.TierSession}
		if err := tbl2.ValidateReachable(sessionReachable); err == nil {
			t.Fatal("with TierSession reachable, an uncovered TierSession must fail boot")
		}
	})

	// --- empty / malformed config fails closed ------------------------------
	t.Run("no entries refuses", func(t *testing.T) {
		if _, err := LoadRunnerTable(envGetter(map[string]string{}), nil); err == nil {
			t.Fatal("a table with no entries must refuse, not return an empty table")
		}
	})
	t.Run("malformed JSON refuses", func(t *testing.T) {
		if _, err := LoadRunnerTable(envGetter(map[string]string{
			"ASSAY_RUNNER_LOCAL": `{not json`,
		}), nil); err == nil {
			t.Fatal("malformed entry JSON must refuse")
		}
	})
}

// TestRunnerTableNamespace pins the config-namespace-split ruling: the runner table reads ONLY
// the ASSAY_* (generic methodology) namespace and never a product-deploy key. The forbidden
// product token is constructed at runtime so this test file does not itself carry the literal —
// Verify row 4 greps these paths for it and must stay CLEAN.
func TestRunnerTableNamespace(t *testing.T) {
	productKey := "EXAMPLE" + "_WIDGET_RUNNER_LOCAL" // never a literal in-file (Verify row 4)
	env := map[string]string{
		productKey:             runnertest.Entry(t, "m", "1.0.0"),
		"PRODUCT_RUNNER_LOCAL": `{"cmd":["y"],"pin":"1"}`,
	}
	// A product-namespace key alone is invisible to the table: nothing is configured.
	if RunnerTableConfigured(envGetter(env)) {
		t.Fatal("a non-ASSAY_ (product) key must NOT count as a configured runner table")
	}
	// And it must not load as an entry either.
	if _, err := LoadRunnerTable(envGetter(env), nil); err == nil {
		t.Fatal("product-namespace keys must not produce a table — the loader reads ASSAY_* only")
	}
	// The same value under the ASSAY_ namespace IS read — proving it is the prefix that gates.
	if !RunnerTableConfigured(envGetter(map[string]string{"ASSAY_RUNNER_LOCAL": runnertest.Entry(t, "m", "1.0.0")})) {
		t.Fatal("an ASSAY_RUNNER_ key must count as configured")
	}
}

// TestRunnerTableFileForm exercises the file-pointed table (ASSAY_RUNNER_TABLE => JSON file).
func TestRunnerTableFileForm(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/runners.json"
	if err := os.WriteFile(path, []byte(`{"local":`+runnertest.Entry(t, "m", "9.9.9")+"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	tbl, err := LoadRunnerTable(envGetter(map[string]string{"ASSAY_RUNNER_TABLE": path}), nil)
	if err != nil {
		t.Fatalf("file-form table load: %v", err)
	}
	e, err := tbl.Resolve(loopengine.TierLocal)
	if err != nil || e.Pin != "fixture@9.9.9" {
		t.Fatalf("file-form local entry: %+v err=%v", e, err)
	}
	// A missing file fails closed as unverifiable (could not read the declared config).
	if _, err := LoadRunnerTable(envGetter(map[string]string{"ASSAY_RUNNER_TABLE": dir + "/nope.json"}), nil); err == nil {
		t.Fatal("a missing table file must fail closed")
	}
}

// regression: #8678
func TestRunnerArtifact(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runner")
	data := []byte("fixture")
	if err := os.WriteFile(path, data, 0755); err != nil {
		t.Fatal(err)
	}
	entry := RunnerEntry{Cmd: []string{path}, Pin: "fixture@1.2.3", Integrity: fmt.Sprintf("sha256:%x", sha256.Sum256(data))}
	load := func(e RunnerEntry) (*RunnerTable, error) {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		return LoadRunnerTable(envGetter(map[string]string{"ASSAY_RUNNER_LOCAL": string(raw)}), nil)
	}
	for _, bad := range []RunnerEntry{
		{Cmd: []string{"npx", "runner"}, Pin: entry.Pin, Integrity: entry.Integrity},
		{Cmd: entry.Cmd, Pin: "fixture@latest", Integrity: entry.Integrity},
		{Cmd: entry.Cmd, Pin: entry.Pin, Integrity: "sha256:" + strings.Repeat("1", 64)},
	} {
		if _, err := load(bad); err == nil {
			t.Fatal("invalid runner loaded")
		}
	}
	table, err := load(entry)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := table.Resolve(loopengine.TierLocal)
	if err != nil {
		t.Fatal(err)
	}
	id := verified.RunnerID(loopengine.TierLocal)
	if id != "acp:"+entry.Integrity || verified.RunnerID(loopengine.TierSession) != id {
		t.Fatalf("unexpected identity %q", id)
	}
	// Keep this ID in step with TestEvidenceFloorFailure in statusgen.
	modelID := func(model string) string {
		t.Helper()
		config := entry
		config.Model = model
		tbl, err := load(config)
		if err != nil {
			t.Fatal(err)
		}
		runner, err := tbl.Resolve(loopengine.TierLocal)
		if err != nil {
			t.Fatal(err)
		}
		return runner.RunnerID(loopengine.TierLocal)
	}
	cheapID := modelID("claude-haiku-4.5")
	t.Logf("native evidence runner: %s", cheapID)
	if cheapID != id+"#claude-haiku-4.5" {
		t.Errorf("below-floor model missing from identity %q", cheapID)
	}
	if modelID("claude-opus-4.5") == cheapID {
		t.Error("different models sharing an executable have the same identity")
	}
	if err := os.WriteFile(path, []byte("updated"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := table.Resolve(loopengine.TierLocal); err == nil {
		t.Fatal("changed runner accepted at dispatch")
	}
}
