package main

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// prwatch_test.go — the cycle over a long queue, through the real forge client (#6041).

type prWorld struct {
	t    *testing.T
	fake *forgeFake
	dir  string
	prs  map[string][]fixturePR
}

func newPRWorld(t *testing.T, repos ...string) *prWorld {
	w := &prWorld{t: t, dir: filepath.Join(t.TempDir(), "state"), prs: map[string][]fixturePR{}}
	t.Setenv("PR_MONITOR_STATE_DIR", w.dir)
	t.Setenv("PR_MONITOR_LIMIT", "")
	t.Setenv("ASSAY_MONITOR_PACE_SECONDS", "0")
	t.Setenv("ASSAY_MONITOR_MAX_REPOS_PER_CYCLE", "")
	plantRoster(t, repos)
	stubSessionIdentity(t, "reviewer", "x-minted-token", nil)
	w.fake = newForgeFake(t)
	return w
}

// queue records n open PRs, #1 the oldest, all settled.
func (w *prWorld) queue(repo string, n int) {
	w.prs[repo] = nil
	for i := 1; i <= n; i++ {
		w.prs[repo] = append(w.prs[repo], fixturePR{Number: i, HeadRefOid: fmt.Sprintf("%040x", i),
			MergeStateStatus: "CLEAN", UpdatedAt: "2026-12-01T00:00:00Z", Check: "SUCCESS"})
	}
}

// poll runs one cycle and returns its lines, its exit code and what it asked the forge.
func (w *prWorld) poll(repos ...string) (lines []string, code int, asked []string) {
	w.t.Helper()
	c := fixtureCycle{Reads: map[string]fixtureRead{}}
	for r, prs := range w.prs {
		c.Reads[r] = fixtureRead{PRs: slices.Clone(prs)}
	}
	w.fake.setCycle(c)
	w.fake.asked = nil
	var out, errb bytes.Buffer
	if code = run(append([]string{"pr"}, repos...), &out, &errb); code == 1 {
		w.t.Fatalf("precondition failure: %s", errb.String())
	}
	if s := strings.TrimSuffix(out.String(), "\n"); s != "" {
		lines = strings.Split(s, "\n")
	}
	return lines, code, w.fake.asked
}

func (w *prWorld) want(what string, lines []string, code, wantCode int, want ...string) {
	w.t.Helper()
	if code != wantCode || !slices.Equal(lines, want) {
		w.t.Fatalf("%s: exit %d, want %d\n got %q\nwant %q", what, code, wantCode, lines, want)
	}
}

// regression: #6041
func TestPRLongQueueSeesItsOldestPR(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 217)
	lines, code, asked := w.poll(repoT)
	w.want("seed", lines, code, 0, "MONITOR-ARMED: 1 repos (pace 0s, cap all)")
	if len(asked) != 9 {
		t.Errorf("a whole read of 217 took %d requests, want 9", len(asked))
	}

	old := &w.prs[repoT][0]
	before := old.HeadRefOid
	old.HeadRefOid, old.UpdatedAt = strings.Repeat("a", 40), "2026-12-02T00:00:00Z"
	lines, code, _ = w.poll(repoT)
	w.want("a push to the oldest", lines, code, 0,
		"PR-EVENT: "+repoT+"#1 pushed "+before+" -> "+old.HeadRefOid)

	gone := w.prs[repoT][1]
	w.prs[repoT] = append(w.prs[repoT][:1], w.prs[repoT][2:]...)
	w.prs[repoT][0].IsDraft = true
	lines, code, _ = w.poll(repoT)
	w.want("a flip and a close", lines, code, 0,
		"PR-EVENT: "+repoT+"#1 draft-flip ready -> draft",
		"PR-EVENT: "+repoT+"#2 closed "+gone.HeadRefOid+" -> -")
}

