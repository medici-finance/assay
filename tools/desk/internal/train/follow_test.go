package train

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
	"github.com/medici-finance/assay/tools/desk/internal/repin"
)

// hub is a small GitHub: pull requests from one branch, issues, and workflow runs.
type hub struct {
	*httptest.Server
	git       *gittest.Fixture
	pull      map[string]any         // the one open pull request
	issues    map[int]map[string]any // the open ones
	runs      map[string]string      // workflow file -> JSON list
	notes     map[string]string      // run id -> JSON annotations of its one job
	checks    map[string]string      // commit -> JSON check runs
	labels    string                 // JSON answer to the search for closed issues with a label
	writes    []string               // every write, as "METHOD path"
	reviews   []any                  // of the pull request
	said      []any                  // the comments on it
	mergeable string                 // whether it has a conflict
	state     string                 // what GitHub says about merging it
	refuse    string                 // a write whose name contains it answers 502
	read      func(path string) bool // sees every read before it is answered; true: it answers 502
	started   map[string]any         // what a workflow was started with
}

// note is a comment by an App.
func note(by string, body any) map[string]any {
	return map[string]any{"databaseId": 1, "author": map[string]any{"login": by, "__typename": "Bot"}, "body": body}
}

func obj(s string) (v any) {
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		panic(err)
	}
	return v
}

func newHub(t *testing.T, git *gittest.Fixture) *hub {
	h := &hub{git: git, issues: map[int]map[string]any{}, runs: map[string]string{}, notes: map[string]string{}, checks: map[string]string{}, labels: "[]", reviews: []any{}, said: []any{}, state: "clean", mergeable: "MERGEABLE"}
	run := regexp.MustCompile(`/actions/workflows/([a-z-]+\.yml)/(runs|dispatches)$`)
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			in, _ = obj(string(raw)).(map[string]any)
		}
		p := r.URL.Path
		// Every repository is asked with its own token. A query names none, and is about the pull request.
		of := "place"
		if part := strings.Split(p, "/"); len(part) > 3 && part[1] == "repos" {
			of = part[3]
		}
		if got := strings.TrimPrefix(r.Header.Get("Authorization"), "token "); got != "ghs_"+of {
			t.Errorf("%s %s came with %q", r.Method, p, got)
		}
		if r.Method != http.MethodGet {
			name := r.Method + " " + p
			if h.refuse != "" && strings.Contains(name, h.refuse) {
				http.Error(w, "{}", http.StatusBadGateway)
				return
			}
			h.writes = append(h.writes, name)
		}
		if q, _ := in["query"].(string); h.read != nil && (r.Method == http.MethodGet || strings.HasPrefix(strings.TrimSpace(q), "query")) && h.read(p) {
			http.Error(w, "{}", http.StatusBadGateway)
			return
		}
		if h.git != nil && h.pull != nil {
			head, _ := h.git.Git("rev-parse", "refs/heads/"+repin.Branch)
			h.pull["head"] = map[string]any{"ref": repin.Branch, "sha": strings.TrimSpace(head)}
		}
		var out any = map[string]any{}
		last := p[strings.LastIndex(p, "/")+1:]
		switch m := run.FindStringSubmatch(p); {
		case m != nil && m[2] == "dispatches":
			h.started = in
			w.WriteHeader(http.StatusNoContent)
			return
		case m != nil && h.started != nil:
			out = obj(`{"total_count": 1, "workflow_runs": [{"id": 9, "event": "workflow_dispatch", "head_branch": "main", "status": "queued", "created_at": "2999-01-01T00:00:00Z", "actor": {"login": "github-actions[bot]"}, "html_url": "https://run/9"}]}`)
		case m != nil:
			list := h.runs[m[1]]
			if list == "" {
				list = "[]"
			}
			out = map[string]any{"workflow_runs": listed(r.URL.Query(), "o/"+of, obj(list).([]any))}
		case last == "jobs":
			out = obj(`{"jobs": [{"id": ` + strings.Split(p, "/")[6] + `}]}`)
		case last == "annotations":
			if n := h.notes[strings.Split(p, "/")[5]]; n != "" {
				out = obj(n)
			} else {
				out = []any{}
			}
		case last == "check-runs":
			list := "[]"
			if c := h.checks[strings.Split(p, "/")[5]]; c != "" {
				list = c
			}
			out = map[string]any{"check_runs": obj(list)}
		case last == "status":
		case last == "graphql":
			q, _ := in["query"].(string)
			switch {
			case strings.Contains(q, "markPullRequestReadyForReview"):
				h.pull["draft"], h.pull["mergeable_state"] = false, h.state
				out = map[string]any{"data": map[string]any{"markPullRequestReadyForReview": map[string]any{}}}
			case strings.Contains(q, "convertPullRequestToDraft"):
				h.pull["draft"] = true
				out = map[string]any{"data": map[string]any{"convertPullRequestToDraft": map[string]any{}}}
			case strings.Contains(q, "restrictsPushes"):
				out = map[string]any{"data": map[string]any{}}
			case strings.Contains(q, "reviewDecision"):
				of := h.pull["head"].(map[string]any)["sha"]
				out = map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
					"mergeable": h.mergeable, "reviewDecision": "APPROVED", "headRefOid": of, "baseRef": map[string]any{"rules": map[string]any{"totalCount": 0, "nodes": []any{}}},
					"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"oid": of, "statusCheckRollup": nil}}}},
				}}}}
			case strings.Contains(q, "comments("):
				out = map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{"comments": map[string]any{"nodes": h.said}}}}}
			default:
				t.Errorf("unexpected query %s", q)
			}
		case strings.HasSuffix(p, "/commits/"+last):
			out = map[string]any{"sha": last, "commit": map[string]any{"committer": map[string]any{"date": "2026-01-01T12:00:00Z"}}}
		case last == "reviews":
			out = h.reviews
		case last == "pulls" && r.Method == http.MethodGet:
			out = []any{}
			if h.pull != nil {
				out = []any{h.pull}
			}
		case last == "pulls":
			h.pull = map[string]any{"number": 5, "state": "open", "node_id": "P5", "html_url": "https://pull/5", "user": map[string]any{"login": "train[bot]"}, "title": in["title"], "body": in["body"], "draft": in["draft"], "base": map[string]any{"ref": in["base"]}}
			out = h.pull
		case strings.Contains(p, "/pulls/") && r.Method == http.MethodGet:
			out = h.pull
		case strings.Contains(p, "/pulls/"):
			for k, v := range in {
				h.pull[k] = v
			}
		case last == "issues" && r.Method == http.MethodGet && r.URL.Query().Get("labels") != "":
			out = obj(h.labels)
		case last == "issues" && r.Method == http.MethodGet:
			list := []any{}
			for _, i := range h.issues {
				list = append(list, i)
			}
			out = list
		case last == "issues":
			h.issues[40] = map[string]any{"number": 40, "state": "open", "title": in["title"], "body": in["body"], "html_url": "https://issue/40"}
			out = h.issues[40]
		case strings.HasSuffix(p, "/5/comments"):
			h.said = append(h.said, note("train", in["body"]))
		case last == "comments":
			h.issues[40]["comment"] = in["body"]
		case last == "40" && r.Method == http.MethodGet:
			out = h.issues[40]
		case last == "40" && in["state"] == "closed":
			delete(h.issues, 40)
		case last == "40":
			h.issues[40]["body"] = in["body"]
		case last == "5" && in["state"] == "closed":
			h.pull = nil
		case r.Method == http.MethodGet && strings.Count(p, "/") == 3:
			out = map[string]any{"default_branch": "main"}
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(h.Close)
	t.Cleanup(deskkit.SetCITokenAPIBaseForTest(h.URL))
	return h
}

