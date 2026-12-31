package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// TestTenSweepsCostOne — ten `deskboard actions` started together, as ten real processes, ask the
// forge exactly what one asks and print the board that one prints.
func TestTenSweepsCostOne(t *testing.T) {
	if base := os.Getenv("SHARED_SWEEP_BASE"); base != "" {
		sweepAsProcess(t, base)
		return
	}
	ff := newEtagForge(t, 12)
	base := forgeAPIBase
	board := func(raw []byte) string {
		var b struct{ Rows []actionRow }
		if err := json.Unmarshal(raw, &b); err != nil || len(b.Rows) != 12 {
			t.Fatalf("no whole board: %v\n%s", err, raw)
		}
		for i := range b.Rows {
			b.Rows[i].OpenAge, b.Rows[i].ApprovedAge = "", ""
		}
		rows, _ := json.Marshal(b.Rows)
		return string(rows)
	}
	sweep := func(n int) (asked int, boards []string) {
		ff.mu.Lock()
		ff.all = nil
		ff.mu.Unlock()
		home, dir := t.TempDir(), t.TempDir()
		config := filepath.Join(home, ".config", "assay")
		roster, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".config", "assay", "roster.env"))
		if err != nil || os.MkdirAll(config, 0o700) != nil || os.WriteFile(filepath.Join(config, "roster.env"), roster, 0o600) != nil {
			t.Fatal(err)
		}
		var cmds []*exec.Cmd
		for i := range n {
			c := exec.Command(os.Args[0], "-test.run=^TestTenSweepsCostOne$")
			c.Env = append(os.Environ(), "SHARED_SWEEP_HOME="+home, "SHARED_SWEEP_BASE="+base, "SHARED_SWEEP_DIR="+dir, fmt.Sprint("SHARED_SWEEP_N=", i))
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			cmds = append(cmds, c)
		}
		for up := 0; up < n; time.Sleep(5 * time.Millisecond) {
			files, _ := filepath.Glob(filepath.Join(dir, "up*"))
			up = len(files)
		}
		if err := os.WriteFile(filepath.Join(dir, "go"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		for i, c := range cmds {
			if err := c.Wait(); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(dir, fmt.Sprint("out", i)))
			if err != nil {
				t.Fatal(err)
			}
			boards = append(boards, board(raw))
		}
		ff.mu.Lock()
		defer ff.mu.Unlock()
		return len(ff.all), boards
	}
	one, want := sweep(1)
	ten, got := sweep(10)
	if one == 0 || ten != one {
		t.Errorf("one sweep sent %d requests, ten together %d", one, ten)
	}
	for i, b := range got {
		if b != want[0] {
			t.Errorf("process %d printed another board:\n%s\nwant\n%s", i, b, want[0])
		}
	}
}

func sweepAsProcess(t *testing.T, base string) {
	for k, v := range map[string]string{"HOME": os.Getenv("SHARED_SWEEP_HOME"), "USERPROFILE": os.Getenv("SHARED_SWEEP_HOME"), "ASSAY_CONFIG_HOME": "",
		"DESK_LOOP": "the-desk", "DESK_TOOLS_DISABLED": "", "DESKBOARD_GATE_SCORES_JSON": "[]", "DESKBOARD_RATE_FLOOR": ""} {
		t.Setenv(k, v)
	}
	deskkit.ReloadConfig()
	mintTokenFn = func(string, string) (string, string, error) { return "test-token", "", nil }
	forgeAPIBase = base
	dir, n := os.Getenv("SHARED_SWEEP_DIR"), os.Getenv("SHARED_SWEEP_N")
	if err := os.WriteFile(filepath.Join(dir, "up"+n), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "go")); err == nil {
			break
		}
	}
	var out, errb bytes.Buffer
	if code := deskkit.PerfRun("deskboard", perfVerbs, []string{"actions"}, func(a []string) int { return run(a, &out, &errb) }); code != 0 {
		t.Fatalf("exit %d: %s", code, strings.TrimSpace(errb.String()))
	}
	if err := os.WriteFile(filepath.Join(dir, "out"+n), out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}
