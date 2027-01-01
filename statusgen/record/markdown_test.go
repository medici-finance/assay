package record

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const board1 = "docs/streams/demo/README.md"

// onTable appends events to a table. A run among them was in the brief's Evidence before.
func onTable(r repo, events []fact.Event) ([]File, error) {
	w := r.writer()
	i := slices.IndexFunc(events, func(e fact.Event) bool { return e.Kind != fact.KRun })
	w.Tree.ByID[one].Events = append(w.Tree.ByID[one].Events, events[:i]...)
	return w.Append(events[i:])
}

func TestRowChanges(t *testing.T) {
	review := fact.Event{V: 1, Kind: fact.KReview, Brief: one, At: noon, By: fact.Actor{Login: "rev[bot]", UID: 5, Kind: "app"}, Commit: "feedfacefeed", Basis: fact.Recorded,
		Approval: &fact.Approval{Issue: 12, Scope: "review", Verdict: fact.Pass}}
	for name, c := range map[string]struct {
		from   string
		events []fact.Event
		to     string // "" = refused
	}{
		"delivered":              {row("01", "in-progress", "—", "—"), []fact.Event{delivered(noon), state(one, fact.InProgress, fact.Implemented, noon)}, row("01", "implemented", "—", "—")},
		"already there":          {row("01", "implemented", "—", "—"), []fact.Event{state(one, fact.InProgress, fact.Implemented, noon)}, row("01", "implemented", "—", "—")},
		"moved on":               {row("01", "blocked", "—", "—"), []fact.Event{state(one, fact.InProgress, fact.Implemented, noon)}, ""},
		"verified":               {row("01", "implemented", "—", "—"), []fact.Event{ranAt(noon, "ver[bot]"), state(one, fact.Implemented, fact.Verified, noon)}, row("01", "verified", "2030-01-02 ver[bot] @ 0123456789ab", "—")},
		"verified by nobody":     {row("01", "implemented", "—", "—"), []fact.Event{state(one, fact.Implemented, fact.Verified, noon)}, ""},
		"reviewed":               {row("01", "verified", "2030-01-01 v", "—"), []fact.Event{review, state(one, fact.Verified, fact.Done, noon)}, row("01", "done", "2030-01-01 v", "2030-01-02 rev[bot] (approved PR #12 @ feedfacefeed)")},
		"accepted by a human":    {row("01", "verified", "2030-01-01 v", "—"), []fact.Event{approved(noon), state(one, fact.Verified, fact.Done, noon)}, row("01", "done", "2030-01-01 v", "2030-01-02 human:reviewer")},
		"accepted once more":     {row("01", "verified", "2030-01-01 v", "2030-01-01 r"), []fact.Event{approved(noon), state(one, fact.Verified, fact.Done, noon)}, row("01", "done", "2030-01-01 v", "2030-01-01 r; accepted 2030-01-02 human:reviewer")},
		"undated review is kept": {row("01", "verified", "2030-01-01 v", "seen"), []fact.Event{approved(noon), state(one, fact.Verified, fact.Done, noon)}, row("01", "done", "2030-01-01 v", "2030-01-02 human:reviewer; prior seen")},
		"approved by nobody":     {row("01", "verified", "2030-01-01 v", "—"), []fact.Event{state(one, fact.Verified, fact.Done, noon)}, ""},
		"both steps": {row("01", "implemented", "—", "—"), []fact.Event{ranAt(noon, "ver[bot]"), state(one, fact.Implemented, fact.Verified, noon), approved(noon), state(one, fact.Verified, fact.Done, noon)},
			row("01", "done", "2030-01-02 ver[bot] @ 0123456789ab", "2030-01-02 human:reviewer")},
	} {
		r := demo(t, false, c.from, row("02", "todo", "—", "—"))
		before := r.read(board1)
		_, err := onTable(r, c.events)
		want := before
		if c.to != "" {
			want = strings.Replace(before, c.from, c.to, 1)
		}
		if got := r.read(board1); got != want || (err == nil) != (c.to != "") {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
	}
}

func TestOneBatchEditsOneReadme(t *testing.T) {
	r := demo(t, false)
	files := r.append(state(one, fact.InProgress, fact.Implemented, noon), state("demo/02", fact.Todo, fact.Implemented, noon))
	if len(files) != 1 || strings.Count(r.read(board1), "| implemented |") != 2 {
		t.Fatalf("%d files\n%s", len(files), r.read(board1))
	}
}

func TestATableTakesNoRun(t *testing.T) {
	r := demo(t, false)
	const page = "docs/streams/demo/brief-01-a.md"
	before := r.read(page) + r.read(board1)
	files, err := r.writer().Append([]fact.Event{delivered(noon), ranAt(noon, "ver[bot]")})
	if err == nil || !strings.Contains(err.Error(), "docs/streams/demo is a table") || len(files) != 0 || r.read(page)+r.read(board1) != before {
		t.Errorf("%v, %v\n%s", files, err, r.read(page))
	}
}

func TestReadmeTableFromFiles(t *testing.T) {
	r := demo(t, false, row("01", "blocked", "by hand", "—"))
	files, hand, err := r.writer().Readmes(nil)
	if err != nil || len(hand) != 0 || len(files) != 1 {
		t.Fatal(files, hand, err)
	}
	for _, want := range []string{
		"| # | Brief | Wave | Effort | Status | Verified | Reviewed | Landed |\n|---|-------|------|--------|--------|----------|----------|--------|\n",
		`| 01 | [Title \| 01](brief-01-a.md) | 1 | S | blocked | by hand | — | note |`,
		`| 02 | [Title \| 02](brief-02-a.md) | 1 | S | todo | — | — | — |`,
		"\nProse stays.\n",
	} {
		if !strings.Contains(files[0].Text, want) {
			t.Errorf("no %q in\n%s", want, files[0].Text)
		}
	}
	broken := strings.Replace(row("01", "blocked", "—", "—"), "note", "a | b", 1)
	r = demo(t, false)
	w := r.writer()
	r.write(board1, readmeText(broken))
	if files, _, err := w.Readmes(nil); err == nil || len(files) != 0 {
		t.Error("a row that cannot be read lost its state")
	}
}

// regression: #10040 — a brief that waits for its environment stood in the table as todo.
func TestEnvironmentShowsBlocked(t *testing.T) {
	const page = "docs/streams/demo/brief-01-a.md"
	for name, c := range map[string]struct {
		native bool
		by, to string
		want   string
	}{
		"todo":                   {true, "env", "todo", "blocked"},
		"in progress":            {true, "env", "in-progress", "blocked"},
		"delivered":              {true, "env", "implemented", "implemented"},
		"withdrawn":              {true, "env", "withdrawn", "withdrawn"},
		"something else":         {true, "other", "todo", "todo"},
		"no key":                 {true, "", "todo", "todo"},
		"the table is the board": {false, "env", "todo", "todo"},
	} {
		r := demo(t, c.native, row("01", c.to, "—", "—"), row("02", "todo", "—", "—"))
		if c.by != "" {
			r.write(page, strings.Replace(r.read(page), "wave: 1\n", "wave: 1\nblocked-by: "+c.by+"\n", 1))
		}
		if c.native {
			log := "docs/streams/demo/records/01/import.jsonl"
			r.write(log, strings.Replace(r.read(log), `"to":"in-progress"`, `"to":"`+c.to+`"`, 1))
		}
		w := r.writer()
		w.Main = true
		if _, _, err := w.Readmes(nil); err != nil {
			t.Fatal(name, err)
		}
		if want := "| 01 | [Title \\| 01](brief-01-a.md) | 1 | S | " + c.want + " |"; !strings.Contains(r.read(board1), want) {
			t.Errorf("%s: no %q in\n%s", name, want, r.read(board1))
		}
		if got := load(t, r.dir).ByID["demo/01"].State.Status; string(got) != c.to {
			t.Errorf("%s: the brief went from %s to %s", name, c.to, got)
		}
	}
}

func TestOtherRegions(t *testing.T) {
	r := demo(t, false)
	begin, end := marks("milestones")
	regions := func(*tree.Stream) map[string]string { return map[string]string{"milestones": "new"} }
	if files, _, err := r.writer().Readmes(regions); err != nil || strings.Contains(files[0].Text, "new") {
		t.Fatal("a region was added to a README that did not ask for it", err)
	}
	r.write(board1, r.read(board1)+begin+"\nold\n"+end+"\n")
	if _, _, err := r.writer().Readmes(regions); err != nil || !strings.HasSuffix(r.read(board1), begin+"\nnew\n"+end+"\n") {
		t.Fatal(err, r.read(board1))
	}
	r.write(board1, r.read(board1)+begin+"\n")
	if _, _, err := r.writer().Readmes(regions); err == nil {
		t.Error("a region with two beginnings was accepted")
	}
}

func TestLines(t *testing.T) {
	r, log := demo(t, false), "docs/streams/log.jsonl"
	if err := r.writer().Lines(log, "", "a\n"); err == nil {
		t.Error("a log was made that nobody keeps")
	}
	r.write(log, "")
	for _, step := range []struct{ was, want string }{{"", "a\n"}, {"a\n", "a\na\n"}, {"b", "b\na\n"}} {
		r.write(log, step.was)
		if err := r.writer().Lines(log, step.was, "a\n"); err != nil || r.read(log) != step.want {
			t.Errorf("%q: %v, %q", step.was, err, r.read(log))
		}
	}
	if err := r.writer().Lines(log, "b", "c\n"); err == nil || r.read(log) != "b\na\n" {
		t.Errorf("a line that somebody else wrote was lost: %v, %q", err, r.read(log))
	}
	w := r.writer()
	w.Main = false
	if err := w.Lines(log, r.read(log), "c\n"); !errors.Is(err, ErrBranch) {
		t.Error("written beside the main branch", err)
	}
}

func TestHistory(t *testing.T) {
	r := demo(t, false)
	for _, step := range []struct {
		status string
		want   int
	}{{"todo", 2}, {"todo", 0}, {"done", 1}} {
		r.write(board1, readmeText(row("01", step.status, "—", "—"), row("02", "todo", "—", "—")))
		if n, err := r.writer().History(); err != nil || n != step.want {
			t.Fatalf("%s: %d, %v", step.status, n, err)
		}
	}
	log := r.read(HistoryPath)
	if want := `{"ts":"2030-01-02T12:00:00Z","brief":"demo/01","from":"todo","to":"done","sha":""}` + "\n"; !strings.HasSuffix(log, want) || strings.Count(log, "\n") != 3 {
		t.Fatal(log)
	}
	r.write(HistoryPath, log+`{"brief":"demo/01","to":"todo","act_id":"x"}`+"\n")
	if n, err := r.writer().History(); err == nil || n != 0 {
		t.Error("a line that is not a state change was accepted")
	}
	r = demo(t, true)
	if n, err := r.writer().History(); err != nil || n != 0 {
		t.Errorf("a converted stream was logged twice: %d, %v", n, err)
	}
}
