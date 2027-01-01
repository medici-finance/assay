package deskkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		var in, peak, made atomic.Int32
		var gets []func() (int, error)
		request := func() {
			n := in.Add(1)
			for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
			}
			time.Sleep(time.Millisecond)
			in.Add(-1)
		}
		for i := range 20 {
			gets = append(gets, Ahead(r, func() (int, error) {
				made.Add(1)
				if g, ok := backendOf(r.Forge()).(*GitHubForge); ok && i%3 == 0 {
					g.startTogether(request, request, request) // one read that makes several requests
				}
				request()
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
		r.Stop()
		if made.Load() != 20 {
			t.Errorf("trip %q: %d reads were made for 20 handed over", c.trip, made.Load())
		}
		if peak.Load() > c.width || c.width > 1 && peak.Load() < 2 {
			t.Errorf("trip %q: %d requests in flight, limit %d", c.trip, peak.Load(), c.width)
		}
	}
}

// TestHostShareOfReads: the width is the host's, not each command's. Commands that find it used up
// still read, one request at a time, and one that has ended gives its share back. A lock belongs to
// the open file, so commands in one process are as separate here as processes are.
func TestHostShareOfReads(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(EnvTokenConcurrencyTrip, "16")
	const each = 6
	peakOf := func(commands int) int32 {
		var in, peak atomic.Int32
		var all sync.WaitGroup
		var started []*ReadAhead
		for range commands {
			started = append(started, NewReadAhead(&GitHubForge{Token: "fixture"}))
		}
		for _, r := range started {
			all.Go(func() {
				var gets []func() (int, error)
				for i := range each {
					gets = append(gets, Ahead(r, func() (int, error) {
						n := in.Add(1)
						for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
						}
						time.Sleep(10 * time.Millisecond)
						in.Add(-1)
						return i, nil
					}))
				}
				for i, get := range gets {
					if v, err := get(); v != i || err != nil {
						t.Errorf("read %d answered %d, %v", i, v, err)
					}
				}
			})
		}
		all.Wait()
		for _, r := range started {
			r.Wait()
			r.Stop()
		}
		return peak.Load()
	}
	if p := peakOf(1); p != each {
		t.Errorf("one command alone had %d requests in flight, want its %d together", p, each)
	}
	if p := peakOf(3); p > 8 || p < 4 {
		t.Errorf("3 commands had %d requests in flight, want more than one each and at most 8", p)
	}
	if p := peakOf(20); p > 20 {
		t.Errorf("20 commands had %d requests in flight, want one each", p)
	}
	if p := peakOf(1); p != each {
		t.Errorf("after they ended one command had %d requests in flight, want %d: a share was not given back", p, each)
	}
}

// TestHostShareOfDirectReads: a read that makes several requests sends them one at a time when other
// commands hold every lock, also when the command calls it directly instead of handing it to Ahead.
func TestHostShareOfDirectReads(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(EnvTokenConcurrencyTrip, "16")
	repo := ForgeRepo{Owner: "example", Name: "repo"}
	var holders []*ReadAhead
	for range 8 {
		holders = append(holders, NewReadAhead(&GitHubForge{Token: "fixture"}))
	}
	peakOf := func() int32 {
		f, peak, _ := overlapForge(t, map[string]string{
			"/status": `{"state":"success","total_count":0,"statuses":[]}`, "/check-runs": `{"total_count":0,"check_runs":[]}`,
			"/protection/required_status_checks": "HTTP 403", "/branches/main": `{"protected":false}`, "/rules/branches/main": `[]`,
		})
		r := NewReadAhead(f)
		defer r.Stop()
		if _, err := r.Forge().ChecksAtHead(repo, "abc"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Forge().RequiredStatusChecks(repo, "main"); err != nil {
			t.Fatal(err)
		}
		return peak.Load()
	}
	if p := peakOf(); p != 1 {
		t.Errorf("with every lock held a direct read had %d requests in flight, want 1", p)
	}
	for _, h := range holders {
		h.Stop()
	}
	if p := peakOf(); p < 2 {
		t.Errorf("with the locks free a direct read had %d request in flight, want its requests together", p)
	}
}

// Without a place for the host's locks the host's share is unknown, so reads are made in turn.
func TestReadAheadInTurnWithoutLocks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	state, err := StateDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, readSlotDir), nil, 0o600); err != nil { // not a directory
		t.Fatal(err)
	}
	r := NewReadAhead(&GitHubForge{Token: "fixture"})
	made := false
	get := Ahead(r, func() (int, error) { made = true; return 1, nil })
	r.Wait()
	if made {
		t.Error("a read was sent ahead though the host's share could not be established")
	}
	if v, err := get(); v != 1 || err != nil {
		t.Errorf("the read answered %d, %v", v, err)
	}
}

