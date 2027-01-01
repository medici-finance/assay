package main

// atonce_test.go — many deskpost processes on one host at once, against the in-repo fake forge
// with a fixed delay per request. The commands run as real processes sharing one state
// directory, because the audit lock, the ledger and the budget they contend for are per host,
// not per goroutine.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// childEnv carries one child's whole job: where its forge is, whose HOME it shares, its argv.
const childEnv = "DESKPOST_ATONCE_CHILD"

type childJob struct {
	Base, Home string
	Args       []string
	Queued     string // a file the child creates once it waits for the audit lock
}

// TestAtOnceChild is not a test: it is the body of a child process started by startPost.
func TestAtOnceChild(t *testing.T) {
	raw := os.Getenv(childEnv)
	if raw == "" {
		t.Skip("runs only as a child of the at-once tests")
	}
	var job childJob
	if err := json.Unmarshal([]byte(raw), &job); err != nil {
		t.Fatal(err)
	}
	_ = os.Setenv("HOME", job.Home)
	_ = os.Setenv("USERPROFILE", job.Home)
	deskkit.ReloadConfig()
	forgeAPIBase = job.Base
	lockQueued = func() { _ = os.WriteFile(job.Queued, nil, 0o600) }
	os.Exit(run(job.Args))
}

// slowForge serves f with a fixed delay per request and counts what is in flight.
type slowForge struct {
	delay    time.Duration
	mu       sync.Mutex // held while the fake answers; a test changes its fixture under it
	inFlight atomic.Int64
	peak     atomic.Int64
	requests atomic.Int64
}

func (s *slowForge) serve(t *testing.T, f *fakeGH) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requests.Add(1)
		n := s.inFlight.Add(1)
		defer s.inFlight.Add(-1)
		for {
			p := s.peak.Load()
			if n <= p || s.peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(s.delay)
		s.mu.Lock()
		defer s.mu.Unlock()
		f.handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// readyFixture is a change that is one flip away from ready.
func readyFixture() *fakeGH {
	return &fakeGH{
		pullHeads: []string{testHead}, prState: "open", prDraft: true, prNodeID: "PR_node_1",
		files: []string{"docs/desk-tools.md"}, status: greenStatus(),
		reviews: []reviewInfo{appReview("APPROVED", testHead, okReviewBody)},
	}
}

type postRun struct {
	code     int
	wall     time.Duration
	out, err string
}

type startedPost struct {
	cmd      *exec.Cmd
	out, err bytes.Buffer
	began    time.Time
	queued   string
}

func startPost(t *testing.T, base string, args ...string) *startedPost {
	t.Helper()
	queued := filepath.Join(t.TempDir(), "queued")
	job, err := json.Marshal(childJob{Base: base, Home: os.Getenv("HOME"), Args: args, Queued: queued})
	if err != nil {
		t.Fatal(err)
	}
	p := &startedPost{cmd: exec.Command(os.Args[0], "-test.run=^TestAtOnceChild$"), began: time.Now(), queued: queued}
	p.cmd.Env = append(os.Environ(), childEnv+"="+string(job))
	p.cmd.Stdout, p.cmd.Stderr = &p.out, &p.err
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return p
}

// waitQueued returns once the command waits for the audit lock.
func (p *startedPost) waitQueued(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(60 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(p.queued); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the command never waited for the audit lock")
		}
	}
}

func (p *startedPost) wait() postRun {
	_ = p.cmd.Wait()
	return postRun{code: p.cmd.ProcessState.ExitCode(), wall: time.Since(p.began), out: p.out.String(), err: p.err.String()}
}

// postAtOnce starts every argv together, one forge each, and waits for all of them.
func postAtOnce(t *testing.T, bases []string, argv [][]string) []postRun {
	t.Helper()
	started := make([]*startedPost, len(argv))
	for i := range argv {
		started[i] = startPost(t, bases[i], argv[i]...)
	}
	runs := make([]postRun, len(argv))
	var wg sync.WaitGroup
	for i, p := range started {
		wg.Add(1)
		go func() { defer wg.Done(); runs[i] = p.wait() }()
	}
	wg.Wait()
	return runs
}

// TestMeasurePost is a measurement, not a check: DESKPOST_MEASURE names what to run and it
// prints the numbers.
//
//	DESKPOST_MEASURE=one  one ready, review and comment, rehearsed and real
//	DESKPOST_MEASURE=many N ready at once on N changes (DESKPOST_MEASURE_N, default 20)
func TestMeasurePost(t *testing.T) {
	mode := os.Getenv("DESKPOST_MEASURE")
	if mode == "" {
		t.Skip("set DESKPOST_MEASURE to measure")
	}
	delay := 350 * time.Millisecond
	if mode == "one" {
		setupFake(t)
		body := writeBody(t, "rev.md", okReviewBody)
		note := writeBody(t, "note.md", "a plain note\n")
		for _, tc := range []struct {
			name string
			args []string
		}{
			{"ready --dry-run", []string{"ready", exampleRepo, "1", "--dry-run"}},
			{"ready", []string{"ready", exampleRepo, "1"}},
			{"review --dry-run", append(reviewArgs(exampleRepo, "1", "approve", testHead, body), "--dry-run")},
			{"review", reviewArgs(exampleRepo, "1", "approve", testHead, body)},
			{"comment --dry-run", []string{"comment", exampleRepo, "1", "--body-file", note, "--dry-run"}},
			{"comment", []string{"comment", exampleRepo, "1", "--body-file", note}},
		} {
			f := readyFixture()
			if strings.HasPrefix(tc.name, "review") {
				f.reviews = nil
			}
			s := &slowForge{delay: delay}
			r := startPost(t, s.serve(t, f), tc.args...).wait()
			fmt.Printf("MEASURE %-18s exit=%d requests=%d wall=%.2fs\n", tc.name, r.code, s.requests.Load(), r.wall.Seconds())
		}
		return
	}
	n := 20
	if v, err := strconv.Atoi(os.Getenv("DESKPOST_MEASURE_N")); err == nil {
		n = v
	}
	setupFake(t)
	s := &slowForge{delay: delay}
	bases, argv := make([]string, n), make([][]string, n)
	for i := range argv {
		bases[i] = s.serve(t, readyFixture())
		argv[i] = []string{"ready", exampleRepo, strconv.Itoa(i + 1)}
		if os.Getenv("DESKPOST_MEASURE_DRY") != "" {
			argv[i] = append(argv[i], "--dry-run")
		}
	}
	began := time.Now()
	runs := postAtOnce(t, bases, argv)
	total := time.Since(began)
	codes := map[int]int{}
	var walls []float64
	for _, r := range runs {
		codes[r.code]++
		walls = append(walls, r.wall.Seconds())
	}
	sort.Float64s(walls)
	fmt.Printf("MEASURE %d ready at once: exits=%v total=%.1fs median=%.1fs slowest=%.1fs requests=%d peak-in-flight=%d\n",
		n, codes, total.Seconds(), walls[len(walls)/2], walls[len(walls)-1], s.requests.Load(), s.peak.Load())
}
