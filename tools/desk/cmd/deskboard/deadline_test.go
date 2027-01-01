package main

// deadline_test.go — `throughput --deadline` against reads that do not return: the table is
// still printed, and it names what was not read.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// hangGate returns the channel a hung fake read waits on. It is closed, and the reads the
// deadline left behind are waited for, before the test's fakes and environment are restored.
// Call it after every other fixture.
func hangGate(t *testing.T) <-chan struct{} {
	t.Helper()
	gate := make(chan struct{})
	t.Cleanup(func() {
		close(gate)
		lateReads.Wait()
	})
	return gate
}

// hangQueues makes the review-queue read of every repository hang picks block until the test
// ends. The others answer from the fixture.
func hangQueues(t *testing.T, hang func(repo string) bool) {
	t.Helper()
	var gate <-chan struct{}
	stubForgeList(t, func(repo string) (*deskkit.OpenChanges, error) {
		if hang(repo) {
			<-gate
		}
		return (&fakeForge{repo: repo}).ListOpenChanges(deskkit.ForgeRepo{})
	})
	gate = hangGate(t)
}

// cutThroughput runs throughput and fails if it prints nothing while a read hangs.
func cutThroughput(t *testing.T, args ...string) throughputReport {
	t.Helper()
	var out, errb bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- run(append([]string{"throughput"}, args...), &out, &errb) }()
	select {
	case code := <-done:
		if code != deskkit.ExitOK {
			t.Fatalf("throughput exited %d: %s", code, errb.String())
		}
	case <-time.After(40 * time.Second):
		t.Fatal("throughput printed no table while a read hung")
	}
	var rep throughputReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("throughput output is not JSON: %v\n%s", err, out.String())
	}
	return rep
}

// regression: #9253
func TestThroughput_DeadlinePartial(t *testing.T) {
	throughputFixture(t)
	full := stage(t, runThroughput(t), "review")
	repos := deskkit.AllowedRepos()
	if full.Depth == nil || *full.Depth != len(repos) {
		t.Fatalf("control: want one waiting PR per repository, got depth %v of %d", full.Depth, len(repos))
	}
	slow := repos[0]
	hangQueues(t, func(repo string) bool { return repo == slow })

	rep := cutThroughput(t, "--deadline", "8s")

	rev := stage(t, rep, "review")
	if rev.Depth == nil || *rev.Depth != len(repos)-1 {
		t.Errorf("review depth = %v, want %d from the repositories that finished (%s)", rev.Depth, len(repos)-1, rev.Blind)
	}
	if !strings.Contains(rev.Partial, "could-not-check 1 of ") || !strings.HasSuffix(rev.Partial, ": "+slow) {
		t.Errorf("review partial must name the one unread repository %s, got %q", slow, rev.Partial)
	}
	for _, name := range []string{"dispatch", "verify"} {
		if s := stage(t, rep, name); s.Depth == nil {
			t.Errorf("%s was not read although only the review sweep hung: %s", name, s.Blind)
		}
	}
	if !strings.HasPrefix(rep.Advice, "COVERAGE-GAP") || rep.Bottleneck != "" {
		t.Errorf("a partial read must advise no widening, got bottleneck %q advice %q", rep.Bottleneck, rep.Advice)
	}
}

// regression: #9253
func TestThroughput_DeadlineNoRepo(t *testing.T) {
	throughputFixture(t)
	hangQueues(t, func(string) bool { return true })

	rep := cutThroughput(t, "--deadline", "8s")

	rev := stage(t, rep, "review")
	if rev.Depth != nil {
		t.Errorf("review depth = %d with no repository read, want could-not-check, never a number", *rev.Depth)
	}
	for _, repo := range deskkit.AllowedRepos() {
		if !strings.Contains(rev.Blind, repo) {
			t.Errorf("review note does not name unread repository %s: %q", repo, rev.Blind)
		}
	}
	if rep.StagesRead != 2 {
		t.Errorf("stages read = %d, want dispatch and verify", rep.StagesRead)
	}
}

