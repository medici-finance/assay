package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

const checkCorpusDir = "testdata/checkspec"

// checkCorpusPath is the virtual path every corpus file is validated under, so
// id-path derives the corpus id `corpus/01#1`.
const checkCorpusPath = "docs/streams/corpus/checks/01/1.yaml"

func checkCorpusLock(t *testing.T) *CheckImageLock {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(checkCorpusDir, CheckImagesLockFile))
	if err != nil {
		t.Fatal(err)
	}
	lock := ParseCheckImageLock(data)
	if lock.Err != nil {
		t.Fatal(lock.Err)
	}
	return lock
}

func checkCorpusFiles(t *testing.T, sub string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(checkCorpusDir, sub, "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no corpus files under %s: %v", sub, err)
	}
	sort.Strings(files)
	return files
}

func checkRuleSet(fs []CheckSpecFinding) []string {
	var out []string
	for _, f := range fs {
		if !slices.Contains(out, f.Rule) {
			out = append(out, f.Rule)
		}
	}
	sort.Strings(out)
	return out
}

// checkSpecDocSection returns the text of the `## <heading>` section.
func checkSpecDocSection(t *testing.T, doc, heading string) string {
	t.Helper()
	i := strings.Index(doc, "\n## "+heading+"\n")
	if i < 0 {
		t.Fatalf("spec has no %q section", "## "+heading)
	}
	rest := doc[i+len("\n## "+heading+"\n"):]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// checkSpecYAMLFields is every yaml field path of CheckSpec, dotted, with list
// elements adding no segment (spec/check-spec-v1.md §2's convention).
func checkSpecYAMLFields(t reflect.Type, prefix string, out map[string]bool) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := 0; i < t.NumField(); i++ {
		tag := strings.Split(t.Field(i).Tag.Get("yaml"), ",")[0]
		if tag == "" || tag == "-" {
			continue
		}
		p := tag
		if prefix != "" {
			p = prefix + "." + tag
		}
		out[p] = true
		checkSpecYAMLFields(t.Field(i).Type, p, out)
	}
}

// regression: statusgen/54
func TestCheckSpecDocExample(t *testing.T) {
	raw, err := os.ReadFile("../spec/check-spec-v1.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)

	// The worked example validates clean.
	ex := checkSpecDocSection(t, doc, "Worked example")
	m := regexp.MustCompile("(?s)```yaml\n(.*?)```").FindStringSubmatch(ex)
	if m == nil {
		t.Fatal("no fenced yaml block under ## Worked example")
	}
	if got := ValidateCheckSpec("docs/streams/example/checks/07/2.yaml", []byte(m[1]), checkCorpusLock(t)); len(got) != 0 {
		t.Fatalf("worked example is not clean: %v", got)
	}
	spec, _ := DecodeCheckSpec([]byte(m[1]))
	if spec == nil || spec.Discriminates == nil || spec.Discriminates.Form != "base" {
		t.Fatal("worked example must say discriminates: base")
	}
	hasCompare := false
	for _, x := range spec.Expect {
		hasCompare = hasCompare || x.CompareTo != nil
	}
	if !hasCompare {
		t.Fatal("worked example must carry a compare_to matcher")
	}

	// The spec's field list equals the Go type's yaml tags, both ways.
	docFields := map[string]bool{}
	cellRe := regexp.MustCompile("`([A-Za-z0-9_.-]+)`")
	for _, line := range strings.Split(checkSpecDocSection(t, doc, "2. Fields"), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 3 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") {
			continue
		}
		for _, c := range cellRe.FindAllStringSubmatch(cells[1], -1) {
			docFields[c[1]] = true
		}
	}
	goFields := map[string]bool{}
	checkSpecYAMLFields(reflect.TypeOf(CheckSpec{}), "", goFields)
	for f := range docFields {
		if !goFields[f] {
			t.Errorf("spec field %q is not a yaml tag of CheckSpec", f)
		}
	}
	for f := range goFields {
		if !docFields[f] {
			t.Errorf("CheckSpec yaml tag %q is not in the spec's field list", f)
		}
	}

	// The spec's rule list equals the validator's rule set, both ways and in
	// order, and every rule in that set is one the code actually emits.
	var docRules []string
	ruleRe := regexp.MustCompile("^[0-9]+\\. `([a-z-]+)` ")
	for _, line := range strings.Split(checkSpecDocSection(t, doc, "7. Lint rules"), "\n") {
		if r := ruleRe.FindStringSubmatch(line); r != nil {
			docRules = append(docRules, r[1])
		}
	}
	if !slices.Equal(docRules, checkSpecRuleIDs) {
		t.Errorf("spec rule list %v != validator rules %v", docRules, checkSpecRuleIDs)
	}
	emitted := checkEmittedRules(t)
	for _, r := range checkSpecRuleIDs {
		if !emitted[r] {
			t.Errorf("rule %q is listed but never emitted by the corpus or the verb", r)
		}
	}
	for r := range emitted {
		if !slices.Contains(checkSpecRuleIDs, r) {
			t.Errorf("rule %q is emitted but not in the rule list", r)
		}
	}
}

