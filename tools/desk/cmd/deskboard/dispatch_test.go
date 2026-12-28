package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func dispatchHdrFixture() Header { return Header{AsOf: "2026-08-23T00:00:00Z"} }

func TestDispatchReceiptSelection(t *testing.T) {
	root := t.TempDir()
	t.Setenv(statusgenBinEnv, "diagnostic")
	dir := filepath.Join(root, "docs", "streams", "alpha")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "statusgen")
	script := `#!/bin/sh
case "$*" in
  "--next-up --root $3 --role-claims --consumer-receipts --forge")
    test "$RECEIPT_TEST" = live || exit 1
    echo '{"claimsKnown":true,"rows":[{"brief":"alpha/02","receiptDigest":"cr1-example"}],"handoffs":[{"producer":"alpha/01","consumer":"alpha/02","digest":"cr1-example"}]}';;
  "--next-up --root $3 --role-claims")
    echo '{"claimsKnown":true,"handoffs":[{"consumer":"alpha/02","reason":"receipt-unavailable-offline"}]}';;
  *) exit 2;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, front, offline string
		wantCall             bool
	}{
		{"prose", "", "", false},
		{"unbound", "handoffs: []", "no bound desk role", true},
		{"live", "handoffs: []", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "brief-01.md"), []byte("---\n"+tc.front+"\n---\nhandoffs:\n"), 0600); err != nil {
				t.Fatal(err)
			}
			called := false
			original := receiptEnvForDispatch
			t.Cleanup(func() { receiptEnvForDispatch = original })
			receiptEnvForDispatch = func(_, repo string) ([]string, string) {
				called = true
				if repo != "example/project" {
					t.Fatal(repo)
				}
				return []string{"RECEIPT_TEST=live"}, tc.offline
			}
			v, err := nextUpForRoot(bin, root, "example/project")
			if err != nil || called != tc.wantCall {
				t.Fatalf("called=%v err=%v", called, err)
			}
			r, err := mergeDispatch(dispatchHdrFixture(), "dispatch", []deskkit.RootConfig{{Repo: "example/project", Path: root}}, []dispatchView{v}, "v1", "example/project", "v1")
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Handoffs) != 1 || r.Handoffs[0].Repo != "example/project" || r.Handoffs[0].Next != tc.offline {
				t.Fatalf("handoff: %+v", r.Handoffs)
			}
			if tc.name == "live" {
				if len(r.Rows) != 1 || !strings.Contains(driveRowTags(r.Rows[0]), "receipt:cr1-example") {
					t.Fatalf("dispatch: %+v", r.Rows)
				}
			} else if len(r.Rows) != 0 {
				t.Fatal("held edge became work")
			}
		})
	}
}

// TestMergeDispatch_MergesAttributesAndSums: rows from two roots merge into one
// score-sorted queue; a view with an empty repo (assay's own tree carries no
// repo: frontmatter) inherits its configured repo; the held-back decomposition
// sums across roots; and a degraded root is collected. The population is
// `dispatch` (todo/in-progress), NEVER the awaiting-verification statuses.
func TestMergeDispatch_MergesAttributesAndSums(t *testing.T) {
	resolved := []deskkit.RootConfig{
		{Repo: "medici-finance/a", Path: "/roots/a"},
		{Repo: "medici-finance/b", Path: "/roots/b"},
		{Repo: "medici-finance/c", Path: "/roots/c"},
	}
	views := []dispatchView{
		{
			Repo: "", // no repo: frontmatter → inherits configured "medici-finance/a"
			Rows: []statusgenDispRow{
				{Brief: "s1/01", Stream: "s1", Status: "todo", Score: 1000},
			},
			Eligible: 3, Shown: 1, HeldByStreamCap: 2, ClaimsKnown: true,
		},
		{
			Repo: "medici-finance/b",
			Rows: []statusgenDispRow{
				{Brief: "s2/02", Stream: "s2", Status: "in-progress", Score: 3000},
			},
			Eligible: 2, Shown: 1, HeldBySpan: 1, ClaimsKnown: true,
		},
		{
			Repo:        "medici-finance/c",
			Rows:        []statusgenDispRow{{Brief: "s3/03", Stream: "s3", Status: "todo", Score: 4000}},
			ClaimsKnown: false, ClaimsReason: "origin unreachable",
		},
	}
	rep, err := mergeDispatch(dispatchHdrFixture(), "dispatch", resolved, views,
		"statusgen/v0.9.0", "medici-finance/a", "statusgen/v0.9.0")
	if err != nil {
		t.Fatalf("mergeDispatch: %v", err)
	}
	if len(rep.Rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(rep.Rows))
	}
	// Score-sorted: s2/02 (3000) before s1/01 (1000).
	if rep.Rows[0].Brief != "s2/02" || rep.Rows[1].Brief != "s1/01" {
		t.Errorf("rows not score-sorted: %+v", rep.Rows)
	}
	// Empty-repo view inherited the configured repo.
	if rep.Rows[1].Repo != "medici-finance/a" {
		t.Errorf("s1/01 repo = %q, want inherited medici-finance/a", rep.Rows[1].Repo)
	}
	if rep.Rows[0].Repo != "medici-finance/b" {
		t.Errorf("s2/02 repo = %q, want medici-finance/b", rep.Rows[0].Repo)
	}
	// Held-back decomposition sums across roots.
	if rep.Eligible != 5 || rep.Shown != 2 || rep.HeldByStreamCap != 2 || rep.HeldBySpan != 1 {
		t.Errorf("held-back sums wrong: eligible=%d shown=%d streamCap=%d span=%d",
			rep.Eligible, rep.Shown, rep.HeldByStreamCap, rep.HeldBySpan)
	}
	// The root whose claims were not read is named, and none of its rows is shown.
	if len(rep.ClaimsDegraded) != 1 || rep.ClaimsDegraded[0].Repo != "medici-finance/c" {
		t.Fatalf("claims-degraded not collected: %+v", rep.ClaimsDegraded)
	}
	if rep.ClaimsDegraded[0].Reason != "origin unreachable" {
		t.Errorf("degraded reason = %q", rep.ClaimsDegraded[0].Reason)
	}
	// Population distinguishes dispatch from awaiting.
	if rep.Population != populationDispatch {
		t.Errorf("population = %q, want %q", rep.Population, populationDispatch)
	}
	for _, s := range rep.PopulationStatuses {
		if s == "implemented" || s == "verified" {
			t.Errorf("dispatch population must not include awaiting statuses: %v", rep.PopulationStatuses)
		}
	}
}

// TestMergeDispatch_RepoMismatchFailsClosed: a root configured for X whose view
// declares a different repo Y is a fail-closed misattribution — never a silent
// re-home (the failure the cross-repo board exists to eliminate).
func TestMergeDispatch_RepoMismatchFailsClosed(t *testing.T) {
	resolved := []deskkit.RootConfig{{Repo: "medici-finance/a", Path: "/roots/a"}}
	views := []dispatchView{{Repo: "medici-finance/evil", ClaimsKnown: true}}
	_, err := mergeDispatch(dispatchHdrFixture(), "dispatch", resolved, views, "t", "medici-finance/a", "t")
	if err == nil {
		t.Fatal("expected fail-closed on repo mismatch, got nil")
	}
	if !strings.Contains(err.Error(), "not configured under") {
		t.Errorf("unexpected error: %v", err)
	}
}

// TestMergeDispatch_EmptyIsHonest: an all-empty board reports 0 shown / 0 eligible
// with no degraded roots — a genuinely drained queue, distinguishable in render
// from a throttled one via the held-back line.
func TestMergeDispatch_EmptyIsHonest(t *testing.T) {
	resolved := []deskkit.RootConfig{{Repo: "medici-finance/a", Path: "/roots/a"}}
	views := []dispatchView{{Repo: "medici-finance/a", ClaimsKnown: true}}
	rep, err := mergeDispatch(dispatchHdrFixture(), "dispatch", resolved, views, "t", "medici-finance/a", "t")
	if err != nil {
		t.Fatalf("mergeDispatch: %v", err)
	}
	if rep.Shown != 0 || rep.Eligible != 0 {
		t.Errorf("empty board: shown=%d eligible=%d, want 0/0", rep.Shown, rep.Eligible)
	}
	if len(rep.ClaimsDegraded) != 0 {
		t.Errorf("empty board should have no degraded roots: %+v", rep.ClaimsDegraded)
	}
}

// TestDispatchHeldBackLine_EmptyVsThrottled: requirement 3 — a genuinely drained
// queue and one held back by caps produce DIFFERENT lines, so "0 shown" is never a
// bare "drained".
func TestDispatchHeldBackLine_EmptyVsThrottled(t *testing.T) {
	if got := dispatchHeldBackLine(&dispatchReport{}); got != "0 held back" {
		t.Errorf("drained line = %q, want %q", got, "0 held back")
	}
	throttled := dispatchHeldBackLine(&dispatchReport{HeldByStreamCap: 3, HeldBySpan: 2, HeldByDriveCap: 1})
	for _, want := range []string{"3 by per-stream caps", "2 by the span-of-control cap", "1 by the drive anti-starvation floor"} {
		if !strings.Contains(throttled, want) {
			t.Errorf("throttled line %q missing %q", throttled, want)
		}
	}
}

// TestMergeDispatch_DriveWorkerFloorAcrossRoots: the drive worker-pool floor is one
// pool shared by every root, so the merge re-applies statusgen's reported
// driveWorkerCap against the SUM of in-flight drive work. Two roots each within
// their own headroom must still be cut to the shared headroom; non-drive rows are
// never withheld; a root whose in-flight count is unknown withholds every drive
// row; and a root set with no active drive is untouched.
func TestMergeDispatch_DriveWorkerFloorAcrossRoots(t *testing.T) {
	resolved := []deskkit.RootConfig{
		{Repo: "medici-finance/a", Path: "/roots/a"},
		{Repo: "medici-finance/b", Path: "/roots/b"},
	}
	driveRows := func(prefix string, n, base int) []statusgenDispRow {
		var rows []statusgenDispRow
		for i := 0; i < n; i++ {
			rows = append(rows, statusgenDispRow{Brief: prefix + "/0" + string(rune('1'+i)), Stream: prefix,
				Status: "todo", Score: base - i, DriveSlug: "d"})
		}
		return rows
	}
	build := func(unknownB string, capA, capB int) []dispatchView {
		a := driveRows("da", 3, 5000)
		a = append(a, statusgenDispRow{Brief: "fa/01", Stream: "fa", Status: "todo", Score: 100})
		b := driveRows("db", 3, 4000)
		return []dispatchView{
			{Rows: a, Eligible: 4, Shown: 4, ClaimsKnown: true, DriveWorkerCap: capA, DriveInFlight: 2},
			{Repo: "medici-finance/b", Rows: b, Eligible: 3, Shown: 3, ClaimsKnown: true,
				DriveWorkerCap: capB, DriveInFlight: 1, DriveWorkerUnknown: unknownB},
		}
	}
	count := func(rep *dispatchReport) (drive, other int) {
		for _, r := range rep.Rows {
			if r.DriveSlug != "" {
				drive++
			} else {
				other++
			}
		}
		return
	}

	t.Run("shared-headroom", func(t *testing.T) {
		rep, err := mergeDispatch(dispatchHdrFixture(), "dispatch", resolved, build("", 6, 6), "t", "medici-finance/a", "t")
		if err != nil {
			t.Fatal(err)
		}
		// cap 6 − (2+1) in flight = 3 drive rows across BOTH roots, highest score first.
		drive, other := count(rep)
		if drive != 3 || other != 1 {
			t.Fatalf("want 3 drive rows (shared headroom) + 1 non-drive, got drive=%d other=%d: %+v", drive, other, rep.Rows)
		}
		if rep.HeldByDriveWorkerCap != 3 || rep.DriveWorkerCap != 6 || rep.DriveInFlight != 3 {
			t.Fatalf("aggregate floor accounting wrong: held=%d cap=%d inFlight=%d", rep.HeldByDriveWorkerCap, rep.DriveWorkerCap, rep.DriveInFlight)
		}
		for _, r := range rep.Rows {
			if r.DriveSlug != "" && !strings.HasPrefix(r.Brief, "da/") {
				t.Fatalf("the headroom must go to the highest-scored drive rows (root a), got %s", r.Brief)
			}
		}
		if rep.Shown != len(rep.Rows) {
			t.Fatalf("shown %d must equal len(rows) %d", rep.Shown, len(rep.Rows))
		}
		if line := dispatchHeldBackLine(rep); !strings.Contains(line, "3 by the drive worker floor") {
			t.Fatalf("held-back line must name the drive worker floor: %q", line)
		}
	})

	t.Run("unknown-in-flight-withholds-every-drive-row", func(t *testing.T) {
		rep, err := mergeDispatch(dispatchHdrFixture(), "dispatch", resolved, build("claims unread", 6, 6), "t", "medici-finance/a", "t")
		if err != nil {
			t.Fatal(err)
		}
		drive, other := count(rep)
		if drive != 0 || other != 1 || len(rep.DriveWorkerUnknown) != 1 {
			t.Fatalf("unknown in-flight must withhold every drive row and name the root: drive=%d other=%d unknown=%+v", drive, other, rep.DriveWorkerUnknown)
		}
	})

	t.Run("no-active-drive-is-untouched", func(t *testing.T) {
		rep, err := mergeDispatch(dispatchHdrFixture(), "dispatch", resolved, build("", 0, 0), "t", "medici-finance/a", "t")
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Rows) != 7 || rep.HeldByDriveWorkerCap != 0 {
			t.Fatalf("with no root reporting a drive the queue is unchanged: rows=%d held=%d", len(rep.Rows), rep.HeldByDriveWorkerCap)
		}
	})
}

// TestMergeDispatch_CriticalFirst: the cross-root merge keeps statusgen's
// lexicographic (criticalTier, score) order. A critical-tier row from one root
// must sort ahead of higher-scored routine rows from another root, and so take
// the shared drive worker headroom first — a routine drive (surge included) may
// never out-score a critical row out of the floor. Here root a offers 6 routine
// drive rows scored 5000..4995 and root b one critical drive row scored 3000 plus
// one critical non-drive row scored 2000; the cap is 6 with nothing in flight.
func TestMergeDispatch_CriticalFirst(t *testing.T) {
	resolved := []deskkit.RootConfig{
		{Repo: "medici-finance/a", Path: "/roots/a"},
		{Repo: "medici-finance/b", Path: "/roots/b"},
	}
	var a []statusgenDispRow
	for i := 0; i < 6; i++ {
		a = append(a, statusgenDispRow{Brief: "da/0" + string(rune('1'+i)), Stream: "da",
			Status: "todo", Score: 5000 - i, DriveSlug: "d"})
	}
	b := []statusgenDispRow{
		{Brief: "db/01", Stream: "db", Status: "todo", Score: 3000, DriveSlug: "d", CriticalArm: "high-unblocks"},
		{Brief: "fb/01", Stream: "fb", Status: "todo", Score: 2000, CriticalArm: "high-unblocks"},
	}
	views := []dispatchView{
		{Rows: a, Eligible: 6, Shown: 6, ClaimsKnown: true, DriveWorkerCap: 6},
		{Repo: "medici-finance/b", Rows: b, Eligible: 2, Shown: 2, ClaimsKnown: true, DriveWorkerCap: 6},
	}
	rep, err := mergeDispatch(dispatchHdrFixture(), "dispatch", resolved, views, "t", "medici-finance/a", "t")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) < 2 || rep.Rows[0].Brief != "db/01" || rep.Rows[1].Brief != "fb/01" {
		t.Fatalf("critical rows must lead the merged queue (db/01, fb/01), got %+v", rep.Rows)
	}
	for _, r := range rep.Rows {
		if r.Brief == "da/06" {
			t.Fatalf("the lowest-scored routine drive row must be the one withheld, got %+v", rep.Rows)
		}
	}
	if rep.HeldByDriveWorkerCap != 1 || len(rep.Rows) != 7 {
		t.Fatalf("want 7 rows offered, 1 withheld by the floor: rows=%d held=%d", len(rep.Rows), rep.HeldByDriveWorkerCap)
	}
	if got := driveRowTags(rep.Rows[0]); got != "  critical:high-unblocks  drive:d" {
		t.Fatalf("a critical drive row must render both tags, got %q", got)
	}
	if got := driveRowTags(dispatchRow{Brief: "x/01", Score: 1}); got != "" {
		t.Fatalf("a row with no drive and no critical arm must render no tag, got %q", got)
	}
}

func TestBoardReceiptCredential(t *testing.T) {
	root := t.TempDir()
	stream := filepath.Join(root, "docs", "streams", "example")
	if err := os.MkdirAll(stream, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stream, "brief-01.md"), []byte("---\nhandoffs: []\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(root, "statusgen")
	shim := filepath.Join(root, "shim")
	const reader = `#!/bin/sh
