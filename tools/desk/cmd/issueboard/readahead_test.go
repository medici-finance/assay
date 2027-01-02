package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type snapshotEvent struct {
	label, now string // the name that the label had then, and has today
	changed    string // when the label was last changed
	at         string
	removed    bool
}

type snapshotComment struct {
	login, kind string
	id          int
	at          string
}

type snapshotIssue struct {
	author   string
	labels   []string
	comments []snapshotComment
	events   []snapshotEvent
	edited   string
	talk     int // timeline entries that are no label events
}

// snapshotForge answers for a repository of many open issues, both the single reads and the shared ones.
type snapshotForge struct {
	t       *testing.T
	f       *historyFixture
	open    []int // newest first
	issues  map[int]*snapshotIssue
	asked   map[string]int // requests, by kind
	fault   func(kind string, numbers []int) (status int, broken map[int]string)
	onAsk   func(kind string)
	noAfter bool
	message string                    // of a refusal
	body    any                       // of the answer to a query, when fault gives 200
	alter   func(node map[string]any) // changes an issue of a shared label answer
}

const snapshotRepo = "/repos/example-org/tracker/issues"

var snapshotTimeline = regexp.MustCompile(`^` + snapshotRepo + `/(\d+)/timeline$`)

// newSnapshotForge has every kind of issue that the board tells apart, spread over n issues.
func newSnapshotForge(t *testing.T, n int) *snapshotForge {
	s := &snapshotForge{t: t, f: newHistoryFixture(t, 0, ""), issues: map[int]*snapshotIssue{}, asked: map[string]int{}}
	human := func(at string) snapshotComment { return snapshotComment{"reader", "User", 7, at} }
	bless := snapshotComment{"ada", "User", 2001, "2026-02-01T00:00:00Z"}
	named := func(label string, removed bool) snapshotEvent {
		return snapshotEvent{label, label, "2025-01-01T00:00:00Z", "2026-01-03T00:00:00Z", removed}
	}
	for i := n; i >= 1; i-- {
		is := &snapshotIssue{author: "shared-agent", events: []snapshotEvent{named("bug", false)}}
		switch i % 40 {
		case 1:
			is.author = "external-user"
		case 2:
			is.author, is.comments = "external-user", []snapshotComment{human("2026-01-20T00:00:00Z"), bless}
		case 3: // blessed, then changed
			is.author, is.comments, is.edited = "external-user", []snapshotComment{bless}, "2026-02-02T00:00:00Z"
		case 4:
			is.author, is.comments, is.labels = "external-user", []snapshotComment{bless}, []string{"question"}
		case 5, 6:
			is.labels, is.comments = []string{"needs-decision"}, []snapshotComment{human("2026-01-0" + strconv.Itoa(1+i%9) + "T00:00:00Z")}
		case 7:
			is.labels, is.comments = []string{"to:worker"}, []snapshotComment{{"assay-worker-app", "Bot", 300000006, "2026-01-05T00:00:00Z"}}
		case 8:
			is.labels = []string{"to:reviewer"}
		case 9:
			is.labels = []string{"review-request"}
		case 10:
			is.labels = []string{"help wanted"}
		case 11:
			is.events = []snapshotEvent{named("needs-decision", false), named("needs-decision", true)}
		case 12:
			s.placeholder(i)
		}
		for _, l := range is.labels { // what an issue carries was put on
			is.events = append(is.events, named(l, false))
		}
		if i%40 != 11 {
			is.labels = append(is.labels, "bug")
		}
		s.issues[i], s.open = is, append(s.open, i)
	}
	http.DefaultTransport = perfWire(s.answer)
	return s
}

