package deskkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// overlapForge serves answers by path suffix, each after a short wait, and keeps the most requests
// it saw at once and the paths asked for.
func overlapForge(t *testing.T, answers map[string]string) (f *GitHubForge, peak *atomic.Int32, asked func() []string) {
	t.Helper()
	var mu sync.Mutex
	var paths []string
	var in atomic.Int32
	peak = new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := in.Add(1)
		defer in.Add(-1)
		mu.Lock()
		paths = append(paths, r.URL.Path)
		peak.Store(max(peak.Load(), n))
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		longest := ""
		for suffix := range answers {
			if strings.HasSuffix(r.URL.Path, suffix) && len(suffix) > len(longest) {
				longest = suffix
			}
		}
		body := answers[longest]
		var status int
		if n, _ := fmt.Sscanf(body, "HTTP %d", &status); n == 1 {
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &GitHubForge{Token: "fixture", BaseURL: srv.URL}, peak, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Sorted(slices.Values(paths))
	}
}

func TestReadAheadStaysWithinTheLimit(t *testing.T) {
	for _, c := range []struct {
		trip  string
		width int32
	}{{"", 8}, {"6", 3}, {"2", 1}, {"not a number", 1}} {
		t.Setenv(EnvTokenConcurrencyTrip, c.trip)
		r := NewReadAhead(OutboundChecked(&GitHubForge{Token: "fixture"}, "worker"))
		var in, peak atomic.Int32
		var order []int
		var mu sync.Mutex
		var gets []func() (int, error)
		for i := range 20 {
			requests := 1 + i%3
			gets = append(gets, Ahead(r, requests, func() (int, error) {
				held := min(int32(requests), max(c.width, 1))
				n := in.Add(held)
				mu.Lock()
				peak.Store(max(peak.Load(), n))
				order = append(order, i)
				mu.Unlock()
				time.Sleep(time.Millisecond)
				in.Add(-held)
				return i, nil
			}))
		}
		for i, get := range gets {
			for range 2 {
				if v, err := get(); v != i || err != nil {
					t.Fatalf("trip %q: read %d answered %d, %v", c.trip, i, v, err)
				}
			}
		}
		if len(order) != 20 {
			t.Errorf("trip %q: %d reads were made for 20 handed over", c.trip, len(order))
		}
		if peak.Load() > c.width || c.width > 1 && peak.Load() < 2 {
			t.Errorf("trip %q: %d requests in flight, limit %d", c.trip, peak.Load(), c.width)
		}
	}
}

// A command that has its answer sends nothing more, and a read it asks for after all is made.
func TestReadAheadStop(t *testing.T) {
	t.Setenv(EnvTokenConcurrencyTrip, "4") // room for two
	r := NewReadAhead(&GitHubForge{Token: "fixture"})
	release := make(chan struct{})
	held := Ahead(r, 2, func() (int, error) { <-release; return 1, nil })
	var made atomic.Int32
	queued := Ahead(r, 1, func() (int, error) { made.Add(1); return 2, nil })
	r.Stop()
	late := Ahead(r, 1, func() (int, error) { made.Add(1); return 3, nil })
	close(release)
	r.Wait()
	if v, _ := held(); v != 1 || made.Load() != 0 {
		t.Fatalf("held = %d, reads made after Stop = %d", v, made.Load())
	}
	if v, _ := queued(); v != 2 {
		t.Errorf("a stopped read asked for anyway answered %d", v)
	}
	if v, _ := late(); v != 3 {
		t.Errorf("a read handed over after Stop answered %d", v)
	}
}