// checkEmittedRules runs the invalid corpus and a risk-yes tree through the
// code and returns every rule id it emitted.
func checkEmittedRules(t *testing.T) map[string]bool {
	t.Helper()
	lock := checkCorpusLock(t)
	out := map[string]bool{}
	for _, f := range checkCorpusFiles(t, "invalid") {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range ValidateCheckSpec(checkCorpusPath, data, lock) {
			out[x.Rule] = true
		}
	}
	root := checkRiskYesTree(t)
	var buf bytes.Buffer
	runChecksLint([]string{"--root", root}, &buf, &buf)
	for _, r := range checkSpecRuleIDs {
		if strings.Contains(buf.String(), ": "+r+": ") {
			out[r] = true
		}
	}
	return out
}

// checkRiskYesTree copies tree-clean with its brief's risk answers turned to
// one yes, so its non-risk-bearing checks must be refused.
func checkRiskYesTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(checkCorpusDir, "tree-clean")
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.HasSuffix(p, ".md") {
			data = bytes.Replace(data, []byte("customer: no"), []byte("customer: yes"), 1)
		}
		dst := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// regression: statusgen/54
func TestCheckSpecValidCorpus(t *testing.T) {
	lock := checkCorpusLock(t)
	lanes := map[string]bool{}
	riskBase := false
	for _, f := range checkCorpusFiles(t, "valid") {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if got := ValidateCheckSpec(checkCorpusPath, data, lock); len(got) != 0 {
			t.Errorf("%s: want clean, got %v", f, got)
			continue
		}
		c, _ := DecodeCheckSpec(data)
		lanes[c.Lane] = true
		if c.RiskBearing && c.Discriminates != nil && c.Discriminates.Form == "base" {
			riskBase = true
		}
		if c.Lane == checkLaneHuman && c.Run != nil {
			t.Errorf("%s: the human corpus check must have no run", f)
		}
	}
	for _, l := range checkLanes {
		if !lanes[l] {
			t.Errorf("valid corpus has no lane %s check", l)
		}
	}
	if !riskBase {
		t.Error("valid corpus has no risk-bearing check with discriminates: base")
	}
}

