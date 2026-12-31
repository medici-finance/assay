package deskkit

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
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
	issues   []*keptItem
	changes  []*keptItem
	labels   map[string]string
	users    map[string]string
	forks    map[string]string
	now      time.Time
	requests int
	kept     int // of them, for a kept list
	last     int // the newest number
	hidden   int // open issues that are counted and not listed
	event    func(kept int)
	answer   func(w http.ResponseWriter, kept int) bool // in place of the answer to a kept list's request
}

func newKeptHub(t *testing.T) *keptHub {
	t.Helper()
	old := dirOverride
	dirOverride = t.TempDir()
	t.Cleanup(func() { dirOverride = old })
	h := &keptHub{t: t, name: "o/r", now: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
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
	at := h.tick(30)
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
	h.requests++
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
			IDs    []string
			By     struct{ Field, Direction string }
		}
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		h.t.Error(err)
	}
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
	repo := keptObj{"nameWithOwner": h.name, "items": page, "pullRequests": page, "issues": page, "kept": keptObj{"totalCount": total}, "newest": keptObj{"nodes": []any{}}}
	if !newest.IsZero() {
		repo["newest"] = keptObj{"nodes": []any{keptObj{"updatedAt": newest}}}
	}
	for _, s := range []string{"OPEN", "MERGED", "CLOSED"} {
		repo[strings.ToLower(s)] = keptObj{"totalCount": counts[s]}
	}
	names, errs := []any{}, []any{}
	for i, id := range v.IDs {
		if name, ok := h.labels[id]; ok {
			names = append(names, keptObj{"__typename": "Label", "id": id, "name": name})
		} else if who := h.actor(id); who != nil {
			names = append(names, who)
		} else if j := slices.IndexFunc(h.changes, func(x *keptItem) bool { return "P"+strconv.Itoa(x.number) == id }); j >= 0 {
			x := h.node(h.changes[j], true)
			names = append(names, keptObj{"__typename": "PullRequest", "id": id, "isCrossRepository": x["isCrossRepository"], "headRepository": x["headRepository"]})
		} else {
			names = append(names, nil)
			errs = append(errs, keptObj{"type": "NOT_FOUND", "message": "no node of that id", "path": []any{"names", i}})
		}
	}
	out := keptObj{"data": keptObj{"repository": repo, "names": names}}
	if len(errs) > 0 {
		out["errors"] = errs
	}
	_ = json.NewEncoder(w).Encode(out)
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
	h.requests, h.kept = 0, 0
	now := h.now
	return &GitHubForge{Token: "stub", BaseURL: h.srv.URL, Client: h.srv.Client(), now: func() time.Time { return now }}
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

// same compares a kept read with the plain one made right after it, and says what the kept one cost.
func (h *keptHub) same(when, list string) (requests, kept int) {
	h.t.Helper()
	got, err := keptReads[list].kept(OutboundChecked(h.forge(), "worker"))
	requests, kept = h.requests, h.kept
	want, err2 := keptReads[list].plain(h.forge())
	if fmt.Sprint(err) != fmt.Sprint(err2) || !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		h.t.Fatalf("%s: %s\n kept  %v %.1500s\n plain %v %.1500s", when, list, err, a, err2, b)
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

// An update that the forge serves later than it stamped it is not lost.
func TestKeptListTakesALateUpdate(t *testing.T) {
	h := newKeptHub(t)
	h.fill(120, 0)
	h.same("first", "open issues")
	late := h.issues[7]
	old := *late
	late.title, late.updated, late.served = "changed", h.tick(5), &old
	h.issues[9].title, h.issues[9].updated = "changed too", h.tick(60)
	if _, err := KeptOpenIssues(h.forge(), keptRepoOR); err != nil {
		t.Fatal(err)
	}
	late.served = nil
	h.same("served now", "open issues")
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
		"an outage": status(502), "refused": status(403), "no body": body(""), "no repository": body(`{"data":{"repository":null,"names":[]}}`),
		"an error":      body(`{"data":null,"errors":[{"message":"something went wrong"}]}`),
		"no counts":     body(`{"data":{"repository":{"nameWithOwner":"o/r","items":{"pageInfo":{"hasNextPage":false},"nodes":[]},"newest":{"nodes":[]}},"names":[]}}`),
		"no items":      body(`{"data":{"repository":{"nameWithOwner":"o/r","newest":{"nodes":[]},"kept":{"totalCount":0},"open":{"totalCount":0},"merged":{"totalCount":0},"closed":{"totalCount":0}},"names":[]}}`),
		"an empty list": body(`{"data":{"repository":{"nameWithOwner":"o/r","items":{"pageInfo":{"hasNextPage":false},"nodes":[]},"newest":{"nodes":[]},"kept":{"totalCount":0},"open":{"totalCount":0},"merged":{"totalCount":0},"closed":{"totalCount":0}},"names":[]}}`),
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
		if requests, kept := h.same("first", list); requests != kept && list != "closed bugs" { // there are none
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
