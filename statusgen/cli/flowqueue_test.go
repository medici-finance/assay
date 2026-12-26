package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/verifyqueue"
)

// flowQueue holds a tree with one brief for each kind of turn, and what --gate-scores prints for it.
// verifyloop and deskboard are tested against the same file, so it has to be what statusgen says today.
const flowQueue = "../../tools/desk/cmd/verifyloop/testdata/flowqueue"

// regression: F-queue-contract
func TestTheSharedQueueIsWhatWeAnswer(t *testing.T) {
	t.Setenv("GIT_AUTHOR_DATE", "2026-09-20T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-09-20T00:00:00Z")
	t.Setenv("HOME", t.TempDir())
	now, me := clock, ""
	r := repo{t, t.TempDir(), &now, &me}
	if err := os.CopyFS(filepath.Join(r.dir, "docs"), os.DirFS(flowQueue+"/docs")); err != nil {
		t.Fatal(err)
	}
	r.git("init", "-q", "-b", "main")
	r.commit(checker, "the queue (#1)")
	for i, id := range []string{"01", "10"} { // the two that wait for nothing but a person
		r.write("src/"+id+".txt", "done")
		r.commit(worker, "the work (#"+string(rune('2'+i))+")\n\nBrief: flowq/"+id)
	}
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	me = ""

	code, out, errs := r.run("--gate-scores")
	if code != Yes {
		t.Fatalf("exit %d: %s", code, errs)
	}
	var rows []verifyqueue.Row
	in := json.NewDecoder(strings.NewReader(out))
	if in.DisallowUnknownFields(); in.Decode(&rows) != nil {
		t.Fatalf("not the rows of the queue:\n%s", out)
	}
	for i := range rows {
		rows[i].Score, rows[i].BlockedCount = 0, 0 // how it is ranked is tested with the board
	}
	slices.SortFunc(rows, func(a, b verifyqueue.Row) int { return strings.Compare(a.Brief, b.Brief) })
	got, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(flowQueue + "/gate-scores.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.TrimSpace(want)) {
		t.Errorf("gate-scores.golden.json is not what --gate-scores prints for its tree now, which is:\n%s", got)
	}
}
