package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

var (
	saidAllowance = map[string]any{"type": "RATE_LIMITED", "message": "API rate limit exceeded for installation ID 14291."}
	saidWait      = map[string]any{"message": "You have exceeded a secondary rate limit. Please wait a few minutes before you try again."}
)

// limitAt makes the forge name a limit in its nth answer of a kind, and counts what it is asked for after
// it. Those requests get their answers only when the run has heard of the limit, so that the ones that
// were under way are all that can still come; a run that does not hear gets them after a second.
func limitAt(sf *standForge, kind string, nth int, status int, body string, errs ...any) map[string]int {
	n, after, until := 0, map[string]int{}, time.Time{}
	due := func(asked string) bool {
		sf.mu.Lock()
		defer sf.mu.Unlock()
		if n >= nth {
			after[asked]++
			for !boardLimits.any() && time.Now().Before(until) {
				sf.mu.Unlock()
				time.Sleep(time.Millisecond)
				sf.mu.Lock()
			}
			return false
		}
		if asked == kind {
			n++
			until = time.Now().Add(time.Second)
		}
		return asked == kind && n == nth
	}
	sf.bend = func(asked string, w map[string]any) int {
		if !due(asked) {
			return 0
		}
		if status != 0 {
			return status
		}
		w["data"], w["errors"] = nil, errs
		return 0
	}
	sf.rest = func(asked, _ string) int {
		if due(asked) {
			return status
		}
		return 0
	}
	if body != "" {
		sf.refusal = body
	}
	return after
}

func (l *runLimits) any() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.wait)+len(l.spent) > 0
}

