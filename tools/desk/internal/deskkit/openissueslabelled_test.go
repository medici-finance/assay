package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type listedIssue struct {
	n      int
	labels []string
	change bool
	gone   bool // the author's account
}

func (is listedIssue) created() string {
	return fmt.Sprintf("2026-01-01T%02d:%02d:00Z", is.n/2/60, is.n/2%60) // two in a minute
}

// listingHub is a GitHub with one repository. Its fields say how it reads the query.
type listingHub struct {
	issues  []listedIssue
	names   []string // the labels of the repository
	exact   bool     // the filter keeps to the case of a name
	all     bool     // the filter asks for an issue that carries every label
	none    bool     // there is no filter
	first   bool     // the filter keeps to the first of the labels
	offsets bool     // a cursor is a place in the list, and not an issue
	only    string   // the repository of the credential
	before  func(what string, nth int) int
	answer  func(what string, repo map[string]any) (errs any) // changes a GraphQL answer
	seen    []string
}

// newListingHub has total open rows. Every seventh carries "wanted", every eleventh "other", every
// tenth is a change.
func newListingHub(total int) *listingHub {
	h := &listingHub{names: []string{"bug", "wanted", "other"}}
	for n := 1; n <= total; n++ {
		is := listedIssue{n: n, labels: []string{"bug"}, change: n%10 == 0}
		if n%7 == 0 {
			is.labels = append(is.labels, "wanted")
		}
		if n%11 == 0 {
			is.labels = append(is.labels, "other")
		}
		h.issues = append(h.issues, is)
	}
	return h
}

func (h *listingHub) forge(t *testing.T) *GitHubForge {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &GitHubForge{Token: "fixture", BaseURL: srv.URL, onlyRepo: h.only}
}

// respell has the repository write a label in its own way.
func (h *listingHub) respell(from, to string) {
	for i, l := range h.names {
		if l == from {
			h.names[i] = to
		}
	}
	for _, is := range h.issues {
		for i, l := range is.labels {
			if l == from {
				is.labels[i] = to
			}
		}
	}
}

func (h *listingHub) sent() []string {
	out := h.seen
	h.seen = nil
	return out
}

func (h *listingHub) carries(is listedIssue, names []string) bool {
	has := func(want string) bool {
		return slices.ContainsFunc(is.labels, func(l string) bool { return l == want || !h.exact && strings.EqualFold(l, want) })
	}
	if h.all {
		return !slices.ContainsFunc(names, func(n string) bool { return !has(n) })
	}
	return h.none || slices.ContainsFunc(names, has)
}

func labelRows(names []string) []any {
	out := []any{}
	for _, l := range names {
		out = append(out, map[string]any{"name": l})
	}
	return out
}

