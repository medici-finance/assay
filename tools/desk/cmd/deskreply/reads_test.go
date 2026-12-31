package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/overlaptest"
)

// spend is overlaptest.Spend as a named case.
func spend(t *testing.T, name string, limit overlaptest.Limits, run func(*testing.T, time.Duration) *overlaptest.Server) {
	t.Run(name, func(t *testing.T) { overlaptest.Spend(t, limit, run) })
}

// TestReplyReadsTogether holds how a reply spends its requests. The visibility and the change used
// to be waited for in turn: a reply took 3 rounds and a refusal 2.
func TestReplyReadsTogether(t *testing.T) {
	always := overlaptest.Always
	const repo = "/repos/example-org/tracker"
	pull := func(state string) string {
		where := map[string]any{"full_name": "example-org/tracker"}
		out, err := json.Marshal(map[string]any{"number": 7, "state": state, "user": map[string]any{"login": "worker[bot]", "id": 99},
			"base": map[string]any{"ref": "main", "repo": where},
			"head": map[string]any{"ref": "feature/test-branch", "sha": "1111111111111111111111111111111111111111", "repo": where}})
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	for _, c := range []struct {
		name, visibility, change string
		rc                       int
		requests, rounds         int
	}{
		{"reply", `{"visibility":"private"}`, pull("open"), deskkit.ExitOK, 3, 2},
		{"change closed", `{"visibility":"private"}`, pull("closed"), deskkit.ExitRefused, 2, 1},
		// The gate still speaks first, whatever the change says.
		{"visibility unread", "HTTP 500", pull("closed"), deskkit.ExitUnverifiable, 2, 1},
	} {
		spend(t, c.name, overlaptest.Limits{Requests: c.requests, Rounds: c.rounds, InFlight: 2}, func(t *testing.T, delay time.Duration) *overlaptest.Server {
			work := newBaseFixture(t)
			withEnv(t, work)
			old := publicRepoGateFn
			publicRepoGateFn = deskkit.PublicRepoGate
			t.Cleanup(func() { publicRepoGateFn = old })
			s := overlaptest.New(t, delay, map[string]overlaptest.Answer{
				"GET " + repo:                         always(c.visibility),
				"GET " + repo + "/pulls/7":            always(c.change),
				"POST " + repo + "/issues/7/comments": always(`{"id":1,"html_url":"https://example.invalid/c"}`),
			})
			forgeAPIBase = s.URL // withEnv's recorder restores it
			began := time.Now()
			rc := run([]string{"example-org/tracker", "7", "--body-file", bodyFileWith(t, "Addressed.")})
			t.Logf("MEASURE %s: exit %d, %d requests, %.2fs", c.name, rc, len(s.Asked()), time.Since(began).Seconds())
			if rc != c.rc {
				t.Fatalf("rc = %d, want %d; asked %v", rc, c.rc, s.Asked())
			}
			return s
		})
	}
}
