package deskkit

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// decodesAnyway is a file as a reader would take it that stops where the JSON value ends.
func decodesAnyway(raw []byte) *changeHistory {
	z, err := gzip.NewReader(bytes.NewReader(raw))
	h := &changeHistory{}
	if err != nil || json.NewDecoder(z).Decode(h) != nil {
		return nil
	}
	return h
}

// A damaged file is read as what was written, or as nothing. Every bit of it is flipped, it is cut at
// every length, and bytes are put behind it.
func TestChangeHistoryDamagedFile(t *testing.T) {
	h := newHistoryForge(t, 60)
	h.now = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	h.check("first read")
	path := keptHistoryFile(t)
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := loadChangeHistory(h.forge(), pagedRepo)
	if !want.Whole || len(want.Changes) != 60 {
		t.Fatalf("the kept list does not load: %+v", want)
	}
	nothing := &changeHistory{keptFile: want.keptFile, at: map[int]int{}}
	load := func(what string, raw []byte) *changeHistory {
		t.Helper()
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		got := loadChangeHistory(h.forge(), pagedRepo)
		if !reflect.DeepEqual(got, want) && !reflect.DeepEqual(got, nothing) {
			t.Errorf("%s: loads with other content", what)
		}
		return got
	}
	misleading := 0
	for bit := range 8 * len(good) {
		raw := bytes.Clone(good)
		raw[bit/8] ^= 1 << (bit % 8)
		load(fmt.Sprintf("bit %d of byte %d flipped", bit%8, bit/8), raw)
		if d := decodesAnyway(raw); d != nil && d.Whole && !reflect.DeepEqual(d.Changes, want.Changes) {
			if misleading++; misleading%10 == 0 { // the answer too, for some of them
				h.check(fmt.Sprintf("bit %d of byte %d flipped", bit%8, bit/8))
			}
		}
	}
	if misleading < 100 {
		t.Errorf("only %d flipped bits give a list that still decodes", misleading)
	}
	for n := range good {
		if got := load(fmt.Sprintf("cut to %d bytes", n), good[:n]); got.Whole {
			t.Errorf("cut to %d of %d bytes: taken for whole", n, len(good))
		}
	}
	for _, more := range []string{"\x00", "text", string(good[:len(good)-1]), string(good)} {
		if got := load("with more behind it", append(bytes.Clone(good), more...)); got.Whole {
			t.Errorf("%d bytes behind the end: taken for whole", len(more))
		}
	}
	t.Logf("%d bits flipped, %d of them in a way that still decodes", 8*len(good), misleading)
}

// An answer that lacks something is no answer. It is not given out, nothing of it is kept, and it is
// not taken for a list that does not add up.
func TestChangeHistoryPartialAnswer(t *testing.T) {
	node := func(change func(n map[string]any)) func(_, r map[string]any) {
		return func(_, r map[string]any) {
			if nodes := r["pullRequests"].(map[string]any)["nodes"].([]any); len(nodes) > 0 {
				change(nodes[0].(map[string]any))
			}
		}
	}
	for name, answer := range map[string]func(a, r map[string]any){
		"an error beside the data": func(a, _ map[string]any) { a["errors"] = []any{map[string]any{"message": "something went wrong"}} },
		"no repository":            func(a, _ map[string]any) { a["data"] = map[string]any{"repository": nil} },
		"no id":                    func(_, r map[string]any) { delete(r, "id") },
		"no list":                  func(_, r map[string]any) { r["pullRequests"] = nil },
		"no open total":            func(_, r map[string]any) { r["open"] = nil },
		"no merged total":          func(_, r map[string]any) { r["merged"] = map[string]any{} },
		"no closed total":          func(_, r map[string]any) { delete(r, "closed") },
		"no number":                node(func(n map[string]any) { delete(n, "number") }),
		"no body":                  node(func(n map[string]any) { n["body"] = nil }),
		"no time":                  node(func(n map[string]any) { delete(n, "updatedAt") }),
		"no state":                 node(func(n map[string]any) { delete(n, "state") }),
		"no change": func(_, r map[string]any) {
			if nodes := r["pullRequests"].(map[string]any)["nodes"].([]any); len(nodes) > 0 {
				nodes[0] = nil
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHistoryForge(t, 700)
			h.answer = answer
			h.bounded("first read")
			h.answer = nil
			h.check("the next run")
			h.touch(3, "MERGED", "Brief: other/01\n")
			h.answer = answer
			h.bounded("a later read")
			h.answer = nil
			if h.check("and after it"); h.history != 1 {
				t.Errorf("%d requests: the kept list was lost", h.history)
			}
		})
	}
}

