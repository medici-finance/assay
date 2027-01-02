package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// realHeadFiles is how many files the head commits of the largest open changes of this repository
// had on a day in January 2027: heads that merge main. All others had fewer than a hundred.
var realHeadFiles = []int{3000, 3000, 3000, 2671, 1453, 1199, 861, 861, 784, 720, 715, 654, 625, 588, 296}

// liveLikeBoard is a board of the size of the real one: 104 open drafts in the main repository and
// a few in three others.
func liveLikeBoard(t *testing.T) *standForge {
	sf := newStandForge(t)
	for i := range 104 {
		sf.add(standMain, func(p *standPR) {
			if i < len(realHeadFiles) {
				p.files = realHeadFiles[i]
			}
			switch {
			case i >= 94: // not blocked
				p.verdict = "APPROVED"
			case i >= 84: // pushed today
				p.headAt = sf.now.Add(-3 * time.Hour)
			case i >= 74: // the author replied today
				p.comments = []standComment{{standPerson, sf.now.Add(-time.Hour)}, {standWorker, sf.now.Add(-2 * time.Hour)}}
			}
			switch i % 10 {
			case 7:
				p.author, p.committer = standIssues, standIssues // somebody else's push
			case 8:
				p.by, p.author, p.committer = standPerson, standPerson, standPerson
			case 9:
				p.author, p.committer = standNobody, standNobody
			}
		})
	}
	for i, n := range []int{6, 3, 2} {
		for range n {
			sf.add(standRepos[i+1], nil)
		}
	}
	return sf
}

// One run over a board like the real one asks for what many changes share together, and prints to
// the byte what reading every change by itself prints.
func TestStalledAsksForManyChangesTogether(t *testing.T) {
	sf := liveLikeBoard(t)
	for _, args := range [][]string{{"--json"}, {"--table"}, {"--min-age-hours", "1", "--json"}} {
		want, apart := sf.alone(t, args...)
		got, sent := sf.run(t, args...)
		if got != want {
			t.Fatalf("%v: the shared answers changed the report: %s", args, standDiff(got, want))
		}
		t.Logf("%v: shared %s; apart %s", args, standKinds(sent), standKinds(apart))
		if n := standTotal(sent); n > 30 {
			t.Errorf("%v: %d requests, want at most 30: %s", args, n, standKinds(sent))
		}
		if sent["compare"] != 0 || sent["comments"] != 0 {
			t.Errorf("%v: a change was read by itself: %s", args, standKinds(sent))
		}
	}
	var rep stalledReport
	out, _ := sf.run(t, "--json")
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Stalled) != 74+11 || len(rep.Unassessable) != 0 {
		t.Fatalf("stalled %d, unassessable %d: %s", len(rep.Stalled), len(rep.Unassessable), out)
	}
}

// Comments, compares and commits are not asked for when no change needs them.
func TestStalledAsksNothingAboutSettledChanges(t *testing.T) {
	sf := newStandForge(t)
	sf.add(standMain, func(p *standPR) { p.verdict = "APPROVED" })
	sf.add(standMain, func(p *standPR) { p.draft = false })
	if _, sent := sf.run(t); standTotal(sent) != len(standRepos) {
		t.Errorf("want the four queues alone: %s", standKinds(sent))
	}
	for range 3 { // blocked, but the author is at work: no row, so no compare
		sf.add(standMain, func(p *standPR) { p.headAt = sf.now.Add(-time.Hour) })
	}
	if _, sent := sf.run(t); sent["compares"]+sent["compare"] != 0 || sent["activity"] != 1 {
		t.Errorf("a change without a row was compared: %s", standKinds(sent))
	}
}

// slotOf is one change of a shared activity answer, and its two lists.
func slotOf(whole map[string]any, slot string) map[string]any {
	return whole["data"].(map[string]any)["repository"].(map[string]any)[slot].(map[string]any)
}

func commitOf(whole map[string]any, slot string) map[string]any {
	return slotOf(whole, slot)["head"].(map[string]any)["nodes"].([]any)[0].(map[string]any)["commit"].(map[string]any)
}

