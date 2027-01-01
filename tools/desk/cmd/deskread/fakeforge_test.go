package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type obj = map[string]any

// fakeHub is one set of issues and changes behind both of the forge's interfaces. A GraphQL query
// is really evaluated, so a field that a query forgets is missing from its answer, and a list
// ends where the query says.
type fakeHub struct {
	*httptest.Server
	issues, changes map[int]obj // in the words of the GraphQL schema
	mu              sync.Mutex
	rest, graph     int
	before          func(w http.ResponseWriter, query string, vars obj) bool // answers instead
	after           func(answer obj)                                         // changes the answer
	header          func(h http.Header, path string)
}

func newFakeHub(t *testing.T) *fakeHub {
	h := &fakeHub{issues: map[int]obj{}, changes: map[int]obj{}}
	h.Server = httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(h.Close)
	return h
}

func (h *fakeHub) sent() (rest, graph int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rest, h.graph
}

func (h *fakeHub) reset() { h.mu.Lock(); defer h.mu.Unlock(); h.rest, h.graph = 0, 0 }

var itemPath = regexp.MustCompile(`^/repos/` + ciRepo + `/(issues|pulls)(?:/(\d+)(?:/(reviews|timeline|comments|commits))?)?$`)

func (h *fakeHub) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.header != nil {
		h.header(w.Header(), r.URL.Path)
	}
	if r.URL.Path == "/graphql" {
		h.mu.Lock()
		h.graph++
		h.mu.Unlock()
		var in struct {
			Query     string
			Variables obj
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
		if h.before != nil && h.before(w, in.Query, in.Variables) {
			return
		}
		out := h.answer(in.Query, in.Variables)
		cutEvents(out)
		if h.after != nil {
			h.after(out)
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	h.mu.Lock()
	h.rest++
	h.mu.Unlock()
	if strings.HasSuffix(r.URL.Path, "/pulls") && strings.Contains(r.URL.Path, "/commits/") {
		_ = json.NewEncoder(w).Encode([]any{})
		return
	}
	if sha, ok := strings.CutPrefix(r.URL.Path, "/repos/"+ciRepo+"/commits/"); ok && len(sha) == 40 {
		_ = json.NewEncoder(w).Encode(obj{"sha": sha, "author": appByREST, "committer": appByREST, "commit": obj{"verification": obj{"verified": true, "reason": "valid"}}})
		return
	}
	m := itemPath.FindStringSubmatch(r.URL.Path)
	if m == nil || r.Method != http.MethodGet {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	send := func(list []any) {
		from := min((max(page, 1)-1)*size, len(list))
		_ = json.NewEncoder(w).Encode(list[from:min(from+size, len(list))])
	}
	n, _ := strconv.Atoi(m[2])
	at := h.changes[n]
	if m[1] == "issues" && at == nil {
		at = h.issues[n]
	}
	switch {
	case m[2] == "":
		list := []any{}
		for k := 1; k < 10000; k++ {
			if i := h.issues[k]; i != nil && i["state"] == "OPEN" {
				list = append(list, restOf(i))
			}
		}
		send(list)
	case at == nil:
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	case m[3] == "comments":
		list := []any{}
		for _, x := range at["comments"].([]any) {
			x := x.(obj)
			list = append(list, obj{"id": x["databaseId"], "updated_at": x["updatedAt"], "user": restUser(x["author"])})
		}
		send(list)
	case m[3] == "timeline":
		list := []any{}
		for _, x := range at["timelineItems"].([]any) {
			x := x.(obj)
			if name, ok := x["then"]; ok { // the name that the label had
				e := obj{"event": strings.ToLower(strings.TrimSuffix(x["__typename"].(string), "Event")), "created_at": x["createdAt"], "label": obj{"name": name}, "actor": restUser(x["actor"])}
				if x["app"] != nil {
					e["performed_via_github_app"] = obj{"slug": x["app"]}
				}
				list = append(list, e)
			}
		}
		send(list)
	case m[3] == "commits":
		list := []any{}
		for _, x := range at["commits"].([]any) {
			c := x.(obj)["commit"].(obj)
			list = append(list, obj{"sha": c["oid"], "author": c["rest"], "committer": c["rest"], "commit": obj{"author": obj{"date": c["authoredDate"]}, "verification": obj{"verified": true, "reason": "valid"}}})
		}
		send(list)
	case m[3] == "reviews":
		list := []any{}
		for _, x := range at["reviews"].([]any) {
			x := x.(obj)
			_, id, _ := strings.Cut(x["url"].(string), "#pullrequestreview-")
			num, _ := strconv.Atoi(id)
			list = append(list, obj{"id": num, "html_url": x["url"], "state": x["state"], "body": x["body"],
				"submitted_at": x["submittedAt"], "commit_id": x["commit"].(obj)["oid"], "user": restUser(x["author"])})
		}
		send(list)
	default:
		_ = json.NewEncoder(w).Encode(restOf(at))
	}
}

// restUser is an account as the other interface writes it; a deleted one becomes the forge's ghost.
func restUser(a any) obj {
	who, _ := a.(obj)
	if who == nil {
		return obj{"login": "ghost", "id": 10137, "type": "User"}
	}
	login := who["login"].(string)
	if who["__typename"] == "Bot" {
		login += "[bot]"
	}
	id := who["databaseId"]
	if id == nil {
		id = who["restId"]
	}
	return obj{"login": login, "id": id, "type": who["__typename"], "node_id": idOf(who)}
}

func restOf(x obj) obj {
	out := obj{"number": x["number"], "title": x["title"], "body": x["body"], "html_url": x["url"], "user": restUser(x["author"]),
		"state": strings.ToLower(x["state"].(string)), "created_at": x["createdAt"], "updated_at": x["updatedAt"], "labels": x["labels"]}
	if x["__typename"] == "Issue" {
		closes := []any{}
		for _, e := range x["timelineItems"].([]any) {
			if e.(obj)["__typename"] == "ClosedEvent" {
				closes = append(closes, e)
			}
		}
		if len(closes) > 0 {
			out["closed_by"] = restUser(closes[len(closes)-1].(obj)["actor"])
		}
		return out
	}
	if x["state"] == "MERGED" {
		out["state"] = "closed"
	}
	if list, ok := x["commits"].([]any); ok {
		out["commits"] = len(list)
	}
	repo := func(key string) any {
		if r, _ := x[key].(obj); r != nil {
			return obj{"full_name": r["nameWithOwner"]}
		}
		return nil
	}
	out["draft"], out["merged"], out["merged_at"], out["changed_files"] = x["isDraft"], x["merged"], x["mergedAt"], x["changedFiles"]
	out["merge_commit_sha"] = "a-test-merge"
	if c, _ := x["mergeCommit"].(obj); c != nil {
		out["merge_commit_sha"] = c["oid"]
	}
	out["head"] = obj{"sha": x["headRefOid"], "ref": x["headRefName"], "repo": repo("headRepository")}
	out["base"] = obj{"ref": x["baseRefName"], "repo": repo("baseRepository")}
	out["pull_request"] = obj{"url": x["url"]}
	return out
}

// --- the evaluator ---

type gqlField struct {
	alias, name, on string // on: an inline fragment's type
	args            map[string]string
	when            string // the variable of @include
	sub             []gqlField
}

type gqlText struct {
	words []string
	frags map[string][]gqlField
}

var wordStart = regexp.MustCompile(`([a-z])([A-Z])`)

var gqlWord = regexp.MustCompile(`\.\.\.|@?\$?\w+|[{}()\[\]:!]`)

func (g *gqlText) next() string {
	if len(g.words) == 0 {
		panic("the query ends too early")
	}
	w := g.words[0]
	g.words = g.words[1:]
	return w
}

func (g *gqlText) take(w string) {
	if got := g.next(); got != w {
		panic(fmt.Sprintf("the query has %q where %q belongs", got, w))
	}
}

func (g *gqlText) until(w string) (all []string) {
	for x := g.next(); x != w; x = g.next() {
		all = append(all, x)
	}
	return all
}

func (g *gqlText) fields() (out []gqlField) {
	g.take("{")
	for g.words[0] != "}" {
		f := gqlField{args: map[string]string{}}
		if g.words[0] == "..." {
			g.next()
			if w := g.next(); w != "on" {
				out = append(out, g.frags[w]...)
				continue
			}
			f.on = g.next()
			f.sub = g.fields()
			out = append(out, f)
			continue
		}
		f.name = g.next()
		f.alias = f.name
		if g.words[0] == ":" {
			g.next()
			f.name = g.next()
		}
		if g.words[0] == "(" {
			g.next()
			all := g.until(")")
			for i := 0; i < len(all); i++ {
				if i+1 < len(all) && all[i+1] == ":" {
					f.args[all[i]] = ""
					f.args["last word"] = all[i]
					i++
					continue
				}
				f.args[f.args["last word"]] += all[i] + " "
			}
		}
		if g.words[0] == "@include" {
			all := g.until(")")
			f.when = all[len(all)-1][1:]
		}
		if g.words[0] == "{" {
			f.sub = g.fields()
		}
		out = append(out, f)
	}
	g.next()
	return out
}

func (h *fakeHub) answer(query string, vars obj) (out obj) {
	defer func() {
		if why := recover(); why != nil {
			out = obj{"errors": []any{obj{"message": fmt.Sprint(why)}}}
		}
	}()
	g := &gqlText{words: gqlWord.FindAllString(query, -1), frags: map[string][]gqlField{}}
	for g.words[0] == "fragment" {
		g.next()
		name := g.next()
		g.take("on")
		g.next()
		g.frags[name] = g.fields()
	}
	g.take("query")
	for g.words[0] != "{" {
		g.next()
	}
	if vars["owner"].(string)+"/"+vars["name"].(string) != ciRepo {
		return obj{"data": obj{"repository": nil}, "errors": []any{obj{"type": "NOT_FOUND", "message": "no such repository", "path": []any{"repository"}}}}
	}
	data, errs := obj{}, []any{}
	for _, top := range g.fields() {
		if top.name == "nodes" {
			named := []any{}
			if top.when != "" && vars[top.when] != true {
				continue
			}
			ids, _ := vars[strings.TrimPrefix(strings.TrimSpace(top.args["ids"]), "$")].([]any)
			for i, id := range ids {
				x := h.byID(id.(string))
				if x == nil {
					named = append(named, nil)
					errs = append(errs, obj{"type": "NOT_FOUND", "path": []any{top.alias, i}, "message": "Could not resolve to a node with the global id"})
					continue
				}
				named = append(named, value(x, top, vars))
			}
			data[top.alias] = named
			continue
		}
		repo := obj{}
		for _, f := range top.sub {
			if f.when != "" && vars[f.when] != true {
				continue
			}
			if f.name == "nameWithOwner" || f.name == "id" {
				repo[f.alias] = ciRepo
				continue
			}
			if f.name == "labels" {
				repo[f.alias] = value(h.labels(), f, vars)
				continue
			}
			if f.name == "issues" || f.name == "pullRequests" {
				all := []any{}
				for n := 1; n < 10000; n++ {
					if x := map[string]map[int]obj{"issues": h.issues, "pullRequests": h.changes}[f.name][n]; x != nil && wanted(x, f, vars) {
						all = append(all, x)
					}
				}
				inOrder(all, f, vars)
				repo[f.alias] = value(all, f, vars)
				continue
			}
			if f.name == "object" {
				sha, _ := vars[strings.TrimPrefix(strings.TrimSpace(f.args["oid"]), "$")].(string)
				c := hubCommit(0)["commit"].(obj)
				c["oid"], c["associatedPullRequests"] = sha, []any{}
				repo[f.alias] = value(c, f, vars)
				continue
			}
			from := map[string]map[int]obj{"issue": h.issues, "pullRequest": h.changes}[f.name]
			num, _ := vars[strings.TrimPrefix(strings.TrimSpace(f.args["number"]), "$")].(float64)
			if x := from[int(num)]; x != nil {
				repo[f.alias] = value(x, f, vars)
				continue
			}
			repo[f.alias] = nil
			errs = append(errs, obj{"type": "NOT_FOUND", "path": []any{"repository", f.alias}, "message": fmt.Sprintf("Could not resolve to a node with the number of %v.", num)})
		}
		data[top.alias] = repo
	}
	out = obj{"data": data}
	if len(errs) > 0 {
		out["errors"] = errs
	}
	return out
}

// appEvents is how many events GitHub puts into one field of an answer to an app, over all of its issues.
const appEvents = 310

// cutEvents leaves out the events that are too many for their field, as GitHub does: without an error, and
// without a word that a list goes on. The last issues lose all of theirs, and the first ones lose the newest.
func cutEvents(answer obj) {
	for _, field := range []string{"marks", "timelineItems"} {
		cutField(answer, field)
	}
}

func cutField(answer obj, field string) {
	data, _ := answer["data"].(obj)
	repo, _ := data["repository"].(obj)
	var marks []obj
	over := -appEvents
	for i := range 100 {
		if is, _ := repo[fmt.Sprintf("a%d", i)].(obj); is != nil {
			if m, _ := is[field].(obj); m != nil {
				marks = append(marks, m)
				over += len(m["nodes"].([]any))
			}
		}
	}
	lose := func(m obj, n int) {
		nodes := m["nodes"].([]any)
		m["nodes"] = nodes[:len(nodes)-n]
		m["pageInfo"].(obj)["hasNextPage"] = false
		over -= n
	}
	for i := len(marks) - 1; i >= 0 && over > 10; i-- {
		lose(marks[i], min(over, len(marks[i]["nodes"].([]any))))
	}
	for i := 0; i < len(marks) && over > 0; i++ {
		lose(marks[i], min(1, len(marks[i]["nodes"].([]any))))
	}
}

// labels are those that any issue carries, or that an event names.
func (h *fakeHub) labels() []any {
	names := map[string]bool{}
	for _, x := range h.issues {
		for _, l := range x["labels"].([]any) {
			names[l.(obj)["name"].(string)] = true
		}
		events, _ := x["timelineItems"].([]any)
		for _, e := range events {
			if name, ok := e.(obj)["then"].(string); ok {
				names[name] = true
			}
		}
	}
	out := []any{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		out = append(out, obj{"__typename": "Label", "name": name})
	}
	return out
}

// idOf is the global id of an account, a label, an issue or a change.
func idOf(x obj) string {
	if n, ok := x["number"]; ok {
		return fmt.Sprintf("%s %v", x["__typename"], n)
	}
	if login, ok := x["login"]; ok {
		return fmt.Sprintf("%s %v", x["__typename"], login)
	}
	return fmt.Sprintf("Label %v", x["name"])
}

func (h *fakeHub) byID(id string) obj {
	for _, all := range []map[int]obj{h.issues, h.changes} {
		for _, x := range all {
			if idOf(x) == id {
				return x
			}
			if by, _ := x["author"].(obj); by != nil && idOf(by) == id {
				return by
			}
			for _, l := range x["labels"].([]any) {
				if idOf(l.(obj)) == id {
					return obj{"__typename": "Label", "name": l.(obj)["name"]}
				}
			}
			events, _ := x["timelineItems"].([]any)
			for _, e := range events {
				if by, _ := e.(obj)["actor"].(obj); by != nil && idOf(by) == id {
					return by
				}
			}
		}
	}
	return nil
}

// inOrder sorts a list as the field asks, by a variable or in its own words.
func inOrder(all []any, f gqlField, vars obj) {
	field, direction := strings.Trim(f.args["field"], " {}"), strings.Trim(f.args["direction"], " {}")
	if by, ok := vars[strings.Trim(f.args["orderBy"], "$ ")].(map[string]any); ok {
		field, direction = by["field"].(string), by["direction"].(string)
	}
	key := map[string]string{"UPDATED_AT": "updatedAt", "CREATED_AT": "createdAt"}[field]
	if key == "" {
		return
	}
	slices.SortStableFunc(all, func(a, b any) int {
		c := strings.Compare(a.(obj)[key].(string), b.(obj)[key].(string))
		if direction == "DESC" {
			return -c
		}
		return c
	})
}

func wanted(x obj, f gqlField, vars obj) bool {
	if since, ok := vars[strings.Trim(f.args["since"], "$ {}")].(string); ok && x["updatedAt"].(string) < since {
		return false
	}
	ask := func(arg string) string {
		w := strings.TrimSpace(f.args[arg])
		if v, ok := vars[strings.TrimPrefix(w, "$")]; ok && strings.HasPrefix(w, "$") {
			return fmt.Sprint(v)
		} else if strings.HasPrefix(w, "$") {
			return "" // a variable that was not sent
		}
		return w
	}
	has := ask("labels") == "" || ask("labels") == "<nil>"
	for _, l := range x["labels"].([]any) {
		has = has || strings.Contains(ask("labels"), l.(obj)["name"].(string))
	}
	return has && (ask("states") == "" || strings.Contains(ask("states"), x["state"].(string)))
}

func value(v any, f gqlField, vars obj) any {
	switch v := v.(type) {
	case obj:
		if v == nil {
			return nil
		}
		if len(f.sub) == 0 {
			panic("no fields are asked of " + f.name)
		}
		out := obj{}
		for _, s := range f.sub {
			if s.on != "" {
				if s.on == v["__typename"] {
					for k, x := range value(v, s, vars).(obj) {
						out[k] = x
					}
				}
				continue
			}
			x, known := v[s.name]
			if s.name == "id" && !known {
				x, known = idOf(v), true
			}
			if !known {
				panic(fmt.Sprintf("%v has no field %s", v["__typename"], s.name))
			}
			out[s.alias] = value(x, s, vars)
		}
		return out
	case []any:
		var list []any
		for _, x := range v {
			kind := wordStart.ReplaceAllString(fmt.Sprint(x.(obj)["__typename"]), "${1}_$2")
			if want := f.args["itemTypes"]; want == "" || strings.Contains(want, strings.ToUpper(kind)) {
				list = append(list, x)
			}
		}
		number := func(arg string) int {
			w := strings.TrimSpace(f.args[arg])
			if x, ok := vars[strings.TrimPrefix(w, "$")]; ok && strings.HasPrefix(w, "$") {
				w = fmt.Sprint(x)
			}
			n, _ := strconv.Atoi(w)
			return n
		}
		from, to := number("after"), 0
		if last := number("last"); last > 0 {
			from, to = max(0, len(list)-last), len(list)
		} else if to = min(len(list), from+number("first")); number("first") == 0 && slices.ContainsFunc(f.sub, func(s gqlField) bool { return s.name == "nodes" }) {
			panic("the list " + f.name + " is asked without a length")
		}
		nodes := []any{}
		for _, s := range f.sub {
			if s.name == "nodes" {
				for _, x := range list[from:to] {
					nodes = append(nodes, value(x, s, vars))
				}
			}
		}
		return obj{"nodes": nodes, "totalCount": len(list), "pageInfo": obj{"hasNextPage": to < len(list), "endCursor": strconv.Itoa(to)}}
	}
	return v
}
