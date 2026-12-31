//go:build unix

package main

// livecopy_faults_test.go — what a reader of the live copy is told, and whether the copy comes back,
// after faults that a direct read shrugs off. Same rig as livecopy_test.go.

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/forgeread/refresh"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/servetest"
)

func quick(l *refresh.Limits) { l.Cooldown, l.FailureTTL = 50*time.Millisecond, 50*time.Millisecond }

// recovers polls until the copy answers again and fails if it never does.
func (r *liveRig) recovers(t *testing.T, within time.Duration) {
	t.Helper()
	var got polled
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		if got = r.pollLive(t, repoT); got.code == 0 {
			return
		}
	}
	t.Fatalf("no answer %s after the fault ended: exit %d, %s", within, got.code, got.out)
}

// told fails unless a failed read names its cause and asks an operator to act, or does not.
func (r *liveRig) told(t *testing.T, cause string, calls int, operator bool) {
	t.Helper()
	got := r.pollLive(t, repoT)
	if got.code != 2 || got.calls != calls || !strings.Contains(got.out, cause) || strings.Contains(got.out, "an operator must act") != operator {
		t.Fatalf("exit %d, %d requests (want %d), and not %q:\n%s", got.code, got.calls, calls, cause, got.out)
	}
}

// TestLiveCopySwapDuringWalk — one issue closes and an older one reopens between two pages. The
// total, the row count and the order all stay right, so only the check after the walk can see it.
func TestLiveCopySwapDuringWalk(t *testing.T) {
	newest := time.Now().UTC().Add(-time.Second).Format(time.RFC3339)
	for name, stamp := range map[string]string{"later stamps": time.Now().UTC().Format(time.RFC3339), "the same second as the newest update": newest} {
		t.Run(name, func(t *testing.T) {
			rows := seq(1, 250)
			rows[29].Closed, rows[99].UpdatedAt = true, newest
			r := newLiveRig(t, fixtureRead{Issues: rows}, time.Hour, nil)
			pages := 0
			r.fake.moveList = func(rd *fixtureRead) {
				if pages++; pages == 2 {
					rd.Issues = slices.Clone(rd.Issues)
					rd.Issues[49].Closed, rd.Issues[49].UpdatedAt = true, stamp
					rd.Issues[29].Closed, rd.Issues[29].UpdatedAt = false, stamp
				}
			}
			got := r.pollLive(t, repoT)
			direct := r.poll(t, r.direct, repoT)
			if a, b := fmt.Sprint(snapshotState(t, r.direct)), fmt.Sprint(snapshotState(t, r.live)); got.code != 0 || got.out != direct.out || a != b || got.calls != 4 {
				t.Fatalf("exit %d, %d requests, #30 listed %v, #50 listed %v", got.code, got.calls, strings.Contains(b, "#30 "), strings.Contains(b, "#50 "))
			}
		})
	}
}

// TestLiveCopyManyIssuesInOneSecond — a bulk edit gives more than a page of issues the newest
// stamp. Just after it the check takes two pages, is made twice and settles; later it takes one page.
func TestLiveCopyManyIssuesInOneSecond(t *testing.T) {
	rows := seq(1, 250)
	for stamp, calls := range map[string]int{time.Now().UTC().Format(time.RFC3339): 7, "2026-09-05T00:00:00Z": 4} {
		for i := range rows[:150] {
			rows[i].UpdatedAt = stamp
		}
		r := newLiveRig(t, fixtureRead{Issues: rows}, time.Hour, nil)
		if got := r.pollLive(t, repoT); got.code != 0 || got.out != "MONITOR-ARMED: 250\n" || got.calls != calls {
			t.Fatalf("stamp %s: exit %d, %d requests, want %d: %s", stamp, got.code, got.calls, calls, got.out)
		}
	}
}

// TestLiveCopySlowForgeRecovers — a forge answer that outlasts the refresh is recorded late, so the
// copy comes back by itself.
func TestLiveCopySlowForgeRecovers(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: seq(1, 250)}, maxAge, func(l *refresh.Limits) {
		quick(l)
		l.FillTimeout, l.WaitTimeout = 6*time.Second, 7*time.Second
	})
	pages := 0
	r.fake.moveList = func(*fixtureRead) {
		if pages++; pages <= 3 {
			time.Sleep(2500 * time.Millisecond)
		}
	}
	if got := r.pollLive(t, repoT); got.code != 2 {
		t.Fatalf("the walk was meant to outlast its limit: exit %d", got.code)
	}
	r.recovers(t, 20*time.Second)
}

