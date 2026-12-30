package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// TestOutcomeRecordOfRedRow: the closure gate of this tree's statusgen refuses a verified outcome
// record whose brief has a failed row, also where the board already says verified.
func TestOutcomeRecordOfRedRow(t *testing.T) {
	landedStatusgenOnPath(t)
	const command = "statusgen --root . --lint"
	oldClosure, oldLanded, oldGuard := verifiedClosureCheckFn, landedClosureFn, outcomeGuardFn
	t.Cleanup(func() { verifiedClosureCheckFn, landedClosureFn, outcomeGuardFn = oldClosure, oldLanded, oldGuard })
	cases := []struct {
		name, result string
		lands        bool
	}{
		{"passed", "pass", true},
		{"failed", "fail exit=1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, errbuf := setupFake(t)
			for _, line := range strings.Split(fixtureRoster, "\n") {
				if key, value, ok := strings.Cut(line, "="); ok && strings.HasPrefix(key, "ASSAY_") {
					t.Setenv(key, value)
				}
			}
			root, source, head, files := landedFixtureRow(t, false, command, func(string) string { return c.result })
			flGit(t, root, "update-ref", "refs/remotes/origin/main", head)
			f.commitSHAs = map[string]string{"main": head}
			for p, b := range files {
				f.setFile(p, b)
			}
			verifiedClosureCheckFn = verifiedClosureCheckAt
			landedClosureFn = landedClosureTree
			outcomeGuardFn = guardVerifiedOutcomes
			raw := "{\"ts\":\"2026-09-22T02:00:00Z\",\"brief\":\"vf/01\",\"outcome\":\"verified\",\"rows_passed\":1,\"rows_total\":1,\"sha\":\"" + source + "\"}\n"
			recordFile := writeRepoFile(t, "record.json", raw)
			f.writes = nil
			errbuf.Reset()
			code := run([]string{"example-org/tracker", "main", "--root", root, "--outcome-record", recordFile})
			if c.lands {
				if code != 0 || len(f.writes) != 1 || f.writes[0].ExpectedHead != head {
					t.Fatalf("want one pinned landing, got exit=%d writes=%+v: %s", code, f.writes, errbuf.String())
				}
				return
			}
			if code != deskkit.ExitRefused || len(f.writes) != 0 {
				t.Fatalf("want a refusal with no write, got exit=%d writes=%d: %s", code, len(f.writes), errbuf.String())
			}
		})
	}
}
