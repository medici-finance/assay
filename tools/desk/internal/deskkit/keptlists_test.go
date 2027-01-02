package deskkit

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type keptObj = map[string]any

// keptItem is an issue or a change of keptHub. Labels, authors and forks are held by id, so that a
// rename shows everywhere at once and moves no update time, as on the forge.
type keptItem struct {
	number           int
	title, state     string
	labels           []string
	author           string
	fork             string
	created, updated time.Time
	served           *keptItem // what the forge still serves in its place
}

// keptHub is a GitHub with one repository. It serves the documents of the kept lists and those of the
// plain reads from the same items.
type keptHub struct {
	t        *testing.T
	srv      *httptest.Server
	name     string
	id       string // of the repository; its name can be another's later
	every    int    // seconds between two items that are added
	issues   []*keptItem
	changes  []*keptItem
	labels   map[string]string
	users    map[string]string
	forks    map[string]string
	now      time.Time
	mu       sync.Mutex
	requests int
	kept     int           // of them, for a kept list
	last     int           // the newest number
	hidden   int           // open issues that are counted and not listed
	patience time.Duration // how long a client waits; zero: as long as it takes
	stall    func() bool   // whether to let the next request wait for longer than that
	event    func(kept int)
	answer   func(w http.ResponseWriter, kept int) bool // in place of the answer to a kept list's request
}

func newKeptHub(t *testing.T) *keptHub {
	t.Helper()
	old := dirOverride
	dirOverride = t.TempDir()
	t.Cleanup(func() { dirOverride = old })
	h := &keptHub{t: t, name: "o/r", id: "R1", every: 30, now: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		labels: map[string]string{"L1": "bug", "L2": "decision-needed", "L3": "idea"},
		users:  map[string]string{"U1": "ada", "U2": "outsider", "B3": "some-app"},
		forks:  map[string]string{"": "o/r", "F1": "someone/r"}}
	h.srv = httptest.NewServer(h)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *keptHub) tick(seconds int) time.Time {
	h.now = h.now.Add(time.Duration(seconds) * time.Second)
	return h.now
}

func (h *keptHub) add(list *[]*keptItem, author string, labels ...string) *keptItem {
	at := h.tick(h.every)
	h.last++
	x := &keptItem{number: h.last, title: "a title", state: "OPEN", labels: labels, author: author, created: at, updated: at}
	*list = append(*list, x)
	return x
}

func (h *keptHub) fill(issues, changes int) {
	for i := range issues {
		h.add(&h.issues, []string{"U1", "U2", "B3"}[i%3], []string{"L1", "L2", "L3"}[i%3])
	}
	for i := range changes {
		x := h.add(&h.changes, []string{"U1", "B3"}[i%2])
		x.state = []string{"OPEN", "MERGED", "MERGED", "CLOSED"}[i%4]
		if i%7 == 0 {
			x.fork = "F1"
		}
	}
}

func (h *keptHub) actor(id string) any {
	name, ok := h.users[id]
	if !ok {
		return nil
	}
	kind := "User"
	if strings.HasPrefix(id, "B") {
		kind = "Bot"
	}
	n, _ := strconv.Atoi(id[1:])
	return keptObj{"__typename": kind, "id": id, "login": name, "databaseId": n}
}

func (h *keptHub) node(x *keptItem, change bool) keptObj {
	if x.served != nil {
		x = x.served
	}
	out := keptObj{"number": x.number, "title": x.title, "state": x.state, "createdAt": x.created, "updatedAt": x.updated, "author": h.actor(x.author),
		"url": fmt.Sprintf("https://example.test/%s/%d", h.name, x.number)}
	if x.state != "OPEN" {
		out["closedAt"] = x.updated
	}
	if change {
		out["id"], out["headRefOid"], out["headRefName"], out["baseRefName"], out["body"] = fmt.Sprintf("P%d", x.number), "head", "topic", "main", "text of "+x.title
		out["isCrossRepository"], out["headRepository"] = x.fork != "", nil
		if name, ok := h.forks[x.fork]; ok {
			if x.fork == "" {
				name = h.name
			}
			out["headRepository"] = keptObj{"nameWithOwner": name}
		}
		if x.state == "MERGED" {
			out["mergedAt"], out["mergeCommit"] = x.updated, keptObj{"oid": "merge"}
		}
		return out
	}
	labels := []any{}
	for _, l := range x.labels {
		if name, ok := h.labels[l]; ok {
			labels = append(labels, keptObj{"id": l, "name": name})
		}
	}
	out["labels"] = keptObj{"pageInfo": keptObj{"hasNextPage": false}, "nodes": labels}
	return out
}

