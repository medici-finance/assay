package contract

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The permission table covers exactly the roles topology.yaml declares, so a role added
// there is a red test here and not a silently stale table.
func TestPatternsRoleEffectPermissionsCoversTopologyRoles(t *testing.T) {
	raw, err := os.ReadFile("../../topology.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var topology struct{ Apps []struct{ Role string } }
	if err := yaml.Unmarshal(raw, &topology); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, a := range topology.Apps {
		want[a.Role] = true
	}
	got := map[string]bool{}
	for role := range patternRoleEffectPermissions {
		got[role] = true
	}
	if len(want) == 0 || !maps.Equal(got, want) {
		t.Errorf("the pattern lint knows roles %v, topology.yaml declares %v", got, want)
	}
}

// The embedded copy is the canonical schema, byte for byte.
func TestPatternsEmbeddedSchemaMatchesCommitted(t *testing.T) {
	canonical, err := os.ReadFile(filepath.Join("..", "..", "schemas", "workflow-pattern-v1.json"))
	if err != nil {
		t.Fatalf("reading canonical repo-root schema: %v", err)
	}
	if !bytes.Equal(canonical, embeddedPatternSchemaBytes()) {
		t.Error("workflow/contract/schemas/workflow-pattern-v1.json is not byte-identical to the canonical schemas/workflow-pattern-v1.json — re-copy the canonical artifact")
	}
}

// TestPatternsGoodFixturesLintClean is the positive control: both shipped
// patterns, copied as testdata fixtures, MUST lint clean — no schema violation
// and no MUST-rule violation.
func TestPatternsGoodFixturesLintClean(t *testing.T) {
	schema := mustParseEmbeddedPatternSchema(t)
	for _, name := range []string{"good-implementation-v1.yaml", "good-research-v1.yaml", "good-signal-example.yaml"} {
		path := filepath.Join("testdata", "patterns", name)
		state, violations := lintPatternFile(path, schema)
		if state != patternStateClean {
			t.Errorf("%s: want clean, got state=%d violations=%v", name, state, violations)
		}
	}
}

// The command accepts every pattern this repository ships.
func TestPatternsShippedPatternsLintClean(t *testing.T) {
	var stdout, stderr bytes.Buffer
	rc := Patterns([]string{"--lint", "--root", "../.."}, &stdout, &stderr)
	if rc != patternsExitClean {
		t.Errorf("want exit 0, got %d\nstdout:\n%s\nstderr:\n%s", rc, stdout.String(), stderr.String())
	}
}

// TestPatternsEffectExceedsRoleIsProblem. The fixture's
// `reviewer`-role `review` node declares a `push` effect; `push` is not among
// `reviewer`'s permitted effect kinds. The lint MUST exit 1, naming
// pattern-effect-exceeds-role, and MUST NOT report the fixture as clean.
func TestPatternsEffectExceedsRoleIsProblem(t *testing.T) {
	schema := mustParseEmbeddedPatternSchema(t)
	path := filepath.Join("testdata", "patterns", "bad-effect-exceeds-role.yaml")
	state, violations := lintPatternFile(path, schema)
	if state != patternStateFailed {
		t.Fatalf("want checked-failed, got state=%d violations=%v", state, violations)
	}
	if !anyContains(violations, rulePatternEffectExceedsRole) {
		t.Errorf("violations do not name %q:\n%s", rulePatternEffectExceedsRole, strings.Join(violations, "\n"))
	}
}

// TestPatternsEffectTargetNotOwnedIsProblem — the `bad-effect-target-not-owned.yaml`
// fixture: a non-`effect`-kind node declares an effect whose `target` is not
// among its own `outputs`. The lint MUST exit 1, naming
// pattern-effect-target-not-owned — and only that rule, never
// pattern-effect-exceeds-role (the fixture's effect kind IS permitted for its
// role; only the target-ownership check is meant to fire).
func TestPatternsEffectTargetNotOwnedIsProblem(t *testing.T) {
	schema := mustParseEmbeddedPatternSchema(t)
	path := filepath.Join("testdata", "patterns", "bad-effect-target-not-owned.yaml")
	state, violations := lintPatternFile(path, schema)
	if state != patternStateFailed {
		t.Fatalf("want checked-failed, got state=%d violations=%v", state, violations)
	}
	if !anyContains(violations, rulePatternEffectTargetUnowned) {
		t.Errorf("violations do not name %q:\n%s", rulePatternEffectTargetUnowned, strings.Join(violations, "\n"))
	}
	if anyContains(violations, rulePatternEffectExceedsRole) {
		t.Errorf("fixture unexpectedly also tripped %q — it should trip only %q:\n%s",
			rulePatternEffectExceedsRole, rulePatternEffectTargetUnowned, strings.Join(violations, "\n"))
	}
}

// TestPatternsReviewSameRoleIsProblem. The fixture's `review`
// node (evidence kind: review) has the same role as `implement`, which produced
// its input. The lint MUST exit 1, naming pattern-review-same-role — the
// implementer<->reviewer separation is machine-checked in the pattern.
func TestPatternsReviewSameRoleIsProblem(t *testing.T) {
	schema := mustParseEmbeddedPatternSchema(t)
	path := filepath.Join("testdata", "patterns", "bad-review-same-role.yaml")
	state, violations := lintPatternFile(path, schema)
	if state != patternStateFailed {
		t.Fatalf("want checked-failed, got state=%d violations=%v", state, violations)
	}
	if !anyContains(violations, rulePatternReviewSameRole) {
		t.Errorf("violations do not name %q:\n%s", rulePatternReviewSameRole, strings.Join(violations, "\n"))
	}
}

// TestPatternsJoinNotCheckIsProblem — the `bad-join-not-check.yaml` fixture:
// `join` names a `decision`-kind node. The lint MUST exit 1, naming
// pattern-join-not-check.
func TestPatternsJoinNotCheckIsProblem(t *testing.T) {
	schema := mustParseEmbeddedPatternSchema(t)
	path := filepath.Join("testdata", "patterns", "bad-join-not-check.yaml")
	state, violations := lintPatternFile(path, schema)
	if state != patternStateFailed {
		t.Fatalf("want checked-failed, got state=%d violations=%v", state, violations)
	}
	if !anyContains(violations, rulePatternJoinNotCheck) {
		t.Errorf("violations do not name %q:\n%s", rulePatternJoinNotCheck, strings.Join(violations, "\n"))
	}
}

// TestPatternsRiskInputMissingVerdictIsProblem — the
// `bad-risk-input-missing-verdict.yaml` fixture: `risk-input` omits `human`. The
// lint MUST exit 1, naming pattern-risk-input-missing-verdict.
func TestPatternsRiskInputMissingVerdictIsProblem(t *testing.T) {
	schema := mustParseEmbeddedPatternSchema(t)
	path := filepath.Join("testdata", "patterns", "bad-risk-input-missing-verdict.yaml")
	state, violations := lintPatternFile(path, schema)
	if state != patternStateFailed {
		t.Fatalf("want checked-failed, got state=%d violations=%v", state, violations)
	}
	if !anyContains(violations, rulePatternRiskInputMissing) {
		t.Errorf("violations do not name %q:\n%s", rulePatternRiskInputMissing, strings.Join(violations, "\n"))
	}
}

// TestPatternsLintReportsCouldNotCheckOnMissingRoot is the three-state control: a
// --root with no spec/workflow-patterns directory is could-not-check, never a
// silent clean pass.
func TestPatternsLintReportsCouldNotCheckOnMissingRoot(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	rc := Patterns([]string{"--lint", "--root", dir}, &stdout, &stderr)
	if rc != patternsExitCouldNot {
		t.Errorf("want exit %d (could-not-check), got %d\nstdout:\n%s", patternsExitCouldNot, rc, stdout.String())
	}
}

// No verb is a refusal, never a pass.
func TestPatternsNoVerbIsUsageRefusal(t *testing.T) {
	var stdout, stderr bytes.Buffer
	rc := Patterns(nil, &stdout, &stderr)
	if rc != patternsExitUsageError {
		t.Errorf("want exit %d (usage error), got %d", patternsExitUsageError, rc)
	}
	if stderr.Len() == 0 {
		t.Error("no verb given: want a refusal message on stderr, got none")
	}
}

func mustParseEmbeddedPatternSchema(t *testing.T) *schemaNode {
	t.Helper()
	schema, err := parseSchema(embeddedPatternSchemaBytes())
	if err != nil {
		t.Fatalf("parsing embedded pattern schema: %v", err)
	}
	return schema
}

func TestPatternsHumanFloorOutput(t *testing.T) {
	for _, name := range []string{"bad-merge-behind-dispatch.yaml", "bad-floor-effect-target.yaml"} {
		t.Run(name, func(t *testing.T) {
			state, fs := lintPatternFile(filepath.Join("testdata", "patterns", name), mustParseEmbeddedPatternSchema(t))
			if state != patternStateFailed || !anyContains(fs, "pattern-human-floor-output") {
				t.Fatalf("want human-floor refusal, got state=%d findings=%v", state, fs)
			}
			if anyContains(fs, rulePatternEffectExceedsRole) {
				t.Fatalf("wrong permission-table refusal: %v", fs)
			}
		})
	}
	// A second site: all three floor artifacts, on an unrelated node, with
	// output-only and effect-target-only faults. The latter owns no floor output.
	for _, artifact := range []string{"merge-commit", "release", "deployment"} {
		for _, targetOnly := range []bool{false, true} {
			n := patternNode{ID: "second-site", Kind: "effect", Role: "worker"}
			if targetOnly {
				n.Outputs = []string{"request"}
				n.Effects = []patternEffect{{Kind: "comment", Target: artifact}}
			} else {
				n.Outputs = []string{artifact}
			}
			p := patternDoc{Nodes: []patternNode{n}}
			if !anyContains(checkPatternMustRules("second-site.yaml", p), "pattern-human-floor-output") {
				t.Errorf("accepted second site %s targetOnly=%v", artifact, targetOnly)
			}
		}
	}
}

func TestPatternsHumanRoleDecision(t *testing.T) {
	state, fs := lintPatternFile(filepath.Join("testdata", "patterns", "bad-human-role-not-decision.yaml"), mustParseEmbeddedPatternSchema(t))
	if state != patternStateFailed || !anyContains(fs, "pattern-human-role-not-decision") {
		t.Errorf("missing human role refusal: %v", fs)
	}
	// Call the lint directly: its refusal must survive a loosened schema.
	for _, n := range []patternNode{
		{ID: "human-effect", Role: "human", Kind: "effect"},
		{ID: "human-decision", Role: "human", Kind: "decision", Effects: []patternEffect{{Kind: "comment", Target: "note"}}},
	} {
		if !anyContains(checkPatternMustRules("shape.yaml", patternDoc{Nodes: []patternNode{n}}), "pattern-human-role-not-decision") {
			t.Errorf("accepted illegal human node: %+v", n)
		}
	}
}

func TestHumanSchemaConditions(t *testing.T) {
	schema, err := parseSchema([]byte(`{"if":{"properties":{"role":{"const":"human"}},"required":["role"]},"then":{"properties":{"kind":{"const":"decision"},"effects":{"maxItems":0}},"not":{"required":["actor"]}},"else":{"required":["actor"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		node map[string]any
		fail bool
	}{
		{"human", map[string]any{"role": "human", "kind": "decision", "effects": []any{}}, false},
		{"worker", map[string]any{"role": "worker", "actor": map[string]any{}}, false},
		{"kind", map[string]any{"role": "human", "kind": "effect"}, true},
		{"effects", map[string]any{"role": "human", "kind": "decision", "effects": []any{"dispatch"}}, true},
		{"actor", map[string]any{"role": "human", "kind": "decision", "actor": map[string]any{}}, true},
		{"missing", map[string]any{"role": "worker"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := validateValue(schema, tc.node, "")
			if (len(fs) > 0) != tc.fail {
				t.Fatalf("findings=%v want fail=%v", fs, tc.fail)
			}
		})
	}
}

// Signal-pattern rules (spec/workflow-pattern-v1.md §4.3).

// assertSignalRule lints each fixture and requires it to fail naming rule, and
// requires good-signal-example.yaml not to name it.
func assertSignalRule(t *testing.T, rule string, fixtures ...string) {
	t.Helper()
	schema := mustParseEmbeddedPatternSchema(t)
	tag := "[" + rule + "]"
	for _, name := range fixtures {
		path := filepath.Join("testdata", "patterns", name+".yaml")
		state, violations := lintPatternFile(path, schema)
		if state != patternStateFailed {
			t.Errorf("%s: want checked-failed, got state=%d violations=%v", name, state, violations)
			continue
		}
		if !anyContains(violations, tag) {
			t.Errorf("%s: violations do not name %s:\n%s", name, tag, strings.Join(violations, "\n"))
		}
	}
	good := filepath.Join("testdata", "patterns", "good-signal-example.yaml")
	if _, violations := lintPatternFile(good, schema); anyContains(violations, tag) {
		t.Errorf("good-signal-example.yaml names %s:\n%s", tag, strings.Join(violations, "\n"))
	}
}

// lintSignalDoc runs the MUST rules over an inline YAML document.
func lintSignalDoc(t *testing.T, doc string) []string {
	t.Helper()
	var data map[string]any
	if err := yaml.Unmarshal([]byte(doc), &data); err != nil {
		t.Fatalf("inline doc: %v", err)
	}
	pat, err := parsePatternDoc(data)
	if err != nil {
		t.Fatalf("parse inline doc: %v", err)
	}
	return checkPatternMustRules("inline.yaml", pat)
}

// signalVariant lints good-signal-example.yaml with one text edit applied.
func signalVariant(t *testing.T, old, repl string) []string {
	t.Helper()
	good, err := os.ReadFile(filepath.Join("testdata", "patterns", "good-signal-example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(good), old) {
		t.Fatalf("anchor %q not found in the good fixture", old)
	}
	return lintSignalDoc(t, strings.Replace(string(good), old, repl, 1))
}

func TestPatternsSignalInput(t *testing.T) {
	assertSignalRule(t, rulePatternSignalInput,
		"bad-signal-input-not-entry", "bad-mechanical-no-culprit", "bad-exit-unreachable",
		"bad-class-unlisted", "bad-disconnected-effect")

	// The schema no longer requires `artifact`, so an input item naming neither
	// key (or both) is the lint's to refuse.
	good, err := os.ReadFile(filepath.Join("testdata", "patterns", "good-signal-example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for label, item := range map[string]string{
		"neither": "inputs: [{revision: brief.version}]",
		"both":    `inputs: [{artifact: signal-record, signal: {source: "example-org/example-app#ci-main", liveness-check: "x", classes: [example-alert, example-gate-red]}}]`,
	} {
		doc := strings.Replace(string(good), "inputs: [{artifact: signal-record}]", item, 1)
		if doc == string(good) {
			t.Fatalf("%s: anchor not found in the good fixture", label)
		}
		if v := lintSignalDoc(t, doc); !anyContains(v, "["+rulePatternSignalInput+"]") {
			t.Errorf("%s: input item naming %s of artifact/signal not refused: %v", label, label, v)
		}
	}
}

func TestPatternsReplayMandatory(t *testing.T) {
	assertSignalRule(t, rulePatternReplayMandatory, "bad-replay-not-mandatory")
}

func TestPatternsSignalAdmission(t *testing.T) {
	assertSignalRule(t, rulePatternAdmissionOpen,
		"bad-admission-pull-request", "bad-exit-effect-no-admission", "bad-judgement-class-no-admission",
		"bad-artifact-effect-no-admission", "bad-disconnected-effect")

	// push-refs MUST be exactly [refs/heads/main]: an extra ref or a bare
	// branch name is refused, so the guard is more than a presence check.
	for label, refs := range map[string]string{
		"extra-tag-ref": "push-refs: [refs/heads/main, refs/tags/main]",
		"bare-branch":   "push-refs: [main]",
	} {
		v := signalVariant(t, "push-refs: [refs/heads/main]", refs)
		if !anyContains(v, "["+rulePatternAdmissionOpen+"]") {
			t.Errorf("%s: push-refs not refused: %v", label, v)
		}
	}
}

func TestPatternsRemedySetClosed(t *testing.T) {
	assertSignalRule(t, rulePatternRemedySetOpen,
		"bad-remedy-open", "bad-refused-paths-dropped", "bad-class-no-floor",
		"bad-artifact-effect-no-floor", "bad-disconnected-effect")
}

func TestPatternsJudgementDefault(t *testing.T) {
	assertSignalRule(t, rulePatternJudgementDefault, "bad-judgement-no-default")
}

func TestPatternsCulpritRecord(t *testing.T) {
	assertSignalRule(t, rulePatternCulpritRecord, "bad-withheld-mechanical")

	// Six entries with one duplicated and one missing: the field set MUST be
	// compared as a set, never by length alone.
	v := signalVariant(t, "fields: [check, file, line, problem, class, origin]",
		"fields: [check, file, line, problem, class, class]")
	if !anyContains(v, "["+rulePatternCulpritRecord+"]") {
		t.Errorf("duplicated field with origin missing not refused: %v", v)
	}
}

func TestPatternsDupClassOrder(t *testing.T) {
	// Two class ids each declared twice: the diagnostics MUST come out in a
	// stable, sorted order on every run, not in map iteration order.
	dup := "signal-classes:\n" +
		"  - {id: example-gate-red, limits: {dedupe: per-culprit, open-ceiling: 3, rate: {count: 2, window: PT1H}, on-exceed: escalate}}\n" +
		"  - {id: example-alert, limits: {dedupe: per-culprit, open-ceiling: 3, rate: {count: 2, window: PT1H}, on-exceed: escalate}}\n"
	var first []string
	for i := 0; i < 32; i++ {
		var got []string
		for _, line := range signalVariant(t, "signal-classes:\n", dup) {
			if strings.Contains(line, "is declared 2 times") {
				got = append(got, line)
			}
		}
		if len(got) != 2 || !strings.Contains(got[0], `"example-alert"`) || !strings.Contains(got[1], `"example-gate-red"`) {
			t.Fatalf("run %d: duplicate-id diagnostics not in sorted order: %v", i, got)
		}
		if i == 0 {
			first = got
		} else if strings.Join(got, "\n") != strings.Join(first, "\n") {
			t.Fatalf("run %d: diagnostics differ from run 0:\n%v\n%v", i, got, first)
		}
	}
}

func TestPatternsDecisionOptions(t *testing.T) {
	assertSignalRule(t, rulePatternDecisionOptions, "bad-options-on-effect")
}

func TestPatternsContainmentSet(t *testing.T) {
	assertSignalRule(t, rulePatternContainmentSet, "bad-containment-open", "bad-containment-default")
}

// No path from the signal input reaches an effect without passing the
// containment decision, whichever edge or node opens it.
// regression: #10031
func TestPatternsEffectAfterContain(t *testing.T) {
	assertSignalRule(t, rulePatternContainmentSet, "bad-effect-around-containment", "bad-effect-on-signal-node")

	const early = "without passing the containment node"
	lastEdge := "  - {from: contain, to: judge}\n"
	tests := []struct {
		name, old, repl string
		want            []string // the nodes named, in order
	}{
		{"unchanged", lastEdge, lastEdge, nil},
		{"edge around containment", lastEdge, lastEdge + "  - {from: intake, to: propose}\n", []string{"propose"}},
		{"longer path around containment", lastEdge, lastEdge + "  - {from: intake, to: root-cause}\n", []string{"propose"}},
		{"cycle back from behind containment", lastEdge, lastEdge + "  - {from: review, to: contain}\n", nil},
		{"path without an effect", lastEdge, lastEdge + "  - {from: intake, to: judge}\n", nil},
		{"effect on the signal node", "    outputs: [signal-record]\n",
			"    outputs: [signal-record, b]\n    effects: [{kind: push, target: b}]\n", []string{"intake"}},
		{"kind effect that lists no effects", "  - id: intake\n    kind: check\n", "  - id: intake\n    kind: effect\n", []string{"intake"}},
		{"containment moved behind the fix path", "  - {from: intake, to: contain}\n  - {from: contain, to: root-cause}\n",
			"  - {from: intake, to: root-cause}\n  - {from: root-cause, to: contain}\n", []string{"propose"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, v := range signalVariant(t, tc.old, tc.repl) {
				if strings.Contains(v, early) {
					if !strings.Contains(v, "["+rulePatternContainmentSet+"]") {
						t.Errorf("finding without the rule's tag: %s", v)
					}
					got = append(got, strings.Split(v, `"`)[1])
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("nodes reached before containment = %v, want %v", got, tc.want)
			}
		})
	}
}

