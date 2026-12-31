package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// demandReadBackend is the real demand and class reads behind a fake lease and a free pool, so only
// the repair log decides the answer.
type demandReadBackend struct {
	fakeBackend
	live *claimToolAdmissionBackend
}

func (b *demandReadBackend) candidateClass() (deskkit.AdmissionClass, error) {
	return b.live.candidateClass()
}
func (b *demandReadBackend) reservedDemand() (map[string]int, string, error) {
	return b.live.reservedDemand()
}

// TestAdmissionUnreadRepair: the gate answers could-not-check, and names the file and line, for a
// repair row it cannot read. Skipping the row counted a waiting repair as no demand and let a fresh
// item take the slot kept for it.
//
// regression: #1923
func TestAdmissionUnreadRepair(t *testing.T) {
	restoreAdmission(t)
	t.Setenv(deskkit.RootsEnv, "")
	const rest = `"repair_schema":"repair-obligation-v1","state":"needs-assignment","blocker_kind":"implementation"}`
	for name, row := range map[string]string{
		"broken JSON":   `{"brief":"s/1","obligation_id":`,
		"no brief":      `{"obligation_id":"r1",` + rest,
		"no id":         `{"brief":"s/1",` + rest,
		"no schema":     `{"brief":"s/1","obligation_id":"r1","state":"needs-assignment","blocker_kind":"implementation"}`,
		"unknown state": `{"brief":"s/1","obligation_id":"r1","repair_schema":"repair-obligation-v1","state":"parked","blocker_kind":"implementation"}`,
		"unknown kind":  `{"brief":"s/1","obligation_id":"r1","repair_schema":"repair-obligation-v1","state":"needs-assignment","blocker_kind":"cosmic"}`,
		"bad lease":     `{"brief":"s/1","obligation_id":"r1","lease_ts":"noon",` + rest,
		"unread file":   "",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "docs", "streams", "repair-obligations.jsonl")
			want := path + " line 1"
			if row == "" { // a directory where the log should be cannot be read as a file
				want = path
				if err := os.MkdirAll(path, 0o700); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(row+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			scope := &fakeScope{width: 1, reserve: map[string]int{"rework": 1}}
			o := dispatchOpts{root: root, item: "s--2"}
			live := &claimToolAdmissionBackend{o: o, now: time.Now()}
			useBackend(t, &demandReadBackend{fakeBackend{scope: scope, owner: "A"}, live})

			_, err := enforceAdmission(o, dispatchPlan{}, "example-org/app", claimAuth{})
			if err == nil {
				t.Fatal("the fresh item was admitted past a repair the gate could not read")
			}
			if deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable || !strings.Contains(err.Error(), want) {
				t.Fatalf("want exit 6 naming %q, got %v", want, err)
			}
			if scope.leaseHeldBy != "" {
				t.Fatal("the lease was not released")
			}
			// The demand read stands on its own, whatever the class read answered first.
			if _, _, err := live.reservedDemand(); err == nil {
				t.Fatal("reservedDemand counted the unreadable log as no demand")
			}
		})
	}
}
