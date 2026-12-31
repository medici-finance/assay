package cellfault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cachequiet"
	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
)

func TestMain(m *testing.M) {
	cachequiet.Isolate()
	os.Exit(m.Run())
}

// A measurement that is no longer current, or cannot be trusted, never reads OK; one that
// was over budget stays a fault until a sweep measures otherwise.
//
// regression: #10415
func TestScratchRowNeverFalseOK(t *testing.T) {
	root := filepath.Join(t.TempDir(), "scratch")
	s, err := cellscratch.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	r, err := s.Begin("abandoned", "worker-desk", "fixture-revision")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.Work(), "notes.txt"), []byte("kept work"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	sweep := func(budget int64, apply bool) {
		t.Helper()
		if _, err := s.Sweep(cellscratch.Policy{MaxAge: time.Hour, MaxBytes: budget}, apply); err != nil {
			t.Fatal(err)
		}
	}
	want := func(state State, part string) {
		t.Helper()
		if got := Scratch(root); got.State != state || !strings.Contains(got.Text, part) {
			t.Errorf("row = %d %q, want state %d naming %q", got.State, got.Text, state, part)
		}
	}
	put := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	failedAt := func(at time.Time) { put("maintenance.stamp.attempt", at.UTC().Format(time.RFC3339Nano)+" 1") }

	want(Unknown, "no applied sweep")
	failedAt(time.Now())
	want(Unknown, "has not finished")
	sweep(1, false)
	want(Unknown, "has not finished") // a dry run records nothing
	if err := os.Remove(filepath.Join(root, "maintenance.stamp.attempt")); err != nil {
		t.Fatal(err)
	}

	sweep(1, true)
	want(Fault, "stayed over")
	failedAt(time.Now().Add(time.Second))
	want(Fault, "a later sweep did not finish")

	// A stopped sweep measured nothing it can vouch for.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.Bind(ctx)
	_, _ = s.Sweep(cellscratch.Policy{MaxAge: time.Hour, MaxBytes: 1 << 40}, true)
	s.Bind(context.Background())
	want(Fault, "stayed over")

	sweep(1<<40, true)
	want(Unknown, "a later sweep did not finish")
	failedAt(time.Now().Add(-time.Hour))
	want(OK, "within budget")

	if err := os.Remove(filepath.Join(root, "maintenance.stamp.attempt")); err != nil {
		t.Fatal(err)
	}
	put("maintenance.stamp.outcome", `{"at":"2026-01-01T00:00:00Z","partial":true}`)
	want(Unknown, "could not account")
	put("maintenance.stamp.outcome", `{}`)
	want(Unknown, "cannot be read")
	put("maintenance.stamp.outcome", "not a record")
	want(Unknown, "cannot be read")
}

func TestDiskRow(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		floor uint64
		path  string
		want  State
	}{
		{0, dir, Unset},
		{1, dir, OK},
		{1 << 62, dir, Fault},
		{1, filepath.Join(dir, "absent"), Unknown},
	} {
		if got := Disk(c.path, c.floor); got.State != c.want {
			t.Errorf("Disk(%s, %d) = %d %q, want state %d", c.path, c.floor, got.State, got.Text, c.want)
		}
	}
}
