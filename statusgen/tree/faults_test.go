package tree

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestWhatIsWork(t *testing.T) {
	for p, want := range map[string]bool{
		"cmd/a.go": true, "docs/guide.md": true, "README.md": true,
		"STATUS.md": false, "changelog/a.md": false, "docs/archive/a/brief-01.md": false, "docs/archive/a/tool.sh": true,
		"docs/streams/README.md": false, "docs/streams/FINDINGS.md": false,
		"docs/streams/a/README.md": false, "docs/streams/a/brief-01-x.md": false, "docs/streams/a/.keep": false,
		"docs/streams/a/verify.d/01.sh": true, "docs/streams/a/context/notes.md": true,
		"docs/streams/a/records/01/x.json": false, "docs/streams/a/done/issue-1.md": false,
		"docs/streams/findings/F-x.md": false, "docs/streams/decisions/DR-x.md": false,
	} {
		if IsWork(p) != want {
			t.Errorf("%s: not %v", p, want)
		}
	}
}

func TestNumberOfAFile(t *testing.T) {
	for name, want := range map[string]string{
		"brief-01.md": "01", "brief-01-a-name.md": "01", "brief-12a-x.md": "12a", "issue-9.md": "issue-9", "n-issue-9.md": "n-issue-9",
		"brief-01": "", "brief-x.md": "", "a-brief-01.md": "", "issue-9.txt": "", "issue-x.md": "", "Issue-9.md": "", "n-9.md": "", "README.md": "",
	} {
		if n, ok := fileNum(name); ok != (want != "") || ok && n != want {
			t.Errorf("%s: %q %v, want %q", name, n, ok, want)
		}
	}
}

func TestFieldsOfABrief(t *testing.T) {
	r := newRepo(t)
	r.stream("a",
		"| 01 | [Row](brief-01.md) | 2 | S | todo | v | w |",
		"| 02 | Only a row | 3 | L | todo | — | - |",
		"| 03 | [Row](brief-03.md) | 2 | S | todo | | |",
		"| 04 | [Row](brief-04.md) | 2 | S | todo | | |",
		"| 05 | [Row](brief-05.md) | 2 | S | todo | | |")
	r.write("docs/streams/a/brief-01.md", briefText("a/01", "consumers: ['src/a.go: fixed-here']\nfeathers: [{ref: a/02}, {ref: a/03, type: order}]\ngates: [{on: a/02}]\nwithdrawn-reason: not needed\n"))
	r.write("docs/streams/a/brief-03.md", briefText("a/03", "version: 4\nconsumers: nobody yet\nsuperseded-by: [a/01]\n"))
	r.write("docs/streams/a/brief-04.md", strings.Replace(briefText("a/04", "withdrawn-date: 2026-02-03\n"), "title: T a/04\n", "", 1))
	r.write("docs/streams/a/brief-05.md", strings.Replace(briefText("a/05", ""), "issues: [4]", "issues: [4, 'x/y#5']", 1))
	r.commit("one")
	at := r.load(Options{Repo: "o/n"}).ByID
	b := at["a/01"]
	if b.Title != "T a/01" || b.Wave != 1 || b.Effort != "M" || b.Revision != 1 || b.Legacy.Verified != "v" || b.Legacy.Reviewed != "w" {
		t.Errorf("the file wins over its row, and the row's cells are kept: %+v %+v", b, b.Legacy)
	}
	if !slices.Equal(b.Consumers, []string{"src/a.go: fixed-here"}) || at["a/03"].Consumers != nil {
		t.Errorf("a list of consumers, not a sentence: %q, %q", b.Consumers, at["a/03"].Consumers)
	}
	if len(b.Feathers) != 2 || b.Feathers[0].Type != "build-dep" || b.Feathers[1].Type != "order" || len(b.Gates) != 1 || b.Gates[0].Type != "" {
		t.Errorf("an edge without a kind: %+v %+v", b.Feathers, b.Gates)
	}
	if w := b.Withdrawal; w == nil || w.Reason != "not needed" || w.Date != "" {
		t.Errorf("a reason alone withdraws: %+v", w)
	}
	if w := at["a/03"].Withdrawal; w == nil || !slices.Equal(w.SupersededBy, []string{"a/01"}) || at["a/03"].Revision != 4 {
		t.Errorf("what takes its place alone withdraws: %+v", w)
	}
	if w := at["a/04"].Withdrawal; w == nil || w.Date != "2026-02-03" || at["a/04"].Title != "Row" {
		t.Errorf("a date alone withdraws, and a row gives the title that is missing: %+v", at["a/04"])
	}
	if at["a/05"].Withdrawal != nil || !slices.Equal(at["a/05"].Issues, []string{"o/n#4", "x/y#5"}) {
		t.Errorf("the stream's repository is that of a bare number only: %q", at["a/05"].Issues)
	}
	if b := at["a/02"]; b.Title != "Only a row" || b.Wave != 3 || b.Effort != "L" || b.Legacy.Verified != "" || b.Legacy.Reviewed != "" {
		t.Errorf("a row without a file: %+v %+v", b, b.Legacy)
	}
}

