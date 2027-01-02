package domain

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func contextFixture(t *testing.T) EvaluationContext { return readContext(t, "valid") }

func readContext(t *testing.T, name string) EvaluationContext {
	t.Helper()
	b, e := os.ReadFile("../testdata/domain/context/" + name + ".json")
	if e != nil {
		t.Fatal(e)
	}
	c, e := DecodeContext(b)
	if e != nil {
		t.Fatal(e)
	}
	return c
}

func TestContextInputs(t *testing.T) {
	c := contextFixture(t)
	wantBytes, e := os.ReadFile("../testdata/domain/context/fingerprint.txt")
	if e != nil {
		t.Fatal(e)
	}
	want := strings.TrimSpace(string(wantBytes))
	got, e := c.Fingerprint()
	if e != nil || got != want {
		t.Fatalf("fixed fingerprint: %s %v want %s", got, e, want)
	}
	changes := map[string]func(*EvaluationContext){
		"work": func(x *EvaluationContext) { x.Work.Attempt = x.Work.Node + ".a2" },
		"candidate": func(x *EvaluationContext) {
			x.Candidate.Tree = strings.Repeat("b", 40)
			x.Acceptance.Candidate = x.Candidate
		},
		"acceptance":        func(x *EvaluationContext) { x.Acceptance.Version++ },
		"acceptance-digest": func(x *EvaluationContext) { x.Acceptance.Digest = "sha256:" + strings.Repeat("b", 64) },
		"requirements":      func(x *EvaluationContext) { x.Acceptance.RequiredFacts = append(x.Acceptance.RequiredFacts, "review") },
		"source":            func(x *EvaluationContext) { x.Sources[0].Digest = "sha256:" + strings.Repeat("b", 64) },
		"fact":              func(x *EvaluationContext) { x.Facts[0].Digest = "sha256:" + strings.Repeat("b", 64) },
		"evaluator":         func(x *EvaluationContext) { x.Evaluator.Version = "statusgen-evaluation/next" },
		"evaluator-policy":  func(x *EvaluationContext) { x.Evaluator.PolicyDigest = strings.Repeat("b", 64) },
		"query":             func(x *EvaluationContext) { x.QueryDigest = "sha256:" + strings.Repeat("b", 64) },
		"options":           func(x *EvaluationContext) { x.OptionsDigest = "sha256:" + strings.Repeat("b", 64) },
		"policy":            func(x *EvaluationContext) { x.PolicyDigest = "sha256:" + strings.Repeat("b", 64) },
		"environment":       func(x *EvaluationContext) { x.EnvironmentDigest = "sha256:" + strings.Repeat("b", 64) },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			x := contextFixture(t)
			change(&x)
			fp, e := x.Fingerprint()
			if e != nil || fp == got {
				t.Fatalf("input omitted: %s %v", fp, e)
			}
			if CheckApplicability(c, x, "2026-10-28T10:02:00Z").State != "reevaluate" {
				t.Fatal("changed context reused")
			}
		})
	}
	for name, change := range map[string]func(*EvaluationContext){
		"epoch":      func(x *EvaluationContext) { x.AccessEpoch++ },
		"generation": func(x *EvaluationContext) { x.Generation++ },
	} {
		t.Run("currency-"+name, func(t *testing.T) {
			x := contextFixture(t)
			change(&x)
			fp, e := x.Fingerprint()
			if e != nil || fp != got {
				t.Fatal("currency changed derivation")
			}
			if CheckApplicability(c, x, "2026-10-28T10:02:00Z").State != "reevaluate" {
				t.Fatal("stale currency reused")
			}
		})
	}
	for name, change := range map[string]func(*EvaluationContext){
		"empty-requires":     func(x *EvaluationContext) { x.Requires = []string{} },
		"duplicate-requires": func(x *EvaluationContext) { x.Requires = []string{"context@1", "context@1"} },
		"version":            func(x *EvaluationContext) { x.Schema = "future" },
		"capability":         func(x *EvaluationContext) { x.Requires = []string{"future@1"} },
		"evaluator":          func(x *EvaluationContext) { x.Evaluator = EvaluatorIdentity{} },
		"membership":         func(x *EvaluationContext) { x.Dependencies = nil },
		"coverage":           func(x *EvaluationContext) { x.Coverage = coverageCouldNotCheck },
		"sources":            func(x *EvaluationContext) { x.Sources = nil },
		"facts":              func(x *EvaluationContext) { x.Facts = nil },
		"options":            func(x *EvaluationContext) { x.OptionsDigest = "" },
		"epoch":              func(x *EvaluationContext) { x.AccessEpoch = 0 },
		"bounds":             func(x *EvaluationContext) { x.Bounds = nil },
	} {
		t.Run("missing-"+name, func(t *testing.T) {
			x := contextFixture(t)
			change(&x)
			if _, e := x.Fingerprint(); e == nil {
				t.Fatal("incomplete context fingerprinted")
			}
			if CheckApplicability(c, x, "2026-10-28T10:02:00Z").State != "held" {
				t.Fatal("incomplete context reused")
			}
		})
	}
	// Set permutations are canonical and must not mutate the caller's slices.
	x := contextFixture(t)
	x.Dependencies[0], x.Dependencies[1] = x.Dependencies[1], x.Dependencies[0]
	x.Bounds[0], x.Bounds[1] = x.Bounds[1], x.Bounds[0]
	before, _ := json.Marshal(x)
	fp, e := x.Fingerprint()
	after, _ := json.Marshal(x)
	if e != nil || fp != got || string(before) != string(after) {
		t.Fatalf("canonical set order: %s %v", fp, e)
	}
	x = contextFixture(t)
	x.Acceptance.Version = 9007199254740993
	a, _ := x.Fingerprint()
	x.Acceptance.Version--
	b, _ := x.Fingerprint()
	if a == b {
		t.Fatal("integer precision lost")
	}
}

