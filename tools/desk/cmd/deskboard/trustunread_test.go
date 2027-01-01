package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// One change or issue whose blessing cannot be read (#80), next to a trusted one (#81) and an
// unblessed one whose blessing reads fine (#82).
const (
	trustUnreadPRs = `[
{"number":80,"title":"blessing unreadable","isDraft":true,"author":{"login":"external-user"},"headRefOid":"abc80","mergeStateStatus":"CLEAN","statusCheckRollup":[]},
{"number":81,"title":"trusted","isDraft":true,"author":{"login":"ada"},"headRefOid":"abc81","mergeStateStatus":"CLEAN","statusCheckRollup":[]},
{"number":82,"title":"plain outsider","isDraft":true,"author":{"login":"external-user"},"headRefOid":"abc82","mergeStateStatus":"CLEAN","statusCheckRollup":[]}]`
	trustUnreadIssues = `[
{"number":80,"title":"blessing unreadable","user":{"login":"external-user","id":9},"labels":[{"name":"verify-gate"}]},
{"number":81,"title":"trusted","user":{"login":"ada","id":2001},"labels":[{"name":"verify-gate"}]},
{"number":82,"title":"plain outsider","user":{"login":"external-user","id":9},"labels":[{"name":"verify-gate"}]}]`
)

// The three verbs that read a blessing per change or issue keep the rest of the board when that
// read fails for one. The one is listed as could-not-check with the reason, and is never admitted.
//
// regression: #10207
func TestTrustReadFailKeepsBoard(t *testing.T) {
	for _, verb := range []string{"actions", "prs", "queue"} {
		t.Run(verb, func(t *testing.T) {
			installFakeGH(t)
			t.Setenv("DESKBOARD_GH_PR_REPO", "example-org/tracker")
			if verb == "queue" {
				t.Setenv("DESKBOARD_GH_ISSUES_JSON", trustUnreadIssues)
			} else {
				t.Setenv("DESKBOARD_GH_PRLIST_JSON", trustUnreadPRs)
			}
			forgeHooks.trustErrs = map[int]error{80: errors.New("simulated \x1b[31mtimeout")}

			var out, errb bytes.Buffer
			if code := run([]string{verb}, &out, &errb); code != deskkit.ExitUnverifiable {
				t.Fatalf("exit %d, want %d: %s", code, deskkit.ExitUnverifiable, errb.String())
			}
			type numbered struct {
				Repo   string
				Number int
			}
			var rep struct {
				Rows, PRs, Issues []numbered
				External          []struct {
					numbered
					Unread string
				}
			}
			if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
				t.Fatalf("one unreadable blessing ended the board for every other row: %v; %s", err, errb.String())
			}
			var admitted []int
			for _, r := range append(append(rep.Rows, rep.PRs...), rep.Issues...) {
				if r.Repo == "example-org/tracker" {
					admitted = append(admitted, r.Number)
				}
			}
			if len(admitted) != 1 || admitted[0] != 81 {
				t.Errorf("admitted = %v, want only the trusted #81", admitted)
			}
			unread := map[int]string{}
			for _, e := range rep.External {
				if e.Repo == "example-org/tracker" {
					unread[e.Number] = e.Unread
				}
			}
			if len(unread) != 2 || !strings.Contains(unread[80], "timeout") || unread[82] != "" {
				t.Errorf("external = %v, want #80 with its reason and #82 without one", unread)
			}

			out.Reset()
			if code := run([]string{verb, "--table"}, &out, &errb); code != deskkit.ExitUnverifiable {
				t.Fatalf("--table exit %d", code)
			}
			table := out.String()
			if !strings.Contains(table, "COULD-NOT-CHECK") || !strings.Contains(table, "timeout") {
				t.Errorf("the table does not say that #80 could not be checked, or why:\n%s", table)
			}
			if strings.Contains(table, "\x1b") {
				t.Error("the forge's error text reached the terminal unescaped")
			}

			out.Reset()
			if code := run([]string{verb, "--delta"}, &out, &errb); code != deskkit.ExitUnverifiable {
				t.Errorf("--delta exit %d, want %d", code, deskkit.ExitUnverifiable)
			}
			if !strings.Contains(out.String(), "#81") {
				t.Errorf("--delta does not show the row that was read:\n%s", out.String())
			}
		})
	}
}

