---
brief: assay:assay:milestone-support:03
title: "Load and validate versioned milestone records"
why: "Milestone ownership, versions and missing roots need a canonical reader before graph or report consumers can rely on them."
wave: 2
depends: ["milestone-support/01", "milestone-support/02"]
unblocks: ["milestone-support/05"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
version: 1
id: d4a924d8-f812-4434-a1b8-c620bf4679e9
authored: 2026-10-22 by assay-worker-app[bot]
exec-tier: strong
exec-tier-why: Cross-module identity, version, evidence and compatibility behavior must agree at independent boundaries.
domain: complicated
outcome: none
sources:
  - docs/streams/milestone-support/README.md
  - spec/milestone-v1.md
  - spec/stream-v1.md
  - spec/brief-v1.md
  - docs/library-first.md
  - "freshness-checked 2026-10-22 @ a631d47ea71b3270ab33ba08af47d3dde8c9e7d5"
consumers:
  - "statusgen/milestones.go: fixed-here milestone-support/03 (opt-in record loader, validation and unknown coverage)"
  - "statusgen/milestones_test.go: fixed-here milestone-support/03 (opt-in record loader, validation and unknown coverage)"
  - "statusgen/parse.go: fixed-here milestone-support/03 (opt-in record loader, validation and unknown coverage)"
  - "statusgen/load.go: fixed-here milestone-support/03 (production loadStreams seam attaches plans after stream discovery)"
  - "statusgen/model.go: fixed-here milestone-support/03 (opt-in record loader, validation and unknown coverage)"
  - "statusgen/testdata/milestone-support/03/: fixed-here milestone-support/03 (opt-in record loader, validation and unknown coverage)"
  - "schemas/milestone-v1.json: fixed-here milestone-support/03 (opt-in record loader, validation and unknown coverage)"
  - "spec/milestone-v1.md: fixed-here milestone-support/03 (opt-in record loader, validation and unknown coverage)"
  - "spec/stream-v1.md: fixed-here milestone-support/03 (opt-in record loader, validation and unknown coverage)"
  - "docs/streams/milestone-support/brief-05-build-the-combined-milestone-and-brief-dependency-graph.md: follow-up milestone-support/05 (consumes this delivery; exact runtime readers enumerated at pickup)"
files:
    - statusgen/milestones.go
    - statusgen/milestones_test.go
    - statusgen/parse.go
    - statusgen/model.go
    - statusgen/testdata/milestone-support/03/
    - schemas/milestone-v1.json
    - spec/milestone-v1.md
    - spec/stream-v1.md
    - changelog/milestone-support-03.md
    - statusgen/testdata/milestone-support/03-mutations.json
checks:
  - id: "1"
    class: ci
    tags: [flow, mutation]
    run: |-
      T=$(mktemp -d) && trap 'rm -rf "$T"' 0 && cd statusgen || exit 3
      cat > "$T/row_test.go" <<'EOF'
      package milestone

      import (
      	"context"
      	"encoding/json"
      	"fmt"
      	"os"
      	"path/filepath"
      	"regexp"
      	"slices"
      	"strings"
      	"testing"

      	"github.com/medici-finance/assay/statusgen/briefdoc"
      	"github.com/medici-finance/assay/statusgen/tree"
      )

      func rowTree(t *testing.T, files map[string]string) *tree.Tree {
      	t.Helper()
      	root := t.TempDir()
      	all := map[string]string{
      		"docs/streams/graph-repos.yaml":   "schema: graph-repos-v1\ncell: assay\nself: assay\nrepos:\n  assay: {cell: assay, repo: example/assay}\n  other: {cell: assay, repo: example/other}\n",
      		"docs/streams/delivery/README.md": "---\nstream: delivery\nstatus: active\npriority: P2\nreader-requirements:\n  schema: reader-requirements-v1\n  required:\n    - operation: syntax\n      schemas: [milestone-v1]\n      semantics: []\n---\n\n# delivery\n",
      		"docs/streams/legacy/README.md":   "---\nstream: legacy\nstatus: active\npriority: P2\n---\n\n# legacy\n",
      		"docs/spec.md":                    "evidence\n",
      		"docs/evidence/c01.md":            "evidence\n",
      		"docs/evidence/runner.md":         "evidence\n",
      	}
      	for name, text := range files {
      		if !strings.Contains(name, "/") {
      			name = "docs/streams/delivery/milestones/" + name
      		}
      		all[name] = text
      	}
      	for name, text := range all {
      		p := filepath.Join(root, name)
      		if text == "" {
      			continue
      		}
      		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
      			t.Fatal(err)
      		}
      		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
      			t.Fatal(err)
      		}
      	}
      	return rowLoad(t, root)
      }

      func rowLoad(t *testing.T, root string) *tree.Tree {
      	t.Helper()
      	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Repo: "example/assay", Env: []string{}, Now: now})
      	if err != nil {
      		t.Fatal(err)
      	}
      	return tr
      }

      func rowPlan(t *testing.T, tr *tree.Tree) *plan {
      	t.Helper()
      	p := newGraph(tr, testScope(t), reads, nil).plans["delivery"]
      	if p == nil {
      		t.Fatal("the stream has no plan")
      	}
      	return p
      }

      func rowSays(gaps []gap, at, why string) bool {
      	return slices.ContainsFunc(gaps, func(g gap) bool { return strings.HasSuffix(g.path, at) && strings.Contains(g.why, why) })
      }

      func rowFixture(t *testing.T, name string) string {
      	t.Helper()
      	return read(t, "../../testdata/milestone-support/03/"+name)
      }

      func rowSwap(t *testing.T, text, old, new string) string {
      	t.Helper()
      	if strings.Count(text, old) != 1 {
      		t.Fatalf("%q is not once in the fixture", old)
      	}
      	return strings.Replace(text, old, new, 1)
      }

      func TestRowRecords(t *testing.T) {
      	canonical, compatible := rowFixture(t, "canonical.md"), rowFixture(t, "compatible.md")
      	p := rowPlan(t, rowTree(t, map[string]string{"m-03-build-less-brittle-v2.md": canonical, "m-01-runner.md": compatible, "README.md": "index\n"}))
      	if refs(p) != "m-01@1 m-03@1" || len(p.refused)+len(p.unknown) != 0 {
      		t.Fatalf("two good records: %q %+v %+v", refs(p), p.refused, p.unknown)
      	}
      	r := p.records[1]
      	if r.path != "milestones/m-03-build-less-brittle-v2.md" || r.title != "Build changes are less brittle" {
      		t.Errorf("its place or title is lost: %+v", r)
      	}
      	if len(r.contributes) != 2 || r.contributes[0].Revision != 0 || r.contributes[1].Revision != 2 || r.contributes[1].LogicalKey != "assay:assay:delivery:b-12" {
      		t.Errorf("the revisions of its briefs are lost: %+v", r.contributes)
      	}
      	if len(r.requires) != 1 || pin(r.requires[0]) != "assay:assay:delivery:m-01@1" {
      		t.Errorf("the version it needs is lost: %+v", r.requires)
      	}
      	if len(r.criteria) != 2 || r.criteria[0].id != "C01" || strings.Join(r.criteria[0].contributors, ",") != "assay:assay:delivery:b-11" || strings.Join(r.criteria[0].evidence, ",") != "docs/evidence/c01.md" {
      		t.Errorf("its criteria are lost: %+v", r.criteria)
      	}

      	p = rowPlan(t, rowTree(t, map[string]string{"m-03-build-less-brittle.md": canonical, "m-03-build-less-brittle-v2.md": rowSwap(t, canonical, "contract-version: 1", "contract-version: 2"), "m-01-runner.md": compatible}))
      	if refs(p) != "m-01@1 m-03@1 m-03@2" {
      		t.Errorf("two versions: %q %+v", refs(p), p.refused)
      	}
      	const own = "milestone: assay:assay:delivery:m-03"
      	p = rowPlan(t, rowTree(t, map[string]string{"m-03-a.md": canonical, "m-03-b.md": rowSwap(t, canonical, own, "milestone: assay:old:delivery:m-03"), "m-01-runner.md": compatible}))
      	const twice = "duplicate record for assay:assay:delivery:m-03@1"
      	if refs(p) != "m-01@1" || !rowSays(p.refused, "/m-03-a.md", twice) || !rowSays(p.refused, "/m-03-b.md", twice) {
      		t.Errorf("one version twice: %q %+v", refs(p), p.refused)
      	}

      	for _, c := range []struct{ name, old, new, want string }{
      		{"owner stream", own, "milestone: assay:assay:elsewhere:m-03", "not this record's location"},
      		{"owner repository", own, "milestone: assay:other:delivery:m-03", "not this record's location"},
      		{"unknown root", own, "milestone: assay:nowhere:delivery:m-03", "unknown owning root"},
      		{"unknown key", "owner: build maintainers\n", "owner: build maintainers\nwave: 2\n", `unknown key "wave"`},
      		{"missing key", "owner: build maintainers\n", "", `missing required key "owner"`},
      		{"version in key", own, own + "@1", "carries a version selector"},
      		{"non-integer version", "contract-version: 1", `contract-version: "1"`, "contract-version must be a positive integer"},
      		{"unpadded id", own, "milestone: assay:assay:delivery:m-3", "padded positive number"},
      		{"wrong-kind contribution", `"assay:assay:delivery:b-11", `, `"assay:assay:delivery:m-04@1", `, "wrong work kind"},
      		{"wrong-kind prerequisite", `requires-milestones: ["delivery:m-01@1"]`, `requires-milestones: ["delivery:b-01"]`, "wrong work kind"},
      		{"duplicate contribution", `"assay:assay:delivery:b-12@2"]`, `"assay:assay:delivery:b-11@3"]`, "names assay:assay:delivery:b-11 twice"},
      		{"wave-label title", `title: "Build changes are less brittle"`, `title: "m-03"`, "title must state a useful outcome"},
      		{"missing body section", "## Acceptance authority", "## Authority", `"Acceptance authority" is missing`},
      		{"bad criterion id", "| C02 | Failing", "| X2 | Failing", `criterion ID "X2"`},
      		{"undefined criterion", "| C02 | `assay:assay:delivery:b-12` |", "| C09 | `assay:assay:delivery:b-12` |", `undefined criterion "C09"`},
      		{"undeclared contributor", "| C02 | `assay:assay:delivery:b-12` |", "| C02 | `assay:assay:delivery:b-13` |", "not in contributes"},
      	} {
      		p := rowPlan(t, rowTree(t, map[string]string{"m-03-x.md": rowSwap(t, canonical, c.old, c.new), "m-01-runner.md": compatible}))
      		if refs(p) != "m-01@1" || !rowSays(p.refused, "/m-03-x.md", c.want) {
      			t.Errorf("%s: %q, want a refusal with %q: %+v", c.name, refs(p), c.want, p.refused)
      		}
      	}

      	var published map[string]any
      	if err := json.Unmarshal([]byte(read(t, "../../../schemas/milestone-v1.json")), &published); err != nil {
      		t.Fatal(err)
      	}
      	for _, c := range []struct {
      		name, doc string
      		good      bool
      	}{
      		{"canonical", canonical, true},
      		{"compatible", compatible, true},
      		{"unknown key", rowSwap(t, canonical, "owner: build maintainers\n", "owner: build maintainers\nwave: 2\n"), false},
      		{"missing key", rowSwap(t, canonical, "owner: build maintainers\n", ""), false},
      		{"version as text", rowSwap(t, canonical, "contract-version: 1", `contract-version: "1"`), false},
      		{"key with a version", rowSwap(t, canonical, "delivery:m-03\n", "delivery:m-03@1\n"), false},
      		{"prerequisite without a version", rowSwap(t, canonical, `["delivery:m-01@1"]`, `["delivery:m-01"]`), false},
      	} {
      		block, _, err := briefdoc.Split(c.doc)
      		if err != nil {
      			t.Fatal(err)
      		}
      		value, err := briefdoc.ParseMapping(block)
      		if err != nil {
      			t.Fatal(err)
      		}
      		if err := rowFits(t, published, value); (err == nil) != c.good {
      			t.Errorf("%s: the published schema says %v", c.name, err)
      		}
      		entries := map[string]string{"m-09-record.md": c.doc}
      		if c.name != "compatible" {
      			entries["m-01-runner.md"] = compatible
      		}
      		if p := rowPlan(t, rowTree(t, entries)); (len(p.records) == len(entries)) != c.good {
      			t.Errorf("%s: the reader read %q", c.name, refs(p))
      		}
      	}

      	head := func(name, more string) string {
      		return "---\nstream: " + name + "\nstatus: active\npriority: P2\n" + more + "---\n\n# " + name + "\n"
      	}
      	tr := rowTree(t, map[string]string{
      		"m-03-build-less-brittle-v2.md": canonical, "m-01-runner.md": compatible,
      		"docs/streams/legacy/milestones/m-01-junk.md": "not a record\n",
      		"docs/streams/asks/README.md":                 head("asks", "reader-requirements: {schema: reader-requirements-v1, required: [{operation: dispatch, schemas: [], semantics: [milestone-v1]}]}\n"),
      		"docs/streams/none/README.md":                 head("none", "reader-requirements: {schema: reader-requirements-v1, required: []}\n"),
      		"docs/streams/prose/README.md":                head("prose", "why: milestone-v1 named only in prose\n") + "\nreader-requirements: milestone-v1\n",
      	})
      	sc, err := scopeOf(tr)
      	if err != nil {
      		t.Fatal(err)
      	}
      	g := newGraph(tr, sc, reads, nil)
      	for _, name := range []string{"legacy", "none", "prose"} {
      		if !slices.ContainsFunc(tr.Streams, func(s *tree.Stream) bool { return s.Name == name }) || g.plans[name] != nil {
      			t.Errorf("stream %s was not read, or got milestones it did not ask for: %+v", name, g.plans[name])
      		}
      	}
      	if g.plans["asks"] == nil {
      		t.Error("a stream that asks by the meaning alone has no plan")
      	}
      	if p := g.plans["delivery"]; p == nil || refs(p) != "m-01@1 m-03@1" || len(p.refused)+len(p.unknown) != 0 {
      		t.Errorf("the stream that asks: %+v", p)
      	}
      }

      // rowFits asks the published schema. A keyword it does not know ends the test.
      func rowFits(t *testing.T, n map[string]any, v any) error {
      	t.Helper()
      	for k := range n {
      		if !slices.Contains([]string{"$schema", "$id", "title", "description", "type", "additionalProperties", "required", "properties", "const", "pattern", "minimum", "minItems", "items"}, k) {
      			t.Fatalf("the schema uses %q, which this test does not know", k)
      		}
      	}
      	kind := "other"
      	switch x := v.(type) {
      	case map[string]any:
      		kind = "object"
      		props, _ := n["properties"].(map[string]any)
      		for k, sub := range x {
      			if def, ok := props[k].(map[string]any); !ok {
      				if n["additionalProperties"] == false {
      					return fmt.Errorf("unknown %s", k)
      				}
      			} else if err := rowFits(t, def, sub); err != nil {
      				return fmt.Errorf("%s: %w", k, err)
      			}
      		}
      		must, _ := n["required"].([]any)
      		for _, k := range must {
      			if _, ok := x[k.(string)]; !ok {
      				return fmt.Errorf("no %v", k)
      			}
      		}
      	case []any:
      		kind = "array"
      		if low, ok := n["minItems"].(float64); ok && len(x) < int(low) {
      			return fmt.Errorf("%d items", len(x))
      		}
      		def, _ := n["items"].(map[string]any)
      		for _, sub := range x {
      			if err := rowFits(t, def, sub); err != nil {
      				return err
      			}
      		}
      	case string:
      		kind = "string"
      		if p, ok := n["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(x) {
      			return fmt.Errorf("%q does not fit", x)
      		}
      		if want, ok := n["const"]; ok && want != x {
      			return fmt.Errorf("%q, want %v", x, want)
      		}
      	case int:
      		kind = "integer"
      		if low, ok := n["minimum"].(float64); ok && x < int(low) {
      			return fmt.Errorf("%d is too low", x)
      		}
      	}
      	if want, ok := n["type"]; ok && want != kind {
      		return fmt.Errorf("%s, want %v", kind, want)
      	}
      	return nil
      }
      EOF
      over() { n=$1; shift; s=''; printf '{"Replace": {' > "$T/$n.json"; while [ $# -gt 0 ]; do printf '%s"%s": "%s"' "$s" "$PWD/$1" "$T/$2" >> "$T/$n.json"; s=', '; shift 2; done; echo '}}' >> "$T/$n.json"; }
      try() { GOWORK=off go test -overlay="$T/$1.json" ./report/milestone -count=1 -v -run '^(TestRowRecords|TestPlan)$'; }
      change() { sed "$1" "$2" > "$T/$3" && ! cmp -s "$2" "$T/$3" || { echo "the change does not fit $2 any more"; exit 3; }; }
      over now report/milestone/zz_row_test.go row_test.go
      try now || exit 1
      change 's/^\tversion, _ := m\["contract-version"\].(int)$/\tversion := 1\n\tif strings.Contains(at, "-v2.md") {\n\t\tversion = 2\n\t}/' report/milestone/plan.go fault1.go
      over fault1 report/milestone/zz_row_test.go row_test.go report/milestone/plan.go fault1.go
      if try fault1 > "$T/out" 2>&1; then echo 'the version comes from the file name: not caught'; exit 1; fi
      grep -q '^--- FAIL: TestRowRecords ' "$T/out" && echo 'the version comes from the file name: caught' || { cat "$T/out"; exit 3; }
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestRowRecords \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPlan \('}
      - {kind: lines, op: contains, value: 'the version comes from the file name: caught'}
    text: the loader accepts canonical and compatible records, derives the version from the key in the record, and diagnoses duplicate, owner and unknown-key defects; taking the version from the file name fails.
  - id: "2"
    class: ci
    tags: [flow, mutation]
    run: |-
      T=$(mktemp -d) && trap 'rm -rf "$T"' 0 && cd statusgen || exit 3
      cat > "$T/row_test.go" <<'EOF'
      package milestone

      import (
      	"context"
      	"os"
      	"path/filepath"
      	"slices"
      	"strings"
      	"testing"

      	"github.com/medici-finance/assay/statusgen/readercaps"
      	"github.com/medici-finance/assay/statusgen/streamview"
      	"github.com/medici-finance/assay/statusgen/tree"
      )

      func rowTree(t *testing.T, files map[string]string) *tree.Tree {
      	t.Helper()
      	root := t.TempDir()
      	all := map[string]string{
      		"docs/streams/graph-repos.yaml":   "schema: graph-repos-v1\ncell: assay\nself: assay\nrepos:\n  assay: {cell: assay, repo: example/assay}\n  other: {cell: assay, repo: example/other}\n",
      		"docs/streams/delivery/README.md": "---\nstream: delivery\nstatus: active\npriority: P2\nreader-requirements:\n  schema: reader-requirements-v1\n  required:\n    - operation: syntax\n      schemas: [milestone-v1]\n      semantics: []\n---\n\n# delivery\n",
      		"docs/streams/legacy/README.md":   "---\nstream: legacy\nstatus: active\npriority: P2\n---\n\n# legacy\n",
      		"docs/spec.md":                    "evidence\n",
      		"docs/evidence/c01.md":            "evidence\n",
      		"docs/evidence/runner.md":         "evidence\n",
      	}
      	for name, text := range files {
      		if !strings.Contains(name, "/") {
      			name = "docs/streams/delivery/milestones/" + name
      		}
      		all[name] = text
      	}
      	for name, text := range all {
      		p := filepath.Join(root, name)
      		if text == "" {
      			continue
      		}
      		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
      			t.Fatal(err)
      		}
      		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
      			t.Fatal(err)
      		}
      	}
      	return rowLoad(t, root)
      }

      func rowLoad(t *testing.T, root string) *tree.Tree {
      	t.Helper()
      	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Repo: "example/assay", Env: []string{}, Now: now})
      	if err != nil {
      		t.Fatal(err)
      	}
      	return tr
      }

      func rowPlan(t *testing.T, tr *tree.Tree) *plan {
      	t.Helper()
      	p := newGraph(tr, testScope(t), reads, nil).plans["delivery"]
      	if p == nil {
      		t.Fatal("the stream has no plan")
      	}
      	return p
      }

      func rowSays(gaps []gap, at, why string) bool {
      	return slices.ContainsFunc(gaps, func(g gap) bool { return strings.HasSuffix(g.path, at) && strings.Contains(g.why, why) })
      }

      func rowFixture(t *testing.T, name string) string {
      	t.Helper()
      	return read(t, "../../testdata/milestone-support/03/"+name)
      }

      func rowSwap(t *testing.T, text, old, new string) string {
      	t.Helper()
      	if strings.Count(text, old) != 1 {
      		t.Fatalf("%q is not once in the fixture", old)
      	}
      	return strings.Replace(text, old, new, 1)
      }

      func TestRowNotWhole(t *testing.T) {
      	canonical, compatible := rowFixture(t, "canonical.md"), rowFixture(t, "compatible.md")
      	says := func(name string, p *plan, gaps []gap, at, want, records string) {
      		t.Helper()
      		if refs(p) != records || !rowSays(gaps, at, want) {
      			t.Errorf("%s: read %q, want %q and %q; refused %+v, unknown %+v", name, refs(p), records, want, p.refused, p.unknown)
      		}
      	}

      	lost := rowTree(t, map[string]string{"m-01-runner.md": compatible, "docs/streams/graph-repos.yaml": ""})
      	if r, err := Report(context.Background(), lost, Request{Milestone: "assay:assay:delivery:m-01@1", Zone: "UTC", AsOf: now, Reads: reads}); r != nil || err == nil || !strings.Contains(err.Error(), "owning root could not be established") {
      		t.Errorf("without the register: %+v, %v", r, err)
      	}
      	p := rowPlan(t, rowTree(t, map[string]string{"docs/streams/delivery/milestones": "no directory\n"}))
      	says("a directory that does not read", p, p.unknown, "milestones", "milestones directory unreadable", "")
      	p = rowPlan(t, rowTree(t, nil))
      	says("no directory", p, p.unknown, "milestones", "no canonical milestones directory", "")
      	p = rowPlan(t, rowTree(t, map[string]string{"m-02-locked.md": compatible, "m-01-runner.md": compatible}))
      	says("a record that does not read", p, p.unknown, "/m-02-locked.md", "record unreadable", "m-01@1")
      	p = rowPlan(t, rowTree(t, map[string]string{"m-01.markdown": compatible}))
      	says("a name that may hide a record", p, p.unknown, "/m-01.markdown", "unrecognized entry", "")

      	outside := filepath.Join(t.TempDir(), "m-02-outside.md")
      	if err := os.WriteFile(outside, []byte(compatible), 0o644); err != nil {
      		t.Fatal(err)
      	}
      	linked := rowTree(t, map[string]string{"m-01-runner.md": compatible})
      	dir := filepath.Join(linked.Root, "docs/streams/delivery/milestones")
      	if err := os.Symlink(outside, filepath.Join(dir, "m-02-outside.md")); err != nil {
      		t.Fatal(err)
      	}
      	if err := os.Mkdir(filepath.Join(dir, "m-04-nested.md"), 0o755); err != nil {
      		t.Fatal(err)
      	}
      	p = rowPlan(t, rowLoad(t, linked.Root))
      	says("a link", p, p.refused, "/m-02-outside.md", "not a regular file", "m-01@1")
      	says("a directory", p, p.refused, "/m-04-nested.md", "not a regular file", "m-01@1")

      	const lacks = "prerequisite assay:assay:delivery:m-01@1 is not a loaded record version"
      	for _, c := range []struct{ name, old, new string }{
      		{"evidence above", "`docs/evidence/runner.md`", "`../outside/runner.md`"},
      		{"evidence from the root", "`docs/evidence/runner.md`", "`/etc/passwd`"},
      		{"a source above", `sources: ["docs/spec.md#runner"]`, `sources: ["../outside/spec.md"]`},
      		{"a source from the root", `sources: ["docs/spec.md#runner"]`, `sources: ["/etc/passwd"]`},
      	} {
      		out := rowSwap(t, compatible, c.old, c.new)
      		p := rowPlan(t, rowTree(t, map[string]string{"m-01-runner.md": out}))
      		says(c.name, p, p.refused, "/m-01-runner.md", "escapes or is not a clean repository-relative path", "")
      		p = rowPlan(t, rowTree(t, map[string]string{"m-01-runner.md": out, "m-03-x.md": canonical}))
      		says(c.name+", and one that needs it", p, p.unknown, "/m-03-x.md", lacks, "m-03@1")
      	}

      	p = rowPlan(t, rowTree(t, map[string]string{"m-01-runner.md": rowSwap(t, compatible, "docs/evidence/runner.md", "docs/evidence/gone.md")}))
      	says("evidence that is gone", p, p.unknown, "/m-01-runner.md", `evidence "docs/evidence/gone.md" could not be read`, "m-01@1")
      	blind := rowTree(t, map[string]string{"m-01-runner.md": compatible})
      	blind.Paths = nil
      	p = rowPlan(t, blind)
      	says("nobody knows which files there are", p, p.unknown, "/m-01-runner.md", "repository tree unavailable", "m-01@1")

      	uncovered := rowSwap(t, rowSwap(t, canonical, "| C02 | `assay:assay:delivery:b-12` | — |\n", ""), `, "assay:assay:delivery:b-12@2"]`, `]`)
      	extra := rowSwap(t, canonical, `"assay:assay:delivery:b-12@2"]`, `"assay:assay:delivery:b-12@2", "assay:assay:delivery:b-13"]`)
      	for _, c := range []struct{ name, text, want string }{
      		{"a criterion nobody covers", uncovered, "criterion C02 has no coverage row"},
      		{"work for no criterion", extra, "contribution assay:assay:delivery:b-13 maps to no acceptance criterion"},
      	} {
      		p := rowPlan(t, rowTree(t, map[string]string{"m-03-x.md": c.text, "m-01-runner.md": compatible}))
      		says(c.name, p, p.unknown, "/m-03-x.md", c.want, "m-01@1 m-03@1")
      	}
      	p = rowPlan(t, rowTree(t, map[string]string{"m-01-runner.md": compatible}))
      	if refs(p) != "m-01@1" || len(p.refused)+len(p.unknown) != 0 {
      		t.Errorf("no briefs, but evidence: %+v", p)
      	}
      	p = rowPlan(t, rowTree(t, map[string]string{"m-01-runner.md": rowSwap(t, compatible, "`docs/evidence/runner.md`", "—")}))
      	says("no briefs and no evidence", p, p.unknown, "/m-01-runner.md", "criterion C01 has neither a contributing brief nor existing evidence", "m-01@1")
      	p = rowPlan(t, rowTree(t, map[string]string{"m-03-x.md": canonical}))
      	says("a prerequisite that is not there", p, p.unknown, "/m-03-x.md", lacks, "m-03@1")
      	p = rowPlan(t, rowTree(t, map[string]string{"m-03-x.md": rowSwap(t, canonical, `["delivery:m-01@1"]`, `["delivery:m-01@2"]`), "m-01-runner.md": compatible}))
      	says("another version of it", p, p.unknown, "/m-03-x.md", "prerequisite assay:assay:delivery:m-01@2", "m-01@1 m-03@1")

      	p = newGraph(rowTree(t, map[string]string{"m-01-runner.md": compatible}), testScope(t), readercaps.Advertisement{}, nil).plans["delivery"]
      	if p == nil || len(p.records) != 0 || !rowSays(p.unknown, "README.md", "does not support this stream's reader-requirements") {
      		t.Errorf("a program that cannot read milestones: %+v", p)
      	}

      	// Each of these gaps keeps the coverage of a report unknown.
      	const y, z = "assay:assay:stream-y:m-01@1", "assay:assay:stream-z:m-02@1"
      	root := repo(t, nil)
      	ask := Request{Reads: reads, Accepted: acceptances(map[string]string{selected: "outstanding", y: "outstanding", z: "accepted"})}
      	if r, err := report(t, root, ask); err != nil || r.Coverage != streamview.CoverageKnown {
      		t.Fatalf("before: %+v, %v", r, err)
      	}
      	for name, text := range map[string]string{"m-09-refused.md": "not a record\n", "m-09.markdown": "it may hide one\n", "m-02-locked.md": "it does not read\n"} {
      		at := filepath.Join(root, "docs/streams/build/milestones", name)
      		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
      			t.Fatal(err)
      		}
      		r, err := report(t, root, ask)
      		if err != nil || r.Coverage != streamview.CoverageUnknown || !slices.ContainsFunc(r.Unknowns, func(u string) bool { return strings.Contains(u, name) }) {
      			t.Errorf("%s: %+v, %v", name, r, err)
      		}
      		if err := os.Remove(at); err != nil {
      			t.Fatal(err)
      		}
      	}
      }
      EOF
      over() { n=$1; shift; s=''; printf '{"Replace": {' > "$T/$n.json"; while [ $# -gt 0 ]; do printf '%s"%s": "%s"' "$s" "$PWD/$1" "$T/$2" >> "$T/$n.json"; s=', '; shift 2; done; echo '}}' >> "$T/$n.json"; }
      try() { GOWORK=off go test -overlay="$T/$1.json" ./report/milestone -count=1 -v -run '^(TestRowNotWhole)$'; }
      change() { sed "$1" "$2" > "$T/$3" && ! cmp -s "$2" "$T/$3" || { echo "the change does not fit $2 any more"; exit 3; }; }
      change 's/^\t\t\tx.Raw, x.Err = r.ReadFile.*$/&\n\t\t\tif x.Name == "m-02-locked.md" {\n\t\t\t\tx.Raw, x.Err = nil, fs.ErrPermission\n\t\t\t}/' tree/versions.go always.go
      over now report/milestone/zz_row_test.go row_test.go tree/versions.go always.go
      try now || exit 1
      change 's/^\t\tp.doubt("milestones", "milestones directory unreadable.*$/\t\t_ = err/' report/milestone/plan.go fault1.go
      over fault1 report/milestone/zz_row_test.go row_test.go tree/versions.go always.go report/milestone/plan.go fault1.go
      if try fault1 > "$T/out" 2>&1; then echo 'a directory that does not read counts as empty: not caught'; exit 1; fi
      grep -q '^--- FAIL: TestRowNotWhole ' "$T/out" && echo 'a directory that does not read counts as empty: caught' || { cat "$T/out"; exit 3; }
      change 's/^\t\tp.doubt("milestones", "opted-in stream has no canonical.*$/\t\t_ = err/' report/milestone/plan.go fault2.go
      over fault2 report/milestone/zz_row_test.go row_test.go tree/versions.go always.go report/milestone/plan.go fault2.go
      if try fault2 > "$T/out" 2>&1; then echo 'a missing directory counts as empty: not caught'; exit 1; fi
      grep -q '^--- FAIL: TestRowNotWhole ' "$T/out" && echo 'a missing directory counts as empty: caught' || { cat "$T/out"; exit 3; }
      change 's/^\t\t\tp.doubt(at, "record unreadable.*$/\t\t\t_ = e.Err/' report/milestone/plan.go fault3.go
      over fault3 report/milestone/zz_row_test.go row_test.go tree/versions.go always.go report/milestone/plan.go fault3.go
      if try fault3 > "$T/out" 2>&1; then echo 'a record that does not read is passed over: not caught'; exit 1; fi
      grep -q '^--- FAIL: TestRowNotWhole ' "$T/out" && echo 'a record that does not read is passed over: caught' || { cat "$T/out"; exit 3; }
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestRowNotWhole \('}
      - {kind: lines, op: contains, value: 'a directory that does not read counts as empty: caught'}
      - {kind: lines, op: contains, value: 'a missing directory counts as empty: caught'}
      - {kind: lines, op: contains, value: 'a record that does not read is passed over: caught'}
    text: an inaccessible root, unreadable record, path escape or missing criterion stays unknown or refused; treating unavailable as empty fails.
  - id: Q1
    class: model
    target: Is a milestone title that is only a full milestone id refused, for example `example-cell:tools:build:m-03`? The spec refuses a title that is only an id, but the pattern knows the short labels only. A good answer names the refusal and its test, and the grammar of labels in the spec.
---

# Brief 03 — Load and validate versioned milestone records

## Context

files: `statusgen/milestones.go` (planned), `statusgen/milestones_test.go` (planned), `statusgen/parse.go`, `statusgen/model.go`, `statusgen/testdata/milestone-support/03/` (planned), `schemas/milestone-v1.json` (planned), `spec/milestone-v1.md`, `spec/stream-v1.md`, `changelog/milestone-support-03.md` (planned), `statusgen/testdata/milestone-support/03-mutations.json` (planned) — New paths and tests are planned implementation deliverables, not current artifacts.

facts:
- Source baseline: merged main `a631d47ea71b3270ab33ba08af47d3dde8c9e7d5`, inspected 22 October 2026.
- Existing reference owners: `statusgen/contexthandoff/ids.go`, `statusgen/briefv2.go` and `tools/desk/internal/deskkit/trailer.go` currently implement different legacy grammars; do not erase those boundary contracts.
- Module boundary: `statusgen` and `tools/desk` are separate Go modules. Public `statusgen/workref` and `statusgen/readercaps` are planned; neither exists at this baseline. `tools/desk/internal` is not importable by statusgen.
- Support baseline: brief schemas v1-v3 are advertised; milestone, prefixed-reference and negotiated reader-capability support is not advertised. The installed plugin or a permissive YAML parser is not evidence of support.
- Availability: `statusgen/evaluation`, `statusgen/domain`, `statusgen/contexthandoff`, `statusgen/streamview` and `loopadmin` exist; the root `workflow` store/controller module does not. Preserve its future integration obligations without inventing a working store.

layering: statusgen milestone discovery owns this slice. Use in-process public Go library calls for shared parsing, reference resolution and capability assessment. No new binary, daemon or subprocess-RPC seam; host adapters own filesystem, transport, authentication and effects. Existing online forge reads remain behind their current authorized deskread boundary. Task and Verify exercise the actual consumer seam.

design-fit:
  owner: "statusgen milestone discovery"
  contract: none — existing index does not yet name this exact typed record/projection; update its existing owner row in the implementation, not a second registry.
  retires: ["duplicated interpretation or implicit state inference at the named existing consumer boundary"]
  weight: "New binaries 0; new services 0; required pure API/schema/fixture changes only. Measure actual rule/flag/refusal deltas at implementation review; no current weight reduction is claimed."
  why-add: "Reuse the existing semantic owner and public module. This records a missing shared meaning; moving it into a helper process or copying another parser would add authority or drift without benefit."

single-point-of-failure: incorrect shared identity or capability interpretation; retain independent current-subject, authority and consumer checks and plant faults with the outer check bypassed where Verify names that boundary.

## Read first

- [Implementation scope and consumer census](README.md#implementation-scope).
- [Milestone contract](../../../spec/milestone-v1.md).
- [Brief contract and compatibility](../../../spec/brief-v1.md).
- [Stream contract](../../../spec/stream-v1.md).
- [Library-first direction](../../library-first.md).
- [Existing semantic owners](../../contracts.md).
- [Dependency waves and adoption holds](README.md).

## Ground rules

- Own isolated branch and draft implementation PR. Do not merge, flip status/spec/stream/PR readiness, dispatch work, cut a tag, change installed pins or contact a cluster.
- Scope approval and stream activation take effect on the maintainer's merge of PR #4182; this brief has no completion evidence. A non-implementer owns post-merge verification; never fill Evidence from authorship or a fixture expectation.
- Refresh main, active claims/PRs, module imports, source contracts and consumer inventory at pickup. Record brief/source revisions, actual public API availability, coverage/unknowns and continue/adapt/hold in the implementation handoff. No obsolete active claim is overwritten.
- Preserve existing credentials, independent human/risk gates, UUIDs, archived evidence and exact-subject meanings. No ambient-auth fallback or automatic bulk migration.
- Shared resolution and capability assessment MUST be direct library calls, not subprocess calls to statusgen, desk-tools or a new helper executable. External I/O remains in existing adapters.

## Task

1. Implement negotiated stream opt-in and milestone discovery using /02's envelope. Parse the canonical record path and closed field/body contract. Full record identity must match its owning root/stream; exactly one record exists per identity/contract-version. Filenames are locators, not version authorities.
2. Use workref for milestone and contribution refs, preserving exact optional brief revisions. Validate criterion IDs, coverage/provenance and prerequisite versions; distinguish an empty contribution list justified by an existing capability from missing/unmapped work. Preserve all legacy non-opted-in streams.
3. Reject duplicate versions, wrong-kind refs, escaping/unreadable/ambiguous locations and alias collisions without hiding known records. Missing required root, source or evidence produces explicit coverage unknown; never treat it as an empty plan. Do not import secrets or cross private/public trust boundaries into projections.

## Interface and completion contract

Consume only delivered prerequisite APIs at reviewed revisions. Shared core functions accept explicit values and return typed results; they do not fetch, claim, approve, launch or mutate the environment. Unknown coverage and unsupported required semantics remain explicit. Update affected canonical docs and the per-delivery changelog. Enumerate newly discovered readers with fixed-here/follow-up/out-of-scope dispositions before changing shared values. No new stateful store, task queue or acceptance authority is introduced.

## Verify

The following named tests, fixtures and executable mutation maps are FUTURE DELIVERABLES. They are not authoring-time results. Each test must exercise the production entrypoint/API named in Task and fail under its stated wrong-but-plausible mutation. A named PASS guard prevents an absent `-run` target from appearing green. Record concrete mutation commands in this brief's declared mutation manifest; no test may prove completion by file existence alone.


## Pre-mortem and dispatch check

The wrong-but-plausible delivery is the mutation named in each Verify row. Each must turn that production-path test red and the correct implementation green; do not merely inspect imports or fixture shapes. The facts, public-module visibility, derived waves, risk answers, sizing and consumers were inspected while authoring. API adequacy, completeness of the reader census and human acceptance remain review obligations. Implementation pickup rechecks them.

## Evidence

<!-- Empty by design. Independent verifier records actual commit, environment, command/exit, named test and mutation result, coverage/unknowns and evidence location. -->

Verifier pass, 2026-11-02, by a non-implementer (model claude-opus-5-5, tier strong) at merged main fede422ee8a5da893f395a34c62b1a982b61a2ff. This is the first verification of this brief. Delivering change: #5337, merge commit f4dffce678faea6be3c977d0e6b0ade4946f9b2a, first parent 5eb4ad04881243f9414658dae103b7b7d9c48059. No file the delivery changed under statusgen or schemas has changed between that merge and this source. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (run 056d54d37fb0, attestation #5352, tool v1.0.70, runtime darwin-arm64). Installed statusgen v1.0.70 on the host and in the image. The Verify table re-derived with 2 rows and 0 author-added (deskpathguard rederive, base fede422ee8a5).

Rows 1-2 (check:ci) ran in one closed container bracket. Image: verify-runner v1.0.70, pinned by its linux/arm64 platform manifest digest (Container-Image below; the tag's manifest list is sha256:45926fbe65687db26f02c9b30493dd4bde6cce2702a81c9240554b4d6b52353b), go 1.27.3, git 2.56.0, run on the host's local Docker engine (OrbStack) with --network none, the engine's default seccomp profile, the host uid, GOPROXY=off, GOTOOLCHAIN=local, KUBECONFIG=/dev/null and a fresh GOCACHE outside the home. The home, its git dir, the receipt and the Go module cache were mounted read-only; only the witness output and Go scratch directories were writable, both outside the home. No forge credential entered the container. Each row's output hash is the empty-output digest because the command sends its test output to a temporary file and checks it with grep -q, so exit 0 is the named-PASS result. Both named tests drive the production loadStreams seam (statusgen/milestones_test.go calls loadStreams at lines 236, 383, 413, 427 and 442). Neither row carries a risk-bearing tag and the brief answers every risk question no, so no fail-first base witness applies. The close step re-admitted the run and --bracket-digest reports verdict=match.

Row S1 is supplemental and carries no acceptance credit. It ran the brief's declared mutation manifest in the same image with --network none against a tracked-file snapshot of this source outside the home.


Risk-bearing values. The brief carries risk metadata, all no, and is not irreversible. Enumerated over every non-test Go file in the diff of 5eb4ad048812..f4dffce678fa (statusgen/milestones.go, statusgen/load.go, statusgen/model.go, statusgen/parse.go) and the schema schemas/milestone-v1.json. load.go, model.go and parse.go add only a call, struct fields and an opt-in read, with no literal. Literals found: milestoneSchema = "milestone-v1" (statusgen/milestones.go:53); the coverage states "known" and "unknown" (:60-61); the record filename pattern (:165), criterion ID pattern (:166) and ID-or-wave-label title pattern (:167); the closed frontmatter key set (:169-170) and required body sections (:173-174); the contract-version floor version < 1 (:310); the canonical directory path docs/streams/<stream>/milestones (:656) and the ignored README.md index (:239); the empty-cell markers "—", "-" and "none" (:580); and in the schema the schema const (schemas/milestone-v1.json:20), the milestone ID pattern (:25), contract-version minimum 1 (:29) and the contributes and requires-milestones reference patterns (:52, :60). No value is irreversible; each is undone by an edit and a release. A wrong one mis-reads, refuses or wrongly accepts a milestone record. The coverage state names, the empty-cell markers and the README.md exclusion are internal spellings ranked last. Ranked top entries:

- RISK-VALUE: DERIVED — milestoneSchema = "milestone-v1" @ statusgen/milestones.go:53 — spec/milestone-v1.md:81 and :103 name exactly this schema, and schemas/milestone-v1.json:20 pins it as const; the loader, the schema and the spec agree.
- RISK-VALUE: DERIVED — contract-version floor = version < 1 refused @ statusgen/milestones.go:310 — spec/milestone-v1.md:82 and :105 define contract-version as a positive integer, and schemas/milestone-v1.json:29 sets minimum 1; zero and negatives are refused and the version is taken only from this key (:314), as spec/milestone-v1.md:35 requires.
- RISK-VALUE: DERIVED — milestoneFileRe = `^m-[0-9]{2,}-[a-z0-9][a-z0-9-]*\.md$` @ statusgen/milestones.go:165 — spec/milestone-v1.md:354 names records m-<NN>-<slug>.md and :40-41 pins NN to at least two digits; the slug class admits the -v2 suffix spec/milestone-v1.md:35 allows, and a name that does not match leaves coverage unknown rather than hiding a record.
- RISK-VALUE: DERIVED — milestoneCritRe = `^C[0-9]{2,}$` @ statusgen/milestones.go:166 — spec/milestone-v1.md:381 requires criterion IDs of the form C<NN>, with the same at-least-two-digit padding as m-<NN>.
- RISK-VALUE: DERIVED — milestone ID pattern = `^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*[:/]m-[0-9]{2,}$` @ schemas/milestone-v1.json:25 — the three segments plus m-<NN> match the full colon-only ID at spec/milestone-v1.md:39-41, and the [:/] alternative admits the earlier slash spelling that spec/milestone-v1.md:58-59 and :365 keep as a compatibility input.
- RISK-VALUE: NAMED, NOT DERIVED — milestoneLabelRe = `(?i)^(m-?[0-9]+|wave[ -]?[0-9]+|w[0-9]+)$` @ statusgen/milestones.go:167 — spec/milestone-v1.md:106 and :376 refuse a title that is only an ID or wave label but give no grammar for a wave label; the w<N>, wave <N> and m<N> spellings are the implementer's reading and the spec offers no list to derive the set from.

This brief is gate: model with every risk answer no; on this PASS, the same branch flips the stream index row 03 from implemented to verified (the verifier makes that flip; CI owns verified to done).

Tree-Digest: sha256:50b95da02cf2100dcfdf85f5f03d28396ff13cda4a48a5c31bd11d09a1662cfe
Container-Image: sha256:c556f436ff2789b07b2097d50a9d7b5f1266b09f3c40f51b4f02e52bbac7f217
Verification-Attestation: medici-finance/assay#5352 run=056d54d37fb04a5a8ee8e65c3ec4b8393f3be97152131a93ed88788364a7db4b source=fede422ee8a5da893f395a34c62b1a982b61a2ff brief=docs/streams/milestone-support/brief-03-load-and-validate-versioned-milestone-records.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=056d54d37fb04a5a8ee8e65c3ec4b8393f3be97152131a93ed88788364a7db4b source=fede422ee8a5da893f395a34c62b1a982b61a2ff tree=sha256:50b95da02cf2100dcfdf85f5f03d28396ff13cda4a48a5c31bd11d09a1662cfe witness=sha256:00269f6b7c7ab5327c10759ab9ce360345815a8d90ff10397a8bb1b8d68141d9 opened=2026-11-02T22:34:29Z closed=2026-11-02T22:35:16Z before=receipt after=check-verifier

**VERIFY: PASS** — rows 1-2 pass in one closed container bracket (verdict=match) at fede422ee8a5, and 19 of 19 manifest mutations were caught (supplemental, no acceptance credit).
Verifier pass, 2026-11-10, by a non-implementer (model claude-opus-5-5, tier strong) at merged main 612750a12406f19a96a83e6ea7687d794f772f9f. This is a re-verification of a brief already at verified. Delivering change: #5337, merge commit f4dffce678faea6be3c977d0e6b0ade4946f9b2a, first parent 5eb4ad04881243f9414658dae103b7b7d9c48059. No delivered file under statusgen or schemas (milestones.go, its test, load.go, model.go, parse.go, the 03 fixtures and mutation manifest, and schemas/milestone-v1.json) differs between that merge and this source. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (run 10829a4c0516, attestation #6038, tool v1.0.81, runtime darwin-arm64). Installed statusgen v1.0.81 on the host and in the image. The Verify table re-derived with 2 rows and 0 author-added (deskpathguard rederive, base 612750a12406).

Rows 1-2 (check:ci) ran in one closed container bracket. Image: verify-runner v1.0.81, pinned by the digest in the release's image manifest (Container-Image below), go 1.27.3 linux/arm64, run on the host's local Docker engine (OrbStack) with --network none, --read-only, --cap-drop ALL, no-new-privileges, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null and a fresh module cache filled by the open step (Module-Cache below). The home, its git common dir, the receipt and the module cache were mounted read-only; only the witness output directory and a tmpfs were writable, both outside the home. No forge credential entered the container. Each row's output hash is the empty-output digest because the command sends its test output to a temporary file and checks it with grep -q, so exit 0 is the named-PASS result. Both named tests drive the production loadStreams seam (statusgen/milestones_test.go calls loadStreams at lines 236, 383, 413, 427 and 442). Neither row carries a risk-bearing tag and the brief answers every risk question no, so no fail-first base witness applies. The close step re-admitted the run and --bracket-digest reports verdict=match.

Row S2 is supplemental and carries no acceptance credit. It ran the brief's declared mutation manifest in the same image with --network none and the same read-only module cache, against a tracked-file snapshot of this source outside the home.


Risk-bearing values. The brief carries risk metadata, all no, and is not irreversible. Enumerated over every non-test Go file in the diff of 5eb4ad048812..f4dffce678fa (statusgen/milestones.go, statusgen/load.go, statusgen/model.go, statusgen/parse.go) and the schema schemas/milestone-v1.json. load.go, model.go and parse.go add only a call, struct fields and an opt-in read, with no literal. Literals found: milestoneSchema = "milestone-v1" (statusgen/milestones.go:53); the coverage states "known" and "unknown" (:60-61); the record filename pattern (:165), criterion ID pattern (:166) and ID-or-wave-label title pattern (:167); the closed frontmatter key set (:169-170) and required body sections (:173-174); the contract-version floor version < 1 (:310); the ignored README.md index (:239); the empty-cell markers "—", "-" and "none" (:580); the canonical directory docs/streams/<stream>/milestones (:656); and in the schema the schema const (schemas/milestone-v1.json:20), the milestone ID pattern (:25), contract-version minimum 1 (:29) and the contributes and requires-milestones reference patterns (:52, :60). No value is irreversible; each is undone by an edit and a release. A wrong one mis-reads, refuses or wrongly accepts a milestone record. The coverage state names, the empty-cell markers and the README.md exclusion are internal spellings ranked last. Ranked top entries:

- RISK-VALUE: DERIVED — milestoneSchema = "milestone-v1" @ statusgen/milestones.go:53 — spec/milestone-v1.md:81 and :103 name exactly this schema, and schemas/milestone-v1.json:20 pins it as const; the loader, the schema and the spec agree.
- RISK-VALUE: DERIVED — contract-version floor = version < 1 refused @ statusgen/milestones.go:310 — spec/milestone-v1.md:82 and :105 define contract-version as a positive integer, and schemas/milestone-v1.json:29 sets minimum 1; the reference patterns at schemas/milestone-v1.json:52 and :60 require the same positive version selector [1-9][0-9]*.
- RISK-VALUE: DERIVED — milestoneFileRe = `^m-[0-9]{2,}-[a-z0-9][a-z0-9-]*\.md$` @ statusgen/milestones.go:165 — spec/milestone-v1.md:35 and :354 name records m-<NN>-<slug>.md and :42 pins NN to at least two digits; the slug class admits the -v2 suffix spec/milestone-v1.md:35 allows, and the mutation filename-version-inference shows the version is not read from the name.
- RISK-VALUE: DERIVED — milestoneCritRe = `^C[0-9]{2,}$` @ statusgen/milestones.go:166 — spec/milestone-v1.md:381 requires criterion IDs of the form C<NN>, with the same at-least-two-digit padding as m-<NN>.
- RISK-VALUE: DERIVED — milestone ID pattern = `^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*[:/]m-[0-9]{2,}$` @ schemas/milestone-v1.json:25 — the three segments plus m-<NN> match the full colon-only ID at spec/milestone-v1.md:40-42, and the [:/] alternative admits the earlier slash spelling that spec/milestone-v1.md:58-59 and :365 keep as a compatibility input.
- RISK-VALUE: NAMED, NOT DERIVED — milestoneLabelRe = `(?i)^(m-?[0-9]+|wave[ -]?[0-9]+|w[0-9]+)$` @ statusgen/milestones.go:167 — spec/milestone-v1.md:106 and :376 refuse a title that is only an ID or wave label but give no grammar for a wave label; the w<N>, wave <N> and m<N> spellings are the implementer's reading and the spec offers no list to derive the set from.

This brief is gate: model with every risk answer no. Its stream index row 03 is already verified (since 2026-11-02); this pass flips nothing, and CI owns verified to done.

Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:03a2949dfe483f2645e14b85369c1923f1fb4710c7e5ea37a9b915d0073dde59
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6038 run=10829a4c05164da85442095945d65def8f39191abaa503b0a1d7a82685cfe35d source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/milestone-support/brief-03-load-and-validate-versioned-milestone-records.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=10829a4c05164da85442095945d65def8f39191abaa503b0a1d7a82685cfe35d source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:2d7ebd446489fbc04e1700420e3d40dce86c5da03d754b872bc1a239d074eda6 opened=2026-11-10T11:09:57Z closed=2026-11-10T11:10:41Z before=receipt after=check-verifier

**VERIFY: PASS** — rows 1-2 pass in one closed container bracket (verdict=match) at 612750a12406, and 19 of 19 manifest mutations were caught (supplemental, no acceptance credit).

Verifier pass, 2026-11-11, by a non-implementer (model claude-opus-5-5, tier strong) at merged main d0809b9691ed210a8e27ff1147457b9c91f6bffc. This is a re-verification of a brief already at verified. Delivering change: #5337, merge commit f4dffce678faea6be3c977d0e6b0ade4946f9b2a, first parent 5eb4ad04881243f9414658dae103b7b7d9c48059. No delivered file under statusgen or schemas (milestones.go, its test, load.go, model.go, parse.go, the 03 fixtures and mutation manifest, the shared 01 mutation runner and schemas/milestone-v1.json) differs between that merge and this source. The delivered spec/milestone-v1.md did change after that merge: later milestone-support commits inserted 140 lines after its line 401. Every spec line cited below sits above that insert and reads the same, and the spec file is unchanged since the previous pass at 612750a12406. Since the previous pass at 612750a12406 only the milestone-support/08 mutation files changed under the milestone-support testdata directory. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (run 36f9f5c02b00, attestation #6220, tool v1.0.82, runtime darwin-arm64). Installed statusgen v1.0.82 on the host and in the image. The Verify table re-derived with 2 rows and 0 author-added (deskpathguard rederive, base d0809b9691ed).

Rows 1-2 (check:ci) ran in one closed container bracket. Image: verify-runner v1.0.82, pinned by the image index digest the v1.0.82 release records in its verify-runner image reference (Container-Image below; the reference file's sha256 matches the release checksums), go 1.27.3 linux/arm64, git 2.56.0, run on the host's local Docker engine (OrbStack) with --network none, --read-only, --cap-drop ALL, no-new-privileges, the host uid, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null and a fresh module cache filled by the open step (Module-Cache below). The home, its git common dir, the receipt and the module cache were mounted read-only; only the witness output directory and a tmpfs were writable, both outside the home. No forge credential entered the container. Each row's output hash is the empty-output digest because the command sends its test output to a temporary file and checks it with grep -q, so exit 0 is the named-PASS result. Both named tests drive the production loadStreams seam (statusgen/milestones_test.go calls loadStreams at lines 236, 383, 413, 427 and 442). Neither row carries a risk-bearing tag and the brief answers every risk question no, so no fail-first base witness applies. The close step re-admitted the run and --bracket-digest reports verdict=match.

Row S3 is supplemental and carries no acceptance credit. It ran the brief's declared mutation manifest in the same image with --network none and the same read-only module cache, against a tracked-file snapshot of this source outside the home.


Risk-bearing values. The brief carries risk metadata, all no, and is not irreversible. Enumerated over every non-test Go file in the diff of 5eb4ad048812..f4dffce678fa (statusgen/milestones.go, statusgen/load.go, statusgen/model.go, statusgen/parse.go) and the schema schemas/milestone-v1.json, each re-read at d0809b9691ed with unchanged line numbers. load.go, model.go and parse.go add only a call, struct fields and an opt-in read, with no literal. Literals found: milestoneSchema = "milestone-v1" (statusgen/milestones.go:53); the coverage states "known" and "unknown" (:60-61); the record filename pattern (:165), criterion ID pattern (:166) and ID-or-wave-label title pattern (:167); the closed frontmatter key set (:169-170) and required body sections (:173-174); the ignored README.md index (:239); the contract-version floor version < 1 (:310); the empty-cell markers "—", "-" and "none" (:580); the canonical directory docs/streams/<stream>/milestones (:656); and in the schema the schema const (schemas/milestone-v1.json:20), the milestone ID pattern (:25), contract-version minimum 1 (:29) and the contributes and requires-milestones reference patterns (:52, :60). No value is irreversible; each is undone by an edit and a release. A wrong one mis-reads, refuses or wrongly accepts a milestone record. The coverage state names, the empty-cell markers and the README.md exclusion are internal spellings ranked last. Ranked top entries:

- RISK-VALUE: DERIVED — milestoneSchema = "milestone-v1" @ statusgen/milestones.go:53 — spec/milestone-v1.md:81 and :103 name exactly this schema, and schemas/milestone-v1.json:20 pins it as const; the loader, the schema and the spec agree.
- RISK-VALUE: DERIVED — contract-version floor = version < 1 refused @ statusgen/milestones.go:310 — spec/milestone-v1.md:82 and :105 define contract-version as a positive integer, and schemas/milestone-v1.json:29 sets minimum 1; the reference patterns at schemas/milestone-v1.json:52 and :60 require the same positive version selector [1-9][0-9]*.
- RISK-VALUE: DERIVED — milestoneFileRe = `^m-[0-9]{2,}-[a-z0-9][a-z0-9-]*\.md$` @ statusgen/milestones.go:165 — spec/milestone-v1.md:35 and :354 name records m-<NN>-<slug>.md and :42 pins NN to at least two digits; the slug class admits the -v2 suffix spec/milestone-v1.md:35 allows, and the mutation filename-version-inference shows the version is not read from the name.
- RISK-VALUE: DERIVED — milestoneCritRe = `^C[0-9]{2,}$` @ statusgen/milestones.go:166 — spec/milestone-v1.md:381 requires criterion IDs of the form C<NN>, with the same at-least-two-digit padding as m-<NN>.
- RISK-VALUE: DERIVED — milestone ID pattern = `^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*[:/]m-[0-9]{2,}$` @ schemas/milestone-v1.json:25 — the three segments plus m-<NN> match the full colon-only ID at spec/milestone-v1.md:40-42, and the [:/] alternative admits the earlier slash spelling that spec/milestone-v1.md:58-59 and :365 keep as a compatibility input.
- RISK-VALUE: NAMED, NOT DERIVED — milestoneLabelRe = `(?i)^(m-?[0-9]+|wave[ -]?[0-9]+|w[0-9]+)$` @ statusgen/milestones.go:167 — spec/milestone-v1.md:106 and :376 refuse a title that is only an ID or wave label but give no grammar for a wave label; the w<N>, wave <N> and m<N> spellings are the implementer's reading and the spec offers no list to derive the set from.

This brief is gate: model with every risk answer no. Its stream index row 03 is already verified (since 2026-11-02); this pass flips nothing, and CI owns verified to done.

Tree-Digest: sha256:9bcac3a5db2108cdd91a6af84c9ac32b3d3356eff8839ceeeb0abe1177946a4e
Container-Image: sha256:43db6da8cd159b2c822af62bb859f1a305637c066ea1a750df16dfd5d7b99563
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6220 run=36f9f5c02b00abfb05640fdfd5f7b0e47afe0fb08bf60d01607f832ce9074265 source=d0809b9691ed210a8e27ff1147457b9c91f6bffc brief=docs/streams/milestone-support/brief-03-load-and-validate-versioned-milestone-records.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=36f9f5c02b00abfb05640fdfd5f7b0e47afe0fb08bf60d01607f832ce9074265 source=d0809b9691ed210a8e27ff1147457b9c91f6bffc tree=sha256:9bcac3a5db2108cdd91a6af84c9ac32b3d3356eff8839ceeeb0abe1177946a4e witness=sha256:048a4ac4e78ca841c2eb20d25100d9cabb5b687845c07147931b4228f5fa0b28 opened=2026-11-11T23:18:25Z closed=2026-11-11T23:19:29Z before=receipt after=check-verifier

**VERIFY: PASS** — rows 1-2 pass in one closed container bracket (verdict=match) at d0809b9691ed, and 19 of 19 manifest mutations were caught (supplemental, no acceptance credit).
Verifier pass, 2026-11-13, by a non-implementer (model claude-opus-5-5, tier strong) at merged main 5d0fa120d3da3702ac3a717f9ed9fa68f7a6ca10. This is a re-verification of a brief already at verified. Delivering change: #5337, merge commit f4dffce678faea6be3c977d0e6b0ade4946f9b2a, first parent 5eb4ad04881243f9414658dae103b7b7d9c48059. Since that merge, the only delivered file under statusgen or schemas that differs is statusgen/model.go: the milestone-support/07 delivery added an evaluation import and one Stream field, MilestoneReadiness, with no literal. milestones.go, its test, load.go, parse.go, the 03 fixtures and mutation manifest, the shared 01 mutation runner and schemas/milestone-v1.json are unchanged. The delivered spec/milestone-v1.md changed after the previous pass at d0809b9691ed only in hunks from its line 425 down, and every spec line cited below sits above them and reads the same. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (run 2177d17d7302, attestation #6342, tool v1.0.83, runtime darwin-arm64). Installed statusgen v1.0.83 on the host and in the image. The Verify table re-derived with 2 rows and 0 author-added (deskpathguard rederive, base 5d0fa120d3da).

Rows 1-2 (check:ci) ran in one closed container bracket. Image: verify-runner v1.0.83, pinned by digest (Container-Image below), go 1.27.3 linux/arm64, git 2.56.0, run on the host's local Docker engine (OrbStack) with --network none, --read-only, --cap-drop ALL, no-new-privileges, the host uid, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null and a fresh module cache filled by the open step (Module-Cache below). The home, its git common dir, the receipt and the module cache were mounted read-only; only the witness output directory and a tmpfs were writable, both outside the home. No forge credential entered the container. Each row's output hash is the empty-output digest because the command sends its test output to a temporary file and checks it with grep -q, so exit 0 is the named-PASS result. Both named tests drive the production loadStreams seam (statusgen/milestones_test.go calls loadStreams at lines 236, 383, 413, 427 and 442). Neither row carries a risk-bearing tag and the brief answers every risk question no, so no fail-first base witness applies. The close step re-admitted the run and --bracket-digest reports verdict=match. This dispatch made one attempt at the table, and it is the credited one.

Row S4 is supplemental and carries no acceptance credit. It ran the brief's declared mutation manifest in the same image with --network none and the same read-only module cache, against a tracked-file snapshot of this source outside the home.


Risk-bearing values. The brief carries risk metadata, all no, and is not irreversible. Enumerated over every non-test Go file in the diff of 5eb4ad048812..f4dffce678fa (statusgen/milestones.go, statusgen/load.go, statusgen/model.go, statusgen/parse.go) and the schema schemas/milestone-v1.json; milestones.go and the schema were re-read at 5d0fa120d3da with unchanged line numbers, and the later model.go change adds no literal. load.go, model.go and parse.go add only a call, struct fields and an opt-in read, with no literal. Literals found: milestoneSchema = "milestone-v1" (statusgen/milestones.go:53); the coverage states "known" and "unknown" (:60-61); the record filename pattern (:165), criterion ID pattern (:166) and ID-or-wave-label title pattern (:167); the closed frontmatter key set (:169-170) and required body sections (:173-174); the ignored README.md index (:239); the contract-version floor version < 1 (:310); the empty-cell markers "—", "-" and "none" (:580); the canonical directory docs/streams/<stream>/milestones (:656); and in the schema the schema const (schemas/milestone-v1.json:20), the milestone ID pattern (:25), contract-version minimum 1 (:29) and the contributes and requires-milestones reference patterns (:52, :60). No value is irreversible; each is undone by an edit and a release. A wrong one mis-reads, refuses or wrongly accepts a milestone record. The coverage state names, the empty-cell markers and the README.md exclusion are internal spellings ranked last. Ranked top entries:

- RISK-VALUE: DERIVED — milestoneSchema = "milestone-v1" @ statusgen/milestones.go:53 — spec/milestone-v1.md:81 and :103 name exactly this schema, and schemas/milestone-v1.json:20 pins it as const; the loader, the schema and the spec agree.
- RISK-VALUE: DERIVED — contract-version floor = version < 1 refused @ statusgen/milestones.go:310 — spec/milestone-v1.md:82 and :105 define contract-version as a positive integer, and schemas/milestone-v1.json:29 sets minimum 1; the reference patterns at schemas/milestone-v1.json:52 and :60 require the same positive version selector [1-9][0-9]*.
- RISK-VALUE: DERIVED — milestoneFileRe = `^m-[0-9]{2,}-[a-z0-9][a-z0-9-]*\.md$` @ statusgen/milestones.go:165 — spec/milestone-v1.md:35 and :354 name records m-<NN>-<slug>.md and :42 pins NN to at least two digits; the slug class admits the -v2 suffix spec/milestone-v1.md:35 allows, and the mutation filename-version-inference shows the version is not read from the name.
- RISK-VALUE: DERIVED — milestoneCritRe = `^C[0-9]{2,}$` @ statusgen/milestones.go:166 — spec/milestone-v1.md:381 requires criterion IDs of the form C<NN>, with the same at-least-two-digit padding as m-<NN>.
- RISK-VALUE: DERIVED — milestone ID pattern = `^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*[:/]m-[0-9]{2,}$` @ schemas/milestone-v1.json:25 — the three segments plus m-<NN> match the full colon-only ID at spec/milestone-v1.md:40-42, and the [:/] alternative admits the earlier slash spelling that spec/milestone-v1.md:58-59 and :365 keep as a compatibility input.
- RISK-VALUE: NAMED, NOT DERIVED — milestoneLabelRe = `(?i)^(m-?[0-9]+|wave[ -]?[0-9]+|w[0-9]+)$` @ statusgen/milestones.go:167 — spec/milestone-v1.md:106 and :376 refuse a title that is only an ID or wave label but give no grammar for a wave label; the w<N>, wave <N> and m<N> spellings are the implementer's reading and the spec offers no list to derive the set from.

This brief is gate: model with every risk answer no. Its stream index row 03 is already verified (since 2026-11-02); this pass flips nothing, and CI owns verified to done.

Tree-Digest: sha256:00bd341253e4395ec9ef56840e2ab24fb2035f6523ec58facee18521cbd7f2e9
Container-Image: sha256:472a3fce50e18c742c36ac54d6898331ea7edad409c2499dc2d8855e8dac71b4
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6342 run=2177d17d7302fc2b7aa234ab38835cf878bfbb0f1f3ad1c1ee2895b64d35ef6a source=5d0fa120d3da3702ac3a717f9ed9fa68f7a6ca10 brief=docs/streams/milestone-support/brief-03-load-and-validate-versioned-milestone-records.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=2177d17d7302fc2b7aa234ab38835cf878bfbb0f1f3ad1c1ee2895b64d35ef6a source=5d0fa120d3da3702ac3a717f9ed9fa68f7a6ca10 tree=sha256:00bd341253e4395ec9ef56840e2ab24fb2035f6523ec58facee18521cbd7f2e9 witness=sha256:d9f4338f54dfff7867a566aa954494360018a335d39a04028ad2919fb98b55af opened=2026-11-13T01:29:57Z closed=2026-11-13T01:30:36Z before=receipt after=check-verifier

**VERIFY: PASS** — rows 1-2 pass in one closed container bracket (verdict=match) at 5d0fa120d3da, and 19 of 19 manifest mutations were caught (supplemental, no acceptance credit).

Verifier pass, 2026-11-18, by a non-implementer (model claude-opus-5-5, tier strong) at merged main 1f539222547137c23506430312be206ceebea566. This is a re-verification of a brief already at verified. Delivering change: #5337, merge commit f4dffce678faea6be3c977d0e6b0ade4946f9b2a (on the first-parent chain of this source), first parent 5eb4ad04881243f9414658dae103b7b7d9c48059. milestones.go, its test, parse.go, the 03 fixtures and mutation manifest, the shared 01 mutation runner and schemas/milestone-v1.json are unchanged between that merge and this source. Since the previous pass at 5d0fa120d3da, the only delivered files under statusgen or schemas that differ are statusgen/load.go (fe214d571a and a45142e6fc: hydration now calls checkBriefFilesMode with the no-history mode, plus comments) and statusgen/model.go (a comment line); neither adds a literal or touches the milestone loader. spec/milestone-v1.md is unchanged since that pass. Pre-work admission: deskdispatch --check-verifier exited 0 for this home and brief before any row (run 9a6e8891be6c, attestation #7012, tool v1.0.87, runtime darwin-arm64). Installed statusgen v1.0.87 on the host and in the image. The Verify table re-derived with 2 rows and 0 author-added (deskpathguard rederive, base 1f5392225471); the delivery did not change the Verify section, which still equals the one at its merge base cd08e97833cb.

Rows 1-2 (check:ci) ran in one closed container bracket. Image: verify-runner v1.0.87, pinned by its image index digest (Container-Image below; linux/arm64 platform manifest sha256:3cfd931fc8fb2277df25eafbc68eccfe84ce7d7b92379b927b8c1841d99854d1), go 1.27.4 linux/arm64, git 2.56.1, run on the host's local Docker engine (OrbStack) with --network none, --read-only, --cap-drop ALL, no-new-privileges, the host uid, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, KUBECONFIG=/dev/null and a fresh module cache filled by the open step (Module-Cache below). The home, its git common dir, the receipt and the module cache were mounted read-only; only the witness output directory and a tmpfs were writable, both outside the home. No forge credential entered the container. Each row's output hash is the empty-output digest because the command sends its test output to a temporary file and checks it with grep -q, so exit 0 is the named-PASS result. Both named tests drive the production loadStreams seam (statusgen/milestones_test.go calls loadStreams at lines 236, 383, 413, 427 and 442). Neither row carries a risk-bearing tag and the brief answers every risk question no, so no fail-first base witness applies. The close step re-admitted the run and --bracket-digest reports verdict=match. This dispatch made one attempt at the table, and it is the credited one.

Row S5 is supplemental and carries no acceptance credit. It ran the brief's declared mutation manifest in the same image with --network none and the same read-only module cache, against a tracked-file snapshot of this source outside the home.


Risk-bearing values. The brief carries risk metadata, all no, and is not irreversible. Enumerated over every non-test Go file in the diff of 5eb4ad048812..f4dffce678fa (statusgen/milestones.go, statusgen/load.go, statusgen/model.go, statusgen/parse.go) and the schema schemas/milestone-v1.json; milestones.go and the schema were re-read at 1f5392225471 with unchanged line numbers, and the later load.go and model.go changes add no literal. load.go, model.go and parse.go add only a call, struct fields and an opt-in read, with no literal. Literals found: milestoneSchema = "milestone-v1" (statusgen/milestones.go:53); the coverage states "known" and "unknown" (:60-61); the record filename pattern (:165), criterion ID pattern (:166) and ID-or-wave-label title pattern (:167); the closed frontmatter key set (:169-170) and required body sections (:173-174); the ignored README.md index (:239); the contract-version floor version < 1 (:310); the empty-cell markers "—", "-" and "none" (:580); the canonical directory docs/streams/<stream>/milestones (:656); and in the schema the schema const (schemas/milestone-v1.json:20), the milestone ID pattern (:25), contract-version minimum 1 (:29) and the contributes and requires-milestones reference patterns (:52, :60). No value is irreversible; each is undone by an edit and a release. A wrong one mis-reads, refuses or wrongly accepts a milestone record. The coverage state names, the empty-cell markers and the README.md exclusion are internal spellings ranked last. Ranked top entries:

- RISK-VALUE: DERIVED — milestoneSchema = "milestone-v1" @ statusgen/milestones.go:53 — spec/milestone-v1.md:81 and :103 name exactly this schema, and schemas/milestone-v1.json:20 pins it as const; the loader, the schema and the spec agree.
- RISK-VALUE: DERIVED — contract-version floor = version < 1 refused @ statusgen/milestones.go:310 — spec/milestone-v1.md:82 and :105 define contract-version as a positive integer, and schemas/milestone-v1.json:29 sets minimum 1; the reference patterns at schemas/milestone-v1.json:52 and :60 require the same positive version selector [1-9][0-9]*.
- RISK-VALUE: DERIVED — milestoneFileRe = `^m-[0-9]{2,}-[a-z0-9][a-z0-9-]*\.md$` @ statusgen/milestones.go:165 — spec/milestone-v1.md:35 and :354 name records m-<NN>-<slug>.md and :42 pins NN to at least two digits; the slug class admits the -v2 suffix spec/milestone-v1.md:35 allows, and the mutation filename-version-inference shows the version is not read from the name.
- RISK-VALUE: DERIVED — milestoneCritRe = `^C[0-9]{2,}$` @ statusgen/milestones.go:166 — spec/milestone-v1.md:381 requires criterion IDs of the form C<NN>, with the same at-least-two-digit padding as m-<NN>.
- RISK-VALUE: DERIVED — milestone ID pattern = `^[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*:[a-z0-9][a-z0-9-]*[:/]m-[0-9]{2,}$` @ schemas/milestone-v1.json:25 — the three segments plus m-<NN> match the full colon-only ID at spec/milestone-v1.md:40-42, and the [:/] alternative admits the earlier slash spelling that spec/milestone-v1.md:58-59 and :365 keep as a compatibility input.
- RISK-VALUE: NAMED, NOT DERIVED — milestoneLabelRe = `(?i)^(m-?[0-9]+|wave[ -]?[0-9]+|w[0-9]+)$` @ statusgen/milestones.go:167 — spec/milestone-v1.md:106 and :376 refuse a title that is only an ID or wave label but give no grammar for a wave label; the w<N>, wave <N> and m<N> spellings are the implementer's reading and the spec offers no list to derive the set from.

This brief is gate: model with every risk answer no. Its stream index row 03 is already verified (since 2026-11-02); this pass flips nothing, and CI owns verified to done.

Tree-Digest: sha256:5846db16e271cf29d457ac6db440e41e878b2ad2a9afe9af07d254bbbb2d0fe4
Container-Image: sha256:c67baa7a3c8ba3d514128f31340489146525a50c29ebb641a68899c650d354a1
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7012 run=9a6e8891be6cff7aa895b42f0da01e74cbe5527ea9ecf1286f8084ce812d8855 source=1f539222547137c23506430312be206ceebea566 brief=docs/streams/milestone-support/brief-03-load-and-validate-versioned-milestone-records.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=9a6e8891be6cff7aa895b42f0da01e74cbe5527ea9ecf1286f8084ce812d8855 source=1f539222547137c23506430312be206ceebea566 tree=sha256:5846db16e271cf29d457ac6db440e41e878b2ad2a9afe9af07d254bbbb2d0fe4 witness=sha256:5bc387d00a710812d30f0dbbf5d4cd784851a6855bee649c5c32c258111cec26 opened=2026-11-18T19:34:07Z closed=2026-11-18T19:35:38Z before=receipt after=check-verifier

**VERIFY: PASS** — rows 1-2 pass in one closed container bracket (verdict=match) at 1f5392225471, and 19 of 19 manifest mutations were caught (supplemental, no acceptance credit).

## Review

Gate: model, derived from the declared risks. Independent review checks compatibility and consumer-flow evidence. No reviewer/worker stamp, release permission or acceptance receipt is created by this authoring change.