func TestContextExpiry(t *testing.T) {
	c := contextFixture(t)
	for _, kind := range []string{"lease", "access", "evaluation"} {
		t.Run(kind, func(t *testing.T) {
			x := contextFixture(t)
			x.Bounds = []ValidityBound{{"lease", "2026-10-28T11:00:00Z"}, {"access", "2026-10-28T11:00:00Z"}}
			if kind == "evaluation" {
				x.Bounds = append(x.Bounds, ValidityBound{kind, "2026-10-28T10:10:00Z"})
			} else {
				for i := range x.Bounds {
					if x.Bounds[i].Kind == kind {
						x.Bounds[i].ExpiresAt = "2026-10-28T10:10:00Z"
					}
				}
			}
			for _, tt := range []struct{ at, want string }{{"2026-10-28T10:09:59Z", "reusable"}, {"2026-10-28T10:10:00Z", "reevaluate"}, {"2026-10-28T10:10:01Z", "reevaluate"}} {
				if got := CheckApplicability(x, x, tt.at); got.State != tt.want {
					t.Fatalf("%s: %+v", tt.at, got)
				}
			}
		})
	}
	current := readContext(t, "current")
	for _, now := range []string{"", "unavailable", "2026-10-28T10:02:00.5Z", "2026-10-28T10:02:00+00:00"} {
		if got := CheckApplicability(c, current, now); got != (Applicability{"held", "context-time-unavailable"}) {
			t.Fatalf("invalid time reason: %+v", got)
		}
	}
	for _, now := range []string{"2026-10-28T09:59:59Z", "2026-10-28T10:00:30Z"} {
		if got := CheckApplicability(c, current, now); got != (Applicability{"held", "context-time-before-cutoff"}) {
			t.Fatalf("before-current-cutoff reason: %+v", got)
		}
	}
	// Either side can have the later cutoff. Inverting the independently loaded
	// fixtures makes only the cached half decisive; checking current twice fails.
	if got := CheckApplicability(current, c, "2026-10-28T10:00:30Z"); got != (Applicability{"held", "context-time-before-cutoff"}) {
		t.Fatalf("cached cutoff ignored: %+v", got)
	}
	for _, expiry := range []string{"2026-10-28T10:00:00Z", "2026-10-28T09:59:59Z"} {
		invalid := contextFixture(t)
		invalid.Bounds[0].ExpiresAt = expiry
		requireCode(t, invalid.Validate(), "context-bound-before-cutoff")
		if CheckApplicability(invalid, current, "2026-10-28T10:02:00Z").State != "held" || CheckApplicability(current, invalid, "2026-10-28T10:02:00Z").State != "held" {
			t.Fatal("inverted receipt window not held")
		}
	}

	if got := CheckApplicability(c, current, "2026-10-28T10:02:00Z"); got.State != "reusable" {
		t.Fatalf("independently renewed context: %+v", got)
	}
	// Both receipts remain bounded: renewal cannot erase the old receipt's bound.
	if CheckApplicability(c, current, "2026-10-28T10:10:00Z").State != "reevaluate" {
		t.Fatal("cached expiry erased by renewal")
	}
	for _, kind := range []string{"lease", "access", "evaluation"} {
		x := readContext(t, "current")
		if kind == "evaluation" {
			x.Bounds = append(x.Bounds, ValidityBound{kind, "2026-10-28T10:02:00Z"})
		} else {
			for i := range x.Bounds {
				if x.Bounds[i].Kind == kind {
					x.Bounds[i].ExpiresAt = "2026-10-28T10:02:00Z"
				}
			}
		}
		if CheckApplicability(c, x, "2026-10-28T10:02:00Z").State != "reevaluate" {
			t.Fatal("shortened current bound ignored: " + kind)
		}
	}

}

