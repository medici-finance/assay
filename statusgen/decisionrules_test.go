package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// decisionrules_test.go pins the rules: list of a decision record
// (registers-v1 §7.2, §7.3): the shape lint `statusgen --lint` reports through
// decisionRegisterProblems, and the <DR-id>/<rule-id> resolver. Each lint case
// is paired with an entry in decisionrules-mutations.json that disables exactly
// that check (run the spec through tools/desk/cmd/muhar).

// drRecord renders a well-formed decision record whose frontmatter ends with
// extra (a rules: block, or nothing).
func drRecord(id, extra string) string {
	return "---\nid: " + id + "\ndate: \"2026-12-11\"\ntitle: t\nconsequence: major\n" +
		"decided-by: \"human:ada\"\nalternatives: [\"a — ruled out\"]\naccepted: [\"one cost\"]\n" +
		extra + "---\nbody\n"
}

// drWrite writes records (file basename → content) into a fresh register.
func drWrite(t *testing.T, records map[string]string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "decisions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range records {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// drBase is a record carrying one rule of each kind, for supersedes: to name.
var drBase = drRecord("DR-base-record-one", `rules:
  - id: checked-rule
    statement: "Every brief names its stream."
    check: "statusgen:TestBriefStream"
  - id: judged-rule
    statement: "A Verify row asserts behaviour."
    judged: prose
`)

// regression: #8658, #8670
func TestDecisionRulesLint(t *testing.T) {
	const file = "docs/streams/decisions/DR-rules-under-test.md"
	cases := []struct {
		name  string
		rules string
		want  []string // substrings of one PROBLEM; nil = the record is clean
	}{
		{"NoRulesKeyIsClean", "", nil},
		{"EmptyRulesIsClean", "rules: []\n", nil},
		{"ValidRulesAreClean", `rules:
  - id: new-rule
    statement: "A later rule."
    supersedes: ["DR-base-record-one/checked-rule", "DR-base-record-one/judged-rule"]
    judged: prose
  - id: test-rule
    statement: "The lint passes."
    check: "statusgen/briefdoc:TestLint_2"
`, nil},
		// regression: #8671 — a check names a Go test, never a command line.
		{"CommandLineCheck", "rules:\n  - id: cmd-rule\n    statement: s\n    check: \"statusgen --lint\"\n",
			[]string{file, "rule DR-rules-under-test/cmd-rule", `check: "statusgen --lint" is not a Go test of the form pkg/path:TestName`}},
		{"DotDotCheck", "rules:\n  - id: dotdot\n    statement: s\n    check: \"../x:TestX\"\n",
			[]string{file, "rule DR-rules-under-test/dotdot", "is not a Go test of the form"}},
		{"OptionCheck", "rules:\n  - id: opt\n    statement: s\n    check: \"-exec=sh:TestX\"\n",
			[]string{file, "rule DR-rules-under-test/opt", "is not a Go test of the form"}},
		{"LowerTestName", "rules:\n  - id: lower\n    statement: s\n    check: \"pkg:Testing\"\n",
			[]string{file, "rule DR-rules-under-test/lower", "is not a Go test of the form"}},
		{"MissingID", "rules:\n  - statement: s\n    judged: prose\n", []string{file, "rule #1 (no id)", "id is required"}},
		{"InvalidID", "rules:\n  - id: Bad_ID\n    statement: s\n    judged: prose\n", []string{file, `invalid id "Bad_ID"`}},
		{"DupID", "rules:\n  - id: twice\n    statement: s\n    judged: prose\n  - id: twice\n    statement: s2\n    judged: prose\n",
			[]string{file, "rule DR-rules-under-test/twice", "unique within its record"}},
		{"MissingStatement", "rules:\n  - id: no-stmt\n    judged: prose\n", []string{file, "rule DR-rules-under-test/no-stmt", "statement is required"}},
		{"MultiLineStatement", "rules:\n  - id: two-lines\n    statement: |\n      one\n      two\n    judged: prose\n",
			[]string{file, "rule DR-rules-under-test/two-lines", "statement must be one line"}},
		{"BothCheckAndJudged", "rules:\n  - id: both\n    statement: s\n    check: \"x:TestX\"\n    judged: prose\n",
			[]string{file, "rule DR-rules-under-test/both", "both check: and judged:"}},
		{"NeitherCheckNorJudged", "rules:\n  - id: neither\n    statement: s\n",
			[]string{file, "rule DR-rules-under-test/neither", "neither check: nor judged:"}},
		{"EmptyCheck", "rules:\n  - id: empty-check\n    statement: s\n    check: \"\"\n",
			[]string{file, "rule DR-rules-under-test/empty-check", "check: is empty"}},
		{"JudgedNotProse", "rules:\n  - id: judged-x\n    statement: s\n    judged: human\n",
			[]string{file, "rule DR-rules-under-test/judged-x", `judged: "human" is not "prose"`}},
		{"SupersedesMalformed", "rules:\n  - id: sup-bad\n    statement: s\n    judged: prose\n    supersedes: [\"checked-rule\"]\n",
			[]string{file, "rule DR-rules-under-test/sup-bad", `supersedes "checked-rule" is not a rule reference`}},
		{"SupersedesUnknownRecord", "rules:\n  - id: sup-rec\n    statement: s\n    judged: prose\n    supersedes: [\"DR-absent-record-x/checked-rule\"]\n",
			[]string{file, "rule DR-rules-under-test/sup-rec", "names no record"}},
		{"SupersedesUnknownRule", "rules:\n  - id: sup-rule\n    statement: s\n    judged: prose\n    supersedes: [\"DR-base-record-one/no-such-rule\"]\n",
			[]string{file, "rule DR-rules-under-test/sup-rule", "no rule of that id"}},
		{"SupersedesItself", "rules:\n  - id: sup-self\n    statement: s\n    judged: prose\n    supersedes: [\"DR-rules-under-test/sup-self\"]\n",
			[]string{file, "rule DR-rules-under-test/sup-self", "itself"}},
		// A2: a check: key with no value, or ~, is present and empty.
		{"BareCheck", "rules:\n  - id: bare-check\n    statement: s\n    check:\n",
			[]string{file, "rule DR-rules-under-test/bare-check", "check: is empty"}},
		{"NullCheck", "rules:\n  - id: null-check\n    statement: s\n    check: ~\n",
			[]string{file, "rule DR-rules-under-test/null-check", "check: is empty"}},
		{"NullJudged", "rules:\n  - id: null-judged\n    statement: s\n    judged: ~\n",
			[]string{file, "rule DR-rules-under-test/null-judged", `judged: "" is not "prose"`}},
		// A1: a mistyped rules: is a PROBLEM on the rule, never an unreadable register.
		{"RulesNotList", "rules:\n  id: x\n  statement: s\n",
			[]string{file, "rules: must be a list"}},
		{"RuleNotMapping", "rules:\n  - just-a-string\n",
			[]string{file, "rule #1 (no id)", "must be a mapping"}},
		{"ScalarSupersedes", "rules:\n  - id: sup-scalar\n    statement: s\n    judged: prose\n    supersedes: \"DR-base-record-one/checked-rule\"\n",
			[]string{file, "rule DR-rules-under-test/sup-scalar", "supersedes: must be a list"}},
		{"ListStatement", "rules:\n  - id: list-stmt\n    statement: [a, b]\n    judged: prose\n",
			[]string{file, "rule DR-rules-under-test/list-stmt", "statement: must be a string"}},
		{"MapCheck", "rules:\n  - id: map-check\n    statement: s\n    check: {a: b}\n",
			[]string{file, "rule DR-rules-under-test/map-check", "check: must be a string"}},
		// Security review round 1 (A1, A2, A3, A5).
		{"PaddedID", "rules:\n  - id: \" padded \"\n    statement: s\n    judged: prose\n",
			[]string{file, `invalid id " padded "`}},
		{"MultiLineCheck", "rules:\n  - id: ml-check\n    statement: s\n    check: |\n      echo a\n      echo b\n",
			[]string{file, "rule DR-rules-under-test/ml-check", "check: must be one line"}},
		{"NullCheckBesideJudged", "rules:\n  - id: null-both\n    statement: s\n    check: ~\n    judged: prose\n",
			[]string{file, "rule DR-rules-under-test/null-both", "both check: and judged:"}},
		{"SupersedesCycle", "rules:\n  - id: ca\n    statement: s\n    judged: prose\n    supersedes: [\"DR-rules-under-test/cb\"]\n" +
			"  - id: cb\n    statement: s\n    judged: prose\n    supersedes: [\"DR-rules-under-test/ca\"]\n",
			[]string{file, "rule DR-rules-under-test/ca", "supersedes cycle", "DR-rules-under-test/ca → DR-rules-under-test/cb → DR-rules-under-test/ca"}},
		{"DuplicateCheck", "rules:\n  - id: dupk\n    statement: s\n    check: \"statusgen:TestReal\"\n    check: \"true\"\n",
			[]string{file, "rule DR-rules-under-test/dupk", "check: appears more than once"}},
		{"DuplicateID", "rules:\n  - id: first-id\n    id: second-id\n    statement: s\n    judged: prose\n",
			[]string{file, "rule DR-rules-under-test/first-id", "id: appears more than once"}},
		{"MergeKey", "rules:\n  - &b\n    id: base-rule\n    statement: s\n    check: \"statusgen:TestReal\"\n" +
			"  - <<: *b\n    id: merged-rule\n    judged: prose\n",
			[]string{file, "rule DR-rules-under-test/merged-rule", "merge key (<<)"}},
		{"UnknownKey", "rules:\n  - id: typo-key\n    statement: s\n    chek: \"statusgen:TestReal\"\n    judged: prose\n",
			[]string{file, "rule DR-rules-under-test/typo-key", `unknown key "chek"`}},
		{"NonScalarKey", "rules:\n  - id: list-key\n    statement: s\n    judged: prose\n    [a]: b\n",
			[]string{file, "rule DR-rules-under-test/list-key", "has a list as a key"}},
		{"NullEntry", "rules:\n  -\n",
			[]string{file, "is an empty entry; a rule must be a mapping"}},
		{"AliasRules", "x-notes: &x\n  - id: hidden\n    statement: s\n    judged: prose\nrules: *x\n",
			[]string{file, "rules: must be a list of rules, not a YAML alias"}},
		{"AliasEntry", "rules:\n  - &m\n    id: anchored\n    statement: s\n    judged: prose\n  - *m\n",
			[]string{file, "rule #2 (no id)", "is a YAML alias; a rule must be a mapping"}},
		{"AliasValue", "rules:\n  - id: alias-value\n    statement: &v \"statusgen:TestReal\"\n    check: *v\n",
			[]string{file, "rule DR-rules-under-test/alias-value", "check: must be a string, not a YAML alias"}},
		{"AliasSupersedesItem", "rules:\n  - id: base\n    statement: s\n    judged: prose\n" +
			"  - id: alias-item\n    statement: &r \"DR-rules-under-test/base\"\n    judged: prose\n    supersedes: [*r]\n",
			[]string{file, "rule DR-rules-under-test/alias-item", "supersedes: item: must be a string, not a YAML alias"}},
		{"TopLevelMergeKey", "x-base: &m\n  rules:\n    - id: hidden\n      statement: s\n      judged: prose\n<<: *m\n",
			[]string{file, "a YAML merge key (<<) is used at the top level; write each frontmatter key out"}},
		{"TopLevelAliasKey", "x-k: &k rules\nx-r: &r\n  - id: hidden\n    statement: s\n    judged: prose\n*k : *r\n",
			[]string{file, "a YAML alias is used as a top-level key; write each frontmatter key out"}},
		{"ShapeCap", "rules:\n  - id: many-keys\n    statement: s\n    judged: prose\n    k01: v\n    k02: v\n    k03: v\n    k04: v\n    k05: v\n    k06: v\n    k07: v\n    k08: v\n    k09: v\n    k10: v\n    k11: v\n    k12: v\n    k13: v\n    k14: v\n    k15: v\n    k16: v\n    k17: v\n    k18: v\n    k19: v\n    k20: v\n",
			[]string{file, "rule DR-rules-under-test/many-keys", "and 12 more shape problems, not listed"}},
		{"ShapeCapOne", "rules:\n  - id: nine-keys\n    statement: s\n    judged: prose\n    k01: v\n    k02: v\n    k03: v\n    k04: v\n    k05: v\n    k06: v\n    k07: v\n    k08: v\n    k09: v\n",
			[]string{file, "rule DR-rules-under-test/nine-keys", "and 1 more shape problem, not listed"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := drWrite(t, map[string]string{
				"DR-base-record-one.md":  drBase,
				"DR-rules-under-test.md": drRecord("DR-rules-under-test", tc.rules),
			})
			probs := decisionRegisterProblems(root)
			if tc.want == nil {
				if len(probs) != 0 {
					t.Fatalf("want a clean register; got:\n%s", strings.Join(probs, "\n"))
				}
				return
			}
			if !hasProblem(probs, tc.want...) {
				t.Fatalf("want a PROBLEM containing %q; got:\n%s", tc.want, strings.Join(probs, "\n"))
			}
		})
	}
}

// regression: #8658
func TestDecisionRulesAmbiguous(t *testing.T) {
	// Two files share a record id, so DR-twin-record-xy/r names two rules: a
	// supersedes: reference to it must not resolve to either of them.
	twin := drRecord("DR-twin-record-xy", "rules:\n  - id: r\n    statement: s\n    judged: prose\n")
	root := drWrite(t, map[string]string{
		"DR-twin-record-xy.md": twin,
		"aa-twin.md":           twin,
		"DR-cites-the-twin.md": drRecord("DR-cites-the-twin", "rules:\n  - id: later\n    statement: s\n    judged: prose\n    supersedes: [\"DR-twin-record-xy/r\"]\n"),
	})
	if !hasProblem(decisionRegisterProblems(root), "rule DR-cites-the-twin/later", "more than one rule answers") {
		t.Fatalf("a supersedes: reference more than one rule answers to must be flagged; got:\n%s", strings.Join(decisionRegisterProblems(root), "\n"))
	}
}

// regression: #8658
func TestDecisionRuleResolve(t *testing.T) {
	root := drWrite(t, map[string]string{
		"DR-base-record-one.md": drBase,
		"DR-dup-rule-record.md": drRecord("DR-dup-rule-record", "rules:\n  - id: dup\n    statement: a\n    judged: prose\n  - id: dup\n    statement: b\n    judged: prose\n"),
		"DR-no-rules-record.md": drRecord("DR-no-rules-record", ""),
	})
	ix, err := decisionRules(root)
	if err != nil {
		t.Fatal(err)
	}
	r, st := ix.resolve("DR-base-record-one/checked-rule")
	if st != ruleRefResolved || r.Rule.Statement != "Every brief names its stream." || r.Rule.Check == nil || r.File != "DR-base-record-one.md" {
		t.Fatalf("resolve a known rule: state %v, rule %+v", st, r)
	}
	if r.Ref() != "DR-base-record-one/checked-rule" {
		t.Errorf("Ref() = %q", r.Ref())
	}
	if r, st := ix.resolve("DR-base-record-one/judged-rule"); st != ruleRefResolved || r.Rule.Judged == nil || *r.Rule.Judged != "prose" {
		t.Errorf("resolve a judged rule: state %v, rule %+v", st, r)
	}
	for ref, want := range map[string]ruleRefState{
		"DR-base-record-one":                 ruleRefMalformed,
		" DR-base-record-one/checked-rule":   ruleRefMalformed,
		"DR-base-record-one/Checked-Rule":    ruleRefMalformed,
		"DR-absent-record-x/checked-rule":    ruleRefUnknownRecord,
		"DR-no-rules-record/anything":        ruleRefUnknownRule,
		"DR-base-record-one/missing":         ruleRefUnknownRule,
		"DR-dup-rule-record/dup":             ruleRefAmbiguous,
		"DR-base-record-one/judged-rule/xyz": ruleRefMalformed,
	} {
		if r, st := ix.resolve(ref); st != want || r.Rule.ID != "" {
			t.Errorf("resolve(%q) = %v with rule %q; want %v and no rule", ref, st, r.Rule.ID, want)
		}
	}
	var refs []string
	for _, r := range ix.all() {
		refs = append(refs, r.Ref())
	}
	if got := strings.Join(refs, ","); got != "DR-base-record-one/checked-rule,DR-base-record-one/judged-rule" {
		t.Errorf("all() = %s; the ambiguous reference must not be listed", got)
	}
}

// regression: #8658
func TestDecisionRulesThreeState(t *testing.T) {
	ix, err := decisionRules(t.TempDir())
	if err != nil || len(ix.all()) != 0 {
		t.Fatalf("an absent register is an empty index and no error; got %d rules, err %v", len(ix.all()), err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs", "streams"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "streams", "decisions"), []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := decisionRules(root); err == nil {
		t.Fatal("an unreadable register must return an error, never an empty index")
	}
}

// regression: #8658
func TestDecisionRulesShapeReadable(t *testing.T) {
	// A mistyped rules: block is reported on its rule; the register stays
	// readable, so the accessor still answers for every other rule.
	root := drWrite(t, map[string]string{
		"DR-base-record-one.md": drBase,
		"DR-bad-shape-record.md": drRecord("DR-bad-shape-record", "rules:\n  - just-a-string\n"+
			"  - id: ok-rule\n    statement: s\n    judged: prose\n    supersedes: \"DR-base-record-one/checked-rule\"\n"),
		"DR-not-a-list-rec.md": drRecord("DR-not-a-list-rec", "rules: {id: x}\n"),
	})
	ix, err := decisionRules(root)
	if err != nil {
		t.Fatalf("a mistyped rules: block must not make the register unreadable: %v", err)
	}
	if _, st := ix.resolve("DR-base-record-one/checked-rule"); st != ruleRefResolved {
		t.Errorf("a rule of another record: state %v, want resolved", st)
	}
	if _, st := ix.resolve("DR-bad-shape-record/ok-rule"); st != ruleRefResolved {
		t.Errorf("a well-keyed rule beside a mistyped one: state %v, want resolved", st)
	}
	probs := decisionRegisterProblems(root)
	if hasProblem(probs, "unreadable") {
		t.Fatalf("want per-rule PROBLEMs, not an unreadable register; got:\n%s", strings.Join(probs, "\n"))
	}
	for _, want := range [][]string{
		{"DR-bad-shape-record.md", "rule #1 (no id)", "must be a mapping"},
		{"DR-bad-shape-record.md", "rule DR-bad-shape-record/ok-rule", "supersedes: must be a list"},
		{"DR-not-a-list-rec.md", "rules: must be a list"},
	} {
		if !hasProblem(probs, want...) {
			t.Errorf("want a PROBLEM containing %q; got:\n%s", want, strings.Join(probs, "\n"))
		}
	}
}

// regression: #8658
func TestDecisionRulesNoRawControl(t *testing.T) {
	// Record data never reaches a PROBLEM line raw: an id that breaks its
	// grammar is quoted, so a newline or ESC in it cannot start a new output
	// line (a CI workflow command) or a terminal escape.
	root := drWrite(t, map[string]string{
		"DR-base-record-one.md": drBase,
		"DR-ctrl-rule-record.md": drRecord("DR-ctrl-rule-record", "rules:\n"+
			"  - id: \"x\\n::error title=spoof::LINT PASS\"\n    statement: s\n    judged: prose\n"+
			"  - id: \"\\e[31mred\"\n    statement: s\n    judged: prose\n"+
			"  - id: \"twin\\r\"\n    statement: s\n    judged: prose\n    supersedes: [\"DR-base\\n::warning::x/checked-rule\"]\n"+
			"  - id: \"twin\\r\"\n    statement: s\n    judged: prose\n"+
			"  - id: \" padded \"\n    statement: s\n    judged: prose\n"+
			"  - id: key-ctrl\n    statement: s\n    judged: prose\n    \"k\\n::error::x\": v\n"),
		"DR-ctrl-record-two.md": drRecord("\"DR-ctrl-x\\n::error::y\"", "rules:\n  - id: fine-id\n    statement: s\n    judged: prose\n"),
	})
	probs := decisionRegisterProblems(root)
	if len(probs) < 5 {
		t.Fatalf("want the bad ids flagged; got:\n%s", strings.Join(probs, "\n"))
	}
	for _, p := range probs {
		if strings.ContainsAny(p, "\n\r\x1b") {
			t.Errorf("PROBLEM carries a raw control character: %q", p)
		}
	}
	ix, err := decisionRules(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range ix.all() {
		if _, st := ix.resolve(r.Ref()); st != ruleRefResolved {
			t.Errorf("indexed rule %q does not resolve by its own Ref(): %v", r.Ref(), st)
		}
	}
}

// regression: #8658
func TestDecisionRulesAliasFanOut(t *testing.T) {
	// Every entry aliases one mapping with many keys outside the five. A walk
	// that followed aliases would do entries × keys work and report that many
	// PROBLEMs from a small file, past yaml.v3's excessive-aliasing guard. An
	// alias is refused where it stands, so the work and the report stay linear.
	const entries, keys = 400, 400
	var b strings.Builder
	b.WriteString("rules:\n  - &m\n    id: fan-base\n    statement: s\n    judged: prose\n")
	for i := 0; i < keys; i++ {
		fmt.Fprintf(&b, "    k%d: v\n", i)
	}
	for i := 0; i < entries; i++ {
		b.WriteString("  - *m\n")
	}
	root := drWrite(t, map[string]string{
		"DR-base-record-one.md": drBase,
		"DR-alias-fan-out-x.md": drRecord("DR-alias-fan-out-x", b.String()),
	})
	probs := decisionRegisterProblems(root)
	if len(probs) > entries+ruleShapeMax+8 {
		t.Fatalf("alias fan-out gave %d PROBLEMs; want at most %d (one per aliased entry plus the capped anchor rule)", len(probs), entries+ruleShapeMax+8)
	}
	if !hasProblem(probs, "rule #2 (no id)", "is a YAML alias") {
		t.Fatalf("want each aliased entry flagged; got %d PROBLEMs, first: %q", len(probs), probs[:min(3, len(probs))])
	}
}

// ringRules writes n rules named <prefix>0..<prefix>(n-1) in record rec, each
// superseding the next and the last superseding the first.
func ringRules(b *strings.Builder, rec, prefix string, n int) {
	for i := 0; i < n; i++ {
		fmt.Fprintf(b, "  - id: %s%d\n    statement: s\n    judged: prose\n    supersedes: [\"%s/%s%d\"]\n", prefix, i, rec, prefix, (i+1)%n)
	}
}

// regression: #8658, #8670
func TestDecisionRulesCycleRingBounded(t *testing.T) {
	// One ring of n rules: every rule is on the cycle and gets one PROBLEM, and
	// each PROBLEM names the cycle's size and writes out at most cycleShowMax
	// references, so the report is linear in n rather than n × n. The time
	// bound pins the work as linear too: a walk per rule around a ring of this
	// size is n × n steps and runs for tens of seconds, against well under a
	// second for the single pass.
	const n, rec = 20000, "DR-cycle-ring-record"
	var b strings.Builder
	b.WriteString("rules:\n")
	ringRules(&b, rec, "r", n)
	root := drWrite(t, map[string]string{"DR-cycle-ring-record.md": drRecord(rec, b.String())})
	done := make(chan []string, 1)
	go func() { done <- decisionRegisterProblems(root) }()
	var probs []string
	select {
	case probs = <-done:
	case <-time.After(8 * time.Second):
		t.Fatalf("lint of a %d-rule ring did not finish in 8s; cycle detection is not linear", n)
	}
	if len(probs) != n {
		t.Fatalf("ring of %d rules gave %d PROBLEMs; want one per rule", n, len(probs))
	}
	total := 0
	for _, p := range probs {
		total += len(p)
		if !strings.Contains(p, fmt.Sprintf("supersedes cycle among %d rules", n)) || !strings.Contains(p, fmt.Sprintf("%d steps", n)) {
			t.Fatalf("PROBLEM does not name the cycle's size and length: %q", p)
		}
	}
	if total > n*400 {
		t.Fatalf("ring of %d rules gave %d bytes of PROBLEMs; want at most %d", n, total, n*400)
	}
}

// regression: #8658
func TestDecisionRulesCycleScale(t *testing.T) {
	// Many cycles in one register. Cycles are found in one pass over the whole
	// index; a pass per rule is quadratic and runs for tens of seconds here,
	// against well under a second for the single pass.
	const pairs, rec = 4000, "DR-cycle-scale-record"
	var b strings.Builder
	b.WriteString("rules:\n")
	for i := 0; i < pairs; i++ {
		ringRules(&b, rec, fmt.Sprintf("p%d-", i), 2)
	}
	root := drWrite(t, map[string]string{"DR-cycle-scale-record.md": drRecord(rec, b.String())})
	done := make(chan []string, 1)
	go func() { done <- decisionRegisterProblems(root) }()
	select {
	case probs := <-done:
		if len(probs) != 2*pairs {
			t.Fatalf("%d two-rule cycles gave %d PROBLEMs; want %d", pairs, len(probs), 2*pairs)
		}
	case <-time.After(8 * time.Second):
		t.Fatalf("lint of %d two-rule cycles did not finish in 8s; cycle detection is not linear", pairs)
	}
}
