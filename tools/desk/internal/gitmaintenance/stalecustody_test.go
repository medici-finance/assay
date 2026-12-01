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

// Custody with no live owner stays a refusal: with lock files nobody holds, with
// only another refusing caller's shared locks, and with no lock files at all,
// none of which are then created.
//
// regression: #3863
func TestStaleCustodyStillRefuses(t *testing.T) {
	for _, tc := range []struct {
		name          string
		files, shared bool
	}{
		{"no lock files", false, false},
		{"free locks", true, false},
		{"another prober", true, true},
	} {
		for _, receipt := range []bool{false, true} {
			name := tc.name + " marker"
			if receipt {
				name = tc.name + " receipt"
			}
			t.Run(name, func(t *testing.T) {
				repo := fixtureRepo(t)
				requireNativeHooks(t, repo)
				common := filepath.Join(repo, ".git")
				if tc.files {
					for _, lock := range []string{lockName, tempRefLockName} {
						f, err := OpenLock(filepath.Join(common, lock))
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(func() { _ = f.Close() })
						if tc.shared {
							if err := deskkit.TryLockShared(f); err != nil {
								t.Fatal(err)
							}
							t.Cleanup(func() { _ = deskkit.UnlockFile(f) })
						}
					}
				}
				seedCustody(t, common, receipt)
				before := diskImage(t, repo)
				held, err := PreflightCustody(context.Background(), repo)
				want := "prior run process cleanup is unconfirmed"
				if receipt {
					want = errCleanupUnknown.Error()
				}
				if held != "" || err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("ownerless custody was not refused: held=%q err=%v", held, err)
				}
				if after := diskImage(t, repo); !reflect.DeepEqual(before, after) {
					t.Fatalf("refusal wrote: %v", snapshotChanges(before, after))
				}
				// A plan or apply must not run any task over it either.
				for _, dry := range []bool{false, true} {
					if tc.shared && !dry {
						continue // an exclusive taker correctly finds the prober's lock busy
					}
					report, err := Run(context.Background(), repo, Options{DryRun: dry})
					refused := err != nil && strings.Contains(err.Error(), "cleanup")
					planned := dry && receipt && err == nil && strings.Contains(report.Skipped, "operator confirmation")
					if (!refused && !planned) || report.After != nil {
						t.Fatalf("dry=%v ran over ownerless custody: %#v %v", dry, report, err)
					}
				}
			})
		}
	}
}

// An owner can release between the first read and the lock probe: the verdict
// must come from the second read, not the stale first one.
//
// regression: #3863
func TestReleasedOwnerIsReRead(t *testing.T) {
	repo := fixtureRepo(t)
	if err := os.WriteFile(filepath.Join(repo, ".git", lockName), nil, 0600); err != nil {
		t.Fatal(err)
	}
	reads := 0
	held, err := settleCustody(repo, func() error {
		if reads++; reads == 1 {
			return errCleanupUnknown
		}
		return nil
	})
	if held != "" || err != nil || reads != 2 {
		t.Fatalf("released owner: held=%q err=%v reads=%d", held, err, reads)
	}
}
