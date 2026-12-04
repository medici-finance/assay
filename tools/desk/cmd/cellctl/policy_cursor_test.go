package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Example Cursor model IDs only: placeholders shaped like exact IDs, never a real pin.
const (
	cursorTopModel = "example-cursor-top-1"
	cursorMidModel = "example-cursor-mid-1"
)

// cursorProvider is a complete policy provider entry for the cursor harness.
func cursorProvider(top, mid string) map[string]any {
	tier := func(model string) map[string]any {
		return map[string]any{"model": model, "effort": "default", "supported_efforts": []any{"default"}}
	}
	return map[string]any{"harness": "cursor", "tiers": map[string]any{
		"top": tier(top), "strong": tier(top), "mid": tier(mid), "fast": tier(mid),
	}}
}

func withCursorProvider(top, mid string) func(map[string]any) {
	return func(m map[string]any) {
		m["providers"].(map[string]any)["cursor"] = cursorProvider(top, mid)
	}
}

// cursorFixture is a house cell on the cursor harness with a stub `agent` on PATH.
func cursorFixture(t *testing.T) *policyFixture {
	t.Helper()
	f := newPolicyFixture(t, "2.1.278")
	if err := os.WriteFile(filepath.Join(f.binDir, "agent"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.cellDir, "cell.env")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, []byte("CELL_HARNESS=cursor\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

// regression: #8376
func TestCursorPolicyDeskLaunch(t *testing.T) {
	f := cursorFixture(t)
	f.rewritePolicy(t, withCursorProvider(cursorTopModel, cursorMidModel))
	r := f.dryRunDesk(t, "worker-desk")
	if r.code != 0 {
		t.Fatalf("policy-on cursor desk refused: %+v", r)
	}
	for _, want := range []string{"model=" + cursorMidModel + " (policy:", "effort=default", "provider=cursor", "harness=cursor"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("dry run missing %q: %s", want, r.stdout)
		}
	}
	// A requested model resolves inside the cursor provider's tiers, never verbatim.
	r = f.dryRunDesk(t, "worker-desk", "--model", "top")
	if r.code != 0 || !strings.Contains(r.stdout, "model="+cursorTopModel+" (override)") {
		t.Fatalf("tier request not resolved by policy: %+v", r)
	}
	r = f.dryRunDesk(t, "worker-desk", "--model", "some-unpinned-model")
	if r.code == 0 || !strings.Contains(r.stderr, "unmapped model") {
		t.Fatalf("unmapped cursor model accepted: %+v", r)
	}
}

// regression: #8376
func TestCursorPolicyUpLaunch(t *testing.T) {
	f := cursorFixture(t)
	f.rewritePolicy(t, withCursorProvider(cursorTopModel, cursorMidModel))
	if err := os.WriteFile(filepath.Join(f.binDir, "tmux"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := f.run(t, []string{"DRY_RUN=1"}, "up", "example", "--cockpit", "tmux", "--no-attach")
	if r.code != 0 || !strings.Contains(r.stdout, "role=worker-desk provider=cursor model="+cursorMidModel+" effort=default") {
		t.Fatalf("up did not launch cursor on the policy model: %+v", r)
	}
}

// regression: #8376
func TestCursorPolicyNoProvider(t *testing.T) {
	f := cursorFixture(t)
	// tmux is stubbed so `up` passes cockpit resolution on a host without it and reaches the
	// cursor-provider refusal this test is about.
	if err := os.WriteFile(filepath.Join(f.binDir, "tmux"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"desk", "example", "worker-desk"},
		{"desk", "example", "worker-desk", "--harness", "cursor"},
		{"up", "example", "--cockpit", "tmux", "--no-attach"},
	} {
		r := f.run(t, []string{"DRY_RUN=1"}, args...)
		if r.code == 0 || !strings.Contains(r.stderr, "no cursor provider") || strings.Contains(r.stdout, "[dry-run] cell=") {
			t.Fatalf("%v launched cursor with no cursor provider: %+v", args, r)
		}
	}
}

// regression: #8376
func TestCursorPolicyRefusesModels(t *testing.T) {
	for _, tc := range []struct{ name, model, want string }{
		{"denied", "claude-opus-5", "denied model"},
		{"deny-glob", "gateway/x-opus-5", "denied model"},
		{"floating", "example-cursor-latest", "floating aliases"},
		{"tier-alias", "sonnet", "floating aliases"},
		{"auto", "auto", "floating aliases"},
		{"bracket", "example[effort=high]", "invalid exact model ID"},
		{"context-suffix", "example-cursor-mid-1[1m]", "invalid exact model ID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeMutatedPolicy(t, withCursorProvider(cursorTopModel, tc.model))
			if _, err := loadModelPolicy(path); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("cursor model %q: got %v, want %q", tc.model, err, tc.want)
			}
		})
	}
}

// regression: #8376
func TestCursorPolicyResolve(t *testing.T) {
	m, err := loadModelPolicy(writeMutatedPolicy(t, withCursorProvider(cursorTopModel, cursorMidModel)))
	if err != nil {
		t.Fatal(err)
	}
	res, err := m.Resolve("worker-desk", "", "", "cursor")
	if err != nil {
		t.Fatal(err)
	}
	if res.Provider != "cursor" || res.Harness != "cursor" || res.Model != cursorMidModel || res.Effort != "default" {
		t.Fatalf("cursor resolution: %+v", res)
	}
	if res.ClaudeEnv != nil || res.CodexArgs != nil {
		t.Fatalf("cursor resolution carries another harness's launch config: %+v", res)
	}
	// The-desk is resolved too; the cursor harness never borrows a claude or codex provider.
	if _, err := m.Resolve("the-desk", "", "", "cursor"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ provider, harness string }{
		{"anthropic", "cursor"}, {"cursor", "claude"}, {"cursor", "codex"}, {"codex", "cursor"},
	} {
		if _, err := m.Resolve("worker-desk", tc.provider, "", tc.harness); err == nil || !strings.Contains(err.Error(), "disagrees") {
			t.Errorf("provider %s with harness %s: %v", tc.provider, tc.harness, err)
		}
	}
	// The pairing is by name both ways: a cursor harness under another name, or a
	// provider named cursor on another harness, is refused.
	for name, harness := range map[string]string{"other": "cursor", "cursor": "claude"} {
		path := writeMutatedPolicy(t, func(p map[string]any) {
			entry := cursorProvider(cursorTopModel, cursorMidModel)
			entry["harness"] = harness
			p["providers"].(map[string]any)[name] = entry
		})
		if _, err := loadModelPolicy(path); err == nil {
			t.Errorf("provider %s with harness %s accepted", name, harness)
		}
	}
}

// regression: #8376
func TestCursorSeedCatalog(t *testing.T) {
	policy, err := parseProviderCatalog(defaultProviders, "embedded providers.json", "")
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := policy.Providers["cursor"]; !ok || p.Harness != "cursor" {
		t.Fatalf("embedded catalog has no cursor provider: %+v", policy.Providers)
	}
	res, err := policy.Resolve("worker-desk", "", "", "cursor")
	if err != nil || res.Harness != "cursor" {
		t.Fatalf("embedded cursor provider does not resolve: %+v %v", res, err)
	}
}

// loadFixtureCell loads the fixture's cell in process, with no launch setting inherited
// from the test's own environment.
func loadFixtureCell(t *testing.T, f *policyFixture) *Cell {
	t.Helper()
	t.Setenv("CELLS_ROOT", f.cellsRoot)
	t.Setenv("HOME", f.cellDir)
	for _, k := range []string{"CELL_MODEL_POLICY", "CELL_HARNESS", "CELL_PROVIDER", "DRY_RUN"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	return loadCell("example")
}

// regression: F-c2
func TestCursorPolicyCycleHarness(t *testing.T) {
	f := cursorFixture(t)
	f.rewritePolicy(t, withCursorProvider(cursorTopModel, cursorMidModel))
	c := loadFixtureCell(t, f)
	for _, role := range c.Roles {
		if h, err := c.cycleHarness(role); err != nil || h != "cursor" {
			t.Errorf("cycle resolves %s on a cursor cell as %q (%v); desk and up launch it as cursor", role, h, err)
		}
	}
}

// regression: F-c2 (class: a cell-path Resolve that omits the cell's harness request)
func TestCursorPolicyShowRoutes(t *testing.T) {
	f := cursorFixture(t)
	f.rewritePolicy(t, withCursorProvider(cursorTopModel, cursorMidModel))
	r := f.run(t, nil, "show", "example")
	if r.code != 0 || strings.Count(r.stdout, "provider=cursor harness=cursor") != 5 || strings.Contains(r.stdout, "harness=claude") || strings.Contains(r.stdout, "harness=codex") {
		t.Fatalf("show resolves a cursor cell's roles off the cursor provider: %+v", r)
	}
}

// regression: F-c3
func TestCursorPolicyCheckProviders(t *testing.T) {
	f := cursorFixture(t)
	f.rewritePolicy(t, withCursorProvider(cursorTopModel, cursorMidModel))
	if err := os.WriteFile(filepath.Join(f.binDir, "tmux"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := f.run(t, nil, "check", "example")
	if !strings.Contains(r.stdout, "provider cursor uses native harness authentication") {
		t.Errorf("check does not report the cursor provider on a cursor cell:\n%s", r.stdout)
	}
	for _, unused := range []string{"provider anthropic", "provider codex", "provider glm"} {
		if strings.Contains(r.stdout, unused) {
			t.Errorf("check reports %q, which no window on a cursor cell uses:\n%s", unused, r.stdout)
		}
	}
	// A role context is checked against the harness the role launches on.
	f.declareRoleContext(t, map[string]any{"pr-review-desk": reviewRole()})
	r = f.run(t, nil, "check", "example")
	if !strings.Contains(r.stdout, "role context: pr-review-desk runs on cursor") {
		t.Errorf("check validates the role context against another harness on a cursor cell:\n%s", r.stdout)
	}
}

// regression: F-c3
func TestCursorPolicyClaudeCellRoute(t *testing.T) {
	f := newPolicyFixture(t, "2.1.278")
	for _, n := range []string{"agent", "tmux", "codex"} {
		if err := os.WriteFile(filepath.Join(f.binDir, n), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f.rewritePolicy(t, func(m map[string]any) {
		withCursorProvider(cursorTopModel, cursorMidModel)(m)
		m["roles"].(map[string]any)["worker-desk"] = map[string]any{"provider": "cursor", "tier": "mid"}
	})
	r := f.dryRunDesk(t, "worker-desk")
	for _, want := range []string{"model=" + cursorMidModel + " (policy:", "provider=cursor", "harness=cursor"} {
		if r.code != 0 || !strings.Contains(r.stdout, want) {
			t.Fatalf("claude cell routing worker-desk to cursor: missing %q: %+v", want, r)
		}
	}
	r = f.run(t, nil, "check", "example")
	if strings.Contains(r.stdout, "MISS  provider cursor") || !strings.Contains(r.stdout, "provider cursor uses native harness authentication") {
		t.Errorf("check treats the cursor provider as a credentialed endpoint:\n%s", r.stdout)
	}
}

// regression: F-c5
func TestCursorPolicyMixedRoutes(t *testing.T) {
	f := newPolicyFixture(t, "2.1.278")
	for _, n := range []string{"agent", "tmux", "codex"} {
		f.stub(t, n, "#!/bin/sh\nexit 0\n")
	}
	f.rewritePolicy(t, func(m map[string]any) {
		withCursorProvider(cursorTopModel, cursorMidModel)(m)
		roles := m["roles"].(map[string]any)
		roles["intake-desk"] = map[string]any{"provider": "codex", "tier": "mid"}
		roles["worker-desk"] = map[string]any{"provider": "cursor", "tier": "mid"}
		roles["verify-desk"] = map[string]any{"provider": "anthropic", "tier": "top"}
	})
	r := f.run(t, nil, "check", "example")
	if !strings.Contains(r.stdout, "codex on PATH") || strings.Contains(r.stdout, "codex harness preconditions") || strings.Contains(r.stdout, "CELL_HARNESS=cursor") {
		t.Errorf("a cursor route hides the codex route's preconditions:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "Cursor Agent (agent) on PATH") {
		t.Errorf("check runs no Cursor row for a role routed to cursor:\n%s", r.stdout)
	}
}

// regression: F-cursor-strong-note
func TestCursorPolicyStrongNote(t *testing.T) {
	m, err := loadModelPolicy(writeMutatedPolicy(t, withCursorProvider(cursorTopModel, cursorMidModel)))
	if err != nil {
		t.Fatal(err)
	}
	// The legacy setting names a model the policy denies; the policy must win.
	cell := &Cell{Env: envWith(map[string]string{"TIER_MODEL_TOP_CURSOR": "claude-opus-5"})}
	for _, role := range knownRoles {
		res, err := m.Resolve(role, "", "", "cursor")
		if err != nil {
			t.Fatal(err)
		}
		argv := cell.cursorLaunchArgv(role, res.Model, t.TempDir(), res)
		p := argv[len(argv)-1]
		if strings.Contains(p, "claude-opus-5") || !strings.Contains(p, `"`+cursorTopModel+`"`) {
			t.Errorf("%s boot prompt does not name the policy's cursor top tier: %q", role, p)
		}
	}
}
