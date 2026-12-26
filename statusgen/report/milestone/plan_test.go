package milestone

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

func testScope(t *testing.T) scope {
	t.Helper()
	reg, err := workref.NewRegistry([]workref.Root{{Cell: "assay", Repo: "assay", Aliases: []string{"old"}}, {Cell: "assay", Repo: "other"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return scope{&workref.Context{Cell: "assay", Repo: "assay"}, reg}
}

// planOf writes the files into the milestones directory of one stream and reads it.
func planOf(t *testing.T, files map[string]string) *plan {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "docs/streams/delivery/milestones")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if to, link := strings.CutPrefix(text, "-> "); link {
			if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tr := &tree.Tree{Root: root, Paths: map[string]tree.PathKind{"docs/spec.md": tree.File, "docs/evidence/c01.md": tree.File, "docs/evidence/runner.md": tree.File}}
	return readPlan(tr, optedIn(), testScope(t), reads)
}

func optedIn() *tree.Stream {
	return &tree.Stream{Name: "delivery", Path: "docs/streams/delivery", Meta: map[string]any{"reader-requirements": map[string]any{
		"schema": "reader-requirements-v1", "required": []any{map[string]any{"operation": "syntax", "schemas": []any{schema}, "semantics": []any{}}}}}}
}

func refs(p *plan) string {
	var out []string
	for _, r := range p.records {
		out = append(out, strings.TrimPrefix(r.ref(), "assay:assay:delivery:"))
	}
	return strings.Join(out, " ")
}

func TestPlan(t *testing.T) {
	canonical, compatible := read(t, "../../testdata/milestone-support/03/canonical.md"), read(t, "../../testdata/milestone-support/03/compatible.md")
	with := func(old, new string) string {
		if strings.Count(canonical, old) != 1 {
			t.Fatalf("%q is not once in the fixture", old)
		}
		return strings.Replace(canonical, old, new, 1)
	}
	const own = "milestone: assay:assay:delivery:m-03"
	for name, c := range map[string]struct {
		files            map[string]string
		want             string
		refused, unknown int
	}{
		"the file name is only a place":    {map[string]string{"m-03-a-v2.md": canonical, "README.md": "index"}, "m-01@1 m-03@1", 0, 0},
		"two versions":                     {map[string]string{"m-03-a.md": canonical, "m-03-b.md": with("contract-version: 1", "contract-version: 2")}, "m-01@1 m-03@1 m-03@2", 0, 0},
		"one version twice":                {map[string]string{"m-03-a.md": canonical, "m-03-b.md": with(own, "milestone: assay:old:delivery:m-03")}, "m-01@1", 2, 0},
		"a link":                           {map[string]string{"m-02-x.md": "-> m-01-runner.md"}, "m-01@1", 1, 0},
		"a name that may hide a record":    {map[string]string{"m-01.markdown": compatible}, "m-01@1", 0, 1},
		"another stream":                   {map[string]string{"m-03-x.md": with(own, "milestone: assay:assay:elsewhere:m-03")}, "m-01@1", 1, 0},
		"another repository":               {map[string]string{"m-03-x.md": with(own, "milestone: assay:other:delivery:m-03")}, "m-01@1", 1, 0},
		"an unknown repository":            {map[string]string{"m-03-x.md": with(own, "milestone: assay:nowhere:delivery:m-03")}, "m-01@1", 1, 0},
		"an unknown key":                   {map[string]string{"m-03-x.md": with("owner: build maintainers\n", "owner: build maintainers\nwave: 2\n")}, "m-01@1", 1, 0},
		"a title that is only the full id": {map[string]string{"m-03-x.md": with(`title: "Build changes are less brittle"`, "title: assay:assay:delivery:m-03")}, "m-01@1", 1, 0},
		"a missing key":                    {map[string]string{"m-03-x.md": with("owner: build maintainers\n", "")}, "m-01@1", 1, 0},
		"a version in the key":             {map[string]string{"m-03-x.md": with(own, own+"@1")}, "m-01@1", 1, 0},
		"a version that is text":           {map[string]string{"m-03-x.md": with("contract-version: 1", `contract-version: "1"`)}, "m-01@1", 1, 0},
		"a milestone as contribution":      {map[string]string{"m-03-x.md": with(`"assay:assay:delivery:b-11", `, `"assay:assay:delivery:m-04@1", `)}, "m-01@1", 1, 0},
		"a brief as prerequisite":          {map[string]string{"m-03-x.md": with(`requires-milestones: ["delivery:m-01@1"]`, `requires-milestones: ["delivery:b-01"]`)}, "m-01@1", 1, 0},
		"a contribution twice":             {map[string]string{"m-03-x.md": with(`"assay:assay:delivery:b-12@2"]`, `"assay:assay:delivery:b-11@3"]`)}, "m-01@1", 1, 0},
		"one contribution named twice":     {map[string]string{"m-03-x.md": with(`"assay:assay:delivery:b-12@2"]`, `"assay:assay:delivery:b-12@2", "assay:assay:delivery:b-12"]`)}, "m-01@1", 1, 0},
		"a label for a title":              {map[string]string{"m-03-x.md": with(`title: "Build changes are less brittle"`, `title: "m-03"`)}, "m-01@1", 1, 0},
		"a missing section":                {map[string]string{"m-03-x.md": with("## Acceptance authority", "## Authority")}, "m-01@1", 1, 0},
		"a bad criterion":                  {map[string]string{"m-03-x.md": with("| C02 | Failing", "| X2 | Failing")}, "m-01@1", 2, 0},
		"an undefined criterion":           {map[string]string{"m-03-x.md": with("| C02 | `assay:assay:delivery:b-12` |", "| C09 | `assay:assay:delivery:b-12` |")}, "m-01@1", 1, 0},
		"an undeclared contributor":        {map[string]string{"m-03-x.md": with("| C02 | `assay:assay:delivery:b-12` |", "| C02 | `assay:assay:delivery:b-13` |")}, "m-01@1", 1, 0},
		"evidence outside":                 {map[string]string{"m-01-runner.md": strings.Replace(compatible, "`docs/evidence/runner.md`", "`../outside/runner.md`", 1)}, "", 1, 0},
		"evidence that is not there":       {map[string]string{"m-01-runner.md": strings.Replace(compatible, "`docs/evidence/runner.md`", "`docs/evidence/gone.md`", 1)}, "m-01@1", 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			if c.files["m-01-runner.md"] == "" {
				c.files["m-01-runner.md"] = compatible
			}
			p := planOf(t, c.files)
			if refs(p) != c.want || len(p.refused) != c.refused || len(p.unknown) != c.unknown {
				t.Errorf("read %q, refused %q, unknown %q", refs(p), p.refused, p.unknown)
			}
		})
	}
	if p := readPlan(&tree.Tree{Root: t.TempDir()}, optedIn(), testScope(t), reads); len(p.unknown) != 1 {
		t.Errorf("no directory: %+v", p)
	}
	if p := readPlan(&tree.Tree{Root: t.TempDir()}, &tree.Stream{Name: "delivery"}, testScope(t), reads); p != nil {
		t.Errorf("a stream that did not opt in has a plan: %+v", p)
	}
}

func TestSelection(t *testing.T) {
	root := repo(t, nil)
	for name, c := range map[string]struct {
		q       Request
		refused bool
	}{
		"no version, none readable":         {Request{Milestone: "build:m-03"}, true},
		"a version this binary cannot read": {Request{}, false},
		"another repository's milestone":    {Request{Milestone: "assay:other:build:m-03@1", Reads: reads}, true},
		"a version nobody wrote":            {Request{Milestone: "build:m-03@7", Reads: reads}, false},
		"a stream that is not there":        {Request{Milestone: "nowhere:m-03@1", Reads: reads}, true},
		"a zone that is not there":          {Request{Zone: "Nowhere/None", Reads: reads}, true},
		"the machine's own zone, whichever": {Request{Zone: "Local", Reads: reads}, true},
	} {
		t.Run(name, func(t *testing.T) {
			r, err := report(t, root, c.q)
			if c.refused != (err != nil) {
				t.Fatalf("report %+v, error %v", r, err)
			}
			if err == nil && (r.Milestone != nil || r.Coverage != streamview.CoverageUnknown || len(r.Unknowns) == 0) {
				t.Errorf("an unread milestone was reported as known: %+v", r)
			}
		})
	}
}

func TestSelfRequirement(t *testing.T) {
	root := repo(t, nil)
	text := strings.Replace(read(t, filepath.Join(root, recordAt)), `requires-milestones: ["`, `requires-milestones: ["build:m-03@1", "`, 1)
	commit(t, root, "2026-07-24T08:00:00Z", "loop", map[string]string{recordAt: text})
	if r, err := report(t, root, Request{Reads: reads}); err == nil {
		t.Errorf("a milestone that requires itself was reported: %+v", r)
	}
}

func TestExtent(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 7, d, 10, 0, 0, 0, time.UTC) }
	ms := []membership{
		{ref: "a", commit: "c1", at: day(1), known: true, members: []string{"u1"}},
		{ref: "b", commit: "c1", at: day(1), known: true, members: []string{"u2"}, requires: []string{"c"}},
		{ref: "c", commit: "c1", at: day(1), known: true, members: []string{"u1", "u3"}, requires: []string{"a"}},
		{ref: "a", commit: "c2", at: day(8), known: true, members: []string{"u1"}, requires: []string{"b", "c"}},
		{ref: "b", commit: "c3", at: day(9), known: true, members: []string{"u2"}, requires: []string{"c"}},
		{ref: "b", commit: "c3", at: day(9)}, // renamed: gone under one name, there under the other
		{ref: "c", commit: "c4", at: day(12)},
	}
	for d, want := range map[int]string{7: "u1", 9: "u1 u2 u3", 10: "u1 u2 u3", 13: "u1 u2 | c: membership unknown at c4"} {
		e := extentAt(ms, "a", day(d))
		if got := strings.Join(append(e.members, prefixed("| ", e.unknown)...), " "); got != want {
			t.Errorf("day %d: %s, want %s", d, got, want)
		}
	}
	c := changes(ms, "a", day(5), day(11))
	if len(c) != 1 || !slices.Equal(c[0].Added, []string{"u2", "u3"}) || c[0].Revision != "c2" {
		t.Errorf("the new prerequisites do not explain the growth: %+v", c)
	}
}

func prefixed(p string, xs []string) (out []string) {
	for _, x := range xs {
		out = append(out, p+x)
	}
	return out
}

func TestStatusAt(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 7, d, 0, 0, 0, 0, time.UTC) }
	b := &tree.Brief{Events: []fact.Event{
		{Kind: fact.KState, At: day(1), State: &fact.StateChange{To: fact.Todo}},
		{Kind: fact.KState, At: day(3), State: &fact.StateChange{To: fact.InProgress}, Basis: fact.Inferred},
		{Kind: fact.KState, At: day(3), State: &fact.StateChange{To: fact.Done}, Basis: fact.Inferred, DateOnly: true},
	}}
	for d, want := range map[int]fact.Status{0: "", 1: fact.Todo, 2: fact.Todo, 9: fact.InProgress} {
		if got := statusAt(b, day(d)); got != want {
			t.Errorf("day %d: %q, want %q", d, got, want)
		}
	}
}