// listed answers for runs as GitHub does: all of them, or the ones of an event and a branch. A run that
// says nothing else is one of main in this repository.
func listed(q url.Values, repo string, runs []any) []any {
	out := []any{}
	for _, r := range runs {
		r := r.(map[string]any)
		for k, v := range map[string]any{"event": "workflow_dispatch", "head_branch": "main", "head_repository": map[string]any{"full_name": repo}} {
			if r[k] == nil {
				r[k] = v
			}
		}
		if (q.Get("event") == "" || q.Get("event") == r["event"]) && (q.Get("branch") == "" || q.Get("branch") == r["head_branch"]) {
			out = append(out, r)
		}
	}
	return out
}

// access holds a token for each repository of o, with the repository's name in it.
func access(t *testing.T, names ...string) map[deskkit.ForgeRepo]Access {
	t.Helper()
	all := map[deskkit.ForgeRepo]Access{}
	for _, name := range names {
		f, err := deskkit.ReleaseTrainForge("ghs_" + name)
		if err != nil {
			t.Fatal(err)
		}
		all[deskkit.ForgeRepo{Owner: "o", Name: name}] = Access{f, "ghs_" + name}
	}
	return all
}

func git(t *testing.T, f *gittest.Fixture, args ...string) string {
	t.Helper()
	out, err := f.Git(args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(out)
}

func put(t *testing.T, f *gittest.Fixture, msg string, files map[string]string) string {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(f.Dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, f, "add", "--", p)
	}
	git(t, f, "commit", "-q", "-m", msg)
	return git(t, f, "rev-parse", "HEAD")
}

const rules = `schema: assay-repin-v1
pinned: {path: pin, find: '^(v\S+)\n$'}
wait: [{path: stamp, find: '^{next}\n$'}]
author: {name: "train[bot]", email: "train@example.test"}
commits: [{message: "pin {new}", edits: [{path: pin, write: "{new}\n"}]}]
pull: {title: "Pin {new}", body: "From {old}.\n"}
`

func at(age time.Duration) string { return time.Now().Add(-age).UTC().Format(time.RFC3339) }

func oneRun(id int, status, conclusion string, age time.Duration) string {
	return fmt.Sprintf(`{"id": %d, "run_number": %d, "head_sha": "x", "status": %q, "conclusion": %q, "created_at": %q, "html_url": "https://run/%d"}`, id, id, status, conclusion, at(age), id)
}

func foreignRun(id int, event, branch, repo string) string {
	return strings.TrimSuffix(oneRun(id, "completed", "failure", time.Minute), "}") + fmt.Sprintf(`, "event": %q, "head_branch": %q, "head_repository": {"full_name": %q}}`, event, branch, repo)
}

func review(by, state, at, body string) map[string]any {
	id := 7
	if by != "reviewer[bot]" {
		id = 8
	}
	return map[string]any{"id": 1, "user": map[string]any{"login": by, "id": id}, "state": state, "commit_id": at, "body": body, "submitted_at": "2026-01-02T00:00:00Z"}
}

type round struct {
	*hub
	f *Follower
}

func newRound(t *testing.T) *round {
	t.Helper()
	forge := gittest.NewFixture(t)
	git(t, forge, "branch", "-M", "main")
	put(t, forge, "base", map[string]string{repin.RulesPath: rules, "pin": "v1.0.0\n", "stamp": "1.0.2\n"})
	h := newHub(t, forge)
	h.runs[trainWorkflow] = "[" + oneRun(1, "completed", "success", time.Minute) + "]"
	h.runs[ReleaseWorkflow] = "[" + oneRun(2, "completed", "success", time.Hour) + "]"
	w := attesttest.Publish(t, attesttest.Release{Tag: "v1.0.1"})
	place := deskkit.ForgeRepo{Owner: "o", Name: "place"}
	return &round{h, &Follower{
		Access: access(t, "home", "house", "place"), Sleep: func(time.Duration) {}, Git: func(deskkit.ForgeRepo) string { return forge.Dir },
		Get: w.Get, Root: w.Root, Reviewer: deskkit.Account{Login: "reviewer[bot]", ID: 7}, Home: deskkit.ForgeRepo{Owner: "o", Name: "home"}, House: deskkit.ForgeRepo{Owner: "o", Name: "house"},
		Places: []Place{{place, gittest.NewFixture(t).Dir}}, Tell: "driver", Now: time.Now(), Log: t.Logf,
	}}
}

