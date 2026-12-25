package importer

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/check"
)

// front is a brief with these checks in its front matter, and a table that asks nothing.
func front(checks string) string {
	return "---\nid: s/01a\n" + checks + "---\n# T\n\n## Verify\n\n| Input | Answer |\n|---|---|\n| a | b |\n"
}

func TestTypedChecks(t *testing.T) {
	const ls = "checks:\n  - {id: \"1\", class: ci, run: 'test -f x', expect: [{kind: exit, value: \"0\"}]"
	for more, kind := range map[string]string{
		"":                                 "",
		", env: tree":                      "",
		", repos: [sib]":                   "",
		", repos: [o/sib]":                 "",
		", repos: [p/sib]":                 "repository",
		", repos: [other]":                 "repository",
		", repos: [../sib]":                "repository",
		", repos: [sib], in: sib":          "repository",
		", repos: [sib@" + sha("a") + "]":  "repository",
		", needs: [forge]":                 "live",
		", env: \"host:mac\"":              "live",
		", env: \"host::DEVENV_X\"":        "live",
		", env: \"service:db\"":            "live",
		", tags: [\"shell:pwsh\"]":         "tool",
		", tags: [mutation], timeout: 20m": "",
		", unmatched: [it is fast]":        "expect",
		", timeout: 2h":                    "invalid",
	} {
		res, err := newImporter(t).Import(briefFile, front(ls+more+"}\n"))
		if err != nil {
			t.Errorf("%s: %v", more, err)
			continue
		}
		if kind == "" && len(res.Files) != 1 || kind != "" && (len(res.Files) != 0 || res.Skipped[0].Reasons[0].Kind != kind) {
			t.Errorf("%s: %d files, %v, want %q", more, len(res.Files), res.Skipped, kind)
		}
	}
	for class, kind := range map[string]string{"host": "", "human": "person", "model": "model", "cluster": "live", "service": "live", "x": "command"} {
		res, err := newImporter(t).Import(briefFile, front(strings.Replace(ls+"}\n", "ci", class, 1)))
		if err != nil || (kind == "") != (len(res.Skipped) == 0) || kind != "" && res.Skipped[0].Reasons[0].Kind != kind {
			t.Errorf("class %s: %v %v, want %q", class, err, res.Skipped, kind)
		}
	}
	for name, text := range map[string]string{"none": front("checks: []\n"), "an unknown field": front(ls + ", x: 1}\n"), "one id twice": front(ls + "}\n" + strings.TrimPrefix(ls, "checks:\n") + "}\n")} {
		if _, err := newImporter(t).Import(briefFile, text); err == nil {
			t.Errorf("%s: imported", name)
		}
	}
	old := strings.TrimPrefix(table("9|ls|exit 0"), "---\nid: s/01a\n---\n")
	if ids, err := RowIDs(strings.Replace(front(""), "# T\n", old, 1)); err != nil || !slices.Equal(ids, []string{"9"}) {
		t.Errorf("without checks in the front matter the table gives %v, %v", ids, err)
	}
	for name, checks := range map[string]string{"one check": ls + "}\n", "an empty list": "checks: []\n"} {
		both := strings.Replace(front(checks), "# T\n", old, 1)
		if _, err := newImporter(t).Import(briefFile, both); err == nil {
			t.Errorf("%s and a table: imported", name)
		}
		if _, err := RowDigests(both); err == nil {
			t.Errorf("%s and a table: the rows were read", name)
		}
	}
}

func sha(c string) string { return strings.Repeat(c, 40) }

func TestTypedMatchers(t *testing.T) {
	out := func(o v1alpha1.OutputMatch) *v1alpha1.Expect { return &v1alpha1.Expect{Output: &o} }
	sum := "sha256:" + strings.Repeat("0", 64)
	for in, want := range map[string]*v1alpha1.Expect{
		`{kind: exit, value: "3"}`:                                                              {Exit: 3},
		`{kind: exit, op: ">=", value: "1"}`:                                                    nil,
		`{kind: exit, op: unknown, value: "2"}`:                                                 nil,
		`{kind: exit, value: "0"}, {kind: exit, value: "1"}`:                                    nil,
		`{kind: exit, value: "137"}`:                                                            nil,
		`{kind: stdout, value: " a.b"}`:                                                         out(v1alpha1.OutputMatch{Regex: `\A\s*a\.b\s*\z`}),
		`{kind: stdout, value: a}, {kind: stdout, op: regex, value: b}`:                         nil,
		`{kind: output, op: contains, value: a}, {kind: stdout, op: excludes, value: b}`:        out(v1alpha1.OutputMatch{Contains: []string{"a"}, Absent: []string{"b"}}),
		`{kind: stdout, op: ">=", value: "2"}, {kind: lines, op: ">=", value: "1001"}`:          nil,
		`{kind: stdout, op: ">=", value: "2"}`:                                                  out(v1alpha1.OutputMatch{Number: ">=2"}),
		`{kind: stdout, op: ">=", value: "-2"}`:                                                 nil,
		`{kind: stderr, op: contains, value: a}`:                                                nil,
		`{kind: lines, op: contains, value: a}`:                                                 out(v1alpha1.OutputMatch{Regex: `^\s*a\s*$`}),
		`{kind: lines, op: excludes, value: a}`:                                                 nil,
		`{kind: lines, path: stderr, value: "1"}`:                                               nil,
		`{kind: jsonpath, path: "$.a[0].b", value: x}, {kind: jsonpath, path: "[1]", value: y}`: out(v1alpha1.OutputMatch{JSONPath: []v1alpha1.JSONPathMatch{{Path: "{.a[0].b}", Equals: "x"}, {Path: "{[1]}", Equals: "y"}}}),
		`{kind: jsonpath, path: a-b, value: x}`:                                                 nil,
		`{kind: digest, value: "` + sum + `"}`:                                                  out(v1alpha1.OutputMatch{Digest: sum}),
		`{kind: digest, value: "` + sum + `"}, {kind: digest, value: "` + sum[:70] + `1"}`:      nil,
		`{kind: digest, path: f, value: "` + sum + `"}`:                                         nil,
		`{kind: compare, path: a, value: b}`:                                                    nil,
		``:                                                                                      nil,
	} {
		res, err := newImporter(t).Import(briefFile, front("checks:\n  - {id: \"1\", class: ci, timeout: 20m, run: test -f x, expect: ["+in+"]}\n"))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if want == nil {
			if len(res.Files) != 0 || res.Skipped[0].Reasons[0].Kind != "expect" {
				t.Errorf("%s was read as %s", in, res.Files["1.yaml"])
			}
			continue
		}
		c, err := check.Parse(res.Files["1.yaml"])
		if err != nil || !reflect.DeepEqual(c.Expect, *want) || c.Run.Timeout.Duration != 20*time.Minute {
			t.Errorf("%s is %+v %+v, %v, %v", in, c.Expect, c.Expect.Output, res.Skipped, err)
		}
	}
}