// TestLiveCopyDatabaseLossRecovers — the database goes away while the forge answers, or between two
// requests, for less and for more than the refresh may take. A running server records what it knows
// once the database is back.
func TestLiveCopyDatabaseLossRecovers(t *testing.T) {
	for name, away := range map[string]time.Duration{"within the refresh": 2 * time.Second, "past it": 9 * time.Second} {
		t.Run(name, func(t *testing.T) {
			r := newLiveRig(t, fixtureRead{Issues: seq(1, 5)}, maxAge, func(l *refresh.Limits) {
				quick(l)
				l.FillTimeout, l.WaitTimeout = 6*time.Second, 7*time.Second
			})
			first := true
			r.fake.moveList = func(*fixtureRead) {
				if first {
					first = false
					r.stack.CutDatabase()
					time.AfterFunc(away, r.stack.RestoreDatabase)
				}
			}
			if got := r.pollLive(t, repoT); got.code != 2 {
				t.Fatalf("an answer without a database: %s", got.out)
			}
			time.Sleep(away)
			r.recovers(t, 20*time.Second)
		})
	}
}

// TestLiveCopyQuotaEndsDuringWalk — the app's hourly quota runs out between two pages and GitHub
// says when it resets. That ends by itself, so the copy must too, and it does not ask before then.
func TestLiveCopyQuotaEndsDuringWalk(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: seq(1, 250)}, maxAge, quick)
	reset := time.Now().Add(6 * time.Second)
	r.fake.header = func(h http.Header) {
		h.Set("X-RateLimit-Remaining", "0")
		h.Set("X-RateLimit-Reset", fmt.Sprint(reset.Unix()))
	}
	r.told(t, "(rate-limited)", 1, false)
	r.told(t, "no complete, current answer", 0, false)
	r.fake.header = nil
	r.recovers(t, 20*time.Second)
}

// TestLiveCopyQuotaResetReached — GitHub states the reset as a whole second on its own clock, so that
// second can already have begun, or be over on this clock, while the quota is still used up. It is a
// pause all the same: no reader is told to call an operator, the copy comes back, and few requests go
// out before it does.
func TestLiveCopyQuotaResetReached(t *testing.T) {
	const ahead = 3 * time.Second // this machine's clock against the one the reset is stated on
	for name, c := range map[string]struct {
		date    time.Duration // the answer's Date against this machine's clock
		refused time.Duration // how long GitHub refuses; zero is one good answer that used up the quota
		most    int32
	}{
		"the last request in the reset second":   {most: 1},
		"this clock is ahead":                    {date: -ahead, refused: 5 * time.Second, most: 2},
		"the reset is over by the answer's Date": {refused: 5 * time.Second, most: 4},
	} {
		t.Run(name, func(t *testing.T) {
			good := fixtureRead{Issues: seq(1, 5)}
			r := newLiveRig(t, good, time.Second, quick)
			end, reset, spent := time.Now().Add(c.refused), time.Now().Add(c.refused-ahead), atomic.Int32{}
			if c.refused == 0 {
				reset = end
			}
			r.fake.header = func(h http.Header) { // the fake's lock is held
				h.Set("Date", time.Now().Add(c.date).UTC().Format(http.TimeFormat))
				read := good
				if time.Now().Before(end) {
					read = fixtureRead{Status: 403, Message: "API rate limit exceeded"}
				} else if c.refused > 0 || spent.Load() > 0 {
					r.fake.cycle.Reads[repoT] = good
					return
				}
				r.fake.cycle.Reads[repoT] = read
				spent.Add(1)
				h.Set("X-RateLimit-Remaining", "0")
				h.Set("X-RateLimit-Reset", fmt.Sprint(reset.Unix()))
			}
			for began := time.Now(); ; time.Sleep(300 * time.Millisecond) {
				got := r.pollLive(t, repoT)
				if strings.Contains(got.out, "an operator must act") {
					t.Fatalf("a quota with a stated reset stopped the copy for good: %s", got.out)
				}
				if since := time.Since(began); got.code == 0 && got.calls > 0 && since > c.refused+time.Second {
					break
				} else if since > 25*time.Second {
					t.Fatalf("the copy did not come back: %s", got.out)
				}
			}
			if n := spent.Load(); n > c.most {
				t.Fatalf("%d requests while the quota was used up, want at most %d", n, c.most)
			}
		})
	}
}

// TestLiveCopyWindowBudgetEndsDuringWalk — the same for the operator's own budget per window.
func TestLiveCopyWindowBudgetEndsDuringWalk(t *testing.T) {
	r := newLiveRigWith(t, fixtureRead{Issues: seq(1, 250)}, servetest.Options{MaxAge: maxAge, PerWindow: 5, Limits: func(l *refresh.Limits) {
		quick(l)
		l.FillWindow = 20 * time.Second
	}})
	if got := r.pollLive(t, repoT); got.code != 0 || got.calls != 4 {
		t.Fatalf("seed: exit %d, %d requests: %s", got.code, got.calls, got.out)
	}
	time.Sleep(maxAge)
	r.told(t, "(rate-limited)", 1, false)
	r.recovers(t, 40*time.Second)
}

