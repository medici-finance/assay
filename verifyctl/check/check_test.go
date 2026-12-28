package check

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
)

const good = `
apiVersion: assay.dev/check/v1
id: s/01#1
lane: offline
intent: the tool refuses
image: verify-runner
sources:
  - {repo: o/subject, at: subject, path: /src/subject, modules: [tools/x]}
  - {repo: o/sibling, at: "pin:.versions", path: /src/sibling}
run:
  argv: [python3, -I, tools/x.py]
  env: {MODE: strict}
  timeout: 120s
  resources: {cpu: "1", memory: 2Gi}
expect:
  exit: 3
  output: {regex: '^REFUSED$', lines: ">=1"}
discriminates: base
triggers: ["tools/**"]
row-digest: sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
`

func spec(t *testing.T, yaml string) v1alpha1.VerifyRunSpec {
	t.Helper()
	c, err := Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	s := v1alpha1.VerifyRunSpec{Check: c, Image: "r/i@sha256:" + strings.Repeat("0", 64), Purpose: credit.Postmerge,
		Delivery: v1alpha1.Delivery{Base: b, Head: a}, Sources: []v1alpha1.ResolvedSource{{Repo: "o/subject", Commit: a}, {Repo: "o/sibling", Commit: b}}}
	return s
}

func validate(t *testing.T, s v1alpha1.VerifyRunSpec) error {
	t.Helper()
	var err error
	if s.SpecDigest, err = Digest(s.Check); err != nil {
		t.Fatal(err)
	}
	name, err := Name(s)
	if err != nil {
		t.Fatal(err)
	}
	return Validate(name, s)
}

func TestValidate(t *testing.T) {
	if err := validate(t, spec(t, good)); err != nil {
		t.Fatalf("the good spec is refused: %v", err)
	}
	for name, c := range map[string]struct {
		edit func(*v1alpha1.VerifyRunSpec)
		want string
	}{
		"online lane":   {func(s *v1alpha1.VerifyRunSpec) { s.Check.Lane = "online" }, "lane"},
		"no row-digest": {func(s *v1alpha1.VerifyRunSpec) { s.Check.RowDigest = "" }, "row-digest"},
		"two row digests": {func(s *v1alpha1.VerifyRunSpec) {
			s.Check.ConvertedFrom = "docs/streams/s/brief-01-x.md#1@sha256:" + strings.Repeat("0", 64)
		}, "converted-from"},
		"credentials":     {func(s *v1alpha1.VerifyRunSpec) { s.Check.Credentials = []string{"x"} }, "credentials"},
		"tagged image":    {func(s *v1alpha1.VerifyRunSpec) { s.Image = "r/i:latest" }, "pinned"},
		"unknown purpose": {func(s *v1alpha1.VerifyRunSpec) { s.Purpose = "later" }, "purpose"},
		"empty guard":     {func(s *v1alpha1.VerifyRunSpec) { s.Check.Discriminates = "guard" }, "guardReason"},
		"guard at base": {func(s *v1alpha1.VerifyRunSpec) {
			s.Check.Discriminates, s.Check.GuardReason, s.Purpose = "guard", "r", credit.PostmergeBase
		}, "no base run"},
		"base run at head": {func(s *v1alpha1.VerifyRunSpec) { s.Purpose = credit.PostmergeBase }, "delivery base"},
		"head run at base": {func(s *v1alpha1.VerifyRunSpec) {
			s.Purpose = credit.PremergeHead
			s.Sources[0].Commit = s.Delivery.Base
		}, "delivery head"},
		"branch as commit":     {func(s *v1alpha1.VerifyRunSpec) { s.Sources[1].Commit = "main" }, "full sha"},
		"source without a sha": {func(s *v1alpha1.VerifyRunSpec) { s.Sources = s.Sources[:1] }, "exactly one commit"},
		"other repo's sha":     {func(s *v1alpha1.VerifyRunSpec) { s.Sources[1].Repo = "o/other" }, "no commit"},
		"path outside /src":    {func(s *v1alpha1.VerifyRunSpec) { s.Check.Sources[1].Path = "/src/../etc" }, "path"},
		"same path twice":      {func(s *v1alpha1.VerifyRunSpec) { s.Check.Sources[1].Path = "/src/subject" }, "twice"},
		"module escapes":       {func(s *v1alpha1.VerifyRunSpec) { s.Check.Sources[0].Modules = []string{"../x"} }, "module"},
		"hidden shell":         {func(s *v1alpha1.VerifyRunSpec) { s.Check.Run.Argv = []string{"/bin/bash", "-euc", "true"} }, "shell: true"},
		"unanchored go test":   {func(s *v1alpha1.VerifyRunSpec) { s.Check.Run.Argv = []string{"go", "test", "-run", "TestX", "."} }, "anchored"},
		"whole-suite go test":  {func(s *v1alpha1.VerifyRunSpec) { s.Check.Run.Argv = []string{"go", "-C", "x", "test", "./..."} }, "anchored"},
		"silent go test": {func(s *v1alpha1.VerifyRunSpec) {
			s.Check.Run.Argv, s.Check.Expect.Output = []string{"go", "test", "-run=^TestX$", "."}, nil
		}, "matches nothing"},
		"no timeout":           {func(s *v1alpha1.VerifyRunSpec) { s.Check.Run.Timeout.Duration = 0 }, "timeout"},
		"reserved env":         {func(s *v1alpha1.VerifyRunSpec) { s.Check.Run.Env = map[string]string{"DELIVERY_BASE": "x"} }, "reserved"},
		"empty output matcher": {func(s *v1alpha1.VerifyRunSpec) { s.Check.Expect.Output = &v1alpha1.OutputMatch{} }, "no matcher"},
		"broken regex":         {func(s *v1alpha1.VerifyRunSpec) { s.Check.Expect.Output.Regex = "(" }, "regex"},
	} {
		s := spec(t, good)
		c.edit(&s)
		if err := validate(t, s); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error about %q", name, err, c.want)
		}
	}
}

