package author

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var now = time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)

type repo struct {
	*testing.T
	dir string
}

func (r repo) git(args ...string) string {
	r.Helper()
	c := exec.Command("git", append([]string{"-C", r.dir, "-c", "user.name=w", "-c", "user.email=7+w@users.noreply." + "github.com"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := c.CombinedOutput()
	if err != nil {
		r.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r repo) write(p, text string) {
	r.Helper()
	p = filepath.Join(r.dir, p)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.Fatal(err)
	}
}

func (r repo) commit(msg string) string {
	r.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", msg)
	return r.git("rev-parse", "HEAD")
}

func (r repo) load(o tree.Options) *tree.Tree {
	r.Helper()
	o.Root, o.Env, o.Now = r.dir, []string{}, now
	t, err := tree.Load(context.Background(), o)
	if err != nil {
		r.Fatal(err)
	}
	return t
}

func (r repo) stream(name, extra string, rows ...string) {
	r.write("docs/streams/"+name+"/README.md", "---\nstream: "+name+"\nstatus: active\npriority: P1\nrepo: o/n\n"+extra+"---\n# "+name+"\n\n"+
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n"+strings.Join(rows, "\n")+"\n\nafter\n")
}

func (r repo) brief(stream, num, schema, extra string) {
	id := stream + "/" + num
	if schema != v1 {
		id = "c:self:" + stream + ":" + num
	}
	r.write("docs/streams/"+stream+"/brief-"+num+"-x.md", "---\nbrief: "+id+"\ntitle: T\nwhy: w\nwave: 1\ndepends: []\nunblocks: []\neffort: M\ngate: model\n"+
		"risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: "+schema+"\nauthored: 2026-11-01 by x\nsources:\n  - s\n"+extra+
		"---\n# x\n\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n\n## Evidence\n")
}

const row1 = "| 01 | [T](./brief-01-x.md) | 1 | M | todo | — | — |"

func newRepo(t *testing.T) repo {
	r := repo{t, t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nrepos:\n  self: {cell: c, repo: o/n}\n")
	r.stream("a", "", row1)
	r.brief("a", "01", v1, "")
	r.commit("start")
	return r
}

func ask() Ask {
	return Ask{Stream: "a", Title: "Second | thing", Effort: "S", Risk: map[string]string{"regulatory": "no", "customer": "no", "irreversible": "no", "sensitive-data": "no"}}
}

// add plans, loads the proposed tree and judges, as cli does.
func (r repo) add(a Ask) tree.Plan {
	r.Helper()
	t := r.load(tree.Options{})
	p := NewBrief(t, a)
	if p.Exit == 0 {
		p = Judge(p, t, r.load(tree.Options{Files: p.Files}))
	}
	return p
}

func TestNewBrief(t *testing.T) {
	r := newRepo(t)
	a := ask()
	a.Depends, a.Fresh = []string{"a/01"}, "2026-11-02 @ abc1234"
	p := r.add(a)
	if p.Exit != 0 {
		t.Fatal(p.Errs)
	}
	after := r.load(tree.Options{Files: p.Files})
	b := after.ByID["a/02"]
	if b == nil || b.Path != "docs/streams/a/brief-02-second-thing.md" || b.Title != "Second | thing" || b.Wave != 2 || b.Gate != "model" || !b.InTable ||
		b.State.Status != fact.Todo || !slices.Equal(b.Depends, []string{"a/01"}) {
		t.Errorf("the brief reads back as %+v", b)
	}
	if len(b.Checks) != 1 || b.Checks[0].Run != "go test ./..." || b.Checks[0].Class != "ci" {
		t.Errorf("checks: %+v", b.Checks)
	}
	if got := after.ByID["a/01"].Unblocks; !slices.Equal(got, []string{"a/02"}) {
		t.Errorf("the edge back: %q", got)
	}
	if text := string(p.Files[b.Path]); strings.Contains(text, "## Evidence") || strings.Contains(text, "## Verify") || !strings.Contains(text, "freshness-checked 2026-11-02 @ abc1234") {
		t.Error("a new brief keeps its checks in the frontmatter and no evidence at all")
	}
	if _, err := os.Stat(filepath.Join(r.dir, b.Path)); err == nil {
		t.Error("a planner wrote a file")
	}
}

func TestNewBriefGate(t *testing.T) {
	for _, k := range RiskKeys {
		a := ask()
		a.Risk[k] = "yes"
		r := newRepo(t)
		p := r.add(a)
		if p.Exit != 0 {
			t.Fatal(p.Errs)
		}
		if b := r.load(tree.Options{Files: p.Files}).ByID["a/02"]; b.Gate != "human" || !b.Risk.Any() || b.GateWhy == "" {
			t.Errorf("%s: gate %q why %q", k, b.Gate, b.GateWhy)
		}
	}
}

func TestNewBriefRefuses(t *testing.T) {
	r := newRepo(t)
	r.stream("b", "")
	r.write("docs/streams/notable/README.md", "---\nstream: notable\nstatus: active\npriority: P1\n---\n# n\n")
	cases := map[string]func(*Ask){
		"a gate typed by hand":           func(a *Ask) { a.Gate = "model" },
		"an unanswered risk question":    func(a *Ask) { delete(a.Risk, "irreversible") },
		"a vague risk answer":            func(a *Ask) { a.Risk["customer"] = "maybe" },
		"a dependency that is not there": func(a *Ask) { a.Depends = []string{"a/77"} },
		"a dependency elsewhere":         func(a *Ask) { a.Depends = []string{"other:a/01"} },
		"a dependency given twice":       func(a *Ask) { a.Depends = []string{"a/01", "a:b-01"} },
		"a number in use":                func(a *Ask) { a.Number = "1" },
		"a number an open PR holds": func(a *Ask) {
			a.Number, a.Open = "07", []OpenPR{{Number: 3, Files: []string{"docs/streams/a/brief-07-y.md"}}}
		},
		"no number":                  func(a *Ask) { a.Number = "x" },
		"no stream":                  func(a *Ask) { a.Stream = "zz" },
		"no title":                   func(a *Ask) { a.Title = " " },
		"a title of two lines":       func(a *Ask) { a.Title = "x\ngate: model" },
		"an effort off the scale":    func(a *Ask) { a.Effort = "XL" },
		"no table":                   func(a *Ask) { a.Stream = "notable" },
		"a placeholder left":         func(a *Ask) { a.Command = "`test -f <path>`" },
		"a shell nothing here runs":  func(a *Ask) { a.Command, a.Shell = "findstr x y", "cmd" },
		"milestones in an old brief": func(a *Ask) { a.Milestones = []string{"a:m-01@1"} },
		"v4 without other readers":   func(a *Ask) { a.Schema = v4 },
		"v4 with a reader that cannot": func(a *Ask) {
			a.Schema, a.Readers = v4, map[string][]byte{"x": []byte(caps("brief-v2"))}
		},
	}
	for name, change := range cases {
		a := ask()
		change(&a)
		if p := r.add(a); p.Exit != Refused || p.Files != nil || p.Errs == nil {
			t.Errorf("%s: exit %d, %d files, %q", name, p.Exit, len(p.Files), p.Errs)
		}
	}
}

func caps(schema string) string {
	return `{"schema":"reader-capabilities-v1","provider":"other","version":"1","operations":[{"operation":"syntax","schemas":["` + schema + `"],"semantics":[]}]}`
}

func TestNumbers(t *testing.T) {
	r := newRepo(t)
	open := []OpenPR{
		{Number: 5, Files: []string{"docs/streams/a/brief-04-y.md", "docs/streams/b/brief-90-z.md", "docs/streams/a/sub/brief-91.md"}},
		{Number: 6, Fork: true, Files: []string{"docs/streams/a/brief-50-y.md"}},
		{Number: 7, Files: []string{"docs/streams/a/brief-123456-y.md"}},
		{Number: 8, More: 40},
	}
	s := r.load(tree.Options{}).Streams[0]
	for _, c := range []struct {
		want, got string
		open      []OpenPR
		errs      int
	}{{"", "02", nil, 0}, {"", "05", open, 4}, {"3", "03", open, 3}, {"01a", "01a", nil, 0}} {
		var p tree.Plan
		got, err := allot(s, c.want, c.open, &p)
		if got != c.got || err != nil || len(p.Errs) != c.errs {
			t.Errorf("want %q: got %q, %v, notes %q", c.want, got, err, p.Errs)
		}
	}
	for _, bad := range []string{"01", "001", "04", "10000", "-1", "+2", "1ab"} {
		if got, err := allot(s, bad, open, &tree.Plan{}); err == nil {
			t.Errorf("%q was given out as %q", bad, got)
		}
	}
}

func TestSchemas(t *testing.T) {
	r := newRepo(t)
	r.stream("b", "", "| 01 | [T](./brief-01-x.md) | 1 | M | todo | — | — |")
	r.brief("b", "01", v2, "")
	a := ask()
	a.Stream = "b"
	p := r.add(a)
	if p.Exit != 0 {
		t.Fatal(p.Errs)
	}
	if b := r.load(tree.Options{Files: p.Files}).ByID["b/02"]; b.Schema != v2 || b.Name != "c:self:b:02" || b.Wave != 1 {
		t.Errorf("%s %s wave %d", b.Schema, b.Name, b.Wave)
	}
	a.Schema, a.UUID, a.Depends = v4, "6f1c2f0e-3b1a-4c58-9d5e-0a1b2c3d4e5f", []string{"b/01"}
	a.Readers = map[string][]byte{"x": []byte(`{"version":"1","readerCapabilities":` + caps(v4) + `}`)}
	if p = r.add(a); p.Exit != 0 {
		t.Fatal(p.Errs)
	}
	if b := r.load(tree.Options{Files: p.Files}).ByID["b/02"]; b.Name != "c:self:b:b-02" || b.UUID != a.UUID || !slices.Equal(b.Depends, []string{"b/01"}) {
		t.Errorf("v4: %+v", b)
	}
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nrepos:\n  self: {cell: c, repo: o/n}\n  twin: {cell: c, repo: o/n}\n")
	a = ask()
	if a.Stream = "b"; r.add(a).Exit != Refused {
		t.Error("two aliases for one repository: the id would be a guess")
	}
}

func TestRowPlace(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "board: generated\n", row1, "| 09 | [T](./brief-09-x.md) | 1 | M | todo | — | — |")
	r.brief("a", "09", v1, "")
	a := ask()
	a.Number = "4"
	p := r.add(a)
	if p.Exit != 0 {
		t.Fatal(p.Errs)
	}
	var got []string
	for l := range strings.Lines(string(p.Files["docs/streams/a/README.md"])) {
		if strings.HasPrefix(l, "| 0") {
			got = append(got, l[2:4])
		}
	}
	if !slices.Equal(got, []string{"01", "04", "09"}) {
		t.Errorf("rows %q", got)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"A  b/c!": "a-b-c", "日本": "brief", "../../x": "x"} {
		if got := slug(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestAddUnblocks(t *testing.T) {
	for in, want := range map[string]string{
		"---\nunblocks: []\n---\n":                   "---\nunblocks: [\"a/02\"]\n---\n",
		"---\nunblocks: [\"b/01\"]\r\n---\n":         "---\nunblocks: [\"b/01\", \"a/02\"]\r\n---\n",
		"---\nunblocks: ['a/02']\n---\n":             "---\nunblocks: ['a/02']\n---\n",
		"---\nunblocks:\n    - b/01\nwave: 1\n---\n": "---\nunblocks:\n    - b/01\n    - \"a/02\"\nwave: 1\n---\n",
		"---\nunblocks:\nwave: 1\n---\n":             "---\nunblocks:\n  - \"a/02\"\nwave: 1\n---\n",
		"---\nunblocks:\n  - a/02\n---\n":            "---\nunblocks:\n  - a/02\n---\n",
		"---\nunblocks: [a/01,\n  b/02]\n---\n":      "",
		"---\nwave: 1\n---\nunblocks: []\n":          "",
	} {
		got, err := addUnblocks(in, "a/02")
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%q:\n got %q %v\nwant %q", in, got, err, want)
		}
	}
}

func (r repo) merge(probe Probe) tree.Plan {
	r.Helper()
	m, err := tree.Merge(context.Background(), r.dir, "refs/heads/main", "refs/heads/topic")
	if err != nil {
		r.Fatal(err)
	}
	at := func(rev string) *tree.Tree { return r.load(tree.Options{Rev: rev}) }
	return MergeCheck(m, at(m.Commit), at(m.Base), at(m.Head), probe)
}

func TestMergeCheck(t *testing.T) {
	r := newRepo(t)
	r.write(ruleBook, "1. **One** a\n\nmiddle\n\nmiddle\n\nend\n")
	r.write("f", "x\n")
	r.commit("rules")
	r.git("checkout", "-q", "-b", "topic")
	r.commit("nothing")
	if p := r.merge(Probe{}); p.Exit != Clean {
		t.Fatalf("a clean merge: %q", p.Lines)
	}
	pass, fail, other := Built{Result: fact.Pass}, Built{Result: fact.Fail, Exit: 1, Output: "a"}, Built{Result: fact.Fail, Exit: 1, Output: "b"}
	unloaded, empty := Built{Result: fact.Fail, Exit: exitNotLoaded, Output: "a"}, Built{Result: fact.Fail, Exit: exitNoPackages}
	type by = map[string]Built
	for i, c := range []struct {
		merged, head by
		want         int
	}{
		{by{"a": pass, "b": pass}, nil, Clean},
		{by{"a": fail}, by{"a": pass}, Found},
		{by{"a": unloaded}, by{"a": pass}, Found},
		{by{"a": fail}, by{"a": fail}, Clean}, // broken before, so not the merge's doing
		{by{"a": fail, "b": fail}, by{"a": fail, "b": pass}, Found},
		{by{"a": fail, "b": fail}, by{"a": pass, "b": fail}, Found},
		{nil, nil, CouldNot},
		{by{"a": pass, "b": {}}, nil, CouldNot},
		{by{"a": {Result: fact.Held}}, by{"a": pass}, CouldNot},
		{by{"a": fail}, nil, CouldNot},
		{by{"a": fail}, by{"a": {}}, CouldNot},
		{by{"a": fail}, by{"a": other}, CouldNot},
		{by{"a": unloaded}, by{"a": unloaded}, CouldNot},
		{by{"a": empty}, by{"a": empty}, CouldNot},
		{by{"a": pass, "b": empty}, nil, CouldNot},
		{by{"a": fail}, by{"a": empty}, CouldNot},
	} {
		p := r.merge(Probe{Asked: true, Merged: c.merged, Head: c.head})
		if all := strings.Join(p.Lines, "\n"); p.Exit != c.want || strings.Contains(all, "tree builds") != (i == 0) {
			t.Errorf("%d: exit %d, want %d\n%s", i, p.Exit, c.want, all)
		}
	}
	if p := r.merge(Probe{Asked: true, Why: "no runner", Merged: by{"a": pass}}); p.Exit != CouldNot {
		t.Error("a build that could not be asked for is not a pass")
	}

	// Each side is fine by itself; together two rules are 2 and two briefs are 02.
	r.write(ruleBook, "1. **One** a\n\nmiddle\n\nmiddle\n\nend\n2. **Two** topic\n")
	r.stream("a", "", row1, "| 02 | [T](./brief-02-x.md) | 1 | M | todo | — | — |")
	r.brief("a", "02", v1, "")
	r.commit("topic")
	r.git("checkout", "-q", "main")
	r.write(ruleBook, "2. **Two** main\n1. **One** a\n\nmiddle\n\nmiddle\n\nend\n")
	r.write("docs/streams/a/brief-02-other.md", strings.Replace(mustRead(t, r, "docs/streams/a/brief-01-x.md"), "a/01", "a/02", 1))
	r.write(".github/workflows/new.yml", "x")
	r.commit("main")
	p := r.merge(Probe{})
	all := strings.Join(p.Lines, "\n")
	if p.Exit != Found || !strings.Contains(all, "2 rules numbered 2") || !strings.Contains(all, "[unique-id]") || !strings.Contains(all, ".github/workflows/new.yml") {
		t.Errorf("exit %d\n%s", p.Exit, all)
	}
	r.write("f", "main\n")
	r.commit("f")
	r.git("checkout", "-q", "topic")
	r.write("f", "topic\n")
	r.commit("f")
	if p := r.merge(Probe{}); p.Exit != Found || !strings.Contains(p.Lines[1], "f") {
		t.Errorf("a conflict: %q", p.Lines)
	}
	if _, err := tree.Merge(context.Background(), r.dir, "refs/remotes/origin/main", "HEAD"); err == nil {
		t.Error("a base that does not resolve must not read as up to date")
	}
	if r.git("status", "--porcelain") != "" {
		t.Error("the working tree changed")
	}
}

func mustRead(t *testing.T, r repo, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, p))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestShardCheck(t *testing.T) {
	r := newRepo(t)
	r.write("p/a.go", "package p\nfunc A() {}\n")
	r.write("p/b.go", "package p\nfunc B() {}\n")
	r.write("p/c.go", "package p\nfunc C() { A() }\n")
	r.write("p/bad.go", "package p\nfunc {\n")
	r.write("q/d.go", "package q\n")
	r.write("go.work", "x\n")
	tr := r.load(tree.Options{})
	one := func(n string, g ...string) tree.Shard { return tree.Shard{Name: n, Files: g} }
	for name, c := range map[string]struct {
		parts []tree.Shard
		exit  int
		class string
	}{
		"no split":         {nil, Clean, "none-declared"},
		"apart":            {[]tree.Shard{one("x", "p/a.go"), one("y", "p/b.go")}, Clean, "approved"},
		"one part":         {[]tree.Shard{one("x", "p/a.go")}, Found, "plan-shape"},
		"same name":        {[]tree.Shard{one("x", "p/a.go"), one("x", "p/b.go")}, Found, "plan-shape"},
		"uses the other":   {[]tree.Shard{one("x", "p/a.go"), one("y", "p/c.go")}, Found, "symbol-coupling"},
		"overlap":          {[]tree.Shard{one("x", "p/"), one("y", "**/a.go")}, Found, "path-overlap"},
		"nothing there":    {[]tree.Shard{one("x", "p/a.go"), one("y", "z/*")}, Found, "dead-glob"},
		"shared file":      {[]tree.Shard{one("x", "p/a.go"), one("y", "go.work")}, Found, "shared-surface"},
		"cannot be parsed": {[]tree.Shard{one("x", "p/a.go"), one("y", "p/bad.go")}, CouldNot, "COVERAGE-GAP"},
		"other package":    {[]tree.Shard{one("x", "p/a.go"), one("y", "q/*.go")}, CouldNot, "COVERAGE-GAP"},
	} {
		if p := ShardCheck(tr, "a/01", c.parts); p.Exit != c.exit || !strings.Contains(strings.Join(p.Lines, "\n"), c.class) {
			t.Errorf("%s: exit %d %q", name, p.Exit, p.Lines)
		}
	}
	for _, bad := range []string{"", "x", "x=", "=y", "x=,"} {
		if _, err := ParseShard(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestWithdrawalAudit(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "", "| 01 | [T](./brief-01-x.md) | 1 | M | withdrawn | — | — |", "| 02 | [T](./brief-02-x.md) | 1 | M | todo | — | — |")
	r.brief("a", "01", "brief-v3", "withdrawn-date: 2026-11-01\nwithdrawn-reason: r\nsuperseded-by: [\"a/02\"]\n")
	r.brief("a", "02", v1, "")
	tr := r.load(tree.Options{})
	oid := strings.Repeat("ab", 20)
	pr := func(n, branch, file string) string {
		return `{"number":` + n + `,"headRefName":"` + branch + `","headRefOid":"` + oid + `","files":[{"path":"` + file + `"}]}`
	}
	p := WithdrawalAudit(tr, []byte("["+strings.Join([]string{pr("4", "w/a-01-x", "z"), pr("2", "b", "docs/streams/a/brief-01-x.md"), pr("3", "aa-01", "docs/streams/a/brief-02-x.md")}, ",")+"]"))
	var out audit
	if err := json.Unmarshal([]byte(p.Lines[0]), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Affected) != 2 || out.Affected[0].PR != 2 || out.Affected[1].PR != 4 || !slices.Equal(out.Affected[0].Successors, []fact.ID{"a/02"}) || out.PRs != 3 {
		t.Errorf("%+v", out)
	}
	for _, bad := range []string{"", "null", "{}", `[{"number":0}]`, `[{"number":1,"headRefOid":"main","files":[]}]`, `[{"number":1,"headRefOid":"` + oid + `"}]`} {
		if p := WithdrawalAudit(tr, []byte(bad)); p.Exit != CouldNot || p.Lines != nil {
			t.Errorf("snapshot %q: exit %d", bad, p.Exit)
		}
	}
}

func TestPreviewStamps(t *testing.T) {
	r := newRepo(t)
	base := r.commit("base")
	if p := PreviewStamps(r.load(tree.Options{Base: base})); p.Exit != Clean {
		t.Errorf("no change: %q", p.Lines)
	}
	r.stream("a", "", "| 01 | [T](./brief-01-x.md) | 1 | M | done | 2026-11-02 human:kim | 2026-11-02 human:kim |")
	if p := PreviewStamps(r.load(tree.Options{Base: base})); p.Exit != Found || !strings.Contains(strings.Join(p.Lines, "\n"), "human:kim") {
		t.Errorf("a new claim: %q", p.Lines)
	}
	base = r.commit("signed")
	r.stream("a", "", "| 01 | [Another title](./brief-01-x.md) | 1 | M | done | 2026-11-02 human:kim | 2026-11-02 human:kim |")
	if p := PreviewStamps(r.load(tree.Options{Base: base})); p.Exit != Clean {
		t.Errorf("a claim that was there: %q", p.Lines)
	}
	// Wherever it is written and whether or not a reader understands the place.
	for text, n := range map[string]int{"a loose line, human:lee said so": 1, "human:lee human:kim": 2, "| x | y (human:lee) | human:lee |": 2,
		"non-human:lee superhuman:lee human:<name>": 0, "on-behalf-of human:lee": 1, "human:l\u0435e": 1, "human:\u0456an": 1} {
		r.write("docs/notes.md", text+"\n")
		p := PreviewStamps(r.load(tree.Options{Base: base}))
		if want := fmt.Sprintf("%d claim(s)", n); !strings.HasPrefix(p.Lines[len(p.Lines)-1], want) || (p.Exit == Clean) != (n == 0) {
			t.Errorf("%q: exit %d %q", text, p.Exit, p.Lines)
		}
	}
	r.write("docs/notes.md", "done by an app (on-behalf-of human:lee), human:kim\n")
	known := r.load(tree.Options{Base: base})
	known.Config = &tree.Config{Humans: map[string]fact.Actor{"lee": {Login: "lee-x", UID: 3}, "kim": {Login: "kim-x", UID: 4}}}
	if p := PreviewStamps(known); !strings.HasPrefix(p.Lines[len(p.Lines)-1], "1 claim(s)") {
		t.Errorf("an app that spoke for a known person: %q", p.Lines)
	}
	for f, n := range map[string]int{"pkg/testdata/x.md": 1, "docs/.statusgen-fixtures": 1, "docs/streams/a/evals/x.md": 0} {
		r := newRepo(t)
		base := r.commit("base")
		r.write("docs/.statusgen-fixtures", "")
		r.write("docs/streams/a/evals/.statusgen-fixtures", "")
		r.write(f, "human:lee\n")
		r.commit("added")
		if p := PreviewStamps(r.load(tree.Options{Base: base})); p.Exit != n {
			t.Errorf("%s: exit %d %q", f, p.Exit, p.Lines)
		}
	}
	if p := PreviewStamps(r.load(tree.Options{})); p.Exit != CouldNot {
		t.Error("without a base there is no answer")
	}
	if !bytes.Contains([]byte(mustRead(t, r, "docs/streams/a/README.md")), []byte("kim")) {
		t.Error("the fixture did not change")
	}
}