func (h *listingHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(what string, body func() any) {
		h.seen = append(h.seen, what)
		if h.before != nil {
			if status := h.before(what, len(h.seen)); status != 0 {
				w.WriteHeader(status)
				return
			}
		}
		_ = json.NewEncoder(w).Encode(body())
	}
	newest := func(keep func(listedIssue) bool) (out []listedIssue) {
		for _, is := range slices.Backward(h.issues) {
			if keep(is) {
				out = append(out, is)
			}
		}
		return out
	}
	if r.URL.Path != "/graphql" {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		reply("page "+strconv.Itoa(page), func() any {
			rows := newest(func(listedIssue) bool { return true })
			from, to := min(size*(page-1), len(rows)), min(size*page, len(rows))
			if to < len(rows) {
				w.Header().Set("Link", `<https://example.test/next>; rel="next"`)
			}
			out := []any{}
			for _, is := range rows[from:to] {
				row := map[string]any{"number": is.n, "title": fmt.Sprint("t", is.n), "created_at": is.created(), "labels": labelRows(is.labels), "user": map[string]any{"login": "app[bot]", "id": 9}}
				if is.gone {
					row["user"] = map[string]any{"login": "ghost", "id": 10137}
				}
				if is.change {
					row["pull_request"] = map[string]any{}
				}
				out = append(out, row)
			}
			return out
		})
		return
	}
	var in struct{ Variables map[string]any }
	_ = json.NewDecoder(r.Body).Decode(&in)
	after, _ := in.Variables["after"].(string)
	names, _ := in.Variables["names"].(string)
	what := strings.TrimSpace("labelled " + after)
	reply(what, func() any {
		conn := func(nodes []any, total int, more bool, cursor string) map[string]any {
			return map[string]any{"totalCount": total, "pageInfo": map[string]any{"hasNextPage": more, "endCursor": cursor}, "nodes": nodes}
		}
		with := func(labels []string) []listedIssue {
			return newest(func(is listedIssue) bool { return !is.change && h.carries(is, labels) })
		}
		var asked []string
		for _, l := range in.Variables["labels"].([]any) {
			asked = append(asked, l.(string))
		}
		if h.first {
			asked = asked[:1]
		}
		rows := with(asked)
		from, at := 0, 0
		if after != "" {
			at, _ = strconv.Atoi(after)
			from = min(at, len(rows))
			if !h.offsets {
				for from = 0; from < len(rows) && rows[from].n >= at; from++ {
				}
			}
		}
		to := min(from+100, len(rows))
		nodes := []any{}
		for _, is := range rows[from:to] {
			node := map[string]any{"number": is.n, "title": fmt.Sprint("t", is.n), "createdAt": is.created(), "labels": conn(labelRows(is.labels), len(is.labels), false, ""),
				"author": map[string]any{"login": "app", "__typename": "Bot", "databaseId": 9}}
			if is.gone {
				node["author"] = nil
			}
			nodes = append(nodes, node)
		}
		cursor := strconv.Itoa(to)
		if !h.offsets && to > from {
			cursor = strconv.Itoa(rows[to-1].n)
		}
		repo := map[string]any{"issues": conn(nodes, len(rows), to < len(rows), cursor)}
		if in.Variables["opening"] == true {
			first, _ := strconv.Atoi(names)
			last := min(first+100, len(h.names))
			repo["names"] = conn(labelRows(h.names[first:last]), len(h.names), last < len(h.names), strconv.Itoa(last))
			for i := range labelledSlots {
				if in.Variables[fmt.Sprint("use", i)] == true {
					repo[fmt.Sprint("c", i)] = map[string]any{"totalCount": len(with([]string{in.Variables[fmt.Sprint("l", i)].(string)}))}
				}
			}
		}
		env := map[string]any{"data": map[string]any{"repository": repo}}
		if h.answer != nil {
			if errs := h.answer(what, repo); errs != nil {
				env["errors"] = errs
			}
		}
		return env
	})
}

// close takes an issue out of the open ones.
func (h *listingHub) close(n int) {
	h.issues = slices.DeleteFunc(h.issues, func(is listedIssue) bool { return is.n == n })
}

