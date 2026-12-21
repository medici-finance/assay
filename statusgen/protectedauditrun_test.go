package main

import (
	"errors"
	"strings"
	"testing"
)

// `verifyrun --check` is an audit: on a protected table (a
// Verification-Table marker) it reads the latest run whatever its verdict and
// reports its rows the way it does for an ordinary table. The closure verbs
// and the verified flip keep reading the latest strict PASS run only, so a
// FAIL or BLOCKED latest run is still refused there (#9248).

// paFailRun is the latest entry of an hpFixture record whose row 2 failed.
func paFailRun(rows, extra string) string {
	return strings.Replace(rows, "| `false` | pass exit=1 |", "| `false` | fail exit=0 |", 1) +
		extra + "\n**VERIFY: FAIL** — row 2 failed.\n"
}

// paBlockedRun is the latest entry of an hpFixture record whose row 2 could
// not run.
func paBlockedRun(rows, extra string) string {
	return strings.Replace(rows, "| `false` | pass exit=1 |", "| `false` | could-not-check exit=-1 |", 1) +
		extra + "\n**VERIFY: BLOCKED** — row 2 could not run.\n"
}

// TestProtectedCheckNonPassRun: the audit reports per-row lines and totals
// for a protected record whose latest run is FAIL or BLOCKED, with the exit
// an ordinary table gets for the same rows.
// regression: #9248
func TestProtectedCheckNonPassRun(t *testing.T) {
	for name, c := range map[string]struct {
		latest func(rows, extra string) string
		code   int
		rows   []string
		total  string
	}{
		"fail": {
			latest: paFailRun,
			code:   verifyrunExitFail,
			rows:   []string{"row 1: pass", "row 2: fail"},
			total:  ": 1 pass, 1 fail, 0 could-not-run/missing (of 2 Verify rows)",
		},
		"blocked": {
			latest: paBlockedRun,
			code:   verifyrunExitCouldNot,
			rows:   []string{"row 1: pass", "row 2: could-not-run"},
			total:  ": 1 pass, 0 fail, 1 could-not-run/missing (of 2 Verify rows)",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, path, _, evidence, _ := hpFixture(t, c.latest)
			if !hasProtectedTableMarker(evidence) {
				t.Fatal("fixture carries no protected marker")
			}
			res, out := captureVerifyrunOut(t, []string{"--check", "--brief", path})
			if strings.Contains(out, "refused") {
				t.Fatalf("the audit refused a non-PASS protected run: %s", out)
			}
			for _, want := range append(c.rows, c.total) {
				if !strings.Contains(out, want) {
					t.Errorf("audit output lacks %q:\n%s", want, out)
				}
			}
			if res.code != c.code {
				t.Errorf("exit = %d, want %d:\n%s", res.code, c.code, out)
			}
		})
	}
}

// TestProtectedAllPassExit: a protected run whose rows all passed but whose
// verdict is not PASS never exits 0. FAIL exits 1, a recorded failure;
// BLOCKED exits 2, could-not-run, as docs/brief-rules.md defines the codes.
// The rows and totals still print.
// regression: #9248
func TestProtectedAllPassExit(t *testing.T) {
	for word, code := range map[string]int{"FAIL": verifyrunExitFail, "BLOCKED": verifyrunExitCouldNot} {
		t.Run(word, func(t *testing.T) {
			_, _, path, _, _, _ := hpFixture(t, func(rows, extra string) string {
				return rows + extra + "\n**VERIFY: " + word + "** — every row passed.\n"
			})
			res, out := captureVerifyrunOut(t, []string{"--check", "--brief", path})
			for _, want := range []string{"row 1: pass", "row 2: pass", ": 2 pass, 0 fail, 0 could-not-run/missing", "records VERIFY: " + word + " although every row passed"} {
				if !strings.Contains(out, want) {
					t.Errorf("audit output lacks %q:\n%s", want, out)
				}
			}
			if res.code != code {
				t.Errorf("exit = %d, want %d:\n%s", res.code, code, out)
			}
		})
	}
}

// TestAuditRunRefusalWording: a reader refusal that already says "latest
// PASS run" is reworded without doubling "run".
// regression: #9248
func TestAuditRunRefusalWording(t *testing.T) {
	for in, want := range map[string]string{
		"runner mismatch: the latest PASS run reads <login> @ <sha> but did not read as one run": "runner mismatch: the latest FAIL run reads <login> @ <sha> but did not read as one run",
		"bad date: the latest PASS is after today":                                               "bad date: the latest FAIL run is after today",
	} {
		if got := auditRunRefusal(errors.New(in), "FAIL").Error(); got != want {
			t.Errorf("auditRunRefusal(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestProtectedNonPassStillRefused: the closure audit and the verified flip
// keep the PASS-only rule for the same records the audit now reads.
// regression: #9248
func TestProtectedNonPassStillRefused(t *testing.T) {
	for name, latest := range map[string]func(rows, extra string) string{
		"fail":    paFailRun,
		"blocked": paBlockedRun,
	} {
		t.Run(name, func(t *testing.T) {
			root, _, path, verify, evidence, delivery := hpFixture(t, latest)
			if _, refusal := closureWitnesses(verify, evidence, path); !strings.Contains(refusal, "not PASS") {
				t.Errorf("closure audit refusal = %q, want the PASS-only verdict refusal", refusal)
			}
			code, out, diag := runVF(t, root, "--sha", delivery)
			if code != verifyflipExitRefused || !strings.Contains(diag, "verdict mismatch") {
				t.Errorf("flip code=%d, want a verdict-mismatch refusal; out=%s diag=%s", code, out, diag)
			}
		})
	}
}

// TestProtectedCheckPassUnchanged: a PASS latest run is read by the flip's
// own selector, so a protected record whose latest PASS is not the strict
// bold marker is still refused by the audit.
// regression: #9248
func TestProtectedCheckPassUnchanged(t *testing.T) {
	_, _, path, _, _, _ := hpFixture(t, func(rows, extra string) string {
		return rows + extra + "\nVERIFY: PASS — both rows green.\n"
	})
	res, out := captureVerifyrunOut(t, []string{"--check", "--brief", path})
	if res.code != verifyrunExitCouldNot || !strings.Contains(out, "refused") || !strings.Contains(out, "non-strict PASS") {
		t.Errorf("exit = %d, want the non-strict PASS refusal:\n%s", res.code, out)
	}
}