func (s *snapshotForge) placeholder(n int) {
	dir := filepath.Join(s.f.root, issueLoopDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("issue-%d.md", n)), []byte(placeholderFixture(homeRepo, "todo", "")), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// board runs the command and gives its exit code, its output and the number of its requests.
func (s *snapshotForge) board(serial bool, args ...string) (int, string, int) {
	clear(s.asked)
	code, out := s.f.run(serial, args...)
	total := 0
	for _, n := range s.asked {
		total += n
	}
	return code, out, total
}

func (s *snapshotForge) answer(r *http.Request) (*http.Response, error) {
	reply := func(status int, header http.Header, body any) (*http.Response, error) {
		raw, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}
		header.Set("Content-Type", "application/json")
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(bytes.NewReader(raw)), Request: r}, nil
	}
	count := func(kind string, numbers []int) (int, map[int]string) {
		s.asked[kind]++
		if s.onAsk != nil {
			s.onAsk(kind)
		}
		if s.fault != nil {
			return s.fault(kind, numbers)
		}
		return 0, nil
	}
	q := r.URL.Query()
	per, _ := strconv.Atoi(q.Get("per_page"))
	page, _ := strconv.Atoi(q.Get("page"))
	header := http.Header{}
	switch at := snapshotTimeline.FindStringSubmatch(r.URL.Path); {
	case r.Method == "GET" && at != nil:
		n, _ := strconv.Atoi(at[1])
		s.f.histories = append(s.f.histories, n)
		if status, _ := count("timeline", []int{n}); status != 0 {
			return reply(status, header, map[string]string{"message": cmp.Or(s.message, "no answer")})
		}
		rows := []any{}
		all := s.issues[n].events
		for _, e := range all[min((page-1)*per, len(all)):min(page*per, len(all))] {
			rows = append(rows, map[string]any{"event": map[bool]string{false: "labeled", true: "unlabeled"}[e.removed],
				"label": map[string]string{"name": e.label}, "actor": map[string]any{"login": "shared-agent", "id": 2002}, "created_at": e.at})
		}
		for i := max((page-1)*per, len(all)); i < min(page*per, len(all)+s.issues[n].talk); i++ {
			rows = append(rows, map[string]any{"event": "commented", "created_at": "2026-01-03T00:00:00Z"})
		}
		return reply(200, header, rows)

	case r.Method == "GET" && r.URL.Path == snapshotRepo:
		count("list", nil)
		from := min((page-1)*per, len(s.open))
		if after := q.Get("after"); after != "" {
			last, _ := strconv.Atoi(after)
			if from = slices.IndexFunc(s.open, func(n int) bool { return n < last }); from < 0 {
				from = len(s.open)
			}
		}
		to := min(from+per, len(s.open))
		rows := []any{}
		for _, n := range s.open[from:to] {
			labels := []any{}
			for _, l := range s.issues[n].labels {
				labels = append(labels, map[string]string{"name": l})
			}
			rows = append(rows, map[string]any{"number": n, "title": fmt.Sprintf("issue-%d", n), "state": "open",
				"user": map[string]any{"login": s.issues[n].author, "id": 2002}, "labels": labels, "created_at": "2026-01-01T00:00:00Z"})
		}
		if to < len(s.open) {
			after := fmt.Sprintf("&after=%d", s.open[to-1])
			if s.noAfter {
				after = ""
			}
			header.Set("Link", fmt.Sprintf(`<https://api.invalid%s?per_page=%d%s&page=%d>; rel="next"`, r.URL.Path, per, after, page+1))
		}
		return reply(200, header, rows)

	case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/issues"):
		s.asked["other repositories"]++
		return reply(200, header, []any{})

	case r.Method == "POST" && r.URL.Path == "/graphql":
		var in struct {
			Query     string
			Variables map[string]any
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.Contains(in.Query, "mutation") {
			s.t.Fatal("not a read", err)
		}
		kind := "comments"
		switch {
		case strings.Contains(in.Query, "marks:timelineItems"):
			kind = "labels"
		case strings.Contains(in.Query, "lastEditedAt comments(first:100)"):
			kind = "trust"
		}
		aliases := map[string]int{}
		cursor := map[string]string{}
		if n, ok := in.Variables["number"].(float64); ok {
			kind += " alone"
			aliases["issue"] = int(n)
			cursor["issue"], _ = in.Variables["after"].(string)
		}
		for i := 0; in.Variables[fmt.Sprintf("use%d", i)] != nil; i++ {
			if slot := fmt.Sprintf("a%d", i); in.Variables[fmt.Sprintf("use%d", i)] == true {
				aliases[slot] = int(in.Variables[fmt.Sprintf("n%d", i)].(float64))
				cursor[slot], _ = in.Variables[fmt.Sprintf("after%d", i)].(string)
			}
		}
		var numbers []int
		for _, n := range aliases {
			numbers = append(numbers, n)
		}
		status, broken := count(kind, numbers)
		if status == 200 {
			return reply(status, header, s.body)
		}
		if status != 0 {
			return reply(status, header, map[string]string{"message": cmp.Or(s.message, "no answer")})
		}
		home := map[string]string{"nameWithOwner": "example-org/tracker"}
		repository, errs := map[string]any{}, []any{}
		if strings.Contains(in.Query, "{nameWithOwner a0:") {
			repository["nameWithOwner"] = home["nameWithOwner"]
		}
		for slot, n := range aliases {
			if why := broken[n]; why != "" {
				repository[slot] = nil
				errs = append(errs, map[string]any{"message": why, "path": []any{"repository", slot}})
				continue
			}
			is := s.issues[n]
			node := map[string]any{"number": n, "repository": home}
			if kind == "labels" {
				node["marks"] = s.marks(is)
				if strings.Contains(in.Query, " all:timelineItems(first:1){totalCount}") {
					node["all"] = map[string]any{"totalCount": len(is.events) + is.talk}
				}
				if s.alter != nil {
					s.alter(node)
				}
			} else {
				from, _ := strconv.Atoi(cursor[slot])
				to := min(from+100, len(is.comments))
				rows := []any{}
				for _, c := range is.comments[from:to] {
					rows = append(rows, map[string]any{"createdAt": c.at, "lastEditedAt": nil,
						"author": map[string]any{"login": c.login, "__typename": c.kind, "databaseId": c.id}})
				}
				node["comments"] = map[string]any{"nodes": rows, "pageInfo": map[string]any{"hasNextPage": to < len(is.comments), "endCursor": strconv.Itoa(to)}}
				node["lastEditedAt"] = nil
				if is.edited != "" {
					node["lastEditedAt"] = is.edited
				}
			}
			repository[slot] = node
		}
		cutEvents(repository)
		body := map[string]any{"data": map[string]any{"repository": repository}}
		if len(errs) > 0 {
			body["errors"] = errs
		}
		return reply(200, header, body)
	}
	s.t.Errorf("unexpected request %s %s", r.Method, r.URL)
	return reply(500, header, nil)
}