// A command that has its answer sends nothing more, and a read it asks for after all is made.
func TestReadAheadStop(t *testing.T) {
	t.Setenv(EnvTokenConcurrencyTrip, "4") // room for two
	r := NewReadAhead(&GitHubForge{Token: "fixture"})
	release := make(chan struct{})
	wait := func() (int, error) { <-release; return 1, nil }
	held, alsoHeld := Ahead(r, wait), Ahead(r, wait)
	var made atomic.Int32
	queued := Ahead(r, func() (int, error) { made.Add(1); return 2, nil })
	r.Stop()
	late := Ahead(r, func() (int, error) { made.Add(1); return 3, nil })
	close(release)
	r.Wait()
	if v, _ := held(); v != 1 || made.Load() != 0 {
		t.Fatalf("held = %d, reads made after Stop = %d", v, made.Load())
	}
	_, _ = alsoHeld()
	if v, _ := queued(); v != 2 {
		t.Errorf("a stopped read asked for anyway answered %d", v)
	}
	if v, _ := late(); v != 3 {
		t.Errorf("a read handed over after Stop answered %d", v)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.slots != nil {
		t.Error("the locks were kept after the last read finished")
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
	a := Ahead(r, func() (int, error) { order = append(order, "a"); return 0, nil })
	b := Ahead(r, func() (int, error) { order = append(order, "b"); return 0, errors.New("b") })
	Ahead(r, func() (int, error) { order = append(order, "never asked for"); return 0, nil })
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
					ahead := NewReadAhead(f)
					defer ahead.Stop()
					forge = ahead.Forge()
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

// recordFixture is the answers a worker's attestation record is judged from.
type recordFixture struct {
	repo    ForgeRepo
	binding WorkerBinding
	issue   func(state string, b WorkerBinding) string // the record, its text rendered from b
	history func(edited any) string
	stamped func(by string) string
}

func newRecordFixture(t *testing.T) recordFixture {
	t.Helper()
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
	issue := func(state string, b WorkerBinding) string {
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
	return recordFixture{repo, b, issue, history, stamped}
}

const recordDesk = "example-desk[bot]"

// TestWorkerRecordEditedMidRead: the edit history vouches for the text only when it was served
// after it. The record is edited (to another well-formed binding) while the first answer is on its
// way, so a history sent beside the text would say "never edited" for the edited text.
func TestWorkerRecordEditedMidRead(t *testing.T) {
	x := newRecordFixture(t)
	other := x.binding
	other.Branch, other.Base = "feat/other", strings.Repeat("d", 40)
	for _, together := range []bool{false, true} {
		var edited atomic.Bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/issues/41"):
				time.Sleep(60 * time.Millisecond) // anything sent beside this is answered before the edit
				edited.Store(true)
				_, _ = w.Write([]byte(x.issue("closed", other)))
			case strings.HasSuffix(r.URL.Path, "/graphql"):
				var at any
				if edited.Load() {
					at = "2026-01-02T00:00:00Z"
				}
				_, _ = w.Write([]byte(x.history(at)))
			default:
				if !edited.Load() {
					t.Error("the label history was asked for before the text was answered")
				}
				_, _ = w.Write([]byte(x.stamped(recordDesk)))
			}
		}))
		defer srv.Close()
		var forge Forge = &GitHubForge{Token: "fixture", BaseURL: srv.URL}
		if together {
			ahead := NewReadAhead(forge)
			defer ahead.Stop()
			forge = ahead.Forge()
		}
		r, err := ReadWorkerAttestation(forge, x.repo, 41)
		if ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), "edited") {
			t.Errorf("together=%v: a record edited during the read answered %v, branch %q; want the edit refused",
				together, err, r.Binding.Branch)
		}
	}
}

