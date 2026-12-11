package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// regression: #8658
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
  - id: cmd-rule
    statement: "The lint passes."
    check: "statusgen --lint"
`, nil},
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