// appEvents is how many label events GitHub puts into one field of an answer to an app, over all of its issues.
const appEvents = 310

// cutEvents leaves out the label events that are too many, as GitHub does: without an error, and without
// a word that a list goes on. The last issues lose all of theirs, and the first ones lose the newest.
func cutEvents(repository map[string]any) {
	var lists []map[string]any
	over := -appEvents
	for i := range deskkit.ItemBatchSize {
		if node, _ := repository[fmt.Sprintf("a%d", i)].(map[string]any); node != nil {
			if marks, _ := node["marks"].(map[string]any); marks != nil {
				lists = append(lists, marks)
				over += len(marks["nodes"].([]any))
			}
		}
	}
	lose := func(marks map[string]any, n int) {
		nodes := marks["nodes"].([]any)
		n = min(n, len(nodes))
		marks["nodes"], marks["pageInfo"] = nodes[:len(nodes)-n], map[string]bool{"hasNextPage": false}
		over -= n
	}
	for i := len(lists) - 1; i >= 0 && over > 10; i-- {
		lose(lists[i], over)
	}
	for i := 0; i < len(lists) && over > 0; i++ {
		lose(lists[i], 1)
	}
}

func (s *snapshotForge) marks(is *snapshotIssue) any {
	rows := []any{}
	for _, e := range is.events[:min(100, len(is.events))] {
		rows = append(rows, map[string]any{"__typename": map[bool]string{false: "LabeledEvent", true: "UnlabeledEvent"}[e.removed],
			"createdAt": e.at, "label": map[string]string{"name": e.now, "updatedAt": e.changed},
			"actor": map[string]any{"login": "shared-agent", "__typename": "User", "databaseId": 2002}})
	}
	return map[string]any{"pageInfo": map[string]bool{"hasNextPage": len(is.events) > 100}, "nodes": rows}
}

