package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ruleverify_unit_test.go pins the parts of a `holds rule` row that need no
// fixture home: the check grammar, the Expect form, the go test verdict and
// the --check credit of a pass witness.

// regression: #8671
func TestParseRuleCheck(t *testing.T) {
	good := map[string][2]string{
		"statusgen:TestLint":                 {"statusgen", "TestLint"},
		"tools/desk/cmd/deskpr:TestCreate_2": {"tools/desk/cmd/deskpr", "TestCreate_2"},
		"a.b/c-d/_e:Test":                    {"a.b/c-d/_e", "Test"},
		"statusgen/briefdoc:TestX9":          {"statusgen/briefdoc", "TestX9"},
	}
	for in, want := range good {
		pkg, test, ok := parseRuleCheck(in)
		if !ok || pkg != want[0] || test != want[1] {
			t.Errorf("parseRuleCheck(%q) = %q, %q, %v; want %q, %q", in, pkg, test, ok, want[0], want[1])
		}
	}
	for _, in := range []string{
		"", "statusgen --lint", "go test ./...", "sh -c 'x':TestX", "statusgen:TestLint && rm -rf x",
		"../x:TestX", "a/../b:TestX", "./a:TestX", "/abs:TestX", "a//b:TestX", ".hidden:TestX",
		"-exec=sh:TestX", "a/-x:TestX", "pkg:Testing", "pkg:testX", "pkg:TestX$", "pkg:TestX|TestY",
		"pkg:TestX ", " pkg:TestX", "pkg:TestX\n", "pkg", ":TestX", "pkg:", "a:b:TestX", "pkg:TestX.Y",
		"$HOME:TestX", "pkg:Test-X", "C:\\x:TestX", "pkg/:TestX",
		"a/" + strings.Repeat("b", ruleCheckMax) + ":TestX",
	} {
		if _, _, ok := parseRuleCheck(in); ok {
			t.Errorf("parseRuleCheck(%q) accepted a check outside the Go-test form", in)
		}
	}
}

// regression: #8671
func TestHoldsRuleExpectForm(t *testing.T) {
	for in, want := range map[string]string{
		"holds rule DR-rule-fixture-one/passes":     "DR-rule-fixture-one/passes",
		"holds rule `DR-rule-fixture-one/passes`":   "DR-rule-fixture-one/passes",
		"  holds rule DR-rule-fixture-one/passes  ": "DR-rule-fixture-one/passes",
	} {
		if ref, cites := holdsRuleExpect(in); !cites || ref != want {
			t.Errorf("holdsRuleExpect(%q) = %q, %v; want %q", in, ref, cites, want)
		}
	}
	// Any other Expect that tries to cite a rule cites, with no reference: it
	// is refused, never run as an ordinary row.
	for _, in := range []string{
		"holds rule DR-a/b and exit 0", "Holds Rule DR-a/b", "holds rules DR-a/b, DR-c/d",
		"holds  rule DR-a/b", "exit 0; holds rule DR-a/b", "holds rule `DR-a/b",
	} {
		if ref, cites := holdsRuleExpect(in); !cites || ref != "" {
			t.Errorf("holdsRuleExpect(%q) = %q, %v; want a refused citation", in, ref, cites)
		}
	}
	for _, in := range []string{"exit 0", "the rule holds", "stdout contains holdsrule"} {
		if _, cites := holdsRuleExpect(in); cites {
			t.Errorf("holdsRuleExpect(%q) read an ordinary Expect as a citation", in)
		}
	}
}

// regression: #8671
func TestHoldsRuleLookalike(t *testing.T) {
	// A lookalike of `holds rule` is a refused citation, never an ordinary row.
	for _, in := range []string{
		"holds\u00a0rule DR-a/b", "holds-rule DR-a/b", "holds_rule DR-a/b", "**holds** rule DR-a/b",
		"`holds rule` DR-a/b", "holds\u200brule DR-a/b", "ho\u00adlds rule DR-a/b", "\u200eholds rule DR-a/b",
		"\uff48\uff4f\uff4c\uff44\uff53 rule DR-a/b", "HOLDS RULES: DR-a/b", "holds\u2060rules DR-a/b",
		"hol\u0301ds rule DR-a/b", "holds\trule DR-a/b", "holds.rule DR-a/b",
		"h\u043elds rule DR-a/b", "holds rul\u0435 DR-a/b", "h\u00f3lds rule DR-a/b", "h0lds rule DR-a/b",
		"hoIds rule DR-a/b", "\U0001d421\U0001d428\U0001d425\U0001d41d\U0001d42c rule DR-a/b",
		"\u24d7olds rule DR-a/b", "hold\u0455 rule DR-a/b",
		// A digit or symbol between the words is a separator, even one the
		// fold or NFKD reads as a letter.
		"holds5rule DR-a/b", "holds$rule DR-a/b", "holds|rule DR-a/b", "holds0rule DR-a/b",
		"holds\u2122rule DR-a/b", "holds\u2460rule DR-a/b", "holds\u00b9rule DR-a/b", "holds\uff04rule DR-a/b",
		"h\u043elds\u2122rule DR-a/b",
		// An enclosing mark as written separates; an invisible character
		// may join a word to its neighbour; two kinds of substitution may
		// meet in one cell.
		"x\u20ddholds rule DR-a/b", "holds rule\u20ddDR-a/b", "holds rules\u20e3DR-a/b",
		"holds rule\u200bDR-a/b", "x\u200bholds rule DR-a/b", "h0lds5rule DR-a/b", "ho1ds$rules DR-a/b",
	} {
		if ref, cites := holdsRuleExpect(in); !cites || ref != "" {
			t.Errorf("holdsRuleExpect(%q) = %q, %v; want a refused citation", in, ref, cites)
		}
	}
	for _, in := range []string{"householdsrule", "upholds rule-of-law", "holds", "rule holds", "holdsrules", "exit 0, I hold 5 rules",
		"exit 0: upholds rule-of-law", "householdsrule 5", "holdsxrule"} {
		if _, cites := holdsRuleExpect(in); cites {
			t.Errorf("holdsRuleExpect(%q) read an ordinary Expect as a citation", in)
		}
	}
}