// A node id names one node. Were two allowed, an effect node that shares the
// containment node's id would leave the graph with it and go unseen.
// regression: #10031
func TestPatternsNodeIDUnique(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "patterns", "good-signal-example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	good := string(raw)
	cut := func(from, to string) string {
		i, j := strings.Index(good, from), strings.Index(good, to)
		if i < 0 || j < i {
			t.Fatalf("anchors %q and %q not found in order in the good fixture", from, to)
		}
		return good[i:j]
	}
	intake := cut("  - id: intake\n", "  - id: contain\n")
	contain := cut("  - id: contain\n", "  - id: root-cause\n")
	// effect is a node that reads the signal and pushes, under the given id.
	effect := func(id string) string {
		return strings.NewReplacer(
			"id: intake", "id: "+id,
			"kind: check", "kind: effect",
			"outputs: [signal-record]\n", "outputs: [signal-record, b]\n    effects: [{kind: push, target: b}]\n",
		).Replace(intake)
	}
	// second is a pushing node that reads no signal, under the id contain.
	const second = "  - {id: contain, kind: effect, role: worker, outputs: [b], effects: [{kind: push, target: b}]}\n"
	noIntake := strings.Replace(good, "  - {from: intake, to: contain}\n", "", 1)

	// emptyID renames contain, its edges included, to the empty string.
	emptyID := strings.NewReplacer("id: contain,", `id: "",`, "id: contain\n", "id: \"\"\n",
		"from: contain,", `from: "",`, "to: contain}", `to: ""}`).Replace

	const dup, early = "is declared more than once", "without passing the containment node"
	tests := []struct {
		name, doc string
		want      []string // one substring per finding, in order
	}{
		{"unique ids", good, nil},
		{"effect before containment", strings.Replace(noIntake, intake+contain, effect("contain")+contain, 1), []string{dup}},
		{"effect after containment", strings.Replace(noIntake, intake+contain, contain+effect("contain"), 1), []string{dup}},
		{"second node beside the signal node", strings.Replace(good, contain, contain+second, 1), []string{dup}},
		{"id declared three times", strings.Replace(good, contain, second+contain+second, 1), []string{dup}},
		{"empty id, effect before containment", emptyID(strings.Replace(noIntake, intake+contain, effect("contain")+contain, 1)), []string{dup}},
		{"empty id, effect after containment", emptyID(strings.Replace(noIntake, intake+contain, contain+effect("contain"), 1)), []string{dup}},
		{"empty id, second node beside the signal node", emptyID(strings.Replace(good, contain, contain+second, 1)), []string{dup}},
		{"empty id on one node", emptyID(good), nil},
		{"control: effect beside an empty containment id", emptyID(strings.Replace(good, intake, effect("intake"), 1)), []string{early}},
		{"control: effect under its own id", strings.Replace(good, intake, effect("intake"), 1), []string{early}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.want != nil && tc.doc == good {
				t.Fatal("the edit did not change the good fixture")
			}
			got := lintSignalDoc(t, tc.doc)
			if len(got) != len(tc.want) {
				t.Fatalf("findings = %q, want %d", got, len(tc.want))
			}
			for i, w := range tc.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("finding %q does not say %q", got[i], w)
				}
				if w == dup && !strings.Contains(got[i], "["+rulePatternSchemaViolation+"]") {
					t.Errorf("finding without the rule's tag: %s", got[i])
				}
			}
		})
	}

	// The rule holds for every pattern, not only one with a signal input.
	plain, err := os.ReadFile(filepath.Join("testdata", "patterns", "good-research-v1.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.Replace(string(plain), "nodes:\n", "nodes:\n  - {id: twin, kind: artifact, role: worker}\n  - {id: twin, kind: artifact, role: worker}\n", 1)
	if got := lintSignalDoc(t, doc); len(got) != 1 || !strings.Contains(got[0], dup) {
		t.Errorf("pattern without a signal input: findings = %q, want one that says %q", got, dup)
	}
}

// The shipped signal-triggered pattern lints clean, and each mutation of it under
// testdata/patterns/signal-triggered/ fails for the rule it is named for.
// valid.yaml is a byte-identical copy of the shipped file, so a fixture can
// never drift away from the pattern it guards.

const signalTriggeredShipped = "../../spec/workflow-patterns/signal-triggered-v1.yaml"

func signalTriggeredFixture(name string) string {
	return filepath.Join("testdata", "patterns", "signal-triggered", name+".yaml")
}

// assertSignalTriggeredValid checks that valid.yaml is the shipped file byte
// for byte and that it lints clean, so a red mutation is red because of the
// mutation and not because the base was already red.
func assertSignalTriggeredValid(t *testing.T) {
	t.Helper()
	shipped, err := os.ReadFile(signalTriggeredShipped)
	if err != nil {
		t.Fatalf("read shipped pattern: %v", err)
	}
	valid, err := os.ReadFile(signalTriggeredFixture("valid"))
	if err != nil {
		t.Fatalf("read valid fixture: %v", err)
	}
	if !bytes.Equal(shipped, valid) {
		t.Fatalf("testdata/patterns/signal-triggered/valid.yaml differs from spec/workflow-patterns/signal-triggered-v1.yaml; copy the shipped file over it")
	}
	if state, v := lintPatternFile(signalTriggeredShipped, mustParseEmbeddedPatternSchema(t)); state != patternStateClean || len(v) != 0 {
		t.Fatalf("shipped signal-triggered pattern is not clean: state=%d\n%s", state, strings.Join(v, "\n"))
	}
}

// assertSignalTriggeredMutation lints one mutation and requires checked-failed
// with the named rule tag on a line that also names every string in mention.
func assertSignalTriggeredMutation(t *testing.T, name, rule string, mention ...string) {
	t.Helper()
	state, v := lintPatternFile(signalTriggeredFixture(name), mustParseEmbeddedPatternSchema(t))
	if state != patternStateFailed {
		t.Errorf("%s: want checked-failed, got state=%d violations=%v", name, state, v)
		return
	}
	tag := "[" + rule + "]"
	for _, line := range v {
		if !strings.Contains(line, tag) {
			continue
		}
		ok := true
		for _, m := range mention {
			if !strings.Contains(line, m) {
				ok = false
				break
			}
		}
		if ok {
			return
		}
	}
	t.Errorf("%s: no violation names %s together with %q:\n%s", name, tag, mention, strings.Join(v, "\n"))
}

func TestSignalTriggeredGuardEditIsRefused(t *testing.T) {
	assertSignalTriggeredValid(t)
	assertSignalTriggeredMutation(t, "a-contain-guard-edit", rulePatternHumanRole, `"contain"`)
	assertSignalTriggeredMutation(t, "a2-containment-guard-edit", rulePatternContainmentSet)
}

func TestSignalTriggeredFixtureMandatory(t *testing.T) {
	assertSignalTriggeredValid(t)
	assertSignalTriggeredMutation(t, "b-replay-not-mandatory", rulePatternReplayMandatory)
}

func TestSignalTriggeredNoMergeEffect(t *testing.T) {
	assertSignalTriggeredValid(t)
	assertSignalTriggeredMutation(t, "c-propose-merge", rulePatternEffectExceedsRole, `"propose"`, "merge")
}

func TestSignalTriggeredGateRedAdmission(t *testing.T) {
	assertSignalTriggeredValid(t)
	assertSignalTriggeredMutation(t, "d-gate-red-pull-request", rulePatternAdmissionOpen, "gate-red")
	assertSignalTriggeredMutation(t, "d2-gate-red-develop", rulePatternAdmissionOpen, "gate-red")
}

func TestSignalTriggeredRemedySetClosed(t *testing.T) {
	assertSignalTriggeredValid(t)
	assertSignalTriggeredMutation(t, "e-remedy-open", rulePatternRemedySetOpen, "dependency-bump")
	assertSignalTriggeredMutation(t, "e2-refused-paths-dropped", rulePatternRemedySetOpen, "gate-red")
}

func TestSignalTriggeredJudgementCarriesDefault(t *testing.T) {
	assertSignalTriggeredValid(t)
	assertSignalTriggeredMutation(t, "f-judge-no-default", rulePatternJudgementDefault, `"judge"`)
}

func TestSignalTriggeredWithheldNeverMechanical(t *testing.T) {
	assertSignalTriggeredValid(t)
	assertSignalTriggeredMutation(t, "g-withheld-mechanical", rulePatternCulpritRecord)
}