// What the forge serves from before an update does not undo it.
func TestChangeHistoryOlderCopy(t *testing.T) {
	h := newHistoryForge(t, 300)
	old := h.changes[294]
	h.touch(295, "MERGED", "Brief: s/new\n")
	h.check("first read")
	h.serve = func(list []keptChange) { list[294] = old }
	h.check("an older copy")
}

// An update that the forge serves late is found by the next read, for keptOverlap also behind a page
// of newer ones. One served later than that is found by the next whole read.
func TestChangeHistoryLateUpdate(t *testing.T) {
	h := newHistoryForge(t, 400)
	h.now = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	h.check("first read")
	late := func(behind time.Duration, body string) {
		t.Helper()
		was, at := h.changes[2], h.tick()
		h.changes[2] = keptChange{Number: 3, State: was.State, Body: body, UpdatedAt: at}
		for n := 101; n <= 250; n++ {
			h.changes[n-1].UpdatedAt = at.Add(behind * time.Duration(n-100) / 150)
		}
		h.minute += int(behind / time.Minute)
		h.serve = func(list []keptChange) { list[2] = was }
		if refs, incomplete, err := h.read(); err != nil || incomplete || len(refs) != 360 {
			t.Fatalf("%d changes, %v, %v", len(refs), incomplete, err)
		}
		h.serve = nil
	}
	late(keptOverlap-time.Minute, "Brief: late/01\n")
	h.check("served within the overlap")

	late(keptOverlap+10*time.Minute, "Brief: late/02\n")
	missing := func() bool {
		refs, incomplete, err := h.read()
		if err != nil || incomplete {
			t.Fatal(incomplete, err)
		}
		for _, r := range refs {
			if r.Number == 3 {
				return r.Body != "Brief: late/02\n"
			}
		}
		return true
	}
	h.now = h.now.Add(keptWalkAgain - time.Second)
	if !missing() {
		t.Error("the update is not behind the overlap, so this test shows nothing")
	}
	h.now = h.now.Add(time.Second)
	h.check("after the next whole read")
}

// The list is read again whole once in keptWalkAgain, and a clock that went back counts as that.
func TestChangeHistoryIsReadAgainWhole(t *testing.T) {
	h := newHistoryForge(t, 4700)
	h.now = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	h.check("first read")
	first := h.history
	h.now = h.now.Add(keptWalkAgain - time.Second)
	h.check("before the time")
	repeat := h.history
	h.now = h.now.Add(time.Second)
	h.check("after the time")
	again := h.history
	h.check("the run after it")
	if first > 4700/changeHistoryPage+3 || again != first || repeat != 1 || h.history != 1 {
		t.Errorf("%d requests, %d for a repeat, %d for the next whole read, %d after it", first, repeat, again, h.history)
	}
	t.Logf("4700 changes: %d requests for the first run, %d for a repeat, %d for one after %v", first, repeat, again, keptWalkAgain)
	h.now = h.now.Add(-time.Hour)
	if h.check("the clock went back"); h.history != first {
		t.Errorf("%d requests for a list from the future", h.history)
	}
}