func compareOf(whole map[string]any, slot string) map[string]any {
	return whole["data"].(map[string]any)["repository"].(map[string]any)["ref"].(map[string]any)[slot].(map[string]any)
}

func errorAt(whole map[string]any, kind string, path ...any) {
	whole["errors"] = []any{map[string]any{"type": kind, "message": "unavailable", "path": path}}
}

// Whatever a shared answer lacks or has wrong about a change, the change is read by itself, and the
// report is the one that single reads give.
func TestStalledReadsAloneWhatASharedAnswerDoesNotProve(t *testing.T) {
	repoOf := func(w map[string]any) map[string]any {
		return w["data"].(map[string]any)["repository"].(map[string]any)
	}
	for name, c := range map[string]struct {
		kind string
		bend func(w map[string]any) int
		most map[string]int // the single reads that this may cost
	}{
		"no such change":      {"activity", func(w map[string]any) int { repoOf(w)["a0"] = nil; return 0 }, map[string]int{"commits": 1, "comments": 1}},
		"another number":      {"activity", func(w map[string]any) int { slotOf(w, "a0")["number"] = 2; return 0 }, map[string]int{"commits": 1, "comments": 1}},
		"two numbers swapped": {"activity", func(w map[string]any) int { r := repoOf(w); r["a0"], r["a1"] = r["a1"], r["a0"]; return 0 }, map[string]int{"commits": 2, "comments": 2}},
		"another repository": {"activity", func(w map[string]any) int {
			slotOf(w, "a0")["repository"] = map[string]any{"nameWithOwner": "example-org/one"}
			return 0
		}, map[string]int{"commits": 1, "comments": 1}},
		"another head": {"activity", func(w map[string]any) int {
			c := commitOf(w, "a0")
			c["oid"], c["committedDate"] = strings.Repeat("e", 40), "2099-01-01T00:00:00Z"
			return 0
		}, map[string]int{"commits": 1}},
		"a head without its date":  {"activity", func(w map[string]any) int { delete(commitOf(w, "a0"), "committedDate"); return 0 }, map[string]int{"commits": 1}},
		"a head without signature": {"activity", func(w map[string]any) int { delete(commitOf(w, "a0"), "signature"); return 0 }, map[string]int{"commits": 1}},
		"a head without committer": {"activity", func(w map[string]any) int { delete(commitOf(w, "a0"), "committer"); return 0 }, map[string]int{"commits": 1}},
		"no head":                  {"activity", func(w map[string]any) int { slotOf(w, "a0")["head"].(map[string]any)["nodes"] = []any{}; return 0 }, map[string]int{"commits": 1}},
		"a head list of null":      {"activity", func(w map[string]any) int { slotOf(w, "a0")["head"] = nil; return 0 }, map[string]int{"commits": 1}},
		"an error on the head":     {"activity", func(w map[string]any) int { errorAt(w, "", "repository", "a0", "head"); return 0 }, map[string]int{"commits": 1}},
		"comments without an end": {"activity", func(w map[string]any) int {
			l := slotOf(w, "a1")["comments"].(map[string]any)
			l["nodes"] = []any{}
			delete(l, "pageInfo")
			return 0
		}, map[string]int{"comments": 1}},
		"comments that go on": {"activity", func(w map[string]any) int {
			l := slotOf(w, "a1")["comments"].(map[string]any)
			l["nodes"] = []any{}
			l["pageInfo"] = map[string]any{"hasNextPage": true}
			return 0
		}, map[string]int{"comments": 1}},
		"comments of null":       {"activity", func(w map[string]any) int { slotOf(w, "a1")["comments"] = nil; return 0 }, map[string]int{"comments": 1}},
		"comments without nodes": {"activity", func(w map[string]any) int { slotOf(w, "a1")["comments"].(map[string]any)["nodes"] = nil; return 0 }, map[string]int{"comments": 1}},
		"more comments than asked for": {"activity", func(w map[string]any) int {
			reply := map[string]any{"createdAt": "2099-01-01T00:00:00Z", "author": standWorker.actor()}
			nodes := make([]any, 101)
			for i := range nodes {
				nodes[i] = reply
			}
			slotOf(w, "a0")["comments"].(map[string]any)["nodes"] = nodes
			return 0
		}, map[string]int{"comments": 1}},
		"a comment of null": {"activity", func(w map[string]any) int {
			slotOf(w, "a1")["comments"].(map[string]any)["nodes"] = []any{nil}
			return 0
		}, map[string]int{"comments": 1}},
		"an error on the comments": {"activity", func(w map[string]any) int {
			l := slotOf(w, "a1")["comments"].(map[string]any)
			l["nodes"] = []any{}
			errorAt(w, "", "repository", "a1", "comments")
			return 0
		}, map[string]int{"comments": 1}},
		"an error on the change": {"activity", func(w map[string]any) int {
			slotOf(w, "a1")["comments"].(map[string]any)["nodes"] = []any{}
			errorAt(w, "", "repository", "a1")
			return 0
		}, map[string]int{"comments": 1, "commits": 1}},
		"an error about nothing":   {"activity", func(w map[string]any) int { errorAt(w, ""); return 0 }, map[string]int{"comments": 5, "commits": 5}},
		"a refused activity query": {"activity", func(w map[string]any) int { return http.StatusForbidden }, map[string]int{"comments": 5, "commits": 5}},
		"an unfinished activity":   {"activity", func(w map[string]any) int { return http.StatusBadGateway }, map[string]int{"comments": 5, "commits": 5}},
		"no such branch":           {"compares", func(w map[string]any) int { repoOf(w)["ref"].(map[string]any)["a0"] = nil; return 0 }, map[string]int{"compare": 1}},
		"no main":                  {"compares", func(w map[string]any) int { repoOf(w)["ref"] = nil; return 0 }, map[string]int{"compare": 4}},
		"compares elsewhere": {"compares", func(w map[string]any) int {
			compareOf(w, "a0")["behindBy"] = 999
			repoOf(w)["nameWithOwner"] = "example-org/one"
			return 0
		}, map[string]int{"compare": 4}},
		"a compare of another head": {"compares", func(w map[string]any) int {
			c := compareOf(w, "a0")
			c["behindBy"], c["headTarget"] = 999, map[string]any{"oid": strings.Repeat("e", 40)}
			return 0
		}, map[string]int{"compare": 1}},
		"two compares swapped": {"compares", func(w map[string]any) int {
			r := repoOf(w)["ref"].(map[string]any)
			r["a0"], r["a1"] = r["a1"], r["a0"]
			return 0
		}, map[string]int{"compare": 2}},
		"a compare without a head": {"compares", func(w map[string]any) int { delete(compareOf(w, "a0"), "headTarget"); return 0 }, map[string]int{"compare": 1}},
		"no count":                 {"compares", func(w map[string]any) int { delete(compareOf(w, "a0"), "behindBy"); return 0 }, map[string]int{"compare": 1}},
		"no status":                {"compares", func(w map[string]any) int { delete(compareOf(w, "a0"), "status"); return 0 }, map[string]int{"compare": 1}},
		"a count against its word": {"compares", func(w map[string]any) int { compareOf(w, "a0")["behindBy"] = 0; return 0 }, map[string]int{"compare": 1}},
		"an error on a compare": {"compares", func(w map[string]any) int {
			compareOf(w, "a0")["behindBy"] = 999
			errorAt(w, "", "repository", "ref", "a0")
			return 0
		}, map[string]int{"compare": 1}},
		"an error about the ref": {"compares", func(w map[string]any) int {
			compareOf(w, "a0")["behindBy"] = 999
			errorAt(w, "", "repository", "ref")
			return 0
		}, map[string]int{"compare": 4}},
		"a refused compare query": {"compares", func(w map[string]any) int { return http.StatusForbidden }, map[string]int{"compare": 4}},
		"an unfinished compare":   {"compares", func(w map[string]any) int { return http.StatusBadGateway }, map[string]int{"compare": 4}},
	} {
		t.Run(name, func(t *testing.T) {
			sf := newStandForge(t)
			sf.add(standMain, func(p *standPR) { p.behind = 300 })
			sf.add(standMain, func(p *standPR) { p.comments = []standComment{{standWorker, sf.now.Add(-time.Hour)}} }) // not stalled
			sf.add(standMain, func(p *standPR) { p.author, p.committer = standIssues, standIssues })
			sf.add(standMain, func(p *standPR) { p.by, p.author, p.committer = standPerson, standPerson, standPerson })
			sf.add(standMain, func(p *standPR) { p.comments = []standComment{{standWorker, sf.now.Add(-100 * time.Hour)}} })
			want, _ := sf.alone(t, "--json")
			sf.run(t, "--json") // who has which address is then known for a minute
			_, plain := sf.run(t, "--json")
			sf.bend = func(kind string, w map[string]any) int {
				if kind != c.kind {
					return 0
				}
				return c.bend(w)
			}
			got, sent := sf.run(t, "--json")
			if got != want {
				t.Fatalf("the report changed: %s", standDiff(got, want))
			}
			for _, kind := range []string{"commits", "comments", "compare"} {
				if extra := sent[kind] - plain[kind]; extra > c.most[kind] || c.most[kind] > 0 && extra < 1 {
					t.Errorf("%d more single reads of %s, want %d: %s", extra, kind, c.most[kind], standKinds(sent))
				}
			}
		})
	}
}

