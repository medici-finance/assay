package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// usageRE is what a run says of its cost.
var usageRE = regexp.MustCompile(`(?s)"usage": \{.*?\}`)

// busyHub is a repository of a desk's size: many open issues, sign-off cards, and a history of
// changes that is longer than one list holds.
func busyHub(t *testing.T) *fakeHub {
	h := newFakeHub(t)
	stamp := func(n int) string { return fmt.Sprintf("2026-09-%02dT%02d:%02d:00Z", 1+n/1440, n/60%24, n%60) }
	for n := 1; n <= 1600; n++ {
		more := obj{"createdAt": stamp(n), "updatedAt": stamp(n), "comments": []any{}}
		if n > 1300 { // a card, whose label was changed since: only its own read tells the history
			more["labels"] = []any{obj{"name": "verify-gate"}}
			more["title"] = fmt.Sprintf("Sign off x/%d now", n)
			more["timelineItems"] = []any{labelled("LabeledEvent", "verify-gate", "verify-gate", "2026-10-30T00:00:00Z", who("person", 7), nil)}
		}
		h.issues[n] = hubIssue(n, more)
	}
	for n := 2001; n <= 2700; n++ {
		more := obj{"createdAt": stamp(n), "updatedAt": stamp(n), "comments": []any{}, "reviewThreads": []any{}}
		if n%5 == 0 {
			more["state"], more["merged"], more["mergedAt"], more["mergeCommit"] = "OPEN", false, nil, nil
		}
		h.changes[n] = hubChange(n, more)
	}
	return h
}

// statusgenReads is one run of statusgen: it reads through this tool with the custody credential.
func statusgenReads(t *testing.T, need forge.Need) (*tree.Forge, int) {
	t.Helper()
	runs := 0
	need.Repo = ciRepo
	need.Run = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		runs++
		var out, errs bytes.Buffer
		run(args, &out, &errs)
		if out.Len() == 0 {
			return nil, errors.New(errs.String())
		}
		return out.Bytes(), nil
	}
	f := forge.Load(context.Background(), need)
	f.Used = ""
	return f, runs
}

// TestStatusgenRequestCeiling: what a report or a queue asks for costs a few requests after the first
// run, and is the same as when everything is read afresh.
func TestStatusgenRequestCeiling(t *testing.T) {
	h := busyHub(t)
	ciSetup(t, &recSrv{Server: h.Server})
	cards := []string{}
	for n := 1301; n <= 1600; n++ {
		cards = append(cards, fmt.Sprintf("x/%d", n))
	}
	need := func() forge.Need {
		return forge.Need{OpenAll: true, Merged: true, OpenPRs: true, Labelled: true, Cards: cards, PRs: []int{2690, 2691}}
	}
	read := func(when string, home string) (*tree.Forge, int) {
		t.Setenv("HOME", home)
		h.reset()
		f, runs := statusgenReads(t, need())
		rest, graph := h.sent()
		t.Logf("%s: %d requests in %d runs", when, rest+graph, runs)
		for area, why := range f.Missing {
			if why != tree.NotAsked && area != tree.OlderPRs {
				t.Fatalf("%s: %s: %s", when, area, why)
			}
		}
		return f, rest + graph
	}
	home := t.TempDir()
	_, first := read("first", home)
	_, again := read("again", home)
	h.issues[1400]["title"], h.issues[1400]["updatedAt"] = "Sign off x/1400 again", "2026-10-01T00:00:00Z"
	h.changes[2690]["title"], h.changes[2690]["updatedAt"] = "another", "2026-10-01T00:00:00Z"
	kept, after := read("after two updates", home)
	fresh, whole := read("without what is kept", t.TempDir())
	if !reflect.DeepEqual(kept, fresh) {
		t.Error("what is kept reads as something else than the forge")
	}
	// Six of them are the records of the 300 cards, 50 at a time.
	if first < 350 || whole < 350 || again > 36 || after > 36 {
		t.Errorf("first %d, again %d, after two updates %d, afresh %d requests", first, again, after, whole)
	}
}

// TestDeskreadListCeilings: each list, and the label histories of many issues, asked for again.
func TestDeskreadListCeilings(t *testing.T) {
	h := busyHub(t)
	ciSetup(t, &recSrv{Server: h.Server})
	t.Setenv("HOME", t.TempDir())
	histories := []string{"label-events"}
	for n := 1301; n <= 1600; n++ {
		histories = append(histories, "--issue", fmt.Sprintf("%s#%d", ciRepo, n))
	}
	for _, c := range []struct {
		args        []string
		first, then int
	}{
		{[]string{"issues", "--repo", ciRepo}, 17, 1},
		{[]string{"changes", "--repo", ciRepo, "--state", "open"}, 7, 1},
		{[]string{"changes", "--repo", ciRepo, "--state", "merged"}, 21, 1},
		{[]string{"changes", "--repo", ciRepo, "--state", "all"}, 21, 1},
		{[]string{"issue-list", "--repo", ciRepo, "--state", "all", "--label", "verify-gate"}, 4, 1},
		{histories, 303, 3},
	} {
		var said [2]string
		for i, most := range []int{c.first, c.then} {
			h.reset()
			var out, errs bytes.Buffer
			if code := run(c.args, &out, &errs); code != deskkit.ExitOK {
				t.Fatalf("%v: %s", c.args[:3], &errs)
			}
			said[i] = usageRE.ReplaceAllString(out.String(), "")
			if rest, graph := h.sent(); rest+graph > most {
				t.Errorf("%v, run %d: %d requests, want at most %d", c.args[:3], i+1, rest+graph, most)
			}
		}
		if said[0] != said[1] {
			t.Errorf("%v: the answers differ", c.args[:3])
		}
	}
}

// A label that the forge serves with an update time that stands is not in the kept list until the next
// whole walk. What decides by labels does not read that list.
func TestLabelsThatDecideAreReadLive(t *testing.T) {
	h := newFakeHub(t)
	ciSetup(t, &recSrv{Server: h.Server})
	t.Setenv("HOME", t.TempDir())
	for n := 1; n <= 30; n++ {
		h.issues[n] = hubIssue(n, obj{"labels": []any{obj{"name": "needs-decision"}}, "comments": []any{}})
	}
	h.issues[7]["labels"] = []any{obj{"name": "bug"}}
	lists := map[string][]string{
		"issues":     {"issues", "--repo", ciRepo},
		"issue-list": {"issue-list", "--repo", ciRepo, "--state", "all", "--label", "needs-decision"},
	}
	said := func(args ...string) string {
		var out, errs bytes.Buffer
		if code := run(args, &out, &errs); code != deskkit.ExitOK {
			t.Fatalf("%v: %s", args, &errs)
		}
		return usageRE.ReplaceAllString(out.String(), "")
	}
	for _, args := range lists {
		said(args...)
	}
	h.issues[7]["labels"], h.issues[8]["labels"] = h.issues[8]["labels"], h.issues[7]["labels"] // so that no count tells
	for name, args := range lists {
		kept, live := said(args...), said(append(args, "--live")...)
		if kept == live {
			t.Errorf("%s: the kept list has the change, so this test shows nothing", name)
		}
	}
	f, _ := statusgenReads(t, forge.Need{OpenAll: true, Labelled: true})
	if got := f.Issues[7].Labels; !reflect.DeepEqual(got, []string{"needs-decision"}) {
		t.Errorf("statusgen reads the labels of #7 as %q", got)
	}
	asked, _ := f.Decisions.All()
	if !slices.Contains(asked, 7) || slices.Contains(asked, 8) {
		t.Errorf("statusgen reads as the questions to a person: %v", asked)
	}
}
