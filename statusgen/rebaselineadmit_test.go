package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// regression: #8881
// TestRebaselineCrossRepoRefused: this change defines no cross-repository
// admission of its own. A re-baseline record on a cross-repository (version 2)
// run, or with --in-container or --check, refuses before any row runs, and the
// Re-Baseline line carries no coordinate beyond commit= and approval=, so no
// home can be named outside the tracking repository.
func TestRebaselineCrossRepoRefused(t *testing.T) {
	const (
		vt = "Verification-Table: delivery=1111111111111111111111111111111111111111 base=2222222222222222222222222222222222222222 original=2222222222222222222222222222222222222222"
		rb = "Re-Baseline: commit=3333333333333333333333333333333333333333 approval=https://github.com/example-org/tracking/issues/4#issuecomment-5"
	)
	if transition, why := acceptanceRecordKind(vt + "\n" + rb); why != "" || !transition {
		t.Fatalf("re-baseline record kind %v %q", transition, why)
	}
	for _, extra := range []string{" home=example-org/deliverable", " repo=example-org/other"} {
		if _, why := acceptanceRecordKind(vt + "\n" + rb + extra); why == "" {
			t.Fatalf("extra coordinate admitted: %q", extra)
		}
	}

	fx, tracking := newCrossRepoFixture(t)
	t.Setenv("DESK_LOOP", "")
	clock := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	savedNow := nowFunc
	nowFunc = func() time.Time { return clock }
	t.Cleanup(func() { nowFunc = savedNow })
	putFile(t, fx.check, crossCheck(t, crossBinding(t, fx), tracking, fx.home))
	if res, stderr := captureVerifyrun(t, []string{"--open-bracket", "--root", fx.home, "--brief", fx.brief, "--out", fx.receipt}); res.code != verifyrunExitPass {
		t.Fatalf("open: exit %d stderr %q", res.code, stderr)
	}
	record := filepath.Join(t.TempDir(), "record.txt")
	putFile(t, record, vt+"\n"+rb+"\n")
	for name, args := range map[string][]string{
		"cross-repo":   append(fx.runArgs(), "--acceptance-record", record),
		"in-container": {"--root", fx.home, "--brief", fx.brief, "--acceptance-record", record, "--in-container"},
		"check":        {"--root", fx.home, "--brief", fx.brief, "--acceptance-record", record, "--check"},
	} {
		res, diag := captureVerifyrun(t, args)
		want := "requires host execution and same-repository admission"
		if name == "cross-repo" {
			// The container lane refuses a record its receipt did not plan.
			want = "container acceptance refused; no row ran"
		}
		if res.code == verifyrunExitPass || !strings.Contains(diag, want) {
			t.Fatalf("%s: re-baseline record admitted: %d %s", name, res.code, diag)
		}
		if _, err := os.Stat(fx.marker); err == nil {
			t.Fatalf("%s: a row ran under a refused record", name)
		}
	}
}
