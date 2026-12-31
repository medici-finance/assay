//go:build unix

package main

// livecopy_test.go — `deskmonitor inbound --live-copy` against a real server: the production
// composition, the real caller-authority controller and a real PostgreSQL database, over the same
// fake forge the direct read uses. Each test needs the disposable database and is skipped without
// it; a skip is not evidence.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/forgeread/refresh"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/servetest"
)

// maxAge is the oldest copy the tests that change the forge accept; they wait it out to see a change.
// A copy's age starts at the read of the forge, so it also has to cover storing the rows and paging
// them out on a busy machine.
const maxAge = 4 * time.Second

// liveRig is one fake forge read two ways: directly, and through a live copy server.
type liveRig struct {
	fake         *forgeFake
	stack        *servetest.Stack
	direct, live string // state directories
}

func newLiveRig(t *testing.T, first fixtureRead, accept time.Duration, limits func(*refresh.Limits)) *liveRig {
	t.Helper()
	return newLiveRigWith(t, first, servetest.Options{MaxAge: accept, Limits: limits})
}

func newLiveRigWith(t *testing.T, first fixtureRead, o servetest.Options) *liveRig {
	t.Helper()
	t.Setenv("ASSAY_MONITOR_PACE_SECONDS", "0")
	plantRoster(t, []string{repoT, repoA})
	bindAttestationRoles(t)
	stubSessionIdentity(t, "worker", "x-direct-token", nil)
	r := &liveRig{fake: newForgeFake(t), direct: filepath.Join(t.TempDir(), "direct"), live: filepath.Join(t.TempDir(), "live")}
	r.set(first)
	o.Repository, o.ForgeAddr = repoT, strings.TrimPrefix(r.fake.srv.URL, "http://")
	r.stack = servetest.Start(t, o)
	r.fake.takeCalls()
	return r
}

// bindAttestationRoles adds the role bindings the listing's attestation filter needs.
func bindAttestationRoles(t *testing.T) {
	t.Helper()
	path := filepath.Join(os.Getenv("HOME"), ".config", "assay", "roster.env")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("ASSAY_TRUSTED_BOT_SLUGS=desk=example-desk:300000001,worker=example-worker:300000002\n")
	if cerr := f.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	deskkit.ReloadConfig()
	if !deskkit.IsAttestationRecord(deskkit.WorkerAttestationTitle+"x", "example-desk[bot]") {
		t.Fatal("the fixture roster does not bind the attestation roles")
	}
}

func (r *liveRig) set(rd fixtureRead) {
	r.fake.setCycle(fixtureCycle{Reads: map[string]fixtureRead{repoT: rd, repoA: {Issues: issues(7)}}})
}

type polled struct {
	out, err string
	code     int
	calls    int
}

func (r *liveRig) poll(t *testing.T, dir string, args ...string) polled {
	t.Helper()
	t.Setenv("INBOUND_MONITOR_STATE_DIR", dir)
	r.fake.takeCalls()
	var out, errb bytes.Buffer
	code := run(append([]string{"inbound"}, args...), &out, &errb)
	return polled{out.String(), errb.String(), code, r.fake.takeCalls()}
}

func (r *liveRig) pollLive(t *testing.T, repos ...string) polled {
	return r.poll(t, r.live, append([]string{"--live-copy", r.stack.ClientConfig}, repos...)...)
}

