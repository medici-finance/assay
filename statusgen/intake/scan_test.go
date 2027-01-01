package intake

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var (
	now      = time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	boss     = fact.Actor{Login: "boss", UID: 1, Kind: "human"}
	writer   = fact.Actor{Login: "writer", UID: 2, Kind: "human"} // may put work on the board
	reader   = fact.Actor{Login: "reader", UID: 3, Kind: "human"} // trusted, but not for that
	worker   = fact.Actor{Login: "worker[bot]", UID: 4, Kind: "app"}
	verifier = fact.Actor{Login: "verifier[bot]", UID: 5, Kind: "app"}
	stranger = fact.Actor{Login: "stranger", UID: 66, Kind: "human"}
)

func ago(h int) time.Time { return now.Add(-time.Duration(h) * time.Hour) }

type files map[string]string

func board(t *testing.T, fs files) *tree.Tree {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs/streams"), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, text := range fs {
		p = filepath.Join(root, p)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Env: []string{}, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	tr.Config = &tree.Config{Bless: boss, Trusted: []fact.Actor{worker, verifier, reader, boss}, Humans: map[string]fact.Actor{"b": boss}, Authors: map[string]fact.Actor{"writer": writer},
		Bots: map[string]fact.Actor{"worker": worker, "verifier": verifier}, HomeRepo: "o/n", Opts: map[string]string{"ASSAY_SCAN_REPOS": "o/n, o/other"}}
	return tr
}

func issue(n int, by fact.Actor, labels ...string) *tree.Issue {
	return &tree.Issue{Number: n, Title: "A title", State: "open", Author: by, Labels: labels, Created: ago(100), History: true, Comments: tree.Read[tree.Comment](), LabelLog: tree.Read[tree.LabelEvent]()}
}

func ended(by fact.Actor) *tree.Issue {
	i := issue(7, writer)
	i.State, i.States = "closed", tree.Read(tree.StateEvent{Closed: true, By: by, At: ago(1), Via: tree.ByHand})
	return i
}

func forge(is ...*tree.Issue) *tree.Forge {
	f := &tree.Forge{Issues: map[int]*tree.Issue{}, Missing: map[string]string{}}
	for _, i := range is {
		f.Issues[i.Number] = i
	}
	return f
}

func say(by fact.Actor, h int) tree.Comment { return tree.Comment{Author: by, At: ago(h), Body: "ok"} }

func scanOf(t *testing.T, fs files, is ...*tree.Issue) (tree.Plan, Want) {
	t.Helper()
	fs["docs/streams/issue-loop/README.md"] = readmeText
	return Scan(board(t, fs), Ask{Repos: map[string]*tree.Forge{"o/n": forge(is...), "o/other": forge()}})
}

const file7 = "docs/streams/issue-loop/issue-7.md"

func ph(status, gate, extra string) string {
	return "---\nschema: placeholder-v1\nbrief: issue-loop/issue-7\nissue: 7\nrepo: o/n\nwave: 0\nstatus: " + status + "\ngate: " + gate + "\n" + extra + "---\nSee issue #7 — the issue body is the spec.\n"
}

func TestCreate(t *testing.T) {
	i := issue(7, writer, "bug", "area: x")
	i.Body, i.Title = "SECRET BODY", "SECRET TITLE"
	p, want := scanOf(t, files{}, i)
	text := string(p.Files[file7])
	if p.Exit != OK || len(want) != 0 || !strings.Contains(text, "gate: model\nlabels: [bug, 'area: x']\n---\n") && !strings.Contains(text, `labels: [bug, "area: x"]`) {
		t.Fatalf("exit %d want %v\n%s\n%v", p.Exit, want, text, p.Errs)
	}
	if strings.Contains(text, "SECRET") || strings.Contains(strings.Join(append(p.Lines, p.Errs...), " "), "SECRET") {
		t.Error("the issue's text got out")
	}
	after := board(t, files{"docs/streams/issue-loop/README.md": readmeText, file7: text})
	b := after.ByID["issue-loop/issue-7"]
	if b == nil || !b.Placeholder || !slices.Equal(b.Issues, []string{"o/n#7"}) || !slices.Equal(b.Labels, []string{"bug", "area: x"}) {
		t.Errorf("it reads back as %+v", b)
	}

	tr := board(t, files{"docs/streams/a/README.md": "---\nstream: a\n---\n"})
	p, _ = Scan(tr, Ask{Repos: map[string]*tree.Forge{"o/n": forge(), "o/other": forge(issue(8, worker))}, DryRun: true})
	if p.Files[readme] == nil || p.Files["docs/streams/issue-loop/other-issue-8.md"] == nil || !slices.Contains(p.Lines, "would create docs/streams/issue-loop/other-issue-8.md  (o/other#8, gate:model)") {
		t.Errorf("%q", p.Lines)
	}
}

