package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitmaintenance"
)

// A live coordinator's own active marker is held work, not abandoned custody.
//
// regression: #3863
func TestMaintenanceLiveOwnerHeld(t *testing.T) {
	for _, mode := range []string{"apply", "plan"} {
		t.Run(mode, func(t *testing.T) {
			work, calls := maintenanceFixture(t)
			common := filepath.Join(work, ".git")
			for _, name := range []string{"assay-maintenance.lock", "assay-maintenance-temprefs.lock"} {
				f, err := gitmaintenance.OpenLock(filepath.Join(common, name))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = f.Close() })
				if err := deskkit.TryLockExclusive(f); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = deskkit.UnlockFile(f) })
			}
			marker := filepath.Join(common, "assay-maintenance-active.json")
			if err := os.WriteFile(marker, []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"--repo", work}
			if mode == "apply" {
				args = append(args, "--apply")
			}
			r, err := maintenanceRun(t, args...)
			if err != nil || r.Status != "held" || maintenanceWrites(*calls) != 0 {
				t.Fatalf("live owner not reported as held: %v %+v", err, r)
			}
			if got, err := os.ReadFile(marker); err != nil || string(got) != "{}" {
				t.Fatal("held caller changed the owner's marker")
			}
			if st, err := os.Stat(filepath.Join(common, "assay-maintenance.lock")); err != nil || st.Size() != 0 {
				t.Fatal("held caller recorded an attempt")
			}
		})
	}
}