// A change whose own read fails too is could-not-check, by the part that failed, and hides no other.
func TestStalledSharedAndOwnReadFail(t *testing.T) {
	sf := newStandForge(t)
	for range 3 {
		sf.add(standMain, nil)
	}
	head := sf.prs[standMain][0].head
	sf.bend = func(kind string, w map[string]any) int {
		switch kind {
		case "activity":
			slotOf(w, "a0")["head"], slotOf(w, "a1")["comments"] = nil, nil
		case "comments":
			return http.StatusNotFound
		}
		return 0
	}
	sf.rest = func(kind, id string) int {
		if kind == "commits" && id == head {
			return http.StatusNotFound
		}
		return 0
	}
	out, _ := sf.run(t, "--json")
	var rep stalledReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Stalled) != 1 || rep.Stalled[0].Number != 3 || len(rep.Unassessable) != 2 ||
		!strings.Contains(rep.Unassessable[0].Reason, "cannot read author comments") || !strings.Contains(rep.Unassessable[1].Reason, "cannot read head-commit push date") {
		t.Fatalf("%s", out)
	}
}

// When the forge says that its limit is used up, the rest is could-not-check without another request.
func TestStalledAsksNoMoreWhenTheLimitIsSpent(t *testing.T) {
	spent := func(w map[string]any) { errorAt(w, "RATE_LIMITED", "repository") }
	sf := newStandForge(t)
	for range 60 { // more than one shared query of each kind
		sf.add(standMain, nil)
	}
	sf.bend = func(kind string, w map[string]any) int {
		if kind == "activity" {
			spent(w)
		}
		return 0
	}
	out, sent := sf.run(t, "--json")
	var rep stalledReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Unassessable) != 60 || len(rep.Stalled) != 0 || sent["activity"] != 1 || sent["commits"]+sent["comments"] != 0 {
		t.Errorf("activity: %d could not be checked, %d stalled; %s", len(rep.Unassessable), len(rep.Stalled), standKinds(sent))
	}

	sf.bend = func(kind string, w map[string]any) int {
		if kind == "compares" {
			spent(w)
		}
		return 0
	}
	out, sent = sf.run(t, "--json")
	rep = stalledReport{}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Stalled) != 60 || sent["compares"] != 1 || sent["compare"] != 0 {
		t.Errorf("compares: %d stalled; %s", len(rep.Stalled), standKinds(sent))
	}
	for _, r := range rep.Stalled {
		if r.BehindMain != -1 || r.Disposition != "shepherd" {
			t.Fatalf("a compare that was not read: %+v", r)
		}
	}
}

