package priority

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskd/internal/adapter"
)

func TestBoardDecisionEvidence(t *testing.T) {
	boardText := "---\nstream: demo\nstatus: active\n---\n<!-- statusgen:briefs:begin -->\n| # | Brief | Wave | Status |\n| 01 | [demo](brief-01-test.md) | 2 | todo |\n<!-- statusgen:briefs:end -->"
	row, ok := parseRow(boardText, "demo/01")
	if !ok || row.status != "todo" {
		t.Fatal(row)
	}
	if absent, ok := parseRow(boardText, "demo/02"); !ok || absent.active() || absent.status != "unlisted" {
		t.Fatal(absent)
	}
	for _, test := range []struct {
		fm   string
		held bool
	}{
		{"gate: human", true}, {"gate: human\ndecision-issue: 9", true}, {"gate: human\ndecision-issue: 10", false}, {"gate: human\nruling: accepted", false}, {"gate: model", false},
	} {
		w, ok := parseWork(row, "---\nbrief: home:demo:01\n"+test.fm+"\ndelivery:\n  - in: 'org/repo#5'\n    covers: partial\n---")
		if !ok || w.holds(9, []string{"demo/01"}) != test.held || !w.partial[5] {
			t.Fatal(test, w)
		}
		for _, terminal := range []string{"done", "withdrawn", "paused"} {
			w.status = terminal
			if w.holds(9, []string{"demo/01"}) {
				t.Fatal(terminal)
			}
		}
	}
}

func TestPRHoldIsSpecific(t *testing.T) {
	b := &board{snap: adapter.DeliverySnapshot{Branch: "main"}}
	pick := Pick{Candidate: Candidate{URL: "https://github.com/org/repo/issues/9"}}
	for _, test := range []struct {
		body, branch, status string
		number               int
		held, related        bool
	}{
		{"Brief: demo/01", "main", "todo", 4, true, false},
		{"Brief: demo/01", "main", "implemented", 4, false, true},
		{"Brief: demo/01", "main", "todo", 5, false, true},
		{"Brief: demo/01", "staging", "todo", 4, false, true},
		{"Brief: demo/01\nAuthors: other/01", "main", "todo", 4, false, false},
		{"Cross-repo-brief: home:demo/01", "main", "in-progress", 4, false, true},
		{"Blocked by #9", "main", "", 4, true, false},
		{"Depends on org/repo#9", "main", "", 4, true, false},
		{"Blocked by #91", "main", "", 4, false, false},
		{"Blocked by org/else#9", "main", "", 4, false, false},
		{"> Blocked by #9\n```\nBrief: demo/01\n```\n<!-- Blocked by #9 -->", "main", "", 4, false, false},
	} {
		pr := parsePR("org/repo", adapter.DeliveryPR{Number: test.number, IsDraft: true, Body: test.body, BaseRefName: test.branch}, map[string]string{"home": "org/other"})
		w := work{key: pr.key, status: test.status, partial: map[int]bool{5: true}}
		ev, held := pr.proof(pick, w, b)
		if held != test.held || (ev.URL != "" && !held) != test.related || (held && ev.State != "Draft") {
			t.Errorf("%+v %+v %t", test, ev, held)
		}
	}
}

type currentBoard struct{ adapter.DeliverySnapshot }

func (c currentBoard) Delivery(context.Context, adapter.Repo, []int) (adapter.DeliverySnapshot, error) {
	return c.DeliverySnapshot, nil
}
func (c currentBoard) BoardFiles(context.Context, adapter.Repo, string, []string) (map[string]string, error) {
	return map[string]string{
		"docs/streams/demo/README.md":        "---\nstream: demo\nstatus: active\n---\n| # | Brief | Status |\n| 01 | [Demo](brief-01-test.md) | todo |\n| 02 | [Later](brief-02-next.md) | todo |",
		"docs/streams/demo/brief-01-test.md": "---\nbrief: demo/01\ngate: human\nunblocks: [demo/02]\n---",
		"docs/streams/demo/brief-02-next.md": "---\nbrief: demo/02\ndepends: [demo/01]\n---",
	}, nil
}
func TestRankChecksAllBeforeTrimming(t *testing.T) {
	now := time.Now()
	d := adapter.DeliverySnapshot{Head: "abc", Branch: "main", Partial: true, Decisions: map[int]adapter.DecisionState{}, Pulls: []adapter.DeliveryPR{
		{Number: 44, State: "OPEN", Body: "Brief: demo/01\nBlocked by #7", BaseRefName: "main"},
		{Number: 45, State: "CLOSED", Body: "Blocked by #7"},
	}}
	var l List
	for n := 1; n <= 7; n++ {
		p := Pick{Candidate: Candidate{Repo: "org/repo", URL: fmt.Sprintf("https://github.com/org/repo/issues/%d", n)}, number: n, updated: now, Filed: now.Add(time.Duration(n) * time.Hour)}
		if n == 7 {
			p.markers = []string{"demo/01", "demo/01"}
		}
		l.Picks = append(l.Picks, p)
		d.Decisions[n] = adapter.DecisionState{State: "OPEN", UpdatedAt: now}
	}
	d.Decisions[1] = adapter.DecisionState{State: "OPEN", UpdatedAt: now.Add(time.Minute)}
	l.inspect(context.Background(), currentBoard{d}, []string{"org/repo"})
	order(&l)
	if l.Unknown != 1 || l.Ready != 6 || len(l.Picks) != 5 || l.Picks[0].number != 7 || l.Picks[0].Impact.count() != 2 || len(l.Picks[0].Impact.Later) != 1 || !l.Coverage.Incomplete || l.Coverage.Pulls != 1 {
		t.Fatal(l)
	}
}

func TestCoverageCountsCutQueues(t *testing.T) {
	now := time.Now()
	for _, cut := range []bool{false, true} {
		d := adapter.DeliverySnapshot{Head: "abc", Branch: "main", Partial: cut, Cut: cut,
			Decisions: map[int]adapter.DecisionState{1: {State: "OPEN", UpdatedAt: now}}}
		l := List{Picks: []Pick{{Candidate: Candidate{Repo: "org/repo", URL: "https://github.com/org/repo/issues/1"}, number: 1, updated: now}}}
		l.inspect(context.Background(), currentBoard{d}, []string{"org/repo"})
		if (l.Coverage.Cut == 1) != cut || l.Coverage.Incomplete != cut {
			t.Errorf("cut %v: coverage %+v", cut, l.Coverage)
		}
	}
}
