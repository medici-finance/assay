package deskkit

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// labelHub is a GitHub that serves the update times of issues and the events of each.
type labelHub struct {
	updated map[int]time.Time
	events  map[int][]keptObj
	people  map[string]int64
	now     time.Time
	home    string
	id      string            // of the repository
	labels  map[string]string // by id
	size    int               // of a page of labels
	token   string            // more of the caller's
	graph   int
	single  int
	answer  string // in place of the shared answer
	srv     *httptest.Server
}

func newLabelHub(t *testing.T, issues int) *labelHub {
	t.Helper()
	old := dirOverride
	dirOverride = t.TempDir()
	t.Cleanup(func() { dirOverride = old })
	h := &labelHub{updated: map[int]time.Time{}, events: map[int][]keptObj{}, people: map[string]int64{"ada": 1, "eve": 66},
		now: time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC), home: "o/r", id: "R1", size: 100,
		labels: map[string]string{"L1": "risk:high", "L2": "needs-decision", "L3": "needs-human"}}
	for n := 1; n <= issues; n++ {
		h.updated[n] = h.now.Add(-24 * time.Hour)
		h.label(n, "risk:high", false, "ada", n%2 == 0)
	}
	h.srv = httptest.NewServer(h)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *labelHub) label(n int, name string, off bool, by string, app bool) {
	e := keptObj{"event": map[bool]string{false: "labeled", true: "unlabeled"}[off], "created_at": h.updated[n], "label": labelID(name), "by": by, "performed_via_github_app": nil}
	if app {
		e["performed_via_github_app"] = keptObj{"slug": "some-app"}
	}
	h.events[n] = append(h.events[n], e)
}

func labelID(name string) string {
	return map[string]string{"risk:high": "L1", "needs-decision": "L2", "needs-human": "L3"}[name]
}

// actor is the account of an id as the forge calls it now. An app is "x[bot]" in one interface, and a
// Bot "x" in the other.
func (h *labelHub) actor(id int64) (login string, there bool) {
	for name, n := range h.people {
		if n == id {
			return name, true
		}
	}
	return "", false
}