// The cost of a cycle over 300 open PRs, and that every PR has its turn within it.
func TestPRLongQueueCostsABoundedCycle(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 300)
	w.poll(repoT)
	read := map[string]bool{}
	for cycle := 1; cycle <= 3; cycle++ {
		lines, code, asked := w.poll(repoT)
		w.want("a quiet cycle", lines, code, 0)
		if len(asked) != 7 || !slices.Equal(asked[:3], []string{"rows", "rows", "rows"}) {
			t.Fatalf("a cycle asked %q, want three pages of the list and four of chosen PRs", asked)
		}
		for _, page := range asked[3:] {
			for _, n := range strings.Fields(page) {
				read[n] = true
			}
		}
	}
	if len(read) != 300 {
		t.Errorf("%d of 300 quiet PRs were read in three cycles", len(read))
	}
}

// Busy PRs take most of a cycle, and never all of it.
func TestPRLongQueueTurnsAreKept(t *testing.T) {
	var rows []deskkit.OpenChange
	marks := map[int]prMark{}
	for n := 1; n <= 300; n++ {
		rows = append(rows, deskkit.OpenChange{Number: n, HeadSHA: "h", UpdatedAt: "u"})
		marks[n] = prMark{head: "h", updated: "u", cycle: 1, settled: n > 150}
	}
	marks[300] = prMark{head: "h", updated: "earlier", cycle: 1, settled: true}
	delete(marks, 299)
	seen := map[int]bool{}
	for cycle := 2; cycle < 2+300/prTurnPerCycle; cycle++ {
		pick := choosePRs(rows, marks)
		if len(pick) != prDetailPerCycle {
			t.Fatalf("%d chosen", len(pick))
		}
		if cycle == 2 && (pick[0].Number != 299 || pick[1].Number != 300 || pick[2].Number != 1) {
			t.Errorf("first are #%d #%d #%d, want the new one, the changed one, then the oldest running one", pick[0].Number, pick[1].Number, pick[2].Number)
		}
		for _, c := range pick {
			seen[c.Number] = true
			marks[c.Number] = prMark{head: "h", updated: "u", cycle: cycle, settled: c.Number > 150}
		}
	}
	if len(seen) != 300 {
		t.Errorf("%d of 300 had a turn", len(seen))
	}
}

// What the light list cannot show still wakes the desk.
func TestPRLongQueueReportsChecksAndMergeState(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 300)
	w.prs[repoT][4].Check = "RUNNING"
	w.poll(repoT)
	w.poll(repoT)

	w.prs[repoT][4].Check = "FAILURE" // no trace in the light list; read because it was running
	lines, code, _ := w.poll(repoT)
	if code != 0 || len(lines) != 1 || !strings.HasPrefix(lines[0], "PR-EVENT: "+repoT+"#5 checks ") {
		t.Fatalf("a finished check: exit %d, %q", code, lines)
	}

	w.prs[repoT][199].MergeStateStatus = "DIRTY" // nor this; read at its turn
	var all []string
	for range 3 {
		lines, _, _ = w.poll(repoT)
		all = append(all, lines...)
	}
	if want := []string{"PR-EVENT: " + repoT + "#200 merge-state CLEAN -> DIRTY"}; !slices.Equal(all, want) {
		t.Fatalf("a merge state that moved: %q, want %q once within three cycles", all, want)
	}
}

// Many new PRs at once are all reported at once, and read in the cycles after.
func TestPRLongQueueManyNew(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 150)
	w.poll(repoT)
	w.queue(repoT, 400)
	lines, code, asked := w.poll(repoT)
	if code != 0 || len(lines) != 250 || !strings.HasSuffix(lines[249], "opened - -> "+fmt.Sprintf("%040x", 400)) || len(asked) != 8 {
		t.Fatalf("exit %d, %d lines, %d requests", code, len(lines), len(asked))
	}
	state, _ := os.ReadFile(statePath(w.dir, repoT))
	if !strings.Contains(string(state), fmt.Sprintf("400 %040x ready OPEN UNKNOWN\n", 400)) {
		t.Error("a new PR not read in full yet must carry an unknown merge state")
	}
	for range 4 {
		w.poll(repoT)
	}
	if state, _ = os.ReadFile(statePath(w.dir, repoT)); strings.Contains(string(state), "UNKNOWN") {
		t.Error("a new PR was not read in full within five cycles")
	}
}