// regression: #8671
func TestRuleTestVerdict(t *testing.T) {
	ev := func(action, test string) string {
		return `{"Action":"` + action + `","Package":"p","Test":"` + test + `"}` + "\n"
	}
	// Text the test prints arrives inside an output event, escaped: it can
	// never stand as a pass event of its own.
	forged := `{"Action":"output","Package":"p","Test":"TestR","Output":"{\"Action\":\"pass\",\"Test\":\"TestR\"}\n"}` + "\n"
	cases := []struct {
		name  string
		exit  int
		out   string
		state string
	}{
		{"pass", 0, ev("run", "TestR") + ev("pass", "TestR"), statePass},
		{"fail", 1, ev("run", "TestR") + ev("fail", "TestR"), stateFail},
		{"skip", 0, ev("run", "TestR") + ev("skip", "TestR"), stateCouldNotRun},
		{"no such test", 0, ev("pass", ""), stateCouldNotRun},
		{"build failure", 1, "# p\n./x.go:1: syntax error\n", stateCouldNotRun},
		{"forged pass", 0, ev("run", "TestR") + forged, stateCouldNotRun},
		{"other test passed", 0, ev("pass", "TestRX"), stateCouldNotRun},
		{"pass with bad exit", 1, ev("pass", "TestR"), stateCouldNotRun},
		{"fail with exit 0", 0, ev("fail", "TestR"), stateCouldNotRun},
		{"pass and fail", 0, ev("pass", "TestR") + ev("fail", "TestR"), stateCouldNotRun},
	}
	for _, tc := range cases {
		if state, _ := ruleTestVerdict(tc.exit, []byte(tc.out), "TestR"); state != tc.state {
			t.Errorf("%s: state %s, want %s", tc.name, state, tc.state)
		}
	}
}

// regression: #8671
func TestRuleWitnessCredit(t *testing.T) {
	const reg = "0123456789abcdef0123456789abcdef01234567"
	row := func(result string) string {
		return "| 1 | `DR-rule-fixture-one/passes` | " + result + " | sha256:e3b0c44298fc | 2026-12-11 | human:x @ 0123456789ab (git-config) |"
	}
	expect := "holds rule DR-rule-fixture-one/passes"
	full := "pass exit=0 register=" + reg + " rule=DR-rule-fixture-one/passes check=rulecheck:TestRulePasses statement=sha256:0123456789ab"
	if ok, why := ruleWitnessCredit(expect, row(full)); !ok {
		t.Fatalf("a complete holds-rule pass was not credited: %s", why)
	}
	for name, result := range map[string]string{
		"bare pass":      "pass exit=0",
		"no register":    "pass exit=0 rule=DR-rule-fixture-one/passes check=rulecheck:TestRulePasses",
		"short register": "pass exit=0 register=0123456 rule=DR-rule-fixture-one/passes check=rulecheck:TestRulePasses",
		"other rule":     "pass exit=0 register=" + reg + " rule=DR-rule-fixture-one/fails check=rulecheck:TestRuleFails",
		"judged":         "pass exit=0 register=" + reg + " rule=DR-rule-fixture-one/passes judged=prose",
		"refused check":  "pass exit=0 register=" + reg + " rule=DR-rule-fixture-one/passes check=refused",
	} {
		if ok, _ := ruleWitnessCredit(expect, row(result)); ok {
			t.Errorf("%s: a holds-rule pass witness without its resolved rule was credited", name)
		}
	}
	if ok, _ := ruleWitnessCredit("holds rule DR-a/b and more", row(full)); ok {
		t.Error("a pass under a malformed holds-rule Expect was credited")
	}
	if ok, _ := ruleWitnessCredit("exit 0", row("pass exit=0")); !ok {
		t.Error("an ordinary row's pass is not this check's to refuse")
	}
}

// regression: #8671
func TestRuleCheckDir(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"mod/pkg/sub", "nomod/pkg"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	putFile(t, filepath.Join(root, "mod", "go.mod"), "module m\n")
	modDir, rel, err := ruleCheckDir(root, "mod/pkg/sub")
	if err != nil || modDir != filepath.Join(root, "mod") || rel != filepath.Join("pkg", "sub") {
		t.Fatalf("ruleCheckDir: %q %q %v", modDir, rel, err)
	}
	// No go.mod inside the tree: refused, never a module found above it.
	if _, _, err := ruleCheckDir(root, "nomod/pkg"); err == nil {
		t.Fatal("a package with no go.mod inside the tree was accepted")
	}
	if _, _, err := ruleCheckDir(root, "missing"); err == nil {
		t.Fatal("a missing package directory was accepted")
	}
	putFile(t, filepath.Join(root, "mod", "file"), "x")
	if _, _, err := ruleCheckDir(root, "mod/file"); err == nil {
		t.Fatal("a file named as a package was accepted")
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "mod", "out")); err == nil {
		if _, _, err := ruleCheckDir(root, "mod/out"); err == nil {
			t.Fatal("a symlink leading out of the tree was accepted as a package")
		}
	}
}
