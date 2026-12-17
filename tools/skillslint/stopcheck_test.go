package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// reviewDeskStopLines returns the two per-loop stop lines of a skill body: the
// global STOP.<loop> line and the cell-scoped STOP.cell.<cell>.<loop> line.
func reviewDeskStopLines(t *testing.T, rel string) (global, cell string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	for _, l := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(l, "for n in ") && strings.Contains(l, `STOP.$n"`):
			global = l
		case strings.HasPrefix(l, `case "$ASSAY_CELL" in`) && strings.Contains(l, `STOP.cell.$ASSAY_CELL.$n"`):
			cell = l
		}
	}
	if global == "" || cell == "" {
		t.Fatalf("%s: per-loop stop lines not found (global=%q cell=%q)", rel, global, cell)
	}
	return global, cell
}

// TestReviewDeskSkillStopCheckHonoursRetiredName runs the skill's own stop lines
// under sh, in a window presenting the NEW name (DESK_LOOP=review-desk), and proves
// a flag held under the RETIRED name still halts it — both the global flag and the
// cell-scoped one. Without the retired name in the loop list, an operator's held
// STOP.pr-review-desk would silently stop stopping the renamed desk.
func TestReviewDeskSkillStopCheckHonoursRetiredName(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Fatalf("no sh on PATH: %v", err)
	}
	const cellName = "cell-a"
	for _, rel := range []string{
		"plugins/assay/skills/review-desk/SKILL.md",
		"plugins/assay/skills/pr-review-desk/SKILL.md",
	} {
		global, cell := reviewDeskStopLines(t, rel)
		script := global + "\n" + cell + "\necho FELL-THROUGH\n"
		for _, tc := range []struct {
			name, flag, want string
		}{
			{"global", "STOP.pr-review-desk", "STOP.pr-review-desk active"},
			{"cell", "STOP.cell." + cellName + ".pr-review-desk", "STOP.cell." + cellName + ".pr-review-desk active"},
			{"none", "", "FELL-THROUGH"},
		} {
			t.Run(filepath.Base(filepath.Dir(rel))+"/"+tc.name, func(t *testing.T) {
				home := t.TempDir()
				cfg := filepath.Join(home, ".config", "assay")
				if err := os.MkdirAll(cfg, 0o755); err != nil {
					t.Fatal(err)
				}
				if tc.flag != "" {
					if err := os.WriteFile(filepath.Join(cfg, tc.flag), nil, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				cmd := exec.Command("sh", "-c", script)
				cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "ASSAY_CELL=" + cellName, "DESK_LOOP=review-desk"}
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("stop lines exited non-zero: %v\n%s", err, out)
				}
				if !strings.Contains(string(out), tc.want) {
					t.Fatalf("want %q in output, got:\n%s", tc.want, out)
				}
				if tc.flag != "" && strings.Contains(string(out), "FELL-THROUGH") {
					t.Fatalf("held %s did not stop the loop:\n%s", tc.flag, out)
				}
			})
		}
	}
}
