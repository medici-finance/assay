package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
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
		now: time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC), home: "o/r"}
	for n := 1; n <= issues; n++ {
		h.updated[n] = h.now.Add(-24 * time.Hour)
		h.label(n, "risk:high", false, "ada", n%2 == 0)
	}
	h.srv = httptest.NewServer(h)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *labelHub) label(n int, name string, off bool, by string, app bool) {
	e := keptObj{"event": map[bool]string{false: "labeled", true: "unlabeled"}[off], "created_at": h.updated[n], "label": keptObj{"name": name}, "by": by, "performed_via_github_app": nil}
	if app {
		e["performed_via_github_app"] = keptObj{"slug": "some-app"}
	}
	h.events[n] = append(h.events[n], e)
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
			out = append(out, keptObj{"event": e["event"], "created_at": e["created_at"], "label": e["label"], "performed_via_github_app": e["performed_via_github_app"], "actor": keptObj{"login": by, "id": id}})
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
	repo, data, errs := keptObj{"nameWithOwner": h.home}, keptObj{}, []any{}
	for k, use := range in.Variables {
		if slot, is := strings.CutPrefix(k, "use"); is && use == true {
			n := int(in.Variables["n"+slot].(float64))
			repo["a"+slot] = nil
			if at := h.updated[n]; !at.IsZero() {
				repo["a"+slot] = keptObj{"number": n, "updatedAt": at}
			} else {
				errs = append(errs, keptObj{"message": "no such issue", "path": []any{"repository", "a" + slot}})
			}
		} else if slot, is := strings.CutPrefix(k, "has"); is && use == true {
			data["u"+slot] = nil
			if id, there := h.people[in.Variables["l"+slot].(string)]; there {
				data["u"+slot] = keptObj{"databaseId": id}
			} else {
				errs = append(errs, keptObj{"message": "no such user", "path": []any{"u" + slot}})
			}
		}
	}
	data["repository"] = repo
	_ = json.NewEncoder(w).Encode(keptObj{"data": data, "errors": errs})
}

// read is one run over issues 1 to n, and must give what the single reads give.
func (h *labelHub) read(t *testing.T, when string, n int) (graph, single int) {
	t.Helper()
	h.graph, h.single = 0, 0
	f := OutboundChecked(&GitHubForge{Token: "stub", BaseURL: h.srv.URL, Client: h.srv.Client(), now: func() time.Time { return h.now }}, "worker")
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
