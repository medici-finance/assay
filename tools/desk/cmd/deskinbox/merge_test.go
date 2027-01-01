package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const mergeRoster = `ASSAY_BLESS_LOGIN=ada:2001
ASSAY_TRUSTED_LOGINS=ada:2001,ben:2003
ASSAY_TRUSTED_BOT_SLUGS=reviewer=example-reviewer:11,verifier=example-verifier:12,worker=example-worker:13
ASSAY_ALLOWED_REPOS=example-org/inner:ci:private,example-org/open:ci:public
ASSAY_HUMAN_LOGIN_MAP=alex:ada,bob:ben
`

type obj = map[string]any

// fakeGitHub answers the questions of merge.go and nothing else.
type fakeGitHub struct {
	t       *testing.T
	mu      sync.Mutex
	pulls   map[string]map[int]obj // by repository
	repo    map[string]obj
	objects map[string]any
	user    obj
	status  int                                // of /user
	put     func(n int) (int, string)          // the answer to a merge
	before  func(f *fakeGitHub, numbers []int) // runs before pull requests are read
	merges  []string
	reads   int
	page    int
	width   int            // of the terminal; 0 = wide enough for every line
	partial bool           // an answer that also names an error
	refuses string         // an answer that is only this message
	rest    map[string]any // the answers to other GETs, by path; an int is a status
	says    string         // the message of such an answer; "" = no
	asked   []string       // the repositories that a run is started with; nil = both
}

var pullAlias = regexp.MustCompile(`p(\d+):pullRequest`)

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if r.Header.Get("Authorization") != "Bearer his-login" {
		f.t.Errorf("%s %s without his login", r.Method, r.URL)
	}
	var merged int
	var owner, name string
	_, _ = fmt.Sscanf(strings.ReplaceAll(r.URL.Path, "/", " "), " repos %s %s pulls %d merge", &owner, &name, &merged)
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/user":
		reply(f.status, f.user)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/commits"):
		if q := r.URL.Query(); q.Get("sha") != "main" || q.Get("path") != "docs/orders" {
			f.t.Errorf("unexpected: %s", r.URL)
		}
		fallthrough
	case r.Method == http.MethodGet:
		answer, known := f.rest[r.URL.Path]
		_, _ = fmt.Sscanf(strings.ReplaceAll(r.URL.Path, "/", " "), " repos %s %s pulls %d", &owner, &name, &merged)
		if p := f.pulls[owner+"/"+name][merged]; p != nil && !known {
			answer, known = obj{"number": merged, "merged": p["merged"]}, true
		}
		if status, bad := answer.(int); bad || !known && !strings.HasSuffix(r.URL.Path, "/commits") {
			reply(cmp.Or(status, 404), obj{"message": cmp.Or(f.says, "no")})
			return
		} else if !known {
			answer = []obj{}
		}
		reply(200, answer)
	case r.Method == http.MethodPut && merged > 0 && strings.HasSuffix(r.URL.Path, "/merge"):
		body, _ := io.ReadAll(r.Body)
		f.merges = append(f.merges, fmt.Sprintf("%s/%s#%d %s", owner, name, merged, strings.TrimSpace(string(body))))
		status, text := http.StatusOK, `{"merged":true}`
		if f.put != nil {
			status, text = f.put(merged)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, text)
	case r.Method == http.MethodPost && r.URL.Path == "/graphql":
		var ask struct {
			Query     string
			Variables struct {
				Owner, Name, At string
				After           *string
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&ask)
		v, repo := ask.Variables, ask.Variables.Owner+"/"+ask.Variables.Name
		pulls := f.pulls[repo]
		fail := func(text string) { reply(200, obj{"data": obj{"repository": nil}, "errors": []obj{{"message": text}}}) }
		switch {
		case f.refuses != "":
			reply(200, obj{"message": f.refuses})
		case !strings.HasPrefix(ask.Query, "query("):
			f.t.Errorf("not a question: %s", ask.Query)
		case pulls == nil:
			fail("Could not resolve to a Repository")
		case v.At != "":
			reply(200, obj{"data": obj{"repository": obj{"object": f.objects[v.At]}}})
		case strings.Contains(ask.Query, "pullRequests(states:OPEN"):
			var nodes []obj
			for _, n := range slices.Sorted(func(yield func(int) bool) {
				for n := range pulls {
					if !yield(n) {
						return
					}
				}
			}) {
				nodes = append(nodes, obj{"number": n, "isDraft": pulls[n]["isDraft"]})
			}
			from := 0
			if v.After != nil {
				from, _ = strconv.Atoi(*v.After)
			}
			to := min(from+f.page, len(nodes))
			reply(200, obj{"data": obj{"repository": obj{"pullRequests": obj{"nodes": nodes[from:to],
				"pageInfo": obj{"hasNextPage": to < len(nodes), "endCursor": strconv.Itoa(to)}}}}})
		default:
			f.reads++
			var numbers []int
			for _, m := range pullAlias.FindAllStringSubmatch(ask.Query, -1) {
				n, _ := strconv.Atoi(m[1])
				numbers = append(numbers, n)
			}
			if f.before != nil {
				f.before(f, numbers)
			}
			out := obj{"mergeCommitAllowed": true, "defaultBranchRef": obj{"name": "main"}, "surfaces": obj{"text": "# places\ngates/**\n**/*.sh\n"}}
			for k, val := range f.repo[repo] {
				out[k] = val
			}
			for _, n := range numbers {
				if pulls[n]["broken"] != nil {
					fail("Something went wrong")
					return
				}
				out[fmt.Sprintf("p%d", n)] = pulls[n]
			}
			answer := obj{"data": obj{"repository": out}}
			if f.partial {
				answer["errors"] = []obj{{"message": "Something went wrong", "path": []string{"repository", "surfaces"}}}
			}
			reply(200, answer)
		}
	default:
		f.t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		reply(500, obj{})
	}
}

const head1, head2 = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"

func app(name string) obj { return obj{"login": name, "typename": "Bot"} }
func human(name string, id int) obj {
	return obj{"login": name, "typename": "User", "databaseId": id}
}
func review(by obj, state, commit, body, at string) obj {
	return obj{"author": by, "state": state, "commit": obj{"oid": commit}, "body": body, "submittedAt": at}
}
func nodes(of ...obj) obj { return obj{"pageInfo": obj{"hasNextPage": false}, "nodes": of} }

// closes are the issues that GitHub links to a pull request.
func closes(items ...string) obj {
	of := []obj{}
	for _, item := range items {
		repo, n, _ := strings.Cut(item, "#")
		number, _ := strconv.Atoi(n)
		of = append(of, obj{"number": number, "repository": obj{"nameWithOwner": repo}})
	}
	return obj{"totalCount": len(of), "nodes": of}
}
func more(of ...obj) obj           { return obj{"pageInfo": obj{"hasNextPage": true}, "nodes": of} }
func file(path, change string) obj { return obj{"path": path, "changeType": change} }
func checks(total int, of ...obj) obj {
	return obj{"nodes": []obj{{"commit": obj{"oid": head1, "committedDate": "2026-01-02T00:00:00Z",
		"statusCheckRollup": obj{"contexts": obj{"totalCount": total, "nodes": of}}}}}}
}
func suite(app, status, conclusion string, runs int) obj {
	return obj{"app": obj{"slug": app}, "status": status, "conclusion": conclusion, "checkRuns": obj{"totalCount": runs}}
}
func suites(total int, of ...obj) obj {
	c := checks(1, ran("build", "COMPLETED", "SUCCESS"))
	c["nodes"].([]obj)[0]["commit"].(obj)["checkSuites"] = obj{"totalCount": total, "nodes": of}
	return c
}
func ran(name, status, conclusion string) obj {
	return obj{"typename": "CheckRun", "name": name, "status": status, "conclusion": conclusion, "completedAt": "2026-01-02T01:00:00Z"}
}

var approval = review(app("example-reviewer"), "APPROVED", head1, "Verdict: approve", "2026-01-03T00:00:00Z")
var secured = review(app("example-reviewer"), "COMMENTED", head1, "Security-Review: pass", "2026-01-03T00:00:00Z")

// good is a pull request that may be merged and has no mark.
func good(n int, change ...obj) obj {
	p := obj{
		"number": n, "title": fmt.Sprintf("Change %d", n), "body": "Issue: #5", "state": "OPEN", "isDraft": false,
		"createdAt": fmt.Sprintf("2026-01-01T00:00:%02dZ", n%60), "isCrossRepository": false,
		"baseRefName": "main", "headRefName": "work", "headRefOid": head1,
		"mergeable": "MERGEABLE", "mergeStateStatus": "CLEAN", "additions": 5, "deletions": 5, "changedFiles": 1,
		"author": app("example-worker"), "labels": nodes(), "reviews": nodes(approval), "closes": closes(),
		"files":   nodes(file("app/main.go", "MODIFIED")),
		"commits": checks(1, ran("build", "COMPLETED", "SUCCESS")),
	}
	for _, c := range change {
		for k, v := range c {
			p[k] = v
		}
	}
	return p
}

func mergeWorld(t *testing.T, pulls ...obj) (*fakeGitHub, func(typed string) (int, string)) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DESK_ROOTS", "")
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(mergeRoster), 0o600); err != nil {
		t.Fatal(err)
	}
	deskkit.ReloadConfig()
	f := &fakeGitHub{t: t, status: 200, page: 100, user: obj{"login": "ada", "id": 2001, "type": "User"},
		pulls: map[string]map[int]obj{"example-org/inner": {}, "example-org/open": {}}, repo: map[string]obj{}, objects: map[string]any{}, rest: map[string]any{}}
	for _, p := range pulls {
		f.pulls["example-org/inner"][p["number"].(int)] = p
	}
	server := httptest.NewServer(f)
	was := forgeAPIBase
	forgeAPIBase = server.URL
	t.Cleanup(func() { server.Close(); forgeAPIBase = was; deskkit.ReloadConfig() })
	return f, func(typed string) (int, string) {
		var out bytes.Buffer
		m := &merger{token: "his-login", in: bufio.NewReader(strings.NewReader(typed)), out: &out, terminal: true, width: 240, pause: func(time.Duration) {}}
		if f.width > 0 {
			m.width = f.width
		}
		repos := f.asked
		if repos == nil {
			repos = []string{"example-org/inner", "example-org/open"}
		}
		code := m.run(repos)
		text := out.String()
		if strings.ContainsFunc(text, func(r rune) bool { return r != '\n' && unicode.In(r, unicode.Cc, unicode.Cf) }) {
			t.Errorf("not safe to print: %q", text)
		}
		return code, text
	}
}

// waits says whether the first pull request is named among what waits for why.
func waits(out, why string) bool {
	return strings.Contains(out, "\n  1 "+why+map[bool]string{true: "\n", false: ": example-org/inner#1\n"}[why == whyDraft])
}