func TestPlaceholders(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/a/README.md", "---\nstream: a\n---\n")
	put := func(n int, more string) {
		r.write(fmt.Sprintf("docs/streams/a/issue-%d.md", n), fmt.Sprintf("---\nschema: placeholder-v1\nbrief: a/issue-%d\nissue: %d\nrepo: o/n\n%s---\n", n, n, more))
	}
	put(1, "")
	put(2, "effort: L\ngate: human\nblocked: waits for a key\n")
	put(3, "close-candidate: done elsewhere\nlabels: [bug]\n")
	const judged = `{"schema":"intake-handoff-v1","item":"o/n#%d","opened":"2026-11-01T00:00:00Z","revision":1,"deciding_role":"intake-desk","disposition":"needs-scoping","delivered":false,"route":"authoring","successor":"a/01","author_tier":"strong","external_role":"","required_action":"","wake_condition":"","evidence":"read","verification":null}`
	labels := []string{"bug", "needs-decision", "Question", "needs-human", "help wanted", "verify-gate"}
	for i, l := range labels {
		put(4+i, "handoff: h"+l+".json\nhandoff-opened: '2026-11-01T00:00:00Z'\nlabels: ['"+l+"', other]\n")
		r.write("docs/streams/a/h"+l+".json", fmt.Sprintf(judged, 4+i))
	}
	put(10, "handoff: ../b/h.json\nhandoff-opened: '2026-11-01T00:00:00Z'\n")
	r.write("docs/streams/b/h.json", fmt.Sprintf(judged, 10))
	r.commit("one")
	at := r.load(Options{Repo: "o/n"}).ByID
	if b := at["a/issue-1"]; b.Effort != "M" || b.Gate != "model" || !strings.HasSuffix(b.Title, "o/n#1 — see issue (gate:model, effort:M)") {
		t.Errorf("%+v", b)
	}
	if b := at["a/issue-2"]; b.Effort != "L" || b.Gate != "human" || !strings.Contains(b.Title, "[blocked:waits for a key] ") || strings.Contains(b.Title, "[close:") {
		t.Errorf("%q", b.Title)
	}
	if b := at["a/issue-3"]; !strings.Contains(b.Title, "[close:done elsewhere] ") || strings.Contains(b.Title, "[blocked:") {
		t.Errorf("%q", b.Title)
	}
	if b := at["a/issue-10"]; b.Intake != "classification-needed" {
		t.Errorf("a judgment kept in another folder counts: %q", b.Intake)
	}
	for i, l := range labels { // whoever has to decide first is not passed by because the work was judged
		b := at[fact.ID(fmt.Sprintf("a/issue-%d", 4+i))]
		if (b.Intake == "held") != (l != "bug") || b.Intake == "classification-needed" {
			t.Errorf("%s: %q %q", l, b.Intake, b.IntakeWhy)
		}
	}
}

