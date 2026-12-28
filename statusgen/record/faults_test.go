package record

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const sha40 = "abcdef0123456789abcdef0123456789abcdef01"

// What the two last cells of a board row say about each kind of proof.
func TestCells(t *testing.T) {
	run := func(edit func(*fact.Event)) fact.Event {
		e := ranAt(noon, "ver[bot]")
		edit(&e)
		return e
	}
	pass := run(func(e *fact.Event) { e.Commit = sha40 })
	failed := run(func(e *fact.Event) { e.At, e.Run.Verdict = noon.Add(time.Hour), fact.Fail })
	model := run(func(e *fact.Event) { e.Run.Model = "oak-7" })
	nameless := run(func(e *fact.Event) { e.By, e.Run.Model, e.Commit, e.Basis = fact.Actor{}, "oak-7", "", fact.Imported })
	person := run(func(e *fact.Event) { e.By, e.Note = fact.Actor{Kind: "human", For: "ada"}, "by hand" })
	account := run(func(e *fact.Event) { e.By, e.Note = fact.Actor{Login: "ada", UID: 1, Kind: "human"}, "by hand" })
	nobody := run(func(e *fact.Event) { e.By = fact.Actor{} })
	names := func(e fact.Event) fact.Event {
		s := state(one, fact.Implemented, fact.Verified, noon)
		s.State.Run = e.FileName()
		return s
	}
	review := fact.Event{Kind: fact.KReview, At: noon, By: fact.Actor{Login: "rev[bot]"}, Commit: sha40, Approval: &fact.Approval{Issue: 12}}
	noNumber, noApproval, byAccount := review, review, review
	byAccount.By = account.By
	noNumber.Approval, noApproval.Approval = &fact.Approval{}, nil
	said := func(edit func(*fact.Approval)) *fact.Event {
		e := approved(noon)
		edit(e.Approval)
		return &e
	}
	delivery := *said(func(*fact.Approval) {})
	for name, c := range map[string]struct {
		status             fact.Status
		events             []fact.Event
		review             *fact.Event
		approvals          []*fact.Event
		verified, reviewed string
	}{
		"not verified yet":        {status: fact.Implemented, events: []fact.Event{pass}},
		"verified":                {status: fact.Verified, events: []fact.Event{pass}, verified: "2030-01-02 ver[bot] @ abcdef012345"},
		"a later failure":         {status: fact.Verified, events: []fact.Event{pass, failed}, verified: "2030-01-02 ver[bot] @ abcdef012345"},
		"only a failure":          {status: fact.Verified, events: []fact.Event{failed}},
		"the run it names":        {status: fact.Verified, events: []fact.Event{pass, model, names(pass)}, verified: "2030-01-02 ver[bot] @ abcdef012345"},
		"done since":              {status: fact.Done, events: []fact.Event{pass, names(pass), model, state(one, fact.Verified, fact.Done, noon)}, verified: "2030-01-02 ver[bot] @ abcdef012345"},
		"a short commit":          {status: fact.Verified, events: []fact.Event{run(func(e *fact.Event) { e.Commit = "abc" })}, verified: "2030-01-02 ver[bot] @ abc"},
		"it names a run not here": {status: fact.Verified, events: []fact.Event{model, names(pass)}},
		"a model":                 {status: fact.Verified, events: []fact.Event{model}, verified: "2030-01-02 ver[bot] @ 0123456789ab (dispatched as oak-7)"},
		"a model without a name":  {status: fact.Verified, events: []fact.Event{nameless}, verified: "2030-01-02 oak-7-verifier"},
		"a person":                {status: fact.Verified, events: []fact.Event{person}, verified: "2030-01-02 human:ada @ 0123456789ab by hand"},
		"a person's account":      {status: fact.Verified, events: []fact.Event{account}, verified: "2030-01-02 a person @ 0123456789ab by hand"},
		"a person reviewed":       {status: fact.Done, review: &byAccount, reviewed: "2030-01-02 a person (approved PR #12 @ " + sha40 + ")"},
		"nobody":                  {status: fact.Verified, events: []fact.Event{nobody}, verified: "2030-01-02 unknown @ 0123456789ab"},
		"reviewed":                {status: fact.Done, review: &review, reviewed: "2030-01-02 rev[bot] (approved PR #12 @ " + sha40 + ")"},
		"a review of no number":   {status: fact.Done, review: &noNumber, reviewed: "2030-01-02 rev[bot] @ abcdef012345"},
		"a review of no approval": {status: fact.Done, review: &noApproval, reviewed: "2030-01-02 rev[bot] @ abcdef012345"},
		"approved":                {status: fact.Done, approvals: []*fact.Event{&delivery}, reviewed: "2030-01-02 approved in #9"},
		"approved, not done":      {status: fact.Verified, approvals: []*fact.Event{&delivery}},
		"approved a change":       {status: fact.Done, approvals: []*fact.Event{said(func(a *fact.Approval) { a.Scope = "check-change" })}},
		"declined":                {status: fact.Done, approvals: []*fact.Event{said(func(a *fact.Approval) { a.Verdict = fact.Fail })}},
	} {
		b := &tree.Brief{Events: c.events, State: fact.State{Status: c.status, Review: c.review, Approvals: c.approvals}}
		if v, r := Cells(b); v != c.verified || r != c.reviewed {
			t.Errorf("%s: %q %q, want %q %q", name, v, r, c.verified, c.reviewed)
		}
	}
	if v, r := Cells(&tree.Brief{Legacy: &tree.Legacy{Verified: "v", Reviewed: "r"}}); v != "v" || r != "r" {
		t.Errorf("typed cells: %q %q", v, r)
	}
}