func TestDigestAndNameBindTheInputs(t *testing.T) {
	s := spec(t, good)
	d1, _ := Digest(s.Check)
	s.SpecDigest = d1
	n1, _ := Name(s)
	seen := map[string]string{n1: "original"}
	for name, edit := range map[string]func(*v1alpha1.VerifyRunSpec){
		"commit":  func(s *v1alpha1.VerifyRunSpec) { s.Sources[1].Commit = strings.Repeat("c", 40) },
		"purpose": func(s *v1alpha1.VerifyRunSpec) { s.Purpose = credit.Drift },
		"attempt": func(s *v1alpha1.VerifyRunSpec) { s.Attempt = 1 },
		"spec":    func(s *v1alpha1.VerifyRunSpec) { s.Check.Expect.Exit = 4; s.SpecDigest, _ = Digest(s.Check) },
	} {
		s := spec(t, good)
		s.SpecDigest = d1
		edit(&s)
		n, _ := Name(s)
		if other, dup := seen[n]; dup {
			t.Errorf("%s gives the same name as %s", name, other)
		}
		seen[n] = name
	}
	s = spec(t, good)
	s.SpecDigest, s.Check.Expect.Exit = d1, 0
	n, _ := Name(s)
	if err := Validate(n, s); err == nil || !strings.Contains(err.Error(), "specDigest") {
		t.Errorf("a changed check under the old digest: %v", err)
	}
	if err := Validate("vr-other", spec(t, good)); err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("a wrong name: %v", err)
	}
}

func TestParseRefusesWhatItCannotEvaluate(t *testing.T) {
	if _, err := Parse([]byte(good + "stdout: x\n")); err == nil {
		t.Error("an unknown field was ignored")
	}
	if _, err := Parse([]byte(strings.Replace(good, "lines:", "xpath:", 1))); err == nil {
		t.Error("an unknown matcher was ignored")
	}
}