// Who pushed a head is the forge's word for that very pair of addresses, also where the shared
// answer names no account.
func TestStalledNamesWhoPushed(t *testing.T) {
	sf := newStandForge(t)
	pairs := [][2]standBy{{standWorker, standWorker}, {standIssues, standIssues}, {standWorker, standPerson}, {standPerson, standNobody}, {standIssues, standNobody}, {standNobody, standNobody}, {standNobody, standIssues}}
	want := []string{"assay-worker-app[bot]", "assay-issue-loop-app[bot]", "grace", "grace", "assay-issue-loop-app[bot]", "", "assay-issue-loop-app[bot]"}
	for range 3 {
		for _, by := range pairs {
			sf.add(standMain, func(p *standPR) { p.author, p.committer = by[0], by[1] })
		}
	}
	single, _ := sf.alone(t, "--json")
	out, sent := sf.run(t, "--json")
	if out != single {
		t.Fatalf("the report changed: %s", standDiff(out, single))
	}
	if sent["commits"] > len(pairs)-1 { // at most one for each pair whose committer is not named
		t.Errorf("%s", standKinds(sent))
	}
	var rep stalledReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Stalled {
		if r.LastPushBy != want[(r.Number-1)%len(want)] {
			t.Errorf("#%d: pushed by %q, want %q", r.Number, r.LastPushBy, want[(r.Number-1)%len(want)])
		}
	}
	// The pair's one commit cannot be read: each head is then read by itself.
	sf2 := newStandForge(t)
	for range 3 {
		sf2.add(standMain, nil)
	}
	first := true
	sf2.rest = func(kind, _ string) int {
		if kind == "commits" && first {
			first = false
			return http.StatusNotFound
		}
		return 0
	}
	if out, sent := sf2.run(t, "--json"); strings.Count(out, `"lastPushBy":`) != 3 || sent["commits"] > 4 {
		t.Errorf("%s\n%s", standKinds(sent), out)
	}
}

