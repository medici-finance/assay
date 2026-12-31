package tree

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
)

// repo is a throwaway repository a test writes into.
type repo struct {
	*testing.T
	dir string
}

func newRepo(t *testing.T) repo {
	r := repo{t, t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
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

func (r repo) load(o Options) *Tree {
	r.Helper()
	o.Root = r.dir
	if o.Env == nil {
		o.Env = []string{}
	}
	t, err := Load(context.Background(), o)
	if err != nil {
		r.Fatal(err)
	}
	return t
}

func (r repo) stream(name string, rows ...string) {
	r.write("docs/streams/"+name+"/README.md", "---\nstream: "+name+"\nstatus: active\nrepo: o/n\n---\n# "+name+"\n\n"+
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n"+strings.Join(rows, "\n")+"\n\nafter\n")
}

func briefText(id, extra string) string {
	return "---\nschema: brief-v2\nbrief: c:self:" + strings.Replace(id, "/", ":", 1) + "\ntitle: T " + id + "\nwave: 1\neffort: M\ngate: model\ndepends: []\nunblocks: []\n" +
		"risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: [4]\n" + extra + "---\n# x\n"
}

func gapPaths(t *Tree) (out []string) {
	for _, g := range t.Gaps {
		if g.Path != "" && !strings.HasSuffix(g.Path, "INTAKE.md") && !strings.HasPrefix(g.Why, "delivery-") {
			out = append(out, g.Path)
		}
	}
	return out
}

func TestRowsAndFiles(t *testing.T) {
	r := newRepo(t)
	r.stream("a",
		"| 01 | [T one](brief-01-x.md) | 1 | M | done | 2026-01-01 v | — |",
		"| 02 | no file | 2 | S | todo | - | – |",
		"| 03 | broken file | 0 | S | Implemented | | |",
		"| 05 | twice | 0 | S | todo | | |",
		"| 04 | too few cells | todo |",
		"| 07 | old, no frontmatter | 3 | L | done | | |")
	r.write("docs/streams/a/brief-01-x.md", briefText("a/01", "exec-tier: strong\n"))
	r.write("docs/streams/a/brief-03.md", "---\ntitle: [\n---\n")
	r.write("docs/streams/a/brief-05-x.md", briefText("a/05", ""))
	r.write("docs/streams/a/brief-05-y.md", briefText("a/05", ""))
	r.write("docs/streams/a/brief-06.md", briefText("a/06", ""))
	r.write("docs/streams/a/brief-07.md", "# just text\n")
	r.write("docs/streams/a/brief-01-notes.md", "# shares the number, is no brief\n")
	r.write("docs/streams/a/n-issue-9.md", "---\nschema: placeholder-v1\nbrief: a/n-issue-9\nissue: 9\nrepo: o/n\nlabels: [Security]\n---\n")
	r.write("docs/streams/a/done/issue-8.md", "---\nschema: placeholder-v1\nbrief: a/issue-8\nissue: 8\nrepo: o/n\nstatus: done\n---\n")
	r.write("docs/streams/b/notes.md", "a stream without a README")
	r.write("docs/streams/regs/README.md", "It is a register,\nnot a stream.")
	r.write("docs/archive/old/README.md", "---\nstream: old\nstatus: done\n---\n| # | Brief | Wave | Status | Verified | Reviewed |\n|-|-|-|-|-|-|\n| 01 | O | 0 | done | | |\n")
	r.commit("x")
	tr := r.load(Options{})

	var rows []string
	for b := range tr.Rows() {
		rows = append(rows, string(b.ID)+" "+string(b.State.Status))
	}
	want := []string{"a/01 done", "a/02 todo", "a/03 implemented", "a/05 todo", "a/07 done", "a/n-issue-9 todo"}
	if !slices.Equal(rows, want) {
		t.Errorf("rows %q", rows)
	}
	if got, want := gapPaths(tr), []string{"docs/streams/a/README.md", "docs/streams/a/brief-03.md", "docs/streams/b"}; !slices.Equal(got, want) {
		t.Errorf("gaps %q", got)
	}
	for _, g := range tr.Gaps {
		if len(gapPaths(&Tree{Gaps: []Gap{g}})) == 1 && !g.Blocks {
			t.Errorf("%s hides part of the board but does not block", g.Path)
		}
	}
	one := tr.ByID["a/01"]
	if one.Path != "docs/streams/a/brief-01-x.md" || one.ExecTier != "strong" || !one.RiskSet || one.Issues[0] != "o/n#4" || one.Legacy.Reviewed != "" {
		t.Errorf("a/01: %+v", one)
	}
	if b := tr.ByID["a/02"]; b.Path != "" || !b.InTable {
		t.Errorf("a row without a file: %+v", b)
	}
	if n := len(tr.Streams[0].Briefs); n != 8 || tr.ByID["a/05"].Path != "docs/streams/a/brief-05-x.md" || tr.ByID["a/06"].InTable {
		t.Errorf("%d briefs, 05 is %s", n, tr.ByID["a/05"].Path)
	}
	if p := tr.ByID["a/n-issue-9"]; p.Gate != "human" || p.Intake != "classification-needed" {
		t.Errorf("placeholder: %+v", p)
	}
	if d := tr.ByID["a/issue-8"]; d == nil || !d.Archived || d.State.Status != fact.Done {
		t.Error("a finished placeholder must still resolve")
	}
	if o := tr.ByID["old/01"]; o == nil || !o.Archived || len(tr.Streams) != 1 {
		t.Error("an archived brief must resolve without being on the board")
	}
}

func TestDoneDirectoryIsRead(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	put := func(p, n, status string) {
		r.write("docs/streams/a/"+p+"issue-"+n+".md", "---\nschema: placeholder-v1\nbrief: a/issue-"+n+"\nissue: "+n+"\nrepo: o/n\n"+status+"---\n")
	}
	put("done/", "1", "status: done\n")
	put("done/", "2", "status: todo\n")
	put("done/", "3", "")
	put("done/", "6", "status: done\n")
	put("", "6", "status: todo\n")
	r.write("docs/streams/a/done/issue-4.md", "not a placeholder\n")
	r.write("docs/streams/a/done/issue-5.md", "---\nschema: [\n---\n")
	r.commit("x")
	for name, o := range map[string]Options{"working tree": {}, "commit": {Rev: "HEAD"}} {
		tr := r.load(o)
		var rows []string
		for b := range tr.Rows() {
			rows = append(rows, string(b.ID)+" "+string(b.State.Status))
		}
		if slices.Sort(rows); !slices.Equal(rows, []string{"a/issue-2 todo", "a/issue-3 todo", "a/issue-6 todo"}) {
			t.Errorf("%s: open placeholders %q", name, rows)
		}
		if b := tr.ByID["a/issue-1"]; b == nil || !b.Archived || b.State.Status != fact.Done {
			t.Errorf("%s: finished placeholder %+v", name, b)
		}
		if tr.ByID["a/issue-6"].Archived {
			t.Errorf("%s: a finished copy hid the open placeholder", name)
		}
		if got := gapPaths(tr); !slices.Equal(got, []string{"docs/streams/a/done/issue-4.md", "docs/streams/a/done/issue-5.md"}) {
			t.Errorf("%s: gaps %q", name, got)
		}
		for _, id := range []fact.ID{"a/issue-4", "a/issue-5"} {
			if b := tr.ByID[id]; b == nil || b.State.Status == fact.Done {
				t.Errorf("%s: %s must not count as done: %+v", name, id, b)
			}
		}
	}
}

func TestDeclaredFiles(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | x | 1 | M | todo | | |", "| 02 | y | 1 | M | todo | | |")
	const context = "## Context\nfiles: `x/prose.go`, `x/*.md`\n"
	r.write("docs/streams/a/brief-01.md", briefText("a/01", "authored: 2026-10-01 by the planner\n")+context)
	r.write("docs/streams/a/brief-02.md", briefText("a/02", "files: [x/field.go]\n")+context)
	r.write("x/prose.go", "x")
	first := r.commit("one")
	r.write("x/other.go", "x")
	r.commit("two")
	tr := r.load(Options{Base: first})
	for _, side := range []*Tree{tr, tr.Base} {
		if g := gapPaths(side); !slices.Equal(g, []string{"docs/streams/a/brief-01.md"}) {
			t.Errorf("what cannot be read is a gap on both sides: %q", g)
		}
		if f := side.ByID["a/01"].Files; !slices.Equal(f, []string{"x/prose.go"}) {
			t.Errorf("files from the text: %q", f)
		}
		if f := side.ByID["a/02"].Files; !slices.Equal(f, []string{"x/field.go"}) {
			t.Errorf("the field wins over the text: %q", f)
		}
		if c := side.Git.Touched["x/prose.go"]; c == nil || c.Hash != first {
			t.Errorf("code paths need their last commit too: %+v", c)
		}
	}
	if tr.Base.Git.Touched["x/other.go"] != nil || tr.Git.Touched["x/other.go"] == nil {
		t.Error("the base must not know later commits")
	}
	if b := tr.ByID["a/01"]; b.Authored.Format(time.DateOnly) != "2026-10-01" || b.Bad != nil {
		t.Errorf("authored: %v %q", b.Authored, b.Bad)
	}
}

func TestWhereAnApprovedDocumentGoes(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	want := map[string]bool{}
	for p, c := range map[string]struct {
		text string
		lost bool
	}{
		"docs/none.md":        {"# T\n\n**Status:** approved — go\n\n## More\n\n**Routes-to:** docs/streams/a/\n", true},
		"docs/empty.md":       {"**Status:** routed\n**Routes-to:**  \n", true},
		"docs/there.md":       {"**Status:** routed\n**Routes-to:** docs/streams/a/\n", false},
		"docs/draft.md":       {"**Status:** draft\n", false},
		"docs/field.md":       {"---\nstatus: approved\n---\n# T\n", false}, // it never opted in
		"docs/both.md":        {"---\nstatus: approved\n---\n**Status:** draft\n", true},
		"docs/archive/old.md": {"**Status:** approved\n", false},
		"spec/a/one.md":       {"**Status:** approved\n\n[gone](nowhere.md)\n", true},
	} {
		r.write(p, c.text)
		want[p] = c.lost
	}
	r.commit("x")
	for _, d := range r.load(Options{Docs: true}).Docs {
		if lost, ok := want[d.Path]; ok && d.Lost != lost || strings.HasPrefix(d.Path, "spec/") && len(d.Links) > 0 {
			t.Errorf("%+v", d)
		}
		delete(want, d.Path)
	}
	if len(want) > 0 {
		t.Errorf("not read: %v", want)
	}
}

// TestADecisionIsWrittenOut: spec/registers-v1.md, 7.3, on aliases and merge keys.
func TestADecisionIsWrittenOut(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	bad := map[string]bool{}
	for id, c := range map[string]struct {
		text string
		bad  bool
	}{
		"DR-plain":    {"rules:\n- {id: one, statement: \"a * b << c\"}\n", false},
		"DR-list":     {"alternatives: &x [none]\naccepted: *x\n", false}, // the rules say nothing of these
		"DR-entry":    {"rules:\n- &r {id: one, statement: s}\n- *r\n", true},
		"DR-value":    {"title: &t s\nrules:\n- {id: one, statement: *t}\n", true},
		"DR-whole":    {"other: &x [{id: one}]\nrules: *x\n", true},
		"DR-supers":   {"other: &x DR-a/b\nrules:\n- {id: one, supersedes: [*x]}\n", true},
		"DR-merge":    {"rules:\n- &r {id: one}\n- {<<: *r, id: two}\n", true},
		"DR-top":      {"other: &x {rules: []}\n<<: *x\n", true},
		"DR-topalias": {"other: &x rules\n*x : []\n", true},
	} {
		r.write("docs/streams/decisions/"+id+".md", "---\nid: "+id+"\n"+c.text+"---\n")
		bad[id] = c.bad
	}
	r.commit("x")
	tr := r.load(Options{})
	if len(tr.Reg.Decisions) != len(bad) {
		t.Errorf("%d of %d records were read: %v", len(tr.Reg.Decisions), len(bad), tr.Gaps)
	}
	for id, want := range bad {
		if got := slices.Contains(gapPaths(tr), "docs/streams/decisions/"+id+".md"); got != want {
			t.Errorf("%s: flagged %v, want %v", id, got, want)
		}
	}
}

func TestRunbooksAndDocState(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	entry := func(id, front, body string) {
		r.write("docs/streams/deploys/"+id+".md", "---\nid: "+id+"\nkind: runbook\n"+front+"---\n"+body)
	}
	entry("R-1", "", "## Drill rows\n\n| # | Evidence |\n|---|---|\n| 1 | ran it |\n| 2 | |\n")
	entry("R-2", "drills:\n- {action: x, evidence: ran it}\n- {action: y}\n", "")
	entry("R-3", "", "## Drill rows\n\n| # | Proof |\n|---|---|\n| 1 | ran it |\n")
	entry("R-4", "drills: many\n", "")
	r.write("docs/one.md", "# T\n\n**Status:** Approved — by hand\n")
	r.write("docs/two.md", "---\nstatus: routed\n---\n**Status:** draft\n")
	r.write("docs/six.md", "---\nstatus: [\n---\n**Status:** approved\n")
	r.commit("x")
	tr := r.load(Options{Docs: true})
	got := map[string][2]int{}
	for _, d := range tr.Reg.Deploys {
		got[d.ID] = [2]int{d.Drills, d.Undrilled}
	}
	for id, want := range map[string][2]int{"R-1": {2, 1}, "R-2": {2, 1}, "R-3": {1, 1}, "R-4": {1, 1}} {
		if got[id] != want {
			t.Errorf("%s: %v, want %v", id, got[id], want)
		}
	}
	if g := gapPaths(tr); !slices.Equal(g, []string{"docs/six.md", "docs/streams/deploys/R-3.md", "docs/streams/deploys/R-4.md"}) {
		t.Errorf("gaps %q", g)
	}
	want := map[string]string{"docs/one.md": "approved", "docs/two.md": "routed", "docs/six.md": ""}
	for _, d := range tr.Docs {
		if w, ok := want[d.Path]; ok && d.State != w {
			t.Errorf("%s is %q, want %q", d.Path, d.State, w)
		}
	}
}

func TestBaseEqualsLoadingThatCommit(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | x | 1 | M | todo | | |", "| 02 | y | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
	r.write("docs/streams/a/brief-02.md", briefText("a/02", ""))
	r.write("docs/gone.md", "[x](streams/a/brief-01.md)")
	r.write("docs/links.md", "[g](gone.md)")
	base := r.commit("base")
	r.git("branch", "side")
	r.stream("a", "| 01 | x | 1 | M | done | | |", "| 02 | y | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-02.md", briefText("a/02", "value: high\n"))
	r.git("rm", "-q", "docs/gone.md")
	r.commit("head")
	r.git("checkout", "-q", "side")
	r.write("other.txt", "x")
	r.commit("the other side moved on")
	r.git("checkout", "-q", "main")
	r.write("docs/streams/a/brief-03.md", briefText("a/03", ""))

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	want := r.load(Options{Rev: base, Docs: true, Now: now})
	for name, o := range map[string]Options{"working tree": {}, "commit": {Rev: "main"}} {
		o.Docs, o.Base, o.Now = true, "side", now
		h := r.load(o)
		if h.Base == nil || h.Base.Rev != base {
			t.Fatalf("%s: no base: %v", name, h.Gaps)
		}
		if j := func(t *Tree) string { b, _ := json.Marshal([]any{view(t), t.Docs, t.Reg, t.Paths}); return string(b) }; j(h.Base) != j(want) {
			t.Errorf("%s: base differs from the commit it stands for:\n%s\n%s", name, j(h.Base), j(want))
		}
		if h.ByID["a/01"].State.Status != fact.Done || h.Base.ByID["a/01"].State.Status != fact.Todo {
			t.Errorf("%s: the head's state leaked into the base", name)
		}
		if h.Docs[0].Links[0].OK != fact.Fail || h.Base.Docs[1].Links[0].OK != fact.Pass {
			t.Errorf("%s: links must resolve against their own tree", name)
		}
		if got := slices.Contains(h.Changed, "docs/streams/a/brief-03.md"); got != (name == "working tree") || !slices.Contains(h.Changed, "docs/gone.md") {
			t.Errorf("%s: changed %q", name, h.Changed)
		}
	}
	if g := r.load(Options{Base: "nowhere"}); g.Base != nil || !slices.ContainsFunc(g.Gaps, func(g Gap) bool { return g.Blocks }) {
		t.Error("a base that cannot be found must be a blocking gap")
	}
}

// view is every brief without its links back to the stream.
func view(t *Tree) map[fact.ID]Brief {
	out := map[fact.ID]Brief{}
	for id, b := range t.ByID {
		c := *b
		c.Stream = nil
		out[id] = c
	}
	return out
}

func TestLinks(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	r.stream("b")
	r.write("docs/archive/old/README.md", "x")
	r.write("docs/streams/a/f/.statusgen-fixtures", "")
	r.write("docs/streams/a/f/x.md", "[dead](nope.md)")
	r.write("nested/STATUS.md", "")
	r.write("changelog/README.md", "x")
	r.write("CHANGELOG.md", "x")
	was := []string{"changelog/eaten.md", "cmd/old.go", "docs/streams/b/old.md", "nested/old.md"}
	for _, f := range was {
		r.write(f, "x")
	}
	r.commit("one")
	r.git(append([]string{"rm", "-q"}, was...)...)
	r.write("docs/x.md", strings.Join([]string{
		"[ok](x.md) [dead](no.md#a) [site](/a) [web](https://a.b) [out](../../up.md)",
		"`[code](no.md)` ``a ` [code](no.md)`` [after](gone.md)",
		"```", "[fenced](no.md)", "```", "[two", "lines](far.md)", "`not/a/stream-doc.md`", "[moved](streams/old/README.md)", "[gone](../cmd/old.go)",
	}, "\n"))
	r.write("docs/streams/a/notes.md", strings.Join([]string{
		"`docs/x.md` `docs/nope.md` `nope.md` `docs/soon.md` (planned) `docs/later.md` (future work) `docs/*.md`",
		"`changelog/eaten.md` `changelog/never.md` `streams/none.txt` `../b/README.md`",
		"`cmd/old.go` `cmd/never.go` [was](../../../cmd/old.go) [never](../../../cmd/never.go) [page](../b/old.md) `docs/streams/b/old.md`", "## Evidence", "`docs/then.md`", "## Next", "`docs/now.md`",
	}, "\n"))
	r.commit("two")
	r.write("docs/archive/old/notes.md", "[was](../../../cmd/old.go) [never](../../../cmd/never.go)")
	r.commit("three")
	notRight := func(r repo) (bad []string) {
		for _, d := range r.load(Options{Docs: true}).Docs {
			for _, k := range d.Links {
				if k.OK != fact.Pass {
					bad = append(bad, k.Target+" "+k.OK.String())
				}
			}
		}
		return bad
	}
	bad := notRight(r)
	want := []string{"../cmd/old.go fail", "cmd/never.go fail", "../../../cmd/never.go fail", "../../../cmd/never.go fail", "../b/old.md fail", "docs/streams/b/old.md fail", "docs/nope.md fail", "changelog/never.md fail", "docs/now.md fail", "no.md#a fail", "gone.md fail", "far.md fail"}
	slices.Sort(want)
	if slices.Sort(bad); !slices.Equal(bad, want) {
		t.Errorf("got  %q\nwant %q", bad, want)
	}
	// Without the whole history nobody knows whether a file was there.
	cut := r
	cut.dir = filepath.Join(t.TempDir(), "cut")
	r.git("clone", "-q", "--depth=1", "file://"+r.dir, cut.dir)
	bad = notRight(cut)
	for _, want := range []string{"../../../cmd/old.go unknown", "cmd/never.go unknown", "../cmd/old.go fail", "../b/old.md fail"} {
		if !slices.Contains(bad, want) {
			t.Errorf("a shallow clone: no %q in %q", want, bad)
		}
	}
}

func TestACommandHasNoLinks(t *testing.T) {
	d := Doc{Path: "docs/streams/a/brief-01.md"}
	d.scan(strings.Join([]string{"---",
		"brief: a/01",
		"consumers:", "- '`docs/caller.md`: fixed-here'",
		"checks:",
		`- run: grep -cF '](../../references/tick-contract.md)' "$f" && echo "[x](a.md)" ` + "`docs/in-a-command.md`",
		`- run: printf '\n[x](streams/no-such-record-home.md)\n' >> b.md`,
		"- text: |", "    ```",
		`- run: sed -E 's#.*[:/]([^/]+/[^/]+?)(\.git)?$#\1#'`,
		`- run: sed -E ''s#.*[:/]([^/]+)/([^/]+?)(\.git)?$#\1%2F\2#''`,
		"holds:", "  - why: 'see [the page](quoted.md) and `docs/quoted.md`'",
		"sources: ['[spec](spec.md)']",
		"---", "checks: [a](b.md)", "", "- [c](d.md)",
	}, "\n"))
	var got []string
	for _, k := range d.Links {
		got = append(got, fmt.Sprint(k.Line, " ", k.Target))
	}
	if want := []string{"4 docs/caller.md", "14 spec.md", "16 b.md", "18 d.md"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRegisters(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	r.write("docs/streams/findings/F-x.md", "---\nid: F-x\ndate: 2026-02-01\ntitle: later\naffects: [a]\nresolved: true\n---\n")
	r.write("docs/streams/findings/F-y.md", "---\nid: F-y\ndate: \"2026-01-01\"\ntitle: sooner\n---\n")
	r.write("docs/streams/findings/bad.md", "no frontmatter")
	r.write("docs/streams/INTAKE.md", "## I-one — 2026-01-02 — A thing\nDisposition: scoped\n### I-two — 2026-01-03 — Another\n")
	r.write("docs/roadmap/drives/d.yaml", "state: active\n")
	r.write("docs/roadmap/drives/e.yml", "state: active\n")
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nself: me\nrepos:\n  me: {repo: o/n}\n  hid: {unpublished: true}\n")
	r.write(".assay-versions", "# c\nx v1 abc # same-tag: exempt\ny v2\n")
	r.commit("Work\n\nBrief: me:a/01\nBrief: a/02, hid:a/03")
	tr := r.load(Options{})
	g := tr.Reg
	if len(g.Findings) != 2 || g.Findings[0].ID != "F-y" || g.Findings[0].Status != "open" || g.Findings[1].Status != "resolved" {
		t.Errorf("findings %+v", g.Findings)
	}
	if len(g.Intake) != 2 || g.Intake[0].Status != "scoped" || g.Intake[1].Status != "new" {
		t.Errorf("intake %+v", g.Intake)
	}
	if len(g.Drives) != 1 || g.Drives[0].ID != "d" || len(g.Pins) != 2 || !g.Pins[0].Exempt || g.Pins[1].Tag != "v2" {
		t.Errorf("drives %+v pins %+v", g.Drives, g.Pins)
	}
	if got, want := gapPaths(tr), []string{"docs/roadmap/drives/e.yml", "docs/streams/findings/bad.md"}; !slices.Equal(got, want) {
		t.Errorf("gaps %q", got)
	}
	if tr.Repo != "o/n" || tr.Reg.Aliases["hid"].Why == "" {
		t.Errorf("repo %q", tr.Repo)
	}
	if b := tr.Git.Commits[0].Briefs; !slices.Equal(b, []fact.ID{"a/01", "a/02"}) {
		t.Errorf("another repository's brief was taken for ours: %q", b)
	}
}

// A squash merge adds its co-authors below a blank line, so git sees no trailer above it.
func TestBriefNamedAboveTheLastParagraph(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	r.commit("Work (#4)\n\nBrief: a/01\n\nmore\n\nCo-authored-by: W <w@example.com>")
	r.write("docs/x", "1")
	r.commit("Talk\n\n```\nBrief: a/02\n```\n\nSee Brief: a/03 for more.\n\nBrief: a/04")
	g := r.load(Options{}).Git
	if g.Err != nil || len(g.Commits) != 2 || !slices.Equal(g.Commits[1].Briefs, []fact.ID{"a/01"}) || !slices.Equal(g.Commits[0].Briefs, []fact.ID{"a/04"}) {
		t.Errorf("%v %+v %+v", g.Err, g.Commits[0], g.Commits[1])
	}
	if !slices.Equal(g.Commits[0].Files, []string{"docs/x"}) {
		t.Errorf("files %q", g.Commits[0].Files)
	}
}

func TestSibling(t *testing.T) {
	open := []string{ReposKey + "=o/here:public,o/there:public,o/lost:public"}
	r := newRepo(t)
	r.dir = filepath.Join(r.dir, "here")
	r.write("x", "")
	r.git("init", "-q", "-b", "main")
	r.stream("a", "| 01 | x | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", "gates:\n- {on: \"there:s/02\", type: build-dep, reason: r}\n- {on: \"lost:s/02\", type: build-dep, reason: r}\n"))
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: c\nself: me\nrepos:\n  me: {repo: o/here}\n  there: {repo: o/there}\n  lost: {repo: o/lost}\n")
	r.commit("x")
	there := repo{t, filepath.Join(filepath.Dir(r.dir), "there")}
	there.stream("s", "| 02 | y | 1 | M | done | | |")
	al := r.load(Options{Env: open}).Reg.Aliases
	if b := al["there"].ByID["s/02"]; b == nil || b.State.Status != fact.Done {
		t.Errorf("sibling: %+v", al["there"])
	}
	if al["lost"].ByID != nil || !strings.Contains(al["lost"].Why, "no checkout") {
		t.Errorf("a missing checkout must say so: %+v", al["lost"])
	}
	for _, roster := range []string{"", "o/here:public,o/there", "o/here:public,o/there:private", "o/there:internal"} {
		if a := r.load(Options{Env: []string{ReposKey + "=" + roster}}).Reg.Aliases["there"]; a.ByID != nil || a.Why != notShown {
			t.Errorf("%q: readers here may not know of it: %+v", roster, a)
		}
	}
	for _, roster := range []string{"", "o/here:public,o/there:private"} {
		if a := r.load(Options{Here: true, Env: []string{ReposKey + "=" + roster}}).Reg.Aliases["there"]; a.ByID["s/02"] == nil {
			t.Errorf("%q: the answer stays here, and it is there: %+v", roster, a)
		}
	}
	if a := r.load(Options{Env: private}).Reg.Aliases["there"]; a.ByID != nil {
		t.Errorf("a roster that speaks of other repositories: %+v", a)
	}
	if a := r.load(Options{Env: []string{ReposKey + "=o/here:private,o/there:private"}}).Reg.Aliases["there"]; a.ByID["s/02"] == nil {
		t.Errorf("a private one may be shown to a private one: %+v", a)
	}
}

func TestNative(t *testing.T) {
	r := newRepo(t)
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	ev := func(brief, to string, basis fact.Basis) fact.Event {
		return fact.Event{V: 1, Kind: fact.KState, Brief: fact.ID(brief), At: at, Basis: basis, State: &fact.StateChange{To: fact.Status(to)}}
	}
	put := func(num string, e fact.Event, edit func(string) string) {
		b, _ := json.Marshal(e)
		r.write("docs/streams/a/records/"+num+"/"+e.FileName(), edit(string(b)))
	}
	same := func(s string) string { return s }
	r.stream("a", "| 01 | x | 1 | M | done | me | me |", "| broken |")
	for _, n := range []string{"01", "02", "03", "04", "05", "06"} {
		r.write("docs/streams/a/brief-"+n+".md", briefText("a/"+n, "checks:\n- {id: \"1\", class: ci, run: \"true\"}\n"))
	}
	imp, _ := json.Marshal(ev("a/01", "todo", fact.Imported))
	r.write("docs/streams/a/records/01/import.jsonl", string(imp)+"\n")
	at = at.Add(time.Hour)
	put("01", ev("a/01", "implemented", fact.Recorded), same)
	put("02", ev("a/02", "done", fact.Recorded), func(s string) string { return strings.Replace(s, "10:00", "10:01", 1) + " " })
	put("03", ev("a/03", "todo", fact.Recorded), func(s string) string { return strings.Replace(s, `"todo"`, `"done"`, 1) }) // edited later
	put("04", ev("a/01", "done", fact.Recorded), same)                                                                       // about another brief
	put("05", ev("a/05", "done", fact.Imported), same)                                                                       // an import posing as a recorded act
	put("06", ev("a/06", "done", fact.Recorded), func(s string) string { return strings.Replace(s, `"v":1`, `"v":1,"x":2`, 1) })
	put("99", ev("a/99", "done", fact.Recorded), same)
	r.commit("x")
	tr := r.load(Options{})
	got := map[string]fact.Status{}
	for b := range tr.Rows() {
		got[b.ID.Num()] = b.State.Status
	}
	for n, want := range map[string]fact.Status{"01": "implemented", "02": "done", "03": "todo", "04": "todo", "05": "todo", "06": "todo"} {
		if got[n] != want {
			t.Errorf("%s is %s, want %s", n, got[n], want)
		}
	}
	if n := len(gapPaths(tr)); n != 5 {
		t.Errorf("%d gaps: %+v", n, tr.Gaps)
	}
	if b := tr.ByID["a/01"]; b.Legacy != nil || len(b.Checks) != 1 || !tr.Streams[0].Native {
		t.Error("a converted stream must not read its rendered table")
	}
}

// Two changes of state at one time are read as they follow from each other. When they do not, the
// brief stays where it was and the board says so.
func TestStatesAtOneTime(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	put := func(num string, by int64, from, to fact.Status) string {
		e := fact.Event{V: 1, Kind: fact.KState, Brief: fact.ID("a/" + num), At: at, By: fact.Actor{UID: by}, Basis: fact.Recorded, State: &fact.StateChange{From: from, To: to}}
		b, _ := json.Marshal(e)
		r.write("docs/streams/a/records/"+num+"/"+e.FileName(), string(b))
		return e.FileName()
	}
	crossed := 0
	for i := range 40 {
		num := fmt.Sprintf("%02d", i+1)
		r.write("docs/streams/a/brief-"+num+".md", briefText("a/"+num, "checks: []\n"))
		if i%2 == 1 {
			put(num, int64(i), fact.Todo, fact.Implemented)
			put(num, int64(i), fact.Todo, fact.Blocked)
		} else if put(num, int64(i), fact.Todo, fact.Implemented) > put(num, int64(i), fact.Implemented, fact.Verified) {
			crossed++
		}
	}
	r.commit("x")
	tr := r.load(Options{})
	unread := gapPaths(tr)
	for i := range 40 {
		num, want := fmt.Sprintf("%02d", i+1), []fact.Status{fact.Verified, fact.Todo}[i%2]
		b := tr.ByID[fact.ID("a/"+num)]
		if b.State.Status != want || slices.Contains(unread, "docs/streams/a/records/"+num) != (i%2 == 1) {
			t.Errorf("%s is %s, want %s; gaps %q", num, b.State.Status, want, unread)
		}
	}
	if crossed == 0 {
		t.Error("the names are always in the right order, so this shows nothing")
	}
}

func TestConvertingIsNoWorkOnAStream(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | x | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
	at := func(day, msg string) time.Time {
		t.Setenv("GIT_COMMITTER_DATE", day+"T10:00:00Z")
		r.commit(msg)
		d, _ := time.Parse(time.RFC3339, day+"T10:00:00Z")
		return d
	}
	first := at("2026-01-01", "work")
	r.write("docs/streams/a/records/01/import.jsonl", "")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", "checks: []\n"))
	at("2026-02-01", "convert")
	if got := r.load(Options{}).Streams[0].LastTouch; !got.Equal(first) {
		t.Errorf("last work on %s, want %s", got, first)
	}
	r.write("docs/streams/a/note.md", "n\n")
	next := at("2026-03-01", "more work")
	if got := r.load(Options{}).Streams[0].LastTouch; !got.Equal(next) {
		t.Errorf("last work on %s, want %s", got, next)
	}
}

// The base of the change that converts the last table still says that a finished row was taken back.
func TestTakenBackBeforeConverting(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
	for _, status := range []string{"todo", "implemented", "in-progress"} {
		r.stream("a", "| 01 | x | 1 | M | "+status+" | | |")
		r.commit(status)
	}
	base := r.git("rev-parse", "HEAD")
	r.write("docs/streams/a/records/01/import.jsonl", "")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", "checks: []\n"))
	r.commit("convert")
	tr := r.load(Options{Base: strings.TrimSpace(base)})
	if !tr.Streams[0].Native || !slices.ContainsFunc(tr.Base.ByID["a/01"].Events, func(e fact.Event) bool {
		return e.Kind == fact.KState && e.Basis == fact.Inferred && e.State.From == fact.Implemented && e.State.To == fact.InProgress
	}) {
		t.Errorf("events on the base: %+v", tr.Base.ByID["a/01"].Events)
	}
}

// The merge button puts the title of the pull request below its own line.
// Nothing on the machine that reads may show other commits than those that were made.
func TestHistoryAsCommitted(t *testing.T) {
	r, decoy := newRepo(t), newRepo(t)
	r.stream("a", "| 01 | x | 0 | S | todo | | |")
	first := r.commit("one")
	r.stream("a", "| 01 | x | 0 | S | in-progress | | |")
	second := r.commit("two")
	decoy.stream("z", "| 01 | x | 0 | S | done | | |")
	decoy.commit("other")
	want := r.load(Options{Base: first})
	for _, c := range []struct {
		name string
		do   func()
	}{
		{"replace", func() { r.git("replace", first, second) }},
		{"graft", func() { r.write(".git/info/grafts", second+"\n") }},
		{"environment", func() { // last, as it holds for the git of this test too
			t.Setenv("GIT_DIR", filepath.Join(decoy.dir, ".git"))
			t.Setenv("GIT_OBJECT_DIRECTORY", filepath.Join(decoy.dir, ".git/objects"))
			t.Setenv("GIT_NAMESPACE", "z")
		}},
	} {
		c.do()
		got := r.load(Options{Base: first})
		if got.Base == nil || got.Base.ByID["a/01"].State.Status != fact.Todo || len(got.Git.Commits) != 2 || !slices.Equal(gapPaths(got), gapPaths(want)) {
			t.Errorf("%s: the base is %+v, gaps %v", c.name, got.Base, got.Gaps)
		}
	}
}

func TestTitleOfAMerge(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	for msg, want := range map[string]fact.ID{
		"a/01: the work (#3)": "a/01",
		"Merge pull request #4 from o/b\n\na/02: more of it\n\nlong text": "a/02",
		"Merge pull request #5 from o/b\n\nthe work\n\na/02: no title":    "",
		"the work\n\na/01: no title":                                      "",
		"fix a/01: the work":                                              "",
	} {
		r.write("f", msg)
		r.commit(msg)
		if got := r.load(Options{}).Git.Commits[0].Title; got != want {
			t.Errorf("%q: %q, want %q", msg, got, want)
		}
	}
}

func TestHistory(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	r.write("docs/streams/a/brief-01.md", "one\n++ two\n")
	first := r.commit("first")
	r.git("checkout", "-q", "-b", "work")
	r.write("docs/streams/a/brief-01.md", "one\n++ two\nthree\n")
	r.write("notes.md", "n\n")
	work := r.commit("add\n\nBrief: a/01")
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #12 from o/work", "work")
	r.git("mv", "docs/streams/a/brief-01.md", "docs/streams/a/brief-02.md")
	r.commit("rename")
	tr := r.load(Options{})
	d := tr.Git.Delivered["a/01"]
	if len(d) != 1 || d[0].PR != 12 || d[0].Author != (fact.Actor{Login: "w", UID: 7, Kind: "human"}) {
		t.Errorf("delivered by %+v", d)
	}
	for line, want := range map[string]string{"one": first, "++ two": first, "three": work, "never": ""} {
		c, err := tr.LineOwner("docs/streams/a/brief-02.md", line)
		if err != nil || c == nil && want != "" || c != nil && c.Hash != want {
			t.Errorf("%q is owned by %+v, want %.8s (%v)", line, c, want, err)
		}
	}
	if err := os.WriteFile(filepath.Join(r.dir, ".git/HEAD"), []byte("ref: refs/heads/none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if g := r.load(Options{}); g.Git.Err == nil || len(g.Gaps) == 0 {
		t.Error("history that cannot be read must say so")
	}
}

func TestBlobID(t *testing.T) { // as git hash-object names it
	if got := blobID([]byte("hello\n")); got != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Errorf("got %s", got)
	}
}

func TestConfig(t *testing.T) {
	good := map[string]string{"ASSAY_STRONG_MODELS": "Best-1, best-*", "ASSAY_TRUSTED_LOGINS": "ann:5", "ASSAY_HUMAN_LOGIN_MAP": "Ann:ann",
		"ASSAY_TRUSTED_BOT_SLUGS": "desk=x-app:9", "ASSAY_ALLOWED_REPOS": "o/n:ci:public,o/*"}
	c, bad := parseConfig(good)
	if bad != nil || c.Humans["ann"] != (fact.Actor{Login: "ann", UID: 5, Kind: "human"}) || c.Bots["desk"].Login != "x-app[bot]" || c.Repos["o/n"] != "public" ||
		!c.Strong.Has("best-1") || c.Strong.Has("best-2") || len(c.Notes) != 1 {
		t.Errorf("%v %+v", bad, c)
	}
	for k, v := range map[string]string{
		"ASSAY_TRUSTED_LOGINS":     "x-app[bot]:9",
		"ASSAY_HUMAN_LOGIN_MAP":    "ann:x-app[bot]",
		"ASSAY_BLESS_LOGIN":        "ann",
		"ASSAY_AUTHORIZED_AUTHORS": "ann",
		"ASSAY_ALLOWED_REPOS":      "o/n:open",
		"ASSAY_TYPO":               "1",
		"ASSAY_STREAM_CAP":         "0",
		"ASSAY_SCAN_REPOS":         "o/n, o/n/x",
	} {
		env := []string{"ASSAY_HUMAN_LOGIN_MAP=ann:ann", k + "=" + v}
		if c, bad := readConfig(env); bad == nil || c.Humans != nil {
			t.Errorf("%s=%s was taken", k, v)
		}
	}
	// An app of a forge that nobody can ask is named, and its number is not read as one of ours.
	good["ASSAY_TRUSTED_BOT_SLUGS"] = "desk=x-app:9,verifier=bitbucket:y-app:12"
	c, bad = parseConfig(good)
	if _, there := c.Bots["verifier"]; bad != nil || there || len(c.Trusted) != 3 || c.Bots["desk"].UID != 9 || len(c.Notes) != 2 ||
		!strings.Contains(c.Notes[0], `"bitbucket"`) {
		t.Errorf("%v %+v", bad, c)
	}
	// Who has no number counts for nothing, and that is said.
	c, bad = parseConfig(map[string]string{"ASSAY_TRUSTED_BOT_SLUGS": "verifier=x-app,desk=y-app:9", "ASSAY_TRUSTED_LOGINS": "ann:5,bob", "ASSAY_HUMAN_LOGIN_MAP": "ann:ann,bob:bob"})
	if bad != nil || len(c.Notes) != 2 || !strings.Contains(c.Notes[0], `"verifier" has no account id`) || !strings.Contains(c.Notes[1], `"bob" has no account id`) {
		t.Errorf("%v %q", bad, c.Notes)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("ASSAY_TRUSTED_LOGINS", "eve:6")
	p := filepath.Join(home, rosterFile)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("ASSAY_TRUSTED_LOGINS=ann:5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _ := readConfig(nil); len(c.Trusted) != 1 || c.Trusted[0].Login != "ann" {
		t.Errorf("the environment must not add to the file: %+v", c.Trusted)
	}
	if err := os.Chmod(p, 0o666); err != nil {
		t.Fatal(err)
	}
	if c, bad := readConfig(nil); bad == nil || c.Trusted != nil {
		t.Error("a roster anyone can write was trusted")
	}
}

// The map of people gives no ids; another key that knows the login does, and never two of them.
func TestAPersonsID(t *testing.T) {
	const people, trusted, bless, authors = "ASSAY_HUMAN_LOGIN_MAP", "ASSAY_TRUSTED_LOGINS", "ASSAY_BLESS_LOGIN", "ASSAY_AUTHORIZED_AUTHORS"
	for _, c := range []struct {
		vals map[string]string
		uid  int64 // of ann; -1 = the roster is refused
	}{
		{map[string]string{people: "ann:quill", trusted: "quill:5", bless: "quill:5"}, 5},
		{map[string]string{people: "ann:quill", trusted: "quill:5"}, 5},
		{map[string]string{people: "ann:quill", bless: "quill:5"}, 5},
		{map[string]string{people: "ann:Quill", trusted: "quill", bless: "QUILL:5"}, 5},
		{map[string]string{people: "ann:quill", trusted: "quill"}, 0},
		{map[string]string{people: "ann:quill", trusted: "quill2:5,quil:6,ann:7", bless: "other:8"}, 0},
		{map[string]string{people: "ann:quill", authors: "quill:5"}, 0},
		{map[string]string{people: "ann:quill", trusted: "quill:6", bless: "quill:5"}, -1},
		{map[string]string{people: "ann:quill", trusted: "quill:5,Quill:6"}, -1},
		{map[string]string{people: "ann:quill", bless: "quill:5", authors: "quill:6"}, -1},
	} {
		got, bad := parseConfig(c.vals)
		if (bad != nil) != (c.uid < 0) || c.uid >= 0 && (len(got.Humans) != 1 || got.Humans["ann"] != fact.Actor{Login: "quill", UID: c.uid, Kind: "human"}) {
			t.Errorf("%v: %+v %v", c.vals, got.Humans, bad)
		}
	}
	if c, bad := parseConfig(map[string]string{trusted: "quill:5", bless: "quill:5"}); bad != nil || len(c.Humans) != 0 {
		t.Errorf("trusted, and mapped to nobody: %+v %v", c.Humans, bad)
	}
	if c, bad := parseConfig(map[string]string{"ASSAY_FORMER_HUMAN_LOGIN_MAP": "ann:quill", authors: "quill:5"}); bad != nil || c.Former["ann"].UID != 5 || len(c.Humans) != 0 {
		t.Errorf("somebody who left: %+v %v", c, bad)
	}
}

func TestHeldDeliveries(t *testing.T) {
	const env = "ASSAY_TRUSTED_BOT_SLUGS=board-writer=github:writer:71,worker=github:worker:72"
	job := func(num, merge string) string {
		return "chore(board): reconcile 2026-01-02\n\nreconcile --apply: held 1 row(s) — not written\n" +
			"  c:self:a:" + num + "   todo -> implemented   [PR #7 (merged " + merge[:9] + ")]\n      would add: a rule\n"
	}
	names := func(id string) string {
		return "chore(board): reconcile 2026-01-03\n\nreconcile --apply: wrote 0 row(s)\nreconcile --apply: held 1 brief(s): " + id
	}
	as := func(r repo, uid, msg string) {
		r.git("-c", "user.name=writer[bot]", "-c", "user.email="+uid+"+writer[bot]@users.noreply."+"github.com", "commit", "-q", "--allow-empty", "-m", msg)
	}
	merged := func(r repo, branch, from string, act func()) {
		r.git("checkout", "-q", "-b", branch)
		act()
		r.git("checkout", "-q", "main")
		r.git("merge", "-q", "--no-ff", branch, "-m", "Merge pull request #8 from "+from)
	}
	for name, c := range map[string]struct {
		act  func(r repo, work string)
		env  string
		want string
	}{
		"on main":            {func(r repo, w string) { as(r, "71", job("01", w)) }, env, "a/01"},
		"through its branch": {func(r repo, w string) { merged(r, "j", "o/board/reconcile", func() { as(r, "71", job("01", w)) }) }, env, "a/01"},
		"the newest only":    {func(r repo, w string) { as(r, "71", job("01", w)); as(r, "71", job("02", w)) }, env, "a/02"},
		"named, listed before": {func(r repo, w string) {
			merged(r, "j", "o/board/reconcile", func() { as(r, "71", job("01", w)) })
			as(r, "71", names("a/01"))
		}, env, "a/01"},
		"named, listed by another": {func(r repo, w string) { r.commit(job("01", w)); as(r, "71", names("a/01")) }, env, "unread"},
		"another author":           {func(r repo, w string) { r.commit(job("01", w)) }, env, ""},
		"the name without id":      {func(r repo, w string) { as(r, "99", job("01", w)) }, env, ""},
		"another trusted app":      {func(r repo, w string) { as(r, "72", job("01", w)) }, env, ""},
		"no roster":                {func(r repo, w string) { as(r, "71", job("01", w)) }, "", ""},
		"forged on a branch":       {func(r repo, w string) { merged(r, "j", "o/feature", func() { as(r, "71", job("01", w)) }) }, env, ""},
		"forged from a fork":       {func(r repo, w string) { merged(r, "j", "x/board/reconcile", func() { as(r, "71", job("01", w)) }) }, env, ""},
		"below the branch tip": {func(r repo, w string) {
			merged(r, "j", "o/board/reconcile", func() { as(r, "71", job("01", w)); r.commit("x") })
		}, env, ""},
		"forgery over a list": {func(r repo, w string) { as(r, "71", job("01", w)); r.commit(job("02", w)) }, env, "a/01"},
	} {
		r := newRepo(t)
		r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |", "| 02 | [T a/02](brief-02.md) | 1 | M | todo | | |")
		r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
		r.write("docs/streams/a/brief-02.md", briefText("a/02", ""))
		r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\nself: self\ncell: c\nrepos:\n  self: {repo: o/n}\n")
		work := r.commit("work")
		c.act(r, work)
		o := Options{Repo: "o/n", Env: []string{}}
		if c.env != "" {
			o.Env = []string{c.env}
		}
		got, tr := "", r.load(o)
		if slices.ContainsFunc(tr.Gaps, func(g Gap) bool { return strings.HasPrefix(g.Why, "held-unreadable: ") }) {
			got = "unread"
		}
		for _, id := range []fact.ID{"a/01", "a/02"} {
			b := tr.ByID[id]
			for _, e := range b.Events {
				if e.Kind == fact.KDelivery {
					got += string(id)
					if e.Basis != fact.Inferred || e.Delivery.Merge != work || e.Delivery.PR != 7 || b.State.Delivery != nil || b.State.Status != fact.Todo {
						t.Errorf("%s: %+v %+v", name, e, b.State)
					}
				}
			}
		}
		if got != c.want {
			t.Errorf("%s: held %q, want %q", name, got, c.want)
		}
	}
}

// A change must not be able to add, move or remove one of these by what it commits.
func TestHeldIsReadFromTheBase(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
	base := r.commit("work")
	r.git("-c", "user.email=71+writer[bot]@users.noreply."+"github.com", "commit", "-q", "--allow-empty", "-m",
		"chore(board): reconcile 2026-01-02\n\nreconcile --apply: held 1 row(s)\n  a/01   todo -> implemented   [PR #7 (merged "+base[:9]+")]")
	tr := r.load(Options{Repo: "o/n", Base: base, Env: []string{"ASSAY_TRUSTED_BOT_SLUGS=board-writer=github:writer:71"}})
	for _, side := range []*Tree{tr, tr.Base} {
		if b := side.ByID["a/01"]; slices.ContainsFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KDelivery }) {
			t.Error("the change's own commit held a brief")
		}
	}
}

func TestNotesBesideAConvertedBrief(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	r.write("docs/streams/a/records/01/import.jsonl", "")
	r.write("docs/streams/a/brief-01-x.md", briefText("a/01", ""))
	r.write("docs/streams/a/brief-01-notes.md", "# shares the number\n")
	r.write("docs/streams/a/brief-02-x.md", "# lost its frontmatter\n")
	r.commit("x")
	if got := strings.Join(gapPaths(r.load(Options{})), " "); got != "docs/streams/a/brief-02-x.md" {
		t.Errorf("gaps in %q", got)
	}
}

// The history of a brief decides which question an old answer belongs to, also after its stream moved.
func TestARewordedCheckIsNotAnswered(t *testing.T) {
	brief := func(expect string) string {
		return briefText("a/01", "") + "\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `make a` | " + expect + " |\n\n## Evidence\n### x\n" +
			"| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `make a` | pass exit=0 | sha256:0123456789ab | 2026-01-02 | v[bot] @ 0123456 |\n"
	}
	r := newRepo(t)
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | implemented | | |")
	r.write("docs/streams/a/brief-01.md", brief("exit 0"))
	base := r.commit("ran")
	if got := r.load(Options{}).ByID["a/01"].State.Result["1"].Result; got != fact.Pass {
		t.Fatalf("before the change: %s", got)
	}
	r.write("docs/streams/a/brief-01.md", brief("exit 0, no output"))
	for _, how := range []string{"in the working tree", "in a commit"} {
		tr := r.load(Options{Base: base})
		if got := tr.ByID["a/01"].State.Result["1"].Result; got != fact.Unknown {
			t.Errorf("%s: %s", how, got)
		}
		if got := tr.Base.ByID["a/01"].State.Result["1"].Result; got != fact.Pass {
			t.Errorf("%s, on the base: %s", how, got)
		}
		r.commit("reworded")
	}
	r.write("docs/archive/keep.md", "")
	r.write("docs/streams/keep.md", "")
	r.git("mv", "docs/streams/a", "docs/archive/a")
	moved := r.commit("moved")
	if b := r.load(Options{}).ByID["a/01"]; b == nil || b.State.Result["1"].Result != fact.Unknown {
		t.Errorf("after the move: %+v", b)
	}
	r.write("docs/archive/a/brief-01.md", brief("exit 0, no output")+"\nMore words.\n")
	tr := r.load(Options{Base: moved})
	if tr.Base == nil {
		t.Fatalf("no base: %v", tr.Gaps)
	}
	if b := tr.Base.ByID["a/01"]; b.State.Result["1"].Result != fact.Unknown {
		t.Errorf("on a base that had it reworded: %+v", b.State.Result)
	}
}

// An answer belongs to the question as it stood when it was written down, also where only a merge asked it so.
func TestAnAnswerToWhatAMergeAsked(t *testing.T) {
	brief := func(expect string, ran bool) string {
		out := briefText("a/01", "") + "\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `make a` | " + expect + " |\n\n## Evidence\n"
		if ran {
			out += "### x\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `make a` | pass exit=0 | sha256:0123456789ab | 2026-01-02 | v[bot] @ 0123456 |\n"
		}
		return out
	}
	const page = "docs/streams/a/brief-01.md"
	for name, c := range map[string]struct {
		merge string // the page as the merge leaves it; "" for as it was
		want  fact.Result
	}{
		"it changed the question": {brief("exit 0, no output", true), fact.Unknown},
		"it asked the same":       {brief("exit 0", true), fact.Pass},
		"it left the page":        {"", fact.Pass},
	} {
		r := newRepo(t)
		r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | implemented | | |")
		r.write(page, brief("exit 0", false))
		r.commit("start")
		r.git("checkout", "-q", "-b", "side")
		r.write("x", "x")
		r.commit("branch")
		r.press(8, func() {
			if c.merge != "" {
				r.write(page, c.merge)
			}
		})
		r.write(page, brief("exit 0", true))
		base := r.commit("as it was")
		r.write("y", "y")
		r.commit("open")
		tr := r.load(Options{Base: base})
		for where, tr := range map[string]*Tree{"now": tr, "on the base": tr.Base} {
			if got := tr.ByID["a/01"].State.Result["1"].Result; got != c.want {
				t.Errorf("%s, %s: %s, want %s", name, where, got, c.want)
			}
		}
	}
}

// Where the older versions cannot be asked for, the brief says so.
func TestOlderVersionsThatCannotBeRead(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | implemented | | |")
	r.write("docs/streams/a/brief-01-a\u0085b.md", briefText("a/01", "")+"\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `make a` | exit 0 |\n\n## Evidence\n### x\n"+
		"| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `make a` | pass exit=0 | sha256:0123456789ab | 2026-01-02 | v[bot] @ 0123456 |\n")
	r.commit("ran")
	if tr := r.load(Options{}); !slices.ContainsFunc(tr.Gaps, func(g Gap) bool { return strings.HasPrefix(g.Why, "older versions: ") && !g.Blocks }) {
		t.Errorf("gaps %+v", tr.Gaps)
	}
}

// Which landed changes hold a finished brief's work, and how sure that is.
// The job's report of a move proves a delivery only when git shows the work and the move.
func TestReportedDelivery(t *testing.T) {
	board := func(r repo, status string) {
		r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | "+status+" | | |")
	}
	work := func(r repo) string { r.write("src/1.go", "package src\n"); return r.commit("tidy up") }
	for name, c := range map[string]struct {
		act  func(r repo) (reported string)
		want string
	}{
		"it moved the row": {func(r repo) string { w := work(r); board(r, "implemented"); return w }, "imported"},
		"set back afterwards": {func(r repo) string {
			w := work(r)
			board(r, "implemented")
			r.commit("a/01 is done")
			board(r, "todo")
			r.commit("a/01 is not done")
			return w
		}, ""},
		"set back and done again without work": {func(r repo) string {
			w := work(r)
			board(r, "implemented")
			r.commit("a/01 is done")
			board(r, "in-progress")
			r.commit("a/01 is not done")
			board(r, "implemented")
			return w
		}, "imported"},
		"it names another brief": {func(r repo) string {
			r.write("src/1.go", "package src\n")
			w := r.commit("tidy up\n\nBrief: a/02")
			board(r, "implemented")
			return w
		}, "inferred"},
		"moved long before": {func(r repo) string {
			board(r, "implemented")
			r.commit("a/01 is done, by hand")
			return work(r)
		}, "inferred"},
		"never moved": {func(r repo) string {
			r.write("docs/streams/a/README.md", "# a\n")
			r.commit("no table for now")
			w := work(r)
			board(r, "implemented")
			return w
		}, "inferred"},
		"no work in it": {func(r repo) string {
			r.write("docs/streams/a/brief-01.md", briefText("a/01", "")+"\nMore.\n")
			w := r.commit("more words")
			board(r, "implemented")
			return w
		}, ""},
		"a merge that is not here": {func(r repo) string { work(r); board(r, "implemented"); return strings.Repeat("ab", 20) }, ""},
	} {
		for _, form := range []string{"  c:self:a:01   todo -> implemented   docs/streams/a/README.md   [PR #7 (merged %.9s)]",
			"  a/02 implemented -> done   [signed off on #5]\n  a/01 todo -> implemented   [#7 @ %s]"} {
			r := newRepo(t)
			board(r, "todo")
			r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
			r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\nself: self\ncell: c\nrepos:\n  self: {repo: o/n}\n")
			r.commit("the plan")
			merge := strings.TrimSpace(c.act(r))
			r.git("add", "-A")
			r.git("-c", "user.name=writer[bot]", "-c", "user.email=71+writer[bot]@users.noreply."+"github.com", "commit", "-q", "--allow-empty", "-m",
				"chore(board): reconcile 2026-01-02\n\nreconcile --apply: wrote 2 row(s)\n"+fmt.Sprintf(form, merge)+"\n")
			got := ""
			for _, e := range r.load(Options{Repo: "o/n", Env: []string{"ASSAY_TRUSTED_BOT_SLUGS=board-writer=github:writer:71"}}).ByID["a/01"].Events {
				if e.Kind == fact.KDelivery && strings.HasPrefix(e.Delivery.Merge, merge[:9]) {
					got = string(e.Basis)
				}
			}
			if got != c.want {
				t.Errorf("%s, %s: %q, want %q", name, form, got, c.want)
			}
		}
	}
}

func TestDelivered(t *testing.T) {
	r := newRepo(t)
	board := func(rows ...string) {
		for i, s := range rows {
			rows[i] = fmt.Sprintf("| %02d | [T a/%02d](brief-%02d.md) | 1 | M | %s | | |", i+1, i+1, i+1, s)
		}
		r.stream("a", rows...)
	}
	todo := []string{"todo", "todo", "todo", "todo", "todo", "todo", "todo", "implemented", "todo", "todo", "todo", "todo"}
	for i := range todo {
		r.write(fmt.Sprintf("docs/streams/a/brief-%02d.md", i+1), briefText(fmt.Sprintf("a/%02d", i+1), fmt.Sprintf("files:\n  - src/%d.go\n", i+1)))
	}
	board(slices.Clone(todo)...)
	r.commit("the plan")
	src := func(n int) { r.write(fmt.Sprintf("src/%d.go", n), "package src\n") }
	flip := func(n int) { todo[n-1] = "implemented"; board(slices.Clone(todo)...) }

	src(1)
	flip(1)
	one := r.commit("build one")
	src(2)
	two := r.commit("build two\n\nBrief: a/02")
	r.write("docs/streams/a/brief-02.md", briefText("a/02", "files:\n  - src/2.go\n")+"\nMore.\n")
	flip(2)
	r.commit("a/02: evidence\n\nBrief: a/02")
	src(3)
	three := r.commit("Merge pull request #7 from o/feat/n--a--03")
	flip(3)
	r.commit("board")
	src(4)
	four := r.commit("work (#9)")
	flip(4)
	r.commit("a/04 is implemented, by #9")
	src(50)
	flip(5)
	five := r.commit("tidy up")
	flip(6)
	r.commit("a/06 landed in o/other#12")
	src(60)
	r.commit("a/07: a first look")
	// One change moves two briefs, and says of each what delivered it; or only the merges say it.
	src(90)
	nine := r.commit("nine (#21)")
	src(100)
	ten := r.commit("ten (#22)")
	flip(9)
	flip(10)
	r.commit("the board\n\n- a/09 by #21\n- a/10 by #22")
	src(110)
	eleven := r.commit("eleven (#23)\n\nBrief: a/11")
	src(120)
	twelve := r.commit("twelve (#24)")
	flip(11)
	flip(12)
	r.commit("the board, after #23 and #24")

	got := map[string][]string{}
	tr := r.load(Options{})
	for id, b := range tr.ByID {
		for _, e := range b.Events {
			if d := e.Delivery; d != nil {
				got[string(id)] = append(got[string(id)], fmt.Sprint(e.Basis, " ", d.Repo, " ", d.PR, " ", d.Merge, " ", e.Commit == d.Merge))
			}
		}
	}
	for id, want := range map[string][]string{
		"a/01": {"imported  0 " + one + " true"},
		"a/02": {"imported  0 " + two + " true"},
		"a/03": {"imported  7 " + three + " true"},
		"a/04": {"imported  9 " + four + " true"},
		"a/05": {"inferred  0 " + five + " true"}, // it holds none of the brief's files
		"a/06": {"inferred o/other 12  true"},
		"a/07": nil, // still to do
		"a/08": nil, // it was finished when it came
		"a/09": {"inferred  21 " + nine + " true"},
		"a/10": {"inferred  22 " + ten + " true"},
		"a/11": {"imported  23 " + eleven + " true"},
		"a/12": {"inferred  24 " + twelve + " true"},
	} {
		if !slices.Equal(got[id], want) {
			t.Errorf("%s: %q, want %q", id, got[id], want)
		}
	}

	// A change cannot bring its own delivery along.
	base := r.git("rev-parse", "HEAD")
	src(7)
	flip(7)
	r.commit("a/07: build it\n\nBrief: a/07")
	tr = r.load(Options{Base: base})
	if b := tr.ByID["a/07"]; b.State.Status != fact.Implemented || slices.ContainsFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KDelivery && e.Basis != fact.Inferred }) {
		t.Errorf("a/07 has %+v", b.Events)
	}
	if b := tr.Base.ByID["a/01"]; b.State.Delivery == nil {
		t.Error("the base does not know what delivered a/01")
	}
}

// A record is the word of whoever landed exactly this content under exactly this name, whatever
// others do to a file that is called the same.
func TestWhoWroteARecord(t *testing.T) {
	const first, other = "docs/streams/a/records/1/20260101T000000Z-run-0123abcd.json", "docs/streams/b/records/1/20260101T000000Z-run-0123abcd.json"
	const writer, second, nobody = 7, 8, 0
	at := func(p, content string) *fact.Event {
		return &fact.Event{Src: p, Blob: blobID([]byte(content))}
	}
	for name, c := range map[string]struct {
		later         func(r repo) // the change of the second person
		path, content string
		who           int64
	}{
		"as it landed": {func(repo) {}, first, "{}", writer},
		"moved with its stream": {func(r repo) {
			r.write("docs/streams/b/x", "")
			r.git("mv", "docs/streams/a/records", "docs/streams/b/records")
		}, other, "{}", writer},
		"moved and edited": {func(r repo) {
			r.write("docs/streams/b/x", "")
			r.git("mv", "docs/streams/a/records", "docs/streams/b/records")
			r.write(other, "{ }")
		}, other, "{ }", second},
		"copied":                    {func(r repo) { r.write(other, "{}") }, other, "{}", second},
		"the same name elsewhere":   {func(r repo) { r.write(other, "{ }") }, other, "{ }", second},
		"edited":                    {func(r repo) { r.write(first, "{ }") }, first, "{ }", second},
		"as it was before an edit":  {func(r repo) { r.write(first, "{ }") }, first, "{}", writer},
		"another content":           {func(repo) {}, first, "{ }", nobody},
		"taken away":                {func(r repo) { r.git("rm", "-q", first) }, first, "{ }", nobody},
		"taken away and back again": {func(r repo) { r.git("rm", "-q", first); r.commit("away"); r.write(first, "{}") }, first, "{}", writer},
		"written by two at once": {func(r repo) {
			r.write(other, "[]")
			r.commit("one")
			r.git("rm", "-q", other)
			r.commit("away")
			r.write(other, "[]")
		}, other, "[]", nobody},
	} {
		for _, date := range []string{"2026-03-01T00:00:00Z", "2001-01-01T00:00:00Z"} { // a date anyone can choose
			r := newRepo(t)
			r.write("docs/streams/README.md", "x")
			r.commit("start")
			r.git("checkout", "-q", "-b", "work")
			r.write(first, "{}")
			r.commit("work")
			r.git("checkout", "-q", "main")
			r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #12 from o/work", "work")
			r.git("checkout", "-q", "-b", "later")
			c.later(r)
			r.git("add", "-A")
			t.Setenv("GIT_COMMITTER_DATE", date)
			r.git("commit", "-q", "--allow-empty", "--author=m <8+m@users.noreply."+"github.com>", "--date="+date, "-m", "later")
			r.git("checkout", "-q", "main")
			r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #13 from o/later", "later")
			if err := os.Unsetenv("GIT_COMMITTER_DATE"); err != nil {
				t.Fatal(err)
			}
			g, e := r.load(Options{}).Git, at(c.path, c.content)
			var who int64
			pr := map[int64]int{writer: 12, second: 13}[c.who]
			got := g.Recorder(e)
			if got != nil {
				who = got.Author.UID
			}
			if in := g.Carrier(e); who != c.who || pr != 0 && (in == nil || in.PR != pr) {
				t.Errorf("%s, dated %s: it is the word of %d, landed with %+v; want %d", name, date, who, in, c.who)
			}
			g.Shallow = true
			if c := g.Recorder(e); c != nil {
				t.Errorf("%s: a cut-off history names %+v", name, c)
			}
		}
	}
}

// The conversion is the first landing with converted records, and only if it left nothing behind.
func TestTheConversionIsOneLanding(t *testing.T) {
	const a, b, c = "docs/streams/s/records/01/import.jsonl", "docs/streams/s/records/2/import.jsonl", "docs/streams/z/records/03/import.jsonl"
	for name, x := range map[string]struct {
		landings [][]string // the files of each change
		want     int        // 0 = none
	}{
		"nothing is converted":   {[][]string{{"a.go"}, {"docs/streams/s/records/01/x.json"}}, 0},
		"all at once":            {[][]string{{a, b, c}}, 1},
		"and work after it":      {[][]string{{a, b, c}, {"a.go"}}, 1},
		"one of them first":      {[][]string{{a}, {b, c}}, 0},
		"the same file again":    {[][]string{{a, b, c}, {a}}, 1},
		"a brief written later":  {[][]string{{a, b, c}, {"docs/streams/s/brief-09-x.md"}, {"docs/streams/s/records/09/import.jsonl"}}, 1},
		"the stream is put away": {[][]string{{a, b, c}, {"docs/streams/archive/s/records/01/import.jsonl", "docs/streams/archive/s/brief-01-x.md"}}, 1},
		"elsewhere":              {[][]string{{"testdata/s/records/01/import.jsonl"}}, 0},
	} {
		r := newRepo(t)
		for _, f := range []string{"docs/streams/s/brief-01-x.md", "docs/streams/s/brief-02-x.md", "docs/streams/z/brief-3-x.md"} {
			r.write(f, "x")
		}
		r.commit("start")
		for i, files := range x.landings {
			r.git("checkout", "-q", "-b", "work")
			for _, f := range files {
				r.write(f, strconv.Itoa(i))
			}
			r.commit("work")
			r.git("checkout", "-q", "main")
			r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #"+strconv.Itoa(i+1)+" from o/work", "work")
			r.git("branch", "-q", "-D", "work")
		}
		g := r.load(Options{}).Git
		got := 0
		if g.Converted != nil {
			got = g.Converted.PR
		}
		if got != x.want {
			t.Errorf("%s: the conversion is #%d, want #%d", name, got, x.want)
		}
	}
}

// TestRosterVectors: the desk tools read the same roster with code of their own. Both answer to this
// list of what must be refused and which app a role is.
func TestRosterVectors(t *testing.T) {
	raw, err := os.ReadFile("../testdata/roster_coupling.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Roster    map[string]string
		RoleCases []struct {
			Role, Login string
			Bound       bool
		}
		RejectedRosters []struct {
			Why    string
			Roster map[string]string
		}
		KnownRosterKeys []string
	}
	if err := json.Unmarshal(raw, &v); err != nil || len(v.RejectedRosters) < 10 || len(v.RoleCases) < 4 {
		t.Fatalf("%d rosters, %d roles: %v", len(v.RejectedRosters), len(v.RoleCases), err)
	}
	for _, r := range v.RejectedRosters {
		if _, bad := parseConfig(r.Roster); bad == nil {
			t.Errorf("taken: %s", r.Why)
		}
	}
	if keys := trust.KnownRosterKeys(); !slices.Equal(slices.Sorted(slices.Values(keys)), slices.Sorted(slices.Values(v.KnownRosterKeys))) {
		t.Errorf("the keys of a roster are %q, the shared list has %q", keys, v.KnownRosterKeys)
	}
	c, bad := parseConfig(v.Roster)
	if bad != nil {
		t.Fatal(bad)
	}
	for _, r := range v.RoleCases {
		if got := c.Bots[r.Role].Login; got != r.Login {
			t.Errorf("%s is %q, want %q", r.Role, got, r.Login)
		}
	}
}

func TestAChangeNamesWorkElsewhere(t *testing.T) {
	r := newRepo(t)
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", ""))
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\nself: self\ncell: c\nrepos:\n  self: {repo: o/n}\n  far: {repo: o/far}\n")
	base := r.commit("the plan, see far#1")
	r.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | implemented | | |")
	r.commit("a/01 is done\n\nfar#12 did it, so did o/else#3 and o/far#12, not #4 or self#5 or nowhere#6")
	want := []Cite{{"o/far", 12}, {"o/else", 3}}
	if got := r.load(Options{Repo: "o/n", Base: base}).Cites; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// An open brief takes no delivery from what the change itself writes, or from a report or a move
// that main does not show any more; only from a merge that says whose work it is.
func TestOpenBriefTakesOnlyWhatTheMergeSays(t *testing.T) {
	row := func(status string) string { return "| 01 | [T a/01](brief-01.md) | 1 | M | " + status + " | | |" }
	files := "\n## Context\nfiles:\n- `src/1.go`\n"
	for name, c := range map[string]struct {
		subject string
		change  func(r repo)
		want    string
	}{
		"trailer":                {"tidy up (#5)\n\nBrief: a/01", nil, "imported"},
		"branch":                 {"Merge pull request #5 from o/feat/n--a--01", nil, "imported"},
		"title on its own files": {"a/01: tidy up (#5)", nil, "imported"},
		"only its files":         {"tidy up (#5)", nil, ""},
		"the change names it": {"tidy up (#5)", func(r repo) {
			r.write("docs/streams/a/brief-01.md", briefText("a/01", "delivery: [{in: self#5, covers: full}]\n")+files)
		}, "inferred"},
		"the change gives it a file": {"a/01: tidy up (#5)", func(r repo) { r.write("docs/streams/a/brief-01.md", briefText("a/01", "")+files+"- `src/2.go`\n") }, "inferred"},
	} {
		r := newRepo(t)
		r.stream("a", row("todo"))
		own := files
		if name == "the change gives it a file" {
			own = ""
		}
		r.write("docs/streams/a/brief-01.md", briefText("a/01", "")+own)
		r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\nself: self\ncell: c\nrepos:\n  self: {repo: o/n}\n")
		r.commit("the plan")
		r.write("src/1.go", "package src\n")
		r.write("src/2.go", "package src\n")
		base := r.commit(c.subject)
		r.stream("a", row("implemented"))
		if c.change != nil {
			c.change(r)
		}
		r.commit("a/01 is done, see #5")
		got := ""
		for _, e := range r.load(Options{Repo: "o/n", Base: base}).ByID["a/01"].Events {
			if e.Kind == fact.KDelivery {
				got += string(e.Basis)
			}
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// On GitLab the address of a service account carries no number, and the roster says whose it is.
func TestRoleAddresses(t *testing.T) {
	const slugs = "ASSAY_TRUSTED_BOT_SLUGS=worker=gitlab:w-svc:11,verifier=gitlab:v-svc:22,desk=gitlab:v-svc:22,reviewer=r-app:33,nobody=gitlab:n-svc"
	const always = 1 // the note about the account without a number
	r := newRepo(t)
	r.write("docs/streams/README.md", "# Streams\n")
	r.commit("x")
	r.git("-c", "user.name=V", "-c", "user.email=Svc_1@noreply.example", "commit", "-q", "--allow-empty", "-m", "by a service")
	for name, c := range map[string]struct {
		list  string
		uid   int64
		notes int
	}{
		"bound":                       {"verifier=svc_1@noreply.example, worker=svc_2@noreply.example", 22, 0},
		"two roles of one account":    {"verifier=svc_1@noreply.example,desk=svc_1@noreply.example", 22, 0},
		"two accounts, one address":   {"verifier=svc_1@noreply.example,worker=svc_1@noreply.example,verifier=svc_1@noreply.example", 0, 2},
		"a role that nobody has":      {"tester=svc_1@noreply.example", 0, 1},
		"an account without a number": {"nobody=svc_1@noreply.example", 0, 1},
		"an app of the other forge":   {"reviewer=svc_1@noreply.example", 0, 1},
		"no address":                  {"verifier=svc_1", 0, 1},
		"another one":                 {"verifier=svc_2@noreply.example", 0, 0},
	} {
		tr := r.load(Options{Repo: "o/n", Env: []string{slugs, roleEmailsKey + "=" + c.list}})
		if got := tr.Git.Commits[0].Author.UID; got != c.uid || tr.Config.Bad || len(tr.Config.Notes) != c.notes+always || tr.Git.Commits[1].Author.UID != 7 {
			t.Errorf("%s: %d, notes %q, bad %v", name, got, tr.Config.Notes, tr.Config.Bad)
		}
		if got := tr.Config.ActorOf("SVC_1@noreply.example", "V").UID; got != c.uid {
			t.Errorf("%s: whoever commits now is %d", name, got)
		}
	}
}

// TestALogNamesNobody: a runner's log is often public, so what it says of a bad entry leaves the entry out.
func TestALogNamesNobody(t *testing.T) {
	env := []string{"ASSAY_HUMAN_LOGIN_MAP=zed quill:zlogin", "ASSAY_FORMER_HUMAN_LOGIN_MAP=zed:zlogin-bot"}
	for _, ci := range []string{"", "true"} {
		t.Setenv("GITHUB_ACTIONS", ci)
		t.Setenv("CI", ci)
		_, bad := readConfig(env)
		c, _ := readConfig(env[:1])
		said := strings.Join(append(bad, c.Notes...), "\n")
		if len(bad) == 0 || len(c.Notes) == 0 || strings.Contains(said, "zed") == (ci != "") || strings.Contains(said, "zlogin") == (ci != "") {
			t.Errorf("CI=%q: %s", ci, said)
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GITHUB_ACTIONS", "")
	p := filepath.Join(home, rosterFile)
	if err := os.MkdirAll(p, 0o700); err != nil { // a directory where the file belongs
		t.Fatal(err)
	}
	if _, bad := readConfig(nil); len(bad) != 1 || strings.Contains(bad[0], home) || !strings.Contains(bad[0], "~/") {
		t.Errorf("a roster that does not read: %q", bad)
	}
}

// TestAJobHasVariablesOfItsOwn: only roster keys are taken from a runner's environment. A key in
// the roster itself that nobody knows still refuses all of it.
func TestAJobHasVariablesOfItsOwn(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("ASSAY_TRUSTED_LOGINS", "ann:5")
	t.Setenv("ASSAY_DELIVERY_SHA", "0123")
	t.Setenv("ASSAY_INPUT_DIR", "/x")
	if c, bad := readConfig(nil); bad != nil || len(c.Trusted) != 1 || c.Opts["ASSAY_INPUT_DIR"] != "" {
		t.Errorf("%+v %q", c.Trusted, bad)
	}
	if c, bad := readConfig([]string{"ASSAY_TRUSTED_LOGINS=ann:5", "ASSAY_INPUT_DIR=/x"}); bad == nil || !c.Bad {
		t.Error("an unknown key in the roster was taken")
	}
}

func TestMergesBesideThisRepository(t *testing.T) {
	up := t.TempDir()
	make := func(name string) repo {
		r := newRepo(t)
		dir := filepath.Join(up, name)
		if err := os.Rename(r.dir, dir); err != nil {
			t.Fatal(err)
		}
		return repo{t, dir}
	}
	here, far, _ := make("here"), make("far"), os.Mkdir(filepath.Join(up, "plain"), 0o755)
	far.write("src/a.go", "package a\n")
	far.commit("first (#1)")
	far.git("checkout", "-q", "-b", "feat/h--a--01")
	far.write("src/b.go", "package a\n")
	far.commit("work")
	far.git("checkout", "-q", "main")
	far.git("merge", "-q", "--no-ff", "-m", "Merge pull request #2 from o/feat/h--a--01", "feat/h--a--01")
	far.write("docs/streams/z/brief-01.md", "x\n")
	far.commit("words\n\nBrief: h/a/01, a/02")
	far.git("commit", "-q", "--amend", "-m", "words (#3)\n\nBrief: c:h:a:01, a/02")
	here.stream("a", "| 01 | [T a/01](brief-01.md) | 1 | M | todo | | |")
	here.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\nself: h\ncell: c\nrepos:\n  h: {repo: o/n}\n  f: {repo: o/far}\n  p: {repo: o/plain}\n")
	here.write("docs/streams/a/brief-01.md", briefText("a/01", "delivery: [{in: f#2, covers: full}, {in: f#3, covers: partial}, {in: f#9, covers: full}, {in: p#1, covers: full}]\n"))
	here.commit("the plan")
	show := func() (out []string) {
		for _, x := range here.load(Options{Repo: "o/n"}).There {
			out = append(out, fmt.Sprintf("%s#%d %v %v %d", x.Repo, x.PR, x.Work, x.Briefs, len(x.Authors)))
		}
		slices.Sort(out)
		return out
	}
	want := []string{"o/far#2 true [a/01] 1", "o/far#3 false [a/01] 1"}
	if got := show(); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	moved := repo{t, filepath.Join(t.TempDir(), "elsewhere")}
	if err := os.Rename(far.dir, moved.dir); err != nil {
		t.Fatal(err)
	}
	if got := show(); len(got) != 0 {
		t.Errorf("no clone is there, and yet %q", got)
	}
	t.Setenv("DESK_ROOTS", "o/other=/nowhere, O/Far = "+moved.dir)
	if got := show(); !slices.Equal(got, want) {
		t.Errorf("DESK_ROOTS names the clone: %q, want %q", got, want)
	}
	if err := os.Rename(moved.dir, far.dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DESK_ROOTS", "")
	here.write("docs/streams/.pod-probes", "# in the image\n\nprobes/probe-a.sh\nprobe-b.sh\n")
	if got := here.load(Options{Repo: "o/n"}).Reg.Probes; !slices.Equal(got, []string{"probes/probe-a.sh", "probe-b.sh"}) {
		t.Errorf("probes: %q", got)
	}
	if got := here.load(Options{Repo: "o/n"}).Mains["o/far"]; len(got) != 3 || got[2] != strings.TrimSpace(far.git("rev-list", "--max-parents=0", "main")) {
		t.Errorf("the main of the other one: %q", got)
	}
	at := func(repo string) string {
		return filepath.Base(here.load(Options{Repo: "o/n"}).Clone(context.Background(), repo))
	}
	if got := []string{at("o/far"), at("x/far"), at("o/plain"), at("o/none")}; !slices.Equal(got, []string{"far", ".", ".", "."}) {
		t.Errorf("without an origin only a registered clone is known: %q", got)
	}
	far.git("remote", "add", "origin", "https://github.com/x/far.git")
	if got := []string{at("o/far"), at("x/far")}; !slices.Equal(got, []string{".", "far"}) {
		t.Errorf("a clone is what its origin says: %q", got)
	}
	if got := show(); len(got) != 0 {
		t.Errorf("a clone of another repository was read: %q", got)
	}
}

// Approvals are read from the repository that this names. A variable must not be able to name another.
func TestOriginIsTheRepositorysOwn(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	r.git("remote", "add", "origin", "https://github.com/ours/it.git")
	r.commit("first")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "remote.origin.url")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/theirs/it.git")
	if got := r.load(Options{}).Repo; got != "ours/it" {
		t.Errorf("it reads %q", got)
	}
}

// An old table names a commit by the start of its id. It is taken for a commit only when one alone fits.
func TestAShortIDIsMadeWhole(t *testing.T) {
	alone, one, two := "aaaaaaa"+strings.Repeat("1", 33), "bbbbbbbb"+strings.Repeat("1", 32), "bbbbbbbb"+strings.Repeat("2", 32)
	for id, want := range map[string]string{
		alone: alone, "aaaaaaa": alone, "aaaaaaa1": alone, one[:9]: one, two[:9]: two,
		"bbbbbbbb": "bbbbbbbb", "aaaaaa": "aaaaaa", "ccccccc": "ccccccc", "": "",
	} {
		b := &Brief{Events: []fact.Event{{Kind: fact.KDelivery, Commit: id, Delivery: &fact.Delivery{Merge: id}}}}
		read := b.Events[0].Delivery
		l := &loader{t: &Tree{Git: &Git{ByHash: map[string]*Commit{alone: {}, one: {}, two: {}}}}}
		l.inputs = map[*Brief]legacy.Input{b: {}}
		l.fullIDs()
		if e := b.Events[0]; e.Commit != want || e.Delivery.Merge != want {
			t.Errorf("%q: %q and %q, want %q", id, e.Commit, e.Delivery.Merge, want)
		}
		if read.Merge != id {
			t.Errorf("%q: what was read is changed", id)
		}
	}
}