func TestContextMembership(t *testing.T) {
	c := contextFixture(t)
	for _, kind := range []string{"removed", "discovered", "value"} {
		t.Run(kind, func(t *testing.T) {
			x := contextFixture(t)
			switch kind {
			case "removed":
				x.Dependencies = x.Dependencies[:1]
			case "discovered":
				x.Dependencies[1].Present = true
			case "value":
				x.Dependencies[0].Digest = "sha256:" + strings.Repeat("b", 64)
			}
			x.DependencyDigest, _ = DependencySetDigest(x.Dependencies)
			if CheckApplicability(c, x, "2026-10-28T10:02:00Z").State != "reevaluate" {
				t.Fatal("membership change reused")
			}
		})
	}
	for _, coverage := range []string{coverageMissing, coverageCouldNotCheck} {
		x := contextFixture(t)
		x.Coverage = coverage
		if CheckApplicability(x, x, "2026-10-28T10:02:00Z").State != "held" {
			t.Fatal("incomplete coverage selectively reused")
		}
	}
	x := contextFixture(t)
	x.Dependencies = append(x.Dependencies, x.Dependencies[0])
	if _, e := x.Fingerprint(); e == nil {
		t.Fatal("duplicate accepted")
	}
}

func TestContextSchema(t *testing.T) {
	s := readSchema(t, "evaluation-context-v1")
	onlyKnownKeys(t, s)
	b, e := os.ReadFile("../testdata/domain/context/valid.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = accepts(s, b); e != nil {
		t.Fatal(e)
	}
	independent, e := os.ReadFile("../testdata/domain/context/current.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = accepts(s, independent); e != nil {
		t.Fatal(e)
	}
	var fields map[string]json.RawMessage
	if e = json.Unmarshal(b, &fields); e != nil {
		t.Fatal(e)
	}
	spec, e := os.ReadFile("../../spec/evaluation-context-v1.md")
	if e != nil {
		t.Fatal(e)
	}
	for key := range fields {
		if !strings.Contains(string(spec), "`"+key+"`") {
			t.Errorf("spec lacks %s", key)
		}
		var reduced map[string]json.RawMessage
		_ = json.Unmarshal(b, &reduced)
		delete(reduced, key)
		raw, _ := json.Marshal(reduced)
		if accepts(s, raw) == nil {
			t.Errorf("mandatory field omitted: %s", key)
		}
		if _, e := DecodeContext(raw); e == nil {
			t.Errorf("the reader takes a document without %s", key)
		}
	}
	required := s["required"].([]any)
	if len(required) != len(fields) || reflect.TypeOf(EvaluationContext{}).NumField() != len(fields) {
		t.Fatal("wire field inventory drift")
	}
	for _, name := range []string{"unknown-field", "missing-evaluator", "bad-digest", "unknown-version", "empty-requires", "duplicate-requires"} {
		raw, e := os.ReadFile("../testdata/domain/context/" + name + ".json")
		if e != nil {
			t.Fatal(e)
		}
		if _, e := DecodeContext(raw); e == nil {
			t.Errorf("the reader takes %s", name)
		}
		if accepts(s, raw) == nil {
			t.Errorf("negative fixture passed: %s", name)
		}
	}
	c := contextFixture(t)
	if e = c.Validate(); e != nil {
		t.Fatal(e)
	}
	encoded, _ := json.Marshal(c)
	for _, secret := range []string{"token", "credential", "password", "bearer"} {
		if strings.Contains(strings.ToLower(string(encoded)), secret) {
			t.Fatal("secret payload serialized")
		}
	}
}

// Nothing in a document may be dropped, defaulted or read twice.
func TestContextDocument(t *testing.T) {
	b, e := os.ReadFile("../testdata/domain/context/valid.json")
	if e != nil {
		t.Fatal(e)
	}
	whole := string(b)
	for name, edit := range map[string][2]string{
		"nested field missing": {`"present": false,`, ``},
		"nested field unknown": {`"present": false,`, `"present": false, "note": "x",`},
		"field null":           {`"present": false,`, `"present": null,`},
		"field repeated":       {`"access-epoch": 1,`, `"access-epoch": 1, "access-epoch": 1,`},
		"other spelling":       {`"access-epoch"`, `"Access-Epoch"`},
		"bad fact":             {`"eligibility",`, `"coverage",`},
	} {
		if !strings.Contains(whole, edit[0]) {
			t.Fatalf("%s: the fixture has no %s", name, edit[0])
		}
		if _, e := DecodeContext([]byte(strings.Replace(whole, edit[0], edit[1], 1))); e == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	_, e = DecodeContext([]byte(whole + "{}"))
	requireCode(t, e, "context-document")
	x := contextFixture(t)
	x.Acceptance.RequiredFacts = nil
	requireCode(t, x.Validate(), "context-required-facts-missing")
}