var boardViews = map[string][]string{
	"default":    nil,
	"intake":     {"--projection", "intake"},
	"work-ready": {"--projection", "work-ready"},
	"to worker":  {"--to", "worker"},
	"inbox":      {"--projection", "inbox", "--to", "worker"},
}

// The board is the same as with one read an issue, in every view, for a few dozen requests.
// regression: class issueboard-read-ahead
func TestReadAheadSameBoardFewRequests(t *testing.T) {
	s := newSnapshotForge(t, 1603)
	// Requests for the tracker alone: 17 pages of issues, then the shared reads. The other
	// repositories of the roster are empty and cost one request each. A server that gives no cursors is
	// asked for pages that overlap, which are 19.
	most := map[string]int{"default": 73, "intake": 73, "work-ready": 68, "to worker": 20, "inbox": 18}
	s.fault = func(kind string, numbers []int) (int, map[int]string) {
		for _, n := range numbers {
			if q := n % 40; (q == 1 || q == 3) && !strings.HasPrefix(kind, "trust") {
				t.Errorf("the %s of quarantined issue %d were asked for", kind, n)
			}
		}
		return 0, nil
	}
	for name, args := range boardViews {
		t.Run(name, func(t *testing.T) {
			code, want, before := s.board(true, args...)
			others := s.asked["other repositories"]
			gotCode, got, after := s.board(false, args...)
			if code != 0 || gotCode != 0 || got != want {
				t.Fatalf("exit %d and %d; the board changed at %s", code, gotCode, firstDifference(want, got))
			}
			t.Logf("%d requests before, %d after: %v", before-others, after-others, s.asked)
			if after-others > most[name] {
				t.Errorf("%d requests, want at most %d: %v", after-others, most[name], s.asked)
			}
			if _, again, repeated := s.board(false, args...); again != got || repeated != after {
				t.Errorf("a second run read %d, not %d: an answer was kept", repeated, after)
			}
			s.noAfter = true
			defer func() { s.noAfter = false }()
			if _, byNumber, n := s.board(false, args...); byNumber != got || n != after+2 {
				t.Errorf("%d requests without cursors, want %d", n, after+2)
			}
		})
	}
}

func firstDifference(want, got string) string {
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return fmt.Sprintf("line %d:\n%s\n%s", i, a[i], b[i])
		}
	}
	return fmt.Sprintf("the end: %d and %d lines\n%s", len(a), len(b), got[max(0, len(got)-400):])
}

func rowOf(board string, n int) string {
	for line := range strings.SplitSeq(board, "\n") {
		if strings.Contains(line+" ", fmt.Sprintf("issue-%d ", n)) || strings.Contains(line, fmt.Sprintf(`issue-%d"`, n)) {
			return line
		}
	}
	return ""
}