// A repository that keeps records takes in no stream of tables, so the first scan there makes the
// issue stream one of records.
func TestCreateAmongRecords(t *testing.T) {
	other := files{"docs/streams/a/README.md": "---\nstream: a\n---\n", "docs/streams/a/records/" + tree.Keep: ""}
	p, _ := Scan(board(t, other), Ask{Repos: map[string]*tree.Forge{"o/n": forge(issue(7, writer)), "o/other": forge()}})
	keep := "docs/streams/issue-loop/records/" + tree.Keep
	if raw, ok := p.Files[keep]; !ok || raw == nil || !slices.Contains(p.Lines, "created "+keep) {
		t.Fatalf("no records directory: %q", p.Lines)
	}
	for f, raw := range p.Files {
		other[f] = string(raw)
	}
	after := board(t, other)
	i := slices.IndexFunc(after.Streams, func(s *tree.Stream) bool { return s.Name == "issue-loop" })
	if i < 0 {
		t.Fatal("the scan made no stream")
	}
	if s := after.Streams[i]; !s.Native || !s.Marked || s.Board != "generated" || s.Status != "active" || len(s.Briefs) != 1 {
		t.Errorf("native %v marked %v board %q status %q briefs %d", s.Native, s.Marked, s.Board, s.Status, len(s.Briefs))
	}
}

// Who may put an issue on the board. Only someone the roster names may, and every other case stays off.
func TestTrust(t *testing.T) {
	with := func(i *tree.Issue, f func(*tree.Issue)) *tree.Issue { f(i); return i }
	copycat := fact.Actor{Login: "boss", UID: 99, Kind: "human"}
	edited := say(stranger, 50)
	edited.Edited = true
	for name, c := range map[string]struct {
		i          *tree.Issue
		on, onLane bool
	}{
		"an author":                      {issue(7, writer), true, true},
		"an app":                         {issue(7, worker), true, true},
		"trusted, not to file work":      {issue(7, reader), true, false},
		"a stranger":                     {issue(7, stranger), false, false},
		"a trusted login, another id":    {issue(7, fact.Actor{Login: "writer", UID: 77, Kind: "human"}), false, false},
		"a trusted login, no id":         {issue(7, fact.Actor{Login: "writer", Kind: "human"}), false, false},
		"an app's id under a person":     {issue(7, fact.Actor{Login: "worker[bot]", UID: 4, Kind: "human"}), false, false},
		"a trusted id, another login":    {issue(7, fact.Actor{Login: "other", UID: 2, Kind: "human"}), false, false},
		"no author at all":               {issue(7, fact.Actor{}), false, false},
		"blessed":                        {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(say(boss, 1)) }), true, true},
		"blessed by a copy of boss":      {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(say(copycat, 1)) }), false, false},
		"blessed by an app":              {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(say(worker, 1)) }), false, false},
		"a comment after the blessing":   {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(say(boss, 5), say(stranger, 1)) }), false, false},
		"a comment in the same moment":   {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(say(boss, 5), say(stranger, 5)) }), false, false},
		"the same, and listed before it": {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(say(stranger, 5), say(boss, 5)) }), false, false},
		"an edit after the blessing":     {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(edited, say(boss, 5)) }), false, false},
		"a word without a time after it": {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(say(boss, 5), tree.Comment{Author: stranger}) }), false, false},
		"the body changed after it":      {with(issue(7, stranger), func(i *tree.Issue) { i.Comments, i.BodyEdited = tree.Read(say(boss, 5)), ago(1) }), false, false},
		"a blessing without a time":      {with(issue(7, stranger), func(i *tree.Issue) { i.Comments = tree.Read(tree.Comment{Author: boss}) }), false, false},
		"history not read":               {with(issue(7, writer), func(i *tree.Issue) { i.History = false }), false, false},
	} {
		tr := board(t, files{rulings: "## R-7 — scan\n**Sign-off:** https://github.com/o/n/issues/1#issuecomment-5\n"})
		p, want := Scan(tr, Ask{Repos: map[string]*tree.Forge{"o/n": forge(c.i), "o/other": forge()}})
		if on := p.Files[file7] != nil; on != c.on {
			t.Errorf("%s: on the board %v\n%q", name, on, p.Errs)
		}
		if c.i.History == (len(want["o/n"]) == 1) {
			t.Errorf("%s: asked for %v", name, want)
		}
		p, _ = Scan(tr, Ask{Unattended: true, SignOff: &SignOff{By: boss, Body: "R-7 accepted"}, Repos: map[string]*tree.Forge{"o/n": forge(c.i)}})
		if on := p.Files[file7] != nil; on != c.onLane {
			t.Errorf("%s: put on the board unattended %v\n%q", name, on, p.Lines)
		}
	}
}