func (r *round) run(t *testing.T) {
	t.Helper()
	r.writes = nil
	if err := r.f.Run(); err != nil {
		t.Fatal(err)
	}
}

func (r *round) issue() string {
	if i := r.issues[40]; i != nil {
		return i["body"].(string)
	}
	return ""
}

func TestFollowCarriesARelease(t *testing.T) {
	r := newRound(t)
	r.run(t)
	if r.pull == nil || r.pull["title"] != "Pin v1.0.1" || r.pull["body"] != "From v1.0.0.\n" || r.pull["draft"] != true {
		t.Fatalf("pull request %v", r.pull)
	}
	if got := git(t, r.git, "show", repin.Branch+":pin"); got != "v1.0.1" {
		t.Errorf("it pins %q", got)
	}
	head := git(t, r.git, "rev-parse", repin.Branch)
	r.run(t)
	if len(r.writes) != 0 || git(t, r.git, "rev-parse", repin.Branch) != head {
		t.Errorf("a second round wrote %v", r.writes)
	}
	// main changed the file meanwhile: the same pull request is made again.
	put(t, r.git, "other", map[string]string{"pin": "v0.9.0\n"})
	r.run(t)
	if git(t, r.git, "rev-parse", repin.Branch) == head || r.pull["body"] != "From v0.9.0.\n" || r.pull["number"] != 5 {
		t.Errorf("not made again: %v", r.pull)
	}
	if r.issue() != "" {
		t.Errorf("the issue is open: %s", r.issue())
	}
	// Too long open: a person is told once, and the issue closes when it is merged.
	r.f.Now = time.Now().Add(4*time.Hour + 30*time.Minute)
	r.run(t)
	if !strings.Contains(r.issue(), "v1.0.1 has been out for more than 4 hours, and its pull request in o/place is still not merged: https://pull/5") || !strings.Contains(r.issue(), "@driver") {
		t.Errorf("issue %q", r.issue())
	}
	// An hour later nothing is new, so nobody gets a message again.
	r.f.Now = time.Now().Add(5*time.Hour + 30*time.Minute)
	if r.run(t); len(r.writes) != 0 {
		t.Errorf("told again: %v", r.writes)
	}
	put(t, r.git, "pinned by hand", map[string]string{"pin": "v1.0.1\n"})
	r.f.Now = time.Now()
	r.run(t)
	if r.pull != nil || r.issue() != "" {
		t.Errorf("after the merge: pull request %v, issue %q", r.pull, r.issue())
	}
}

// A token that is good for one repository is used for that one alone, by git too. The small GitHub
// looks at the token of every other request.
func TestFollowKeepsTheTokensApart(t *testing.T) {
	r := newRound(t)
	git(t, r.git, "config", "http.receivepack", "true")
	wire := gittest.RoleHTTP(t, filepath.Dir(r.git.Dir), "ghs_place")
	r.f.Git = func(at deskkit.ForgeRepo) string {
		if at.Name != "place" {
			t.Errorf("git went to %s", at.Slug())
		}
		return "https://github.com/" + filepath.Base(r.git.Dir) + "/.git"
	}
	r.run(t)
	if r.pull == nil || git(t, r.git, "show", repin.Branch+":pin") != "v1.0.1" || wire.Requests.Load() < 4 {
		t.Errorf("pull request %v after %d requests of git", r.pull, wire.Requests.Load())
	}
	for _, name := range []string{"home", "house", "place"} {
		r := newRound(t)
		delete(r.f.Access, deskkit.ForgeRepo{Owner: "o", Name: name})
		if err := r.f.Run(); err == nil || !strings.Contains(err.Error(), "no token for o/"+name) || len(r.writes) != 0 {
			t.Errorf("without a token for %s: %v, writes %v", name, err, r.writes)
		}
	}
}

func TestFollowLeavesNothingHalfDone(t *testing.T) {
	r := newRound(t)
	r.refuse = "/pulls"
	if err := r.f.Run(); err == nil {
		t.Fatal("a forge that refuses went unnoticed")
	}
	r.refuse = ""
	r.run(t)
	if r.pull == nil {
		t.Error("the next round did not finish it")
	}
}

// A renewal that breaks off anywhere is finished by the next round, and nothing of the old one stays:
// not its text, and not that it was out of its draft.
func TestFollowFinishesARenewal(t *testing.T) {
	for name, refuse := range map[string]string{"the text": "PATCH /repos/o/place/pulls/5", "the draft": "graphql", "the push": "push"} {
		t.Run(name, func(t *testing.T) {
			r := newRound(t)
			r.run(t)
			r.pull["draft"] = false
			head := git(t, r.git, "rev-parse", repin.Branch)
			put(t, r.git, "other", map[string]string{"pin": "v0.9.0\n"})
			address := r.f.Git
			if refuse == "push" {
				r.f.Git = func(at deskkit.ForgeRepo) string {
					if len(r.writes) > 0 {
						return t.TempDir()
					}
					return address(at)
				}
			} else {
				r.refuse = refuse
			}
			r.writes = nil
			if err := r.f.Run(); err == nil {
				t.Fatal("it went unnoticed")
			}
			if git(t, r.git, "rev-parse", repin.Branch) != head {
				t.Error("the branch has moved already")
			}
			r.refuse, r.f.Git = "", address
			r.run(t)
			if git(t, r.git, "rev-parse", repin.Branch) == head || r.pull["body"] != "From v0.9.0.\n" || r.pull["draft"] != true {
				t.Errorf("after the next round: %v", r.pull)
			}
		})
	}
}