// What one shared page cannot tell is read by itself, and never cut off or guessed.
// regression: class issueboard-read-ahead
func TestReadAheadReadsOnWhereOnePageCannotTell(t *testing.T) {
	for _, c := range []struct {
		name  string
		plant func(*snapshotIssue)
		own   string // the single read that it costs
		want  string // in the row of the issue
	}{
		{"a hold after a hundred label events", func(is *snapshotIssue) {
			is.events = slices.Repeat(is.events, 100)
			is.events = append(is.events, snapshotEvent{"needs-decision", "needs-decision", "2025-01-01T00:00:00Z", "2026-01-04T00:00:00Z", false})
		}, "timeline", `label history holds an event for "needs-decision"`},
		{"a hold label that has another name today", func(is *snapshotIssue) {
			is.events = append(is.events, snapshotEvent{"needs-decision", "wishlist", "2026-06-01T00:00:00Z", "2026-01-04T00:00:00Z", true})
		}, "timeline", `label history holds an event for "needs-decision"`},
		{"a label that has a hold's name only today", func(is *snapshotIssue) {
			is.events = append(is.events, snapshotEvent{"wishlist", "needs-decision", "2026-06-01T00:00:00Z", "2026-01-04T00:00:00Z", true})
		}, "timeline", "CREATE-PLACEHOLDER"},
		{"a blessing among more than a hundred comments", func(is *snapshotIssue) {
			is.author = "external-user"
			is.comments = slices.Repeat([]snapshotComment{{"ada", "User", 2001, "2026-02-01T00:00:00Z"}}, 101)
		}, "trust alone", "external-user"},
		{"an answer after a hundred comments", func(is *snapshotIssue) {
			is.labels = []string{"question"}
			is.comments = slices.Repeat([]snapshotComment{{"example-ci[bot]", "Bot", 9, "2026-01-05T00:00:00Z"}}, 150)
			is.comments = append(is.comments, snapshotComment{"reader", "User", 7, time.Now().UTC().Format(time.RFC3339)})
		}, "", "AWAIT"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newSnapshotForge(t, 240)
			c.plant(s.issues[100])
			code, want, _ := s.board(true)
			gotCode, got, _ := s.board(false)
			if code != 0 || gotCode != 0 || got != want || !strings.Contains(rowOf(got, 100), c.want) {
				t.Fatalf("exit %d and %d, row %q, want %q in it; differs at %s", code, gotCode, rowOf(got, 100), c.want, firstDifference(want, got))
			}
			for _, own := range []string{"timeline", "trust alone", "comments alone"} {
				if n := s.asked[own]; own == c.own && (n < 1 || n > 2) || own != c.own && n != 0 {
					t.Errorf("%d single reads of the kind %q: %v", n, own, s.asked)
				}
			}
		})
	}
}

// A forge that does not finish a large query is asked for less, not issue by issue.
// regression: class issueboard-read-ahead
func TestReadAheadAsksForLessAfterATimeout(t *testing.T) {
	for _, status := range []int{502, 504} {
		s := newSnapshotForge(t, 1250)
		_, want, before := s.board(true)
		s.fault = func(kind string, numbers []int) (int, map[int]string) {
			if len(numbers) > 25 {
				return status, nil
			}
			return 0, nil
		}
		code, got, after := s.board(false)
		if code != 0 || got != want {
			t.Fatalf("exit %d; the board changed at %s", code, firstDifference(want, got))
		}
		if alone := s.asked["timeline"] + s.asked["trust alone"] + s.asked["comments alone"]; alone != 0 || after > before/8 {
			t.Errorf("HTTP %d: %d requests, %d before, %d of single issues: %v", status, after, before, alone, s.asked)
		}
	}
}

// An issue that a shared answer has no node for is read by itself. Only when that fails too is it
// could-not-check, with the words and the exit code of a board that read every issue by itself.
// regression: class issueboard-read-ahead
func TestReadAheadErrorIsAboutItsOwnIssue(t *testing.T) {
	for _, c := range []struct {
		kind, alone, says string
		number            int
		why               string // the one label history that is read by itself, and "" for none
	}{
		{"labels", "timeline", "cannot read the label history for example-org/tracker#100", 100, deskkit.LabelsNotAnswered},
		{"trust", "trust alone", "cannot read events for example-org/tracker#82", 82, "no shared answer said whether the issue is admitted"},
		{"comments", "comments alone", "cannot read events for example-org/tracker#85", 85, ""},
	} {
		t.Run(c.kind, func(t *testing.T) {
			s := newSnapshotForge(t, 240)
			_, want, _ := s.board(true)
			ownFails := false
			s.fault = func(kind string, numbers []int) (int, map[int]string) {
				if kind == c.kind {
					return 0, map[int]string{c.number: "Something went wrong while executing your query"}
				}
				if kind == c.alone && ownFails && slices.Contains(numbers, c.number) {
					return 500, nil
				}
				return 0, nil
			}
			code, got, _ := s.board(false)
			if why := c.why; s.f.alone != "" && why == "" || why != "" && s.f.alone != "issueboard: 1 label history was not taken from a shared answer: 1: "+why+" (each was read by itself)\n" {
				t.Errorf("the run said %q, want %q", s.f.alone, why)
			}
			// Issue 82 is a blessed one: its label history was not planned, so it costs a single read as well.
			if code != 0 || got != want || s.asked[c.alone] < 1 || s.asked[c.alone] > 2 || c.alone != "timeline" && s.asked["timeline"] > 1 {
				t.Fatalf("exit %d, asked %v; the board changed at %s", code, s.asked, firstDifference(want, got))
			}
			ownFails = true
			wantCode, wantOut, _ := s.board(true)
			code, got, _ = s.board(false)
			if code != deskkit.ExitUnverifiable || wantCode != code || got != wantOut || !strings.Contains(got, c.says) {
				t.Errorf("exit %d, want %d:\n%s\nwant:\n%s", code, wantCode, got, wantOut)
			}
		})
	}
}