func TestWhichPagesAreRead(t *testing.T) {
	r := newRepo(t)
	r.stream("a")
	for _, p := range []string{"CLAUDE.md", "README.md", "docs/a.md", "docs/a.txt", "docs/dir.md/b.txt", "docs/streams/FINDINGS.md", "docs/streams/INTAKE.md", "src/b.md"} {
		r.write(p, "x\n")
	}
	r.write("docs/streams/intake/I-x.md", "---\nid: I-x\ndate: 2026-01-01\ntitle: t\n---\n")
	r.commit("one")
	paths := func() (out []string) {
		for _, d := range r.load(Options{Docs: true}).Docs {
			out = append(out, d.Path)
		}
		return out
	}
	want := []string{"CLAUDE.md", "docs/a.md", "docs/streams/FINDINGS.md", "docs/streams/a/README.md", "docs/streams/intake/I-x.md"}
	if got := paths(); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q: a page made from its entries is nobody's text", got, want)
	}
}

func TestTicksThatNameAPath(t *testing.T) {
	d := Doc{Path: "CLAUDE.md"}
	d.scan(strings.Join([]string{
		"`docs/a.md` (new) `docs/b.md` (planned) `docs/c.md` (futures) `docs/d.md` (newer) `docs/e.md` (new",
		"`docs/f.md`(new) `docs/.md` `docs/g.png` `.sh` `docs/A9/h_-.sh` `docs/i.go", "`docs/j.yml`",
	}, "\n"))
	var got []string
	for _, k := range d.Links {
		got = append(got, fmt.Sprint(k.Line, " ", k.Target))
	}
	if want := []string{"1 docs/d.md", "1 docs/e.md", "2 docs/f.md", "2 docs/.md", "2 docs/A9/h_-.sh", "3 docs/j.yml"}; !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	for text, want := range map[string]int{"": 0, " a  b\tc\r": 3, "one": 1, "\t": 0} {
		if got := countWords(text); got != want {
			t.Errorf("%q has %d words, not %d", text, got, want)
		}
	}
}

// Whose the repository is, when no origin says it.
func TestTheNameOfThisRepository(t *testing.T) {
	const head = "schema: graph-repos-v1\ncell: c\nrepos:\n"
	for name, c := range map[string]struct{ repos, brief, want string }{
		"the only one published":      {"  one: {repo: o/one}\n  hid: {repo: o/hid, unpublished: true}\n", "x", "o/one"},
		"two published, none is self": {"  one: {repo: o/one}\n  two: {repo: o/two}\n", "x", ""},
		"what most briefs call it":    {"  one: {repo: o/one}\n  two: {repo: o/two}\n", "two", "o/two"},
		"it has no name":              {"  one: {}\n", "x", ""},
	} {
		r := newRepo(t)
		r.stream("a", "| 01 | [T](brief-01.md) | 1 | M | todo | | |", "| 02 | [T](brief-02.md) | 1 | M | todo | | |", "| 03 | [T](brief-03.md) | 1 | M | todo | | |")
		for i, alias := range []string{"one", c.brief, c.brief} {
			id := fmt.Sprintf("a/0%d", i+1)
			r.write("docs/streams/a/brief-0"+fmt.Sprint(i+1)+".md", strings.Replace(briefText(id, ""), "c:self:", "c:"+alias+":", 1))
		}
		r.write("docs/streams/graph-repos.yaml", head+c.repos)
		r.commit("one")
		if got := r.load(Options{}).Repo; got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestOwnAliases(t *testing.T) {
	tr := &Tree{Repo: "o/n"}
	tr.Reg.Self = "me"
	tr.Reg.Aliases = map[string]Alias{"other": {Repo: "O/N"}, "far": {Repo: "o/far"}, "hid": {}}
	for ref, want := range map[string]fact.ID{"a/01": "a/01", "me:a/01": "a/01", "other:a/01": "a/01", "far:a/01": "", "hid:a/01": "", "nobody:a/01": "", "#4": ""} {
		if id, ok := tr.Local(ref); id != want || ok != (want != "") {
			t.Errorf("%s: %q %v, want %q", ref, id, ok, want)
		}
	}
	for ref, want := range map[string]int{"#4": 4, "me#4": 4, "o/n#4": 4, "O/N#4": 4, "far#4": 0, "o/far#4": 0, "a/01": 0} {
		if n := tr.Issue(ref); n != want {
			t.Errorf("%s: %d, want %d", ref, n, want)
		}
	}
	nameless := &Tree{Reg: Registers{Aliases: map[string]Alias{"hid": {}}}}
	if nameless.ownAlias("hid") {
		t.Error("two repositories without a name are not the same one")
	}
}