test "$*" = "--next-up --root $3 --role-claims --consumer-receipts --forge" || exit 2
test "$GH_TOKEN" = fixture-role || exit 3
echo '{"claimsKnown": true}'
`
	if err := os.WriteFile(installed, []byte(reader), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shim, []byte("#!/bin/sh\nexit 9\n"), 0700); err != nil {
		t.Fatal(err)
	}
	lookup, role, mint := installedReceiptTool, sessionRoleFn, mintTokenFn
	t.Cleanup(func() { installedReceiptTool, sessionRoleFn, mintTokenFn = lookup, role, mint })
	installedReceiptTool = func(name string) (string, error) {
		if name != "statusgen" {
			t.Fatal(name)
		}
		return installed, nil
	}
	sessionRoleFn = func(string) (string, string, error) { return "worker", "fixture", nil }
	calls := 0
	mintTokenFn = func(role, repo string) (string, string, error) {
		if role != "worker" || repo != "example/project" {
			t.Fatal("unexpected role or repo")
		}
		calls++
		return "fixture-role", "", nil
	}
	t.Setenv(statusgenBinEnv, "")
	t.Setenv("GH_TOKEN", "ambient")
	t.Setenv("GH_HOST", "example.invalid")
	t.Setenv("GITHUB_TOKEN", "ambient")
	t.Setenv("GH_ENTERPRISE_TOKEN", "ambient")
	t.Setenv("ASSAY_ROLE_SECRET_DB", "unused")
	t.Setenv("BASH_ENV", "unused")
	t.Run("override", func(t *testing.T) {
		t.Setenv(statusgenBinEnv, shim)
		before := calls
		if env, why := boardReceiptEnv(shim, "example/project"); env != nil || why == "" || calls != before {
			t.Fatal("diagnostic override reached credential mint")
		}
	})
	t.Run("environment", func(t *testing.T) {
		env, why := boardReceiptEnv(installed, "example/project")
		if why != "" {
			t.Fatal(why)
		}
		want := map[string]string{"PATH": deskkit.DeskPath, "GH_TOKEN": "fixture-role", "GH_HOST": "github.com"}
		for _, pair := range env {
			key, value, _ := strings.Cut(pair, "=")
			if strings.HasPrefix(key, "GH_") || strings.HasPrefix(key, "GITHUB_") || key == "PATH" || key == "BASH_ENV" || key == "ASSAY_ROLE_SECRET_DB" {
				if expected, ok := want[key]; !ok || expected != value {
					t.Fatalf("unexpected or duplicate variable %s", key)
				}
				delete(want, key)
			}
		}
		if len(want) > 0 {
			t.Fatal("missing reader environment")
		}
	})
	t.Run("cell", func(t *testing.T) {
		before := calls
		v, err := nextUpForRoot(shim, root, "example/project")
		if err != nil || !v.ClaimsKnown || calls != before+1 {
			t.Fatalf("installed reader was not used: %v", err)
		}
	})
}