// What could not be read is no reason to make it again.
func TestFollowLeavesItWhenAFetchFails(t *testing.T) {
	r := newRound(t)
	r.run(t)
	r.pull["draft"] = false
	head := git(t, r.git, "rev-parse", repin.Branch)
	put(t, r.git, "other", map[string]string{"more": "x\n"})
	address, calls := r.f.Git, 0
	r.f.Git = func(at deskkit.ForgeRepo) string {
		if calls++; calls == 2 {
			return t.TempDir()
		}
		return address(at)
	}
	r.writes = nil
	if err := r.f.Run(); !errors.Is(err, repin.ErrUnread) || len(r.writes) != 0 || git(t, r.git, "rev-parse", repin.Branch) != head {
		t.Errorf("%v, writes %v", err, r.writes)
	}
}

// One place that fails keeps neither the others nor the issue waiting.
func TestFollowGoesOnAfterAFailure(t *testing.T) {
	r := newRound(t)
	r.run(t)
	broken := r.f.Places[0]
	broken.Dir = t.TempDir()
	r.f.Places = append([]Place{broken}, r.f.Places...)
	put(t, r.git, "other", map[string]string{"pin": "v0.9.0\n"})
	if err := r.f.Run(); err == nil || r.pull["body"] != "From v0.9.0.\n" || r.issue() != "" {
		t.Errorf("%v, pull request %v, issue %q", err, r.pull, r.issue())
	}
	r.f.Now = time.Now().Add(5 * time.Hour)
	if err := r.f.Run(); err == nil || !strings.Contains(r.issue(), "still not merged") || !strings.Contains(r.issue(), "Not everything could be looked at") {
		t.Errorf("%v, issue %q", err, r.issue())
	}
	r.f.Now = time.Now()
	if err := r.f.Run(); err == nil || r.issue() == "" {
		t.Errorf("%v, issue %q", err, r.issue())
	}
}

// A person's hold outlives a renewal, and a push of theirs that comes in between is not overwritten.
func TestFollowKeepsAPersonsWord(t *testing.T) {
	r := newRound(t)
	r.run(t)
	r.pull["body"] = "From v1.0.0.\nHold-until: #9\n"
	put(t, r.git, "other", map[string]string{"pin": "v0.9.0\n"})
	r.run(t)
	if r.pull["body"] != "From v0.9.0.\n\nHold-until: #9\n" {
		t.Errorf("text %q", r.pull["body"])
	}
	put(t, r.git, "other", map[string]string{"pin": "v0.8.0\n"})
	address, theirs := r.f.Git, ""
	r.f.Git = func(at deskkit.ForgeRepo) string {
		if len(r.writes) > 0 && theirs == "" {
			git(t, r.git, "checkout", "-q", repin.Branch)
			theirs = put(t, r.git, "a repair", map[string]string{"more": "x\n"})
			git(t, r.git, "checkout", "-q", "main")
		}
		return address(at)
	}
	r.writes = nil
	if err := r.f.Run(); err == nil || theirs == "" || git(t, r.git, "rev-parse", repin.Branch) != theirs {
		t.Errorf("%v, theirs %q", err, theirs)
	}
}

// The pull request leaves its draft only approved and green at its head, and comes back to it when
// GitHub does not let it merge or when it is made again.
func TestFollowTakesItOutOfDraft(t *testing.T) {
	const green, red = `[{"id": 1, "name": "a", "status": "completed", "conclusion": "success"}]`, `[{"id": 1, "name": "a", "status": "completed", "conclusion": "failure"}]`
	approve := func(r *round, state, at string) {
		r.reviews = []any{review("reviewer[bot]", state, at, "Verdict: approve"), review("reviewer[bot]", "COMMENTED", at, "Security-Review: pass")}
	}
	for name, c := range map[string]struct {
		change func(r *round, head string)
		draft  bool
	}{
		"approved and green": {func(r *round, head string) { approve(r, "APPROVED", head) }, false},
		"no review":          {func(*round, string) {}, true},
		"changes requested":  {func(r *round, head string) { approve(r, "CHANGES_REQUESTED", head) }, true},
		"another commit approved": {func(r *round, _ string) {
			approve(r, "APPROVED", strings.Repeat("a", 40))
		}, true},
		"approved by another account": {func(r *round, head string) {
			r.reviews = []any{review("somebody", "APPROVED", head, "Security-Review: pass"), review("somebody", "APPROVED", head, "")}
		}, true},
		"another account asks for changes as well": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			r.reviews = append(r.reviews, review("somebody", "CHANGES_REQUESTED", head, "Security-Review: fail"))
		}, false},
		"no security review": {func(r *round, head string) { approve(r, "APPROVED", head); r.reviews = r.reviews[:1] }, true},
		"no code review":     {func(r *round, head string) { approve(r, "APPROVED", head); r.reviews = r.reviews[1:] }, true},
		"the security review of another commit": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			r.reviews[1] = review("reviewer[bot]", "COMMENTED", strings.Repeat("a", 40), "Security-Review: pass")
		}, true},
		"the security review was dismissed": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			r.reviews[1] = review("reviewer[bot]", "DISMISSED", head, "Security-Review: pass")
		}, true},
		"the security review failed later": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			r.reviews = append(r.reviews, review("reviewer[bot]", "COMMENTED", strings.Repeat("a", 40), "Security-Review: fail"))
		}, true},
		"approved after changes were requested": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			r.reviews = append([]any{review("reviewer[bot]", "CHANGES_REQUESTED", head, "")}, r.reviews...)
		}, true},
		"the login with another id": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			for _, v := range r.reviews {
				v.(map[string]any)["user"].(map[string]any)["id"] = 9
			}
		}, true},
		"reviewed before the commit was made": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			for _, v := range r.reviews {
				v.(map[string]any)["submitted_at"] = "2026-01-01T00:00:00Z"
			}
		}, true},
		"changes requested later": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			r.reviews = append(r.reviews, review("reviewer[bot]", "CHANGES_REQUESTED", head, ""))
		}, true},
		"red":          {func(r *round, head string) { approve(r, "APPROVED", head); r.checks[head] = red }, true},
		"no check yet": {func(r *round, head string) { approve(r, "APPROVED", head); delete(r.checks, head) }, true},
		"held by its text": {func(r *round, head string) {
			approve(r, "APPROVED", head)
			r.pull["body"] = "Hold-until: nobody\n"
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRound(t)
			r.run(t)
			head := git(t, r.git, "rev-parse", repin.Branch)
			r.checks[head] = green
			c.change(r, head)
			r.run(t)
			if r.pull["draft"] != c.draft || r.issue() != "" {
				t.Errorf("draft %v, issue %q", r.pull["draft"], r.issue())
			}
		})
	}
	t.Run("made again", func(t *testing.T) {
		r := newRound(t)
		r.run(t)
		head := git(t, r.git, "rev-parse", repin.Branch)
		r.checks[head] = green
		approve(r, "APPROVED", head)
		r.run(t)
		put(t, r.git, "other", map[string]string{"pin": "v0.9.0\n"})
		r.run(t)
		if r.pull["draft"] != true {
			t.Error("the new commit is out of draft without a review")
		}
	})
	t.Run("GitHub refuses", func(t *testing.T) {
		r := newRound(t)
		r.run(t)
		head := git(t, r.git, "rev-parse", repin.Branch)
		r.checks[head] = green
		approve(r, "APPROVED", head)
		r.said = []any{note("stranger", deskkit.ReadyBackstopRevertMarker(head))}
		r.state, r.mergeable = "dirty", "CONFLICTING"
		for range 2 {
			r.run(t)
			if r.pull["draft"] != true || !strings.Contains(r.issue(), "GitHub does not let https://pull/5 merge") || len(r.said) != 2 {
				t.Errorf("draft %v, comments %v, issue %q", r.pull["draft"], r.said, r.issue())
			}
		}
		// Once the reason is gone, nothing has to be done by hand.
		r.state, r.mergeable = "clean", "MERGEABLE"
		r.run(t)
		if r.pull["draft"] != false || r.issue() != "" {
			t.Errorf("cleared: draft %v, issue %q", r.pull["draft"], r.issue())
		}
	})
}

