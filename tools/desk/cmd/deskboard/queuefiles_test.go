package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A cold sweep of a queue whose file lists the snapshot carries asks nothing per PR, and says of
// every PR what the sweep that reads each list says. The PR with a renamed file is read on its
// own: its old path, a workflow file, is what makes it risk-classed.
func TestActionsReadsFileListsWithTheQueue(t *testing.T) {
	const prs, renamed = 50, 7
	perPR := newEtagForge(t, prs)
	perPR.renamed = renamed
	before := perPR.sweep(t)
	want := boardRows(t, before)

	queued := newEtagForge(t, prs)
	queued.renamed, queued.queueFiles = renamed, true
	after := queued.sweep(t)
	got := boardRows(t, after)

	for n, row := range want {
		g := got[n]
		row.OpenAge, g.OpenAge, row.ApprovedAge, g.ApprovedAge = "", "", "", ""
		if !reflect.DeepEqual(g, row) {
			t.Errorf("PR #%d: %+v\nwith a read per PR: %+v", n, g, row)
		}
	}
	if len(got) != prs || !got[renamed].RiskClassed || got[renamed+1].RiskClassed {
		t.Errorf("%d rows; the renamed workflow file must risk-class #%d alone", len(got), renamed)
	}
	if on := perPRPaths(after.all); !reflect.DeepEqual(on, []int{renamed}) {
		t.Errorf("the sweep read PRs %v on their own, want [%d]", on, renamed)
	}
	t.Logf("cold sweep of %d PRs: %d requests with a read per PR, %d with the queue's lists", prs, len(before.all), len(after.all))
	if limit := 7; len(after.all) > limit {
		t.Errorf("%d requests, the ceiling is %d: %v", len(after.all), limit, after.all)
	}
}

func mainHealthOf(t *testing.T, res sweepResult) branchHealthReport {
	t.Helper()
	boardRows(t, res)
	var rep struct {
		MainHealth branchHealthReport `json:"mainHealth"`
	}
	if err := json.Unmarshal(res.stdout, &rep); err != nil {
		t.Fatal(err)
	}
	return rep.MainHealth
}

// The state of main comes from the commits the queue names, past the ones without a check. The
// verdict is still the check-run read's, at the first commit that has one.
func TestActionsReadsMainHealthFromTheQueue(t *testing.T) {
	walked := newEtagForge(t, 1)
	walked.queueFiles, walked.bareHeads = true, 3
	before := walked.sweep(t)
	named := newEtagForge(t, 1)
	named.queueFiles, named.bareHeads, named.queueBranch = true, 3, true
	after := named.sweep(t)
	want, got := mainHealthOf(t, before), mainHealthOf(t, after)
	if !reflect.DeepEqual(got, want) || got.Green != 1 || got.Repos[0].BehindHead != 3 {
		t.Errorf("main health %+v\nwith a read per commit %+v", got, want)
	}
	t.Logf("three commits without a check on main: %d requests with a read per commit, %d with the queue's", len(before.all), len(after.all))
	if limit := 4; len(after.all) > limit {
		t.Errorf("%d requests, the ceiling is %d: %v", len(after.all), limit, after.all)
	}
}

// A red head whose checks the queue read could not read is red, not a head without checks.
func TestActionsMainStaysRedWhenTheQueueCannotReadItsChecks(t *testing.T) {
	ff := newEtagForge(t, 1)
	ff.queueFiles, ff.queueBranch, ff.redHead = true, true, true
	if got := mainHealthOf(t, ff.sweep(t)); got.Red != 1 || got.Green != 0 {
		t.Errorf("main health %+v, want red", got)
	}
}

// What changed since the reviewed commit comes from the checkout when it has both commits.
func TestActionsReadsTheIntervalFromTheCheckout(t *testing.T) {
	ff := newEtagForge(t, 2)
	ff.queueFiles = true
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(file string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "src", file), []byte(file+time.Now().String()), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", "src/"+file)
		git("commit", "-q", "-m", file)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q")
	first := commit("other.go")
	second := commit("file1.go") // PR 1's own file
	third := commit("other.go")
	ff.edit(func(prs []fakePR) {
		prs[0].reviewed, prs[0].head = first, third
		prs[1].reviewed, prs[1].head = second, third
	})
	t.Setenv(deskkit.RootsEnv, fakeRepo+"="+root)
	res := ff.sweep(t)
	rows := boardRows(t, res)
	if rows[1].Action != actReReview || rows[2].Action != actMergeCurr {
		t.Errorf("PR 1 changed its own file since the review and PR 2 did not: got %s (%s) and %s (%s)", rows[1].Action, rows[1].Note, rows[2].Action, rows[2].Note)
	}
	if limit := 5; len(res.all) > limit {
		t.Errorf("%d requests, the ceiling is %d: %v", len(res.all), limit, res.all)
	}
}
