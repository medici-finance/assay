package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type obj = map[string]any

// trustHub is a GitHub that serves issues' authors and threads, one at a time and in shared queries.
type trustHub struct {
	*httptest.Server
	mu       sync.Mutex
	issues   map[int]obj
	status   map[int]int                      // what the read of one issue answers in place of 200
	after    func(repository obj)             // changes a shared answer
	graph    func(w http.ResponseWriter) bool // answers in place of GraphQL
	requests int
}

func hubIssue(n int, author any, more obj) obj {
	x := obj{"number": n, "title": fmt.Sprintf("issue %d", n), "state": "OPEN", "body": "text", "url": fmt.Sprintf("https://example.test/i/%d", n),
		"createdAt": "2026-08-24T07:00:00Z", "updatedAt": "2026-08-24T07:00:00Z", "lastEditedAt": nil, "author": author,
		"repository": obj{"nameWithOwner": "example-org/tracker"}, "labels": hubList(), "closes": hubList(), "comments": hubList()}
	for k, v := range more {
		x[k] = v
	}
	return x
}

func hubList(nodes ...any) obj {
	if nodes == nil {
		nodes = []any{}
	}
	return obj{"pageInfo": obj{"hasNextPage": false, "endCursor": ""}, "nodes": nodes}
}

func hubUser(login string, id int) obj {
	return obj{"__typename": "User", "login": login, "databaseId": id}
}

func hubSaid(by any, at string) obj { return obj{"createdAt": at, "lastEditedAt": nil, "author": by} }

func newTrustHub(t *testing.T) *trustHub {
	h := &trustHub{issues: map[int]obj{}, status: map[int]int{}}
	h.Server = httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(h.Close)
	return h
}