// GitLab's backend keeps plain maps, so its reads stay one at a time, on demand, in order asked.
func TestReadAheadGitLabInTurn(t *testing.T) {
	f := OutboundChecked(&GitLabForge{Token: "fixture"}, "worker")
	r := NewReadAhead(f)
	if r.Forge() != f {
		t.Error("the forge was replaced")
	}
	var order []string
	a := Ahead(r, 1, func() (int, error) { order = append(order, "a"); return 0, nil })
	b := Ahead(r, 1, func() (int, error) { order = append(order, "b"); return 0, errors.New("b") })
	Ahead(r, 1, func() (int, error) { order = append(order, "never asked for"); return 0, nil })
	if _, err := b(); err == nil {
		t.Error("b's error was lost")
	}
	_, _ = a()
	r.Wait()
	if !slices.Equal(order, []string{"b", "a"}) {
		t.Errorf("reads were made as %v, want on demand", order)
	}
}

// TestReadsTogetherSameAnswer: ChecksAtHead and RequiredStatusChecks answer the same whether their
// requests are sent together or in turn, whichever of them fail.
func TestReadsTogetherSameAnswer(t *testing.T) {
	repo := ForgeRepo{Owner: "example", Name: "repo"}
	const (
		legacy, branch, rules = "/protection/required_status_checks", "/branches/main", "/rules/branches/main"
		ruleset               = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"lint"}]}}]`
		statuses              = `{"state":"success","total_count":1,"statuses":[{"state":"success","context":"scan"}]}`
		runs                  = `{"total_count":1,"check_runs":[{"id":3,"name":"test","status":"completed","conclusion":"success"}]}`
	)
	for name, answers := range map[string]map[string]string{
		"app token":               {legacy: "HTTP 403", branch: `{"protected":true,"protection":{"enabled":false}}`, rules: ruleset, "/status": statuses, "/check-runs": runs},
		"not protected":           {legacy: "HTTP 403", branch: `{"protected":false}`, rules: `[]`, "/status": "HTTP 500", "/check-runs": runs},
		"classic unseen":          {legacy: "HTTP 403", branch: `{"protected":true}`, rules: ruleset, "/status": statuses, "/check-runs": "HTTP 500"},
		"branch unread":           {legacy: "HTTP 403", branch: "HTTP 500", rules: ruleset, "/status": "HTTP 502", "/check-runs": "HTTP 500"},
		"both unread":             {legacy: "HTTP 403", branch: "HTTP 500", rules: "HTTP 502", "/status": statuses, "/check-runs": runs},
		"rulesets unread":         {legacy: "HTTP 404", branch: `{"protected":true}`, rules: "HTTP 500", "/status": statuses, "/check-runs": runs},
		"legacy unread":           {legacy: "HTTP 500", branch: `{"protected":false}`, rules: `[]`, "/status": statuses, "/check-runs": runs},
		"legacy answers":          {legacy: `{"contexts":["build"]}`, branch: "HTTP 500", rules: ruleset, "/status": statuses, "/check-runs": runs},
		"nothing required at all": {legacy: "HTTP 404", branch: "HTTP 500", rules: `[]`, "/status": statuses, "/check-runs": runs},
	} {
		t.Run(name, func(t *testing.T) {
			var got [2]string
			for i, together := range []bool{false, true} {
				f, peak, _ := overlapForge(t, answers)
				var forge Forge = f
				if together {
					forge = NewReadAhead(f).Forge()
				}
				checks, cerr := forge.ChecksAtHead(repo, "abc")
				if checks == nil {
					checks = &ChecksAtHead{}
				}
				required, rerr := forge.RequiredStatusChecks(repo, "main")
				// A refusal quotes the server it failed to reach; the two runs have one each.
				got[i] = strings.ReplaceAll(fmt.Sprintf("%+v | %v | %v | %v", *checks, cerr, required, rerr), f.BaseURL, "")
				if p := peak.Load(); (p > 1) != together || p > 3 {
					t.Errorf("together=%v: %d requests in flight", together, p)
				}
			}
			if got[0] != got[1] {
				t.Errorf("answers differ\nin turn:  %s\ntogether: %s", got[0], got[1])
			}
		})
	}
}

// TestWorkerRecordReadsTogether: a worker's record is judged the same from three reads sent
// together as from five in turn (the issue is read three times then), and each fact is read once.
func TestWorkerRecordReadsTogether(t *testing.T) {
	plantRoster(t, workerRoster)
	repo := ForgeRepo{Owner: "example-org", Name: "one"}
	hex := func(c string, n int) string { return strings.Repeat(c, n) }
	b := WorkerBinding{Version: 1, Run: hex("a", 64), Repo: repo.Slug(), Item: "one--example--01", Kit: "worker",
		Branch: "feat/example-01", Base: hex("b", 40), Brief: "docs/streams/example/brief-01-thing.md",
		BriefSHA256: hex("c", 64), Model: "gpt-6.1-sol", Tier: "strong"}
	labels, err := StampAuthored.Labels(b.Model, b.Tier)
	if err != nil {
		t.Fatal(err)
	}
	enc := func(v any) string {
		out, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	issue := func(state string) string {
		var ls []any
		for _, l := range labels {
			ls = append(ls, map[string]any{"name": l})
		}
		return enc(map[string]any{"number": 41, "title": WorkerAttestationTitle + b.Run, "state": state, "body": workerBody(b),
			"labels": ls, "user": map[string]any{"login": "example-desk[bot]", "id": 1, "type": "Bot"}})
	}
	history := func(edited any) string {
		empty := map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{}}
		return enc(map[string]any{"data": map[string]any{"repository": map[string]any{"issue": map[string]any{
			"lastEditedAt": edited, "comments": empty}}}})
	}
	stamped := func(by string) string {
		var evs []any
		for _, l := range labels {
			evs = append(evs, map[string]any{"event": "labeled", "created_at": "2026-01-01T00:00:00Z",
				"label": map[string]any{"name": l}, "actor": map[string]any{"login": by, "id": 1}})
		}
		return enc(evs)
	}
	const desk = "example-desk[bot]"
	for name, c := range map[string]struct {
		answers map[string]string
		valid   bool
	}{
		"valid":            {map[string]string{"/issues/41": issue("closed"), "/graphql": history(nil), "/timeline": stamped(desk)}, true},
		"open":             {map[string]string{"/issues/41": issue("open"), "/graphql": history(nil), "/timeline": "HTTP 500"}, false},
		"edited":           {map[string]string{"/issues/41": issue("closed"), "/graphql": history("2026-01-02T00:00:00Z"), "/timeline": "HTTP 500"}, false},
		"issue unread":     {map[string]string{"/issues/41": "HTTP 500", "/graphql": "HTTP 502", "/timeline": "HTTP 503"}, false},
		"history unread":   {map[string]string{"/issues/41": issue("closed"), "/graphql": "HTTP 502", "/timeline": "HTTP 503"}, false},
		"labels unread":    {map[string]string{"/issues/41": issue("closed"), "/graphql": history(nil), "/timeline": "HTTP 503"}, false},
		"stamped by other": {map[string]string{"/issues/41": issue("closed"), "/graphql": history(nil), "/timeline": stamped("someone")}, false},
	} {
		t.Run(name, func(t *testing.T) {
			var got [2]string
			for i, together := range []bool{false, true} {
				f, peak, asked := overlapForge(t, c.answers)
				var forge Forge = f
				if together {
					forge = NewReadAhead(f).Forge()
				}
				r, err := ReadWorkerAttestation(forge, repo, 41)
				if (err == nil) != c.valid {
					t.Errorf("together=%v: err = %v, want valid = %v", together, err, c.valid)
				}
				got[i] = fmt.Sprintf("%+v | %d | %v", r, ExitCodeOf(err), err)
				if together && (len(asked()) != 3 || peak.Load() != 3) {
					t.Errorf("sent %v, %d at once; want each of the three once, together", asked(), peak.Load())
				}
			}
			if got[0] != got[1] {
				t.Errorf("answers differ\nin turn:  %s\ntogether: %s", got[0], got[1])
			}
		})
	}
}