// Without shared queries the board is the one of single reads, and the forge is not asked in vain for long.
// regression: class issueboard-read-ahead
func TestReadAheadWithoutSharedQueries(t *testing.T) {
	for _, status := range []int{403, 502} {
		s := newSnapshotForge(t, 640)
		_, want, before := s.board(true)
		s.fault = func(kind string, _ []int) (int, map[int]string) {
			if !strings.HasSuffix(kind, " alone") && kind != "timeline" {
				return status, nil
			}
			return 0, nil
		}
		code, got, after := s.board(false)
		if code != 0 || got != want {
			t.Fatalf("exit %d; the board changed at %s", code, firstDifference(want, got))
		}
		// One try with the trust queries, one with the comments and one of the six with the label histories.
		if after > before+31+7+31 {
			t.Errorf("HTTP %d: %d requests, %d by single reads: %v", status, after, before, s.asked)
		}
	}
}

// When the forge says to wait, the board stops there, as it does at a single read that is refused. It does
// not go on with single reads, which are many times the requests that were refused. The forge says so with
// HTTP 403 or in an answer with HTTP 200. An hourly allowance that is used up for queries alone stops only
// the reads that are queries: label histories are then read one by one, by another interface.
// regression: class issueboard-read-ahead
func TestReadAheadStopsWhenTheForgeSaysToWait(t *testing.T) {
	const (
		wait  = "You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
		abuse = "You have triggered an abuse detection mechanism. Please wait a few minutes before you try again."
		used  = "API rate limit exceeded for installation ID 1."
	)
	inErrors := func(kind, text string) any {
		return map[string]any{"errors": []any{map[string]string{"type": kind, "message": text}}}
	}
	both := func(first, then string) any {
		return map[string]any{"data": map[string]any{"repository": nil}, "errors": []any{map[string]string{"message": first}, map[string]string{"message": then}}}
	}
	refusals := map[string]struct {
		status  int
		message string
		body    any
		usedUp  bool
	}{
		"403":                    {status: 403, message: wait},
		"403 in the older words": {status: 403, message: abuse},
		"200 with an error":      {status: 200, body: inErrors("", wait)},
		"200 with a type only":   {status: 200, body: inErrors("RATE_LIMITED", "no more for now")},
		"200 with a message":     {status: 200, body: map[string]string{"message": wait}},
		"403, used up":           {status: 403, message: used, usedUp: true},
		"200, used up":           {status: 200, body: inErrors("RATE_LIMITED", used), usedUp: true},
		// One answer can say both. Then the word to wait counts, in whichever order they stand.
		"200, used up and then to wait": {status: 200, body: both(used, wait)},
		"200, to wait and then used up": {status: 200, body: both(wait, used)},
	}
	s := newSnapshotForge(t, 640)
	for n, is := range s.issues {
		if n%40 == 2 { // too many comments for a shared answer
			is.comments = slices.Repeat(is.comments[1:], 101)
		}
	}
	// Requests after the refusal: none by any read, and the empty repositories come after this one.
	for kind, says := range map[string]string{"trust": "cannot read events for ", "trust alone": "cannot read events for ",
		"comments": "cannot read events for ", "labels": "cannot read the label history for "} {
		for name, r := range refusals {
			if r.usedUp && kind == "labels" {
				continue
			}
			for _, from := range []int{1, 2} {
				refused, later := 0, 0
				s.message, s.body = r.message, r.body
				s.fault = func(k string, _ []int) (int, map[int]string) {
					if refused > 0 {
						later++
					}
					if k == kind && s.asked[kind] >= from {
						refused++
						return r.status, nil
					}
					return 0, nil
				}
				code, out, _ := s.board(false)
				if refused == 0 {
					if from == 1 {
						t.Errorf("no %s were asked for", kind)
					}
					continue
				}
				if code != deskkit.ExitUnverifiable || !strings.Contains(out, says) || refused != 1 || later != 0 {
					t.Errorf("%s, request %d, %s: exit %d, %d refused and %d requests after that, want exit %d and none: %s",
						kind, from, name, code, refused, later, deskkit.ExitUnverifiable, out[max(0, len(out)-300):])
				}
			}
		}
	}

	// Nor by a query for the other half, where the forge did not finish the whole one.
	for name, r := range refusals {
		refused, later := 0, 0
		s.body = r.body
		s.fault = func(k string, numbers []int) (int, map[int]string) {
			if refused > 0 {
				later++
			}
			if k == "trust" && len(numbers) > 40 {
				s.message = ""
				return 502, nil
			}
			if k == "trust alone" {
				refused++
				s.message = r.message
				return r.status, nil
			}
			return 0, nil
		}
		if code, out, _ := s.board(false); code != deskkit.ExitUnverifiable || refused != 1 || later != 0 || s.asked["trust"] != 2 {
			t.Errorf("%s, in a half: exit %d, %d refused and %d requests after that, asked %v: %s", name, code, refused, later, s.asked, out[max(0, len(out)-300):])
		}
	}

	s = newSnapshotForge(t, 240)
	for _, is := range s.issues { // nothing that needs a trust query or comments
		is.author, is.labels = "shared-agent", nil
	}
	_, want, _ := s.board(true)
	for name, r := range refusals {
		if !r.usedUp {
			continue
		}
		s.message, s.body = r.message, r.body
		s.fault = func(k string, _ []int) (int, map[int]string) {
			if k == "labels" {
				return r.status, nil
			}
			return 0, nil
		}
		if code, got, _ := s.board(false); code != 0 || got != want || s.asked["labels"] != 1 {
			t.Errorf("%s: exit %d, asked %v; the board changed at %s", name, code, s.asked, firstDifference(want, got))
		}
	}
}