func TestValidateNewFields(t *testing.T) {
	output := func(o string) string { return strings.Replace(good, `{regex: '^REFUSED$', lines: ">=1"}`, o, 1) }
	fixture := func(f string) string { return good + "fixtures: [" + f + "]\n" }
	argv := func(a string) string { return strings.Replace(good, "[python3, -I, tools/x.py]", a, 1) }
	for name, c := range map[string]struct {
		yaml string
		ok   bool
	}{
		"number":                    {output(`{number: ">=2"}`), true},
		"number is no bound":        {output(`{number: "many"}`), false},
		"empty contains":            {output(`{contains: [""]}`), false},
		"empty absent":              {output(`{absent: [""]}`), false},
		"digest":                    {output(`{digest: "sha256:` + strings.Repeat("0", 64) + `"}`), true},
		"short digest":              {output(`{digest: "sha256:00"}`), false},
		"jsonpath":                  {output(`{jsonpath: [{path: "{.a}", equals: "1"}]}`), true},
		"jsonpath without braces":   {output(`{jsonpath: [{path: "a", equals: "a"}]}`), false},
		"jsonpath does not parse":   {output(`{jsonpath: [{path: "{.a[}", equals: "1"}]}`), false},
		"jsonpath filter":           {output(`{jsonpath: [{path: "{.a[?(@.b==1)].c}", equals: "1"}]}`), false},
		"compare_to":                {output(`{compare_to: {argv: [cat, x]}}`), true},
		"compare_to without argv":   {output(`{compare_to: {argv: []}}`), false},
		"compare_to hidden shell":   {output(`{compare_to: {argv: [bash, -c, x]}}`), false},
		"compare_to declared shell": {output(`{compare_to: {argv: [bash, -c, x], shell: true}}`), true},
		"no matcher":                {output(`{}`), false},
		"fixture":                   {fixture(`{name: bad.json, ref: "git:x/bad.json"}`), true},
		"fixture from a registry":   {fixture(`{name: a, ref: "oci:x"}`), false},
		"fixture outside":           {fixture(`{name: a, ref: "git:../x"}`), false},
		"fixture named by a path":   {fixture(`{name: ../a, ref: "git:x"}`), false},
		"fixture twice":             {fixture(`{name: a, ref: "git:x"}, {name: a, ref: "git:y"}`), false},
		"sibling at main":           {strings.Replace(good, `"pin:.versions"`, "main", 1), true},
		"sibling at a branch":       {strings.Replace(good, `"pin:.versions"`, "develop", 1), false},
		"sibling pin outside":       {strings.Replace(good, `"pin:.versions"`, `"pin:../x"`, 1), false},
		"hidden shell after -o":     {argv("[bash, -o, pipefail, -c, x]"), false},
		"script with -c of its own": {argv("[bash, x.sh, -c]"), true},
		"go test with contains":     {output(`{contains: ["--- PASS: TestX ("]}`), true},
	} {
		if name == "go test with contains" {
			c.yaml = strings.Replace(c.yaml, "[python3, -I, tools/x.py]", "[go, test, -run, ^TestX$, .]", 1)
		}
		if err := validate(t, spec(t, c.yaml)); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOnePlainProgram(t *testing.T) {
	for argv, inline := range map[string]bool{
		"env bash -c x": true, "/usr/bin/env go test ./...": true, "busybox sh -c x": true, "timeout 5 go test ./...": true, "xargs rm": true,
		"python3 -c x": true, "python3.13 -Ic x": true, "/usr/bin/python3 -W ignore -c x": true, "perl -MPOSIX -lne x": true, "ruby -e x": true,
		"node --eval x": true, "bash -euo pipefail -c x": true, "bash --rcfile y -c x": true, "bash -co pipefail x": true, "ash -c x": true,
		"pwsh -Command x": true, "find . -exec sh -c x ;": true,
		"python3 -I tools/x.py -c": false, "python3 -m compileall -c": false, "perl -Ilib/e tools/x.pl": false, "bash tools/x.sh -c": false,
		"grep -c python3 file": false, "tools/env.sh -c": false, "statusgen --root . --lint": false, "diff -r a b": false,
	} {
		s := spec(t, good)
		s.Check.Run.Argv = strings.Fields(argv)
		if err := validate(t, s); (err != nil) != inline {
			t.Errorf("%s: %v", argv, err)
		}
		if s.Check.Run.Shell = true; validate(t, s) != nil && !strings.Contains(argv, "go test") {
			t.Errorf("%s is refused with shell: true: %v", argv, validate(t, s))
		}
	}
}

func TestAnchoredRun(t *testing.T) {
	for run, ok := range map[string]bool{
		"^TestA$": true, "^(TestA|TestB)$": true, "^(?:TestA|TestB)$": true, "^TestA$|^TestB$": true, "^TestA$/^sub$": true, "^Test(A|B)C$": true,
		"^TestA|TestB$": false, "^TestA$|TestB$": false, "^TestA|^TestB$": false, "^TestA/sub$": false, "^TestA$/sub$": false, "^(TestA|TestB$": false, "TestA$": false, "^": false, "": false,
	} {
		for _, flag := range []string{"-run", "-test.run"} {
			s := spec(t, good)
			s.Check.Run.Argv = []string{"go", "test", flag, run, "."}
			if err := validate(t, s); (err == nil) != ok {
				t.Errorf("%s %s: %v", flag, run, err)
			}
		}
	}
}

func TestResourcesAreBounded(t *testing.T) {
	for v, ok := range map[string]bool{"cpu=4": true, "memory=8Gi": true, "cpu=4001m": false, "memory=9Gi": false, "memory=0": false, "cpu=-1": false, "cpu=x": false, "nvidia.com/gpu=1": false} {
		s := spec(t, good)
		name, q, _ := strings.Cut(v, "=")
		s.Check.Run.Resources = map[string]string{name: q}
		if err := validate(t, s); (err == nil) != ok {
			t.Errorf("%s: %v", v, err)
		}
	}
}

func TestOnlyAGuardMayUseTheDelivery(t *testing.T) {
	for _, edit := range []func(*v1alpha1.Check){
		func(c *v1alpha1.Check) { c.Run.Argv = []string{"tools/x", "${DELIVERY_HEAD:?}"} },
		func(c *v1alpha1.Check) {
			c.Expect.Output.CompareTo = &v1alpha1.CompareTo{Argv: []string{"tools/x", "$DELIVERY_BASE"}}
		},
	} {
		s := spec(t, good)
		edit(&s.Check)
		if err := validate(t, s); err == nil || !strings.Contains(err.Error(), "guard checks only") {
			t.Errorf("a check that is proven at the base: %v", err)
		}
		s.Check.Discriminates, s.Check.GuardReason = "guard", "about the delivery"
		if err := validate(t, s); err != nil {
			t.Errorf("a guard: %v", err)
		}
	}
}

func TestEvaluate(t *testing.T) {
	eq := func(s string) *v1alpha1.OutputMatch { return &v1alpha1.OutputMatch{Equals: &s} }
	for _, c := range []struct {
		name string
		e    v1alpha1.Expect
		exit int32
		out  string
		want bool
	}{
		{"exit only", v1alpha1.Expect{Exit: 0}, 0, "anything", true},
		{"wrong exit", v1alpha1.Expect{Exit: 0}, 1, "", false},
		{"equals", v1alpha1.Expect{Output: eq("a\nb")}, 0, "a\nb\n", true},
		{"equals empty", v1alpha1.Expect{Output: eq("")}, 0, "x", false},
		{"regex on one line", v1alpha1.Expect{Output: &v1alpha1.OutputMatch{Regex: "^b$"}}, 0, "a\nb\nc\n", true},
		{"regex anchors", v1alpha1.Expect{Output: &v1alpha1.OutputMatch{Regex: "^b$"}}, 0, "abc", false},
		{"good output, wrong exit", v1alpha1.Expect{Output: &v1alpha1.OutputMatch{Regex: "b"}}, 2, "b", false},
		{"lines none", v1alpha1.Expect{Output: &v1alpha1.OutputMatch{Lines: "0"}}, 0, "", true},
		{"lines exact", v1alpha1.Expect{Output: &v1alpha1.OutputMatch{Lines: "2"}}, 0, "a\nb", true},
		{"lines too many", v1alpha1.Expect{Output: &v1alpha1.OutputMatch{Lines: "2"}}, 0, "a\nb\nc\n", false},
		{"lines at least", v1alpha1.Expect{Output: &v1alpha1.OutputMatch{Lines: ">=2"}}, 0, "a\nb\nc\n", true},
		{"lines at most", v1alpha1.Expect{Output: &v1alpha1.OutputMatch{Lines: "<=2"}}, 0, "a\nb\nc\n", false},
	} {
		if got, m := Evaluate(c.e, c.exit, []byte(c.out), nil); got != c.want {
			t.Errorf("%s: %v %v", c.name, got, m)
		}
	}
}

func TestEvaluateNewMatchers(t *testing.T) {
	path := func(p, want string) v1alpha1.OutputMatch {
		return v1alpha1.OutputMatch{JSONPath: []v1alpha1.JSONPathMatch{{Path: p, Equals: want}}}
	}
	cmp := v1alpha1.OutputMatch{CompareTo: &v1alpha1.CompareTo{Argv: []string{"x"}}}
	for _, c := range []struct {
		name    string
		o       v1alpha1.OutputMatch
		out     string
		derived *Derived
		want    bool
	}{
		{"number", v1alpha1.OutputMatch{Number: ">=3"}, "9 x\n12\n\n", nil, true},
		{"number too small", v1alpha1.OutputMatch{Number: ">=3"}, "9\n2\n", nil, false},
		{"number absent", v1alpha1.OutputMatch{Number: ">=0"}, "none", nil, false},
		{"number too big to read", v1alpha1.OutputMatch{Number: ">=0"}, strings.Repeat("9", 30), nil, false},
		{"contains all", v1alpha1.OutputMatch{Contains: []string{"a", "b"}}, "ab", nil, true},
		{"contains one of two", v1alpha1.OutputMatch{Contains: []string{"a", "b"}}, "a", nil, false},
		{"absent", v1alpha1.OutputMatch{Absent: []string{"a"}}, "b", nil, true},
		{"not absent", v1alpha1.OutputMatch{Absent: []string{"b", "a"}}, "a", nil, false},
		{"digest", v1alpha1.OutputMatch{Digest: "sha256:87428fc522803d31065e7bce3cf03fe475096631e5e07bbd7a0fde60c4cf25c7"}, "a\n", nil, true},
		{"digest counts the last newline", v1alpha1.OutputMatch{Digest: "sha256:87428fc522803d31065e7bce3cf03fe475096631e5e07bbd7a0fde60c4cf25c7"}, "a", nil, false},
		{"jsonpath string", path("{.a[1].b}", "x"), `{"a":[1,{"b":"x"}]}`, nil, true},
		{"jsonpath other value", path("{.a}", "y"), `{"a":"x"}`, nil, false},
		{"jsonpath big integer", path("{.a}", "9007199254740993"), `{"a":9007199254740993}`, nil, true},
		{"jsonpath bool", path("{.a}", "true"), `{"a":true}`, nil, true},
		{"jsonpath missing key", path("{.b}", ""), `{"a":1}`, nil, false},
		{"jsonpath many values", path("{.a[*]}", "1"), `{"a":[1,1]}`, nil, false},
		{"jsonpath two documents", path("{.a}", "1"), `{"a":1}{"a":2}`, nil, false},
		{"jsonpath not json", path("{.a}", ""), "x", nil, false},
		{"compare same", cmp, "v\n", &Derived{0, []byte("v\n")}, true},
		{"compare other", cmp, "v\n", &Derived{0, []byte("w\n")}, false},
		{"compare failed", cmp, "v\n", &Derived{1, []byte("v\n")}, false},
		{"compare empty", cmp, "", &Derived{0, nil}, false},
		{"compare never ran", cmp, "", nil, false},
	} {
		if got, m := Evaluate(v1alpha1.Expect{Output: &c.o}, 0, []byte(c.out), c.derived); got != c.want {
			t.Errorf("%s: %v %v", c.name, got, m)
		}
	}
}