func TestFollowKeepsWhatAPersonPushed(t *testing.T) {
	r := newRound(t)
	r.run(t)
	git(t, r.git, "checkout", "-q", repin.Branch)
	mine := put(t, r.git, "a repair\n\nauthor train[bot] <train@example.test> 1", map[string]string{"more": "x\n"})
	git(t, r.git, "checkout", "-q", "main")
	r.run(t)
	if git(t, r.git, "rev-parse", repin.Branch) != mine || !strings.Contains(r.issue(), "Somebody else has pushed to https://pull/5") {
		t.Errorf("the branch is at %s, issue %q", git(t, r.git, "rev-parse", repin.Branch), r.issue())
	}
	// The pin comes to main by another way: their work is still there, and the pull request stays open.
	put(t, r.git, "by hand", map[string]string{"pin": "v1.0.1\n"})
	if r.run(t); r.pull == nil || !strings.Contains(r.issue(), "Somebody else has pushed to https://pull/5") {
		t.Errorf("pull request %v, issue %q", r.pull, r.issue())
	}
	// A history of its own is somebody's push, too.
	other := newRound(t)
	other.run(t)
	alone := git(t, other.git, "commit-tree", "-m", "alone", "main^{tree}")
	git(t, other.git, "update-ref", "refs/heads/"+repin.Branch, alone)
	if other.run(t); !strings.Contains(other.issue(), "Somebody else has pushed to https://pull/5") {
		t.Errorf("issue %q", other.issue())
	}
}

// The renewal broke off at the push, and main went back: the old head is right again, and its text must be.
func TestFollowKeepsTheTextOfItsHead(t *testing.T) {
	r := newRound(t)
	r.run(t)
	r.pull["title"], r.pull["body"] = "Pin v9", "From v0.9.0.\r\n\r\nHold-until: #9\r\n"
	if r.run(t); r.pull["title"] != "Pin v1.0.1" || r.pull["body"] != "From v1.0.0.\n\nHold-until: #9\r\n" {
		t.Errorf("%v", r.pull)
	}
	// What a person adds stays, and nothing is written again for it.
	r.pull["body"] = "Hold-until: #9\r\n\r\nFrom v1.0.0.\r\n\r\nA word of mine."
	if r.run(t); len(r.writes) != 0 {
		t.Errorf("wrote %v", r.writes)
	}
}

// A hold that a person writes while the train computes is kept.
func TestFollowReadsTheHoldLast(t *testing.T) {
	for _, draft := range []bool{false, true} { // a renewal, and one that is ready
		r := newRound(t)
		r.run(t)
		if draft {
			head := git(t, r.git, "rev-parse", repin.Branch)
			r.reviews = []any{review("reviewer[bot]", "APPROVED", head, ""), review("reviewer[bot]", "COMMENTED", head, "Security-Review: pass")}
			r.checks[head] = `[{"id": 1, "name": "test", "status": "completed", "conclusion": "success"}]`
		} else {
			put(t, r.git, "other", map[string]string{"pin": "v0.9.0\n"})
		}
		address := r.f.Git
		r.f.Git = func(at deskkit.ForgeRepo) string {
			if len(r.writes) == 0 {
				r.pull["body"] = "From v1.0.0.\n\nHold-until: a person\n"
			}
			return address(at)
		}
		r.run(t)
		if body, _ := r.pull["body"].(string); r.pull["draft"] != true || !strings.Contains(body, "Hold-until: a person") || !draft && !strings.HasPrefix(body, "From v0.9.0.") {
			t.Errorf("draft %v: %v", draft, r.pull)
		}
	}
}

// approved gives the pull request all that takes it out of its draft, and returns its head.
func (r *round) approved(t *testing.T) string {
	t.Helper()
	r.run(t)
	head := git(t, r.git, "rev-parse", repin.Branch)
	r.reviews = []any{review("reviewer[bot]", "APPROVED", head, ""), review("reviewer[bot]", "COMMENTED", head, "Security-Review: pass")}
	r.checks[head] = `[{"id": 1, "name": "test", "status": "completed", "conclusion": "success"}]`
	return head
}

