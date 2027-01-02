//go:build darwin || linux

package cellcache

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func editReport(t *testing.T, p Policy, edit func(*Report)) {
	t.Helper()
	b, err := os.ReadFile(p.ReportPath())
	if err != nil {
		t.Fatal(err)
	}
	var r Report
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	edit(&r)
	if b, err = json.Marshal(r); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ReportPath(), b, 0600); err != nil {
		t.Fatal(err)
	}
}

// measuredAgo dates the recorded measurement d back.
func measuredAgo(d time.Duration) func(*Report) {
	return func(r *Report) { r.After.At = time.Now().Add(-d).UTC() }
}

// A dry run does not measure a cache again only because its measurement is old.
// It says how old the numbers are. A live pass measures.
func TestAdmitRecordedDryOld(t *testing.T) {
	p := warmed(t)
	editReport(t, p, measuredAgo(40*time.Minute))
	at := recordedAt(t, p)
	holdCacheLock(t, p)
	shortLockWait(t)
	calls := 0
	r, err := admitRecorded(p.Root, true, recordedEnv(&calls))
	if calls != 0 || err != nil || r.Outcome != "checked-clean" || !r.FromOld() || !r.DryRun || !r.After.At.Equal(at) ||
		*r.After.LogicalBytes != 100 || *r.After.AvailableBytes != bigFree {
		t.Fatalf("calls=%d: %+v %v", calls, r, err)
	}
	// The public entry point takes no lock for it either.
	if r, err = AdmitRecorded(p.Root, true); err != nil || !r.FromOld() {
		t.Fatalf("the dry run took the lock: %+v %v", r, err)
	}
	if !OnlyOld(p.Root) {
		t.Fatal("OnlyOld denies what the dry run answered")
	}
	if r, err = admitRecorded(p.Root, false, recordedEnv(&calls)); calls != 1 || err != nil || r.FromOld() {
		t.Fatalf("calls=%d: a live pass leaned on an old measurement: %+v %v", calls, r, err)
	}
	editReport(t, p, measuredAgo(time.Minute))
	if r, err = admitRecorded(p.Root, true, recordedEnv(&calls)); calls != 1 || err != nil || r.FromOld() || OnlyOld(p.Root) {
		t.Fatalf("calls=%d: a fresh measurement was called old: %+v %v", calls, r, err)
	}
}

// Whatever else is wrong with an old measurement, or with the cache now, is
// measured in a dry run too, and OnlyOld denies it.
func TestAdmitRecordedOldNotOnly(t *testing.T) {
	old := measuredAgo(40 * time.Minute)
	cases := []struct {
		name   string
		report func(*Report)
		setup  func(t *testing.T, p Policy)
		free   func(string) (uint64, error)
	}{
		{name: "size over three quarters", report: func(r *Report) {
			old(r)
			n := int64(admitBudget/4*3 + 1)
			r.After.LogicalBytes = &n
		}},
		{name: "no size", report: func(r *Report) { old(r); r.After.LogicalBytes = nil }},
		{name: "free space inside the margin", report: old, free: func(string) (uint64, error) { return admitBudget/4 - 1, nil }},
		{name: "free space unreadable", report: old, free: func(string) (uint64, error) { return 0, errors.New("denied") }},
		{name: "future-dated", report: measuredAgo(-time.Hour)},
		{name: "unstamped", report: func(r *Report) { r.After.At = time.Time{} }},
		{name: "last pass failed", report: func(r *Report) { old(r); r.Outcome = "could-not-check" }},
		{name: "last pass found pressure", report: func(r *Report) { old(r); r.Outcome = "storage-deferred" }},
		{name: "cut report", report: old, setup: func(t *testing.T, p Policy) {
			if err := os.Truncate(p.ReportPath(), 200); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "no report", report: old, setup: func(t *testing.T, p Policy) {
			if err := os.Remove(p.ReportPath()); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "unreadable report", report: old, setup: func(t *testing.T, p Policy) {
			if os.Getuid() == 0 {
				t.Skip("root reads every file")
			}
			if err := os.Chmod(p.ReportPath(), 0); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "top changed since", report: old, setup: func(t *testing.T, p Policy) {
			now := time.Now()
			if err := os.Chtimes(filepath.Join(p.Root, "build"), now, now); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := warmed(t)
			editReport(t, p, c.report)
			if c.setup != nil {
				c.setup(t, p)
			}
			calls := 0
			env := recordedEnv(&calls)
			if c.free != nil {
				env.free = c.free
			}
			r, err := admitRecorded(p.Root, true, env)
			if calls != 1 || err != nil || !strings.HasPrefix(r.Admission, "locked: ") {
				t.Errorf("calls=%d: answered without a measurement: %+v %v", calls, r, err)
			}
			if _, only := onlyOld(p.Root, false, env); only {
				t.Error("called only old")
			}
		})
	}
}

// Free space that was enough at the measurement and is not now is noticed.
func TestAdmitRecordedFreeSpaceFell(t *testing.T) {
	p := warmed(t)
	had := func(free uint64, floor uint64) Report {
		q := p
		q.Floor = floor
		return Report{Policy: q, After: Measurement{AvailableBytes: &free}}
	}
	const huge = uint64(1) << 62
	if !had(huge+admitBudget, huge).FreeSpaceFell() {
		t.Error("a file system far under the margin passes")
	}
	if had(huge, 0).FreeSpaceFell() {
		t.Error("a file system with enough space does not pass")
	}
	if had(huge, huge).FreeSpaceFell() {
		t.Error("space that was short at the measurement did not fall since")
	}
	never := had(math.MaxUint64, math.MaxUint64)
	never.Policy.Budget = math.MaxInt64
	if never.FreeSpaceFell() {
		t.Error("a floor no disk can meet reads as a change")
	}
	gone := had(huge, 0)
	gone.Policy.Root = filepath.Join(p.Root, "none")
	if !gone.FreeSpaceFell() {
		t.Error("space that cannot be read passes")
	}
}

// A reader without the lock finds a whole report at every moment, also while
// another sweep records one.
func TestAdmitRecordedReportNeverGone(t *testing.T) {
	p := warmed(t)
	stop, gone := make(chan struct{}), make(chan error, 1)
	go func() {
		defer close(gone)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if got, err := LoadMarkedPolicy(p.Root); err != nil || got == nil {
				gone <- fmt.Errorf("policy %+v: %w", got, err)
				return
			}
		}
	}()
	for range 50 {
		if _, err := Check(p, false); err != nil {
			t.Error(err)
		}
	}
	close(stop)
	if err := <-gone; err != nil {
		t.Fatal(err)
	}
}