func TestMergeListsOnlyWhatIsReady(t *testing.T) {
	outsider := review(human("ben", 2003), "APPROVED", head1, "", "2026-01-03T00:00:00Z")
	for name, c := range map[string]struct {
		change obj
		why    string // "" is ready
	}{
		"ready":                                 {obj{}, ""},
		"skipped check":                         {obj{"commits": checks(2, ran("build", "COMPLETED", "SUCCESS"), ran("docs", "COMPLETED", "SKIPPED"))}, ""},
		"draft":                                 {obj{"isDraft": true}, whyDraft},
		"closed since":                          {obj{"state": "MERGED"}, "closed or already merged"},
		"no review":                             {obj{"reviews": nodes()}, "not approved at the current commit"},
		"approved earlier":                      {obj{"reviews": nodes(review(app("example-reviewer"), "APPROVED", head2, "", "2026-01-03T00:00:00Z"))}, "not approved at the current commit"},
		"review older than commit":              {obj{"reviews": nodes(review(app("example-reviewer"), "APPROVED", head1, "", "2026-01-01T00:00:00Z"))}, "not approved at the current commit"},
		"listed name, no number":                {obj{"reviews": nodes(review(human("ben", 0), "APPROVED", head1, "", "2026-01-03T00:00:00Z"))}, "not approved at the current commit"},
		"risky brief without security review":   {obj{"body": "Brief: a/01"}, "without a passed security review of the current commit"},
		"security pass taken back":              {obj{"files": nodes(file("secrets/a.txt", "ADDED")), "reviews": nodes(review(app("example-reviewer"), "DISMISSED", head1, "Security-Review: pass", "2026-01-03T00:00:00Z"), approval)}, "without a passed security review of the current commit"},
		"state unsettled":                       {obj{"mergeStateStatus": "UNKNOWN"}, whyUnsettled},
		"another app":                           {obj{"reviews": nodes(review(app("example-worker2"), "APPROVED", head1, "", "2026-01-03T00:00:00Z"))}, "not approved at the current commit"},
		"person named like the app":             {obj{"reviews": nodes(review(human("example-reviewer", 9), "APPROVED", head1, "", "2026-01-03T00:00:00Z"))}, "not approved at the current commit"},
		"unlisted person":                       {obj{"reviews": nodes(review(human("eve", 7), "APPROVED", head1, "", "2026-01-03T00:00:00Z"))}, "not approved at the current commit"},
		"listed name, other number":             {obj{"reviews": nodes(review(human("ben", 7), "APPROVED", head1, "", "2026-01-03T00:00:00Z"))}, "not approved at the current commit"},
		"own approval":                          {obj{"author": human("ben", 2003), "reviews": nodes(outsider)}, "not approved at the current commit"},
		"dismissed":                             {obj{"reviews": nodes(review(app("example-reviewer"), "DISMISSED", head1, "", "2026-01-03T00:00:00Z"))}, "not approved at the current commit"},
		"only the security review":              {obj{"reviews": nodes(review(app("example-reviewer"), "APPROVED", head1, "Security-Review: pass", "2026-01-03T00:00:00Z"))}, "not approved at the current commit"},
		"asked by a person":                     {obj{"reviews": nodes(review(human("eve", 7), "CHANGES_REQUESTED", head2, "", "2026-01-02T00:00:00Z"), approval)}, "with a request for changes"},
		"asked, then approved the same commit":  {obj{"reviews": nodes(review(app("example-reviewer"), "CHANGES_REQUESTED", head1, "", "2026-01-02T12:00:00Z"), approval)}, "with a request for changes"},
		"asked, then a new commit":              {obj{"reviews": nodes(review(app("example-reviewer"), "CHANGES_REQUESTED", head2, "", "2026-01-01T12:00:00Z"), approval)}, ""},
		"security failed on an older commit":    {obj{"reviews": nodes(review(app("example-reviewer"), "COMMENTED", head2, "Security-Review: fail", "2026-01-01T12:00:00Z"), approval)}, "stopped by the security review"},
		"security failed, then passed":          {obj{"reviews": nodes(review(app("example-reviewer"), "COMMENTED", head2, "Security-Review: fail", "2026-01-01T12:00:00Z"), secured, approval)}, ""},
		"risky path without security review":    {obj{"files": nodes(file("secrets/a.txt", "ADDED"))}, "without a passed security review of the current commit"},
		"security passed by another":            {obj{"files": nodes(file("secrets/a.txt", "ADDED")), "reviews": nodes(review(human("eve", 7), "COMMENTED", head1, "Security-Review: pass", "2026-01-03T00:00:00Z"), approval)}, "without a passed security review of the current commit"},
		"risky path with an older pass":         {obj{"files": nodes(file("secrets/a.txt", "ADDED")), "reviews": nodes(review(app("example-reviewer"), "COMMENTED", head2, "Security-Review: pass", "2026-01-03T00:00:00Z"), approval)}, "without a passed security review of the current commit"},
		"surface label without security review": {obj{"labels": nodes(obj{"name": "surface:core"})}, "without a passed security review of the current commit"},
		"app without a trailer":                 {obj{"body": "text"}, "without a passed security review of the current commit"},
		"claims to write a brief only":          {obj{"body": "Authors: thing/01"}, "without a passed security review of the current commit"},
		"unread brief":                          {obj{"body": "Brief: thing/01"}, "without a passed security review of the current commit"},
		"files not whole":                       {obj{"files": more(file("app/main.go", "MODIFIED"))}, "without a passed security review of the current commit"},
		"fewer files than changed":              {obj{"changedFiles": 2}, "without a passed security review of the current commit"},
		"decision label without its text":       {obj{"labels": nodes(obj{"name": "desk-decided"})}, "with a decision that is not written down properly"},
		"failed check":                          {obj{"commits": checks(2, ran("build", "COMPLETED", "SUCCESS"), ran("extra", "COMPLETED", "FAILURE"))}, "with a failed or missing check"},
		"running check":                         {obj{"commits": checks(2, ran("build", "COMPLETED", "SUCCESS"), ran("extra", "IN_PROGRESS", ""))}, "with checks still running"},
		"pending status":                        {obj{"commits": checks(2, ran("build", "COMPLETED", "SUCCESS"), obj{"typename": "StatusContext", "context": "x", "state": "PENDING"})}, "with checks still running"},
		"suite that never ran":                  {obj{"commits": suites(2, suite("ci", "COMPLETED", "SUCCESS", 1), suite("ci", "QUEUED", "", 0))}, "with checks that never finished or never started"},
		"suite of a silent app":                 {obj{"commits": suites(2, suite("ci", "COMPLETED", "SUCCESS", 1), suite("other", "QUEUED", "", 0))}, ""},
		"more suites than told":                 {obj{"commits": suites(2, suite("ci", "COMPLETED", "SUCCESS", 1))}, whyUnread},
		"more checks than told":                 {obj{"commits": checks(101, ran("build", "COMPLETED", "SUCCESS"))}, whyUnread},
		"no check":                              {obj{"commits": checks(0)}, "with a failed or missing check"},
		"checks of another commit":              {obj{"headRefOid": head2}, whyUnread},
		"no commit named": {obj{"headRefOid": "", "reviews": nodes(review(app("example-reviewer"), "APPROVED", "", "", "2026-01-03T00:00:00Z")),
			"commits": obj{"nodes": []obj{{"commit": obj{"committedDate": "2026-01-02T00:00:00Z", "statusCheckRollup": obj{"contexts": obj{"totalCount": 1, "nodes": []obj{ran("build", "COMPLETED", "SUCCESS")}}}}}}}}, whyUnread},
		"reviews not whole":        {obj{"reviews": more(approval)}, whyUnread},
		"labels not whole":         {obj{"labels": more()}, whyUnread},
		"conflict":                 {obj{"mergeable": "CONFLICTING", "mergeStateStatus": "DIRTY"}, "in conflict with the main branch"},
		"stopped by a branch rule": {obj{"mergeStateStatus": "BLOCKED"}, "stopped by a rule of the repository"},
		"behind":                   {obj{"mergeStateStatus": "BEHIND"}, "stopped by a rule of the repository"},
		"unsettled":                {obj{"mergeable": "UNKNOWN", "mergeStateStatus": "UNKNOWN"}, whyUnsettled},
		"on another branch":        {obj{"baseRefName": "other"}, "built on the branch of another pull request"},
		"held by its description":  {obj{"body": "Issue: #5\n\nHold-until: #77"}, "waiting for the pull request that its description names"},
		"unreadable":               {obj{"broken": true}, whyUnread},
	} {
		t.Run(name, func(t *testing.T) {
			f, run := mergeWorld(t, good(1, c.change))
			f.objects["HEAD:docs/streams/a"] = obj{"entries": []obj{{"name": "brief-01-x.md"}}}
			f.objects["HEAD:docs/streams/a/brief-01-x.md"] = obj{"text": "---\ngate: human\n---\n"}
			_, out := run("\n")
			if ready := strings.Contains(out, "#1 "); ready != (c.why == "") {
				t.Fatalf("in the list: %v\n%s", ready, out)
			}
			if c.why != "" && !waits(out, c.why) {
				t.Fatalf("want %q\n%s", c.why, out)
			}
		})
	}
}