// The single read of a label history gives up after 4,000 timeline entries, and the issue is then held.
// A shared answer has the label events alone and would not show that, so such an issue is read by itself.
// regression: class issueboard-read-ahead
func TestReadAheadHoldsAnIssueWithATooLongTimeline(t *testing.T) {
	for _, c := range []struct {
		talk, pages int
		want        string
	}{
		{4100, 40, "the forge's history is incomplete"},
		{3950, 40, "CREATE-PLACEHOLDER"},
		{1500, 0, "CREATE-PLACEHOLDER"},
	} {
		s := newSnapshotForge(t, 240)
		s.issues[100].talk = c.talk
		_, want, _ := s.board(true)
		code, got, _ := s.board(false)
		if code != 0 || got != want || !strings.Contains(rowOf(got, 100), c.want) || s.asked["timeline"] != c.pages {
			t.Errorf("%d entries: exit %d, %d pages, row %q, want %d and %q; differs at %s",
				c.talk, code, s.asked["timeline"], rowOf(got, 100), c.pages, c.want, firstDifference(want, got))
		}
	}
}

// An answer that does not say how long the timeline is says nothing about it: it is not a short one.
// regression: class issueboard-read-ahead
func TestReadAheadHoldsAnIssueWithoutATimelineLength(t *testing.T) {
	for name, alter := range map[string]func(map[string]any){
		"no list":    func(node map[string]any) { delete(node, "all") },
		"null list":  func(node map[string]any) { node["all"] = nil },
		"no count":   func(node map[string]any) { node["all"] = map[string]any{} },
		"null count": func(node map[string]any) { node["all"] = map[string]any{"totalCount": nil} },
	} {
		s := newSnapshotForge(t, 120)
		s.issues[100].talk = 4100
		_, want, _ := s.board(true)
		s.alter = func(node map[string]any) {
			if node["number"] == 100 {
				alter(node)
			}
		}
		code, got, _ := s.board(false)
		if code != 0 || got != want || !strings.Contains(rowOf(got, 100), "the forge's history is incomplete") || s.asked["timeline"] != 40 {
			t.Errorf("%s: exit %d, %d pages, row %q; differs at %s", name, code, s.asked["timeline"], rowOf(got, 100), firstDifference(want, got))
		}
	}
}