// TestLiveCopyEqualsDirectRead — the same forge history polled both ways gives the same stdout,
// exit code and state file at every step, across several pages, a new issue, an update, a close, a
// pull request in the listing and a dispatcher's attestation record.
func TestLiveCopyEqualsDirectRead(t *testing.T) {
	open := seq(1, 610) // three wire pages and seven forge pages
	open[10] = fixtureIssue{Number: 11, UpdatedAt: "2026-09-01T00:00:00Z", Title: deskkit.WorkerAttestationTitle + "x", Login: "example-desk[bot]"}
	open[11] = fixtureIssue{Number: 12, UpdatedAt: "2026-09-01T00:00:00Z", Title: deskkit.WorkerAttestationTitle + "x", Login: "someone-else"}
	open[12].Closed = true
	r := newLiveRig(t, fixtureRead{Issues: open, PRRows: 5}, maxAge, nil)

	steps := []struct {
		name   string
		change func()
		want   string
	}{
		{"seed", func() {}, "MONITOR-ARMED: 608\n"},
		{"quiet", func() {}, ""},
		{"new issue", func() {
			open = append([]fixtureIssue{{Number: 611, UpdatedAt: "2026-09-02T00:00:00Z"}}, open...)
		}, "INBOUND: " + repoT + "#611 2026-09-02T00:00:00Z\n"},
		{"update", func() { open[3].UpdatedAt = "2026-09-03T00:00:00Z" }, "INBOUND: " + repoT + "#3 2026-09-03T00:00:00Z\n"},
		{"close", func() { open[5].Closed, open[5].UpdatedAt = true, "2026-09-04T00:00:00Z" }, ""},
	}
	for _, step := range steps {
		step.change()
		r.set(fixtureRead{Issues: open, PRRows: 5})
		direct := r.poll(t, r.direct, repoT)
		time.Sleep(maxAge) // the copy may now be no older than the change
		live := r.pollLive(t, repoT)
		if direct.out != step.want || direct.code != 0 {
			t.Fatalf("%s: direct read gave exit %d:\n%s", step.name, direct.code, direct.out)
		}
		if live.out != direct.out || live.code != direct.code {
			t.Fatalf("%s: live copy gave exit %d:\n%s\nwant exit %d:\n%s\nstderr: %s", step.name, live.code, live.out, direct.code, direct.out, live.err)
		}
		if a, b := snapshotState(t, r.direct), snapshotState(t, r.live); len(a) != 1 || fmt.Sprint(a) != fmt.Sprint(b) {
			t.Fatalf("%s: the two state directories differ", step.name)
		}
		if !strings.Contains(live.err, "read from the live copy: complete, observed ") {
			t.Fatalf("%s: the copy's age was not shown: %q", step.name, live.err)
		}
	}
}

// TestLiveCopyOneWalk — 50 readers at once on a cold copy, then more commands on the warm one,
// cost the forge exactly one walk and its check for changes. Direct, the same work costs one walk each.
func TestLiveCopyOneWalk(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: seq(1, 250)}, time.Hour, nil)
	walk := r.poll(t, r.direct, repoT).calls
	if walk != 3 {
		t.Fatalf("one direct walk took %d requests, want 3", walk)
	}
	reader, _, err := splitLiveCopy([]string{liveCopyFlag, r.stack.ClientConfig}, &lockedBuffer{})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	answers, failures := make([]string, 50), make([]error, 50)
	for i := range answers {
		wg.Go(func() {
			keys, err := reader.keys(repoT)
			answers[i], failures[i] = strings.Join(sortC(keys), "\n"), err
		})
	}
	wg.Wait()
	for i := range answers {
		if failures[i] != nil || answers[i] != answers[0] || strings.Count(answers[i], "\n") != 249 {
			t.Fatalf("reader %d: %v, %d lines", i, failures[i], strings.Count(answers[i], "\n")+1)
		}
	}
	if calls := r.fake.takeCalls(); calls != walk+1 {
		t.Fatalf("50 identical reads made %d forge requests, want one walk of %d and one check", calls, walk)
	}
	for range 10 {
		if got := r.pollLive(t, repoT); got.code != 0 || got.calls != 0 {
			t.Fatalf("a warm read made %d forge requests, exit %d: %s", got.calls, got.code, got.out)
		}
	}
}

// TestLiveCopyTokenRenewal — GitHub honours an ETag only for the token that fetched it, so a
// refresh must not depend on one. A refresh after the operator renews the token file costs the
// same requests as a refresh under the old token, uses the new token at once, and neither sends a
// validator. An idle repository's refresh is one page either way.
func TestLiveCopyTokenRenewal(t *testing.T) {
	rows := seq(1, 250)
	for i := range rows[1:] {
		rows[i+1].UpdatedAt = "2026-08-01T00:00:00Z" // quiet since well before the newest one
	}
	r := newLiveRig(t, fixtureRead{Issues: rows}, maxAge, nil)
	refreshes := func(token string) int {
		t.Helper()
		time.Sleep(maxAge)
		got := r.pollLive(t, repoT)
		if got.code != 0 || !strings.HasSuffix(r.fake.lastAuth, " "+token) {
			t.Fatalf("exit %d, or the refresh did not use the current token:\n%s", got.code, got.out)
		}
		return got.calls
	}
	if got := r.pollLive(t, repoT); got.code != 0 || got.calls != 4 {
		t.Fatalf("cold walk: exit %d, %d requests, want 4", got.code, got.calls)
	}
	same := refreshes(servetest.Token)
	r.stack.RenewToken(t, "renewed-read-token")
	renewed := refreshes("renewed-read-token")
	if same != 1 || renewed != 1 {
		t.Fatalf("a refresh made %d requests under the same token and %d after renewal, want 1 and 1", same, renewed)
	}
	if r.fake.validators != 0 {
		t.Fatalf("%d requests carried a validator", r.fake.validators)
	}
}