// What deskflip releases is in the list, and what it does not release is not: a request for changes at the
// commit itself is answered in three ways only. A person's approval alone does not count as the desk's.
func TestMergeFollowsTheReviewDesk(t *testing.T) {
	const early, late = "2026-01-02T00:30:00Z", "2026-01-03T00:00:00Z"
	const before, after = "Issue: #5\n\nIt adds a list.", "Issue: #5\n\nIt adds a check."
	desk := func(state, body, at string) obj { return review(app("example-reviewer"), state, head1, body, at) }
	person := review(human("ben", 2003), "APPROVED", head1, "", late)
	build := ran("build", "COMPLETED", "SUCCESS")
	build["databaseId"] = 41234567890
	onText := "Blocked-On-Body: f-1 " + deskkit.PRBodyDigest(before)
	reread := "Body-Reread-Digest: " + deskkit.PRBodyDigest(after)
	resolved := "Resolved-Body-Finding: f-1\n" + reread + "\nCI-Green-At: " + head1
	const asked, unmarked = "with a request for changes", ""
	const byPerson = "is approved by a person, not by the review desk"
	for name, c := range map[string]struct {
		edited  string
		reviews []obj
		why     string // "" is ready
		mark    string
	}{
		"asked for a check, and it passed":       {"", []obj{desk("CHANGES_REQUESTED", "Blocked-On-Check: build", early), desk("APPROVED", "Cleared-Check-Run: 41234567890", late)}, "", unmarked},
		"asked for a check, another run":         {"", []obj{desk("CHANGES_REQUESTED", "Blocked-On-Check: build", early), desk("APPROVED", "Cleared-Check-Run: 4", late)}, asked, ""},
		"asked for a text, and it was mended":    {"2026-01-02T12:00:00Z", []obj{desk("CHANGES_REQUESTED", onText, early), desk("APPROVED", resolved, late)}, "", unmarked},
		"asked for a text, and nobody mended it": {"", []obj{desk("CHANGES_REQUESTED", onText, early), desk("APPROVED", resolved, late)}, asked, ""},
		"security failed on the text, then passed": {"2026-01-02T12:00:00Z", []obj{desk("CHANGES_REQUESTED", "Security-Review: fail\n"+onText, early),
			desk("COMMENTED", "Security-Review: pass\n"+reread, late), desk("APPROVED", "", late)}, "", unmarked},
		"the same, approved in between": {"2026-01-02T12:00:00Z", []obj{desk("CHANGES_REQUESTED", "Security-Review: fail\n"+onText, early),
			desk("APPROVED", "", early), desk("COMMENTED", "Security-Review: pass\n"+reread, late)}, "", unmarked},
		"the same, approved only before": {"2026-01-02T12:00:00Z", []obj{desk("APPROVED", "", early), desk("CHANGES_REQUESTED", "Security-Review: fail\n"+onText, early),
			desk("COMMENTED", "Security-Review: pass\n"+reread, late)}, asked, ""}, // GitHub still counts it
		"only a person":                        {"", []obj{person}, "", byPerson},
		"the desk earlier, a person now":       {"", []obj{review(app("example-reviewer"), "APPROVED", head2, "", late), person}, "", byPerson},
		"a person and the security review":     {"", []obj{secured, person}, "", byPerson},
		"a person, for an earlier commit":      {"", []obj{review(human("ben", 2003), "APPROVED", head2, "", late)}, "not approved at the current commit", ""},
		"a person, before the commit":          {"", []obj{review(human("ben", 2003), "APPROVED", head1, "", "2026-01-01T00:00:00Z")}, "not approved at the current commit", ""},
		"both":                                 {"", []obj{approval, person}, "", unmarked},
		"a person, against the desk":           {"", []obj{desk("CHANGES_REQUESTED", "", early), person}, asked, ""},
		"a person, after a taken back request": {"", []obj{desk("DISMISSED", "", early), person}, "", byPerson},
		"nobody, approving":                    {"", []obj{review(nil, "APPROVED", head1, "", late)}, "not approved at the current commit", ""},
		"nobody, asking for changes":           {"", []obj{approval, review(nil, "CHANGES_REQUESTED", head1, "", late)}, "", unmarked},
		"nobody, approving against the desk":   {"", []obj{desk("CHANGES_REQUESTED", "", early), review(nil, "APPROVED", head1, "", late)}, asked, ""},
	} {
		t.Run(name, func(t *testing.T) {
			f, run := mergeWorld(t, good(1, obj{"body": after, "lastEditedAt": c.edited, "reviews": nodes(c.reviews...), "commits": checks(1, build)}))
			_, out := run("all\ny\n")
			if c.why != "" {
				if !waits(out, c.why) {
					t.Errorf("want %q\n%s", c.why, out)
				}
			} else if merged := len(f.merges) == 1; merged != (c.mark == "") || !strings.Contains(out, "#1 ") || c.mark != "" && !strings.Contains(out, "! "+c.mark+"\n") {
				t.Errorf("want mark %q\n%s", c.mark, out)
			}
		})
	}
}