// What the text for people says may change. What is asked may not, not even in its class.
func TestTypedDigest(t *testing.T) {
	brief := front("checks:\n  - {id: \"1\", class: ci, run: test -f x, text: old, expect: [{kind: exit, value: \"0\"}]}\n")
	res, err := newImporter(t).Import(briefFile, brief)
	if err != nil {
		t.Fatal(err)
	}
	c, err := check.Parse(res.Files["1.yaml"])
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		from, to string
		same     bool
		differs  string
	}{{"old", "new", true, ""}, {"-f x", "-f y", false, "run"}, {"class: ci", "class: host", false, ""}, {`"0"`, `"1"`, false, "expect"}} {
		next := strings.Replace(brief, x.from, x.to, 1)
		digests, err := RowDigests(next)
		if err != nil || (digests["1"] == c.RowDigest) != x.same {
			t.Errorf("%s to %s: the digest is %s, was %s, %v", x.from, x.to, digests["1"], c.RowDigest, err)
		}
		if got, err := Differs(c, next); err != nil || got != x.differs {
			t.Errorf("%s to %s differs in %q, %v; want %q", x.from, x.to, got, err, x.differs)
		}
	}
}

// A brief gives the same checks before it is converted and after.
func TestBothForms(t *testing.T) {
	old, err := newImporter(t).Import(briefFile, table("1|grep -c x ../sib/y|exit 0; output contains `3`", "2|test -f x|exit 1"))
	if err != nil {
		t.Fatal(err)
	}
	typed, err := newImporter(t).Import(briefFile, front(`checks:
  - {id: "1", class: host, repos: [sib], run: grep -c x ../sib/y, expect: [{kind: exit, value: "0"}, {kind: stdout, op: contains, value: "3"}]}
  - {id: "2", class: ci, run: test -f x, expect: [{kind: exit, value: "1"}]}
  - {id: "3", class: model, run: test -f x, text: "is it clear?", expect: [{kind: exit, value: "0"}]}
  - {id: "4", class: human, run: test -f x, text: "is it wanted?", expect: [{kind: exit, value: "0"}]}
`))
	if err != nil || len(typed.Files) != 2 || len(typed.Skipped) != 2 || typed.Skipped[0].Reasons[0].Kind != "model" || typed.Skipped[1].Reasons[0].Kind != "person" {
		t.Fatalf("%d files, %v, %v; want 1 and 2 converted, 3 left to a model and 4 to a person", len(typed.Files), typed.Skipped, err)
	}
	for name := range typed.Files {
		a, errA := check.Parse(old.Files[name])
		b, errB := check.Parse(typed.Files[name])
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		for _, c := range []*v1alpha1.Check{&a, &b} {
			c.Intent, c.RowDigest, c.ConvertedFrom = "", "", ""
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: the table gives %+v, the front matter %+v", name, a, b)
		}
	}
}

// The lines of an output that are not blank count, whatever else is in it.
func TestTypedLinesAreNotBlank(t *testing.T) {
	outputs := map[string]int{"": 0, "\n": 0, " \n\t\n": 0, "a": 1, "a\n": 1, "\n\na b\n\n": 1, "a\n\n": 1, "a\nb\n": 2, " a \n \n\tb c": 2, "a\r\n\r\nb\r\n": 2, "a\n\nb\n\nc\n": 3}
	for op, ok := range map[string]func(got, want int) bool{
		"==": func(got, want int) bool { return got == want }, ">=": func(got, want int) bool { return got >= want }, "<=": func(got, want int) bool { return got <= want },
	} {
		for want := range 4 {
			e := expectation{}
			if !e.matcher(fact.Expect{Kind: "lines", Op: op, Value: "0" + strconv.Itoa(want)}) {
				t.Fatalf("lines %s %d is refused", op, want)
			}
			for text, got := range outputs {
				if pass, _ := check.Evaluate(v1alpha1.Expect{Output: &e.out}, 0, []byte(text), nil); pass != ok(got, want) {
					t.Errorf("lines %s %d on %q: %v", op, want, text, pass)
				}
			}
		}
	}
}