// The full records can fail while the list answers: the desk hears of pushes, and of the failure.
func TestPRLongQueueSurvivesAFailedDetailRead(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 300)
	w.poll(repoT)
	w.fake.fault = func(asked string) int {
		if asked == "rows" {
			return 0
		}
		return http.StatusGatewayTimeout
	}
	pr := &w.prs[repoT][0]
	before := pr.HeadRefOid
	pr.HeadRefOid = strings.Repeat("b", 40)
	pr.Check = "FAILURE"
	lines, code, _ := w.poll(repoT)
	if code != 2 || len(lines) != 2 || lines[0] != "PR-EVENT: "+repoT+"#1 pushed "+before+" -> "+pr.HeadRefOid ||
		!strings.HasPrefix(lines[1], "MONITOR-DEGRADED: "+repoT+" reviews, checks and merge state of 100 PR(s) could not be read (forge: ") {
		t.Fatalf("exit %d, %q", code, lines)
	}
	w.fake.fault = nil
	if lines, code, asked := w.poll(repoT); code != 0 || len(lines) != 1 || !strings.HasPrefix(lines[0], "PR-EVENT: "+repoT+"#1 checks - -> ") || !slices.Contains(strings.Fields(strings.Join(asked, " ")), "1") {
		t.Fatalf("the push was not read once the forge was back: exit %d, %q, asked %q", code, lines, asked)
	}

	for _, status := range []int{http.StatusTooManyRequests, http.StatusOK} {
		for _, inRows := range []bool{false, true} {
			w.fake.fault = func(asked string) int {
				if (asked == "rows") != inRows {
					return 0
				}
				return status
			}
			lines, code, _ = w.poll(repoT)
			w.want(fmt.Sprintf("a rate limit as %d, in the list %v", status, inRows), lines, code, 2,
				"MONITOR-DEGRADED: "+repoT+" rate-limited, skipped")
		}
	}
}

// A PR read in full only after its push or opening was reported can have settled in between. What
// that first read finds is told once, and that the monitor did not know the PR before is not.
func TestPRLongQueueTellsWhatALateReadFinds(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 150)
	w.poll(repoT)
	w.fake.fault = func(asked string) int {
		if asked == "rows" {
			return 0
		}
		return http.StatusGatewayTimeout
	}
	w.prs[repoT][0].HeadRefOid = strings.Repeat("a", 40) // pushed, and its check fails unseen
	w.prs[repoT][0].Check = "FAILURE"
	w.prs[repoT][1].HeadRefOid = strings.Repeat("b", 40) // pushed, and its check still runs
	w.prs[repoT][1].Check = "RUNNING"
	for i, pr := range []fixturePR{
		{MergeStateStatus: "CLEAN"},
		{MergeStateStatus: "BLOCKED", Check: "RUNNING"},
		{MergeStateStatus: "UNSTABLE", Check: "FAILURE"},
		{MergeStateStatus: "DIRTY"},
		{MergeStateStatus: "BEHIND"},
	} {
		pr.Number, pr.HeadRefOid, pr.UpdatedAt = 151+i, fmt.Sprintf("%040x", 151+i), "2026-12-02T00:00:00Z"
		w.prs[repoT] = append(w.prs[repoT], pr)
	}
	if lines, code, _ := w.poll(repoT); code != 2 || len(lines) != 8 {
		t.Fatalf("two pushes, five new PRs and the failed read: exit %d, %q", code, lines)
	}
	w.fake.fault = nil
	var got []string
	for range 4 { // time enough to read all of them more than once
		lines, code, _ := w.poll(repoT)
		if code != 0 {
			t.Fatalf("exit %d, %q", code, lines)
		}
		for _, l := range lines {
			before, _, _ := strings.Cut(l, " - -> ")
			got = append(got, before)
		}
	}
	w.want("the first full reads", got, 0, 0,
		"PR-EVENT: "+repoT+"#1 checks",
		"PR-EVENT: "+repoT+"#153 checks",
		"PR-EVENT: "+repoT+"#154 merge-state UNKNOWN -> DIRTY",
		"PR-EVENT: "+repoT+"#155 merge-state UNKNOWN -> BEHIND")
	w.prs[repoT][150].MergeStateStatus = "UNKNOWN" // the forge's own word is still reported
	w.prs[repoT][150].UpdatedAt = "2026-12-03T00:00:00Z"
	lines, code, _ := w.poll(repoT)
	w.want("a state in work", lines, code, 0, "PR-EVENT: "+repoT+"#151 merge-state CLEAN -> UNKNOWN")
	w.prs[repoT][150].MergeStateStatus = "CLEAN"
	lines, code, _ = w.poll(repoT)
	w.want("and worked out", lines, code, 0, "PR-EVENT: "+repoT+"#151 merge-state UNKNOWN -> CLEAN")
}