// TestLiveCopyPartialWalk — a listing the walk cannot finish is a failed read, on a cold copy and
// over a good one. It is never an empty or a short set.
func TestLiveCopyPartialWalk(t *testing.T) {
	// The walk's page guard: 100 full pages and still more.
	endless := fixtureRead{Issues: seq(1, 10_001)}
	r := newLiveRig(t, endless, maxAge, func(l *refresh.Limits) { l.Cooldown, l.FailureTTL = 50*time.Millisecond, 50*time.Millisecond })
	cold := r.pollLive(t, repoT)
	if cold.code != 2 || !strings.HasPrefix(cold.out, "MONITOR-DEGRADED: "+repoT+" seed read FAILED (forge: ") || !strings.Contains(cold.out, "truncated") || hasState(r.live, repoT) {
		t.Fatalf("a partial cold walk gave exit %d:\n%s", cold.code, cold.out)
	}
	time.Sleep(maxAge)
	r.set(fixtureRead{Issues: issues(1, 2, 3)})
	if good := r.pollLive(t, repoT); good.code != 0 || good.out != "MONITOR-ARMED: 3\n" {
		t.Fatalf("a whole walk after a partial one gave exit %d:\n%s", good.code, good.out)
	}
	time.Sleep(maxAge)
	before := snapshotState(t, r.live)
	r.set(endless)
	again := r.pollLive(t, repoT)
	if again.code != 2 || !strings.HasPrefix(again.out, "MONITOR-DEGRADED: "+repoT+" read FAILED (forge: ") || !strings.HasSuffix(again.out, "keeping its previous 3 issue(s)\n") {
		t.Fatalf("a partial walk over a good copy gave exit %d:\n%s", again.code, again.out)
	}
	if fmt.Sprint(before) != fmt.Sprint(snapshotState(t, r.live)) {
		t.Fatal("a partial walk changed the baseline")
	}
}

// TestLiveCopyListMovesDuringWalk — an issue opened or closed between two pages makes the walk start
// over, so nothing is missed. A list that never holds still is a failed read.
func TestLiveCopyListMovesDuringWalk(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: seq(1, 250)}, time.Hour, nil)
	pages, moving := 0, false
	r.fake.moveList = func(rd *fixtureRead) {
		if pages++; pages == 2 || moving {
			rd.Issues = append(seq(250+pages, 250+pages), rd.Issues...)
		}
	}
	got := r.pollLive(t, repoT)
	if got.code != 0 || got.out != "MONITOR-ARMED: 251\n" || got.calls != 6 {
		t.Fatalf("one new issue mid-walk: exit %d, %d requests:\n%s", got.code, got.calls, got.out)
	}

	restless := newLiveRig(t, fixtureRead{Issues: seq(1, 250)}, time.Hour, nil)
	pages, moving = 0, true
	restless.fake.moveList = r.fake.moveList
	got = restless.pollLive(t, repoT)
	if got.code != 2 || !strings.Contains(got.out, "truncated") || got.calls != 6 || hasState(restless.live, repoT) {
		t.Fatalf("a list that never settled: exit %d, %d requests:\n%s", got.code, got.calls, got.out)
	}
}

// TestLiveCopyAssaySize — a repository of the size this was built for: 10,250 issues, 1,600 of them
// open, and 150 open pull requests. The REST walk of every state cannot finish it. This one costs a
// request per hundred open issues and one more, equals the direct read, and then costs one request a refresh.
func TestLiveCopyAssaySize(t *testing.T) {
	const open, all = 1600, 10_250
	rows := seq(1, all)
	for i := range rows {
		rows[i].UpdatedAt = time.Date(2026, 3, 1, 0, i, 0, 0, time.UTC).Format(time.RFC3339)
		rows[i].Closed = (i*open)/all == ((i+1)*open)/all // spreads the open ones over every page
	}
	r := newLiveRig(t, fixtureRead{Issues: rows, PRRows: 150}, 15*time.Second, nil)
	direct := r.poll(t, r.direct, repoT)
	cold := r.pollLive(t, repoT)
	if direct.out != fmt.Sprintf("MONITOR-ARMED: %d\n", open) || cold.out != direct.out || cold.code != 0 || direct.calls != 18 || cold.calls != 17 {
		t.Fatalf("direct %d requests, %q; live %d requests, exit %d, %q", direct.calls, direct.out, cold.calls, cold.code, cold.out)
	}
	if a, b := snapshotState(t, r.direct), snapshotState(t, r.live); fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatal("the two state directories differ")
	}
	time.Sleep(15 * time.Second)
	if again := r.pollLive(t, repoT); again.code != 0 || again.out != "" || again.calls != 1 {
		t.Fatalf("an idle refresh: exit %d, %d requests, %q", again.code, again.calls, again.out)
	}
}