// regression: statusgen/54
func TestCheckSpecLintRefusals(t *testing.T) {
	lock := checkCorpusLock(t)
	covered := map[string]bool{}
	var names []string
	for _, f := range checkCorpusFiles(t, "invalid") {
		name := filepath.Base(f)
		names = append(names, name)
		rule, _, ok := strings.Cut(name, "--")
		if !ok || !slices.Contains(checkSpecRuleIDs, rule) {
			t.Errorf("%s: file name does not begin with a rule id and --", name)
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		got := ValidateCheckSpec(checkCorpusPath, data, lock)
		if rs := checkRuleSet(got); !slices.Equal(rs, []string{rule}) {
			t.Errorf("%s: want exactly rule %s, got %v", name, rule, got)
		}
		for _, x := range got {
			if x.CouldNotCheck {
				t.Errorf("%s: want a problem, got could-not-check %v", name, x)
			}
		}
		covered[rule] = true
	}
	for _, r := range checkSpecRuleIDs {
		if r != ruleRiskBearingBrief && !covered[r] {
			t.Errorf("no invalid corpus file for rule %s", r)
		}
	}
	// The cases the brief names, one file each.
	for _, want := range []string{
		"argv-array--scalar-argv", "shell-visible--bash-c-without-shell", "shell-visible--shell-without-shell-argv",
		"matcher-typed--free-text-expect", "gotest-anchored--unanchored-run", "credentials-lane--offline-credentials",
		"credential-shaped--gh-token-name", "credential-shaped--pem-in-env", "credential-shaped--pem-in-argv",
		"prose-only--offline-no-run", "id-path--mismatch", "unknown-field--extra-field", "api-version--wrong",
		"discriminates-set--empty-guard", "delivery-reserved--delivery-head", "image-locked--not-in-lock",
		"todo-marker--todo-value", "lane-environment--offline-service", "lane-environment--ci-host",
		"declared-names--host-declared", "guard-risk-bearing--guard", "obligation-set--unknown-word",
		"compare-nonvacuous--same-argv", "matcher-vacuous--dot-star", "lane-environment--offline-no-witness",
		"lane-environment--model-host", "credential-shaped--token-shaped-grant",
	} {
		if !slices.Contains(names, want+".yaml") {
			t.Errorf("invalid corpus lacks the case %s.yaml", want)
		}
	}
}

// regression: statusgen/54
func TestCheckSpecLintVerb(t *testing.T) {
	run := func(args ...string) (int, string) {
		var out, errb bytes.Buffer
		rc := runChecksLint(args, &out, &errb)
		return rc, out.String() + errb.String()
	}
	tree := func(n string) string { return filepath.Join(checkCorpusDir, n) }

	if rc, out := run("--root", tree("tree-clean")); rc != checksLintClean {
		t.Errorf("tree-clean: rc %d, want 0\n%s", rc, out)
	}
	rc, out := run("--root", tree("tree-bad"))
	if rc != checksLintProblem {
		t.Errorf("tree-bad: rc %d, want 1\n%s", rc, out)
	}
	for _, r := range []string{ruleCredentialsLane, ruleArgvArray, ruleLaneEnvironment} {
		if !strings.Contains(out, ": "+r+": ") {
			t.Errorf("tree-bad output does not name %s:\n%s", r, out)
		}
	}
	rc, out = run("--root", tree("tree-nolock"))
	if rc != checksLintCouldNotCheck || !strings.Contains(out, ": image-locked: could-not-check: ") {
		t.Errorf("tree-nolock: rc %d, want 3 with an image-locked could-not-check line\n%s", rc, out)
	}

	// A brief that answers a risk question yes refuses its non-risk checks.
	rc, out = run("--root", checkRiskYesTree(t))
	if rc != checksLintProblem || !strings.Contains(out, ": risk-bearing-brief: ") {
		t.Errorf("risk-yes tree: rc %d, want 1 with risk-bearing-brief\n%s", rc, out)
	}

	// No brief beside the check: could-not-check, never clean.
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "demo", "checks", "01")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(tree("tree-clean"), "docs", "streams", "demo", "checks", "01", "3.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "3.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	rc, out = run("--root", root)
	if rc != checksLintCouldNotCheck || !strings.Contains(out, ": risk-bearing-brief: could-not-check: ") {
		t.Errorf("no-brief tree: rc %d, want 3\n%s", rc, out)
	}

	if rc, _ := run("--bogus"); rc != checksLintUsage {
		t.Errorf("unknown flag: rc %d, want 2", rc)
	}
	var sink bytes.Buffer
	if rc := runChecks([]string{"fmt"}, &sink, &sink); rc != checksLintUsage {
		t.Errorf("unknown sub-verb: rc %d, want 2", rc)
	}
}

// regression: statusgen/54
func TestCheckSpecCredentialValues(t *testing.T) {
	lock := checkCorpusLock(t)
	base, err := os.ReadFile(filepath.Join(checkCorpusDir, "valid", "online.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// Token shapes are built at run time so no committed file carries one.
	body := strings.Repeat("SYNTHETIC", 3)
	for _, tok := range []string{
		"gh" + "p_" + body, "github" + "_pat_" + body, "gl" + "pat-" + body,
		"AK" + "IA" + "SYNTHETIC0000000", "-----" + "BEGIN SYNTHETIC LABEL" + "-----",
	} {
		for _, where := range []string{"grant", "env"} {
			var doc []byte
			if where == "grant" {
				doc = bytes.Replace(base, []byte("[registry-read]"), []byte(`["`+tok+`"]`), 1)
			} else {
				doc = bytes.Replace(base, []byte("  timeout: 1m\n"), []byte("  timeout: 1m\n  env:\n    SAMPLE: \""+tok+"\"\n"), 1)
			}
			if got := checkRuleSet(ValidateCheckSpec(checkCorpusPath, doc, lock)); !slices.Equal(got, []string{ruleCredentialShaped}) {
				t.Errorf("%s in %s: want credential-shaped, got %v", tok[:6], where, got)
			}
		}
	}
	// A secret with no recognisable shape is not caught: the spec says so.
	doc := bytes.Replace(base, []byte("  timeout: 1m\n"), []byte("  timeout: 1m\n  env:\n    SAMPLE: \"correct horse battery staple\"\n"), 1)
	if got := ValidateCheckSpec(checkCorpusPath, doc, lock); len(got) != 0 {
		t.Errorf("a shapeless value is documented as not caught, got %v", got)
	}
}

// regression: statusgen/54
func TestCheckSpecRenderedRiskTag(t *testing.T) {
	riskNo := map[string]string{"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}
	render := func(file string) (*CheckSpec, string) {
		data, err := os.ReadFile(filepath.Join(checkCorpusDir, "valid", file))
		if err != nil {
			t.Fatal(err)
		}
		c, fs := DecodeCheckSpec(data)
		if c == nil || len(fs) != 0 {
			t.Fatalf("%s: %v", file, fs)
		}
		class, env, cmd, exp := checkSpecRowCells(c)
		return c, "| # | Class | Env | Command | Expect |\n|---|-------|-----|---------|--------|\n| 1 | " +
			class + " | " + env + " | " + cmd + " | " + exp + " |\n"
	}
	selected := func(section string) (failFirst, unrun bool, rows []verifyRow) {
		rows = briefVerifyRows(section)
		failFirst = failFirstRiskyIDs(riskNo, rows)["1"]
		for _, f := range unrunFindings(riskNo, section, "") {
			if f.ID == "1" && f.RiskBearing {
				unrun = true
			}
		}
		return failFirst, unrun, rows
	}

	c, section := render("risk-bearing.yaml")
	if !c.RiskBearing {
		t.Fatal("risk-bearing.yaml must say risk-bearing: true")
	}
	ff, un, rows := selected(section)
	if len(rows) != 1 || rows[0].ID != "1" {
		t.Fatalf("the rendered row does not parse as one row:\n%s\n%+v", section, rows)
	}
	if !ff || !un {
		t.Errorf("risk-bearing row not selected (failFirstRiskyIDs %v, unrunFindings %v):\n%s", ff, un, section)
	}
	if !slices.Equal(rows[0].Obligations, c.Obligations) {
		t.Errorf("obligations %v did not come back from the Class cell, got %v", c.Obligations, rows[0].Obligations)
	}
	if !strings.HasSuffix(strings.TrimSpace(rows[0].Expect), "; "+checkSpecRiskTag) {
		t.Errorf("Expect cell %q does not end with the risk-bearing tag", rows[0].Expect)
	}

	c, section = render("offline.yaml")
	if c.RiskBearing {
		t.Fatal("offline.yaml must say risk-bearing: false")
	}
	if ff, un, _ := selected(section); ff || un {
		t.Errorf("non-risk row selected (failFirstRiskyIDs %v, unrunFindings %v):\n%s", ff, un, section)
	}
}