// A verdict at a head whose push was reported before it could be read is news too; no verdict is not.
func TestLateReadTellsAVerdict(t *testing.T) {
	head := strings.Repeat("a", 40)
	known := prKnown{marks: map[int]prMark{}, head: map[int]string{7: head}, mergeState: map[int]string{7: "CLEAN"}}
	verdict := deskkit.Review{ID: 3, State: "APPROVED", CommitID: head, Author: deskkit.Account{Login: "reviewer[bot]"}}
	for name, tc := range map[string]struct {
		reviews []deskkit.Review
		read    string // the head last read in full
		known   string // the head whose push was reported
		want    int
	}{
		"a verdict":                 {[]deskkit.Review{verdict}, "before", head, 1},
		"none":                      {nil, "before", head, 0},
		"pushed in this very cycle": {[]deskkit.Review{verdict}, "before", "before", 0},
		"read before, and the companion file was removed": {[]deskkit.Review{verdict}, head, head, 0},
	} {
		known.head[7], known.marks[7] = tc.known, prMark{head: tc.read}
		c := deskkit.OpenChange{Number: 7, HeadSHA: head, State: "OPEN", MergeStateStatus: "CLEAN"}
		snap := prSnapshot{source: "github"}
		snap.addRead(c, deskkit.QueuedChange{OpenChange: c, Reviews: tc.reviews, ReviewsComplete: true, MonitorChecksComplete: true}, known, "reviewer[bot]")
		var out bytes.Buffer
		if err := checkpointFeedback(t.TempDir(), repoT, snap, []string{"7 " + tc.known + " ready OPEN CLEAN"}, &out); err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(out.String(), "PR-EVENT: "+repoT+"#7 review - -> "); n != tc.want || strings.Count(out.String(), "\n") != tc.want {
			t.Errorf("%s: %q, want %d line(s)", name, out.String(), tc.want)
		}
	}
}

// A queue of just as many PRs as one read takes is a whole queue.
func TestPRQueueOfExactlyTheCeiling(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, deskkit.OpenChangesCeiling)
	lines, code, _ := w.poll(repoT)
	w.want("seed", lines, code, 0, "MONITOR-ARMED: 1 repos (pace 0s, cap all)")
	w.prs[repoT][0].MergeStateStatus, w.prs[repoT][0].UpdatedAt = "DIRTY", "2026-12-02T00:00:00Z"
	lines, code, asked := w.poll(repoT)
	w.want("a cycle", lines, code, 0, "PR-EVENT: "+repoT+"#1 merge-state CLEAN -> DIRTY")
	if len(asked) != deskkit.OpenChangesCeiling/100+prDetailPerCycle/25 {
		t.Errorf("%d requests", len(asked))
	}

	// A limit below it still means that a full answer may be a cut one.
	t.Setenv("PR_MONITOR_LIMIT", "150")
	w.queue(repoT, 150)
	lines, code, asked = w.poll(repoT)
	if code != 2 || len(lines) != 1 || !strings.Contains(lines[0], "returned 150 == --limit 150") || len(asked) != 2 {
		t.Errorf("a lower limit reached: exit %d, %q, %d requests", code, lines, len(asked))
	}
}