func TestSameFact(t *testing.T) {
	other := func(e fact.Event, edit func(*fact.Event)) fact.Event {
		if e.Delivery != nil {
			d := *e.Delivery
			e.Delivery = &d
		}
		if e.Approval != nil {
			a := *e.Approval
			e.Approval = &a
		}
		e.At = e.At.Add(time.Hour)
		edit(&e)
		return e
	}
	for name, c := range map[string]struct {
		a, b fact.Event
		want bool
	}{
		"a delivery later":              {delivered(noon), other(delivered(noon), func(*fact.Event) {}), true},
		"another merge":                 {delivered(noon), other(delivered(noon), func(e *fact.Event) { e.Delivery.Merge = "b" }), false},
		"the merge of another repo":     {delivered(noon), other(delivered(noon), func(e *fact.Event) { e.Delivery.Repo = "o/m" }), false},
		"an approval later":             {approved(noon), other(approved(noon), func(*fact.Event) {}), true},
		"an approval of another thing":  {approved(noon), other(approved(noon), func(e *fact.Event) { e.Approval.Issue = 10 }), false},
		"another kind":                  {approved(noon), other(approved(noon), func(e *fact.Event) { e.Kind = fact.KReview }), false},
		"two runs":                      {ranAt(noon, "a"), ranAt(noon.Add(time.Hour), "a"), false},
		"one run":                       {ranAt(noon, "a"), ranAt(noon, "a"), true},
		"an approval and a bare review": {approved(noon), other(approved(noon), func(e *fact.Event) { e.Approval = nil }), false},
	} {
		if got := same(c.a, c.b); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A writer that was killed leaves a lock or a scratch file; a writer at work holds one.
func TestLocksAndLeftovers(t *testing.T) {
	r := demo(t, false)
	lockFile, old, young := "docs/streams/demo/"+scratch+"lock", "docs/streams/demo/"+scratch+"old", "docs/streams/demo/"+scratch+"young"
	age := func(p string, by time.Duration) {
		r.write(p, "")
		at := time.Now().Add(-by)
		if err := os.Chtimes(filepath.Join(r.dir, p), at, at); err != nil {
			t.Fatal(err)
		}
	}
	age(lockFile, time.Minute)
	age(old, 2*time.Hour)
	age(young, time.Minute)
	r.append(state(one, fact.InProgress, fact.Implemented, noon))
	if got := strings.Join(r.leftovers(), " "); !strings.HasSuffix(got, "young") || strings.Contains(got, "old") || strings.Contains(got, "lock") {
		t.Errorf("left: %s", got)
	}
	r.write(lockFile, "")
	done := make(chan struct{})
	go func() {
		r.append(state(one, fact.Implemented, fact.InProgress, noon.Add(time.Hour)))
		close(done)
	}()
	select {
	case <-done:
		t.Error("an edit did not wait for the one at work")
	case <-time.After(300 * time.Millisecond):
	}
	if err := os.Remove(filepath.Join(r.dir, lockFile)); err != nil {
		t.Fatal(err)
	}
	<-done
	if !strings.Contains(r.read(board1), "| in-progress |") {
		t.Error("the edit that waited is lost")
	}
}

// What a killed or a second run already wrote is not written again, and not an error.
func TestAFileThatIsThereAlready(t *testing.T) {
	r := demo(t, true)
	w := r.writer()
	files, err := w.Plan([]fact.Event{ranAt(noon, "ver[bot]")})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := w.write(files); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.records()) != 1 || len(r.leftovers()) != 0 {
		t.Errorf("%v %v", r.records(), r.leftovers())
	}
	r.write("docs/streams/demo/records/01/import.jsonl", "# read by hand\n\n"+r.read("docs/streams/demo/records/01/import.jsonl"))
	if got := r.append(state(one, fact.InProgress, fact.Implemented, noon.Add(time.Hour))); len(got) != 1 {
		t.Errorf("a comment among the records: %v", got)
	}
	r.write("docs/streams/demo/records/01/broken.json", "{}")
	if _, err := w.Append([]fact.Event{delivered(noon.Add(2 * time.Hour))}); err == nil || !strings.Contains(err.Error(), "broken.json") {
		t.Errorf("a record that cannot be read: %v", err)
	}
}

func TestNothingToRecord(t *testing.T) {
	r := demo(t, true)
	if files, err := (&Writer{Tree: load(t, r.dir)}).Append(nil); err != nil || files != nil {
		t.Errorf("%v %v", files, err)
	}
	w := r.writer()
	w.Tree.Rev = "HEAD"
	if _, err := w.Append([]fact.Event{delivered(noon)}); err == nil {
		t.Error("an old commit was written")
	}
	if _, _, err := w.Readmes(nil); err == nil {
		t.Error("the README of an old commit was written")
	}
}

func TestPages(t *testing.T) {
	r := demo(t, true)
	w := r.writer()
	if files, err := w.Pages(map[string]string{"STATUS.md": "board\n"}); err != nil || len(files) != 1 || r.read("STATUS.md") != "board\n" {
		t.Fatal(files, err)
	}
	for text, pages := range map[string]map[string]string{"the same": {"STATUS.md": "board\n"}, "nothing": {"STATUS.md": ""}} {
		if files, err := w.Pages(pages); err != nil || len(files) != 0 || r.read("STATUS.md") != "board\n" {
			t.Errorf("%s: %v %v", text, files, err)
		}
	}
	if _, err := w.Pages(map[string]string{"STATUS.md": "next\n", "go.mod": "x"}); err == nil || r.read("STATUS.md") != "board\n" {
		t.Errorf("a file that is no page: %v", err)
	}
	w.Main = false
	if _, err := w.Pages(map[string]string{"STATUS.md": "next\n"}); !errors.Is(err, ErrBranch) {
		t.Error(err)
	}
	if _, _, err := w.Readmes(nil); !errors.Is(err, ErrBranch) {
		t.Errorf("the table of a converted stream on a branch: %v", err)
	}
	if _, err := w.History(); !errors.Is(err, ErrBranch) {
		t.Error(err)
	}
}

func TestReadmeForms(t *testing.T) {
	s := func() *tree.Stream { return load(t, demo(t, true).dir).Streams[0] }
	const head = "| # | Brief | Gate | Status | Owner |\n|---|---|---|---|---|\n"
	const made = "| # | Brief | Wave | Effort | Status | Verified | Reviewed | Owner |\n|---|-------|------|--------|--------|----------|----------|-------|\n" +
		`| 01 | [Title \| 01](brief-01-a.md) | 1 | S | in-progress | — | — | ann |` + "\n" +
		`| 02 | [Title \| 02](brief-02-a.md) | 1 | S | in-progress | — | — | — |` + "\n"
	begin, end := marks("briefs")
	table := head + "| 01 | T | model | done | ann |\n| 02 | too short |\n"
	other := "| Key | Value |\n|---|---|\n| status | of the brief |\n\n"
	for name, c := range map[string]struct{ raw, want string }{
		"no marks":             {other + table + "\nafter\n", other + begin + "\n" + made + end + "\n\nafter\n"},
		"no marks, at the end": {strings.TrimSuffix(table, "\n"), begin + "\n" + made + end + "\n"},
		"marks":                {begin + "\n" + table + end + "\n", begin + "\n" + made + end + "\n"},
		"windows":              {begin + "\r\n" + strings.ReplaceAll(table, "\n", "\r\n") + end + "\r\n", strings.ReplaceAll(begin+"\n"+made+end+"\n", "\n", "\r\n")},
		"no table":             {"# Demo\n\n" + other, ""},
		"marks the wrong way":  {end + "\n" + begin + "\n", ""},
	} {
		got, lost, err := Readme(c.raw, s())
		if got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
		if next, again, _ := Readme(got, s()); err == nil && (next != got || len(again) != 0) {
			t.Errorf("%s: a second time says %v\n%s", name, again, next)
		}
		if err == nil && (len(lost) != 1 || !strings.Contains(lost["01"], "| done |")) {
			t.Errorf("%s: a state nobody recorded went without a word: %v", name, lost)
		}
	}
	empty := s()
	empty.Briefs = nil
	if got, _, err := Readme("# Demo\n", empty); err != nil || got != "# Demo\n" {
		t.Errorf("a stream with no brief: %q %v", got, err)
	}
	ghost := s()
	ghost.Briefs[1].Placeholder = true
	if got, _, _ := Readme(table, ghost); strings.Contains(got, "| 02 |") {
		t.Error("a brief that has no file got a row")
	}
	if files, _, err := demo(t, true).writer().Readmes(func(*tree.Stream) map[string]string { return map[string]string{"briefs": "x"} }); err == nil || len(files) != 0 {
		t.Error("a region stands inside the brief table")
	}
}

func TestReadmesGoOnAfterABadOne(t *testing.T) {
	r := demo(t, true)
	r.write("docs/streams/hand/README.md", "---\nstream: hand\nstatus: active\n---\n# Hand\n\n"+
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [T](brief-01-a.md) | 1 | S | todo | — | — |\n")
	r.write("docs/streams/hand/brief-01-a.md", strings.Replace(brief("01"), ":demo:", ":hand:", 1))
	w := r.writer()
	r.write(board1, "# Demo without its table\n")
	files, hand, err := w.Readmes(func(s *tree.Stream) map[string]string { return map[string]string{"milestones": "new"} })
	if err == nil || len(files) != 0 || len(hand) != 1 || hand[0] != "hand" {
		t.Errorf("%v %v %v", files, hand, err)
	}
	converted := &Writer{Tree: load(t, demo(t, true).dir), Judge: yes, Main: true}
	converted.Tree.Streams[0].Board = ""
	if _, hand, err := converted.Readmes(nil); err != nil || len(hand) != 0 {
		t.Errorf("a converted stream is kept by hand: %v %v", hand, err)
	}
	old := demo(t, false)
	old.write(board1, strings.Replace(old.read(board1), "| note |\n<!--", "| note |\n\n<!--", 1)) // an empty line is no row
	branch := old.writer()
	branch.Main = false
	if files, _, err := branch.Readmes(nil); err != nil || len(files) != 1 {
		t.Errorf("the README of a stream that is not converted, on a branch: %v %v", files, err)
	}
	begin, end := marks("milestones")
	r.write("docs/streams/hand/README.md", r.read("docs/streams/hand/README.md")+end+"\n")
	if files, _, _ := w.Readmes(func(s *tree.Stream) map[string]string { return map[string]string{"milestones": "new"} }); len(files) != 0 {
		t.Error("a region with an end and no beginning")
	}
	r.write("docs/streams/hand/README.md", strings.TrimSuffix(r.read("docs/streams/hand/README.md"), end+"\n"))
	r.write("docs/streams/hand/README.md", r.read("docs/streams/hand/README.md")+"\n"+begin+"\n"+end+"\n")
	if files, _, err = w.Readmes(func(s *tree.Stream) map[string]string { return map[string]string{"milestones": "new"} }); err == nil || len(files) != 1 || !strings.Contains(r.read(files[0].Path), "new") {
		t.Errorf("one bad README stopped the other: %v %v", files, err)
	}
}

func TestHistoryLines(t *testing.T) {
	r := demo(t, false)
	r.write(HistoryPath, "\n"+`{"ts":"2030-01-01T00:00:00Z","brief":"demo/01","from":"","to":"todo","sha":"a"}`) // no end of line
	w := r.writer()
	w.Tree.Git = &tree.Git{Head: "feed"}
	if n, err := w.History(); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if got := r.read(HistoryPath); strings.Count(got, "\n") != 4 || !strings.Contains(got, `"from":"todo","to":"in-progress","sha":"feed"}`) {
		t.Error(got)
	}
	if err := errors.Join(os.Remove(filepath.Join(r.dir, HistoryPath)), os.Mkdir(filepath.Join(r.dir, HistoryPath), 0o755)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.History(); err == nil {
		t.Error("a history that cannot be read was begun anew")
	}
}

// The old form of a change of state, where it cannot be told or has more to tell.
func TestOldForm(t *testing.T) {
	person := ranAt(noon, "")
	person.By = fact.Actor{Kind: "human", For: "ada"}
	fix := fact.Event{V: 1, Kind: fact.KApproval, Brief: one, At: noon, By: person.By, Basis: fact.Recorded, Approval: approved(noon).Approval}
	for name, events := range map[string][]fact.Event{
		"verified by a person":    {person, state(one, fact.Implemented, fact.Verified, noon)},
		"an approval on its own":  {fix},
		"a brief with no row":     {state(one, "", fact.Implemented, noon)},
		"a row of another length": {state("demo/02", "", fact.Implemented, noon)},
	} {
		r := demo(t, false, row("01", "implemented", "—", "—"), row("02", "todo", "—", "—"))
		w := r.writer()
		if name == "verified by a person" {
			w.Tree.ByID[one].Events, events = events[:1], events[1:]
		}
		switch name {
		case "a brief with no row":
			r.write(board1, readmeText(row("02", "todo", "—", "—")))
		case "a row of another length":
			r.write(board1, readmeText(strings.Replace(row("02", "todo", "—", "—"), "note", "a | b", 1)))
		}
		if files, err := w.Append(events); err == nil || len(files) != 0 {
			t.Errorf("%s: %v", name, files)
		}
	}
	const before = "| Key | Status |\n|---|---|\n| 01 | x |\n\n| Brief | Status |\n|---|---|\n| 02 | y |\n\n| # | Brief |\n|---|---|\n| 02 | z |\n\n"
	below := readmeText(row("01", "todo", "—", "—")) + "\n| # | Brief | Status |\n|---|---|---|\n| 02 | another list | todo |\n"
	if got, err := (change{num: "02", to: fact.Done}).apply(below); err == nil {
		t.Errorf("a row of another table was changed\n%s", got)
	}
	if got, err := (change{num: "02", to: fact.Verified, verified: "v"}).apply(readmeText(row("02", "implemented", "—", "seen"))); err != nil || !strings.Contains(got, "| verified | v | seen |") {
		t.Errorf("a remark on the review: %v\n%s", err, got)
	}
	if got, err := (change{num: "02", to: fact.Done}).apply(before + readmeText(row("01", "todo", "—", "—"), row("02", "todo", "—", "—"))); err != nil || !strings.HasPrefix(got, before) || strings.Count(got, "| done |") != 1 {
		t.Errorf("another table above: %v\n%s", err, got)
	}
}

func TestWhichBranchIsMain(t *testing.T) {
	r := demo(t, true)
	for name, c := range map[string]struct {
		head string // the branch that is checked out, or "" for none
		env  map[string]string
		want bool
	}{
		"main":                        {"main", nil, true},
		"master":                      {"master", nil, true},
		"another":                     {"work", nil, false},
		"the trunk has another name":  {"trunk", map[string]string{"CI_DEFAULT_BRANCH": "trunk"}, true},
		"main is not the trunk":       {"main", map[string]string{"CI_DEFAULT_BRANCH": "trunk"}, false},
		"the branch before the job":   {"work", map[string]string{"GITHUB_REF": "refs/heads/main"}, false},
		"a job of another branch":     {"", map[string]string{"GITHUB_REF": "refs/heads/work"}, false},
		"a job of a tag":              {"", map[string]string{"GITHUB_REF": "refs/tags/main"}, false},
		"a GitLab job of main":        {"", map[string]string{"CI_COMMIT_BRANCH": "main"}, true},
		"a GitLab job of a branch":    {"", map[string]string{"CI_COMMIT_BRANCH": "work"}, false},
		"a GitLab job of the trunk":   {"", map[string]string{"CI_COMMIT_BRANCH": "trunk", "CI_DEFAULT_BRANCH": "trunk"}, true},
		"no branch and no job at all": {"", nil, false},
	} {
		r.git(name, c.head)
		if got := OnMain(t.Context(), r.dir, func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if OnMain(t.Context(), t.TempDir(), func(string) string { return "" }) {
		t.Error("a folder with no repository is main")
	}
}

// git checks a new branch out, or no branch.
func (r repo) git(message, branch string) {
	r.Helper()
	how := []string{"checkout", "-q", "--detach"}
	if branch != "" {
		how = []string{"checkout", "-q", "-B", branch}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-q", "--allow-empty", "-m", message}, how} {
		c := exec.Command("git", append([]string{"-C", r.dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			r.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func TestRegions(t *testing.T) {
	begin, end := marks("x")
	b, e := marks("briefs")
	for name, c := range map[string]struct{ raw, want string }{
		"no such region":     {"text\n", "text\n"},
		"filled":             {"a\n" + begin + "\nold\n" + end + "\nz\n", "new"},
		"no end":             {"a\n" + begin + "\nold\n", ""},
		"no begin":           {"a\n" + end + "\nold\n", ""},
		"the wrong way":      {end + "\n" + begin + "\n", ""},
		"twice":              {begin + "\n" + end + "\n" + begin + "\n" + end + "\n", ""},
		"before the briefs":  {begin + "\n" + end + "\n" + b + "\n" + e + "\n", "new"},
		"behind the briefs":  {b + "\n" + e + "\n" + begin + "\n" + end + "\n", "new"},
		"inside the briefs":  {b + "\n" + begin + "\n" + end + "\n" + e + "\n", ""},
		"around the briefs":  {begin + "\n" + b + "\n" + e + "\n" + end + "\n", ""},
		"across their begin": {begin + "\n" + b + "\n" + end + "\n" + e + "\n", ""},
	} {
		got, err := fill(c.raw, map[string]string{"x": "new\n"})
		if (err != nil) != (c.want == "") || !strings.Contains(got, c.want) || err == nil && strings.Contains(got, "old") {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
	}
}

// Only the brief table is edited, whatever stands around it.
func TestApplyReadsOneTable(t *testing.T) {
	const table, row = "| # | Brief | Status |\n|---|---|---|\n", "| 02 | b | todo |\n"
	c := change{num: "02", to: fact.InProgress}
	for name, raw := range map[string]string{
		"behind the table": table + "| 01 | a | todo |\n\n" + row,
		"another table":    table + "| 01 | a | todo |\n\n" + table + row,
		"no header":        row,
	} {
		if got, err := c.apply(raw); err == nil {
			t.Errorf("%s: %s", name, got)
		}
	}
	if got, err := c.apply("02 | b | todo\n\n" + table + row); err != nil || got != "02 | b | todo\n\n"+table+strings.Replace(row, "todo", "in-progress", 1) {
		t.Errorf("%q %v", got, err)
	}
}

// An edit is made for the text that was read. Where another run wrote in between, that stays.
func TestAnEditOfAnOldText(t *testing.T) {
	dir := t.TempDir()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	at := filepath.Join(dir, "README.md")
	for now, want := range map[string]string{"old": "new", "theirs": "theirs"} {
		if err := os.WriteFile(at, []byte(now), 0o644); err != nil {
			t.Fatal(err)
		}
		err := put(r, File{Path: "README.md", Text: "new", was: "old", kind: edited})
		if got, _ := os.ReadFile(at); string(got) != want || errors.Is(err, errMoved) != (now != "old") || now == "old" && err != nil {
			t.Errorf("%s: %q %v", now, got, err)
		}
	}
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	if put(r, File{Path: "README.md", Text: "new", was: "old", kind: edited}) == nil {
		t.Error("an edit of a file that is gone")
	}
}

func TestTheBoardIsTheTableWithAStatus(t *testing.T) {
	const other, table = "| Brief | Owner |\n|---|---|\n| a | b |\n\n", "| # | Brief | Status |\n|---|---|---|\n"
	if from, to, marked := board(other + table + "\nend"); from != len(other) || to != len(other+table) || marked {
		t.Error(from, to, marked)
	}
	if from, _, _ := board(other); from != -1 {
		t.Error("a table without a status was taken for the board")
	}
}

func TestABriefWithoutAHome(t *testing.T) {
	r := demo(t, true)
	for name, do := range map[string]func(*tree.Brief){
		"a row without a file": func(b *tree.Brief) { b.Placeholder = true },
		"no path":              func(b *tree.Brief) { b.Path = "" },
		"no stream":            func(b *tree.Brief) { b.Stream = nil },
	} {
		w := r.writer()
		do(w.Tree.ByID["demo/01"])
		if _, err := w.Plan([]fact.Event{delivered(time.Unix(1, 0))}); err == nil || !strings.Contains(err.Error(), "no home") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
