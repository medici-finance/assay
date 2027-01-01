package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
)

// A desk reads its own cell's storage faults on the board, on stderr with a table and
// in the header of the JSON.
//
// regression: #10415
func TestBoardNamesStorageFault(t *testing.T) {
	root := filepath.Join(t.TempDir(), "scratch")
	s, err := cellscratch.Open(root)
	if err != nil {
		t.Fatal(err)
	}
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
	if _, err := s.Sweep(cellscratch.Policy{MaxAge: 7 * 24 * time.Hour, MaxBytes: 1}, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	board := func() (banners, header string) {
		h := buildHeader()
		var b bytes.Buffer
		printBanners(&b, h)
		j, err := json.Marshal(h)
		if err != nil {
			t.Fatal(err)
		}
		return b.String(), string(j)
	}

	t.Setenv("ASSAY_SCRATCH_ROOT", root)
	banners, header := board()
	if !strings.Contains(banners, "CELL-FAULT: scratch over budget: ") || !strings.Contains(header, `"cellFaults":["CELL-FAULT: scratch over budget: `) {
		t.Errorf("the board does not name the over-budget root:\n%s\n%s", banners, header)
	}

	t.Setenv("DESK_MIN_FREE_BYTES", "4611686018427387904")
	if banners, _ = board(); !strings.Contains(banners, "CELL-FAULT: low disk: ") {
		t.Errorf("the board does not name the low disk:\n%s", banners)
	}

	// A root that cannot be read is unknown, never silently fine.
	t.Setenv("DESK_MIN_FREE_BYTES", "0")
	t.Setenv("ASSAY_SCRATCH_ROOT", filepath.Join(root, "absent"))
	if banners, _ = board(); !strings.Contains(banners, "CELL-UNKNOWN: scratch budget: ") {
		t.Errorf("an unreadable root reads clean:\n%s", banners)
	}

	// Outside a launched desk session there is no cell to report on.
	t.Setenv("ASSAY_SCRATCH_ROOT", "")
	if banners, header = board(); strings.Contains(banners, "CELL-") || strings.Contains(header, "cellFaults") {
		t.Errorf("a board with no cell reports one:\n%s\n%s", banners, header)
	}
}