// A statusgen queue read that hangs costs the stages it and every later read feed, not the
// table.
// regression: #9253
func TestThroughput_HungStatusgen(t *testing.T) {
	throughputFixture(t)
	release := filepath.Join(t.TempDir(), "release")
	real := os.Getenv(statusgenBinEnv)
	shim := filepath.Join(t.TempDir(), "statusgen")
	body := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then exec '" + real + "' \"$@\"; fi\n" +
		"while [ ! -f '" + release + "' ]; do sleep 0.1; done\nexit 1\n"
	if err := os.WriteFile(shim, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(statusgenBinEnv, shim)
	t.Cleanup(func() {
		if err := os.WriteFile(release, nil, 0o600); err != nil {
			t.Error(err)
		}
		lateReads.Wait()
	})

	rep := cutThroughput(t, "--deadline", "3s")

	for _, name := range []string{"dispatch", "verify", "review"} {
		s := stage(t, rep, name)
		if s.Depth != nil || !strings.Contains(s.Blind, "--deadline") {
			t.Errorf("%s: depth %v note %q, want could-not-check naming the deadline", name, s.Depth, s.Blind)
		}
	}
	if !strings.HasPrefix(rep.Advice, "COULD-NOT-CHECK") {
		t.Errorf("advice = %q, want COULD-NOT-CHECK", rep.Advice)
	}
}

// A reused review observation still runs one statusgen read, for the scores its policy digest
// covers. When that hangs the review depth is lost, not the table.
// regression: #9253
func TestThroughput_HungObservation(t *testing.T) {
	throughputFixture(t)
	t.Setenv("DESKBOARD_GH_PRLIST_JSON", "[]")
	plantFixtureForges(t)
	scratch, err := boardScratch()
	if err != nil {
		t.Fatal(err)
	}
	obs := filepath.Join(scratch, "observation.json")
	var out, errb bytes.Buffer
	if code := run([]string{"review-queue", "--out", obs}, &out, &errb); code != deskkit.ExitOK {
		t.Fatalf("review-queue exited %d: %s", code, errb.String())
	}
	if s := stage(t, runThroughput(t, "--review-observation", obs), "review"); s.Depth == nil {
		t.Fatalf("control: the observation gives no review depth: %s", s.Blind)
	}
	prev := execGateScores
	t.Cleanup(func() { execGateScores = prev })
	gate := hangGate(t) // after the restore, so the read it holds ends first
	execGateScores = func() ([]byte, error) {
		<-gate
		return prev()
	}

	rep := cutThroughput(t, "--review-observation", obs, "--deadline", "8s")

	if s := stage(t, rep, "review"); s.Depth != nil || !strings.Contains(s.Blind, "--deadline") {
		t.Errorf("review: depth %v note %q, want could-not-check naming the deadline", s.Depth, s.Blind)
	} else if !strings.Contains(s.DepthNote, "observation at unknown;") {
		t.Errorf("review depth note %q must give the unread cutoff as unknown", s.DepthNote)
	}
	for _, name := range []string{"dispatch", "verify"} {
		if s := stage(t, rep, name); s.Depth == nil {
			t.Errorf("%s was not read although only the observation read hung: %s", name, s.Blind)
		}
	}
}

// regression: #9253
func TestThroughput_HungOrders(t *testing.T) {
	throughputFixture(t)
	prev := standingOrders
	t.Cleanup(func() { standingOrders = prev })
	gate := hangGate(t) // after the restore, so the read it holds ends first
	standingOrders = func(string) *orders.List {
		<-gate
		return &orders.List{}
	}

	rep := cutThroughput(t, "--deadline", "2s")

	if rep.StagesRead != 0 {
		t.Errorf("stages read = %d, want none: no read starts once the deadline has passed", rep.StagesRead)
	}
	for _, s := range rep.Stages {
		if !strings.Contains(s.Blind, "ORDERS UNREAD") {
			t.Errorf("%s does not say the standing orders were not read: %q", s.Stage, s.Blind)
		}
	}
}

// Throughput prints no branch health, so it does not spend its deadline reading it.
// regression: #9253
func TestThroughput_NoHealthProbe(t *testing.T) {
	throughputFixture(t)
	var calls atomic.Int32
	forgeHooks.recentCommits = func(string, int) ([]deskkit.RepoCommit, error) {
		calls.Add(1)
		return nil, nil
	}
	t.Cleanup(func() { forgeHooks.recentCommits = nil })

	runThroughput(t)

	if n := calls.Load(); n != 0 {
		t.Errorf("throughput read default-branch commits %d times, want 0", n)
	}
}

func TestThroughput_DeadlineFlag(t *testing.T) {
	throughputFixture(t)
	for _, args := range [][]string{
		{"actions", "--deadline", "1s"},
		{"throughput", "--deadline", "-1s"},
		{"throughput", "--deadline", "soon"},
	} {
		var out, errb bytes.Buffer
		if code := run(args, &out, &errb); code != deskkit.ExitRefused {
			t.Errorf("%v exited %d, want refused: %s", args, code, errb.String())
		}
	}
	runThroughput(t)
	if throughputDeadline != 2*time.Minute {
		t.Errorf("default deadline = %s, want 2m", throughputDeadline)
	}
	if s := stage(t, runThroughput(t, "--deadline", "0"), "review"); s.Depth == nil || s.Partial != "" {
		t.Errorf("--deadline 0 must wait for every read, got depth %v partial %q", s.Depth, s.Partial)
	}
}