// What the forge says of one PR alone, or of another head than the listed one, stays with that PR.
func TestPRLongQueueOnePRUnread(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 300)
	w.poll(repoT)
	w.fake.broken = map[int]bool{3: true, 9: true}
	w.fake.moved = map[int]bool{5: true}
	for _, n := range []int{3, 5, 7} {
		w.prs[repoT][n-1].MergeStateStatus = "DIRTY"
	}
	lines, code, _ := w.poll(repoT)
	w.want("three changed, one of them read", lines, code, 2,
		"PR-EVENT: "+repoT+"#7 merge-state CLEAN -> DIRTY",
		"MONITOR-DEGRADED: "+repoT+" reviews, checks and merge state of #3, #9 could not be read — keeping what was known of them; pushes, new and closed PRs are reported")
	w.fake.broken, w.fake.moved = nil, nil
	lines, code, _ = w.poll(repoT)
	w.want("the other two in the next cycle", lines, code, 0,
		"PR-EVENT: "+repoT+"#3 merge-state CLEAN -> DIRTY", "PR-EVENT: "+repoT+"#5 merge-state CLEAN -> DIRTY")
}

// Marks that cannot be read cost one whole read and lose nothing.
func TestPRLongQueueDamagedMarks(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 150)
	w.poll(repoT)
	marks := statePath(filepath.Join(w.dir, prWatchDir), repoT)
	whole, err := os.ReadFile(marks)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marks, bytes.Replace(whole, []byte(" true\n"), []byte("\n"), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, code, asked := w.poll(repoT)
	w.want("damaged marks", lines, code, 0)
	if len(asked) != 6 || asked[0] != "queue" {
		t.Errorf("asked %q, want one whole read", asked)
	}
	if _, _, asked = w.poll(repoT); asked[0] != "rows" {
		t.Errorf("asked %q, want the light list again", asked)
	}
}

// regression: #6041 — a repository past the ceiling says so, keeps its baseline, and leaves the
// others alone. Neither message sends the reader to a setting that cannot help.
func TestPRPastTheCeilingSilencesNobodyElse(t *testing.T) {
	w := newPRWorld(t, repoT, repoA)
	w.queue(repoT, 150)
	w.queue(repoA, 2)
	w.poll(repoT, repoA)
	baseline, _ := os.ReadFile(statePath(w.dir, repoT))

	w.queue(repoT, deskkit.OpenChangesCeiling+1)
	w.queue(repoA, 3)
	full := fmt.Sprintf(" returned %d, the most that one read takes, and there are more — results TRUNCATED", deskkit.OpenChangesCeiling)
	for _, limit := range []string{"", "5000"} {
		t.Setenv("PR_MONITOR_LIMIT", limit)
		w.queue(repoA, len(w.prs[repoA])+1)
		n := len(w.prs[repoA])
		lines, code, asked := w.poll(repoT, repoA)
		if code != 2 || len(lines) < 2 || !strings.HasPrefix(lines[0], "MONITOR-DEGRADED: "+repoT+full) ||
			!strings.Contains(lines[0], "keeping its previous 150 PR(s)") || strings.Contains(lines[0], "PR_MONITOR_LIMIT") ||
			lines[len(lines)-1] != fmt.Sprintf("PR-EVENT: %s#%d opened - -> %040x", repoA, n, n) {
			t.Fatalf("limit %q: exit %d, %q", limit, code, lines)
		}
		if len(asked) != 11 { // ten pages of the list, no full record, and the other repository
			t.Errorf("limit %q: %d requests", limit, len(asked))
		}
	}
	if after, _ := os.ReadFile(statePath(w.dir, repoT)); !bytes.Equal(baseline, after) {
		t.Error("a truncated read moved the baseline")
	}

	t.Setenv("PR_MONITOR_STATE_DIR", filepath.Join(t.TempDir(), "fresh"))
	lines, code, _ := w.poll(repoT, repoA)
	if code != 2 || len(lines) != 1 || !strings.HasPrefix(lines[0], "MONITOR-DEGRADED: "+repoT+" seed"+full) || strings.Contains(lines[0], "PR_MONITOR_LIMIT") {
		t.Fatalf("seed: exit %d, %q", code, lines)
	}
}

