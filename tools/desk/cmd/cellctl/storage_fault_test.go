package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
)

// A sweep that ends over budget, and a disk under the free-space floor, are rows a person
// reads in `check`. Neither changes the exit: `up --automate` reads it, and a full scratch
// root must not stop every scheduled run.
//
// regression: #10415
func TestCheckNamesStorageFault(t *testing.T) {
	repo, cells, _ := labelsWorld(t)
	if code := inproc("new", "h", "--kind", "house", "--repo", repo, "--roots", "o/r="+repo); code != 0 {
		t.Fatalf("new exited %d", code)
	}
	root := filepath.Join(cells, "h", "run", "scratch")
	must(t, os.RemoveAll(root))
	// Named explicitly: left to resolve, check reads $CLAUDE_CONFIG_DIR or $HOME/.claude and
	// dies before the storage rows where neither exists.
	cfgDir := t.TempDir()
	check := func() (out string, code int) {
		t.Helper()
		out = captureStdout(t, func() { code = inproc("check", "h", cfgDir) })
		// The summary closes the run. Without it, an absent row or an unchanged exit proves
		// nothing.
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if last := lines[len(lines)-1]; !strings.HasPrefix(last, "[check] ") || strings.HasPrefix(last, "[check] cell=") {
			t.Fatalf("check stopped before its summary line:\n%s", out)
		}
		return out, code
	}
	sweep := func(budget int64) {
		s, err := cellscratch.Open(root)
		must(t, err)
		defer func() { must(t, s.Close()) }()
		_, err = s.Sweep(cellscratch.Policy{MaxAge: 7 * 24 * time.Hour, MaxBytes: budget}, true)
		must(t, err)
	}
	want := func(out, row string) {
		t.Helper()
		if !strings.Contains(out, row) {
			t.Errorf("check lacks %q:\n%s", row, out)
		}
	}

	before, code := check()
	if strings.Contains(before, "scratch") {
		t.Errorf("a cell that never launched has scratch rows:\n%s", before)
	}

	// The reported case: the pass reclaims a little and stays over.
	build, _, kept := plantAbandoned(t, root)
	out, _ := check()
	want(out, "  ?     could-not-check: scratch budget: no applied sweep has recorded a measurement yet")
	sweep(1)
	if scratchExists(t, build) || !scratchExists(t, kept) {
		t.Fatal("fixture: the sweep should reclaim the build output and keep the notes")
	}
	out, faultCode := check()
	want(out, "  FAULT scratch over budget: the sweep at ")
	if faultCode != code {
		t.Errorf("an over-budget root changed the check exit from %d to %d", code, faultCode)
	}

	t.Setenv("DESK_MIN_FREE_BYTES", "4611686018427387904")
	out, faultCode = check()
	want(out, "  FAULT low disk: ")
	if faultCode != code {
		t.Errorf("a low disk changed the check exit from %d to %d", code, faultCode)
	}

	t.Setenv("DESK_MIN_FREE_BYTES", "1")
	sweep(1 << 40)
	out, _ = check()
	want(out, "  ok    scratch within budget: ")
	want(out, "  ok    free disk: ")
	if strings.Contains(out, "  FAULT ") {
		t.Errorf("a cell back inside both limits still reads FAULT:\n%s", out)
	}
}

// A run whose open rows are storage faults keeps exit 0 but never reads clean.
//
// regression: #10415
func TestCheckerSummaryWithFault(t *testing.T) {
	k := &checker{ok: true}
	out := captureStdout(t, func() {
		k.chk(true, "a")
		k.fault("b")
		k.summary()
	})
	if strings.Contains(out, "all preconditions met") || !strings.Contains(out, "1 FAULT row(s)") {
		t.Errorf("summary with a FAULT row:\n%s", out)
	}
}