func (h *trustHub) serve(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.requests++
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path != "/graphql" {
		n, _ := strconv.Atoi(r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:])
		is, ok := h.issues[n]
		if status := h.status[n]; status != 0 || !ok {
			w.WriteHeader(cmp.Or(status, http.StatusNotFound))
			_, _ = fmt.Fprint(w, `{"message":"it is not here"}`)
			return
		}
		user := obj{"login": "ghost", "id": 10137, "type": "User"}
		if by, _ := is["author"].(obj); by != nil {
			user = obj{"login": by["login"], "id": by["databaseId"], "type": by["__typename"]}
			if by["__typename"] == "Bot" {
				user["login"] = by["login"].(string) + "[bot]"
			}
		}
		_ = json.NewEncoder(w).Encode(obj{"number": n, "state": "open", "title": is["title"], "user": user})
		return
	}
	if h.graph != nil && h.graph(w) {
		return
	}
	var in struct {
		Variables map[string]any `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	repo, errs := obj{"nameWithOwner": "example-org/tracker"}, []any{}
	if n, one := in.Variables["number"].(float64); one {
		repo["issue"] = h.issues[int(n)]
	}
	for k, use := range in.Variables {
		slot, is := strings.CutPrefix(k, "use")
		if !is || use != true {
			continue
		}
		n := int(in.Variables["n"+slot].(float64))
		if h.issues[n] == nil || h.status[n] != 0 {
			repo["a"+slot] = nil
			errs = append(errs, obj{"type": "NOT_FOUND", "message": "no such issue", "path": []any{"repository", "a" + slot}})
			continue
		}
		repo["a"+slot] = h.issues[n]
	}
	if h.after != nil && in.Variables["number"] == nil {
		raw, _ := json.Marshal(repo)
		repo = obj{}
		_ = json.Unmarshal(raw, &repo)
		h.after(repo)
	}
	out := obj{"data": obj{"repository": repo}}
	if len(errs) > 0 {
		out["errors"] = errs
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (h *trustHub) resolve(string) (deskkit.Forge, deskkit.ForgeRepo, error) {
	return deskkit.OutboundChecked(&deskkit.GitHubForge{Token: "fixture-token", BaseURL: h.URL}, "worker"),
		deskkit.ForgeRepo{Owner: "example-org", Name: "tracker"}, nil
}

func (h *trustHub) sent() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := h.requests
	h.requests = 0
	return n
}

// gate judges the issues in both ways: one by one, as every pass did, and as a pass does now.
func (h *trustHub) gate(numbers ...int) (single, shared []Admission, before, after int) {
	var items []Inbound
	for _, n := range numbers {
		items = append(items, inbound("example-org/tracker", n))
	}
	h.sent()
	single = ApplyTrustGate(items, forgeTrustProbe(h.resolve))
	before = h.sent()
	shared = ApplyTrustGate(items, forgeTrustProbeFor(h.resolve, items))
	return single, shared, before, h.sent()
}

// odd fills the hub with every kind of answer that the gate tells apart, and says what each must be.
func (h *trustHub) odd() map[int]AdmissionState {
	const bless, later = "2026-08-24T08:00:00Z", "2026-08-24T09:00:00Z"
	outsider, authority := hubUser("outsider", 9), hubUser("ada", 2001)
	long := []any{}
	for range 100 {
		long = append(long, hubSaid(authority, bless))
	}
	overflow := hubList(long...)
	overflow["pageInfo"] = obj{"hasNextPage": true, "endCursor": "c"}
	h.issues[1] = hubIssue(1, authority, nil)
	h.issues[2] = hubIssue(2, outsider, nil)
	h.issues[3] = hubIssue(3, outsider, obj{"comments": hubList(hubSaid(authority, bless))})
	h.issues[4] = hubIssue(4, outsider, obj{"comments": hubList(hubSaid(authority, bless)), "lastEditedAt": later})
	h.issues[5] = hubIssue(5, outsider, obj{"comments": hubList(hubSaid(authority, bless), hubSaid(outsider, later))})
	h.issues[6] = hubIssue(6, outsider, obj{"comments": overflow})
	h.issues[7] = hubIssue(7, nil, nil)
	h.issues[8] = hubIssue(8, obj{"__typename": "Bot", "login": "assay-worker-app", "databaseId": 300000006}, nil)
	h.issues[9] = hubIssue(9, obj{"__typename": "Bot", "login": "stray-app", "databaseId": 77}, nil)
	h.status[10], h.status[11], h.status[12] = http.StatusNotFound, http.StatusGone, http.StatusForbidden
	return map[int]AdmissionState{1: AdmissionAdmitted, 2: AdmissionQuarantined, 3: AdmissionAdmitted, 4: AdmissionQuarantined, 5: AdmissionQuarantined,
		6: AdmissionQuarantined, 7: AdmissionQuarantined, 8: AdmissionAdmitted, 9: AdmissionQuarantined,
		10: AdmissionCouldNotCheck, 11: AdmissionCouldNotCheck, 12: AdmissionCouldNotCheck}
}

func TestSharedTrustReadsJudgeLikeSingleOnes(t *testing.T) {
	h := newTrustHub(t)
	want := h.odd()
	single, shared, _, _ := h.gate(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
	if !reflect.DeepEqual(single, shared) {
		t.Errorf("one by one %+v\nshared     %+v", single, shared)
	}
	for _, a := range shared {
		if a.State != want[a.Item.Number] {
			t.Errorf("#%d is %s, want %s: %s", a.Item.Number, a.State, want[a.Item.Number], a.Why)
		}
		if gone := a.Item.Number == 10 || a.Item.Number == 11; a.gone != gone {
			t.Errorf("#%d: gone is %v", a.Item.Number, a.gone)
		}
	}
}

// A pass over a long queue costs a few requests, not one or two for every item.
func TestTrustGateRequestCeiling(t *testing.T) {
	h := newTrustHub(t)
	var numbers []int
	for n := 1; n <= 150; n++ {
		h.issues[n] = hubIssue(n, hubUser([]string{"ada", "outsider"}[n%2], 9), nil)
		numbers = append(numbers, n)
	}
	single, shared, before, after := h.gate(numbers...)
	if !reflect.DeepEqual(single, shared) {
		t.Error("the verdicts differ")
	}
	t.Logf("150 items: %d requests one by one, %d shared", before, after)
	if before != 225 || after > 3 {
		t.Errorf("%d requests before and %d after, want 225 and at most 3", before, after)
	}
}

// What is wrong with one item in a shared answer stays with that item.
func TestABadItemSpoilsNoOther(t *testing.T) {
	in := func(repo obj, n int) obj {
		for k, v := range repo {
			if is, ok := v.(obj); ok && strings.HasPrefix(k, "a") && is["number"] == float64(n) {
				return is
			}
		}
		return obj{}
	}
	for name, after := range map[string]func(obj){
		"the author is left out":      func(r obj) { delete(in(r, 3), "author") },
		"the answer is another issue": func(r obj) { in(r, 3)["number"] = 99 },
		"the thread is left out":      func(r obj) { delete(in(r, 3), "comments") },
		"the thread has no end":       func(r obj) { in(r, 3)["comments"].(obj)["pageInfo"] = nil },
		"an edit time does not parse": func(r obj) { in(r, 3)["lastEditedAt"] = "yesterday" },
		"another repository's issue":  func(r obj) { in(r, 3)["repository"] = obj{"nameWithOwner": "other/place"} },
		"the whole answer is missing": func(r obj) { clear(r) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newTrustHub(t)
			h.odd()
			h.after = after
			single, shared, _, _ := h.gate(1, 2, 3, 4)
			if !reflect.DeepEqual(single, shared) {
				t.Errorf("one by one %+v\nshared     %+v", single, shared)
			}
		})
	}
}

// A used-up limit is not asked again for each item. Where only the points for GraphQL are used up, the
// authors are still read, by REST, so the verdicts are those of the one-by-one reads. A secondary limit
// is about every request, and stops the pass at once.
func TestTrustGateStopsAtTheLimit(t *testing.T) {
	const quota, secondary = "API rate limit exceeded for installation ID 1", "You have exceeded a secondary rate limit"
	numbers := []int{1, 2, 3, 4, 5, 6, 7, 8, 9}
	for name, c := range map[string]struct {
		graph func(w http.ResponseWriter)
		rest  int // what the read of #1 answers, where not 200
		most  int
		like  bool // the verdicts are those of the one-by-one reads
	}{
		"the points, by status": {func(w http.ResponseWriter) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, `{"message":%q}`, quota)
		}, 0, 1 + 9, true},
		"the points, in an answer": {func(w http.ResponseWriter) {
			_, _ = fmt.Fprintf(w, `{"data":null,"errors":[{"type":"RATE_LIMITED","message":%q}]}`, quota)
		}, 0, 1 + 9, true},
		"the points, and then REST too": {func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, `{"message":%q}`, quota)
		}, http.StatusTooManyRequests, 1 + 1, false},
		"a secondary limit, 403": {func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, `{"message":%q}`, secondary)
		}, 0, 1, false},
		"a secondary limit, 429": {func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = fmt.Fprint(w, `{"message":"slow down"}`)
		}, 0, 1, false},
		"a secondary limit, in an answer": {func(w http.ResponseWriter) {
			_, _ = fmt.Fprintf(w, `{"data":null,"errors":[{"type":"RATE_LIMITED","message":%q}]}`, secondary)
		}, 0, 1, false},
		"the points and a secondary limit, in an answer": {func(w http.ResponseWriter) {
			_, _ = fmt.Fprintf(w, `{"data":null,"errors":[{"type":"RATE_LIMITED","message":%q},{"message":%q}]}`, quota, secondary)
		}, 0, 1, false},
		"a secondary limit and the points, in an answer": {func(w http.ResponseWriter) {
			_, _ = fmt.Fprintf(w, `{"data":null,"errors":[{"message":%q},{"type":"RATE_LIMITED","message":%q}]}`, secondary, quota)
		}, 0, 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			h := newTrustHub(t)
			h.odd()
			h.graph = func(w http.ResponseWriter) bool { c.graph(w); return true }
			if c.rest != 0 {
				h.status[1] = c.rest
			}
			single, shared, _, after := h.gate(numbers...)
			for i, a := range shared {
				want := AdmissionCouldNotCheck
				if c.like {
					want = single[i].State
				}
				if a.State != want || a.gone || want == AdmissionCouldNotCheck && a.Why == "" {
					t.Errorf("#%d is %s, want %s: %s", a.Item.Number, a.State, want, a.Why)
				}
			}
			if c.like && (!shared[0].Admitted() || !shared[7].Admitted() || shared[1].State != AdmissionCouldNotCheck) {
				t.Errorf("%+v", shared)
			}
			if after != c.most {
				t.Errorf("%d requests, want %d", after, c.most)
			}
		})
	}
}

// A forge that refuses the shared query is read item by item.
func TestTrustGateWithoutSharedQueries(t *testing.T) {
	h := newTrustHub(t)
	h.issues[1], h.issues[2] = hubIssue(1, hubUser("ada", 2001), nil), hubIssue(2, hubUser("shared-agent", 2002), nil)
	h.graph = func(w http.ResponseWriter) bool { w.WriteHeader(http.StatusBadRequest); return true }
	single, shared, _, _ := h.gate(1, 2)
	if !reflect.DeepEqual(single, shared) || !shared[0].Admitted() || !shared[1].Admitted() {
		t.Errorf("one by one %+v\nshared     %+v", single, shared)
	}
}

// Every pass reads the forge as it is then: an edit after the blessing takes it away at the next pass.
func TestTrustGateKeepsNothingFromAPass(t *testing.T) {
	h := newTrustHub(t)
	h.odd()
	if _, shared, _, _ := h.gate(2, 3); !shared[1].Admitted() {
		t.Fatalf("a blessed issue is %+v", shared[1])
	}
	h.issues[3]["lastEditedAt"] = "2026-08-24T10:00:00Z"
	if _, shared, _, _ := h.gate(2, 3); shared[1].State != AdmissionQuarantined {
		t.Errorf("edited after its blessing, and still %+v", shared[1])
	}
}

// The pass itself reads through it, once for the whole queue.
func TestAPassSharesItsTrustReads(t *testing.T) {
	h := newTrustHub(t)
	var poll strings.Builder
	for n := 21; n <= 40; n++ {
		h.issues[n] = hubIssue(n, hubUser("ada", 2001), nil)
		_, _ = fmt.Fprintf(&poll, "INBOUND: example-org/tracker#%d 2026-08-24T09:00:00Z\n", n)
	}
	loop := passLoop(t, poll.String())
	loop.Probe = nil
	loop.ProbeFor = func(items []Inbound) TrustProbe { return forgeTrustProbeFor(h.resolve, items) }
	if _, err := loop.SelectQueue(); err != nil {
		t.Fatal(err)
	}
	if admitted, _, _ := AdmissionCounts(loop.Admissions()); admitted != 20 || h.sent() != 1 {
		t.Errorf("%d of 20 admitted", admitted)
	}
}

// So does `scanloop run`, as the desk starts it.
func TestRunSharesItsTrustReads(t *testing.T) {
	var single, shared int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		raw, _ := io.ReadAll(r.Body)
		if r.Method == http.MethodGet {
			single++
			_, _ = fmt.Fprint(w, `{"number":161,"title":"x","state":"open","user":{"login":"ada","id":2001,"type":"User"}}`)
			return
		}
		var in struct{ Variables map[string]any }
		_ = json.Unmarshal(raw, &in)
		repo := obj{"nameWithOwner": "medici-finance/assay", "pullRequests": hubList()}
		for k, use := range in.Variables {
			if slot, is := strings.CutPrefix(k, "use"); is && use == true {
				repo["a"+slot] = hubIssue(int(in.Variables["n"+slot].(float64)), hubUser("ada", 2001), obj{"repository": obj{"nameWithOwner": "medici-finance/assay"}})
			}
		}
		if len(repo) > 2 {
			shared++
		}
		_ = json.NewEncoder(w).Encode(obj{"data": obj{"repository": repo}})
	}))
	t.Cleanup(srv.Close)
	scanTargetForgeRoster(t)
	old := forgeAPIBase
	forgeAPIBase = srv.URL
	t.Cleanup(func() { forgeAPIBase = old })
	stubIdentity(t,
		func(string) (string, string, error) { return "issue-loop", "intake-desk", nil },
		func(string, string) (string, string, error) { return "x-test-token", "/cache/x-test-token", nil })
	withDryRunTempBase(t)
	script := inboundPoller(t)
	if err := os.WriteFile(script, []byte("#!/usr/bin/env bash\nfor n in 161 162 163 164 165; do echo \"INBOUND: medici-finance/assay#$n 2026-08-24T11:58:00Z\"; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := cmdRun([]string{"--root", t.TempDir(), "--scan-target", "medici-finance/assay", "--worktree-base", t.TempDir(), "--state-dir", armedStateDir(t),
		"--monitor", script, "--now", "2026-08-24T12:00:00Z", "--dry-run"}, &out); err != nil {
		t.Fatalf("%v\n%s", err, &out)
	}
	if shared != 1 || single != 0 {
		t.Errorf("five inbound issues: %d shared reads and %d single ones, want 1 and none", shared, single)
	}
}