// A review, a dismissal or a push that comes in while the train looks counts too, whichever read it comes
// with. Not seen are a push that comes with the very last look at the reviews, and a `Hold-until:` line or a
// red check that comes after its own last read. What merges asks for the head and the checks again.
func TestFollowSeesWhatComesMeanwhile(t *testing.T) {
	state := func(i int, state string) func(*round, string) {
		return func(r *round, _ string) { r.reviews[i].(map[string]any)["state"] = state }
	}
	for name, come := range map[string]func(r *round, head string){
		"an objection": func(r *round, head string) {
			r.reviews = append(r.reviews, review("reviewer[bot]", "CHANGES_REQUESTED", head, ""))
		},
		"a dismissal":                        state(0, "DISMISSED"),
		"a dismissal of the security review": state(1, "DISMISSED"),
		"a push": func(r *round, _ string) {
			git(t, r.git, "checkout", "-q", repin.Branch)
			put(t, r.git, "of somebody", map[string]string{"more": "x\n"})
			git(t, r.git, "checkout", "-q", "main")
		},
	} {
		for n, more := 0, true; more; n++ {
			r := newRound(t)
			head := r.approved(t)
			i, looks, came := 0, 0, ""
			r.read = func(path string) bool {
				if strings.HasSuffix(path, "/reviews") {
					looks++
				}
				if i++; i == n+1 && r.pull["draft"] == true && (name != "a push" || looks < 2) {
					came = path
					come(r, head)
				}
				return false
			}
			r.run(t)
			if more = came != ""; !more {
				if n < 8 {
					t.Errorf("%s came with only %d reads", name, n)
				}
			} else if r.pull["draft"] != true {
				t.Errorf("%s came unseen with read %d, of %s", name, n, came)
			}
		}
	}
}

// Every read of a round fails once. The round says so, nothing of a person's is lost, and the pull
// request doesn't leave its draft on what is not known.
func TestFollowWhenAReadFails(t *testing.T) {
	const hold = "Hold-until: #9"
	for _, renewal := range []bool{true, false} {
		for n, more := 0, true; more; n++ {
			r := newRound(t)
			head := r.approved(t)
			if renewal {
				r.pull["body"] = "From v1.0.0.\n\n" + hold + "\n"
				put(t, r.git, "other", map[string]string{"pin": "v0.9.0\n"})
			}
			i, failed := 0, ""
			r.read = func(path string) bool {
				if i++; i == n+1 && r.pull["draft"] == true {
					failed = path
				}
				return i == n+1 && failed != ""
			}
			err := r.f.Run()
			if more = failed != ""; !more {
				if n < 8 {
					t.Errorf("renewal %v: only %d reads failed", renewal, n)
				}
				continue
			}
			body, _ := r.pull["body"].(string)
			if err == nil || !renewal && (r.pull["draft"] != true || git(t, r.git, "rev-parse", repin.Branch) != head) || renewal && !strings.Contains(body, hold) {
				t.Errorf("renewal %v, read %d of %s: %v, %v", renewal, n, failed, err, r.pull)
			}
		}
	}
}

// A commit that cannot be read is not somebody else's.
func TestOthersNeedsTheCommit(t *testing.T) {
	repo := open(t, gittest.NewFixture(t))
	pull := &deskkit.PullRequest{Author: deskkit.Account{Login: "train[bot]"}, BaseRef: "main", HeadSHA: strings.Repeat("a", 40)}
	if s, err := others(repo, pull, "train[bot] <x>", "main"); err == nil || s != "" {
		t.Errorf("%q, %v", s, err)
	}
}

// Another person's pull request from the train's branch is neither used nor changed.
func TestFollowLeavesAnothersPullRequest(t *testing.T) {
	for name, change := range map[string]func(pull map[string]any){
		"opened by somebody else": func(p map[string]any) { p["user"] = map[string]any{"login": "somebody"} },
		"goes somewhere else":     func(p map[string]any) { p["base"] = map[string]any{"ref": "other"} },
	} {
		r := newRound(t)
		r.run(t)
		change(r.pull)
		head := git(t, r.git, "rev-parse", repin.Branch)
		// main needs it again, needs it as it is, and has it already.
		for _, pin := range []string{"v0.9.0\n", "v1.0.0\n", "v1.0.1\n"} {
			put(t, r.git, "other", map[string]string{"pin": pin})
			r.run(t)
			if git(t, r.git, "rev-parse", repin.Branch) != head || r.pull == nil || r.pull["body"] != "From v1.0.0.\n" || !strings.Contains(r.issue(), "Somebody else has opened https://pull/5") {
				t.Errorf("%s, %q: pull request %v, issue %q", name, pin, r.pull, r.issue())
			}
		}
	}
}

