package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/board"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
)

// A heading or column that statusgen renames must fail here, not silently empty the rework lane.
func TestParserReadsTheBoardStatusgenRenders(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "verifyloop", "testdata", "flowqueue"))); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=x", "-c", "user.email=x@example.com", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	tr, err := briefstore.Load(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	text := board.Build(tr, board.Options{}).Status()
	found := 0
	for _, heading := range []string{"Awaiting human gate", "Awaiting implementer rework", "Environment-blocked", "Runner-pending", "Desk-actionable"} {
		for _, r := range sectionTableRows(text, heading) {
			found++
			for _, col := range []string{"stream", "brief", "status", "owner", "next act", "verified", "reviewed"} {
				if _, ok := r[col]; !ok {
					t.Errorf("%s has no column %q: %v", heading, col, r)
				}
			}
		}
	}
	if rework := sectionTableRows(text, "Awaiting implementer rework"); len(rework) == 0 || found < 5 {
		t.Errorf("%d rows, %d to rework:\n%s", found, len(rework), text)
	}
}

// A brief that lint has a problem with carries a mark, and is still read as the same brief.
func TestParserReadsAMarkedBrief(t *testing.T) {
	st := &tree.Stream{Name: "alpha", Path: "docs/streams/alpha", Status: "active"}
	tr := &tree.Tree{Now: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), Streams: []*tree.Stream{st}, ByID: map[fact.ID]*tree.Brief{}, Config: &tree.Config{}}
	for num, s := range map[string]fact.Status{"01": fact.Todo, "02": fact.Implemented} {
		b := &tree.Brief{ID: fact.ID("alpha/" + num), Title: "Part " + num, Path: "docs/streams/alpha/brief-" + num + ".md", Stream: st, InTable: true, State: fact.State{Status: s}}
		st.Briefs, tr.ByID[b.ID] = append(st.Briefs, b), b
	}
	problem := tree.Finding{Rule: "x", Sev: tree.Problem, Path: st.Path + "/README.md", Msg: "it | breaks", About: tree.Subject{Paths: []string{st.Path + "/README.md"}}}
	for _, c := range []struct {
		problems []tree.Finding
		title    string
	}{{nil, "Part 01"}, {[]tree.Finding{problem}, "Part 01 [problem]"}} {
		text := board.Build(tr, board.Options{Problems: c.problems}).Status()
		next := nextUpTableRows(text)
		if len(next) != 1 {
			t.Fatalf("%d rows to start:\n%s", len(next), text)
		}
		if m := nextUpBriefRe.FindStringSubmatch(next[0]["brief"]); m == nil || next[0]["stream"] != "alpha" || m[1] != "01" || m[2] != c.title {
			t.Errorf("read as %q", m)
		}
		found := false
		for _, heading := range []string{"Awaiting human gate", "Awaiting implementer rework", "Environment-blocked", "Runner-pending", "Desk-actionable", "Could-not-check"} {
			for _, r := range sectionTableRows(text, heading) {
				found = found || r["stream"] == "alpha" && strings.Fields(r["brief"])[0] == "02" && r["status"] == "implemented"
			}
		}
		if !found {
			t.Errorf("the delivered brief is not read:\n%s", text)
		}
	}
}