func stalledOf(t *testing.T, out string) (rep stalledReport) {
	t.Helper()
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

// After the forge's word to wait nothing more is sent, whichever step heard it, and wherever it stands
// among the errors of an answer. The rows that lack something say so.
func TestStalledWaitStopsEveryRead(t *testing.T) {
	for name, c := range map[string]struct {
		kind         string
		nth, status  int
		body         string
		errs         []any
		long, nobody bool
		stalled      int // rows; all others could not be checked
	}{
		"compares: allowance, then wait":   {kind: "compares", nth: 1, errs: []any{saidAllowance, saidWait}, stalled: 120},
		"compares: wait, then allowance":   {kind: "compares", nth: 1, errs: []any{saidWait, saidAllowance}, stalled: 120},
		"compares: another error, wait":    {kind: "compares", nth: 1, errs: []any{map[string]any{"message": "unavailable"}, saidWait}, stalled: 120},
		"compares: 403":                    {kind: "compares", nth: 1, status: 403, body: `{"message":"You have exceeded a secondary rate limit."}`, stalled: 120},
		"compares: 429 without words":      {kind: "compares", nth: 1, status: 429, body: ` `, stalled: 120},
		"activity: wait":                   {kind: "activity", nth: 2, errs: []any{saidWait}, stalled: 50},
		"activity: allowance, then wait":   {kind: "activity", nth: 2, errs: []any{saidAllowance, saidWait}, stalled: 50},
		"activity: a type without a word":  {kind: "activity", nth: 2, errs: []any{map[string]any{"type": "RATE_LIMITED"}}, stalled: 50},
		"one thread: wait":                 {kind: "comments", nth: 1, errs: []any{saidWait}, long: true},
		"one thread: allowance, then wait": {kind: "comments", nth: 1, errs: []any{saidAllowance, saidWait}, long: true},
		"a commit: 429":                    {kind: "commits", nth: 1, status: 429, nobody: true},
		"a commit: 403":                    {kind: "commits", nth: 1, status: 403, body: `{"message":"You have triggered an abuse detection mechanism."}`, nobody: true},
	} {
		t.Run(name, func(t *testing.T) {
			sf := newStandForge(t)
			for range 120 {
				sf.add(standMain, func(p *standPR) {
					p.author, p.committer = standPerson, standPerson
					if c.nobody {
						p.author, p.committer = standNobody, standNobody
					}
					for range map[bool]int{true: 101}[c.long] {
						p.comments = append(p.comments, standComment{standPerson, sf.now.Add(-200 * time.Hour)})
					}
				})
			}
			after := limitAt(sf, c.kind, c.nth, c.status, c.body, c.errs...)
			out, sent := sf.run(t, "--json")
			if standTotal(after) != 0 {
				t.Errorf("after the word to wait: %s; in all %s", standKinds(after), standKinds(sent))
			}
			rep := stalledOf(t, out)
			if len(rep.Stalled) != c.stalled || len(rep.Stalled)+len(rep.Unassessable) != 120 {
				t.Errorf("%d stalled, %d could not be checked; want %d of 120", len(rep.Stalled), len(rep.Unassessable), c.stalled)
			}
			for _, r := range rep.Stalled {
				if r.BehindMain != -1 || r.Disposition != "shepherd" {
					t.Fatalf("a distance that was not read: %+v", r)
				}
			}
			// The limit is this run's alone.
			sf.bend, sf.rest = nil, nil
			if out, _ := sf.run(t, "--json"); len(stalledOf(t, out).Stalled) != 120 {
				t.Error("the next run did not ask again")
			}
		})
	}
}

// The word to wait is for the other repositories too, also for the single reads that are queued.
func TestStalledWaitIsForEveryRepository(t *testing.T) {
	for _, kind := range []string{"activity", "reviews"} {
		sf := newStandForge(t)
		for _, repo := range standRepos {
			for range 40 {
				sf.add(repo, func(p *standPR) { p.longReviews = kind == "reviews" })
			}
		}
		after := limitAt(sf, kind, 1, 429, "")
		out, sent := sf.run(t, "--json")
		// Those that were under way at the time: one query, or six single reads, for each repository.
		if under := map[string]int{"activity": 3, "reviews": 4*boardSweepLimit - 1}[kind]; after[kind] > under || standTotal(after) != after[kind] {
			t.Errorf("%s: after the word to wait: %s; in all %s", kind, standKinds(after), standKinds(sent))
		}
		if rep := stalledOf(t, out); len(rep.Unassessable) < 40 || len(rep.Stalled)+len(rep.Unassessable) != 160 {
			t.Errorf("%s: %d stalled, %d could not be checked", kind, len(rep.Stalled), len(rep.Unassessable))
		}
	}
}

// A used-up allowance stops its own reads alone. Without queries the compares go by REST, and the same
// rows come out; without REST the queries go on.
func TestStalledAllowanceStopsItsOwnReads(t *testing.T) {
	board := func(t *testing.T) *standForge {
		sf := newStandForge(t)
		for range 60 {
			sf.add(standMain, func(p *standPR) { p.author, p.committer = standPerson, standPerson })
		}
		return sf
	}
	const words = `{"message":"API rate limit exceeded for installation ID 14291."}`
	for name, c := range map[string]struct {
		status int
		body   string
		errs   []any
	}{"in an answer": {errs: []any{saidAllowance}}, "403": {status: 403, body: words}, "429": {status: 429, body: words}} {
		sf := board(t)
		want, _ := sf.run(t, "--json")
		after := limitAt(sf, "compares", 1, c.status, c.body, c.errs...)
		out, sent := sf.run(t, "--json")
		if out != want || after["compare"] != 60 || standTotal(after) != 60 {
			t.Errorf("%s: %s; in all %s", name, standDiff(out, want), standKinds(sent))
		}
		// Heard one step before: no query for the compares, and REST ones for the rows there are.
		sf = board(t)
		after = limitAt(sf, "activity", 2, c.status, c.body, c.errs...)
		out, _ = sf.run(t, "--json")
		if rep := stalledOf(t, out); len(rep.Stalled) != 50 || len(rep.Unassessable) != 10 || rep.Stalled[0].BehindMain < 1 || after["compare"] != 50 || standTotal(after) != 50 {
			t.Errorf("%s: %d stalled, %d could not be checked; after: %s", name, len(rep.Stalled), len(rep.Unassessable), standKinds(after))
		}
	}
	// Without REST only the changes whose head needs one commit read by itself lack an answer, and every
	// group of the others is asked for.
	sf := newStandForge(t)
	for i := range 150 {
		sf.add(standMain, func(p *standPR) {
			p.author, p.committer = standPerson, standPerson
			if i == 0 || i == 149 {
				p.author, p.committer = standWorker, standWorker
			}
		})
	}
	after := limitAt(sf, "commits", 1, 403, words)
	out, sent := sf.run(t, "--json")
	rep := stalledOf(t, out)
	if len(rep.Stalled) != 148 || len(rep.Unassessable) != 2 || rep.Unassessable[0].Number != 150 || rep.Unassessable[1].Number != 1 {
		t.Errorf("REST: %d stalled, could not be checked: %+v", len(rep.Stalled), rep.Unassessable)
	}
	if after["activity"] != 2 || after["compares"] != 6 || standTotal(after) != 8 {
		t.Errorf("REST: after: %s; in all %s", standKinds(after), standKinds(sent))
	}
	for _, r := range rep.Stalled {
		if r.BehindMain != 10+r.Number {
			t.Fatalf("REST: a distance was not read: %+v", r)
		}
	}
}

// Retry-After is for every read, also beside the words for an allowance and in an answer with HTTP 200.
func TestStalledRetryAfterIsForEveryRead(t *testing.T) {
	const words = `{"message":"API rate limit exceeded for installation ID 14291."}`
	for name, c := range map[string]struct {
		kind    string
		status  int
		errs    []any
		stalled int
	}{
		"compares, 403":         {"compares", 403, nil, 60},
		"compares, 429":         {"compares", 429, nil, 60},
		"compares, 200":         {"compares", 0, []any{saidAllowance}, 60},
		"the name of a pusher":  {"commits", 403, nil, 49},
		"the second activities": {"activity", 429, nil, 50},
	} {
		sf := newStandForge(t)
		for i := range 60 {
			sf.add(standMain, func(p *standPR) {
				p.author, p.committer = standPerson, standPerson
				if c.kind == "commits" && i == 59 { // in the first group: the newest are asked for first
					p.author, p.committer = standWorker, standWorker
				}
			})
		}
		sf.retryAfter = true
		after := limitAt(sf, c.kind, map[string]int{"activity": 2}[c.kind]+map[bool]int{true: 1}[c.kind != "activity"], c.status, words, c.errs...)
		out, sent := sf.run(t, "--json")
		if rep := stalledOf(t, out); standTotal(after) != 0 || len(rep.Stalled) != c.stalled || len(rep.Unassessable) != 60-c.stalled {
			t.Errorf("%s: %d stalled, %d could not be checked; after: %s; in all %s", name, len(rep.Stalled), len(rep.Unassessable), standKinds(after), standKinds(sent))
		}
	}
}

// A queue that is not read fails the run, and no other repository's queue is asked for after a wait.
func TestStalledWaitOnAQueueFailsTheRun(t *testing.T) {
	sf := newStandForge(t)
	old := boardSweepLimit
	boardSweepLimit = 1
	t.Cleanup(func() { boardSweepLimit = old })
	after := limitAt(sf, "queue", 2, 429, "")
	var out, errb strings.Builder
	if code := run([]string{"stalled", "--json"}, &out, &errb); code == 0 || standTotal(after) != 0 {
		t.Errorf("exit %d; after: %s", code, standKinds(after))
	}
}

// What is not a limit is not taken for one, and every answer reaches its reader as it was.
func TestRunLimitsHearOnlyTheForge(t *testing.T) {
	l := &runLimits{}
	l.begin()
	req, _ := http.NewRequest(http.MethodPost, "https://forge.test/graphql", nil)
	other, _ := http.NewRequest(http.MethodGet, "https://else.test/repos/o/r/commits/1", nil)
	for _, c := range []struct {
		status int
		body   string
		limit  bool
	}{
		{200, `{"data":{"repository":{"title":"secondary rate limit","message":"API rate limit exceeded"}}}`, false},
		{200, `{"data":null,"errors":[{"message":"unavailable"}]}`, false},
		{403, `{"message":"Resource not accessible by integration"}`, false},
		{502, `secondary rate limit`, false},
		{200, `{"message":"You have exceeded a secondary rate limit."}`, true},
	} {
		resp := &http.Response{StatusCode: c.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(c.body))}
		l.hear(req, resp)
		if got, err := io.ReadAll(resp.Body); err != nil || string(got) != c.body {
			t.Errorf("%s: read %q, %v", c.body, got, err)
		}
		if got := l.answer(req) != nil; got != c.limit {
			t.Errorf("%d %s: stopped %v", c.status, c.body, got)
		}
	}
	if l.answer(other) != nil {
		t.Error("another host was stopped")
	}
	l.end()
	if l.answer(req) != nil {
		t.Error("the limit outlived the run")
	}
	// Retry-After alone is the word to wait; a body that is cut off stays cut off.
	l.begin()
	resp := &http.Response{StatusCode: 403, Header: http.Header{"Retry-After": {"60"}}, Body: io.NopCloser(io.MultiReader(strings.NewReader("{"), errReader{io.ErrUnexpectedEOF}))}
	l.hear(req, resp)
	if got, err := io.ReadAll(resp.Body); err == nil || string(got) != "{" || l.answer(req) == nil {
		t.Errorf("read %q, %v", got, err)
	}
	// A body over the cap is refused here as its reader refuses it.
	defer deskkit.SetForgeBodyCapForTest(8)()
	resp = &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":{}}`))}
	l.hear(req, resp)
	if got, err := io.ReadAll(resp.Body); !deskkit.IsForgeBodyOverCap(err) || len(got) != 0 {
		t.Errorf("read %q, %v", got, err)
	}
}

// A backend that does not send through the board's transport hears of a limit from its own reads: what
// the limit covers is then not asked for change by change.
func TestStalledLimitWithoutTheTransport(t *testing.T) {
	deskkit.SetGitHubTransport(nil)
	t.Cleanup(installBoardTransport)
	for kind, stalled := range map[string]int{"activity": 50, "compares": 60} {
		sf := newStandForge(t)
		for range 60 {
			sf.add(standMain, func(p *standPR) { p.author, p.committer = standPerson, standPerson })
		}
		nth := map[string]int{"activity": 2, "compares": 1}[kind]
		after := limitAt(sf, kind, nth, 0, "", saidAllowance, saidWait)
		out, _ := sf.run(t, "--json")
		if rep := stalledOf(t, out); len(rep.Stalled) != stalled || after["commits"]+after["comments"] != 0 || kind == "compares" && after["compare"] != 0 {
			t.Errorf("%s: %d stalled; after: %s", kind, len(rep.Stalled), standKinds(after))
		}
	}
}
