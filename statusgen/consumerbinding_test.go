package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// regression: #6099
// Like #8562, neither delivery has a Brief trailer or Verification-Table marker.
func TestVerifyrunConsumerBinding(t *testing.T) {
	ffHermeticGitEnv(t)
	slUnset(t, admittedRowInputs...)
	bin := buildStatusgenBinary(t)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Run("merge", func(t *testing.T) { checkConsumerBinding(t, false) })
	t.Run("squash", func(t *testing.T) { checkConsumerBinding(t, true) })
}

func checkConsumerBinding(t *testing.T, squash bool) {
	t.Helper()
	root := consumersFixture(t, []string{"web/fixed.go: fixed-here"}, map[string]string{"web/fixed.go": "before\n"})
	path := filepath.Join(root, derivedBrief)
	// A red from missing or wrongly expanded coordinates (exit 17) must
	// not be mistaken for the actual feature failing on the base (exit 1).
	const pins = `if test "$ASSAY_DELIVERY_SHA" != "$(git rev-parse origin/main^1)"; then exit 17; fi; ` +
		`if test "$ASSAY_DELIVERY_BASE_SHA" != "$(git rev-parse origin/main~2)"; then exit 17; fi; `
	// Exercise the pin checks on both trees independently. The compound
	// consumer command alone cannot tell a short circuit from a refusal.
	const change = pins + `grep -q delivered web/fixed.go`
	const check = change + ` && out=$(statusgen --root . --consumers --brief alpha/01 ` +
		`--delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA") && ` +
		`case "$out" in *'summary: 1 corroborated, 0 disproved, 0 unchecked, 0 brief(s) claiming nothing'*) ;; *) exit 1;; esac`
	brief := strings.Replace(readFileT(t, path), "regulatory: no", "regulatory: yes", 1)
	brief = strings.Replace(brief, "statusgen --consumers --brief alpha/01", check, 1)
	mustWrite(t, path, brief+"| 2 | `"+"grep -q delivered web/fixed.go"+"` | 0 |\n")
	mustGitInit(t, root)
	base := mustGitOut(t, root, "rev-parse", "HEAD")
	main := mustGitOut(t, root, "symbolic-ref", "--short", "HEAD")
	runGit(t, root, "checkout", "-qb", "side")
	mustWrite(t, filepath.Join(root, "web/fixed.go"), "delivered\n")
	mustGitCommitAll(t, root, "implementation")
	runGit(t, root, "checkout", "-q", main)
	if squash {
		runGit(t, root, "merge", "--squash", "-q", "side")
		mustGitCommitAll(t, root, "title-only squash")
	} else {
		runGit(t, root, "merge", "--no-ff", "-qm", "title-only merge", "side")
	}
	delivery := mustGitOut(t, root, "rev-parse", "HEAD")
	mustWrite(t, filepath.Join(root, "other"), "later\n")
	mustGitCommitAll(t, root, "unrelated main movement")
	runGit(t, root, "update-ref", remoteMainRef, "HEAD")
	args := []string{"--fail-first", "--dry-run", "--root", root, "--delivering-commit", delivery[:12], "--brief", path}
	assertBinding := func(t *testing.T) {
		t.Helper()
		res, out := captureVerifyrunOut(t, args)
		if res.code != verifyrunExitCouldNot || !strings.Contains(out, "row 1: pass (exit=0,") ||
			!strings.Contains(out, "row 1: unproven at base "+base[:12]) ||
			!strings.Contains(out, "row 2: fail-first — red at base "+base[:12]+", pass at head") ||
			!strings.Contains(out, "base="+base[:12]+" red rc=1 · head=") || !strings.Contains(out, "· delivering="+delivery[:12]) {
			t.Fatalf("want held compound result and independently pinned change, got %d\n%s", res.code, out)
		}
	}
	t.Run("from verified delivery", assertBinding)
	t.Run("admitted", func(t *testing.T) {
		admittedFixture(t, true)
		assertBinding(t)
	})
	t.Run("malformed admitted input", func(t *testing.T) {
		admittedFixture(t, true)
		t.Setenv("ASSAY_DELIVERY_SHA", "invalid-scrubbed-value")
		res, out := captureVerifyrunOut(t, args)
		if res.code != verifyrunExitCouldNot || !strings.Contains(out, "ASSAY_DELIVERY_SHA") || strings.Contains(out, "invalid-scrubbed-value") || strings.Contains(out, "row 1:") {
			t.Fatalf("want conflict before running admitted rows without echoing the input, got %d\n%s", res.code, out)
		}
	})
	t.Run("matching inherited pair", func(t *testing.T) {
		t.Setenv("ASSAY_DELIVERY_SHA", delivery)
		t.Setenv("ASSAY_DELIVERY_BASE_SHA", base)
		assertBinding(t)
	})
	for _, key := range []string{"ASSAY_DELIVERY_SHA", "ASSAY_DELIVERY_BASE_SHA"} {
		if _, ok := os.LookupEnv(key); ok {
			t.Errorf("delivery input %s leaked into caller", key)
		}
		t.Run("conflicting "+key, func(t *testing.T) {
			t.Setenv("ASSAY_DELIVERY_SHA", delivery)
			t.Setenv("ASSAY_DELIVERY_BASE_SHA", base)
			t.Setenv(key, mustGitOut(t, root, "rev-parse", "HEAD"))
			res, out := captureVerifyrunOut(t, args)
			if res.code != verifyrunExitCouldNot || !strings.Contains(out, key) || strings.Contains(out, "row 1:") {
				t.Fatalf("expected refusal before running rows on conflicting %s, got %d\n%s", key, res.code, out)
			}
		})
	}
}

// Pre-merge runs use the merge base and have no delivery to bind.
func TestVerifyrunConsumerBindingPreMerge(t *testing.T) {
	slUnset(t, admittedRowInputs...)
	root, _, prep, _, _, _, path := ffDeliveredRepo(t, false)
	gitRun(t, root, "update-ref", remoteMainRef, prep)
	const check = `if test -n "${ASSAY_DELIVERY_SHA+x}${ASSAY_DELIVERY_BASE_SHA+x}"; then exit 17; fi; grep -q new flag.txt`
	row := strings.Replace(ffDeliveredVerify, "grep -q new flag.txt", check, 1)
	mustWrite(t, path, ffBriefRaw("yes", row, ""))
	mustGitCommitAll(t, root, "pre-merge consumer")
	args := []string{"--fail-first", "--dry-run", "--root", root, "--brief", path}
	res, out := captureVerifyrunOut(t, args)
	if res.code != verifyrunExitCouldNot || !strings.Contains(out, "base="+prep[:12]+" unproven") || strings.Contains(out, "· delivering=") {
		t.Fatalf("want a held compound base without delivery coordinates, got %d\n%s", res.code, out)
	}
	for _, flag := range []string{"--delivering-commit", "--base"} {
		res, out := captureVerifyrunOut(t, append(args, flag+"="))
		if res.code != verifyrunExitUsageError || !strings.Contains(out, flag) || strings.Contains(out, "row 1:") {
			t.Errorf("empty %s must not choose the pre-merge comparison, got %d\n%s", flag, res.code, out)
		}
	}
}