// The script reads with its own default when no deskmonitor is installed; it must not cut a queue
// that the desk tools read whole.
func TestScriptAndVerbShareTheLimit(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "plugins", "assay", "scripts", "pr-monitor.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		fmt.Sprintf("\nLIMIT=\"${PR_MONITOR_LIMIT:-%d}\"\n", deskkit.OpenChangesCeiling),
		fmt.Sprintf("`gh pr list` (default %d).", deskkit.OpenChangesCeiling),
	} {
		if !strings.Contains(string(script), want) {
			t.Errorf("pr-monitor.sh lacks %q", want)
		}
	}
	if want := fmt.Sprintf("read cap (default %d).", deskkit.OpenChangesCeiling); !strings.Contains(prUsage, want) {
		t.Errorf("the usage of deskmonitor pr lacks %q", want)
	}
}

func TestPRMarkSettles(t *testing.T) {
	run := func(status string) deskkit.RollupNode {
		return deskkit.RollupNode{Typename: "CheckRun", Status: status}
	}
	for name, c := range map[string]struct {
		change deskkit.QueuedChange
		want   bool
	}{
		"finished":            {deskkit.QueuedChange{MonitorChecksComplete: true, OpenChange: deskkit.OpenChange{MergeStateStatus: "CLEAN", Rollup: []deskkit.RollupNode{run("COMPLETED"), {Typename: "StatusContext", State: "FAILURE"}}}}, true},
		"running":             {deskkit.QueuedChange{MonitorChecksComplete: true, OpenChange: deskkit.OpenChange{Rollup: []deskkit.RollupNode{run("COMPLETED"), run("QUEUED")}}}, false},
		"pending status":      {deskkit.QueuedChange{MonitorChecksComplete: true, OpenChange: deskkit.OpenChange{Rollup: []deskkit.RollupNode{{Typename: "StatusContext", State: "PENDING"}}}}, false},
		"checks not known":    {deskkit.QueuedChange{}, false},
		"merge state unknown": {deskkit.QueuedChange{MonitorChecksComplete: true, OpenChange: deskkit.OpenChange{MergeStateStatus: "UNKNOWN"}}, false},
	} {
		if got := markOf(c.change, 1).settled; got != c.want {
			t.Errorf("%s: settled = %v", name, got)
		}
	}
}

// PRs that stay unreadable have their turn like any other, and do not hold the cycle for ever.
func TestPRLongQueueUnreadableTakesTurns(t *testing.T) {
	w := newPRWorld(t, repoT)
	w.queue(repoT, 300)
	w.poll(repoT)
	w.fake.broken = map[int]bool{}
	for i := range prDetailPerCycle {
		w.fake.broken[i+1] = true
		w.prs[repoT][i].UpdatedAt = "2026-12-02T00:00:00Z"
	}
	w.prs[repoT][299].MergeStateStatus = "DIRTY" // the light list does not show it
	want := "PR-EVENT: " + repoT + "#300 merge-state CLEAN -> DIRTY"
	const cycles = 300 / prTurnPerCycle
	for cycle := 1; cycle <= cycles; cycle++ {
		if lines, _, _ := w.poll(repoT); slices.Contains(lines, want) {
			return
		}
	}
	t.Errorf("%d cycles and #300 was not read: the unreadable PRs hold every place", cycles)
}
