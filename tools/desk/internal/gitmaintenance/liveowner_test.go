package gitmaintenance

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// holdLock takes one coordinator lock exclusively, as a live owner does.
func holdLock(t *testing.T, path string) {
	t.Helper()
	f, err := OpenLock(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if err := deskkit.TryLockExclusive(f); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deskkit.UnlockFile(f) })
}

// seedCustody writes what an owner leaves on disk while it works, or after it dies.
func seedCustody(t *testing.T, common string, receipt bool) {
	t.Helper()
	path, body := filepath.Join(common, activeName), `{"version":1,"started_at":"2000-01-01T00:00:00Z"}`
	if receipt {
		key := strings.Repeat("ab", 16)
		dir := filepath.Join(common, "assay-maintenance", "temporary-refs")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path = filepath.Join(dir, key+".json")
		body = `{"version":1,"owner":"deskmerge","ref":"refs/deskmerge/tmp/` + key + `","complete":true,"cleanup_pending":true}`
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

// A caller beside a live owner sees that owner's own marker or pending receipt.
// It must report the owner, not call that custody a prior run's.
//
// regression: #3863
func TestLiveOwnerCustodyHeld(t *testing.T) {
	for _, tc := range []struct {
		name, skipped string
		receipt       bool
		locks         []string
	}{
		{"run marker", "another coordinator is running", false, []string{lockName, tempRefLockName}},
		{"cleanup receipt", "another temporary reference cleanup is running", true, []string{tempRefLockName}},
	} {
		for _, dry := range []bool{false, true} {
			name := tc.name + " apply"
			if dry {
				name = tc.name + " dry"
			}
			t.Run(name, func(t *testing.T) {
				repo := fixtureRepo(t)
				requireNativeHooks(t, repo)
				common := filepath.Join(repo, ".git")
				var held []string
				for _, lock := range tc.locks {
					held = append(held, filepath.Join(common, lock))
					holdLock(t, held[len(held)-1])
				}
				seedCustody(t, common, tc.receipt)
				before := diskImageHolding(t, repo, held...)
				report, err := Run(context.Background(), repo, Options{DryRun: dry})
				if err != nil || report.Skipped != tc.skipped || len(report.Tasks) != 0 || report.After != nil {
					t.Fatalf("live owner's custody was not reported as held: %#v %v", report, err)
				}
				if after := diskImageHolding(t, repo, held...); !reflect.DeepEqual(before, after) {
					t.Fatalf("held caller wrote: %v", snapshotChanges(before, after))
				}
			})
		}
	}
}