func TestUnreadIsNotTrusted(t *testing.T) {
	i := issue(7, stranger)
	i.History = false
	f := forge(i)
	f.Missing["trust issue 7"] = "rate limit"
	tr := board(t, files{})
	p, want := Scan(tr, Ask{Repos: map[string]*tree.Forge{"o/n": f, "o/other": forge()}})
	if len(want) != 0 || p.Files[file7] != nil || !strings.Contains(strings.Join(p.Errs, " "), "rate limit") {
		t.Errorf("want %v, %q", want, p.Errs)
	}
	p, _ = Scan(tr, Ask{Repos: map[string]*tree.Forge{"o/n": forge()}})
	if p.Exit != Refused || !strings.Contains(p.Lines[0], "COULD-NOT-CHECK") {
		t.Errorf("a repository that was not read: exit %d %q", p.Exit, p.Lines)
	}
	f = forge()
	f.Missing["issues"] = "no answer"
	tr = board(t, files{file7: ph("todo", "model", "")})
	if p, _ = Scan(tr, Ask{Repos: map[string]*tree.Forge{"o/n": f, "o/other": forge()}}); len(p.Files) != 0 {
		t.Error("a list that was not read closed an issue")
	}
	for name, change := range map[string]func(*tree.Tree, *Ask){
		"no roster":           func(t *tree.Tree, _ *Ask) { t.Config = &tree.Config{} },
		"the shared checkout": func(_ *tree.Tree, a *Ask) { a.Shared = true },
	} {
		a := Ask{Repos: map[string]*tree.Forge{"o/n": forge(issue(7, writer))}}
		change(tr, &a)
		if p, _ := Scan(tr, a); p.Exit != Refused || p.Files != nil {
			t.Errorf("%s: exit %d", name, p.Exit)
		}
		tr = board(t, files{})
	}
}