func TestFollowTells(t *testing.T) {
	for name, c := range map[string]struct {
		change func(t *testing.T, r *round)
		want   []string // nothing: no issue
	}{
		"all is well": {func(*testing.T, *round) {}, nil},
		"the pin's rules do not fit": {func(t *testing.T, r *round) { put(t, r.git, "x", map[string]string{"pin": "none\n"}) },
			[]string{"The pull request for v1.0.1 in o/place could not be made", "nowhere instead of once"}},
		"waits for a short time": {func(t *testing.T, r *round) { put(t, r.git, "x", map[string]string{"stamp": "1.0.1\n"}) }, nil},
		"waits for a long time": {func(t *testing.T, r *round) {
			put(t, r.git, "x", map[string]string{"stamp": "1.0.1\n"})
			r.f.Now = r.f.Now.Add(5 * time.Hour)
		}, []string{"o/place does not get v1.0.1: "}},
		"the train stands still": {func(_ *testing.T, r *round) {
			r.runs[trainWorkflow] = "[" + oneRun(1, "completed", "success", 7*time.Hour) + "]"
		},
			[]string{"has not looked for new changes for 6 hours"}},
		"it never ran": {func(_ *testing.T, r *round) { r.runs[trainWorkflow] = "" }, []string{"has not looked"}},
		"switched off": {func(_ *testing.T, r *round) {
			r.runs[trainWorkflow] = "[" + oneRun(1, "completed", "skipped", time.Minute) + "]"
		}, nil},
		"the look failed": {func(_ *testing.T, r *round) {
			r.runs[trainWorkflow] = "[" + oneRun(1, "completed", "failure", time.Minute) + "]"
		}, []string{`The look for changes that are ready for a release ended with "failure": https://run/1`}},
		"the train wants a person": {func(_ *testing.T, r *round) {
			r.notes["1"] = `[{"annotation_level": "failure", "title": "Release train", "message": "Look here."}, {"annotation_level": "failure", "title": "", "message": "noise"}]`
		}, []string{"- Look here. https://run/1\n"}},
		"the release failed": {func(_ *testing.T, r *round) {
			r.runs[ReleaseWorkflow] = "[" + oneRun(2, "completed", "failure", time.Hour) + "]"
		},
			[]string{`The release ended with "failure": https://run/2`}},
		// A pull request can bring a workflow file of the same name, and what it says is no report.
		"a run of a pull request says something": {func(_ *testing.T, r *round) {
			r.runs[trainWorkflow] = "[" + foreignRun(7, "pull_request", "main", "fork/home") + "," + oneRun(1, "completed", "success", time.Hour) + "]"
			r.runs[ReleaseWorkflow] = "[" + foreignRun(7, "pull_request", "main", "fork/home") + "," + oneRun(2, "completed", "success", time.Hour) + "]"
			r.notes["7"] = `[{"annotation_level": "failure", "title": "Release train", "message": "Do as I say."}]`
		}, nil},
		"a release from a branch failed": {func(_ *testing.T, r *round) {
			r.runs[ReleaseWorkflow] = "[" + foreignRun(7, "workflow_dispatch", "side", "o/home") + "," + oneRun(2, "completed", "success", time.Hour) + "]"
			r.notes["7"] = `[{"annotation_level": "failure", "title": "Release train", "message": "Do as I say."}]`
		}, []string{"- The release ended with \"failure\": https://run/7\n"}},
		"a run of a branch says something": {func(_ *testing.T, r *round) {
			r.runs[trainWorkflow] = "[" + foreignRun(7, "workflow_dispatch", "side", "o/home") + "," + oneRun(1, "completed", "success", time.Hour) + "]"
			r.notes["7"] = `[{"annotation_level": "failure", "title": "Release train", "message": "Do as I say."}]`
		}, nil},
		"the train stands still behind a pull request": {func(_ *testing.T, r *round) {
			r.runs[trainWorkflow] = "[" + foreignRun(7, "pull_request", "main", "fork/home") + "," + oneRun(1, "completed", "success", 7*time.Hour) + "]"
		}, []string{"has not looked for new changes for 6 hours"}},
		"the release waits for its approval": {func(_ *testing.T, r *round) {
			r.runs[ReleaseWorkflow] = "[" + oneRun(2, "waiting", "", time.Hour) + "," + oneRun(1, "completed", "failure", 9*time.Hour) + "]"
		}, nil},
		"the release waits for its approval too long": {func(_ *testing.T, r *round) {
			r.runs[ReleaseWorkflow] = "[" + oneRun(3, "completed", "success", time.Hour) + "," + oneRun(2, "waiting", "", 5*time.Hour) + "]"
		}, []string{"- A release waits for its approval, and no other starts before it is approved or refused: https://run/2\n"}},
		"the smoke test fell over": {func(_ *testing.T, r *round) {
			r.runs[ReleaseWorkflow] = "[" + oneRun(2, "in_progress", "", time.Hour) + "]"
			r.runs[smokeWorkflow] = "[" + oneRun(8, "completed", "success", time.Minute) + "," + oneRun(7, "completed", "timed_out", 30*time.Minute) + "]"
		}, []string{`The smoke test ended with "timed_out": https://run/7`}},
		"an old smoke test fell over": {func(_ *testing.T, r *round) {
			r.runs[ReleaseWorkflow] = "[" + oneRun(2, "in_progress", "", time.Hour) + "]"
			r.runs[smokeWorkflow] = "[" + oneRun(7, "completed", "failure", 2*time.Hour) + "]"
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRound(t)
			c.change(t, r)
			r.run(t)
			if (len(c.want) == 0) != (r.issue() == "") {
				t.Errorf("issue %q", r.issue())
			}
			for _, w := range c.want {
				if !strings.Contains(r.issue(), w) {
					t.Errorf("issue %q lacks %q", r.issue(), w)
				}
			}
			r.run(t)
			if len(r.writes) != 0 {
				t.Errorf("a second round wrote %v", r.writes)
			}
		})
	}
	t.Run("one more thing", func(t *testing.T) {
		r := newRound(t)
		r.runs[ReleaseWorkflow] = "[" + oneRun(2, "completed", "failure", time.Hour) + "]"
		r.run(t)
		r.runs[trainWorkflow] = "[" + oneRun(1, "completed", "failure", time.Minute) + "]"
		r.run(t)
		said, _ := r.issues[40]["comment"].(string)
		if strings.Count(r.issue(), "\n- ") != 1 || !strings.Contains(said, "https://run/1") || strings.Contains(said, "https://run/2") {
			t.Errorf("issue %q, comment %q", r.issue(), said)
		}
	})
	t.Run("a run of another repository is no answer", func(t *testing.T) {
		r := newRound(t)
		r.runs[trainWorkflow] = "[" + foreignRun(7, "workflow_dispatch", "main", "fork/home") + "]"
		if err := r.f.Run(); err == nil || r.issue() != "" {
			t.Errorf("%v, issue %q", err, r.issue())
		}
	})
	t.Run("nobody is told when the forge does not answer", func(t *testing.T) {
		r := newRound(t)
		r.f.Get = func(string) ([]byte, error) { return nil, io.ErrUnexpectedEOF }
		if err := r.f.Run(); err == nil || len(r.writes) != 0 {
			t.Errorf("got %v, writes %v", err, r.writes)
		}
	})
}

