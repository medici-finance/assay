package deskkit

import (
	"strings"
	"testing"
)

// TestBlockKeepsDisarmRow: a hook's block on an armed switch, or just after it was cleared,
// does not hide the row that says it was cleared.
func TestBlockKeepsDisarmRow(t *testing.T) {
	for name, blocks := range map[string]int{"no block": 0, "one": 1, "many": 40} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("ASSAY_CONFIG_HOME", "")
			t.Setenv("DESK_LOOP", "")
			t.Setenv("DESK_TOOLS_DISABLED", "1")
			if err := guard("deskpr"); err == nil {
				t.Fatal("the switch is armed")
			}
			for i := 0; i < blocks; i++ {
				if i == blocks/2 {
					t.Setenv("DESK_TOOLS_DISABLED", "")
				}
				if err := LogBlock("writeguard", "rule=x"); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("DESK_TOOLS_DISABLED", "")
			for i := 0; i < 2; i++ {
				if err := guard("deskpr"); err != nil {
					t.Fatal(err)
				}
			}
			entries, err := LoadEntries()
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, e := range entries {
				if strings.Contains(e.Detail, "kill-switch disarmed") {
					n++
				}
			}
			if n != 1 {
				t.Errorf("want one disarmed row, got %d in %+v", n, entries)
			}
		})
	}
	t.Setenv("HOME", t.TempDir())
	if err := LogBlock("writeguard", "rule=x"); err != nil {
		t.Fatal(err)
	}
	if e, _ := LastEntry(); e.Detail != "rule=x" {
		t.Errorf("a block with no armed switch before it is marked: %q", e.Detail)
	}
}