func TestMergeNeedsAKnownReviewer(t *testing.T) {
	f, run := mergeWorld(t, good(1))
	roster := filepath.Join(os.Getenv("HOME"), ".config", "assay", "roster.env")
	if err := os.WriteFile(roster, []byte(strings.Replace(mergeRoster, "reviewer=example-reviewer:11,", "", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	deskkit.ReloadConfig()
	if code, out := run("1\ny\n"); len(f.merges) != 0 || code != deskkit.ExitUnverifiable || !waits(out, whyUnread) {
		t.Errorf("exit %d, %v\n%s", code, f.merges, out)
	}
}

func TestMergeTrustsNoAnswerWithAnError(t *testing.T) {
	f, run := mergeWorld(t, good(1))
	f.partial = true
	if _, out := run("\n"); strings.Contains(out, "#1 ") || !waits(out, whyUnread) {
		t.Error(out)
	}
}

func TestMergeSaysWhyGitHubRefuses(t *testing.T) {
	f, run := mergeWorld(t, good(1))
	f.refuses = "You have exceeded a secondary rate limit."
	if code, out := run("\n"); code != deskkit.ExitUnverifiable || !strings.Contains(out, "secondary rate limit") || strings.Contains(out, "cannot see it") {
		t.Error(code, out)
	}
}

func TestMergeRepositoryRules(t *testing.T) {
	f, run := mergeWorld(t, good(1))
	f.repo["example-org/inner"] = obj{"mergeCommitAllowed": false}
	if _, out := run("\n"); !strings.Contains(out, "1 in a repository that takes no merge commits") {
		t.Error(out)
	}
	// A public repository always asks for the security review.
	f.pulls["example-org/open"][2] = good(2)
	f.pulls["example-org/open"][3] = good(3, obj{"reviews": nodes(approval, secured)})
	if _, out := run("\n"); strings.Contains(out, "#2 ") || !strings.Contains(out, "#3 ") {
		t.Error(out)
	}
}

func TestMergeHoldEndsWithTheNamedOne(t *testing.T) {
	f, run := mergeWorld(t, good(1, obj{"body": "Issue: #5\n\nHold-until: #7"}), good(7, obj{"state": "MERGED", "merged": true, "isDraft": true}))
	if _, out := run("\n"); !strings.Contains(out, "#1 ") {
		t.Error(out)
	}
	f.pulls["example-org/inner"][7]["merged"] = false
	if _, out := run("\n"); strings.Contains(out, "#1 ") {
		t.Error(out)
	}
}

func TestMergeReadsEverything(t *testing.T) {
	var all []obj
	for n := 1; n <= 30; n++ {
		all = append(all, good(n))
	}
	all[4]["broken"] = true
	f, run := mergeWorld(t, all...)
	f.page = 7
	asked := 0
	f.before = func(f *fakeGitHub, numbers []int) { // GitHub knows about conflicts only when asked again
		if slices.Contains(numbers, 9) {
			asked++
			f.pulls["example-org/inner"][9]["mergeable"] = map[bool]string{true: "UNKNOWN", false: "MERGEABLE"}[asked < 3]
		}
	}
	code, out := run("\n")
	if n := strings.Count(out, "Change "); n != 29 || !strings.Contains(out, "\n  1 "+whyUnread+": example-org/inner#5\n") || code != deskkit.ExitUnverifiable {
		t.Errorf("exit %d, %d in the list\n%s", code, n, out)
	}
	f.page = 0 // a list that never gets further
	if code, out = run("\n"); code != deskkit.ExitUnverifiable || !strings.Contains(out, "its list could not be read to the end") {
		t.Errorf("exit %d\n%s", code, out)
	}
	f.page = 100
	delete(f.pulls["example-org/inner"], 5)
	delete(f.pulls, "example-org/open")
	code, out = run("\n")
	if code != deskkit.ExitUnverifiable || !strings.Contains(out, "Could not be read: example-org/open") || !strings.Contains(out, "#1 ") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestMergeMarks(t *testing.T) {
	security := nodes(approval, secured)
	for name, c := range map[string]struct {
		change obj
		mark   string
	}{
		"plain":                   {obj{}, ""},
		"workflow":                {obj{"files": nodes(file(".github/workflows/a.yml", "MODIFIED"))}, "changes workflows"},
		"staged":                  {obj{"files": nodes(file(".github/workflows-staged/a.yml", "MODIFIED"))}, "changes workflows"},
		"rules":                   {obj{"files": nodes(file("AGENTS.md", "MODIFIED"))}, "changes the rules or skills of the agents"},
		"orders":                  {obj{"files": nodes(file("docs/orders/a.yaml", "ADDED"))}, "changes the rules or skills of the agents"},
		"gate":                    {obj{"files": nodes(file("gates/a.go", "MODIFIED"))}, "changes a place that the repository protects"},
		"gate at any depth":       {obj{"files": nodes(file("docs/x/a.sh", "ADDED"))}, "changes a place that the repository protects"},
		"general risk path":       {obj{"files": nodes(file("secrets/a.txt", "ADDED"))}, "changes a place that the repository protects"},
		"list in the clone":       {obj{"files": nodes(file("later/a.go", "ADDED"))}, "changes a place that the repository protects"},
		"the list itself":         {obj{"files": nodes(file(".assay-surfaces", "MODIFIED"))}, "changes the rules or skills of the agents"},
		"staged elsewhere":        {obj{"files": nodes(file("ci/staged-workflows/a.yml", "MODIFIED"))}, "changes workflows"},
		"move":                    {obj{"files": nodes(file("app/b.go", "RENAMED"))}, "moves files, or changes more than could be read"},
		"label":                   {obj{"labels": nodes(obj{"name": "Risk:Funds"})}, "has the label risk:funds"},
		"queue label":             {obj{"labels": nodes(obj{"name": "authorization-needed"})}, "has the label authorization-needed"},
		"decision":                {obj{"title": "[HUMAN GATE] x"}, "is marked as a person's decision"},
		"fork":                    {obj{"isCrossRepository": true}, "comes from outside"},
		"stranger":                {obj{"author": human("eve", 7)}, "comes from outside"},
		"large":                   {obj{"additions": 996}, "is very large (1001 lines)"},
		"brief not there":         {obj{"body": "Brief: thing/01"}, "belongs to a brief that could not be read"},
		"brief cut short":         {obj{"body": "Brief: a/04"}, "belongs to a brief that could not be read"},
		"its brief has a risk":    {obj{"body": "Brief: a/01"}, "belongs to a brief with a risk mark"},
		"its brief has none":      {obj{"body": "Brief: a/02"}, ""},
		"new brief, risk":         {obj{"files": nodes(file("docs/streams/a/brief-01-x.md", "ADDED"))}, "adds a brief with a risk mark"},
		"new brief, no risk":      {obj{"files": nodes(file("docs/streams/a/brief-02-x.md", "ADDED"))}, ""},
		"new brief, no header":    {obj{"files": nodes(file("docs/streams/a/brief-05-x.md", "ADDED"))}, "adds a brief that could not be read"},
		"new brief, unread":       {obj{"files": nodes(file("docs/streams/a/brief-03-x.md", "ADDED"))}, "adds a brief that could not be read"},
		"changed brief":           {obj{"files": nodes(file("docs/streams/a/brief-02-x.md", "MODIFIED"))}, "changes or deletes a brief"},
		"deleted brief":           {obj{"files": nodes(file("docs/streams/a/brief-02-x.md", "DELETED"))}, "changes or deletes a brief"},
		"verifier changes brief":  {obj{"author": app("example-verifier"), "files": nodes(file("docs/streams/a/brief-01-x.md", "MODIFIED"))}, "changes or deletes a brief"},
		"record and brief":        {obj{"author": app("example-verifier"), "changedFiles": 2, "files": nodes(file("docs/streams/a/records/01/x.json", "ADDED"), file("docs/streams/a/brief-01-x.md", "DELETED"))}, "changes or deletes a brief"},
		"record of a run":         {obj{"author": app("example-verifier"), "body": "Brief: thing/01", "files": nodes(file("docs/streams/a/records/01/x.json", "ADDED"))}, ""},
		"record by somebody else": {obj{"body": "Brief: thing/01", "files": nodes(file("docs/streams/a/records/01/x.json", "ADDED"))}, "belongs to a brief that could not be read"},
		"changed record":          {obj{"author": app("example-verifier"), "files": nodes(file("docs/streams/a/records/01/x.json", "MODIFIED"))}, "changes the record of a run"},
		"record with more":        {obj{"author": app("example-verifier"), "body": "Brief: thing/01", "changedFiles": 2, "files": nodes(file("docs/streams/a/records/01/x.json", "ADDED"), file("app/a.go", "ADDED"))}, "belongs to a brief that could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			f, run := mergeWorld(t, good(1, obj{"reviews": security}, c.change))
			brief := "---\ngate: %s\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n---\n"
			f.objects[head1+":docs/streams/a/brief-01-x.md"] = obj{"text": fmt.Sprintf(brief, "human")}
			f.objects[head1+":docs/streams/a/brief-02-x.md"] = obj{"text": fmt.Sprintf(brief, "model")}
			f.objects[head1+":docs/streams/a/brief-05-x.md"] = obj{"text": "gate: model\n"}
			f.objects["HEAD:docs/streams/a"] = obj{"entries": []obj{{"name": "README.md"}, {"name": "brief-01-x.md"}, {"name": "brief-02-x.md"}, {"name": "brief-04-x.md"}}}
			f.objects["HEAD:docs/streams/a/brief-01-x.md"] = f.objects[head1+":docs/streams/a/brief-01-x.md"]
			f.objects["HEAD:docs/streams/a/brief-02-x.md"] = f.objects[head1+":docs/streams/a/brief-02-x.md"]
			f.objects["HEAD:docs/streams/a/brief-04-x.md"] = obj{"text": fmt.Sprintf(brief, "model"), "isTruncated": true}
			// The clone on this machine calls every brief harmless. Only its list of places counts, on top.
			clone := t.TempDir()
			for name, text := range map[string]string{".assay-surfaces": "later/**\n", "docs/streams/a/brief-01-x.md": fmt.Sprintf(brief, "model"), "docs/streams/thing/brief-01-x.md": fmt.Sprintf(brief, "model")} {
				_ = os.MkdirAll(filepath.Join(clone, filepath.Dir(name)), 0o755)
				if err := os.WriteFile(filepath.Join(clone, name), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "first"}, {"update-ref", "refs/remotes/origin/main", "HEAD"}} {
				if out, err := exec.Command("git", append([]string{"-C", clone, "-c", "user.name=t", "-c", "user.email=t@example.org"}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
			}
			t.Setenv("DESK_ROOTS", "example-org/inner="+clone)
			_, out := run("all\ny\n")
			if c.mark == "" {
				if len(f.merges) != 1 || strings.Contains(out, "  ! ") {
					t.Fatalf("no mark expected\n%s", out)
				}
				return
			}
			if !strings.Contains(out, "  ! ") || !strings.Contains(out, c.mark) {
				t.Fatalf("want mark %q\n%s", c.mark, out)
			}
			if len(f.merges) != 0 || !strings.Contains(out, "names none") {
				t.Fatalf("`all` took a marked one: %v\n%s", f.merges, out)
			}
			if _, out = run("1\ny\n"); len(f.merges) != 1 {
				t.Fatalf("named, and still not merged\n%s", out)
			}
		})
	}
}

func TestMergeChoice(t *testing.T) {
	var ready []*mergePull
	for n := 1; n <= 9; n++ {
		ready = append(ready, &mergePull{Number: 100 + n, number: n})
	}
	ready = append(ready, &mergePull{Number: 110, number: 10, marks: []string{"unread"}, single: true})
	ready[4].marks = []string{"risky"}
	for typed, want := range map[string]string{
		"all": "1 2 3 4 6 7 8 9", "all except 3 7": "1 2 4 6 8 9", "ALL except 3, 7 and 8": "1 2 4 6 9", "all 5 except 1": "2 3 4 5 6 7 8 9",
		"1 4 6-9": "1 4 6 7 8 9", "1-4 except 2-3": "1 4", "5": "5", "all except 4-6": "1 2 3 7 8 9", "except 3": "", "1 except 1": "",
		"4-6": "error", "11": "error", "0": "error", "x": "error", "all except all": "error", "7-6": "error", "-1": "error", "alle": "error", "1-99": "error",
		"everything": "1 2 3 4 5 6 7 8 9", "Everything except 3 7": "1 2 4 5 6 8 9", "everything 10 except 1-8": "9 10", "9-10": "error",
		"everything except everything": "error", "everythings": "error",
	} {
		chosen, err := choose(ready, typed)
		var got []string
		for _, p := range chosen {
			got = append(got, strconv.Itoa(p.number))
		}
		is := strings.Join(got, " ")
		if err != nil {
			is = "error"
		}
		if is != want {
			t.Errorf("%q: got %q, want %q", typed, is, want)
		}
	}
}

func TestMergeNeedsHisWord(t *testing.T) {
	f, run := mergeWorld(t, good(1), good(2), good(3))
	for _, typed := range []string{"", "\n", "all", "all\n", "all\n\n", "all\nn\n", "all\nyes", "all\nmaybe\n", "x\n\n", "all except 1-3\n\n"} {
		if code, out := run(typed); code != 0 || len(f.merges) != 0 || !strings.Contains(out, "Nothing merged.") {
			t.Fatalf("%q: exit %d, merged %v\n%s", typed, code, f.merges, out)
		}
	}
	code, out := run("99\nall except 2\ny\n")
	want := `{"merge_method":"merge","sha":"` + head1 + `"}`
	if code != 0 || !slices.Equal(f.merges, []string{"example-org/inner#1 " + want, "example-org/inner#3 " + want}) {
		t.Fatalf("exit %d, merged %v\n%s", code, f.merges, out)
	}
	if !strings.Contains(out, "Merge 2 of 3, 0 of them marked with !? [y/N]") || !strings.Contains(out, "Merged: 2. Left out: 0.") {
		t.Error(out)
	}
}

func TestMergeEverything(t *testing.T) {
	workflow := obj{"title": "Change the checks", "files": nodes(file(".github/workflows/a.yml", "MODIFIED")), "reviews": nodes(approval, secured)}
	pulls := []obj{
		good(1), good(2, workflow),
		good(3, obj{"reviews": nodes(review(human("ben", 2003), "APPROVED", head1, "", "2026-01-03T00:00:00Z"))}),
		good(4, obj{"files": nodes(file("app/b.go", "RENAMED")), "reviews": nodes(approval, secured)}),
		good(5, obj{"files": nodes(file("docs/streams/a/brief-03-x.md", "ADDED")), "reviews": nodes(approval, secured)}),
		good(6, obj{"body": "Brief: thing/01", "reviews": nodes(approval, secured)}),
		good(7, workflow, obj{"files": more(file(".github/workflows/a.yml", "MODIFIED"))}),
	}
	// A count that does not fit, or the answer that is enough for the others, merges nothing.
	for _, typed := range []string{"", "\n", "y\n", "yes\n", "everything\n", "1\n", "3\n", "2"} {
		f, run := mergeWorld(t, pulls...)
		if _, out := run("Everything\n" + typed); len(f.merges) != 0 || !strings.Contains(out, "Nothing merged.") {
			t.Errorf("%q: %v\n%s", typed, f.merges, out)
		}
	}
	f, run := mergeWorld(t, pulls...)
	_, out := run("everything\n2\n")
	if len(f.merges) != 2 || !strings.HasPrefix(f.merges[0], "example-org/inner#1 ") || !strings.HasPrefix(f.merges[1], "example-org/inner#2 ") {
		t.Fatalf("%v\n%s", f.merges, out)
	}
	_, second, _ := strings.Cut(out, "Enter alone merges nothing: ")
	second, _, _ = strings.Cut(second, "Type 2 to merge these 2 of 7, 1 of them marked with !: ")
	for _, want := range []string{"example-org/inner#1, example-org/inner#2\n", "its own number: 1 3 4 5 7\n", "#2      Change the checks\n", " ! changes workflows\n"} {
		if !strings.Contains(second, want) {
			t.Errorf("want %q before the second question\n%s", want, out)
		}
	}
	if strings.Contains(second, "Change 1") {
		t.Errorf("one without a mark is named twice\n%s", out)
	}
	f, run = mergeWorld(t, pulls...)
	if _, out = run("everything 3 except 2\n2\n"); len(f.merges) != 2 || !strings.HasPrefix(f.merges[0], "example-org/inner#3 ") || !strings.Contains(out, "its own number: 1 4 5 7\n") {
		t.Errorf("%v\n%s", f.merges, out)
	}
	f, run = mergeWorld(t, good(1), good(2))
	f.repo["example-org/inner"] = obj{"surfaces": nil}
	f.put = func(int) (int, string) {
		f.repo["example-org/inner"] = obj{"surfaces": obj{"text": "gates/**", "isTruncated": true}}
		return 200, `{"merged":true}`
	}
	if _, out = run("everything\n2\n"); len(f.merges) != 1 || !strings.Contains(out, "inner#2: less of it could be read") {
		t.Errorf("%v\n%s", f.merges, out)
	}
	// A list of places that was cut off is not read in full; one that is not there is.
	for cut, n := range map[bool]int{true: 0, false: 1} {
		f, run = mergeWorld(t, good(1, obj{"reviews": nodes(approval, secured)}))
		f.repo["example-org/inner"] = obj{"surfaces": obj{"text": map[bool]string{true: "gates/**\n", false: ""}[cut], "isTruncated": cut}}
		if _, out = run("everything\n1\n"); len(f.merges) != n || !strings.Contains(out, "does not say what it protects") {
			t.Errorf("cut %v: %v\n%s", cut, f.merges, out)
		}
	}
}

func TestMergeOnlyListsWithoutATerminal(t *testing.T) {
	f, _ := mergeWorld(t, good(1))
	var out bytes.Buffer
	m := &merger{token: "his-login", in: bufio.NewReader(strings.NewReader("all\ny\n")), out: &out, width: 240, pause: func(time.Duration) {}}
	if code := m.run([]string{"example-org/inner"}); code != 0 || len(f.merges) != 0 || !strings.Contains(out.String(), "#1 ") {
		t.Errorf("exit %d, merged %v\n%s", code, f.merges, out.String())
	}
}

func TestMergeLeavesOutWhatChanged(t *testing.T) {
	for name, c := range map[string]struct {
		change obj
		why    string
	}{
		"new commit": {obj{"headRefOid": head2}, "it changed after the list was made"},
		"new commit, approved as well": {obj{"headRefOid": head2, "reviews": nodes(review(app("example-reviewer"), "APPROVED", head2, "", "2026-01-03T00:00:00Z")),
			"commits": obj{"nodes": []obj{{"commit": obj{"oid": head2, "committedDate": "2026-01-02T00:00:00Z", "statusCheckRollup": obj{"contexts": obj{"totalCount": 1, "nodes": []obj{ran("build", "COMPLETED", "SUCCESS")}}}}}}}}, "it changed after the list was made"},
		"back to draft":   {obj{"isDraft": true}, "it is not ready any more: " + whyDraft},
		"check runs anew": {obj{"commits": checks(1, ran("build", "QUEUED", ""))}, "it is not ready any more: with checks still running"},
		"rule stops it":   {obj{"mergeStateStatus": "BLOCKED"}, "it is not ready any more: stopped by a rule of the repository"},
		"never settles":   {obj{"mergeable": "UNKNOWN"}, "it is not ready any more: " + whyUnsettled},
		"new mark":        {obj{"labels": nodes(obj{"name": "risk:high"})}, "it has a new mark: has the label risk:high"},
		"unreadable":      {obj{"broken": true}, "it could not be read again"},
	} {
		t.Run(name, func(t *testing.T) {
			f, run := mergeWorld(t, good(1), good(2), good(3))
			f.before = func(f *fakeGitHub, numbers []int) {
				if len(numbers) == 1 {
					for k, v := range c.change {
						f.pulls["example-org/inner"][2][k] = v
					}
				}
			}
			code, out := run("all\ny\n")
			if code != deskkit.ExitRefused || len(f.merges) != 2 || !strings.Contains(out, "Merged: 2. Left out: 1.") || !strings.Contains(out, "example-org/inner#2: "+c.why) {
				t.Errorf("exit %d, merged %v\n%s", code, f.merges, out)
			}
		})
	}
}

// A review whose account no longer exists counts for nobody, right before the merge as well.
func TestMergeReviewByNobodyBeforeTheMerge(t *testing.T) {
	const late = "2026-01-03T00:00:00Z"
	for name, c := range map[string]struct {
		reviews []obj
		merges  int
		says    string
	}{
		"only its approval":       {[]obj{review(nil, "APPROVED", head1, "", late)}, 2, "example-org/inner#2: it is not ready any more: not approved at the current commit"},
		"its approval as well":    {[]obj{approval, secured, review(nil, "APPROVED", head1, "", late)}, 3, "Merged: 3."},
		"its request for changes": {[]obj{approval, secured, review(nil, "CHANGES_REQUESTED", head1, "", late)}, 3, "Merged: 3."},
	} {
		t.Run(name, func(t *testing.T) {
			f, run := mergeWorld(t, good(1), good(2), good(3))
			f.before = func(f *fakeGitHub, numbers []int) {
				if len(numbers) == 1 {
					f.pulls["example-org/inner"][2]["reviews"] = nodes(c.reviews...)
				}
			}
			if _, out := run("all\ny\n"); len(f.merges) != c.merges || !strings.Contains(out, c.says) {
				t.Errorf("merged %v\n%s", f.merges, out)
			}
		})
	}
}

func TestMergeAnswers(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		text   string
		code   int
		merges int
		says   string
	}{
		"refused":           {405, `{"message":"Not allowed"}`, deskkit.ExitRefused, 3, "example-org/inner#2: GitHub refused: Not allowed"},
		"moved meanwhile":   {409, `{"message":"Head branch was modified"}`, deskkit.ExitRefused, 3, "#2: GitHub refused: Head branch was modified"},
		"server error":      {502, `{}`, deskkit.ExitUnverifiable, 2, "It may or may not be merged."},
		"no text":           {200, ``, deskkit.ExitUnverifiable, 2, "It may or may not be merged."},
		"no word of merged": {200, `{"message":"ok"}`, deskkit.ExitUnverifiable, 2, "It may or may not be merged."},
		"rate limit":        {403, `{"message":"You have exceeded a secondary rate limit"}`, deskkit.ExitUnverifiable, 2, "this one was not merged"},
		"slow down":         {429, `{"message":"Wait"}`, deskkit.ExitUnverifiable, 2, "this one was not merged"},
		"timed out":         {408, `{"message":"Timeout"}`, deskkit.ExitUnverifiable, 2, "It may or may not be merged."},
		"login gone":        {401, `{"message":"Bad credentials"}`, deskkit.ExitUnverifiable, 2, "this one was not merged"},
	} {
		t.Run(name, func(t *testing.T) {
			f, run := mergeWorld(t, good(1), good(2), good(3))
			f.put = func(n int) (int, string) {
				if n == 2 {
					return c.status, c.text
				}
				return 200, `{"merged":true}`
			}
			code, out := run("all\ny\n")
			if code != c.code || len(f.merges) != c.merges || !strings.Contains(out, c.says) {
				t.Errorf("exit %d, merged %v\n%s", code, f.merges, out)
			}
		})
	}
	// main moved between the reading and the merging: read again, then merge.
	f, run := mergeWorld(t, good(1))
	f.put = func(int) (int, string) {
		if len(f.merges) == 1 {
			return 405, `{"message":"Base branch was modified. Review and try the merge again."}`
		}
		return 200, `{"merged":true}`
	}
	if code, out := run("all\ny\n"); code != 0 || len(f.merges) != 2 || f.reads != 3 {
		t.Errorf("exit %d, merged %v, %d reads\n%s", code, f.merges, f.reads, out)
	}
}

func TestMergePrintsStrangersTextSafely(t *testing.T) {
	const bad = "a\x1b[2Jb\n  7  #7  c\u202ed\u009be\u200bf\u2028g"
	const run07 = "Evidence: docs/streams/example-stream/records/07/x.json"
	record := func(paths ...string) obj {
		var files []obj
		for _, p := range paths {
			files = append(files, file(p, "ADDED"))
		}
		return obj{"title": run07, "author": app("example-verifier"), "files": nodes(files...), "changedFiles": len(files)}
	}
	f, run := mergeWorld(t, good(1, obj{"title": bad}), good(2, record("docs/streams/example-stream/records/28/a.json", "docs/streams/example-stream/records/28/b.json")),
		good(3, obj{"title": run07}), good(4, record("docs/streams/X\x1b/records/01/a.json")))
	f.put = func(int) (int, string) { return 405, `{"message":"no\u001b[1m\nMerged: 9"}` }
	_, out := run("all\ny\n")
	for _, want := range []string{"#1      a[2Jb 7 #7 cdef g\n", "#2      Record of a verification run of example-stream/28\n", "#3      " + run07 + "\n", "#4      " + run07 + "\n",
		"GitHub refused: no[1m Merged: 9\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is not in\n%s", want, out)
		}
	}
}

// The text of a stranger never gets as far as the end of a line, so none of it can look like another line.
func TestMergeLinesDoNotWrap(t *testing.T) {
	for text, want := range map[string]string{
		"a" + strings.Repeat("\u2800", 9) + "b\u3164\u115f\u1160\uffa0c": "abc", // they look blank
		"e\u0301\u20dd\u034f \u2003 \u061c\u200ff":                       "e f", // marks, spaces, directions
		"caf\u00e9 \u2013 \u65e5\u672c\u8a9e \ud55c\uae00 \u2264 \u0416": "caf\u00e9 \u2013 \u65e5\u672c\u8a9e \ud55c\uae00 \u2264 \u0416",
		"\u05d0\u0627 \ufdfd\U0001f600\u2e3b x":                          "x", // other directions, and wider than two columns
	} {
		if got := foreign(text, 60); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	for text, want := range map[string]string{strings.Repeat("x", 20): strings.Repeat("x", 20), strings.Repeat("x", 21): strings.Repeat("x", 17) + "...",
		strings.Repeat("\u65e5", 11): strings.Repeat("\u65e5", 8) + "..."} {
		if got := foreign(text, 20); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	title := "Correct a word in the manual" + strings.Repeat("\u2800", 30) + "  2  #88     Correct the date in a note, and " + strings.Repeat("\u65e5\u672c ", 30)
	for _, width := range []int{45, 80, 132} {
		f, run := mergeWorld(t, good(1, obj{"title": title, "author": human("eve", 7), "additions": 5000, "labels": nodes(obj{"name": "risk:high"})}), good(2, obj{"isCrossRepository": true}))
		f.width = width
		f.rest["/repos/example-org/open/commits"] = 500
		f.put = func(int) (int, string) { return 405, `{"message":"` + title + `"}` }
		_, out := run("\n")
		delete(f.rest, "/repos/example-org/open/commits")
		_, more := run("1 2\ny\n")
		own := regexp.MustCompile(`^(  [ !] +\d+  #\d+ |  [A-Z]|  \d+ \S| +! | +\| |  example-org/|\S|$)`)
		answered := strings.NewReplacer("nothing: ", "nothing: \n", "[y/N] ", "[y/N] \n") // the person's Enter
		for line := range strings.Lines(answered.Replace(out + more)) {
			line = strings.TrimRight(line, "\n")
			used := 0
			for _, r := range line {
				used += columns(r)
			}
			if used >= width && !strings.HasPrefix(line, "Merge ") || !own.MatchString(line) || strings.HasPrefix(line, "     2") {
				t.Errorf("width %d: %d columns: %q", width, used, line)
			}
		}
		if !regexp.MustCompile(`(?m)^  ! +1  #1 .*\.\.\.$`).MatchString(more) || !strings.Contains(more, "example-org/inner#1") || !strings.Contains(out+more, "| ") {
			t.Error(more)
		}
	}
}

func TestTerminalWidth(t *testing.T) {
	for columns, want := range map[string]int{"": 80, "x": 80, "-3": 80, "123": 123} {
		t.Setenv("COLUMNS", columns)
		if got := terminalWidth(); got != want { // the output of a test is no terminal
			t.Errorf("COLUMNS=%q: %d, want %d", columns, got, want)
		}
	}
}

func TestMergeNeedsAListOfPlaces(t *testing.T) {
	record := obj{"author": app("example-verifier"), "files": nodes(file("docs/streams/a/records/01/x.json", "ADDED"))}
	for _, none := range []any{nil, obj{"text": "gates/**", "isTruncated": true}} {
		f, run := mergeWorld(t, good(1), good(2, record))
		f.repo["example-org/inner"] = obj{"surfaces": none}
		if _, out := run("all\ny\n"); !strings.Contains(out, "comes from a repository that does not say what it protects") || len(f.merges) != 1 || !strings.Contains(f.merges[0], "#2 ") {
			t.Errorf("%v\n%s", f.merges, out)
		}
	}
}

// inClone runs git in root, or without one in the clone of example-org/open, and returns what it said last.
func inClone(t *testing.T, root string, commands ...string) (said string) {
	t.Helper()
	if root == "" {
		root = strings.TrimPrefix(os.Getenv("DESK_ROOTS"), "example-org/open=")
	}
	for _, command := range commands {
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.org"}, strings.Fields(command)...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", command, err, out)
		}
		said = strings.TrimSpace(string(out))
	}
	return said
}

// withoutTree takes the list of files in docs/orders out of the clone of example-org/open.
func withoutTree(t *testing.T) {
	t.Helper()
	tree := inClone(t, "", "rev-parse origin/main:docs/orders")
	if err := os.Remove(filepath.Join(inClone(t, "", "rev-parse --absolute-git-dir"), "objects", tree[:2], tree[2:])); err != nil {
		t.Fatal(err)
	}
}

// ordered gives example-org/open a clone with one order, which the driver merged.
func ordered(t *testing.T, f *fakeGitHub, order string) {
	t.Helper()
	root := t.TempDir()
	inClone(t, root, "init -q -b main", "commit -q --allow-empty -m first")
	t.Setenv("DESK_ROOTS", "example-org/open="+root)
	addOrder(t, f, "a", order)
	f.rest["/repos/example-org/open"] = obj{"default_branch": "main"}
}

// addOrder merges an order into example-org/open, by the driver.
func addOrder(t *testing.T, f *fakeGitHub, name, order string) {
	t.Helper()
	folder := filepath.Join(inClone(t, "", "rev-parse --show-toplevel"), "docs/orders")
	_ = os.MkdirAll(folder, 0o755)
	if err := os.WriteFile(filepath.Join(folder, name+".yaml"), []byte(order), 0o600); err != nil {
		t.Fatal(err)
	}
	sha := inClone(t, "", "add -A", "commit -q -m order", "update-ref refs/remotes/origin/main HEAD", "rev-parse HEAD")
	f.rest["/repos/example-org/open/commits"] = []obj{{"sha": sha}}
	f.rest["/repos/example-org/open/commits/"+sha+"/pulls"] = []obj{{"number": 50}}
	f.rest["/repos/example-org/open/pulls/50"] = obj{"number": 50, "merged": true, "merge_commit_sha": sha, "base": obj{"ref": "main"}, "merged_by": obj{"login": "ada", "id": 2001}}
}

// A repository without any commit holds no order. GitHub has to say that twice, and nothing in a clone may
// speak against it. Any other answer holds everything, with one line for all repositories of the same cause.
func TestMergeWithAnEmptyRepository(t *testing.T) {
	const empty, line = "Git Repository is empty.", "Nothing is offered while a standing order could be missing: the orders of "
	other := func(isEmpty any, status int, says string) func(t *testing.T, f *fakeGitHub) {
		return func(_ *testing.T, f *fakeGitHub) {
			f.repo["example-org/open"], f.says = obj{"isEmpty": isEmpty}, says
			f.rest["/repos/example-org/open/commits"] = status
		}
	}
	cloned := func(commands ...string) func(t *testing.T, f *fakeGitHub) {
		return func(t *testing.T, f *fakeGitHub) {
			other(true, 409, empty)(t, f)
			root := t.TempDir()
			t.Setenv("DESK_ROOTS", "example-org/open="+root)
			inClone(t, root, append([]string{"init -q -b main"}, commands...)...)
		}
	}
	const main = "update-ref refs/remotes/origin/main HEAD"
	for name, c := range map[string]struct {
		change func(t *testing.T, f *fakeGitHub)
		why    string // "" = offered
	}{
		"empty":                 {other(true, 409, empty), ""},
		"empty, with its clone": {cloned(), ""},
		"never had orders":      {func(*testing.T, *fakeGitHub) {}, ""},
		"another 409":           {other(true, 409, "Conflict"), "example-org/open could not be read: GitHub answered 409."},
		"not empty after all":   {other(false, 409, empty), "example-org/open could not be read: GitHub answered 409."},
		"no second answer":      {other(nil, 409, empty), "example-org/open could not be read: GitHub answered 409."},
		"second answer with an error": {func(t *testing.T, f *fakeGitHub) {
			other(true, 409, empty)(t, f)
			f.partial = true
		}, "example-org/open could not be read: GitHub answered 409."},
		"no access":           {other(true, 404, empty), "example-org/open could not be read: GitHub answered 404."},
		"forbidden":           {other(true, 403, empty), "example-org/open could not be read: GitHub answered 403."},
		"a clone with a main": {cloned("commit -q --allow-empty -m first", main), "example-org/open could not be read: the forge says that the repository is empty, but this checkout has its main."},
		"both": {func(_ *testing.T, f *fakeGitHub) {
			f.rest["/repos/example-org/open/commits"], f.rest["/repos/example-org/inner/commits"] = 403, 403
		}, "example-org/inner, example-org/open could not be read: GitHub answered 403."},
		"both, each its own way": {func(_ *testing.T, f *fakeGitHub) {
			f.rest["/repos/example-org/open/commits"], f.rest["/repos/example-org/inner/commits"] = 403, 500
		}, "example-org/open could not be read: GitHub answered 403."},
	} {
		t.Run(name, func(t *testing.T) {
			f, run := mergeWorld(t, good(1))
			f.asked = []string{"example-org/inner"}
			c.change(t, f)
			_, out := run("all\ny\n")
			if merged := len(f.merges) == 1; merged != (c.why == "") && !f.partial || !f.partial && merged != !strings.Contains(out, "Nothing is ready") {
				t.Errorf("merged %v\n%s", merged, out)
			}
			lines := len(slices.Compact(slices.Collect(maps.Values(f.rest)))) // one for each cause
			if c.why == "" {
				lines = 0
			}
			if n := strings.Count(out, line); n != lines || c.why != "" && !strings.Contains(out, line+c.why+"\n") {
				t.Errorf("%d lines, want %d with %q\n%s", n, lines, c.why, out)
			}
			if n := strings.Count(out, "What you can do: "); n != min(lines, 1) {
				t.Errorf("says %d times what to do\n%s", n, out)
			}
		})
	}
}

func TestMergeFollowsStandingOrders(t *testing.T) {
	const hold = "kind: hold\nitems: [\"example-org/inner#1\"]\nuntil: {closed: \"example-org/open#60\"}\nwhy: Not yet.\n"
	issue := func(state string, more obj) obj {
		more["number"], more["state"] = 60, state
		return more
	}
	const held, blind = "held by a standing order", "held, because not all standing orders could be read"
	named := func(item string) string { return strings.Replace(hold, "example-org/inner#1", item, 1) }
	body := func(text string) func(f *fakeGitHub) {
		return func(f *fakeGitHub) {
			f.pulls["example-org/inner"][1]["body"] = text
			f.pulls["example-org/inner"][1]["reviews"] = nodes(approval, secured)
			brief := obj{"text": "---\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\n---\n"}
			f.objects["HEAD:docs/streams/a"], f.objects["HEAD:docs/streams/a/brief-01-x.md"] = obj{"entries": []obj{{"name": "brief-01-x.md"}}}, brief
		}
	}
	const vague = "naming a brief in a way that can't be read, while an order holds one"
	for name, c := range map[string]struct {
		order  string
		change func(f *fakeGitHub)
		why    string
	}{
		"its brief":                       {named("example-org/inner:a/01"), body("Brief: a/01"), held},
		"its stream":                      {named("example-org/inner:a/*"), body("Brief: a/01"), held},
		"its brief by colons":             {named("example-org/inner:a/01"), body("Brief: x:inner:a:01"), held},
		"its brief by colons elsewhere":   {named("example-org/open:a/01"), body("Brief: x:open:a:01"), held},
		"its issue":                       {named("example-org/inner#5"), body("Issue: #5"), held},
		"the issue it closes elsewhere":   {named("example-org/open#5"), body("Fixes: example-org/open#5"), held},
		"an issue outside the roster":     {named("example-org/other#5"), body("Fixes: example-org/other#5"), held},
		"a free issue outside the roster": {named("example-org/other#5"), body("Fixes: example-org/other#6"), ""},
		"a brief elsewhere":               {named("example-org/open:a/01"), body("Cross-repo-brief: x:a/01"), held},
		"a stream outside the roster":     {named("example-org/other:a/*"), body("Cross-repo-brief: x:a/01"), held},
		"two lines":                       {named("example-org/inner:a/01"), body("Issue: #5\nBrief: a/01"), held},
		"another brief":                   {named("example-org/inner:a/02"), body("Brief: a/01"), ""},
		"same name in another repository": {named("example-org/open:a/01"), body("Brief: a/01"), held},
		"unreadable brief":                {named("example-org/inner:a/02"), body("Issue: #5\nBrief: the first of a"), vague},
		"unreadable brief elsewhere":      {named("example-org/inner:a/02"), body("Issue: #5\nCross-repo-brief: a/01"), vague},
		"its brief in capitals":           {named("example-org/inner:a/01"), body("Brief: A/01"), held},
		"a number that no order can have": {named("example-org/inner:a/*"), body("Brief: a/1"), vague},
		"the same elsewhere":              {named("example-org/open:a/*"), body("Cross-repo-brief: x:a/1"), vague},
		"an issue with a zero in front":   {named("example-org/inner#5"), body("Issue: #05"), held},
		"held from another repository":    {hold, func(*fakeGitHub) {}, held},
		"ended":                           {hold, func(f *fakeGitHub) { f.rest["/repos/example-org/open/issues/60"] = issue("closed", obj{}) }, ""},
		"a pull request is no issue": {hold, func(f *fakeGitHub) {
			f.rest["/repos/example-org/open/issues/60"] = issue("closed", obj{"pull_request": obj{}})
		}, held},
		"end unread":       {hold, func(f *fakeGitHub) { f.rest["/repos/example-org/open/issues/60"] = 500 }, held},
		"ended by a merge": {strings.Replace(hold, "closed: \"example-org/open#60", "merged: \"example-org/open#50", 1), func(*fakeGitHub) {}, ""},
		"merged into another branch": {strings.Replace(hold, "closed: \"example-org/open#60", "merged: \"example-org/open#61", 1), func(f *fakeGitHub) {
			f.rest["/repos/example-org/open/pulls/61"] = obj{"number": 61, "merged": true, "base": obj{"ref": "side"}}
		}, held},
		"default branch unread": {strings.Replace(hold, "closed: \"example-org/open#60", "merged: \"example-org/open#50", 1), func(f *fakeGitHub) {
			f.rest["/repos/example-org/open"] = 500
		}, held},
		"an order to take it first": {strings.Replace(named("example-org/inner#5"), "kind: hold", "kind: first\nfor: worker-desk", 1), body("Fixes #5"), ""},
		"another one":               {strings.Replace(hold, "inner#1", "inner#2", 1), func(*fakeGitHub) {}, ""},
		"no order":                  {"kind: nonsense\n", func(*fakeGitHub) {}, blind},
		"no clone":                  {hold, nil, blind},
		"clone out of date":         {hold, func(f *fakeGitHub) { f.rest["/repos/example-org/open/commits"] = []obj{{"sha": head1}} }, blind},
		"GitHub does not say":       {hold, func(f *fakeGitHub) { f.rest["/repos/example-org/open/commits"] = 500 }, blind},
		"nor for the other":         {strings.Replace(hold, "inner#1", "inner#2", 1), func(f *fakeGitHub) { f.rest["/repos/example-org/inner/commits"] = 404 }, blind},
		"first order only on GitHub": {named("example-org/inner#2"), func(f *fakeGitHub) {
			root := t.TempDir()
			inClone(t, root, "init -q", "commit -q --allow-empty -m first", "update-ref refs/remotes/origin/main HEAD")
			t.Setenv("DESK_ROOTS", os.Getenv("DESK_ROOTS")+",example-org/inner="+root)
			f.rest["/repos/example-org/inner/commits"] = []obj{{"sha": head1}}
		}, blind},
		"taken away by somebody else": {hold, func(f *fakeGitHub) {
			sha := inClone(t, "", "rm -qr docs/orders", "commit -q -m gone", "update-ref refs/remotes/origin/main HEAD", "rev-parse HEAD")
			f.rest["/repos/example-org/open/commits"] = []obj{{"sha": sha}}
			f.rest["/repos/example-org/open/commits/"+sha+"/pulls"] = []obj{{"number": 51}}
			f.rest["/repos/example-org/open/pulls/51"] = obj{"number": 51, "merged": true, "merge_commit_sha": sha, "base": obj{"ref": "main"}, "merged_by": obj{"login": "ben", "id": 2003}}
		}, held},
		"its list of files is missing": {hold, func(*fakeGitHub) { withoutTree(t) }, blind},
		"folder lost in a merge":       {hold, func(f *fakeGitHub) { f.rest["/repos/example-org/open/commits"] = []obj{} }, blind},
		"too many for a commit": {strings.Replace(hold, "inner#1", "inner#2", 1), func(f *fakeGitHub) {
			for path := range f.rest {
				if strings.Contains(path, "/commits/") {
					f.rest[path] = slices.Repeat([]obj{{"number": 50}}, 100)
				}
			}
		}, blind},
	} {
		t.Run(name, func(t *testing.T) {
			f, run := mergeWorld(t, good(1))
			f.asked = []string{"example-org/inner"} // the order lies in the other one
			f.rest["/repos/example-org/open/issues/60"] = issue("open", obj{})
			ordered(t, f, c.order)
			if c.change == nil {
				t.Setenv("DESK_ROOTS", "")
			} else {
				c.change(f)
			}
			code, out := run("all\ny\n")
			if merged := len(f.merges) == 1; merged != (c.why == "") || c.why != "" && !waits(out, c.why) {
				t.Errorf("want %q\n%s", c.why, out)
			}
			if c.change == nil && !strings.Contains(out, "example-org/open could not be read: DESK_ROOTS names no clone of it") {
				t.Error(out)
			}
			if blinded := strings.Contains(out, "Nothing is offered while a standing order could be missing: "); blinded != (c.why == blind) || blinded != (code == deskkit.ExitUnverifiable) {
				t.Errorf("exit %d\n%s", code, out)
			}
		})
	}
	// What a line for the issue or the brief says in a readable way is held. One that does not read is not
	// ready. Any other mention gets a mark, so that `all` leaves it out.
	const odd, mark, plain = "naming an issue in a way that can't be read, while an order holds one", "mark", ""
	type said struct{ title, body, branch string }
	about := func(bodies ...string) (all []said) {
		for _, body := range bodies {
			all = append(all, said{body: body})
		}
		return all
	}
	for _, c := range []struct {
		item, why string
		said      []said
	}{
		{"inner#5", held, about("Issue: #5", "Issue: 5", "Issue: #05", "Fixes: #5", "fixes: #5", "issue: #5", "**Issue:** #5", "Issue: #7, #5", "Fixes: #5, #6", "Issue: `#5`", "Fixes: #7 and #5.", "Issue: GH-5", "Issue: #5 (part)",
			"Issue: example-org/inner#5", "Fixes: https://github.com/example-org/inner/issues/5", "Issue: https://github.com/example-org/inner/issues/5#issuecomment-7", "Issue: [#5](https://github.com/example-org/inner/issues/5)")},
		{"inner#5", odd, about("Issue: #7 (part)", "Closes: number 7", "Fixes: #3-#7", "Fixes: x#7")},
		{"inner#5", mark, append(about("Fixes #5", "Closes #5", "fixes #5", "Resolves #5.", "Resolves #5", "Fixes example-org/inner#5", "fix 5", "GH-5", "- [x] (#5)", "**#5**, _#5_", "```\n#5\n```", "[it](../issues/5)", "|Issue|\r\n|5|", "Issue\n5", "Fixes &#35;&#53;", "Fixes #122&#05", "Fixes: example-org/open#5"),
			said{title: "Mend it (#5)"}, said{branch: "feat/issue-5"}, said{branch: "claude/5fix-login"}, said{branch: "issue5_again"})},
		{"inner#5", plain, about("It names nothing.", "Fixes #15, #50 and #155", "Fixes: #7, x/y#8 and GH-9.", "Issue: [#7](https://github.com/example-org/inner/issues/7)", "Issue: none")},
		{"open#5", held, about("Fixes: example-org/open#5", "Fixes: https://github.com/example-org/open/issues/5")},
		{"open#5", mark, about("Fixes example-org/open#5", "Fixes x#5", "the open issue 5", "Issue: #5")},
		{"inner:a/01", held, about("Brief: a/01", "Brief: a:01", "Brief: x:inner:a:01", "brief: a/01", "**Brief:** a/01", "- Brief: a/01", "Brief : a/01", "```\nBrief: a/01\n```", "Brief: `a/01`", "Brief: b/01\nBrief: a/01")},
		{"inner:a/01", vague, about("Brief:", "Brief: a/01 (part)", "Brief: a/01, a/02", "Brief: a/02 and 01", "Brief: a/1", "Brief: the first", "Brief: the first\nBrief: b/01", "Brief: b/01\nBrief: the first", "Briefs: b/01, b/02")},
		{"inner:a/01", mark, append(about("Authors: a/01", "It carries out A/01.", "Brief 1 of stream a", "Stream a\n\n- [x] 02\n- [ ] 01", "docs/streams/a/brief-01-x.md", "a&#47;01", "a:\n- [x] 05\n  more\n1. 01", "feat(a): what x:a/01 asks", "01, 02 and 03 of what the driver asked for in the stream a", "Brief: a/02\n\nIt has 1 test."),
			said{title: "a/01: mend it"}, said{branch: "feat/inner--a--01"}, said{branch: "a-01-again"}, said{branch: "fix2a-01"})},
		{"inner:a/01", plain, about("It names nothing.", "Brief: a/02", "**Brief:** `a/02`", "Brief: a/101", "Brief: b/01", "Take 1 apple.", "extra/01", "Issue: #7 (part)")},
		{"inner:a/*", held, about("Brief: a/07", "Cross-repo-brief: x:a/07")}, {"inner:a/*", vague, about("Brief: a")},
		{"inner:a/*", mark, append(about("a/07", "**a** 07", "Briefs 05 and 07 of a, both", "The stream a, briefs 05 and 07", "**a** (07)", "`a` / `07`", "Of a:\n- 07"), said{title: "a: 07 mended"}, said{branch: "feat/A-cleanup"}, said{branch: "a07"}, said{branch: "29a"}, said{branch: "mend-a"})},
		{"inner:a/*", plain, append(about("Work on the stream a, with 7 tests", "Brief: b/01"), said{branch: "feat/apple-7"})},
		{"inner:big-train/03", mark, append(about("the big train, brief 3"), said{branch: "feat/big_train_3"})}, {"inner:big-train/03", plain, about("the train, brief 3", "the big train, brief 30")},
		{"open:a/01", held, about("Brief: a/01", "Cross-repo-brief: x:a/01")}, {"open:a/01", mark, about("see x:a/01")},
		{"inner:release", plain, about("It has 0 open points.", "Brief: the first", "Issue: #7 (part)")},
	} {
		for _, words := range c.said {
			f, run := mergeWorld(t, good(1, obj{"title": cmp.Or(words.title, "Mend it"), "body": words.body, "headRefName": cmp.Or(words.branch, "work"), "reviews": nodes(approval, secured)}))
			f.asked = []string{"example-org/inner"}
			f.rest["/repos/example-org/open/issues/60"] = issue("open", obj{})
			ordered(t, f, named("example-org/"+c.item))
			_, out := run("all\n1\ny\n")
			marked := strings.Contains(out, "may be about example-org/"+c.item+", which a standing order holds")
			ok := waits(out, c.why) && len(f.merges) == 0
			switch c.why {
			case mark: // `all` leaves it out, its own number takes it
				ok = marked && strings.Contains(out, "that names none") && len(f.merges) == 1
			case plain:
				ok = !marked && strings.Contains(out, " #1 ")
			}
			if !ok {
				t.Errorf("%s, %+v: want %q\n%s", c.item, words, c.why, out)
			}
		}
	}
	// GitHub says more about issues than the text. If it does not say all, that matters only for a held one.
	const unlinked = "with linked issues that could not be read, while an order holds one"
	for _, c := range []struct {
		item   string
		closes any
		why    string
	}{
		{"inner#5", closes("example-org/inner#7", "Example-Org/Inner#5"), held}, {"open#5", closes("example-org/open#5"), held}, {"inner#5", closes("example-org/open#5"), ""},
		{"inner#5", closes("example-org/inner#7"), ""}, {"inner#5", closes("example-org/inner#0"), unlinked}, {"inner#5", closes("#7"), unlinked}, {"inner#5", closes("example-org/inner#0", "example-org/inner#7"), unlinked},
		{"inner#5", obj{"totalCount": 1, "nodes": []any{nil}}, unlinked}, {"inner:a/01", closes("#0"), ""},
		{"inner#5", obj{"totalCount": 2, "nodes": closes("example-org/inner#7")["nodes"]}, unlinked}, {"inner#5", nil, unlinked},
		{"inner#5", obj{"totalCount": 101, "nodes": closes("example-org/inner#5")["nodes"]}, held}, {"inner:a/01", nil, ""}, {"inner:release", nil, ""},
	} {
		f, run := mergeWorld(t, good(1, obj{"body": "It names nothing.", "closes": c.closes, "reviews": nodes(approval, secured)}))
		f.asked = []string{"example-org/inner"}
		f.rest["/repos/example-org/open/issues/60"] = issue("open", obj{})
		ordered(t, f, named("example-org/"+c.item))
		if _, out := run("all\ny\n"); (len(f.merges) == 0) != (c.why != "") || c.why != "" && !waits(out, c.why) {
			t.Errorf("%+v\n%s", c, out)
		}
	}
	// Which brief it is does not matter while no order holds a brief.
	for _, item := range []string{"example-org/inner#2", "example-org/inner:release"} {
		f, run := mergeWorld(t, good(1))
		ordered(t, f, named(item))
		body("Issue: #5\nBrief: the first of a")(f)
		if _, out := run("\n"); !strings.Contains(out, "#1 ") || !strings.Contains(out, "! belongs to a brief that could not be read") {
			t.Error(item, out)
		}
	}
	// An order that comes while he merges holds the rest.
	for name, c := range map[string]struct {
		comes func(f *fakeGitHub)
		why   string
	}{
		"in the clone":              {func(f *fakeGitHub) { addOrder(t, f, "b", named("example-org/inner#2")) }, held},
		"not in the clone":          {func(f *fakeGitHub) { f.rest["/repos/example-org/open/commits"] = []obj{{"sha": head1}} }, blind},
		"without the list of files": {func(f *fakeGitHub) { addOrder(t, f, "b", named("example-org/inner#2")); withoutTree(t) }, blind},
		"for what it mentions":      {func(f *fakeGitHub) { addOrder(t, f, "b", named("example-org/inner#7")) }, "may be about example-org/inner#7, which a standing order holds"},
	} {
		f, run := mergeWorld(t, good(1), good(2, obj{"title": "Mend #7"}))
		ordered(t, f, named("example-org/inner#9"))
		f.put = func(int) (int, string) {
			c.comes(f)
			return 200, `{"merged":true}`
		}
		if _, out := run("all\ny\n"); len(f.merges) != 1 || !strings.Contains(out, "inner#2: it is not ready any more: "+c.why) && !strings.Contains(out, "inner#2: it has a new mark: "+c.why) {
			t.Errorf("%s: %v\n%s", name, f.merges, out)
		}
	}
}

// alone is a list of processes in which nothing started this one.
func alone() (string, error) { return fmt.Sprintf("%d 0 deskinbox\n", os.Getpid()), nil }

func TestMergeReadsTheOrdersAtEachTry(t *testing.T) {
	f, run := mergeWorld(t, good(1))
	ordered(t, f, "kind: hold\nitems: [\"example-org/inner#9\"]\nuntil: {merged: \"example-org/open#60\"}\nwhy: Not yet.\n")
	f.rest["/repos/example-org/open/pulls/60"] = obj{"number": 60, "state": "open"}
	reads := 0
	f.before = func(f *fakeGitHub, _ []int) {
		reads++
		f.pulls["example-org/inner"][1]["mergeable"] = map[bool]string{true: "UNKNOWN", false: "MERGEABLE"}[reads == 2]
		if reads == 2 { // the first try to merge it has to wait for GitHub, and meanwhile an order comes
			addOrder(t, f, "b", "kind: hold\nitems: [\"example-org/inner#1\"]\nuntil: {merged: \"example-org/open#60\"}\nwhy: Not yet.\n")
		}
	}
	if _, out := run("all\ny\n"); reads != 3 || len(f.merges) != 0 || !strings.Contains(out, "inner#1: it is not ready any more: held by a standing order") {
		t.Errorf("%d reads, %v\n%s", reads, f.merges, out)
	}
}

func TestMergeIsForTheDriver(t *testing.T) {
	f, _ := mergeWorld(t)
	was := mergeToken
	t.Cleanup(func() { mergeToken = was })
	mergeToken = func() (string, error) { return "his-login", nil }
	list := processes
	t.Cleanup(func() { processes = list })
	processes = alone
	for _, key := range agentSigns {
		t.Setenv(key, "")
	}
	for _, key := range []string{"DESK_LOOP", "DESK_SESSION", "AI_AGENT", "CLAUDE_CODE_SESSION_ID", "GITHUB_ACTIONS"} {
		if !slices.Contains(agentSigns, key) {
			t.Errorf("%s is no sign of an agent", key)
		}
	}
	if token, err := admitDriver(); err != nil || token != "his-login" {
		t.Fatal(token, err)
	}
	for _, key := range agentSigns {
		t.Setenv(key, "x")
		if _, err := admitDriver(); !deskkit.IsRefused(err) {
			t.Errorf("with %s: %v", key, err)
		}
		t.Setenv(key, "")
	}
	for name, user := range map[string]obj{
		"another person":           {"login": "ben", "id": 2003, "type": "User"},
		"his name, another number": {"login": "ada", "id": 9, "type": "User"},
		"no number":                {"login": "ada", "type": "User"},
		"an app":                   {"login": "ada", "id": 2001, "type": "Bot"},
	} {
		f.user = user
		if _, err := admitDriver(); !deskkit.IsRefused(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	f.user = obj{"login": "ada", "id": 2001, "type": "User"}
	above := func(name string) string {
		return fmt.Sprintf("    1     0 init\n   40     1 %s\n   41    40 -zsh\n%5d    41 deskinbox\n   50     1 claude\n", name, os.Getpid())
	}
	for name, refused := range map[string]bool{
		"claude": true, "/opt/some place/codex": true, "cursor-agent": true, "terminal": false, "claude-notes": false, "vim claude": false, "tmux new -s codex": false,
		"node /usr/local/bin/claude --resume": true, "node --max-old-space-size=4096 /usr/lib/node_modules/@anthropic-ai/claude-code/cli.js": true,
		"npm exec @openai/codex": true, "/usr/bin/node /opt/cursor-agent/versions/1/index.js": true, "/opt/claude/versions/2.1.0 -p": true, "node /srv/app/server.js": false,
	} {
		processes = func() (string, error) { return above(name), nil }
		if _, err := admitDriver(); deskkit.IsRefused(err) != refused {
			t.Errorf("started by %s: %v", name, err)
		}
	}
	for name, broken := range map[string]func() (string, error){
		"ps fails":               func() (string, error) { s, _ := alone(); return s, errors.New("no such file") },
		"ps says nothing":        func() (string, error) { return "", nil },
		"ps leaves this one out": func() (string, error) { return "1 0 init\n", nil },
	} {
		processes = broken
		if token, err := admitDriver(); !deskkit.IsRefused(err) || token != "" {
			t.Errorf("%s: %v", name, err)
		}
	}
	processes = alone
	// An App token may not even ask who it is.
	f.status, f.user = 403, obj{"login": "ada", "id": 2001, "type": "User"}
	if _, err := admitDriver(); !deskkit.IsRefused(err) {
		t.Error(err)
	}
	said, _ := list()
	if self := regexp.MustCompile(fmt.Sprintf(`(?m)^ *%d +%d +\S`, os.Getpid(), os.Getppid())); runtime.GOOS != "windows" && !self.MatchString(said) {
		t.Error("ps does not list this process and its parent")
	}
	mergeToken = func() (string, error) { return "", nil }
	if _, err := admitDriver(); err == nil {
		t.Error("no login, and no refusal")
	}
}

func TestMergeListIsGroupedOldestFirst(t *testing.T) {
	record := obj{"author": app("example-verifier"), "files": nodes(file("docs/streams/a/records/01/x.json", "ADDED"))}
	f, run := mergeWorld(t, good(5), good(3), good(4, record), good(1, obj{"createdAt": "2026-01-01T00:01:00Z"}), good(2, record))
	f.pulls["example-org/open"][9] = good(9, obj{"reviews": nodes(approval, secured), "files": nodes(file(".github/a.yml", "ADDED"))})
	_, out := run("\n")
	var got []string
	for _, line := range strings.Split(out[:strings.Index(out, "Which ones?")], "\n") {
		if line = strings.TrimSpace(line); line != "" {
			got = append(got, strings.Join(strings.Fields(line), " "))
		}
	}
	want := []string{"example-org/inner", "Evidence", "1 #2 Change 2", "2 #4 Change 4", "Code", "3 #3 Change 3", "4 #5 Change 5", "5 #1 Change 1",
		"example-org/open", "Workflows", "! 6 #9 Change 9", "! changes workflows"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestMergeKinds(t *testing.T) {
	mergeWorld(t)
	for title, want := range map[string]string{"Pin Assay v1.2.3": "Versions", "chore(deps): x": "Versions", "Pinned rows": "Code", "fix: bump x": "Code"} {
		if got := (&mergePull{Title: title}).kind(); got != want {
			t.Errorf("%q: %s, want %s", title, got, want)
		}
	}
	release := &mergePull{HeadRefName: "release-train/v1"}
	if release.kind() != "Versions" {
		t.Error(release.kind())
	}
}

func TestMergeRefusesWhatIsNotInTheRoster(t *testing.T) {
	f, _ := mergeWorld(t, good(1))
	was := mergeToken
	t.Cleanup(func() { mergeToken = was })
	mergeToken = func() (string, error) { return "his-login", nil }
	list := processes
	t.Cleanup(func() { processes = list })
	processes = alone
	for _, key := range agentSigns {
		t.Setenv(key, "")
	}
	f.pulls["example-org/other"] = map[int]obj{1: good(1)}
	for repo, want := range map[string]int{"example-org/inner": deskkit.ExitOK, "example-org/other": deskkit.ExitRefused, "Example-Org/inner": deskkit.ExitRefused, "nonsense": deskkit.ExitRefused} {
		var out, stderr bytes.Buffer
		code := mergeCommand(&out, &stderr, []string{repo, repo})
		if code != want || strings.Count(out.String(), "Change 1") > 1 || (want == deskkit.ExitOK) == strings.Contains(stderr.String(), "is not a repository of the roster") {
			t.Errorf("%s: exit %d\n%s%s", repo, code, out.String(), stderr.String())
		}
	}
}

// What .assay-surfaces leaves out is prose, records and settings of git. A new place at the top of the
// repository has to be named in one of the two.
func TestSurfacesNameEveryPlace(t *testing.T) {
	unnamed := []string{"docs", "changelog", "bugs", "spec", "examples", "README.md", "STATUS.md", "CHANGELOG.md", "CONTRIBUTING.md", "CODE_OF_CONDUCT.md",
		"SECURITY.md", "LICENSE", "NOTICE", "drain-engine.md", "provenance.md", ".gitignore", ".gitattributes"}
	root := filepath.Join("..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, ".assay-surfaces"))
	if err != nil {
		t.Fatal(err)
	}
	globs := deskkit.ParseSurfaceGlobs(raw)
	files, err := exec.Command("git", "-C", root, "ls-files").Output()
	if err != nil {
		t.Skip("no git checkout: ", err)
	}
	for _, f := range strings.Fields(string(files)) {
		top, _, _ := strings.Cut(f, "/")
		if !slices.Contains(unnamed, top) && !slices.ContainsFunc(globs, func(g string) bool { return deskkit.MatchSurfaceGlob(g, f) }) {
			t.Errorf(".assay-surfaces does not name %s", f)
		}
	}
}