// A repository that takes the name of another one has none of its changes, whenever it takes it.
func TestChangeHistoryIsOfOneRepository(t *testing.T) {
	swap := func(h *historyForge, id string) {
		h.id = id
		for i := range h.changes { // the same numbers, states and times
			h.changes[i].Body = "Brief: " + strings.ToLower(id) + "/01\n"
		}
	}
	h := newHistoryForge(t, 250)
	h.check("first read")
	swap(h, "R2")
	h.check("another one has the name")
	if h.check("again"); h.history != 1 {
		t.Errorf("%d requests, want 1", h.history)
	}
	for at := 2; at <= 5; at++ {
		h = newHistoryForge(t, 250)
		h.event = func(h *historyForge, i int) {
			if i == at {
				swap(h, "R2")
			}
		}
		h.check(fmt.Sprintf("another one takes the name at request %d", at))
	}
	h = newHistoryForge(t, 1200)
	h.fault = func(i int) int {
		if i == 12 {
			return http.StatusTooManyRequests
		}
		return 0
	}
	if _, _, err := h.read(); !IsForgeRateLimited(err) {
		t.Fatal(err)
	}
	h.fault = nil
	swap(h, "R3")
	h.check("another one has the name of a list that was not read to its end")
}

// A file counts for the repository, the API address and the caller that it was written for, whatever
// its name says.
func TestChangeHistoryFileOfAnother(t *testing.T) {
	h := newHistoryForge(t, 30)
	h.check("first read")
	own := keptHistoryFile(t)
	raw, err := os.ReadFile(own)
	if err != nil {
		t.Fatal(err)
	}
	if !loadChangeHistory(h.forge(), pagedRepo).Whole {
		t.Fatal("the kept list does not load")
	}
	api, caller := h.forge(), h.forge()
	api.BaseURL, caller.Token = h.srv.URL+"/other", "another"
	for name, c := range map[string]struct {
		g    *GitHubForge
		repo ForgeRepo
	}{
		"repository": {h.forge(), ForgeRepo{Owner: "o", Name: "s"}}, "API address": {api, pagedRepo}, "caller": {caller, pagedRepo},
	} {
		f := c.g.keptFileOf(c.repo, "history")
		if f.path == own {
			t.Errorf("another %s has the same file", name)
		}
		if err := os.WriteFile(f.path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := loadChangeHistory(c.g, c.repo); got.Whole || len(got.Changes) != 0 {
			t.Errorf("the list of another %s is taken", name)
		}
	}
}

// When the forge says that this caller may not see the repository, the text of its pull requests goes
// at once. When it says something else, the list stays.
func TestChangeHistoryGoesWithTheAccess(t *testing.T) {
	gone := func(a, _ map[string]any) {
		a["data"] = map[string]any{"repository": nil}
		a["errors"] = []any{map[string]any{"type": "NOT_FOUND", "path": []any{"repository"}, "message": "Could not resolve to a Repository"}}
	}
	for name, c := range map[string]struct {
		code   int
		answer func(a, r map[string]any)
		left   int
	}{
		"not found": {code: http.StatusNotFound}, "forbidden": {code: http.StatusForbidden}, "no such repository": {answer: gone},
		"a limit": {code: http.StatusTooManyRequests, left: 1}, "an outage": {code: http.StatusBadGateway, left: 1},
	} {
		h := newHistoryForge(t, 30)
		h.check("first read")
		h.answer = c.answer
		h.fault = func(int) int { return c.code }
		_, _, _ = h.read()
		if left := keptFiles(t); len(left) != c.left {
			t.Errorf("%s: %q are left, want %d", name, left, c.left)
		}
	}
}

// A list that does not add up twice rests for a day, and the run that decides so says it, once.
func TestChangeHistoryRestIsSaid(t *testing.T) {
	var said bytes.Buffer
	old := changeHistoryNotices
	changeHistoryNotices = &said
	t.Cleanup(func() { changeHistoryNotices = old })
	h := newHistoryForge(t, 700)
	h.now = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	h.check("first read")
	h.changes = h.changes[:699]
	if h.check("once"); said.Len() != 0 {
		t.Errorf("a list that one more read put right: %q", said.String())
	}
	h.hidden = 1
	h.bounded("twice")
	text := said.String()
	if strings.Count(text, "\n") != 1 || !strings.Contains(text, pagedRepo.Slug()) || !strings.Contains(text, "2026-02-02T00:00:00Z") {
		t.Errorf("said %q", text)
	}
	h.now = h.now.Add(changeHistoryRest - time.Second)
	if h.bounded("resting"); h.history != 0 || said.String() != text {
		t.Errorf("%d requests, and said %q", h.history, said.String())
	}
	h.hidden = 0
	h.now = h.now.Add(time.Second)
	h.check("after the rest")
}