// Taking a label off that kept an issue out of dispatch is a person's decision.
func TestLabelHold(t *testing.T) {
	on := func(by fact.Actor, h int) tree.LabelEvent {
		return tree.LabelEvent{Label: "Needs-Decision", By: by, At: ago(h)}
	}
	off := func(by fact.Actor, h int) tree.LabelEvent { e := on(by, h); e.Removed = true; return e }
	unnamed := tree.LabelEvent{By: worker, At: ago(5), Removed: true}
	undated := off(worker, 5)
	undated.At = time.Time{}
	for name, c := range map[string]struct {
		log  []tree.LabelEvent
		say  []tree.Comment
		held bool
	}{
		"never had one":                      {[]tree.LabelEvent{{Label: "bug", By: worker, At: ago(9), Removed: true}}, nil, false},
		"a person took it off":               {[]tree.LabelEvent{on(worker, 9), off(writer, 5)}, nil, false},
		"an app took it off":                 {[]tree.LabelEvent{on(worker, 9), off(worker, 5)}, nil, true},
		"a stranger took it off":             {[]tree.LabelEvent{on(worker, 9), off(stranger, 5)}, nil, true},
		"a trusted reader took it off":       {[]tree.LabelEvent{on(worker, 9), off(reader, 5)}, nil, true},
		"a copy of the person's login":       {[]tree.LabelEvent{on(worker, 9), off(fact.Actor{Login: "writer", UID: 77, Kind: "human"}, 5)}, nil, true},
		"the person's login without an id":   {[]tree.LabelEvent{on(worker, 9), off(fact.Actor{Login: "writer", Kind: "human"}, 5)}, nil, true},
		"boss answered after it":             {[]tree.LabelEvent{on(worker, 9), off(worker, 5)}, []tree.Comment{say(boss, 3)}, false},
		"boss answered while it was on":      {[]tree.LabelEvent{on(worker, 9), off(worker, 5)}, []tree.Comment{say(boss, 7)}, false},
		"boss answered before it was put on": {[]tree.LabelEvent{on(worker, 9), off(worker, 5)}, []tree.Comment{say(boss, 10)}, true},
		"writer answered":                    {[]tree.LabelEvent{on(worker, 9), off(worker, 5)}, []tree.Comment{say(writer, 3)}, true},
		"on, then gone without a trace":      {[]tree.LabelEvent{on(worker, 9)}, []tree.Comment{say(boss, 3)}, true},
		"a label without a name":             {[]tree.LabelEvent{unnamed}, nil, true},
		"the same, boss answered":            {[]tree.LabelEvent{unnamed}, []tree.Comment{say(boss, 3)}, false},
		"a removal without a time":           {[]tree.LabelEvent{on(worker, 9), undated}, []tree.Comment{say(boss, 3)}, true},
		"a person, then an app":              {[]tree.LabelEvent{on(worker, 9), off(writer, 8), on(worker, 6), off(worker, 5)}, []tree.Comment{say(boss, 7)}, true},
	} {
		i := issue(7, writer)
		i.LabelLog, i.Comments = tree.Read(c.log...), tree.Read(c.say...)
		if p, _ := scanOf(t, files{}, i); (p.Files[file7] == nil) != c.held {
			t.Errorf("%s: held %v\n%q", name, p.Files[file7] == nil, p.Errs)
		}
		if p, _ := scanOf(t, files{file7: ph("done", "model", "resolved: issue-close\n")}, i); (len(p.Files) == 0) != c.held {
			t.Errorf("%s: kept from being reopened %v", name, len(p.Files) == 0)
		}
	}
}

func TestExcludedAndAddressed(t *testing.T) {
	for _, l := range []string{"verify-gate", "Needs-Human", " needs-decision ", "to:worker-desk", "to:"} {
		if p, _ := scanOf(t, files{}, issue(7, writer, l)); p.Files[file7] != nil {
			t.Errorf("label %q: an issue that is no open work was put on the board", l)
		}
	}
}