// review-queue emits a complete observation or none, so it still stops, and says that the blessing
// was not read rather than that the PR is quarantined.
func TestReviewQueueNamesUnreadTrust(t *testing.T) {
	installFakeGH(t)
	plantFixtureForges(t)
	t.Setenv("DESKBOARD_GH_PRLIST_JSON", trustUnreadPRs)
	forgeHooks.trustErrs = map[int]error{80: errors.New("simulated timeout")}
	var out, errb bytes.Buffer
	if code := run([]string{"review-queue"}, &out, &errb); code != deskkit.ExitUnverifiable {
		t.Fatalf("exit %d, want %d", code, deskkit.ExitUnverifiable)
	}
	if out.Len() != 0 || !strings.Contains(errb.String(), "blessing could not be read") {
		t.Errorf("stdout %q, stderr %q: want no observation and the unread blessing named", out.String(), errb.String())
	}
}

// A blessing that stops or starts being readable is a change in the delta of each board.
func TestUnreadTrustIsADelta(t *testing.T) {
	read := []externalRow{{Repo: "x/y", Number: 9, Author: "stranger", Title: "ext"}}
	unread := []externalRow{{Repo: "x/y", Number: 9, Author: "stranger", Title: "ext", Unread: "timeout"}}
	for name, of := range map[string]func([]externalRow) deltaSet{
		"prs":     func(e []externalRow) deltaSet { ds, _ := prsDeltaSet(prsReport{External: e}); return ds },
		"actions": func(e []externalRow) deltaSet { ds, _ := actionsDeltaSet(actionsReport{External: e}); return ds },
		"queue":   func(e []externalRow) deltaSet { ds, _ := queueDeltaSet(queueReport{External: e}); return ds },
	} {
		if a, b := of(read).Items[0], of(unread).Items[0]; a.Signature == b.Signature || a.Display == b.Display {
			t.Errorf("%s: an unread blessing reads the same as a read one: %+v", name, b)
		}
	}
}

// A review depth counted without a PR whose blessing was not read is a lower bound that names the
// PR, whether the sweep finished or --deadline cut it short.
//
// regression: #10207
func TestThroughputUnreadTrust(t *testing.T) {
	throughputFixture(t)
	t.Setenv("DESKBOARD_GH_PR_REPO", "example-org/tracker")
	t.Setenv("DESKBOARD_GH_PRLIST_JSON", trustUnreadPRs)
	forgeHooks.trustErrs = map[int]error{80: errors.New("simulated timeout")}
	check := func(t *testing.T, rep throughputReport) stageRow {
		t.Helper()
		rev := stage(t, rep, "review")
		if rev.Depth == nil || !strings.Contains(rev.Partial, "example-org/tracker#80") {
			t.Errorf("review depth %v partial %q, want a lower bound that names #80", rev.Depth, rev.Partial)
		}
		if strings.Contains(rev.Partial, "#82") {
			t.Errorf("partial %q names #82, whose blessing was read", rev.Partial)
		}
		if !strings.HasPrefix(rep.Advice, "COVERAGE-GAP") || rep.Bottleneck != "" {
			t.Errorf("bottleneck %q advice %q, want no width advice", rep.Bottleneck, rep.Advice)
		}
		return rev
	}
	t.Run("complete sweep", func(t *testing.T) { check(t, runThroughput(t)) })
	t.Run("cut by the deadline", func(t *testing.T) {
		var slow string
		for _, repo := range deskkit.AllowedRepos() {
			if repo != "example-org/tracker" {
				slow = repo
				break
			}
		}
		hangQueues(t, func(repo string) bool { return repo == slow })
		if rev := check(t, cutThroughput(t, "--deadline", "8s")); !strings.Contains(rev.Partial, slow) {
			t.Errorf("partial %q does not name the repository that was not read, %s", rev.Partial, slow)
		}
	})
}