// history is a clone of assay with a release and changes after it.
func history(t *testing.T) (*gittest.Fixture, map[string]string) {
	t.Helper()
	f := gittest.NewFixture(t)
	git(t, f, "branch", "-M", "main")
	put(t, f, "before", map[string]string{"statusgen/x.go": "0\n"})
	id := map[string]string{"released": put(t, f, "released", map[string]string{stampFile: `{"version": "1.0.1"}`})}
	git(t, f, "tag", "-a", "-m", "x", "v1.0.1")
	id["roll"] = put(t, f, "docs(changelog): aggregate fragments", map[string]string{"CHANGELOG.md": "x\n", stampFile: `{"version": "1.0.2"}`})
	git(t, f, "checkout", "-q", "-b", "side")
	put(t, f, "not on main's own line", map[string]string{"statusgen/x.go": "1\n"})
	put(t, f, "entry", map[string]string{"changelog/x.md": "### Fixed\n- x\n"})
	git(t, f, "checkout", "-q", "main")
	git(t, f, "merge", "-q", "--no-ff", "-m", "Merge pull request #31 from o/side", "side")
	id["fix"] = git(t, f, "rev-parse", "HEAD")
	id["board"] = put(t, f, "chore(status): regenerate", map[string]string{"STATUS.md": "x\n"})
	return f, id
}

func TestRead(t *testing.T) {
	f, id := history(t)
	h := newHub(t, nil)
	h.runs[ReleaseWorkflow] = "[" + oneRun(2, "completed", "success", 30*time.Hour) + "]"
	ran := func(status, conclusion, started, app string) string {
		return fmt.Sprintf(`{"id": 1, "name": "build-test", "status": %q, "conclusion": %q, "started_at": %q, "app": {"slug": %q}}`, status, conclusion, started, app)
	}
	h.checks[id["fix"]] = "[" + ran("completed", "success", "2026-01-02T00:00:00Z", "github-actions") + "," + ran("completed", "failure", "2026-01-01T00:00:00Z", "github-actions") + "," + ran("completed", "failure", "2026-01-03T00:00:00Z", "other") + "]"
	h.labels = `[{"number": 31, "pull_request": {"merged_at": "2026-01-01T00:00:00Z"}}, {"number": 32, "pull_request": {"merged_at": null}}, {"number": 33}]`
	repo := open(t, f)
	home := deskkit.ForgeRepo{Owner: "o", Name: "home"}
	forge := access(t, "home")[home].Forge
	now := time.Now().Add(3 * time.Hour)
	facts, err := Read(repo, forge, home, "v1.0.1", now)
	if err != nil {
		t.Fatal(err)
	}
	var shas []string
	for _, m := range facts.Line {
		shas = append(shas, m.SHA)
	}
	if !slices.Equal(shas, []string{id["board"], id["fix"], id["roll"]}) || facts.Version != "v1.0.2" || facts.Tagged {
		t.Fatalf("line %v, version %s, tagged %v", shas, facts.Version, facts.Tagged)
	}
	fix := facts.Line[1]
	if !fix.Fixes || !fix.Now || !fix.Ships() || facts.Line[0].Ships() || facts.Line[2].Ships() || facts.Checks[id["fix"]] != "passed" || len(facts.Runs) != 1 {
		t.Errorf("facts %+v", facts)
	}
	if d := Decide(facts); !d.Start {
		t.Errorf("not due: %+v", d)
	}
	for state, want := range map[string]string{ran("in_progress", "", "2026-01-04T00:00:00Z", "github-actions"): "running", ran("completed", "cancelled", "2026-01-04T00:00:00Z", "github-actions"): "", ran("completed", "timed_out", "2026-01-04T00:00:00Z", "github-actions"): "failed"} {
		h.checks[id["fix"]] = "[" + state + "]"
		if facts, err = Read(repo, forge, home, "v1.0.1", now); err != nil || facts.Checks[id["fix"]] != want {
			t.Errorf("%s reads as %q, %v; want %q", state, facts.Checks[id["fix"]], err, want)
		}
	}
	// A person may start a release from a branch. It is under way like any other.
	h.runs[ReleaseWorkflow] = `[{"id": 3, "run_number": 3, "head_sha": "x", "head_branch": "side", "status": "waiting", "created_at": "2026-01-01T00:00:00Z"}]`
	if facts, err = Read(repo, forge, home, "v1.0.1", now); err != nil || Decide(facts).Start || !strings.Contains(Decide(facts).Why, "still going") {
		t.Errorf("a release from a branch went unnoticed: %+v, %v", Decide(facts), err)
	}
	if _, err := Read(repo, forge, home, "v1.0.2", now); err == nil || !strings.Contains(err.Error(), "the commit of v1.0.2") {
		t.Errorf("the tag of the latest release is not here: %v", err)
	}
	git(t, f, "tag", "v1.0.2")
	if facts, err = Read(repo, forge, home, "v1.0.1", now); err != nil || !facts.Tagged {
		t.Errorf("a tag of the next version went unnoticed: %v", err)
	}
	if _, err := Read(repo, forge, home, "v0.9.0", now); err == nil {
		t.Error("a release without a tag was taken")
	}
	git(t, f, "tag", "v0.8.0", "side")
	if _, err := Read(repo, forge, home, "v0.8.0", now); err == nil || !strings.Contains(err.Error(), "does not lead back") {
		t.Errorf("a release beside main: %v", err)
	}
	h.Close()
	if _, err := Read(repo, forge, home, "v1.0.1", now); err == nil {
		t.Error("a silent forge was taken for good news")
	}
}

func open(t *testing.T, f *gittest.Fixture) *gitcore.Repo {
	t.Helper()
	r, err := gitcore.Open(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