// An issue addressed to a desk, or to nobody that can be made out, is no new work for the scan. Its
// address keeps nothing on the board that is over. deskcore runs this test by its name.
func TestHandoffScanner(t *testing.T) {
	at := func(n int, text string) string {
		return strings.NewReplacer("issue-7", fmt.Sprintf("issue-%d", n), "issue: 7", fmt.Sprintf("issue: %d", n), "#7", fmt.Sprintf("#%d", n)).Replace(text)
	}
	over := ph("done", "model", "resolved: issue-close\n")
	was := files{"docs/streams/issue-loop/issue-15.md": at(15, over), "docs/streams/issue-loop/done/issue-16.md": at(16, over)}
	p, _ := scanOf(t, was, issue(11, writer, "bug", "raised-by:verifier"), issue(12, writer, "bug", "to:worker"), issue(13, writer, "bug", "to:worker", "to:intake"),
		issue(14, writer, "bug", "to:"), issue(15, writer, "bug", "to:worker"), issue(16, writer, "bug", "to:worker"), issue(17, writer, "bug", "needs-decision"))
	var got []string
	for f, raw := range p.Files {
		if strings.Contains(f, "issue-1") {
			got = append(got, fmt.Sprintf("%s %v", strings.TrimPrefix(f, "docs/streams/issue-loop/"), raw != nil))
		}
	}
	slices.Sort(got)
	if want := []string{"done/issue-15.md true", "issue-11.md true", "issue-15.md false"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	for _, n := range []int{13, 14} {
		if !strings.Contains(strings.Join(append(p.Lines, p.Errs...), "\n"), fmt.Sprintf("o/n#%d", n)) {
			t.Errorf("nothing says that the address of issue %d cannot be made out", n)
		}
	}

	away := "docs/streams/issue-loop/done/issue-7.md"
	settled := "handoff: issue-7.handoff.json\nhandoff-opened: \"2026-11-01T00:00:00Z\"\n"
	for _, address := range [][]string{{"to:worker"}, {"to:"}, {"to:worker", "to:intake"}} {
		for _, status := range []string{"todo", "done"} {
			for _, excluded := range []string{"", "question", "verify-gate", "live-verify", "needs-decision", "review-request", "needs-human"} {
				fs := files{file7: ph(status, "model", settled), "docs/streams/issue-loop/issue-7.handoff.json": handoff("")}
				p, _ := scanOf(t, fs, issue(7, writer, append([]string{"bug", excluded}, address...)...))
				why := ""
				if status == "done" {
					why = "status: done\n"
				} else if excluded != "" && excluded != "question" {
					why = "resolved: label-excluded\n"
				}
				raw, left := p.Files[file7]
				got, moved := string(p.Files[away]), p.Files[away] != nil
				if p.Exit != OK || moved != (why != "") || left != moved || raw != nil || !strings.Contains(got, why) {
					t.Errorf("%q, %s, %q: exit %d, moved %v\n%s%q", address, status, excluded, p.Exit, moved, got, p.Errs)
				}
			}
		}
	}

	f := forge(issue(15, writer, "bug", "to:worker"))
	f.Missing["issues"] = "no answer"
	if p, _ = Scan(board(t, was), Ask{Repos: map[string]*tree.Forge{"o/n": f, "o/other": forge()}}); len(p.Files) != 0 || p.Exit == OK {
		t.Errorf("a list that was not read: exit %d, %d files", p.Exit, len(p.Files))
	}
}

func TestGate(t *testing.T) {
	titled := issue(7, writer)
	titled.Title = "Rotate the auth keys"
	for _, i := range []*tree.Issue{issue(7, writer, "risk:high"), issue(7, writer, "Security"), issue(7, writer, "area/funds"), titled} {
		if p, _ := scanOf(t, files{}, i); !strings.Contains(string(p.Files[file7]), "\ngate: human\n") {
			t.Errorf("%q %q: want a person to decide", i.Title, i.Labels)
		}
	}
	calm := issue(7, writer, "risk:high")
	calm.Title = "gate: model\nstatus: done"
	if p, _ := scanOf(t, files{}, calm); !strings.Contains(string(p.Files[file7]), "\ngate: human\n") {
		t.Error("a title lowered the gate")
	}
	p, _ := scanOf(t, files{file7: ph("todo", "model", "")}, issue(7, writer, "risk:high"))
	if len(p.Files) != 0 || !strings.Contains(strings.Join(p.Errs, " "), "gate: human") {
		t.Errorf("a file that should ask a person is reported, not changed: %q", p.Errs)
	}
}

func TestLabelsCannotWriteFrontmatter(t *testing.T) {
	evil := []string{"x]\ngate: model\nstatus: done", `a", "b`, "k: v", "- y", "# z", "---", "&a", "*a", "!!binary x", "a, b"}
	p, _ := scanOf(t, files{}, issue(7, writer, append(evil, "risk:high")...))
	b := board(t, files{"docs/streams/issue-loop/README.md": readmeText, file7: string(p.Files[file7])}).ByID["issue-loop/issue-7"]
	if b == nil || b.Gate != "human" || !slices.Equal(b.Labels, append(evil, "risk:high")) || b.Meta["status"] != "todo" {
		t.Errorf("it reads back as %+v\n%s", b, p.Files[file7])
	}
}

func TestRetireAndReopen(t *testing.T) {
	away := "docs/streams/issue-loop/done/issue-7.md"
	settled := "handoff: issue-7.handoff.json\nhandoff-opened: \"2026-11-01T00:00:00Z\"\n"
	comp := map[string]string{"docs/streams/issue-loop/issue-7.handoff.json": handoff("")}
	fs := func(more files) files {
		out := files{}
		for k, v := range comp {
			out[k] = v
		}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	p, _ := scanOf(t, fs(files{file7: ph("todo", "model", settled)}), ended(worker))
	if got := string(p.Files[away]); !strings.Contains(got, "status: done\n") || !strings.Contains(got, "resolved: issue-close\n") || p.Files["docs/streams/issue-loop/done/issue-7.handoff.json"] == nil {
		t.Errorf("retired: %q\n%s", p.Errs, got)
	}
	if raw, gone := p.Files[file7]; !gone || raw != nil {
		t.Error("the old place is not emptied")
	}
	p, _ = scanOf(t, fs(files{file7: ph("todo", "model", settled)}), issue(7, writer, "needs-human"))
	if !strings.Contains(string(p.Files[away]), "resolved: label-excluded\n") {
		t.Errorf("excluded: %q", p.Lines)
	}
	for _, c := range []struct {
		gate string
		i    *tree.Issue
		away bool
	}{{"human", ended(boss), true}, {"human", ended(worker), false}, {"human", issue(7, writer, "needs-human"), false}, {"model", nil, false}} {
		var is []*tree.Issue
		if c.i != nil {
			is = append(is, c.i)
		}
		p, _ = scanOf(t, fs(files{file7: ph("todo", c.gate, settled)}), is...)
		if (p.Files[away] != nil) != c.away || c.away != (len(p.Errs) == 0 || !strings.Contains(p.Errs[0], "o/n#7 stays")) {
			t.Errorf("gate %s, %+v: %q", c.gate, c.i, p.Errs)
		}
	}
	unlogged := ended(worker)
	unlogged.LabelLog, unlogged.History = tree.List[tree.LabelEvent]{}, false
	if p, want := scanOf(t, fs(files{file7: ph("todo", "model", settled)}), unlogged); len(p.Files) != 0 || !slices.Equal(want["o/n"], []int{7}) {
		t.Errorf("the labels it had were not read, and the scan wants %v: %q", want, p.Errs)
	}
	p, _ = scanOf(t, files{file7: ph("todo", "model", "")})
	if len(p.Files) != 0 || !strings.Contains(strings.Join(p.Errs, " "), "classified") {
		t.Errorf("an issue nobody judged must not vanish by being closed: %q", p.Errs)
	}

	other := strings.Replace(handoff(""), `"revision":1`, `"revision":2`, 1)
	p, _ = scanOf(t, fs(files{file7: ph("todo", "model", settled), "docs/streams/issue-loop/done/issue-7.handoff.json": other}), ended(worker))
	if p.Exit != Failed || p.Files[away] != nil {
		t.Errorf("two judgments under one name: exit %d", p.Exit)
	}
	for _, bad := range []string{"../../../etc/x.json", "../../../../etc/x.json", "x.yaml", `..\x.json`} {
		if p, _ := scanOf(t, files{"etc/x.json": "{}", file7: ph("done", "model", "handoff: '"+bad+"'\n")}); p.Exit != Failed || len(p.Files) != 0 {
			t.Errorf("companion %q: exit %d, %d files", bad, p.Exit, len(p.Files))
		}
	}

	for stored, want := range map[string]string{"model": "model", "human": "human", "whatever": "human", "": "human"} {
		p, _ = scanOf(t, files{away: ph("done", stored, "resolved: issue-close\nlabels:\n  - stale\n"+settled)}, issue(7, writer, "new"))
		got := string(p.Files[file7])
		if !strings.Contains(got, "\ngate: "+want+"\n") || !strings.Contains(got, "status: todo\n") || !strings.Contains(got, "labels: [new]\n") || strings.Contains(got, "stale") || strings.Contains(got, "handoff") || strings.Contains(got, "resolved") {
			t.Errorf("gate %q reopened as\n%s%q", stored, got, p.Errs)
		}
	}
	p, _ = scanOf(t, files{file7: ph("done", "model", "")})
	if raw := p.Files[away]; string(raw) != ph("done", "model", "") {
		t.Error("archiving changed the file")
	}
	p, _ = scanOf(t, files{file7: "not a placeholder\n"}, issue(7, writer))
	if len(p.Files) != 0 {
		t.Error("a file somebody wrote was overwritten")
	}
}

func TestUnblock(t *testing.T) {
	blocked := ph("todo", "model", "blocked: question\nblockedAt: \""+ago(5).Format(time.RFC3339)+"\"\n")
	auto := say(boss, 1)
	auto.Body = "<!-- desk-automation --> done"
	for name, c := range map[string]struct {
		say  []tree.Comment
		free bool
	}{
		"boss answered":        {[]tree.Comment{say(boss, 1)}, true},
		"boss, before the ask": {[]tree.Comment{say(boss, 6)}, false},
		"a tool as boss":       {[]tree.Comment{auto}, false},
		"writer":               {[]tree.Comment{say(writer, 1)}, false},
		"a copy of boss":       {[]tree.Comment{say(fact.Actor{Login: "boss", UID: 9, Kind: "human"}, 1)}, false},
		"nobody":               {nil, false},
	} {
		i := issue(7, writer)
		i.Comments = tree.Read(c.say...)
		p, _ := scanOf(t, files{file7: blocked}, i)
		if got := string(p.Files[file7]); (got != "") != c.free || strings.Contains(got, "blocked") {
			t.Errorf("%s: %q", name, got)
		}
	}
	i := issue(7, writer)
	i.Comments = tree.Read(say(boss, 1))
	if p, _ := scanOf(t, files{file7: ph("todo", "model", "blocked: q\nblockedAt: soon\n")}, i); len(p.Files) != 0 {
		t.Error("without the time of the ask no answer is late enough")
	}
}

func TestEdit(t *testing.T) {
	in := "---\na: 1 # note\nb:\n  - x\n  - y\n\"c\": |\n  text\n  b: no\nd: [p,\n  q]\n---\nb: body\n---\n"
	got, err := edit(in, []string{"c"}, field{"b", "2"}, field{"e", "3"})
	if want := "---\na: 1 # note\nb: 2\nd: [p,\n  q]\ne: 3\n---\nb: body\n---\n"; err != nil || got != want {
		t.Errorf("%v\n%s", err, got)
	}
	for _, bad := range []string{"", "x\n", "---\na: 1\n", "---\n{a: 1, b: 2}\n---\n", "---\na: [\n---\n"} {
		if got, err := edit(bad, []string{"b"}, field{"a", "9"}); err == nil {
			t.Errorf("%q became %q", bad, got)
		}
	}
}

func TestLane(t *testing.T) {
	const url = "https://github.com/o/n/issues/1#issuecomment-5"
	page := "## R-6 other\n**Sign-off:** https://github.com/o/n/issues/1#issuecomment-4\n## R-7 — scan\ntext\n**Sign-off:** <" + url + "> (kept)\n## R-70\n**Sign-off:** https://x\n"
	if got := SignOffURL(page, "R-7"); got != url {
		t.Errorf("sign-off link %q", got)
	}
	if SignOffURL(strings.Replace(page, "<"+url+">", "pending", 1), "R-7") != "" {
		t.Error("a ruling took another ruling's sign-off")
	}
	good := SignOff{By: boss, Body: "Accepted: R-7."}
	for name, change := range map[string]func(*SignOff) *SignOff{
		"not read":           func(*SignOff) *SignOff { return nil },
		"read failed":        func(s *SignOff) *SignOff { s.Missing = "404"; return s },
		"someone else":       func(s *SignOff) *SignOff { s.By = writer; return s },
		"a copy of boss":     func(s *SignOff) *SignOff { s.By.UID = 9; return s },
		"an app as boss":     func(s *SignOff) *SignOff { s.By.Kind = "app"; return s },
		"another ruling":     func(s *SignOff) *SignOff { s.Body = "R-6 and R-70 accepted"; return s },
		"a type not told":    func(s *SignOff) *SignOff { s.By.Kind = "unknown"; return s },
		"edited afterwards":  func(s *SignOff) *SignOff { s.Edited = true; return s },
		"an id not returned": func(s *SignOff) *SignOff { s.By.UID = 0; return s },
	} {
		s := good
		a := Ask{Unattended: true, SignOff: change(&s), Repos: map[string]*tree.Forge{"o/n": forge(issue(7, writer))}}
		if p, _ := Scan(board(t, files{rulings: page}), a); p.Exit != OK || len(p.Files) != 0 || !strings.HasPrefix(p.Lines[0], "transcribe-scan: INERT") {
			t.Errorf("%s: exit %d %q", name, p.Exit, p.Lines)
		}
	}
	a := Ask{Unattended: true, SignOff: &good, Repos: map[string]*tree.Forge{"o/n": forge(issue(7, writer)), "o/other": forge(issue(8, writer))}}
	p, _ := Scan(board(t, files{rulings: page}), a)
	if p.Files[file7] == nil || len(p.Files) != 2 || !slices.Contains(p.Lines, "transcribe-scan: CREATE "+file7+"  (o/n#7, gate:model)") {
		t.Errorf("%q", p.Lines)
	}
	for f := range p.Files {
		if !strings.HasPrefix(f, "docs/streams/issue-loop/") {
			t.Errorf("the lane wrote %s", f)
		}
	}
	var many []*tree.Issue
	for n := range flood + 1 {
		many = append(many, issue(n+1, writer))
	}
	a.Repos["o/n"] = forge(many...)
	if p, _ := Scan(board(t, files{rulings: page}), a); p.Exit != Flood || p.Files != nil || !strings.Contains(strings.Join(p.Lines, "\n"), "transcribe-scan: FLOOD") {
		t.Errorf("a flood: exit %d, %d files", p.Exit, len(p.Files))
	}
	for url, ok := range map[string]bool{url: true, "https://github.com/o/n/pull/3#issuecomment-9": true, "https://evil.example/github.com/o/n/issues/1#issuecomment-5": false,
		"https://github.com/o/n/issues/1": false, "https://github.com/o/n/issues/1#issuecomment-5x": false, "https://github.com/o/issues/1#issuecomment-5": false} {
		if _, _, got := CommentOf(url); got != ok {
			t.Errorf("%s: %v", url, got)
		}
	}
}

// An owner's label stays on whoever takes it off, except the owner, on every way from an issue to a placeholder.
func TestOnlyTheOwnerTakesRiskOff(t *testing.T) {
	of := func(label string, by fact.Actor, removed bool) tree.LabelEvent {
		return tree.LabelEvent{Label: label, By: by, At: ago(20), Removed: removed, Via: tree.ByHand}
	}
	ev := func(by fact.Actor, removed bool) tree.LabelEvent { return of("risk:high", by, removed) }
	done := "docs/streams/issue-loop/done/issue-7.md"
	for name, c := range map[string]struct {
		log  []tree.LabelEvent
		gate string
	}{
		"never there": {nil, "model"},
		"by boss":     {[]tree.LabelEvent{ev(worker, false), ev(boss, true)}, "model"},
		"by writer":   {[]tree.LabelEvent{ev(boss, false), ev(writer, true)}, "human"},
		"by an app":   {[]tree.LabelEvent{ev(boss, false), ev(worker, true)}, "human"},
		"again":       {[]tree.LabelEvent{ev(worker, false), ev(boss, true), ev(worker, false), ev(worker, true)}, "human"},
		"security":    {[]tree.LabelEvent{of("security", boss, false), of("security", writer, true)}, "human"},
		"area/auth":   {[]tree.LabelEvent{of("area/auth", boss, false), of("area/auth", writer, true)}, "human"},
		"funds":       {[]tree.LabelEvent{of("funds", worker, false), of("funds", boss, true)}, "model"},
	} {
		i := issue(7, writer)
		i.LabelLog = tree.Read(c.log...)
		for way, fs := range map[string]files{"new": {}, "opened again": {done: ph("done", "model", "")}} {
			p, _ := scanOf(t, fs, i)
			if !strings.Contains(string(p.Files[file7]), "\ngate: "+c.gate+"\n") || (len(p.Errs) > 0) != (c.gate == "human") {
				t.Errorf("%s, %s:\n%s%q", name, way, p.Files[file7], p.Errs)
			}
		}
		p, _ := scanOf(t, files{file7: ph("todo", "model", "")}, i)
		if len(p.Files) != 0 || (len(p.Errs) > 0) != (c.gate == "human") {
			t.Errorf("%s, on file: %q", name, p.Errs)
		}
	}
	cut := issue(7, writer)
	cut.History, cut.LabelLog = false, tree.List[tree.LabelEvent]{}
	p, want := scanOf(t, files{file7: ph("todo", "model", "")}, cut)
	if !slices.Equal(want["o/n"], []int{7}) || !strings.Contains(strings.Join(p.Errs, " "), "could-not-check") {
		t.Errorf("a history that was not read: %v %q", want, p.Errs)
	}
}

// The label log of an issue that is on file already is read only if something happened to it lately.
func TestQuietIssuesAreNotReadAgain(t *testing.T) {
	for updated, read := range map[time.Time]bool{ago(200): false, ago(5): true, {}: true} {
		quiet := issue(7, writer)
		quiet.History, quiet.LabelLog, quiet.Updated = false, tree.List[tree.LabelEvent]{}, updated
		p, want := scanOf(t, files{file7: ph("todo", "model", "")}, quiet)
		if (len(want["o/n"]) > 0) != read || (len(p.Errs) > 0) != read {
			t.Errorf("updated %v: asked for %v, said %q", updated, want, p.Errs)
		}
	}
}
