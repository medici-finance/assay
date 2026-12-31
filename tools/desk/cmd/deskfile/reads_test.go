package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/overlaptest"
)

// realForge undoes withEnv's forge-level fake, so the verb reaches s through the real backend.
func realForge(t *testing.T, s *overlaptest.Server) {
	t.Helper()
	old := forgeForFn
	forgeForFn = func(repo string) (deskkit.Forge, deskkit.ForgeRepo, deskkit.ForgeKind, error) {
		owner, name, _ := strings.Cut(repo, "/")
		return deskkit.OutboundChecked(&deskkit.GitHubForge{Token: "test-token", BaseURL: s.URL}, "worker"),
			deskkit.ForgeRepo{Owner: owner, Name: name}, deskkit.ForgeGitHub, nil
	}
	t.Cleanup(func() { forgeForFn = old })
}

const (
	noHits  = `{"total_count":0,"incomplete_results":false,"items":[]}`
	oneHit  = `{"total_count":1,"incomplete_results":false,"items":[{"number":11,"state":"open","title":"release history omits the skipped nightly builds","html_url":"https://example.invalid/11","user":{"login":"ada","id":2001}}]}`
	ghTitle = "release history omits the skipped nightly builds"
)

// filedHit is the search answer that names the case of TestFilingReadsTogether as filed already.
func filedHit(t *testing.T) string {
	t.Helper()
	key, err := deskkit.FilingKey(allowedRepo, "example-stream/49", "verifier", flowCaseA)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(map[string]any{"total_count": 1, "incomplete_results": false, "items": []any{map[string]any{
		"number": 11, "state": "open", "title": "another wording", "body": deskkit.FilingKeyMarker(key),
		"html_url": "https://example.invalid/11", "labels": []any{map[string]any{"name": "raised-by:verifier"}},
		"user": map[string]any{"login": "ada", "id": 2001}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// spend is overlaptest.Spend as a named case.
func spend(t *testing.T, name string, limit overlaptest.Limits, run func(*testing.T, time.Duration) *overlaptest.Server) {
	t.Run(name, func(t *testing.T) { overlaptest.Spend(t, limit, run) })
}

// TestFilingReadsTogether holds how a filing spends its requests. Before, each was waited for on
// its own and each label asked for the whole label list again: new 14 requests in 14 rounds,
// new with a filing key 15, one filed already 1, a duplicate 6, check 6.
func TestFilingReadsTogether(t *testing.T) {
	always := overlaptest.Always
	labels := always(`[{"name":"bug"},{"name":"raised-by:verifier"},{"name":"to:worker"}]`)
	for _, c := range []struct {
		name             string
		verb             string
		more             []string
		hits             string
		rc               int
		requests, rounds int
	}{
		// 6 searches and the labels; the issue; three label creations that answer "exists" and
		// the one write that applies them.
		{"new", "new", nil, noHits, deskkit.ExitOK, 12, 6},
		{"new, filing key", "new", []string{"--filing-brief", "example-stream/49", "--filing-case", flowCaseA}, noHits, deskkit.ExitOK, 13, 7},
		// The exact identity settles it, so no other search is spent and no label is read.
		{"new, filing key, filed already", "new", []string{"--filing-brief", "example-stream/49", "--filing-case", flowCaseA}, filedHit(t), deskkit.ExitRefused, 1, 1},
		{"new, duplicate", "new", nil, oneHit, deskkit.ExitRefused, 7, 1},
		{"check", "check", nil, noHits, deskkit.ExitOK, 6, 1},
	} {
		spend(t, c.name, overlaptest.Limits{Requests: c.requests, Rounds: c.rounds, InFlight: 8}, func(t *testing.T, delay time.Duration) *overlaptest.Server {
			withEnv(t)
			repo := "/repos/" + allowedRepo
			s := overlaptest.New(t, delay, map[string]overlaptest.Answer{
				"GET /search/issues":                 always(c.hits),
				"GET " + repo + "/labels":            labels,
				"POST " + repo + "/labels":           always("HTTP 422"),
				"POST " + repo + "/issues":           always(`{"number":77,"html_url":"https://example.invalid/77"}`),
				"POST " + repo + "/issues/77/labels": always("[]"),
			})
			realForge(t, s)
			args := []string{c.verb, "-R", allowedRepo, "--title", ghTitle}
			if c.verb == "new" {
				args = append(args, "--body-file", bodyFileWith(t, "What was seen."), "--raised-by", "verifier", "--to", "worker", "--label", "bug")
			}
			began := time.Now()
			rc, out := runCapture(append(args, c.more...))
			t.Logf("MEASURE %s: exit %d, %d requests, %.2fs", c.name, rc, len(s.Asked()), time.Since(began).Seconds())
			if rc != c.rc {
				t.Fatalf("rc = %d, want %d\n%s\nasked %v", rc, c.rc, out, s.Asked())
			}
			return s
		})
	}
}

// TestFilingReadsJudgedInOrder: with every search and the label list failing, the filing stops at
// the exact identity, then at the title search, as when each was asked in turn, and files nothing.
func TestFilingReadsJudgedInOrder(t *testing.T) {
	for _, c := range []struct {
		name string
		more []string
		want string
	}{
		{"filing key", []string{"--filing-brief", "example-stream/49", "--filing-case", flowCaseA}, "exact filing-identity search failed"},
		{"title", nil, "dedupe search failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			withEnv(t)
			s := overlaptest.New(t, 0, map[string]overlaptest.Answer{
				"GET /search/issues":                    overlaptest.Always("HTTP 500"),
				"GET /repos/" + allowedRepo + "/labels": overlaptest.Always("HTTP 500"),
			})
			realForge(t, s)
			stderr, err := os.CreateTemp(t.TempDir(), "stderr-*")
			if err != nil {
				t.Fatal(err)
			}
			old := os.Stderr
			os.Stderr = stderr
			rc := run(append([]string{"new", "-R", allowedRepo, "--title", ghTitle, "--body-file", bodyFileWith(t, "What was seen."),
				"--raised-by", "verifier"}, c.more...))
			os.Stderr = old
			said, err := os.ReadFile(stderr.Name())
			if err != nil {
				t.Fatal(err)
			}
			if rc != deskkit.ExitUnverifiable || !strings.Contains(string(said), c.want) {
				t.Errorf("rc = %d, said %q; want %d and %q", rc, said, deskkit.ExitUnverifiable, c.want)
			}
		})
	}
}