// A thread and a list of reviews that one page does not hold are read to their ends.
func TestStalledLongLists(t *testing.T) {
	sf := newStandForge(t)
	sf.add(standMain, func(p *standPR) {
		for range 150 {
			p.comments = append(p.comments, standComment{standPerson, sf.now.Add(-200 * time.Hour)})
		}
		p.comments = append(p.comments, standComment{standWorker, sf.now.Add(-time.Hour)}) // on the second page
	})
	sf.add(standMain, func(p *standPR) { p.longReviews = true })
	sf.add(standMain, func(p *standPR) { // one page, and full
		for range 100 {
			p.comments = append(p.comments, standComment{standWorker, sf.now.Add(-100 * time.Hour)})
		}
	})
	sf.add(standMain, nil)
	want, _ := sf.alone(t, "--json")
	got, sent := sf.run(t, "--json")
	if got != want || strings.Count(got, `"headSHA"`) != 3 {
		t.Fatalf("%s\n%s", standDiff(got, want), got)
	}
	if sent["reviews"] != 1 || sent["comments"] != 2 {
		t.Errorf("%s", standKinds(sent))
	}
}

// A head commit that is read by itself costs one request, however many files it has.
func TestStalledReadsNoFilesOfAHead(t *testing.T) {
	sf := newStandForge(t)
	sf.add(standMain, func(p *standPR) { p.files = 2950 })
	sf.bend = func(kind string, w map[string]any) int {
		if kind == "activity" {
			slotOf(w, "a0")["head"] = nil
		}
		return 0
	}
	out, sent := sf.run(t, "--json")
	if sent["commits"] != 1 || !strings.Contains(out, fmt.Sprintf(`"headSHA": "%s"`, sf.prs[standMain][0].head)) {
		t.Errorf("%s\n%s", standKinds(sent), out)
	}
}