// TestLiveCopyDropsDeletedIssue — a deleted or transferred issue has no update to see. It leaves
// with the next full walk, so within the policy's interval plus the age the reader accepts.
func TestLiveCopyDropsDeletedIssue(t *testing.T) {
	const interval = 6 * time.Second
	r := newLiveRig(t, fixtureRead{Issues: seq(1, 5)}, maxAge, func(l *refresh.Limits) { l.Refresh.FullInventoryInterval = interval })
	if got := r.pollLive(t, repoT); got.code != 0 {
		t.Fatalf("seed: exit %d:\n%s", got.code, got.out)
	}
	r.set(fixtureRead{Issues: append(seq(1, 2), seq(4, 5)...)})
	gone := time.Now()
	if direct := r.poll(t, r.direct, repoT); direct.out != "MONITOR-ARMED: 4\n" {
		t.Fatal(direct.out)
	}
	time.Sleep(maxAge) // an updated-since walk in between must not stretch the bound
	if got := r.pollLive(t, repoT); got.code != 0 {
		t.Fatalf("between: exit %d:\n%s", got.code, got.out)
	}
	time.Sleep(time.Until(gone.Add(interval + maxAge)))
	got := r.pollLive(t, repoT)
	if a, b := snapshotState(t, r.direct), snapshotState(t, r.live); got.code != 0 || fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatalf("a deleted issue outlived the stated bound: exit %d, %v", got.code, b)
	}
}

// TestLiveCopyLifetimeAllowance — the source's lifetime request count is a fixed rule. The server
// keeps to it and the reader is told what is left, and at zero that an operator must act.
func TestLiveCopyLifetimeAllowance(t *testing.T) {
	r := newLiveRigWith(t, fixtureRead{Issues: seq(1, 250)}, servetest.Options{MaxAge: maxAge, Requests: 5, Limits: func(l *refresh.Limits) {
		l.Cooldown, l.FailureTTL = 50*time.Millisecond, 50*time.Millisecond
	}})
	const spent = "an operator must act: it has used its lifetime allowance of forge requests (0 of 5 lifetime forge requests left)"
	if got := r.pollLive(t, repoT); got.code != 0 || got.calls != 4 {
		t.Fatalf("cold: exit %d, %d requests:\n%s", got.code, got.calls, got.out)
	}
	time.Sleep(maxAge)
	r.set(fixtureRead{Status: 502, Message: "bad gateway"})
	if got := r.pollLive(t, repoT); got.calls != 1 || got.code != 2 || !strings.Contains(got.out, spent) {
		t.Fatalf("last request: exit %d, %d requests:\n%s", got.code, got.calls, got.out)
	}
	r.set(fixtureRead{Issues: seq(1, 250)})
	time.Sleep(100 * time.Millisecond)
	if got := r.pollLive(t, repoT); got.calls != 0 || got.code != 2 || !strings.Contains(got.out, spent) {
		t.Fatalf("past the allowance: exit %d, %d requests:\n%s", got.code, got.calls, got.out)
	}
}

