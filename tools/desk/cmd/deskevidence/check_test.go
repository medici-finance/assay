package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// checkFixture is a legacy-shape verify-fail record the landing accepts, with overlay applied
// over it (a nil value drops the key).
func checkFixture(t *testing.T, sha string, overlay map[string]any) string {
	t.Helper()
	m := map[string]any{
		"ts": "2026-09-07T02:00:00Z", "brief": "example-stream/14", "outcome": "verify-fail",
		"sha": sha, "blocker_kind": "implementation", "blocker_ref": "#7",
		"prs": []any{}, "prs_unknown_reason": "no-pr-delivery", "verifier_tier": "strong",
		"started": "2026-09-07T01:00:00Z", "finished": "2026-09-07T01:30:00Z",
		"rows_passed": 0, "rows_total": 1, "row_results": []any{map[string]any{"row": 1, "result": "fail"}}, "rows": []any{1},
	}
	for k, v := range overlay {
		if v == nil {
			delete(m, k)
			continue
		}
		m[k] = v
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func attempt(n int, disposition, reason, start, finish string, rows int) map[string]any {
	a := map[string]any{"attempt": n, "disposition": disposition, "rows_run": rows,
		"started": "2026-09-07T" + start + "Z", "finished": "2026-09-07T" + finish + "Z"}
	if reason != "" {
		a["reason"] = reason
	}
	return a
}

// checkLandingHarness runs the real receipt derivation, so a legacy-shape record is judged by
// the landing's late gates exactly as in production.
func checkLandingHarness(t *testing.T) (f *fakeForge, errBuf *bytes.Buffer, root, sha string) {
	t.Helper()
	f, errBuf = setupFake(t)
	outcomeReceiptFn = deriveOutcomeReceipt
	root, sha = receiptGitRoot(t)
	verifierEvidenceAdmissionFn = func(_, _, target string, _ deskkit.Forge) (deskkit.VerifierReceipt, error) {
		r := stubAdmittedReceipt(target)
		r.Binding.Source = sha
		return r, nil
	}
	f.setFile(receiptBriefPath, briefWithFiles("foo/bar.go"))
	return f, errBuf, root, sha
}

func refusalLine(s string) string {
	i := strings.Index(s, "deskevidence: refused:")
	if i < 0 {
		return ""
	}
	line, _, _ := strings.Cut(s[i:], "\n")
	return line
}

// regression: #8548
func TestCheckRefusesAsLanding(t *testing.T) {
	one := func(a ...map[string]any) []any {
		out := []any{}
		for _, m := range a {
			out = append(out, m)
		}
		return out
	}
	cases := []struct {
		name, want string
		set        map[string]any
	}{
		{"empty blocker_kind", `blocker_kind ""`, map[string]any{"blocker_kind": ""}},
		{"blocker_ref prose", "blocker_ref", map[string]any{"blocker_ref": "to file"}},
		{"ts not RFC3339", "RFC3339", map[string]any{"ts": "2026-09-07 02:00"}},
		{"record window", "record-window", map[string]any{"attempts": one(
			attempt(1, "uncredited", "not-credited", "00:10:00", "00:20:00", 1))}},
		{"overlap", "rule overlap", map[string]any{"attempts": one(
			attempt(1, "discarded", "superseded", "01:00:00", "01:20:00", 1),
			attempt(2, "uncredited", "not-credited", "01:10:00", "01:30:00", 1))}},
		{"rows_run", "rows-run", map[string]any{"attempts": one(
			attempt(1, "uncredited", "not-credited", "01:00:00", "01:30:00", 5))}},
		{"verified ends credited", "verified-ends-credited", map[string]any{"outcome": "verified",
			"rows_passed": 1, "rows": nil, "row_results": []any{map[string]any{"row": 1, "result": "pass"}},
			"attempts": one(attempt(1, "uncredited", "not-credited", "01:00:00", "01:30:00", 1))}},
		{"row result word", "result", map[string]any{"row_results": []any{map[string]any{"row": 1, "result": "ok"}}}},
		{"row_results without total", "rows_total", map[string]any{"rows_total": nil, "rows_passed": nil}},
		{"rows_passed over non-held", "rows_passed", map[string]any{"rows_passed": 1}},
		{"legacy without prs", "prs", map[string]any{"prs": nil, "prs_unknown_reason": nil}},
		{"legacy without tier", "verifier_tier", map[string]any{"verifier_tier": nil}},
		{"wake-v1 without prs", "prs", map[string]any{"wake_schema": deskkit.SchemaWakeV1, "receipt_id": "r1",
			"wake_predicate": "explicit-recheck-with-reason", "recheck_reason": "x",
			"repo": "example-org/tracker", "verifier": "example-verifier-app[bot]",
			"prs": nil, "prs_unknown_reason": nil}},
		{"wake-v1 blocker_ref prose", "blocker_ref", map[string]any{"wake_schema": deskkit.SchemaWakeV1,
			"receipt_id": "r1", "wake_predicate": "explicit-recheck-with-reason", "recheck_reason": "x",
			"repo": "example-org/tracker", "verifier": "example-verifier-app[bot]",
			"blocker_ref": "to file"}},
		// regression: #5112 — the planner reads both fields before it honours a recheck.
		{"recheck without repo", "refused: repo", map[string]any{"wake_schema": deskkit.SchemaWakeV1,
			"receipt_id": "r1", "wake_predicate": "explicit-recheck-with-reason", "recheck_reason": "x",
			"verifier": "example-verifier-app[bot]"}},
		{"recheck with blank repo", "refused: repo", map[string]any{"wake_schema": deskkit.SchemaWakeV1,
			"receipt_id": "r1", "wake_predicate": "explicit-recheck-with-reason", "recheck_reason": "x",
			"repo": "  ", "verifier": "example-verifier-app[bot]"}},
		{"recheck without verifier", "refused: verifier", map[string]any{"wake_schema": deskkit.SchemaWakeV1,
			"receipt_id": "r1", "wake_predicate": "explicit-recheck-with-reason", "recheck_reason": "x",
			"repo": "example-org/tracker"}},
		{"short sha", "full Evidence commit SHA", map[string]any{"sha": "abcdef12",
			"wake_schema": deskkit.SchemaWakeV1, "receipt_id": "r1",
			"wake_predicate": "explicit-recheck-with-reason", "recheck_reason": "x",
			"repo": "example-org/tracker", "verifier": "example-verifier-app[bot]"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, errBuf, root, sha := checkLandingHarness(t)
			// The landing binds a supplied receipt to landed Evidence; restore that rule.
			outcomeEvidenceBindingFn = func(_ string, _ deskkit.Forge, _ deskkit.ForgeRepo, _ string, _ deskkit.VerifierReceipt, s string) error {
				return checkEvidenceSHA(s)
			}
			rec := writeRepoFile(t, "record.json", checkFixture(t, sha, tc.set)+"\n")

			if code := run([]string{"check", rec}); code != deskkit.ExitRefused {
				t.Fatalf("check exit = %d, want %d (stderr %q)", code, deskkit.ExitRefused, errBuf.String())
			}
			checked := refusalLine(errBuf.String())
			if !strings.Contains(checked, tc.want) {
				t.Fatalf("check refusal %q does not name %q", checked, tc.want)
			}

			errBuf.Reset()
			code := run([]string{"example-org/tracker", "main", "--outcome-record", rec, "--root", root})
			if code != deskkit.ExitRefused {
				t.Fatalf("landing exit = %d, want %d (stderr %q)", code, deskkit.ExitRefused, errBuf.String())
			}
			if landed := refusalLine(errBuf.String()); landed != checked {
				t.Fatalf("check and landing disagree:\n check   %q\n landing %q", checked, landed)
			}
			if f.putCalls != 0 {
				t.Fatalf("a refusal wrote %d times", f.putCalls)
			}
		})
	}
}

// regression: #8548
func TestCheckPassesOffline(t *testing.T) {
	_, errBuf := setupFake(t)
	var out bytes.Buffer
	stdout = &out
	mintTokenFn = func(string) (deskkit.RoleCredential, error) {
		t.Fatal("check asked for a credential")
		return deskkit.RoleCredential{}, nil
	}
	forgeForFn = func(string, string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		t.Fatal("check reached for the forge")
		return nil, deskkit.ForgeRepo{}, nil
	}
	verifierEvidenceAdmissionFn = func(string, string, string, deskkit.Forge) (deskkit.VerifierReceipt, error) {
		t.Fatal("check asked for admission")
		return deskkit.VerifierReceipt{}, nil
	}

	full := writeRepoFile(t, "full.json", checkFixture(t, strings.Repeat("a", 40), nil)+"\n")
	if code := run([]string{"check", full}); code != deskkit.ExitOK {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, errBuf.String())
	}
	if got := out.String(); !strings.Contains(got, "not a landing verdict") || !strings.Contains(got, "not checked") ||
		strings.Contains(got, "owed:") {
		t.Fatalf("output = %q", got)
	}

	out.Reset()
	noSHA := writeRepoFile(t, "nosha.json", checkFixture(t, "", map[string]any{"sha": nil})+"\n")
	if code := run([]string{"check", noSHA}); code != deskkit.ExitOK {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, errBuf.String())
	}
	if got := out.String(); !strings.Contains(got, "owed: sha is absent") {
		t.Fatalf("output = %q, want the sha named as owed", got)
	}

	if code := run([]string{"check", full + ".absent"}); code != deskkit.ExitUnverifiable {
		t.Fatalf("unreadable record: exit = %d, want %d", code, deskkit.ExitUnverifiable)
	}
	if code := run([]string{"check"}); code != deskkit.ExitRefused {
		t.Fatalf("no record: exit = %d, want %d", code, deskkit.ExitRefused)
	}
	if code := run([]string{"check", "--help"}); code != deskkit.ExitOK {
		t.Fatalf("help: exit = %d, want 0", code)
	}
}

// The table's base record lands, so each refusal above is its overlay's doing.
// regression: #8548
func TestCheckFixtureLands(t *testing.T) {
	f, errBuf, root, sha := checkLandingHarness(t)
	rec := writeRepoFile(t, "record.json", checkFixture(t, sha, nil)+"\n")
	if code := run([]string{"check", rec}); code != deskkit.ExitOK {
		t.Fatalf("check exit = %d (stderr %q)", code, errBuf.String())
	}
	code := run([]string{"example-org/tracker", "main", "--outcome-record", rec, "--root", root})
	if code != deskkit.ExitOK || len(f.writes) != 1 {
		t.Fatalf("landing exit = %d, writes = %d (stderr %q)", code, len(f.writes), errBuf.String())
	}
}
