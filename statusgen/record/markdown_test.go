package record

import (
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const board1 = "docs/streams/demo/README.md"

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
		_, err := r.writer().Append(c.events)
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

func TestRunIsReadBackFromEvidence(t *testing.T) {
	r := demo(t, false)
	e := ranAt(noon, "ver[bot]")
	e.Run.Checks[0].Base = fact.Fail
	merge := fact.Event{V: 1, Kind: fact.KDelivery, Brief: one, At: noon, By: e.By, Commit: strings.Repeat("d", 40), Basis: fact.Recorded, Delivery: &fact.Delivery{PR: 7, Merge: strings.Repeat("d", 40)}}
	tr := load(t, r.dir)
	tr.Git = &tree.Git{ByHash: map[string]*tree.Commit{merge.Delivery.Merge: {Parents: []string{strings.Repeat("b", 40)}}}}
	w := r.writer()
	w.Tree = tr
	if _, err := w.Append([]fact.Event{merge, e}); err != nil {
		t.Fatal(err)
	}
	if len(r.append(e)) != 0 {
		t.Error("the same run was written twice")
	}
	b := load(t, r.dir).ByID[one]
	got := b.State.LastRun
	if got == nil {
		t.Fatal(r.read(b.Path))
	}
	c := got.Run.Checks[0]
	if got.By.Login != "ver[bot]" || got.Commit != e.Commit || !got.At.Equal(noon.Truncate(24*time.Hour)) || c.Hash != b.Checks[0].Hash() ||
		c.Result != fact.Pass || c.Base != fact.Fail || c.Output != "sha256:0123456789ab" || c.Sandbox != "netns" || *c.Exit != 0 {
		t.Errorf("read back %+v %+v", got, c)
	}
	if body := r.read(b.Path); !strings.Contains(body, "Notes.\n\n| # |") || !strings.HasSuffix(body, "|\n\n## After\n") {
		t.Error(body)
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

func TestRunKeepsLineEndings(t *testing.T) {
	r := demo(t, false)
	const p = "docs/streams/demo/brief-01-a.md"
	r.write(p, strings.ReplaceAll(brief("01"), "\n", "\r\n"))
	r.append(ranAt(noon, "ver[bot]"))
	if raw := r.read(p); strings.Count(raw, "\r\n") != strings.Count(raw, "\n") || !strings.Contains(raw, "exit=0") {
		t.Errorf("%q", raw)
	}
}