// TestLiveCopyOutage — with the forge down behind the server, many readers share one failed
// attempt; with the server down, they make none. Both say unavailable, keep the baseline and leave
// a repository that is not in the file on its own direct read.
func TestLiveCopyOutage(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: issues(1, 2)}, maxAge, nil)
	if got := r.pollLive(t, repoT); got.code != 0 {
		t.Fatalf("seed: exit %d:\n%s", got.code, got.out)
	}
	degraded := func(when string, got polled, calls int) {
		t.Helper()
		if got.code != 2 || !strings.Contains(got.out, "MONITOR-DEGRADED: "+repoT+" read FAILED (forge: live copy unavailable for "+repoT) ||
			!strings.HasSuffix(got.out, "keeping its previous 2 issue(s)\n") || got.calls != calls {
			t.Fatalf("%s: exit %d, %d forge requests (want %d):\n%s", when, got.code, got.calls, calls, got.out)
		}
	}
	time.Sleep(maxAge)
	r.set(fixtureRead{Status: 502, Message: "bad gateway"})
	degraded("forge down, first reader", r.pollLive(t, repoT), 1)
	for range 5 {
		degraded("forge down, later reader", r.pollLive(t, repoT), 0)
	}
	r.set(fixtureRead{Issues: issues(1, 2)})
	r.stack.StopServer(t)
	for range 5 {
		degraded("server down", r.pollLive(t, repoT), 0)
	}
	both := r.pollLive(t, repoT, repoA)
	if both.code != 2 || both.calls != 1 || !hasState(r.live, repoA) {
		t.Fatalf("an unlisted repository did not keep its direct read: exit %d, %d requests:\n%s", both.code, both.calls, both.out)
	}
}

// TestLiveCopyRevoked — a withdrawn grant blocks rows the copy already holds, at once and without a
// forge request.
func TestLiveCopyRevoked(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: issues(1, 2)}, time.Hour, nil)
	if got := r.pollLive(t, repoT); got.code != 0 || got.out != "MONITOR-ARMED: 2\n" {
		t.Fatalf("seed: exit %d:\n%s", got.code, got.out)
	}
	r.stack.Revoke(t)
	got := r.pollLive(t, repoT)
	if got.code != 2 || got.calls != 0 || !strings.Contains(got.out, "holds no current grant") || got.err != "" {
		t.Fatalf("after revocation: exit %d, %d requests:\n%s%s", got.code, got.calls, got.out, got.err)
	}
}

// TestLiveCopyIsOptIn — the switch: no flag, no live copy; a flag that cannot be honoured is a
// precondition failure with no read at all.
func TestLiveCopyIsOptIn(t *testing.T) {
	t.Setenv("INBOUND_MONITOR_STATE_DIR", filepath.Join(t.TempDir(), "state"))
	plantRoster(t, []string{repoT})
	stubSessionIdentity(t, "worker", "x-direct-token", nil)
	fake := newForgeFake(t)
	fake.setCycle(fixtureCycle{Reads: map[string]fixtureRead{repoT: {Issues: issues(1)}}})
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	entry := `{"repository":"` + repoT + `","socket":"/x/s","grantSocket":"/x/g","maxAgeMs":1000,"timeoutMs":1000}`
	for name, args := range map[string][]string{
		"no value":     {liveCopyFlag},
		"relative":     {liveCopyFlag, "client.json"},
		"missing":      {liveCopyFlag, filepath.Join(dir, "none.json")},
		"twice":        {liveCopyFlag, "/x/a", liveCopyFlag, "/x/b"},
		"wrong schema": {liveCopyFlag, write("schema.json", `{"schema":"v0","repositories":[`+entry+`]}`)},
		"empty":        {liveCopyFlag, write("empty.json", `{"schema":"forge-live-copy-v1","repositories":[]}`)},
		"unknown key":  {liveCopyFlag, write("key.json", `{"schema":"forge-live-copy-v1","fallback":true,"repositories":[`+entry+`]}`)},
		"repeated":     {liveCopyFlag, write("twice.json", `{"schema":"forge-live-copy-v1","repositories":[`+entry+`,`+entry+`]}`)},
		"no age":       {liveCopyFlag, write("age.json", `{"schema":"forge-live-copy-v1","repositories":[`+strings.Replace(entry, "1000", "0", 1)+`]}`)},
	} {
		var out, errb bytes.Buffer
		if code := run(append([]string{"inbound", repoT}, args...), &out, &errb); code != 1 || out.Len() != 0 || !strings.Contains(errb.String(), liveCopyFlag) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out.String(), errb.String())
		}
	}
	if calls := fake.takeCalls(); calls != 0 {
		t.Fatalf("a refused flag still made %d forge requests", calls)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"inbound", repoT}, &out, &errb); code != 0 || out.String() != "MONITOR-ARMED: 1\n" || errb.Len() != 0 || fake.takeCalls() != 1 {
		t.Fatalf("without the flag: exit %d, %q, %q", code, out.String(), errb.String())
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
