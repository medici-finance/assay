package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/statusgen/board"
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