// OpenIssuesLabelled gives the part of ListOpenIssues that carries a label, in the same order,
// whatever the forge makes of the query for it.
func TestOpenIssuesLabelledIsAPartOfTheListing(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	labels := []string{"wanted", "other"}
	many := func(last ...string) (out []string) {
		for i := range 130 {
			out = append(out, fmt.Sprint("label-", i))
		}
		return append(out, last...)
	}
	for name, tc := range map[string]struct {
		total int
		set   func(*listingHub)
		wrap  func(Forge) Forge
		most  int // requests
	}{
		"nothing is open":          {total: 0, most: 1},
		"a short listing":          {total: 90, most: 1},
		"a middle-sized listing":   {total: 420, most: 1},
		"a long listing":           {total: 1430, most: 3},
		"an outbound wrapper":      {total: 1430, wrap: func(f Forge) Forge { return &outboundForge{Forge: f} }, most: 3},
		"a read-only wrapper":      {total: 1430, wrap: func(f Forge) Forge { return &readOnlyForge{inner: f} }, most: 3},
		"another wrapper":          {total: 1430, wrap: func(f Forge) Forge { return struct{ Forge }{f} }, most: 99},
		"no such label":            {total: 300, set: func(h *listingHub) { h.names = nil; h.issues = h.issues[:6] }, most: 1},
		"names keep to their case": {total: 300, set: func(h *listingHub) { h.exact = true; h.respell("wanted", "Wanted") }, most: 2},
		"many labels, one spelled apart": {total: 300, set: func(h *listingHub) {
			h.exact, h.names = true, many("wanted", "other")
			h.respell("wanted", "Wanted")
		}, most: 3},
		"both labels are asked for":           {total: 1430, set: func(h *listingHub) { h.all = true }, most: 99},
		"only one of the labels is asked for": {total: 420, set: func(h *listingHub) { h.first = true }, most: 6},
		// The list is long and shorter than the count of the second label: its other pages are not read.
		// Three walks of it cost 6 requests. The whole listing costs 15, or 16 where its pages overlap.
		"only the lesser of the labels is asked for": {total: 1430, set: func(h *listingHub) {
			h.first = true
			for i, is := range h.issues {
				if is.n%7 != 0 {
					h.issues[i].labels = []string{"other"}
				}
			}
		}, most: 18},
		// No count knows the issues of the list, and the list lacks those that carry a label.
		"the list is of other issues": {total: 300, set: func(h *listingHub) {
			h.none = true
			h.answer = func(_ string, repo map[string]any) any {
				is := repo["issues"].(map[string]any)
				nodes := slices.DeleteFunc(is["nodes"].([]any), func(n any) bool {
					return len(n.(map[string]any)["labels"].(map[string]any)["nodes"].([]any)) > 1
				})
				is["nodes"], is["totalCount"], is["pageInfo"] = nodes, len(nodes), map[string]any{"hasNextPage": false}
				repo["c0"], repo["c1"] = map[string]any{"totalCount": 0}, map[string]any{"totalCount": 0}
				return nil
			}
		}, most: 99},
		"no filter":          {total: 420, set: func(h *listingHub) { h.none = true }, most: 17},
		"an account is gone": {total: 90, set: func(h *listingHub) { h.issues[6].gone = true }, most: 1},
		"the query is refused": {total: 1430, set: func(h *listingHub) {
			h.before = func(what string, _ int) int { return map[bool]int{true: 400}[strings.HasPrefix(what, "labelled")] }
		}, most: 99},
		// The newest issue, one of "other", is in no list and no count: only the error tells of it.
		"an error beside the answer": {total: 300, set: func(h *listingHub) {
			h.answer = func(_ string, repo map[string]any) any {
				is := repo["issues"].(map[string]any)
				is["nodes"], is["totalCount"] = is["nodes"].([]any)[1:], is["totalCount"].(int)-1
				c := repo["c1"].(map[string]any)
				c["totalCount"] = c["totalCount"].(int) - 1
				return []any{map[string]any{"message": "internal"}}
			}
		}, most: 99},
		"an entry is missing": {total: 300, set: func(h *listingHub) {
			h.answer = func(_ string, repo map[string]any) any {
				repo["issues"].(map[string]any)["nodes"].([]any)[3] = nil
				return nil
			}
		}, most: 99},
		"a shorter page than it counts": {total: 300, set: func(h *listingHub) {
			h.answer = func(_ string, repo map[string]any) any {
				is := repo["issues"].(map[string]any)
				is["nodes"] = is["nodes"].([]any)[1:]
				return nil
			}
		}, most: 99},
		// The page of its labels holds the one that is counted, and not the last.
		"the labels of an issue go on": {total: 300, set: func(h *listingHub) {
			h.issues[294-1].labels = []string{"bug", "wanted", "later"}
			h.answer = func(_ string, repo map[string]any) any {
				for _, n := range repo["issues"].(map[string]any)["nodes"].([]any) {
					if is := n.(map[string]any); is["number"] == 294 {
						is["labels"] = map[string]any{"pageInfo": map[string]any{"hasNextPage": true}, "nodes": labelRows([]string{"bug", "wanted"})}
					}
				}
				return nil
			}
		}, most: 99},
		"no count of a label": {total: 300, set: func(h *listingHub) {
			h.answer = func(_ string, repo map[string]any) any { repo["c1"] = nil; return nil }
		}, most: 99},
	} {
		t.Run(name, func(t *testing.T) {
			h := newListingHub(tc.total)
			if tc.set != nil {
				tc.set(h)
			}
			g := h.forge(t)
			all, err := g.ListOpenIssues(repo)
			if err != nil {
				t.Fatal(err)
			}
			h.sent()
			var f Forge = g
			if tc.wrap != nil {
				f = tc.wrap(g)
			}
			got, err := OpenIssuesLabelled(f, repo, labels)
			if err != nil {
				t.Fatal(err)
			}
			want := issuesLabelled(all, labels)
			for i := range want {
				if want[i].Author.Login == "ghost" {
					want[i].Author = Account{}
				}
			}
			a, _ := json.Marshal(got)
			b, _ := json.Marshal(want)
			if string(a) != string(b) {
				t.Errorf("%d issues, want %d\n%.300s\n%.300s", len(got), len(want), a, b)
			}
			if reqs := h.sent(); len(reqs) > tc.most {
				t.Errorf("%d requests: %v", len(reqs), reqs)
			}
		})
	}
}

