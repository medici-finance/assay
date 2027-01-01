package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The two filing caps ask the ledger only for the rows they may count. Both must decide as they
// would on every row of it: same count, same free time, same refusal of a date they cannot read.
func TestFilingCapsDecideAsOnTheWholeLedger(t *testing.T) {
	withEnv(t)
	dir := filepath.Join(os.Getenv("HOME"), ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now, window := time.Now(), time.Hour
	pr := prRef{Repo: allowedRepo, N: 7}
	outcomes := map[string]int{}
	for seed := int64(0); seed < 300; seed++ {
		g := rand.New(rand.NewSource(seed))
		pick := func(of ...string) string { return of[g.Intn(len(of))] }
		var b strings.Builder
		for range g.Intn(40) {
			e := deskkit.Entry{
				TS:   now.Add(-time.Duration(g.Intn(150)) * time.Minute).UTC().Format(time.RFC3339),
				Tool: pick("deskfile", "deskfile", "deskfile", "deskfile.test", "deskpost"), Verb: pick("new", "new", boundVerb, boundVerb, "attach"),
				Repo: pick(allowedRepo, allowedRepo, "example-org/other"), SessionTag: pick("me", "me", "you", `m"e`),
				Result: pick(deskkit.ResultOK, deskkit.ResultOK, deskkit.ResultRefused, deskkit.ResultUnverifiable),
				Detail: pick("plain", createSentMarker+" x"),
			}
			if e.Verb == boundVerb {
				e.Detail = fmt.Sprintf("for-pr %s#%d role %s brief x/01 | %s", pick(allowedRepo, strings.ToUpper(allowedRepo)), 6+g.Intn(2), pick("coder", "verifier"), e.Detail)
			}
			if g.Intn(200) == 0 {
				e.Detail = "no prefix"
			}
			if g.Intn(200) == 0 {
				e.TS = "yesterday"
			}
			line, _ := json.Marshal(e)
			b.Write(append(line, '\n'))
			if g.Intn(1500) == 0 {
				b.WriteString("{damaged\n")
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "audit.jsonl"), []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		all, loadErr := deskkit.LoadEntries()

		// What each cap decides when it goes through all rows.
		whole := func(counts func(deskkit.Entry) (relevant, charged bool, err error)) (times []time.Time, refused bool) {
			if loadErr != nil {
				return nil, true
			}
			for _, e := range all {
				relevant, charged, err := counts(e)
				if !relevant {
					continue
				}
				ts, perr := time.Parse(time.RFC3339, e.TS)
				if perr != nil {
					return nil, true
				}
				if ts.Before(now.Add(-window)) {
					continue
				}
				if err != nil {
					return nil, true
				}
				if charged {
					times = append(times, ts)
				}
			}
			sortTimesAscending(times)
			return times, false
		}
		check := func(what string, got error, times []time.Time, refused bool, limit int) {
			t.Helper()
			want := "allowed"
			switch {
			case refused:
				want = fmt.Sprint(deskkit.ExitUnverifiable)
			case len(times) >= limit:
				want = times[0].Add(window).Add(time.Second).UTC().Format(time.RFC3339)
			}
			outcomes[what+want[:1]]++
			switch {
			case refused && deskkit.ExitCodeOf(got) == deskkit.ExitUnverifiable:
			case !refused && len(times) < limit && got == nil:
			case !refused && len(times) >= limit && deskkit.IsRateLimited(got) && strings.Contains(got.Error(), want) &&
				strings.Contains(got.Error(), fmt.Sprintf("(%d ", len(times))):
			default:
				t.Fatalf("seed %d, %s: %v, want %s with %d counted", seed, what, got, want, len(times))
			}
		}
		times, refused := whole(func(e deskkit.Entry) (bool, bool, error) {
			mine := e.Tool == "deskfile" && e.Verb == "new" && e.Repo == allowedRepo && e.SessionTag == "me" && chargedNewEntry(e)
			return mine, mine, nil
		})
		check("session", checkSessionBudget(allowedRepo, "me", now, 3, window), times, refused, 3)
		times, refused = whole(func(e deskkit.Entry) (bool, bool, error) {
			if e.Tool != "deskfile" || e.Verb != boundVerb {
				return false, false, nil
			}
			epr, role, charged, err := boundCharged(e)
			return true, charged && role == "coder" && epr.N == pr.N && strings.EqualFold(epr.Repo, pr.Repo), err
		})
		check("change", checkBoundBudget(pr, "coder", now, 2, window), times, refused, 2)
	}
	for _, k := range []string{"sessiona", "session2", "session6", "changea", "change2", "change6"} {
		if outcomes[k] < 3 {
			t.Errorf("outcome %s came up %d times in 300 ledgers: %v", k, outcomes[k], outcomes)
		}
	}
}