// TestLiveCopyStopsOnPlain403 — the gate's rule is to ask no more after a refusal that does not say
// when to ask again. Nothing at run time ends that, so the reader and the start-up lines must say so.
func TestLiveCopyStopsOnPlain403(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: seq(1, 5)}, maxAge, quick)
	const cause = "an operator must act: one answer from the forge limited requests without a usable time to ask again"
	r.set(fixtureRead{Status: 403, Message: "Resource not accessible by integration"})
	r.told(t, cause, 1, true)
	r.set(fixtureRead{Issues: seq(1, 5)})
	time.Sleep(time.Second)
	r.told(t, cause, 0, true)
	r.stack.StopServer(t)
	r.stack.StartServer(t)
	r.told(t, cause, 0, true)
	if !strings.Contains(r.stack.Started, "forgeserve: STOPPED: ") || !strings.Contains(r.stack.Started, "without a usable time to ask again") {
		t.Fatalf("the start-up lines do not name the stop:\n%s", r.stack.Started)
	}
}

// TestLiveCopyStopsOnLostRequest — a server that ends before it can record a request leaves nobody
// who knows how it went. That too stops the source, and must be said.
func TestLiveCopyStopsOnLostRequest(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: seq(1, 5)}, maxAge, func(l *refresh.Limits) {
		quick(l)
		l.FillTimeout, l.WaitTimeout = 6*time.Second, 7*time.Second
	})
	r.fake.moveList = func(*fixtureRead) { r.stack.CutDatabase() }
	if got := r.pollLive(t, repoT); got.code != 2 {
		t.Fatalf("an answer without a database: %s", got.out)
	}
	r.stack.StopServer(t)
	r.fake.moveList = nil
	r.stack.RestoreDatabase()
	time.Sleep(6 * time.Second)
	r.stack.StartServer(t)
	r.told(t, "an operator must act: it stopped or lost its database during a forge request", 0, true)
	if !strings.Contains(r.stack.Started, "forgeserve: STOPPED: ") {
		t.Fatalf("the start-up lines do not name the stop:\n%s", r.stack.Started)
	}
}

// TestLiveCopyFull — closed issues keep their place in the copy, so it can pass maxRecords with few
// issues open. The reader is told at once, later polls cost nothing, and a larger limit ends it.
func TestLiveCopyFull(t *testing.T) {
	r := newLiveRigWith(t, fixtureRead{Issues: seq(1, 10)}, servetest.Options{MaxAge: maxAge, Stopped: true, Limits: quick})
	r.stack.ServerConfig.Limits.MaxRecords = 15
	r.stack.StartServer(t)
	if got := r.pollLive(t, repoT); got.code != 0 {
		t.Fatalf("seed: %s", got.out)
	}
	rows := seq(1, 20)
	for i := range rows[:10] {
		rows[i].Closed, rows[i].UpdatedAt = true, "2026-09-05T00:00:00Z"
	}
	r.set(fixtureRead{Issues: rows})
	time.Sleep(maxAge)
	const cause = "an operator must act: the copy has reached limits.maxRecords or limits.maxBytes"
	began := time.Now()
	r.told(t, cause, 1, true)
	if took := time.Since(began); took > 20*time.Second {
		t.Fatalf("the reader waited %s for a refusal", took)
	}
	time.Sleep(100 * time.Millisecond)
	r.told(t, cause, 0, true)
	r.stack.StopServer(t)
	r.stack.ServerConfig.Limits.MaxRecords = 5
	r.stack.StartServer(t)
	r.told(t, cause, 0, true)
	if !strings.Contains(r.stack.Started, "holds 10 of at most 5 issues, closed ones included") {
		t.Fatalf("the start-up lines do not give the size:\n%s", r.stack.Started)
	}
	r.stack.StopServer(t)
	r.stack.ServerConfig.Limits.MaxRecords = 100
	r.stack.StartServer(t)
	r.recovers(t, 20*time.Second)
}

// TestLiveCopyNamesOddTimes — a stamp the copy cannot take makes a failed read that says why and
// ends once the forge's answer fits again.
func TestLiveCopyNamesOddTimes(t *testing.T) {
	r := newLiveRig(t, fixtureRead{Issues: seq(1, 5)}, maxAge, func(l *refresh.Limits) { quick(l); l.Refresh.FullInventoryInterval = time.Second })
	if got := r.pollLive(t, repoT); got.code != 0 {
		t.Fatalf("seed: %s", got.out)
	}
	odd := func(stamp, cause string) {
		t.Helper()
		time.Sleep(maxAge)
		rows := seq(1, 5)
		rows[2].UpdatedAt = stamp
		r.set(fixtureRead{Issues: rows})
		r.told(t, cause, 1, false)
		r.set(fixtureRead{Issues: seq(1, 5)})
		r.recovers(t, 20*time.Second)
	}
	odd(time.Now().Add(time.Hour).UTC().Format(time.RFC3339), "an issue's update time is later than the server's clock")
	odd("2026-08-01T00:00:00Z", "an issue whose update time went back")
}