// An issue that carries a label all the time is in the answer, whatever happens to it or to the
// others between two pages.
func TestOpenIssuesLabelledWhileTheListChanges(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	for name, tc := range map[string]struct {
		offsets bool
		change  func(h *listingHub, nth int)
		plain   bool // the whole listing is read in the end
	}{
		"a label is changed for the other": {change: func(h *listingHub, nth int) {
			if nth == 2 {
				h.issues[7-1].labels, h.issues[1421-1].labels = []string{"other"}, []string{"other"}
			}
		}},
		"another closes":                         {change: func(h *listingHub, nth int) { h.closeOnce(nth == 2, 1421) }},
		"another closes, and cursors are places": {offsets: true, change: func(h *listingHub, nth int) { h.closeOnce(nth == 2, 1421) }},
		// #924, which carries both labels, is passed over, and two issues of a later page make up for it
		// in the counts of the labels. Only the length of the list tells.
		"another closes, and others gain a label": {offsets: true, change: func(h *listingHub, nth int) {
			if nth == 2 {
				h.issues[7-1].labels, h.issues[11-1].labels = []string{"wanted", "other"}, []string{"wanted", "other"}
				h.close(1421)
			}
		}},
		"others close all the time": {offsets: true, plain: true, change: func(h *listingHub, nth int) {
			h.closeOnce(nth%2 == 0 && nth < 12, 1421-7*nth)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newListingHub(1430)
			h.offsets = tc.offsets
			h.before = func(what string, nth int) int {
				if strings.HasPrefix(what, "labelled") {
					tc.change(h, nth)
				}
				return 0
			}
			got, err := OpenIssuesLabelled(h.forge(t), repo, []string{"wanted", "other"})
			if err != nil {
				t.Fatal(err)
			}
			have := map[int]bool{}
			for _, is := range got {
				have[is.Number] = true
			}
			for _, is := range h.issues {
				if len(is.labels) > 1 && !is.change && !have[is.n] || is.n == 7 && !have[7] {
					t.Errorf("#%d is not in the answer", is.n)
				}
			}
			sent := h.sent()
			lists := slices.DeleteFunc(slices.Clone(sent), func(what string) bool { return strings.HasPrefix(what, "page ") })
			if slices.Contains(sent, "page 1") != tc.plain || len(lists) > 9 {
				t.Errorf("sent %v", sent)
			}
		})
	}
}

func (h *listingHub) closeOnce(now bool, n int) {
	if now {
		h.close(n)
	}
}

// Where the list by label is not given, a page that is not read makes the whole listing unread: it
// is never a shorter list.
func TestOpenIssuesLabelledFailsWhole(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	h := newListingHub(1430)
	pages := 0
	h.before = func(what string, _ int) int {
		if strings.HasPrefix(what, "page ") {
			pages++
		}
		return map[bool]int{true: 502}[strings.HasPrefix(what, "labelled ") || pages == 3]
	}
	if got, err := OpenIssuesLabelled(h.forge(t), repo, []string{"wanted", "other"}); err == nil || got != nil {
		t.Errorf("%d issues, %v", len(got), err)
	}
	// The names of the labels never end. The hub ends them, or a walk without a ceiling would not.
	h = newListingHub(90)
	h.before = func(_ string, nth int) int { return map[bool]int{true: 500}[nth > 2*forgeMaxIssuePages] }
	h.answer = func(_ string, repo map[string]any) any {
		repo["names"].(map[string]any)["pageInfo"] = map[string]any{"hasNextPage": true, "endCursor": "0"}
		return nil
	}
	got, err := OpenIssuesLabelled(h.forge(t), repo, []string{"wanted", "other"})
	if sent := h.sent(); got != nil || err == nil || !strings.Contains(err.Error(), "could-not-check: example-org/tracker still reports more label names after 100 pages") || len(sent) != forgeMaxIssuePages {
		t.Errorf("%d issues after %d requests, %v", len(got), len(sent), err)
	}
	h = newListingHub(1430)
	h.only = "example-org/another"
	if _, err := OpenIssuesLabelled(h.forge(t), repo, []string{"wanted"}); err == nil || len(h.sent()) != 0 {
		t.Error("asked for a repository outside the scope of the credential")
	}
}