// TestWorkerRecordReadsTogether: a worker's record is judged the same from three reads, the last two
// sent together, as from five in turn (the issue is read three times then). Each fact is read once,
// and a record refused on its text alone costs one read.
func TestWorkerRecordReadsTogether(t *testing.T) {
	x := newRecordFixture(t)
	issue := func(state string) string { return x.issue(state, x.binding) }
	repo, history, stamped := x.repo, x.history, x.stamped
	const desk = recordDesk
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
					ahead := NewReadAhead(f)
					defer ahead.Stop()
					forge = ahead.Forge()
				}
				r, err := ReadWorkerAttestation(forge, repo, 41)
				if (err == nil) != c.valid {
					t.Errorf("together=%v: err = %v, want valid = %v", together, err, c.valid)
				}
				got[i] = fmt.Sprintf("%+v | %d | %v", r, ExitCodeOf(err), err)
				want, atOnce := 3, int32(2)
				if name == "issue unread" {
					want, atOnce = 1, 1
				}
				if together && (len(asked()) != want || peak.Load() != atOnce) {
					t.Errorf("sent %v, %d at once; want %d, %d at once", asked(), peak.Load(), want, atOnce)
				}
			}
			if got[0] != got[1] {
				t.Errorf("answers differ\nin turn:  %s\ntogether: %s", got[0], got[1])
			}
		})
	}
}

// TestHostReads: a command that sends its reads itself has the same share: one request always, one
// more for each free lock, let go in the order asked, and none after Stop.
func TestHostReads(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv(EnvTokenConcurrencyTrip, "8") // four locks
	sent := func(h *HostReads, n int) (free []func(), waiting []func() (func(), bool)) {
		for range n {
			turn := h.Next()
			got := make(chan func(), 1)
			go func() {
				if done, ok := turn(); ok {
					got <- done
				}
			}()
			select {
			case done := <-got:
				free = append(free, done)
			case <-time.After(50 * time.Millisecond):
				waiting = append(waiting, func() (func(), bool) {
					select {
					case done := <-got:
						return done, true
					case <-time.After(50 * time.Millisecond):
						return nil, false
					}
				})
			}
		}
		return free, waiting
	}
	first, second := NewHostReads(), NewHostReads()
	free, waiting := sent(first, 5)
	// The second command holds one of the four locks for its own first request.
	if len(free) != 3 || len(waiting) != 2 {
		t.Fatalf("the first command has %d requests open and %d waiting, want 3 and 2", len(free), len(waiting))
	}
	other, _ := sent(second, 2)
	if len(other) != 1 {
		t.Fatalf("the second command has %d requests open, want 1", len(other))
	}
	free[0]()
	if _, ok := waiting[1](); ok {
		t.Error("the later request was let go first")
	}
	if _, ok := waiting[0](); !ok {
		t.Error("no request was let go when another ended")
	}
	first.Stop()
	if _, ok := waiting[1](); ok {
		t.Error("a request was let go after Stop")
	}
	if _, ok := first.Next()(); ok {
		t.Error("a request was queued after Stop")
	}
	second.Stop()
	other[0]()

	t.Setenv(EnvTokenConcurrencyTrip, "not a number")
	narrow := NewHostReads()
	defer narrow.Stop()
	if free, _ := sent(narrow, 2); len(free) != 1 {
		t.Errorf("with an unreadable limit %d requests are open, want 1", len(free))
	}
}