// A failure is no limit because a request id or the name of the repository looks like one. A query that
// the forge did not finish is asked again for less, and any other failure leads to single reads.
// regression: class issueboard-read-ahead
func TestReadAheadTakesNoOtherFailureForALimit(t *testing.T) {
	s := newSnapshotForge(t, 240)
	_, want, _ := s.board(true)
	for _, kind := range []string{"trust", "comments", "labels"} {
		s.message = "Something went wrong while executing your query. Please include `C3F2:1AB4:429A3E:51B2C1:6954` when reporting this issue."
		s.fault = func(k string, _ []int) (int, map[int]string) {
			if k == kind && s.asked[kind] == 1 {
				return 502, nil
			}
			return 0, nil
		}
		if code, got, _ := s.board(false); code != 0 || got != want || s.asked[kind] < 3 || s.asked["timeline"]+s.asked["trust alone"]+s.asked["comments alone"] != 0 {
			t.Errorf("%s, a 502 with 429 in its id: exit %d, asked %v; differs at %s", kind, code, s.asked, firstDifference(want, got))
		}
		s.body = map[string]any{"data": map[string]any{"repository": nil}, "errors": []any{map[string]any{"type": "NOT_FOUND", "path": []any{"repository"},
			"message": "Could not resolve to a Repository with the name 'example-org/rate-limiter'."}}}
		s.fault = func(k string, _ []int) (int, map[int]string) {
			if k == kind {
				return 200, nil
			}
			return 0, nil
		}
		if code, got, _ := s.board(false); code != 0 || got != want {
			t.Errorf("%s, an error that names a repository: exit %d, asked %v; differs at %s", kind, code, s.asked, firstDifference(want, got))
		}
	}
}

// An issue that closes while the list is read hides no other from the board.
// regression: class open-walk
func TestBoardKeepsAnIssueWhenAnotherClosesMidList(t *testing.T) {
	for _, noAfter := range []bool{false, true} {
		s := newSnapshotForge(t, 250)
		s.noAfter = noAfter
		s.onAsk = func(kind string) {
			if s.asked["list"] == 2 && kind == "list" {
				s.open = slices.DeleteFunc(s.open, func(n int) bool { return n == 240 })
			}
		}
		if code, got, _ := s.board(false); code != 0 || rowOf(got, 150) == "" {
			t.Errorf("exit %d, without cursors %v: issue 150 is open and not on the board", code, noAfter)
		}
	}
}

// regression: class issueboard-read-ahead
func TestReadAheadShrinksAfterASlowAnswer(t *testing.T) {
	clock := time.Unix(0, 0)
	var sizes []int
	a := newReadAhead(40, func(ns []int) (map[int]*int, bool, error) {
		sizes = append(sizes, len(ns))
		clock = clock.Add(slowReadAhead + time.Second)
		return map[int]*int{ns[0]: &ns[0]}, true, nil
	})
	a.now = func() time.Time { return clock }
	for n := range 100 {
		a.numbers = append(a.numbers, n)
	}
	for n := range 100 {
		if v, err := a.take(n); err != nil || v != nil && *v != n {
			t.Fatal("an error, or the answer of another issue", n, v, err)
		}
	}
	if want := []int{40, 20, 10, 10, 10, 10}; !slices.Equal(sizes, want) {
		t.Errorf("asked for %v issues, want %v", sizes, want)
	}
}