func (h *labelHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path != "/graphql" {
		h.single++
		n, _ := strconv.Atoi(strings.Split(r.URL.Path, "/")[5])
		if h.updated[n].IsZero() {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out := []any{}
		for _, e := range h.events[n] {
			by := e["by"].(string)
			id, there := h.people[by]
			if !there {
				by, id = "renamed", 1
			}
			name := h.labels[e["label"].(string)] // "": the forge no longer names it
			out = append(out, keptObj{"event": e["event"], "created_at": e["created_at"], "label": keptObj{"name": name}, "performed_via_github_app": e["performed_via_github_app"],
				"actor": keptObj{"login": by, "id": id, "node_id": fmt.Sprintf("A%d", id)}})
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	h.graph++
	if h.answer != "" {
		_, _ = fmt.Fprint(w, h.answer)
		return
	}
	var in struct{ Variables map[string]any }
	_ = json.NewDecoder(r.Body).Decode(&in)
	repo, names, errs := keptObj{"id": h.id, "nameWithOwner": h.home}, []any{}, []any{}
	for k, use := range in.Variables {
		if slot, is := strings.CutPrefix(k, "use"); is && use == true {
			n := int(in.Variables["n"+slot].(float64))
			repo["a"+slot] = nil
			if at := h.updated[n]; !at.IsZero() {
				last := []any{}
				if all := h.events[n]; len(all) > 0 {
					last = append(last, keptObj{"createdAt": all[len(all)-1]["created_at"]})
				}
				repo["a"+slot] = keptObj{"number": n, "updatedAt": at, "marks": keptObj{"nodes": last}}
			} else {
				errs = append(errs, keptObj{"message": "no such issue", "path": []any{"repository", "a" + slot}})
			}
		}
	}
	for i, id := range in.Variables["ids"].([]any) {
		n, _ := strconv.ParseInt(id.(string)[1:], 10, 64)
		login, there := h.actor(n)
		if !there {
			names, errs = append(names, nil), append(errs, keptObj{"message": "no such node", "path": []any{"names", i}})
			continue
		}
		slug, app := strings.CutSuffix(login, "[bot]")
		names = append(names, keptObj{"__typename": map[bool]string{false: "User", true: "Bot"}[app], "login": slug, "databaseId": n})
	}
	ids := slices.Sorted(maps.Keys(h.labels))
	after, _ := in.Variables["labels"].(string)
	from, _ := strconv.Atoi(after)
	labels := []any{}
	for _, id := range ids[from:min(from+h.size, len(ids))] {
		labels = append(labels, keptObj{"id": id, "name": h.labels[id]})
	}
	repo["labels"] = keptObj{"pageInfo": keptObj{"hasNextPage": from+h.size < len(ids), "endCursor": strconv.Itoa(from + h.size)}, "nodes": labels}
	_ = json.NewEncoder(w).Encode(keptObj{"data": keptObj{"repository": repo, "names": names}, "errors": errs})
}

func (h *labelHub) forge() Forge {
	return OutboundChecked(&GitHubForge{Token: "stub" + h.token, BaseURL: h.srv.URL, Client: h.srv.Client(), now: func() time.Time { return h.now }}, "worker")
}

// read is one run over issues 1 to n, and must give what the single reads give.
func (h *labelHub) read(t *testing.T, when string, n int) (graph, single int) {
	t.Helper()
	h.graph, h.single = 0, 0
	f := h.forge()
	var numbers []int
	for i := range n {
		numbers = append(numbers, i+1)
	}
	kept := KeptLabelHistories(f, keptRepoOR, numbers)
	got := map[int]*LabelHistory{}
	for _, i := range numbers {
		if got[i] = kept.Of(i); got[i] == nil {
			got[i], _ = f.IssueLabelHistory(keptRepoOR, i)
			kept.Keep(i, got[i])
		}
	}
	kept.Save()
	graph, single = h.graph, h.single
	for _, i := range numbers {
		if want, _ := f.IssueLabelHistory(keptRepoOR, i); !reflect.DeepEqual(got[i], want) {
			t.Fatalf("%s: #%d is %+v, want %+v", when, i, got[i], want)
		}
	}
	return graph, single
}

func TestKeptLabelHistoriesReadOnlyWhatMoved(t *testing.T) {
	h := newLabelHub(t, 250)
	if graph, single := h.read(t, "first", 250); graph != 3 || single != 250 {
		t.Errorf("first: %d and %d requests", graph, single)
	}
	if graph, single := h.read(t, "again", 250); graph != 3 || single != 0 {
		t.Errorf("again: %d and %d requests, want 3 and none", graph, single)
	}
	h.now = h.now.Add(time.Hour)
	h.updated[7] = h.now.Add(-time.Minute)
	h.label(7, "risk:high", true, "eve", false) // taken off, by hand
	for _, when := range []string{"a label was taken off", "and it moved just now"} {
		if graph, single := h.read(t, when, 250); graph != 3 || single != 1 {
			t.Errorf("%s: %d and %d requests, want 3 and 1", when, graph, single)
		}
	}
	h.label(7, "risk:high", false, "eve", false) // in the same second
	h.read(t, "again in that second", 250)
	h.now = h.now.Add(time.Hour)
	h.read(t, "it stands still", 250)
	if _, single := h.read(t, "and is kept", 250); single != 0 {
		t.Errorf("%d requests, want none", single)
	}
	delete(h.updated, 9)
	if _, single := h.read(t, "an issue is gone", 250); single != 1 {
		t.Errorf("%d requests, want 1", single)
	}
	h.people["ada"] = 99
	if _, single := h.read(t, "the name is somebody else's now", 250); single < 240 {
		t.Errorf("%d requests: a kept name was believed", single)
	}
	delete(h.people, "ada")
	if _, single := h.read(t, "somebody has another name", 250); single < 240 {
		t.Errorf("%d requests: a kept name was believed", single)
	}
}

func TestKeptLabelHistoriesAreNotUsedInDoubt(t *testing.T) {
	h := newLabelHub(t, 20)
	h.read(t, "first", 20)
	if graph, single := h.read(t, "two issues", 2); graph != 0 || single != 2 {
		t.Errorf("two issues: %d and %d requests", graph, single)
	}
	for _, answer := range []string{`{}`, `{"data":{"repository":null},"errors":[{"message":"no","path":["repository"]}]}`, `{"data":null,"errors":[{"message":"broken"}]}`, `{"data":{"repository":{}}}`} {
		h.answer = answer
		if _, single := h.read(t, answer, 20); single != 20 {
			t.Errorf("%s: %d single reads, want 20", answer, single)
		}
	}
	h.answer = ""
	h.home = "o/renamed"
	if _, single := h.read(t, "another name", 20); single != 20 {
		t.Errorf("another name: %d single reads, want 20", single)
	}
	h.now = h.now.Add(keptWalkAgain)
	if _, single := h.read(t, "after a while", 20); single != 20 {
		t.Errorf("after a while: %d single reads, want 20", single)
	}
}

// Whatever a history names may be called something else, or be something else, while no issue moves.
func TestKeptLabelHistoriesFollowTheNames(t *testing.T) {
	for name, c := range map[string]struct {
		change func(h *labelHub)
		reads  int // of the 20 histories, 10 of which name the label and 10 the app
	}{
		"a label has a new name":                 {func(h *labelHub) { h.labels["L2"] = "decision-needed" }, 10},
		"another label took the name":            {func(h *labelHub) { h.labels["L2"], h.labels["L9"] = "asks-a-person", "needs-decision" }, 10},
		"a label is gone":                        {func(h *labelHub) { delete(h.labels, "L2") }, 10},
		"an app has a new name":                  {func(h *labelHub) { delete(h.people, "some-app[bot]"); h.people["other-app[bot]"] = 7 }, 10},
		"another repository took the name":       {func(h *labelHub) { h.id = "R2" }, 20},
		"the forge does not say which one it is": {func(h *labelHub) { h.id = "" }, 20},
	} {
		t.Run(name, func(t *testing.T) {
			h := newLabelHub(t, 20)
			h.people["some-app[bot]"] = 7
			for n := 1; n <= 10; n++ {
				h.label(n, "needs-decision", true, "ada", false)
				h.label(n+10, "needs-human", true, "some-app[bot]", true)
			}
			h.read(t, "first", 20)
			if _, single := h.read(t, "again", 20); single != 0 {
				t.Fatalf("again: %d single reads, want none", single)
			}
			c.change(h)
			if _, single := h.read(t, "changed", 20); single != c.reads {
				t.Errorf("%d single reads, want %d", single, c.reads)
			}
		})
	}
}

// A label event that the update time does not show is not hidden: the forge says when the last one was.
func TestKeptLabelHistoryEndsWithTheLastEvent(t *testing.T) {
	h := newLabelHub(t, 20)
	h.read(t, "first", 20)
	h.label(3, "needs-decision", false, "eve", false)
	h.events[3][1]["created_at"] = h.updated[3].Add(time.Second)
	if _, single := h.read(t, "a label nobody was told of", 20); single != 1 {
		t.Errorf("%d single reads, want 1", single)
	}
	// And where two events share the last second, only the update time shows the second one.
	h.label(4, "needs-decision", false, "eve", false)
	h.updated[4] = h.updated[4].Add(time.Second)
	if _, single := h.read(t, "another one in that second", 20); single < 1 {
		t.Error("the update time is not looked at")
	}
}

// A kept history of a file that names no repository or no labels proves nothing.
func TestKeptLabelHistoriesWithoutIdsAreReadAgain(t *testing.T) {
	for _, drop := range []string{"repoId", "labels"} {
		h := newLabelHub(t, 20)
		h.read(t, "first", 20)
		dropFromKept(t, drop)
		if _, single := h.read(t, "without "+drop, 20); single != 20 {
			t.Errorf("without %s: %d single reads, want 20", drop, single)
		}
	}
}

// More labels than one page holds are asked for with the next issues, or on their own where that pays.
func TestKeptLabelHistoriesOfManyLabels(t *testing.T) {
	h := newLabelHub(t, 20)
	h.labels["K1"], h.labels["K2"], h.size = "a", "b", 2
	h.read(t, "first", 20)
	if graph, single := h.read(t, "again", 20); graph != 3 || single != 0 {
		t.Errorf("%d and %d requests, want 3 and none", graph, single)
	}
	if graph, _ := h.read(t, "a few", 3); graph != 1 {
		t.Errorf("%d requests for the labels of three issues, want 1", graph)
	}
}

// Two callers never share histories, and a refusal takes them away.
func TestKeptLabelHistoriesAreOfOneCaller(t *testing.T) {
	h := newLabelHub(t, 20)
	h.read(t, "first", 20)
	h.token = "another"
	if _, single := h.read(t, "another caller", 20); single != 20 {
		t.Errorf("%d single reads, want 20", single)
	}
	if left := keptFiles(t); len(left) != 2 {
		t.Errorf("%q are kept, want one of each", left)
	}
	h.answer = `{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","message":"no such repository","path":["repository"]}]}`
	h.read(t, "it is not shown", 20)
	if left := keptFiles(t); len(left) != 1 {
		t.Errorf("%q are kept, want that of the other caller", left)
	}
}

// Where the first question meets a limit that is about every request, no issue is asked for by itself.
func TestKeptLabelHistoriesSayThatTheLimitIsSpent(t *testing.T) {
	h := newLabelHub(t, 20)
	const used, wait = `{"type":"RATE_LIMITED","message":"API rate limit exceeded for installation ID 1"}`, `{"message":"You have exceeded a secondary rate limit"}`
	for text, spent := range map[string]bool{
		wait: true, used: false, used + "," + wait: true, wait + "," + used: true,
		`{"type":"RATE_LIMITED","message":"no more for now"}`:       true,
		`{"type":"SERVICE_ERROR","message":"something went wrong"}`: false,
	} {
		h.answer = `{"data":null,"errors":[` + text + `]}`
		k := KeptLabelHistories(h.forge(), keptRepoOR, []int{1, 2, 3})
		if (k.Limit() != nil) != spent {
			t.Errorf("%s: %v", text, k.Limit())
		}
	}
}