func (h *keptHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock() // a client that gave up does not wait for this
	h.requests++
	stall := h.stall != nil && h.stall()
	h.mu.Unlock()
	if stall {
		_, _ = io.Copy(io.Discard, r.Body) // only then does the server see that the client is gone
		<-r.Context().Done()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if n, one := strings.CutPrefix(r.URL.Path, "/repos/o/r/issues/"); one {
		for _, x := range h.issues {
			if strconv.Itoa(x.number) == n {
				_ = json.NewEncoder(w).Encode(h.rest(x))
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.URL.Path == "/repos/o/r/issues" {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		var open []any
		for _, x := range slices.Backward(h.issues) {
			if x.state == "OPEN" {
				open = append(open, h.rest(x))
			}
		}
		size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		from, to := min(size*(page-1), len(open)), min(size*page, len(open))
		_ = json.NewEncoder(w).Encode(append([]any{}, open[from:to]...))
		return
	}
	var raw struct {
		Query     string
		Variables json.RawMessage
	}
	var in struct {
		Query     string
		Variables struct {
			First  int
			After  string
			Since  *time.Time
			States []string
			Labels []string
			Keep   []string
			Tag    []string
			By     struct{ Field, Direction string }
		}
	}
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		h.t.Error(err)
	}
	in.Query = raw.Query
	if err := json.Unmarshal(raw.Variables, &in.Variables); err != nil {
		h.t.Error(err)
	}
	var slots map[string]any
	_ = json.Unmarshal(raw.Variables, &slots)
	v := in.Variables
	query := strings.Replace(in.Query, " _assayPerf:rateLimit{cost}", "", 1)
	list, change := h.issues, false
	switch query {
	case ghKeptIssuesQuery, ghKeptChangesQuery:
		h.kept++
		if h.event != nil {
			h.event(h.kept)
		}
		if h.answer != nil && h.answer(w, h.kept) {
			return
		}
		list = h.issues // the event may have added one
		if query == ghKeptChangesQuery {
			list, change = h.changes, true
		}
	case ghListIssuesQuery:
		v.By.Field, v.By.Direction = "CREATED_AT", "DESC"
	case ghListChangesQuery:
		list, change = h.changes, true
		v.By.Field, v.By.Direction = "UPDATED_AT", "DESC"
	default:
		h.t.Errorf("unknown document %s", query)
	}
	key := func(x *keptItem) string {
		if x.served != nil {
			x = x.served
		}
		at := x.created
		if v.By.Field == "UPDATED_AT" {
			at = x.updated
		}
		return fmt.Sprintf("%012d%06d", at.Unix(), x.number)
	}
	sorted := slices.Clone(list)
	slices.SortFunc(sorted, func(a, b *keptItem) int {
		if v.By.Direction == "DESC" {
			a, b = b, a
		}
		return strings.Compare(key(a), key(b))
	})
	tagged := func(x *keptItem, any []string) bool {
		return any == nil || slices.ContainsFunc(x.labels, func(l string) bool {
			name, ok := h.labels[l]
			return ok && slices.ContainsFunc(any, func(want string) bool { return strings.EqualFold(name, want) })
		})
	}
	total := h.hidden
	counts, nodes, end, more, newest := map[string]int{"OPEN": h.hidden}, []any{}, "", false, time.Time{}
	for _, x := range sorted {
		is := x
		if x.served != nil {
			is = x.served
		}
		counts[is.state]++
		if slices.Contains(v.Keep, is.state) && tagged(is, v.Tag) {
			total++
		}
		if is.updated.After(newest) {
			newest = is.updated
		}
		switch {
		case !tagged(is, v.Labels), len(v.States) > 0 && !slices.Contains(v.States, is.state), v.Since != nil && is.updated.Before(*v.Since),
			v.After != "" && v.By.Direction == "DESC" && key(x) >= v.After, v.After != "" && v.By.Direction != "DESC" && key(x) <= v.After:
		case len(nodes) == v.First:
			more = true
		default:
			end, nodes = key(x), append(nodes, h.node(x, change))
		}
	}
	page := keptObj{"pageInfo": keptObj{"hasNextPage": more, "endCursor": end}, "nodes": nodes}
	repo := keptObj{"id": h.id, "nameWithOwner": h.name, "items": page, "pullRequests": page, "issues": page, "kept": keptObj{"totalCount": total}, "newest": keptObj{"nodes": []any{}}}
	if !newest.IsZero() {
		repo["newest"] = keptObj{"nodes": []any{keptObj{"updatedAt": newest}}}
	}
	for _, s := range []string{"OPEN", "MERGED", "CLOSED"} {
		repo[strings.ToLower(s)] = keptObj{"totalCount": counts[s]}
	}
	out, errs := keptObj{"repository": repo}, []any{}
	for slot, use := range slots {
		at, is := strings.CutPrefix(slot, "has")
		if !is || use != true {
			continue
		}
		ids, _ := slots["ids"+at].([]any)
		if len(ids) == 0 || len(ids) > 100 {
			h.t.Errorf("%d ids in one field", len(ids)) // the forge takes a hundred
		}
		names, wrong := h.named(ids, "names"+at)
		out["names"+at], errs = names, append(errs, wrong...)
	}
	answer := keptObj{"data": out}
	if len(errs) > 0 {
		answer["errors"] = errs
	}
	_ = json.NewEncoder(w).Encode(answer)
}

// named is what the ids of one field are called now.
func (h *keptHub) named(ids []any, field string) (names, errs []any) {
	for i, x := range ids {
		id := x.(string)
		if name, ok := h.labels[id]; ok {
			names = append(names, keptObj{"__typename": "Label", "id": id, "name": name})
		} else if who := h.actor(id); who != nil {
			names = append(names, who)
		} else if j := slices.IndexFunc(h.changes, func(x *keptItem) bool { return "P"+strconv.Itoa(x.number) == id }); j >= 0 {
			x := h.node(h.changes[j], true)
			names = append(names, keptObj{"__typename": "PullRequest", "id": id, "isCrossRepository": x["isCrossRepository"], "headRepository": x["headRepository"]})
		} else {
			names = append(names, nil)
			errs = append(errs, keptObj{"type": "NOT_FOUND", "message": "no node of that id", "path": []any{field, i}})
		}
	}
	return names, errs
}

func (h *keptHub) rest(x *keptItem) keptObj {
	user := keptObj{"login": "ghost", "id": 10137, "type": "User"}
	if by, _ := h.actor(x.author).(keptObj); by != nil {
		user = keptObj{"login": by["login"], "id": by["databaseId"], "type": by["__typename"]}
		if by["__typename"] == "Bot" {
			user["login"] = by["login"].(string) + "[bot]"
		}
	}
	n := h.node(x, false)
	return keptObj{"number": x.number, "title": x.title, "state": strings.ToLower(x.state), "user": user, "labels": n["labels"].(keptObj)["nodes"],
		"created_at": x.created, "updated_at": x.updated, "html_url": n["url"]}
}

// forge is one run's client: with nothing in memory of an earlier run.
func (h *keptHub) forge() *GitHubForge {
	h.mu.Lock()
	h.requests, h.kept = 0, 0
	h.mu.Unlock()
	now := h.now
	client := *h.srv.Client()
	client.Timeout = h.patience
	return &GitHubForge{Token: "stub", BaseURL: h.srv.URL, Client: &client, now: func() time.Time { return now }}
}

var keptRepoOR = ForgeRepo{Owner: "o", Name: "r"}

// keptReads are the lists that are kept, and what each must equal.
var keptReads = map[string]struct{ kept, plain func(f Forge) (any, error) }{
	"open issues": {func(f Forge) (any, error) { return KeptOpenIssues(f, keptRepoOR) }, func(f Forge) (any, error) { return f.ListOpenIssues(keptRepoOR) }},
	"open changes": {func(f Forge) (any, error) { return KeptChanges(f, keptRepoOR, ChangeStates{Open: true}) },
		func(f Forge) (any, error) { return f.ListChanges(keptRepoOR, ChangeStates{Open: true}) }},
	"questions": {func(f Forge) (any, error) {
		return KeptIssueList(f, keptRepoOR, IssueListQuery{State: IssueStateAll, Label: "Decision-Needed"})
	}, func(f Forge) (any, error) {
		return f.ListIssues(keptRepoOR, IssueListQuery{State: IssueStateAll, Label: "Decision-Needed"})
	}},
	"closed bugs": {func(f Forge) (any, error) {
		return KeptIssueList(f, keptRepoOR, IssueListQuery{State: IssueStateClosed, Label: "bug"})
	}, func(f Forge) (any, error) {
		return f.ListIssues(keptRepoOR, IssueListQuery{State: IssueStateClosed, Label: "bug"})
	}},
	"merged changes": {func(f Forge) (any, error) { return KeptChanges(f, keptRepoOR, ChangeStates{Merged: true}) },
		func(f Forge) (any, error) { return f.ListChanges(keptRepoOR, ChangeStates{Merged: true}) }},
	"all changes": {func(f Forge) (any, error) {
		return KeptChanges(f, keptRepoOR, ChangeStates{Open: true, Merged: true, Closed: true})
	}, func(f Forge) (any, error) {
		return f.ListChanges(keptRepoOR, ChangeStates{Open: true, Merged: true, Closed: true})
	}},
}

// compare makes a kept read and the plain one right after it. diff is how they differ, and requests what
// the kept one cost. A read that the forge did not answer in time, as on a busy machine, says nothing of
// the lists: such a pair is read again, and is never taken for the same.
func (h *keptHub) compare(list string) (requests, kept int, diff string) {
	for range 5 {
		got, err := keptReads[list].kept(OutboundChecked(h.forge(), "worker"))
		h.mu.Lock()
		requests, kept = h.requests, h.kept
		h.mu.Unlock()
		if timedOut(err) {
			continue
		}
		var want any
		var err2 error
		for range 5 { // what was given out is held to a later plain read: nothing moves in between
			if want, err2 = keptReads[list].plain(h.forge()); !timedOut(err2) {
				break
			}
		}
		if timedOut(err2) {
			continue
		}
		if fmt.Sprint(err) != fmt.Sprint(err2) || !reflect.DeepEqual(got, want) {
			a, _ := json.Marshal(got)
			b, _ := json.Marshal(want)
			return requests, kept, fmt.Sprintf("kept  %v %.1500s\n plain %v %.1500s", err, a, err2, b)
		}
		return requests, kept, ""
	}
	return requests, kept, "could not compare: the reads time out"
}

func timedOut(err error) bool {
	var late interface{ Timeout() bool }
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &late) && late.Timeout()
}

// same fails the test where the two reads differ, and says what the kept one cost.
func (h *keptHub) same(when, list string) (requests, kept int) {
	h.t.Helper()
	requests, kept, diff := h.compare(list)
	if diff != "" {
		h.t.Fatalf("%s: %s\n %s", when, list, diff)
	}
	return requests, kept
}

func (h *keptHub) sameAll(when string) {
	h.t.Helper()
	for list := range keptReads {
		h.same(when, list)
	}
}

// A repeat costs one request, however long the list, and so does one after a few updates.
func TestKeptListRequestCeiling(t *testing.T) {
	h := newKeptHub(t)
	h.every = 120
	h.fill(1650, 680)
	for list, plain := range map[string]int{"open issues": 17, "open changes": 7, "merged changes": 14, "all changes": 20, "questions": 6} {
		first, _ := h.same("first", list)
		again, _ := h.same("again", list)
		if h.requests < plain {
			t.Errorf("%s: the plain read took %d requests, want at least %d", list, h.requests, plain)
		}
		for i := range 10 {
			h.issues[i*50].title, h.issues[i*50].updated = "another", h.tick(20)
			h.changes[i*50].title, h.changes[i*50].updated = "another", h.tick(20)
		}
		after, _ := h.same("after ten updates", list)
		// One of each list leaves it.
		h.issues[4].state, h.issues[4].updated = map[string]string{"OPEN": "CLOSED", "CLOSED": "OPEN"}[h.issues[4].state], h.tick(20)
		h.issues[7].labels, h.issues[7].updated = nil, h.tick(20)
		open := h.changes[slices.IndexFunc(h.changes, func(x *keptItem) bool { return x.state == "OPEN" })]
		open.state, open.updated = "MERGED", h.tick(20)
		left, _ := h.same("after some left", list)
		t.Logf("%s: plain %d, first %d, again %d, after ten updates %d, after some left %d", list, plain, first, again, after, left)
		if first > plain+1 || again != 1 || after != 1 || left != 1 {
			t.Errorf("%s: first %d, again %d, after ten updates %d, after some left %d requests", list, first, again, after, left)
		}
	}
}

// Whatever happens to a repository between two reads, the kept list is the plain one.
func TestKeptListsFollowTheForge(t *testing.T) {
	for _, seed := range []int64{10, 1, 2, 3, 4, 5} {
		h := newKeptHub(t)
		h.fill(130, 60)
		rng := rand.New(rand.NewSource(seed))
		some := func(list []*keptItem) *keptItem { return list[rng.Intn(len(list))] }
		var last *keptItem
		for step := range 30 {
			var did []string
			for range rng.Intn(4) {
				x := some(append(slices.Clone(h.issues), h.changes...))
				if last != nil && rng.Intn(4) == 0 {
					x = last // again, and maybe in the same second
				}
				last = x
				change := slices.Contains(h.changes, x)
				at := func() { x.updated = h.tick(rng.Intn(3) * 40) }
				op := rng.Intn(13)
				did = append(did, fmt.Sprintf("%d on #%d", op, x.number))
				switch op {
				case 0, 1:
					x.title += "+"
					at()
				case 2, 3:
					switch {
					case x.state == "OPEN" && change && rng.Intn(2) == 0:
						x.state = "MERGED"
					case x.state == "OPEN":
						x.state = "CLOSED"
					case x.state == "CLOSED":
						x.state = "OPEN"
					}
					at()
				case 4:
					x.labels = []string{"L1", "L2", "L3"}[:rng.Intn(4)]
					at()
				case 5:
					h.add(&h.issues, "U2", "L2")
				case 6:
					h.add(&h.changes, "B3")
				case 7: // the rest moves no update time
					h.labels["L1"] += "x"
				case 8:
					delete(h.labels, "L3")
				case 9:
					h.users["U2"] += "x"
				case 10:
					h.forks["F1"] += "x"
					if rng.Intn(3) == 0 {
						delete(h.forks, "F1")
					}
				case 11:
					if !change {
						h.issues = slices.DeleteFunc(h.issues, func(y *keptItem) bool { return y == x })
						last = nil
					}
				case 12:
					if rng.Intn(4) == 0 {
						delete(h.users, "U1")
					}
				}
			}
			h.sameAll(fmt.Sprintf("seed %d, step %d (%s)", seed, step, strings.Join(did, ", ")))
		}
	}
}

// What happens while a list is read is in it, or the list is read again.
func TestKeptListsThatShiftWhileTheyAreRead(t *testing.T) {
	for _, first := range []bool{true, false} {
		for seed := range int64(8) {
			h := newKeptHub(t)
			h.fill(330, 120)
			if !first {
				h.sameAll("before")
				for range 160 { // more than one request brings
					x := h.issues[rand.Intn(len(h.issues))]
					x.title, x.updated = x.title+"+", h.tick(5)
				}
				for _, x := range h.changes[:60] {
					x.title, x.updated = x.title+"+", h.tick(5)
				}
			}
			rng := rand.New(rand.NewSource(seed))
			h.event = func(kept int) {
				if kept < 2 || kept > 5 {
					return
				}
				x, y := h.issues[rng.Intn(len(h.issues))], h.changes[rng.Intn(len(h.changes))]
				x.state, x.updated = map[string]string{"OPEN": "CLOSED", "CLOSED": "OPEN"}[x.state], h.tick(1)
				y.state, y.updated = "MERGED", h.tick(1)
				h.add(&h.issues, "U1")
				h.add(&h.changes, "U1")
			}
			h.sameAll(fmt.Sprintf("seed %d, first %v", seed, first))
		}
	}
}

// An update that the forge serves later than it stamped it is not lost, up to keptOverlap, and going
// back for it takes no second request.
func TestKeptListTakesALateUpdate(t *testing.T) {
	for list := range keptReads {
		h := newKeptHub(t)
		h.every = 60
		h.fill(120, 120)
		all := h.issues
		if strings.Contains(list, "changes") {
			all = h.changes
		}
		first, _ := h.same("first", list)
		late := all[1] // a decision-needed, or a merged change
		switch list {
		case "closed bugs":
			continue // there are none
		case "open changes":
			late = all[4]
		}
		old := *late
		late.title, late.updated, late.served = "changed", h.tick(5), &old
		all[9].title, all[9].updated = "changed too", h.tick(int(keptOverlap/time.Second)-10)
		if _, err := keptReads[list].kept(h.forge()); err != nil {
			t.Fatal(err)
		}
		late.served = nil
		if n, _ := h.same("served now", list); n != 1 {
			t.Errorf("%s: %d requests, want 1 (%d at first)", list, n, first)
		}
	}
}

// Where more moves within keptOverlap than a request brings, going back for all of it takes a few
// requests, and the list is still kept.
func TestKeptListOfABusyRepository(t *testing.T) {
	for list, most := range map[string]int{"open issues": 4, "questions": 4, "open changes": 7, "merged changes": 7, "all changes": 7} {
		h := newKeptHub(t)
		h.every = 60
		h.fill(700, 700)
		h.same("first", list)
		for _, x := range slices.Concat(h.issues[:200], h.changes[:110]) {
			x.title, x.updated = "at once", h.tick(1)
		}
		for _, when := range []string{"after a rush", "and again"} {
			if n, kept := h.same(when, list); n > most || kept != n {
				t.Errorf("%s: %s: %d requests, %d of them for the kept list, want at most %d", when, list, n, kept, most)
			}
		}
	}
}

// However many accounts, labels and forks a list names, they are checked in the one request.
func TestKeptListOfManyNames(t *testing.T) {
	for _, n := range []int{100, 450, 1100} {
		h := newKeptHub(t)
		h.every = 120
		for i := range n {
			who, fork := fmt.Sprintf("U%d", i+1000), fmt.Sprintf("F%d", i+10)
			h.users[who], h.forks[fork] = fmt.Sprintf("user%d", i), fmt.Sprintf("fork%d/r", i)
			h.add(&h.issues, who, "L1")
			if i < 450 {
				h.add(&h.changes, who).fork = fork
			}
		}
		for _, list := range []string{"open issues", "open changes"} {
			h.same("first", list)
			if again, _ := h.same("again", list); again != 1 {
				t.Errorf("%s of %d authors: %d requests, want 1; the plain read takes %d", list, n, again, h.requests)
			}
		}
		h.users["U1000"] += "x"
		h.same("one has another name", "open issues")
	}
	// One name more than a request can check: the list is left to the plain read, which costs what it did.
	h := newKeptHub(t)
	for i := range keptNames*keptNameSlots + 1 {
		if i%100 == 0 {
			h.add(&h.issues, "U1")
		}
		id, last := fmt.Sprintf("K%d", i), h.issues[len(h.issues)-1]
		h.labels[id], last.labels = id, append(last.labels, id)
	}
	h.same("first", "open issues")
	for _, when := range []string{"again", "and again"} {
		if n, kept := h.same(when, "open issues"); kept != 0 || n != h.requests {
			t.Errorf("%s: %d requests, %d of them for a list that cannot be kept", when, n, kept)
		}
		h.tick(int(keptRest / time.Second))
	}
}

// What one caller may see, another never gets: neither what it kept, nor a word that it is there.
func TestKeptListsAreOfOneCaller(t *testing.T) {
	grant := func(token, app, install, perms string) string {
		path := filepath.Join(t.TempDir(), app+"-token-"+install)
		// In the order of a mint: permissions older than the token are not taken for its own.
		for _, file := range [][2]string{{path, token}, {path + ".perms", perms}, {path + ".owner", app + " o\n"}} {
			if err := os.WriteFile(file[0], []byte(file[1]), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		NoteGitHubTokenFile(token, path)
		return token
	}
	const read = `{"issues":"read","pull_requests":"read"}`
	first := grant("one-a", "app-one", "1", read)
	h := newKeptHub(t)
	h.every = 120
	h.fill(120, 60)
	cost := func(token, list string) int {
		f := h.forge()
		f.Token = token
		if _, err := keptReads[list].kept(f); err != nil {
			t.Fatal(err)
		}
		return h.requests
	}
	for _, list := range []string{"open issues", "all changes"} {
		if n := cost(first, list); n < 2 {
			t.Errorf("%s: %d requests is no walk", list, n)
		}
		for who, c := range map[string]struct {
			token string
			own   bool
		}{
			"its next token":          {grant("one-b", "app-one", "1", read), false},
			"another App":             {grant("two", "app-two", "1", read), true},
			"another installation":    {grant("three", "app-one", "2", read), true},
			"other permissions":       {grant("four", "app-one", "1", `{"issues":"read"}`), true},
			"a token of an unknown":   {"nobody-knows-this", true},
			"and another one of them": {"nor-this", true},
		} {
			if n := cost(c.token, list); (n > 1) != c.own {
				t.Errorf("%s, %s: %d requests", list, who, n)
			}
			if n := cost(c.token, list); n != 1 {
				t.Errorf("%s, %s, again: %d requests, want 1", list, who, n)
			}
		}
	}
	all, _ := os.ReadDir(filepath.Join(dirOverride, "kept-lists"))
	for _, e := range all {
		raw, _ := os.ReadFile(filepath.Join(dirOverride, "kept-lists", e.Name()))
		z, err := gzip.NewReader(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		text, _ := io.ReadAll(z)
		if strings.Contains(e.Name()+string(text), "nobody-knows-this") || strings.Contains(string(text), "one-a") {
			t.Errorf("%s holds a token", e.Name())
		}
	}
	// Two callers that see a fork differently do not take each other's list away.
	h = newKeptHub(t)
	h.every = 120
	h.fill(0, 480)
	for i := range 6 {
		h.forks["F1"] = "someone/r"
		if i%2 == 1 {
			delete(h.forks, "F1")
		}
		if n := cost(fmt.Sprintf("app-%d", i%2), "all changes"); i > 1 && n != 1 {
			t.Errorf("read %d: %d requests, want 1", i, n)
		}
	}
}

func keptFiles(t *testing.T) (names []string) {
	t.Helper()
	all, err := os.ReadDir(filepath.Join(dirOverride, "kept-lists"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		names = append(names, e.Name())
	}
	return names
}

// A caller that the forge does not show the repository any more keeps nothing of it. What others keep
// of it stays, and what is kept of another repository.
func TestARefusalDropsWhatIsKept(t *testing.T) {
	say := func(code int, text string) func(http.ResponseWriter, int) bool {
		return func(w http.ResponseWriter, _ int) bool {
			w.WriteHeader(code)
			_, _ = fmt.Fprint(w, text)
			return true
		}
	}
	// It may be a limit, and it may be that the last request of the hour asked for what is not shown.
	by := func(header, value string) func(http.ResponseWriter, int) bool {
		return func(w http.ResponseWriter, n int) bool {
			w.Header().Set(header, value)
			return say(403, `{"message":"Resource not accessible by integration"}`)(w, n)
		}
	}
	const gone = `{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","path":["repository"],"message":"Could not resolve to a Repository with the name 'o/r'."}]}`
	for name, c := range map[string]struct {
		answer func(http.ResponseWriter, int) bool
		left   int
	}{
		"not found": {say(404, `{"message":"Not Found"}`), 2}, "forbidden": {say(403, `{"message":"Resource not accessible by integration"}`), 2},
		"no such repository":     {say(200, gone), 2},
		"forbidden, to wait":     {by("Retry-After", "60"), 2},
		"forbidden, none remain": {by("X-RateLimit-Remaining", "0"), 2},
		"a limit":                {say(403, `{"message":"You have exceeded a secondary rate limit"}`), 5}, "an outage": {say(502, ""), 5},
	} {
		for _, list := range []string{"open issues", "all changes"} {
			h := newKeptHub(t)
			h.fill(120, 40)
			h.same("first", "open issues")
			h.same("first", "all changes")
			h.same("first", "questions")
			for _, other := range []string{"o__r.open-issues.somebody-else.json.gz", "o__r.r.open-issues." + h.forge().keptWho() + ".json.gz"} {
				if err := os.WriteFile(filepath.Join(dirOverride, "kept-lists", other), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			h.answer = c.answer
			_, _ = keptReads[list].kept(h.forge())
			if left := keptFiles(t); len(left) != c.left {
				t.Errorf("%s, %s: %q are left, want %d", name, list, left, c.left)
			}
		}
	}
	// So does a plain read of a list, which the kept one may not have come before.
	h := newKeptHub(t)
	h.fill(120, 40)
	h.same("first", "all changes")
	h.srv.Config.Handler = http.NotFoundHandler()
	_, _ = h.forge().ListOpenIssues(keptRepoOR)
	if left := keptFiles(t); len(left) != 0 {
		t.Errorf("%q are left", left)
	}
}

// A list that nobody uses goes after a week, whatever is read next.
func TestAnUnusedKeptListGoes(t *testing.T) {
	h := newKeptHub(t)
	h.fill(120, 40)
	old := func(days int) {
		for _, name := range keptFiles(t) {
			at := time.Now().Add(-time.Duration(days)*24*time.Hour - time.Minute)
			if err := os.Chtimes(filepath.Join(dirOverride, "kept-lists", name), at, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	h.same("first", "open issues")
	old(6)
	h.same("first", "all changes") // and the first one is not a week old yet
	if left := keptFiles(t); len(left) != 2 {
		t.Fatalf("%q are kept", left)
	}
	old(7)
	h.answer = func(w http.ResponseWriter, _ int) bool { w.WriteHeader(http.StatusBadGateway); return true }
	_, _ = KeptChanges(h.forge(), ForgeRepo{Owner: "o", Name: "another"}, ChangeStates{Open: true})
	if left := keptFiles(t); len(left) != 0 {
		t.Errorf("after a read that kept nothing: %q are left", left)
	}
	h.answer = nil
	h.same("first", "open issues")
	old(7)
	installRoster(t, "ASSAY_ALLOWED_REPOS=o/r:ci:private\nASSAY_REPO_FORGES=o/r=github\n")
	_, err := ForgeFor(keptRepoOR, "a role that nobody has")
	t.Log(err) // whatever it says about the role: the lists are looked through before
	if left := keptFiles(t); len(left) != 0 {
		t.Errorf("after a command that keeps no list: %q are left", left)
	}
}

// While the forge refuses, a kept read sends no more than the plain one: nothing after a limit, but for
// the points for GraphQL, which a list that REST can give does not need. An outage of GraphQL costs the
// lists that have another way to be read one request.
func TestAKeptReadStopsWhereTheForgeRefuses(t *testing.T) {
	say := func(code int, text string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_, _ = fmt.Fprint(w, text)
		}
	}
	by := func(header, value string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			w.Header().Set(header, value)
			say(403, `{"message":"Forbidden"}`)(w)
		}
	}
	const quota = "API rate limit exceeded for installation ID 1."
	for name, c := range map[string]struct {
		answer func(http.ResponseWriter)
		issues int // more than the plain read sends
		cold   int // the same for a list of changes that is not kept yet
	}{
		"a secondary limit, 403":      {say(403, `{"message":"You have exceeded a secondary rate limit. Please wait."}`), 0, 0},
		"a secondary limit, 429":      {say(429, `{"message":"slow down"}`), 0, 0},
		"a limit by its Retry-After":  {by("Retry-After", "60"), 0, 0},
		"none remain":                 {by("X-RateLimit-Remaining", "0"), 1, 0},
		"the points, 403":             {say(403, `{"message":"`+quota+`"}`), 1, 0},
		"the points, in an answer":    {say(200, `{"data":null,"errors":[{"type":"RATE_LIMITED","message":"`+quota+`"}]}`), 1, 0},
		"it does not let this read":   {say(403, `{"message":"Resource not accessible by integration"}`), 1, 0},
		"it does not show this":       {say(404, `{"message":"Not Found"}`), 1, 0},
		"an outage":                   {say(502, ""), 1, 1},
		"a service that is not there": {say(503, ""), 1, 1},
	} {
		for _, warm := range []bool{false, true} {
			for _, list := range []string{"open issues", "questions", "open changes", "all changes"} {
				h := newKeptHub(t)
				h.fill(130, 60)
				if warm {
					h.same("first", list)
				}
				sent, whole := 0, h.srv.Config.Handler
				h.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { sent++; c.answer(w) })
				_, err := keptReads[list].kept(h.forge())
				kept := sent
				sent = 0
				_, err2 := keptReads[list].plain(h.forge())
				h.srv.Config.Handler = whole
				more := 0
				switch {
				case list == "open issues":
					more = c.issues
				case list == "questions" && c.cold > 0: // one plain try, and one of the kept list
					more = 1
				case strings.Contains(list, "changes") && !warm:
					more = c.cold
				}
				if kept != sent+more {
					t.Errorf("%s, warm %v, %s: %d requests, want %d", name, warm, list, kept, sent+more)
				}
				if err == nil || err2 == nil || ForgeLimitSpent(err) != ForgeLimitSpent(err2) || list != "open issues" && err.Error() != err2.Error() {
					t.Errorf("%s, warm %v, %s:\n kept  %v\n plain %v", name, warm, list, err, err2)
				}
			}
		}
	}
	// REST has a quota of its own: with the points for GraphQL used up, the open issues are still read.
	h := newKeptHub(t)
	h.fill(130, 0)
	h.answer = func(w http.ResponseWriter, _ int) bool { say(403, `{"message":"`+quota+`"}`)(w); return true }
	h.same("without points", "open issues")
	h.answer = func(w http.ResponseWriter, _ int) bool { by("X-RateLimit-Remaining", "0")(w); return true }
	h.same("without points, by the header", "open issues")
}

// swapped is the hub after another repository, older and quiet, took the name: with the same counts, or
// for a list longer than its window with more.
func (h *keptHub) swapped(more int) {
	h.id, h.issues, h.changes, h.last = "R2", nil, nil, 0
	h.now = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	h.fill(120, 1200+more)
	for _, x := range slices.Concat(h.issues, h.changes) {
		x.title = "of the other repository"
	}
	h.now = time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
}

// A list is of the repository and not of its name: another one that takes the name has its own.
func TestKeptListIsOfOneRepository(t *testing.T) {
	for _, more := range []int{0, 40} {
		for list := range keptReads {
			h := newKeptHub(t)
			h.every = 120
			h.fill(120, 1200)
			h.same("first", list)
			h.swapped(more)
			h.same("another one has the name", list)
			h.id = "R3" // the same in all but that
			walk, _ := h.same("and another", list)
			if again, _ := h.same("again", list); list != "closed bugs" && (again != 1 || walk < 2) {
				t.Errorf("%s: %d requests for another repository and %d again", list, walk, again)
			}
		}
	}
}

// A repository that takes the name while the list is read leaves no list that is part of each.
func TestKeptListIsNotOfTwoRepositories(t *testing.T) {
	for list := range keptReads {
		h := newKeptHub(t)
		h.fill(400, 1200)
		h.event = func(kept int) {
			if kept == 2 {
				h.id = "R2"
			}
		}
		_, _ = keptReads[list].kept(h.forge())
		h.event = nil
		if kept := readKeptFile(t); kept == nil || kept["items"] != nil {
			t.Errorf("%s: kept for %v", list, kept["repoId"])
		}
	}
}

// A list that was kept without the repository's id, and an answer that does not give it, prove nothing.
func TestKeptListWithoutTheRepositorysId(t *testing.T) {
	h := newKeptHub(t)
	h.fill(250, 0)
	h.same("first", "open issues")
	dropFromKept(t, "repoId")
	if n, _ := h.same("kept without it", "open issues"); n < 3 {
		t.Errorf("%d requests is no walk", n)
	}
	h.id = ""
	if n, kept := h.same("the forge does not say it", "open issues"); n == kept {
		t.Errorf("all of %d requests were for the kept list", n)
	}
}

func readKeptFile(t *testing.T) map[string]any {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dirOverride, "kept-lists", "*.gz"))
	if len(files) != 1 {
		return nil
	}
	f, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]any{"file": files[0]}
	if err := json.NewDecoder(z).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// dropFromKept takes a field out of the one kept file, and out of its items.
func dropFromKept(t *testing.T, field string) {
	t.Helper()
	is := readKeptFile(t)
	delete(is, field)
	for _, x := range is["items"].([]any) {
		delete(x.(map[string]any), field)
	}
	f, err := os.Create(is["file"].(string))
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	if err := errors.Join(json.NewEncoder(z).Encode(is), z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
}

// A read that times out is no difference between the lists, and hides none.
func TestAStalledReadIsNotADifference(t *testing.T) {
	for _, at := range []int{1, 2, 3} { // the kept read, which the plain one then answers, and the two pages of that
		h := newKeptHub(t)
		h.every = 120
		h.fill(130, 60)
		h.same("first", "merged changes")
		h.patience = 500 * time.Millisecond
		stall := func() {
			n := 0
			h.mu.Lock()
			defer h.mu.Unlock()
			h.stall = func() bool { n++; return n == at }
		}
		stall()
		h.same(fmt.Sprintf("request %d stalls", at), "merged changes")
		h.changes[2].title = "moved without a word" // which no forge does, and no kept list can see
		stall()
		if _, _, diff := h.compare("merged changes"); (diff != "") != (at > 1) {
			t.Errorf("request %d stalls: %q", at, diff)
		}
	}
	h := newKeptHub(t)
	h.fill(3, 60)
	h.patience, h.stall = 50*time.Millisecond, func() bool { return true }
	if _, _, diff := h.compare("merged changes"); !strings.Contains(diff, "could not compare") {
		t.Errorf("reads that never end are taken for the same: %q", diff)
	}
}

// Two updates in one second, with a read between them.
func TestKeptListTakesTheSecondUpdateOfASecond(t *testing.T) {
	h := newKeptHub(t)
	h.fill(120, 30)
	h.sameAll("first")
	h.issues[3].labels, h.issues[3].updated = nil, h.tick(10)
	h.changes[4].title, h.changes[4].updated = "once", h.now
	h.sameAll("once")
	h.issues[3].labels, h.changes[4].title = []string{"L2"}, "twice"
	h.sameAll("twice in that second")
}

// A failure of the kept read is never the answer: the plain read is, with its own error if it fails.
func TestKeptListFailuresAreThePlainReads(t *testing.T) {
	status := func(code int) func(http.ResponseWriter, int) bool {
		return func(w http.ResponseWriter, _ int) bool {
			w.WriteHeader(code)
			_, _ = fmt.Fprint(w, `{"message":"no"}`)
			return true
		}
	}
	body := func(text string) func(http.ResponseWriter, int) bool {
		return func(w http.ResponseWriter, _ int) bool { _, _ = fmt.Fprint(w, text); return true }
	}
	for name, answer := range map[string]func(http.ResponseWriter, int) bool{
		"no answer": func(w http.ResponseWriter, _ int) bool {
			if c, _, err := http.NewResponseController(w).Hijack(); err == nil {
				_ = c.Close()
			}
			return true
		},
		"an outage": status(502), "no body": body(""), "no repository": body(`{"data":{"repository":null}}`),
		"an error":      body(`{"data":null,"errors":[{"message":"something went wrong"}]}`),
		"no counts":     body(`{"data":{"repository":{"id":"R1","nameWithOwner":"o/r","items":{"pageInfo":{"hasNextPage":false},"nodes":[]},"newest":{"nodes":[]}}}}`),
		"no items":      body(`{"data":{"repository":{"id":"R1","nameWithOwner":"o/r","newest":{"nodes":[]},"kept":{"totalCount":0},"open":{"totalCount":0},"merged":{"totalCount":0},"closed":{"totalCount":0}}}}`),
		"an empty list": body(`{"data":{"repository":{"id":"R1","nameWithOwner":"o/r","items":{"pageInfo":{"hasNextPage":false},"nodes":[]},"newest":{"nodes":[]},"kept":{"totalCount":0},"open":{"totalCount":0},"merged":{"totalCount":0},"closed":{"totalCount":0}}}}`),
	} {
		t.Run(name, func(t *testing.T) {
			h := newKeptHub(t)
			h.fill(120, 40)
			if name != "an empty list" { // which only a list that was kept can contradict
				h.answer = answer
				h.sameAll("first")
				h.answer = nil
			}
			h.sameAll("kept")
			h.answer = answer
			h.sameAll("later")
			h.answer = nil
			if n, _ := h.same("and after it", "open issues"); n > 1 && name != "an empty list" { // which leaves it to the plain read for a while
				t.Errorf("%d requests: the kept list was lost", n)
			}
		})
	}
}

// A list whose count the forge never confirms is left to the plain read for a while.
func TestKeptListThatNeverAddsUp(t *testing.T) {
	h := newKeptHub(t)
	h.fill(130, 0)
	h.hidden = 1
	if _, kept := h.same("first", "open issues"); kept == 0 {
		t.Error("the kept list was not tried")
	}
	if _, kept := h.same("again", "open issues"); kept != 0 {
		t.Errorf("%d requests for a list that is resting", kept)
	}
	h.hidden = 0
	h.tick(int(keptRest/time.Second) + 1)
	h.same("after the rest", "open issues")
	if n, _ := h.same("and again", "open issues"); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}

// The whole list is walked again after a while, and a repository of another name is another list.
func TestKeptListIsWalkedAgain(t *testing.T) {
	h := newKeptHub(t)
	h.fill(250, 0)
	h.same("first", "open issues")
	h.tick(int(keptWalkAgain / time.Second))
	if n, _ := h.same("after a while", "open issues"); n < 3 {
		t.Errorf("%d requests is no walk", n)
	}
	h.name = "o/renamed"
	if n, _ := h.same("renamed", "open issues"); n < 3 {
		t.Errorf("%d requests is no walk", n)
	}
}

// What cannot be read from the disk, or belongs to something else, is as good as nothing.
func TestKeptListFileIsNeverTrustedBlindly(t *testing.T) {
	h := newKeptHub(t)
	h.fill(120, 0)
	h.same("first", "open issues")
	files, _ := filepath.Glob(filepath.Join(dirOverride, "kept-lists", "*"))
	if len(files) != 1 {
		t.Fatalf("%v", files)
	}
	if fi, err := os.Stat(files[0]); err != nil || fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("%v: others can read it", fi.Mode())
	}
	good, _ := os.ReadFile(files[0])
	for name, raw := range map[string][]byte{"empty": nil, "cut off": good[:len(good)-6], "no list": []byte("text")} {
		if err := os.WriteFile(files[0], raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if n, _ := h.same(name, "open issues"); n < 2 {
			t.Errorf("%s: %d requests is no walk", name, n)
		}
	}
}

// A page that the forge cannot finish is asked for again at half the size, as in the plain reads.
func TestKeptListShrinksAPage(t *testing.T) {
	h := newKeptHub(t)
	h.fill(230, 60)
	h.answer = func(w http.ResponseWriter, kept int) bool {
		if kept == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return true
		}
		return false
	}
	for list := range keptReads {
		// The plain lists of issues do not shrink, so where a kept one is not finished the plain read is next.
		if requests, kept := h.same("first", list); requests != kept && strings.Contains(list, "changes") {
			t.Errorf("%s: %d of %d requests were for the plain read", list, requests-kept, requests)
		}
	}
}

// A GitLab, and a change list for one branch or in large pages, is read as before.
func TestOnlyWhatIsKeptIsKept(t *testing.T) {
	h := newKeptHub(t)
	h.fill(3, 3)
	f := h.forge()
	for _, s := range []ChangeStates{{Open: true, LargePages: true}, {Open: true, HeadRef: "topic"}} {
		if _, err := KeptChanges(f, keptRepoOR, s); err != nil || h.kept != 0 {
			t.Errorf("%+v: %v, %d requests for a kept list", s, err, h.kept)
		}
	}
	if _, ok := keepsLists(&GitLabForge{}); ok {
		t.Error("a GitLab list would be kept")
	}
	if _, ok := keepsLists(&readOnlyForge{inner: f}); ok {
		t.Error("a job's list would be kept")
	}
}
