package forgechange_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/medici-finance/assay/tools/desk/forgechange"
	"github.com/medici-finance/assay/tools/desk/forgechange/forgetest"
)

var kinds = []string{"github", "gitlab"}

func landing(t *testing.T, cfg forgechange.LandingConfig) *forgechange.Landing {
	t.Helper()
	c, err := forgechange.NewLanding(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLanding(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			forgetest.Run(t, kind, func(t *testing.T, cfg forgechange.LandingConfig) forgetest.Client { return landing(t, cfg) }, forgetest.Outcomes{})
		})
	}
}

const reviewer = "review-robot"

// gitlabChange is a merge request at commit "one", with its reviewer.
func gitlabChange(t *testing.T) (*forgetest.Fake, *forgechange.Landing, int) {
	t.Helper()
	f := forgetest.New(t, "gitlab")
	f.Push("a", one)
	return f, landing(t, f.Config(reviewer)), f.Open(forgetest.Change{Branch: "a", Author: "worker"})
}

var one, two = forgetest.SHA("one"), forgetest.SHA("two")

func approved(t *testing.T, c *forgechange.Landing, n int, sha string, want bool) {
	t.Helper()
	if got, err := c.Approved(t.Context(), n, sha, reviewer); err != nil || got != want {
		t.Fatalf("approved at %s: %v, %v; want %v", sha[:8], got, err, want)
	}
}

func TestGitLabApprovalOfUnknownCommitDoesNotCount(t *testing.T) {
	mark := "<!-- assay:approved-commit " + one + " -->"
	for name, do := range map[string]func(*forgetest.Fake, int){
		"by hand":              func(f *forgetest.Fake, n int) { f.ApproveByHand(n, reviewer) },
		"only a note":          func(f *forgetest.Fake, n int) { f.Comment(n, reviewer, mark) },
		"somebody else's note": func(f *forgetest.Fake, n int) { f.ApproveByHand(n, reviewer); f.Comment(n, "stranger", mark) },
		"quoted": func(f *forgetest.Fake, n int) {
			f.ApproveByHand(n, reviewer)
			f.Comment(n, reviewer, mark+"\nis what I said")
		},
		"within a line": func(f *forgetest.Fake, n int) { f.ApproveByHand(n, reviewer); f.Comment(n, reviewer, "see "+mark) },
		"for another commit": func(f *forgetest.Fake, n int) {
			f.ApproveByHand(n, reviewer)
			f.Comment(n, reviewer, strings.Replace(mark, one, two, 1))
		},
		"before the same again": func(f *forgetest.Fake, n int) {
			f.ApproveByHand(n, reviewer)
			f.Comment(n, reviewer, mark)
			f.Push("a", two)
			f.Push("a", one)
		},
	} {
		for _, old := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", GitLab without times"}[old], func(t *testing.T) {
				f, c, n := gitlabChange(t)
				f.NoApprovalTimes = old
				do(f, n)
				approved(t, c, n, one, false)
				if err := c.Approve(t.Context(), n, one, "fine"); err != nil {
					t.Fatal(err)
				}
				approved(t, c, n, one, true)
			})
		}
	}
}

// An approval that is older than the commit does not count, whatever a note says.
func TestGitLabApprovalOlderThanTheCommit(t *testing.T) {
	f, c, n := gitlabChange(t)
	f.ApproveByHand(n, reviewer)
	f.Push("a", two)
	f.Comment(n, reviewer, "<!-- assay:approved-commit "+two+" -->")
	approved(t, c, n, two, false)
}

func TestGitLabPushDuringApproval(t *testing.T) {
	for _, old := range []bool{false, true} {
		f, c, n := gitlabChange(t)
		f.NoApprovalTimes = old
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, "/approve") {
				forge.ServeHTTP(w, r)
				return
			}
			// GitLab has compared the commit, the push lands, and then the approval is recorded.
			f.Push("a", two)
			f.ApproveByHand(n, reviewer)
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"approved_by":[{"user":{"username":%q}}]}`, reviewer)
		})
		if err := c.Approve(t.Context(), n, one, ""); err != nil {
			t.Fatal(err)
		}
		f.Around(nil)
		approved(t, c, n, one, false)
		approved(t, c, n, two, false)
	}
}

// The merge request is at the new commit already, but its new version is still in a queue.
func TestGitLabVersionStillMissing(t *testing.T) {
	f, c, n := gitlabChange(t)
	if err := c.Approve(t.Context(), n, one, ""); err != nil {
		t.Fatal(err)
	}
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if strings.HasSuffix(r.URL.Path, "/versions") {
			_, _ = fmt.Fprint(w, `[]`)
			return
		}
		forge.ServeHTTP(w, r)
	})
	approved(t, c, n, one, false)
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if strings.HasSuffix(r.URL.Path, "/versions") {
			_, _ = fmt.Fprintf(w, `[{"head_commit_sha":%q,"created_at":"2030-01-01T00:00:00Z"}]`, two)
			return
		}
		forge.ServeHTTP(w, r)
	})
	approved(t, c, n, one, false)
}

func TestGitLabMovedChange(t *testing.T) {
	f, c, n := gitlabChange(t)
	if err := c.Approve(t.Context(), n, two, ""); !errors.Is(err, forgechange.ErrMoved) {
		t.Fatalf("another commit: %v", err)
	}
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if r.Method == "POST" {
			f.Push("a", two)
		}
		forge.ServeHTTP(w, r)
	})
	if err := c.Approve(t.Context(), n, one, ""); !errors.Is(err, forgechange.ErrMoved) || errors.Is(err, forgechange.ErrRefused) {
		t.Fatalf("a push just before: %v", err)
	}
	approved(t, c, n, two, false)
}

// Right after a merge request is opened, GitLab may know neither its commit nor a version.
func TestGitLabNotReadyForApproval(t *testing.T) {
	for name, cut := range map[string]string{"commit": "/merge_requests/1", "version": "/versions"} {
		f, c, n := gitlabChange(t)
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			switch {
			case !strings.HasSuffix(r.URL.Path, cut):
				forge.ServeHTTP(w, r)
			case name == "version":
				_, _ = fmt.Fprint(w, `[]`)
			default:
				_, _ = fmt.Fprintf(w, `{"iid":%d,"state":"opened","sha":null,"source_branch":"a","source_project_id":7,"target_project_id":7}`, n)
			}
		})
		f.Requests()
		err := c.Approve(t.Context(), n, one, "")
		if err == nil || errors.Is(err, forgechange.ErrMoved) || errors.Is(err, forgechange.ErrRefused) {
			t.Errorf("no %s: %v", name, err)
		}
		for _, r := range f.Requests() {
			if !strings.HasPrefix(r, "GET ") {
				t.Errorf("no %s, and sent %s", name, r)
			}
		}
	}
}

// GitLab answers 409 also when it only hasn't noticed the push yet.
func TestGitLabConflictWithoutAMove(t *testing.T) {
	f, c, n := gitlabChange(t)
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if strings.HasSuffix(r.URL.Path, "/approve") {
			http.Error(w, `{"message":"SHA does not match HEAD of source branch"}`, http.StatusConflict)
			return
		}
		forge.ServeHTTP(w, r)
	})
	if err := c.Approve(t.Context(), n, one, ""); err == nil || errors.Is(err, forgechange.ErrMoved) || errors.Is(err, forgechange.ErrRefused) {
		t.Fatal(err)
	}
}

// GitLab may give a 409 for something else than the commit. Looking again wouldn't end that.
func TestGitLabOtherConflict(t *testing.T) {
	f, c, n := gitlabChange(t)
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if strings.HasSuffix(r.URL.Path, "/approve") {
			http.Error(w, `{"message":"the diff has changed"}`, http.StatusConflict)
			return
		}
		forge.ServeHTTP(w, r)
	})
	if err := c.Approve(t.Context(), n, one, ""); !errors.Is(err, forgechange.ErrRefused) || !strings.Contains(err.Error(), "the diff has changed") {
		t.Error(err)
	}
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if strings.HasSuffix(r.URL.Path, "/approve") {
			f.Push("a", two)
			http.Error(w, `{"message":"the diff has changed"}`, http.StatusConflict)
			return
		}
		forge.ServeHTTP(w, r)
	})
	if err := c.Approve(t.Context(), n, one, ""); !errors.Is(err, forgechange.ErrMoved) {
		t.Error(err)
	}

	// Nobody knows where the branch is when the look for it fails.
	for name, answer := range map[string]func(http.ResponseWriter){
		"paused": func(w http.ResponseWriter) {
			w.Header().Set("Retry-After", "30")
			http.Error(w, "Retry later", http.StatusTooManyRequests)
		},
		"broken": func(http.ResponseWriter) { panic(http.ErrAbortHandler) },
		"failed": func(w http.ResponseWriter) { http.Error(w, "{}", http.StatusInternalServerError) },
	} {
		f, c, n := gitlabChange(t)
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/approve"):
				http.Error(w, `{"message":"the diff has changed"}`, http.StatusConflict)
			case strings.Contains(r.URL.Path, "/repository/branches/"):
				answer(w)
			default:
				forge.ServeHTTP(w, r)
			}
		})
		err := c.Approve(t.Context(), n, one, "")
		var l forgechange.RateLimited
		if err == nil || errors.Is(err, forgechange.ErrRefused) || errors.Is(err, forgechange.ErrMoved) || errors.As(err, &l) != (name == "paused") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Nobody can tell where the branch of a fork is, so its change never counts as moved.
func TestApprovingAFork(t *testing.T) {
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		f.Push("a", one)
		n := f.Open(forgetest.Change{Branch: "a", Fork: true})
		err := landing(t, f.Config(reviewer)).Approve(t.Context(), n, two, "")
		if err == nil || errors.Is(err, forgechange.ErrMoved) || errors.Is(err, forgechange.ErrRefused) {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

// Another change than the one asked for, or one of another kind, is no answer.
func TestOddChanges(t *testing.T) {
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		f.Push("a", one)
		f.Open(forgetest.Change{Branch: "z"})
		c := landing(t, f.Config("worker"))
		f.Open(forgetest.Change{Branch: "a", Base: "other"})
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			switch {
			case r.Method == "POST" && kind == "github":
				http.Error(w, `{"message":"A pull request already exists"}`, http.StatusUnprocessableEntity)
			case r.Method == "POST":
				http.Error(w, `{"message":"Another open merge request already exists"}`, http.StatusConflict)
			default:
				r.URL.Path = strings.Replace(r.URL.Path, "/3", "/1", 1)
				r.URL.RawPath = strings.Replace(r.URL.RawPath, "/3", "/1", 1)
				forge.ServeHTTP(w, r)
			}
		})
		if n, err := c.OpenPR(t.Context(), "a", "t", ""); err == nil || errors.Is(err, forgechange.ErrRefused) {
			t.Errorf("%s: %d against another branch: %v", kind, n, err)
		}
		if open, err := c.IsOpen(t.Context(), 3); err == nil || !strings.Contains(err.Error(), "another number") {
			t.Errorf("%s: another change is open: %v, %v", kind, open, err)
		}
	}
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
			_, _ = fmt.Fprint(w, `[{"state":"open","body":"no number"}]`)
		})
		if got, err := landing(t, f.Config("worker")).OpenPRs(t.Context()); err == nil {
			t.Errorf("%s: a change without a number is passed over: %v", kind, got)
		}
	}
	f := forgetest.New(t, "github")
	f.Push("a", one)
	f.Open(forgetest.Change{Branch: "a"})
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if r.Method == "POST" {
			http.Error(w, `{"message":"Validation Failed: no commits between main and a"}`, http.StatusUnprocessableEntity)
			return
		}
		forge.ServeHTTP(w, r)
	})
	if n, err := landing(t, f.Config("worker")).OpenPR(t.Context(), "a", "t", ""); !errors.Is(err, forgechange.ErrRefused) {
		t.Errorf("another 422 gave %d, %v", n, err)
	}
	f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) { // its fork is gone
		_, _ = fmt.Fprint(w, `[{"number":1,"state":"open","head":{"ref":"a","repo":null},"base":{"ref":"main"}}]`)
	})
	if n, err := landing(t, f.Config("worker")).FindPR(t.Context(), "a"); n != 0 || err != nil {
		t.Errorf("a deleted fork's change: %d, %v", n, err)
	}
}

func TestApprovalRefused(t *testing.T) {
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		f.Push("a", one)
		n := f.Open(forgetest.Change{Branch: "a", Author: reviewer}) // GitHub refuses an author's own approval
		if kind == "gitlab" {
			f.End(n, "merged")
		}
		err := landing(t, f.Config(reviewer)).Approve(t.Context(), n, one, "")
		if !errors.Is(err, forgechange.ErrRefused) || len(f.Change(n).Texts()) != 0 {
			t.Errorf("%s: %v, %q", kind, err, f.Change(n).Texts())
		}
	}
}

func TestWho(t *testing.T) {
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		c := landing(t, f.Config(reviewer))
		if me, err := c.Who(t.Context()); err != nil || me.Number <= 0 {
			t.Errorf("%s: %+v, %v", kind, me, err)
		}
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			if strings.HasSuffix(r.URL.Path, "/self") {
				http.Error(w, "{}", http.StatusForbidden)
				return
			}
			forge.ServeHTTP(w, r)
		})
		if me, err := c.Who(t.Context()); err != nil || me.Login != reviewer || !me.Ends.IsZero() {
			t.Errorf("%s doesn't say when it ends: %+v, %v", kind, me, err)
		}
	}
}

// A service has nobody at a terminal, and what is in its environment may be meant for another program.
func TestLandingReadsNoEnvironment(t *testing.T) {
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GITLAB_TOKEN", "GH_HOST", "GITLAB_HOST"} {
		t.Setenv(k, "from-the-environment")
	}
	t.Setenv("GH_DEBUG", "api")
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old }()
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		if _, err := landing(t, f.Config(reviewer)).Ref(t.Context(), "main"); err != nil {
			t.Error(err)
		}
	}
	_ = w.Close()
	if out, _ := io.ReadAll(r); len(out) != 0 {
		t.Errorf("wrote to stderr: %s", out)
	}
}

// A GitLab that shows no approvals must not look like one where nobody has approved.
func TestGitLabWithoutApprovals(t *testing.T) {
	for _, body := range []string{"", "{}"} {
		f, c, n := gitlabChange(t)
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			switch {
			case !strings.HasSuffix(r.URL.Path, "/approvals"):
				forge.ServeHTTP(w, r)
			case body == "":
				http.Error(w, `{"message":"404 Not Found"}`, http.StatusNotFound)
			default:
				_, _ = fmt.Fprint(w, body)
			}
		})
		f.Requests()
		_, err := c.Approved(t.Context(), n, one, reviewer)
		for _, err := range []error{err, c.Approve(t.Context(), n, one, "")} {
			if !errors.Is(err, forgechange.ErrRefused) || !strings.Contains(err.Error(), "doesn't show approvals") {
				t.Errorf("%q: %v", body, err)
			}
		}
		for _, r := range f.Requests() {
			if !strings.HasPrefix(r, "GET ") {
				t.Errorf("sent %s", r)
			}
		}
	}
}

// replaced answers the requests that end in one of these paths, and leaves the rest to the fake.
func replaced(f *forgetest.Fake, answers map[string]string) {
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		for path, body := range answers {
			if method, end, _ := strings.Cut(path, " "); r.Method == method && strings.HasSuffix(r.URL.Path, end) {
				if body == "401" {
					w.WriteHeader(http.StatusUnauthorized)
				}
				_, _ = fmt.Fprint(w, body)
				return
			}
		}
		forge.ServeHTTP(w, r)
	})
}

// A repeat writes only what is missing.
func TestGitLabApprovesOnce(t *testing.T) {
	f, c, n := gitlabChange(t)
	for name, before := range map[string]func(){"approved": func() {}, "withdrawn": func() { f.Withdraw(n, reviewer) }} {
		if err := c.Approve(t.Context(), n, one, "fine"); err != nil {
			t.Fatal(err)
		}
		before()
		f.Requests()
		if err := c.Approve(t.Context(), n, one, "fine"); err != nil {
			t.Fatal(err)
		}
		approved(t, c, n, one, true)
		writes := strings.Count(strings.Join(f.Requests(), "\n"), "POST ")
		if texts := f.Change(n).Texts(); len(texts) != 1 || writes != map[string]int{"approved": 0, "withdrawn": 1}[name] {
			t.Errorf("%s: %d writes, texts %q", name, writes, texts)
		}
	}
}

// The opening was rejected for certain. So a refused search is a refusal, and one that failed is unknown.
func TestLandingOpensNoSecondOne(t *testing.T) {
	for _, kind := range kinds {
		for status, refused := range map[int]bool{http.StatusForbidden: true, http.StatusBadGateway: false} {
			f := forgetest.New(t, kind)
			f.Push("a", one)
			n := f.Open(forgetest.Change{Branch: "a"})
			f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
				if r.Method == "GET" && (strings.HasSuffix(r.URL.Path, "/pulls") || strings.HasSuffix(r.URL.Path, "/merge_requests")) {
					http.Error(w, "{}", status)
					return
				}
				forge.ServeHTTP(w, r)
			})
			c := landing(t, f.Config("worker"))
			if _, err := c.OpenPR(t.Context(), "a", "t", ""); err == nil || errors.Is(err, forgechange.ErrRefused) != refused {
				t.Errorf("%s %d: %v", kind, status, err)
			}
			f.Around(nil)
			if got, err := c.OpenPR(t.Context(), "a", "t", ""); err != nil || got != n {
				t.Errorf("%s: %d, %v; want %d", kind, got, err, n)
			}
		}
	}
}

func TestGitHubVersion(t *testing.T) {
	for _, kind := range kinds {
		f, asked := forgetest.New(t, kind), 0
		n := f.Open(forgetest.Change{Branch: "a"})
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			asked++
			if got := r.Header.Get("X-GitHub-Api-Version"); got != map[string]string{"github": "2022-11-28"}[kind] {
				t.Errorf("%s %s: version %q", kind, r.Method, got)
			}
			forge.ServeHTTP(w, r)
		})
		c := landing(t, f.Config("worker"))
		if _, err := c.IsOpen(t.Context(), n); err != nil {
			t.Error(err)
		}
		if err := c.ClosePR(t.Context(), n); err != nil || asked < 2 {
			t.Error(asked, err)
		}
	}
}

// A forge may refuse to close what is closed. That is still what was asked for.
func TestClosingRefused(t *testing.T) {
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		closed, open := f.Open(forgetest.Change{Branch: "a"}), f.Open(forgetest.Change{Branch: "b"})
		f.End(closed, "closed")
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			if r.Method != "GET" {
				http.Error(w, "{}", http.StatusUnprocessableEntity)
				return
			}
			forge.ServeHTTP(w, r)
		})
		c := landing(t, f.Config("worker"))
		if err := c.ClosePR(t.Context(), closed); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
		if err := c.ClosePR(t.Context(), open); !errors.Is(err, forgechange.ErrRefused) {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestGitLabOddAnswers(t *testing.T) {
	f, c, n := gitlabChange(t)
	f.ApproveByHand(n, reviewer)
	replaced(f, map[string]string{"GET /notes": fmt.Sprintf(`[{"system":true,"author":{"username":%q},"created_at":"2031-01-01T00:00:00Z","body":"<!-- assay:approved-commit %s -->"}]`, reviewer, one)})
	approved(t, c, n, one, false)

	if err := c.Approve(t.Context(), n, one, ""); err != nil {
		t.Fatal(err)
	}
	f.Around(nil)
	approved(t, c, n, one, true)
	replaced(f, map[string]string{"GET /merge_requests/1": fmt.Sprintf(`{"iid":1,"state":"opened","sha":%q}`, two)})
	approved(t, c, n, one, false)
	f, c, n = gitlabChange(t)
	replaced(f, map[string]string{"POST /notes": "{}"})
	if err := c.Approve(t.Context(), n, one, ""); err == nil {
		t.Error("a note without a number")
	}
	replaced(f, map[string]string{"GET /user": "{}"})
	if me, err := c.Who(t.Context()); err == nil {
		t.Errorf("%+v is nobody", me)
	}
	f, c, n = gitlabChange(t)
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if strings.HasSuffix(r.URL.Path, "/approve") {
			replaced(f, map[string]string{"GET /user": "401"}) // the credential ends just now
			http.Error(w, "{}", http.StatusUnauthorized)
			return
		}
		forge.ServeHTTP(w, r)
	})
	if err := c.Approve(t.Context(), n, one, ""); err == nil || errors.Is(err, forgechange.ErrRefused) {
		t.Errorf("a bad credential: %v", err)
	}
}

func TestGitLabTakesARefusedCloseOrDraftForWhatItIs(t *testing.T) {
	f, c, n := gitlabChange(t)
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if r.Method == "GET" {
			forge.ServeHTTP(w, r)
			return
		}
		_, _ = fmt.Fprint(w, `{"iid":9,"state":"opened","draft":false}`)
	})
	if err := c.ClosePR(t.Context(), n); err == nil || errors.Is(err, forgechange.ErrRefused) {
		t.Errorf("closing left it open: %v", err)
	}
	f.Push("b", two)
	if n, err := c.OpenPR(t.Context(), "b", "t", ""); err == nil {
		t.Errorf("%d is no draft", n)
	}
}

func TestGitHubApproval(t *testing.T) {
	f := forgetest.New(t, "github")
	f.Push("a", one)
	n := f.Open(forgetest.Change{Branch: "a"})
	c := landing(t, f.Config(reviewer))
	for _, state := range []string{"CHANGES_REQUESTED", "DISMISSED", "COMMENTED"} {
		f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
			_, _ = fmt.Fprintf(w, `[{"state":%q,"commit_id":%q,"user":{"login":%q}}]`, state, one, reviewer)
		})
		approved(t, c, n, one, false)
	}
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if r.Method == "GET" {
			forge.ServeHTTP(w, r)
			return
		}
		_, _ = fmt.Fprintf(w, `{"state":"APPROVED","commit_id":%q}`, two)
	})
	if err := c.Approve(t.Context(), n, one, ""); err == nil || !strings.Contains(err.Error(), "another commit") {
		t.Error("the review is of another commit")
	}
}

// Before it approves, it looks where the change is. An old commit isn't approved, and a change that lags behind its branch is no move.
func TestGitHubApprovesOnlyTheHead(t *testing.T) {
	f := forgetest.New(t, "github")
	f.Push("a", two)
	n := f.Open(forgetest.Change{Branch: "a"})
	c := landing(t, f.Config(reviewer))
	try := func(sha string, moved bool) {
		t.Helper()
		f.Requests()
		if err := c.Approve(t.Context(), n, sha, ""); err == nil || errors.Is(err, forgechange.ErrMoved) != moved || errors.Is(err, forgechange.ErrRefused) {
			t.Errorf("%s: %v", sha[:8], err)
		}
		if all := strings.Join(f.Requests(), "\n"); strings.Contains(all, "POST") {
			t.Errorf("%s: wrote:\n%s", sha[:8], all)
		}
	}
	try(one, true)
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if strings.HasSuffix(r.URL.Path, fmt.Sprint("/pulls/", n)) {
			_, _ = fmt.Fprintf(w, `{"number":%d,"state":"open","head":{"ref":"a","sha":%q,"repo":{"full_name":"example-org/service"}},"base":{"ref":"main"}}`, n, one)
			return
		}
		forge.ServeHTTP(w, r)
	})
	try(two, false)
}

func TestGitHubReviewThatIsNoApproval(t *testing.T) {
	f := forgetest.New(t, "github")
	f.Push("a", one)
	n := f.Open(forgetest.Change{Branch: "a"})
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		if r.Method == "POST" {
			_, _ = fmt.Fprintf(w, `{"id":1,"state":"PENDING","commit_id":%q}`, one)
			return
		}
		forge.ServeHTTP(w, r)
	})
	if err := landing(t, f.Config(reviewer)).Approve(t.Context(), n, one, ""); err == nil || errors.Is(err, forgechange.ErrRefused) || errors.Is(err, forgechange.ErrMoved) {
		t.Errorf("a review that approves nothing: %v", err)
	}
}

func TestErrorIsOneLine(t *testing.T) {
	const answer = "begin\r\n2030-01-01 INFO approved\u2028next\u0085next\u2029next\v\x1b[31m\u009b2J\u202e\u2066\u200b\ufeffend"
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
			http.Error(w, answer, http.StatusBadGateway)
		})
		_, err := landing(t, f.Config("worker")).Ref(t.Context(), "a")
		if err == nil || !strings.Contains(err.Error(), "begin 2030-01-01 INFO approved next next next") || !strings.HasSuffix(err.Error(), "end") {
			t.Fatalf("%s: %q", kind, err)
		}
		for _, r := range err.Error() {
			if r != ' ' && !unicode.IsGraphic(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf) {
				t.Errorf("%s: %U is in the error %q", kind, r, err)
			}
		}
	}
}

func TestEmptyPagesAreReadTwice(t *testing.T) {
	for _, kind := range kinds {
		f, asked := forgetest.New(t, kind), 0
		f.Around(func(w http.ResponseWriter, r *http.Request, _ http.Handler) {
			if asked++; r.URL.Query().Get("page") != "2" {
				w.Header().Set("Link", `<https://example.org/?page=2>; rel="next"`)
			}
			_, _ = fmt.Fprint(w, "[]")
		})
		if got, err := landing(t, f.Config("worker")).OpenPRs(t.Context()); err != nil || len(got) > 0 || asked != 4 {
			t.Errorf("%s: %v, %v after %d requests, want 4", kind, got, err, asked)
		}
	}
}

// A forge allows characters in the name of a branch that can't be seen or turn the direction of a line.
func TestErrorIsOneLineWithAnyName(t *testing.T) {
	const branch = "a\u202eb\u200bc\u0085d\u2028e\ufe0ff\u3164g\u034fh"
	plain := func(err error) {
		t.Helper()
		if err == nil || strings.ContainsAny(err.Error(), "\n\u202e\u200b\u0085\u2028\ufe0f\u3164\u034f") {
			t.Errorf("not one plain line: %q", err)
		}
	}
	for _, kind := range kinds {
		f := forgetest.New(t, kind)
		_, err := landing(t, f.Config("worker")).Ref(t.Context(), branch+" ")
		plain(err)
		cfg := f.Config("worker")
		cfg.Repository = branch
		_, err = forgechange.NewLanding(cfg)
		plain(err)
		for _, tc := range []struct {
			forges, branch, posted, says string
			refused                      map[string]int
		}{
			{"github gitlab", `{}`, "", "the answer for branch", nil},
			{"github", "", "", "isn't there", nil},
			{"gitlab", "", "", "doesn't show the branch", nil},
			{"github gitlab", "ok", `{}`, "no number for", nil},
			{"gitlab", "ok", `{"iid":7}`, "not as a draft", nil},
			{"github gitlab", "ok", `{"message":"already exists"}`, "is not in the list", map[string]int{"github": 422, "gitlab": 409}},
			{"gitlab", "ok", `{"message":"source branch does not exist"}`, "yet: look again", map[string]int{"gitlab": 400}},
		} {
			f := forgetest.New(t, kind)
			f.Around(func(w http.ResponseWriter, r *http.Request, _ http.Handler) {
				switch {
				case r.Method == "POST":
					w.WriteHeader(cmp.Or(tc.refused[kind], http.StatusOK))
					_, _ = fmt.Fprint(w, tc.posted)
				case strings.HasSuffix(r.URL.Path, "/pulls") || strings.HasSuffix(r.URL.Path, "/merge_requests"):
					_, _ = fmt.Fprint(w, "[]")
				case tc.branch == "" && strings.Contains(r.URL.Path, "a\u202eb"):
					http.Error(w, `{"message":"404 Branch Not Found"}`, http.StatusNotFound)
				case tc.branch == "ok":
					_, _ = fmt.Fprintf(w, `{"ref":%q,"name":%q,"object":{"sha":%q},"commit":{"id":%[3]q}}`, "refs/heads/"+branch, branch, one)
				default:
					_, _ = fmt.Fprint(w, `{}`)
				}
			})
			c, seen := landing(t, f.Config("worker")), false
			_, ref := c.Ref(t.Context(), branch)
			_, open := c.OpenPR(t.Context(), branch, "t", "")
			for _, err := range []error{ref, open} {
				if err != nil {
					plain(err)
					seen = seen || strings.Contains(err.Error(), tc.says)
				}
			}
			if !seen && strings.Contains(tc.forges, kind) {
				t.Errorf("%s: no error says %q: %v, %v", kind, tc.says, ref, open)
			}
		}
	}
}

// The text of an error may show the forge's answer. The errors within may not, since a caller who checks the text doesn't see them.
// Every request of every call gets each of these answers once.
func TestAnswerStaysOutOfInnerErrors(t *testing.T) {
	const marker = "words-of-the-forge"
	bodies := []string{marker, `{"message":"` + marker + `","error":"` + marker + `"}`, `[{"message":"` + marker + `"}`}
	calls := map[string]func(ctx context.Context, c *forgechange.Landing, old, current int) error{
		"Ref": func(ctx context.Context, c *forgechange.Landing, _, _ int) error {
			_, err := c.Ref(ctx, "a")
			return err
		},
		"no Ref": func(ctx context.Context, c *forgechange.Landing, _, _ int) error {
			_, err := c.Ref(ctx, "none")
			return err
		},
		"FindPR": func(ctx context.Context, c *forgechange.Landing, _, _ int) error {
			_, err := c.FindPR(ctx, "a")
			return err
		},
		"OpenPR": func(ctx context.Context, c *forgechange.Landing, _, _ int) error {
			_, err := c.OpenPR(ctx, "new", "t", "b")
			return err
		},
		"again": func(ctx context.Context, c *forgechange.Landing, _, _ int) error {
			_, err := c.OpenPR(ctx, "a", "t", "b")
			return err
		},
		"ClosePR": func(ctx context.Context, c *forgechange.Landing, old, _ int) error { return c.ClosePR(ctx, old) },
		"IsOpen": func(ctx context.Context, c *forgechange.Landing, old, _ int) error {
			_, err := c.IsOpen(ctx, old)
			return err
		},
		"Approved": func(ctx context.Context, c *forgechange.Landing, _, current int) error {
			_, err := c.Approved(ctx, current, one, reviewer)
			return err
		},
		"Approve": func(ctx context.Context, c *forgechange.Landing, old, _ int) error {
			return c.Approve(ctx, old, two, "b")
		},
		"Approve old": func(ctx context.Context, c *forgechange.Landing, old, _ int) error {
			return c.Approve(ctx, old, one, "b")
		},
		"OpenPRs": func(ctx context.Context, c *forgechange.Landing, _, _ int) error {
			_, err := c.OpenPRs(ctx)
			return err
		},
		"Who": func(ctx context.Context, c *forgechange.Landing, _, _ int) error { _, err := c.Who(ctx); return err },
	}
	for _, kind := range kinds {
		shown := 0
		for op, call := range calls {
			for _, status := range []int{200, 303, 400, 401, 403, 404, 409, 422, 429, 500} {
				for b, body := range bodies {
					if status != 200 && b != 1 {
						continue // only a good status makes the client read the body as what it asked for
					}
					for fail := 1; ; fail++ {
						f := forgetest.New(t, kind)
						c := landing(t, f.Config(reviewer))
						f.Push("a", one)
						f.Push("b", one)
						f.Push("new", one)
						old, current := f.Open(forgetest.Change{Branch: "a"}), f.Open(forgetest.Change{Branch: "b"})
						for _, n := range []int{old, current} {
							if err := c.Approve(t.Context(), n, one, ""); err != nil {
								t.Fatal(err)
							}
						}
						f.Push("a", two)
						if op == "OpenPRs" { // two pages, and the look back
							for i := range 100 {
								f.Open(forgetest.Change{Branch: fmt.Sprint("c", i)})
							}
						}
						asked := 0
						f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
							if asked++; asked != fail {
								forge.ServeHTTP(w, r)
								return
							}
							w.WriteHeader(status)
							_, _ = io.WriteString(w, body)
						})
						err := call(t.Context(), c, old, current)
						for _, in := range forgetest.Within(err) {
							if strings.Contains(in.Error(), marker) {
								t.Errorf("%s: %s, request %d, %d, body %d: within the error: %v", kind, op, fail, status, b, in)
							}
						}
						if err != nil && strings.Contains(err.Error(), marker) {
							shown++
						}
						if asked < fail {
							break
						}
					}
				}
			}
		}
		if shown == 0 {
			t.Errorf("%s: no error had the answer in its text, so this test looked at nothing", kind)
		}
	}
}

func TestLandingPauseHasAnEnd(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"7200": time.Hour, "9223372036854775807": time.Hour, "99999999999999999999999": time.Hour, "1e400": time.Hour,
		time.Now().Add(100 * 24 * time.Hour).UTC().Format(http.TimeFormat): time.Hour,
		"-5": time.Second, "NaN": time.Second, "soon": time.Second, "": time.Second, // what can't be read leaves the reset, which is long over
	} {
		for _, kind := range kinds {
			f := forgetest.New(t, kind)
			f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
				w.Header().Set("Retry-After", value)
				w.Header().Set("RateLimit-Reset", "1")
				w.Header().Set("X-RateLimit-Reset", "1")
				w.Header().Set("X-RateLimit-Remaining", "0")
				http.Error(w, "Retry later", http.StatusTooManyRequests)
			})
			_, err := landing(t, f.Config(reviewer)).Ref(t.Context(), "a")
			var l forgechange.RateLimited
			if !errors.As(err, &l) || l.After != want {
				t.Errorf("%s %q: %v; want %v", kind, value, err, want)
			}
		}
	}
}

func TestGitHubLimits(t *testing.T) {
	f := forgetest.New(t, "github")
	c := landing(t, f.Config(reviewer))
	for name, tc := range map[string]struct {
		header, body string
		pause        time.Duration
	}{
		"date":      {"Retry-After: " + time.Now().Add(30*time.Second).UTC().Format(http.TimeFormat), "{}", 30 * time.Second},
		"used up":   {"X-Ratelimit-Remaining: 0", "{}", time.Minute},
		"secondary": {"", `{"message":"You have exceeded a secondary rate limit"}`, time.Minute},
	} {
		f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
			if k, v, ok := strings.Cut(tc.header, ": "); ok {
				w.Header().Set(k, v)
			}
			http.Error(w, tc.body, http.StatusForbidden)
		})
		_, err := c.OpenPR(t.Context(), "a", "t", "b")
		var l forgechange.RateLimited
		if !errors.As(err, &l) || l.After > tc.pause || l.After < tc.pause-3*time.Second {
			t.Errorf("%s: %v", name, err)
		}
	}
	// GitHub sends the end of its window with every answer. While requests remain, that isn't what the limit is about.
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		for _, ends := range []time.Duration{3 * time.Second, 50 * time.Minute} {
			for remaining, least := range map[string]time.Duration{"4000": time.Minute, "": time.Minute, "0": max(ends-10*time.Second, time.Second)} {
				f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
					if remaining != "" {
						w.Header().Set("X-Ratelimit-Remaining", remaining)
					}
					w.Header().Set("X-Ratelimit-Reset", strconv.FormatInt(time.Now().Add(ends).Unix(), 10))
					http.Error(w, `{"message":"You have exceeded a secondary rate limit"}`, status)
				})
				_, err := c.OpenPR(t.Context(), "a", "t", "b")
				var l forgechange.RateLimited
				if !errors.As(err, &l) || l.After < least || l.After > max(least, ends) && remaining == "0" || l.After != least && remaining != "0" {
					t.Errorf("%d, %q remaining, the window ends in %v: %v", status, remaining, ends, err)
				}
			}
		}
	}
	reset := strconv.FormatInt(time.Now().Add(90*time.Second).Unix(), 10)
	for kind, header := range map[string]string{"github": "X-Ratelimit-Reset", "gitlab": "RateLimit-Reset"} {
		f := forgetest.New(t, kind)
		f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
			w.Header().Set("X-Ratelimit-Remaining", "0")
			w.Header().Set(header, reset)
			http.Error(w, "Retry later", http.StatusTooManyRequests)
		})
		_, err := landing(t, f.Config(reviewer)).Ref(t.Context(), "a")
		var l forgechange.RateLimited
		if !errors.As(err, &l) || l.After < 80*time.Second || l.After > 90*time.Second {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

type seen struct{ urls []string }

func (s *seen) RoundTrip(r *http.Request) (*http.Response, error) {
	s.urls = append(s.urls, r.URL.String())
	return nil, errors.New("no network here")
}

func TestLandingConfig(t *testing.T) {
	tokens := forgechange.TokenFunc(func(context.Context) (string, error) { return forgetest.Token("a"), nil })
	for _, tc := range []struct{ forge, url, repo, want string }{
		{"github", "https://api.github.com", "o/r", "https://api.github.com/repos/o/r/git/ref/heads/x/y"},
		{"github", "https://git.example.com:8443/api/v3/", "o/r.x", "https://git.example.com:8443/api/v3/repos/o/r.x/git/ref/heads/x/y"},
		{"gitlab", "https://git.example.com:8443/lab/", "g/s/t/r", "https://git.example.com:8443/lab/api/v4/projects/g%2Fs%2Ft%2Fr/repository/branches/x%2Fy"},
		{"gitlab", "https://gitlab.com", "g/r", "https://gitlab.com/api/v4/projects/g%2Fr/repository/branches/x%2Fy"},
	} {
		s := &seen{}
		c := landing(t, forgechange.LandingConfig{Forge: tc.forge, URL: tc.url, Repository: tc.repo, Tokens: tokens, HTTPClient: &http.Client{Transport: s}})
		_, _ = c.Ref(t.Context(), "x/y")
		if len(s.urls) != 1 || s.urls[0] != tc.want {
			t.Errorf("asked %q, want %s", s.urls, tc.want)
		}
	}
	for name, change := range map[string]func(*forgechange.LandingConfig){
		"no forge":            func(c *forgechange.LandingConfig) { c.Forge = "gitea" },
		"no tokens":           func(c *forgechange.LandingConfig) { c.Tokens = nil },
		"http":                func(c *forgechange.LandingConfig) { c.URL = "http://git.example.com" },
		"credential":          func(c *forgechange.LandingConfig) { c.URL = "https://a:b@git.example.com" },
		"query":               func(c *forgechange.LandingConfig) { c.URL = "https://git.example.com/?a=b" },
		"dots":                func(c *forgechange.LandingConfig) { c.URL = "https://git.example.com/a/../b" },
		"escaped":             func(c *forgechange.LandingConfig) { c.URL = "https://git.example.com/a%2Fb" },
		"line":                func(c *forgechange.LandingConfig) { c.URL = "https://git.example.com/a\nb" },
		"no owner":            func(c *forgechange.LandingConfig) { c.Repository = "r" },
		"empty group":         func(c *forgechange.LandingConfig) { c.Repository = "g//r" },
		"dots in the project": func(c *forgechange.LandingConfig) { c.Repository = "g/../r" },
		"escaped project":     func(c *forgechange.LandingConfig) { c.Repository = "g/r%2Fx" },
	} {
		cfg := forgechange.LandingConfig{Forge: "gitlab", URL: "https://git.example.com", Repository: "g/r", Tokens: tokens}
		change(&cfg)
		if _, err := forgechange.NewLanding(cfg); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	cfg := forgechange.LandingConfig{Forge: "github", URL: "https://api.github.com", Repository: "g/s/r", Tokens: tokens}
	if _, err := forgechange.NewLanding(cfg); err == nil {
		t.Error("GitHub has no subgroups")
	}
}

// GitHub keeps showing an approval that the same account took back.
func TestGitHubApprovalTakenBack(t *testing.T) {
	f := forgetest.New(t, "github")
	n := f.Open(forgetest.Change{Branch: "a"})
	c := landing(t, f.Config(reviewer))
	row := func(state, sha, login string) string {
		return fmt.Sprintf(`{"state":%q,"commit_id":%q,"user":{"login":%q}}`, state, sha, login)
	}
	for name, tc := range map[string]struct {
		later string
		want  bool
	}{
		"changes requested":           {row("CHANGES_REQUESTED", one, reviewer), false},
		"the same at another commit":  {row("CHANGES_REQUESTED", two, reviewer), false},
		"that request was dismissed":  {row("DISMISSED", one, reviewer), false},
		"a state that nobody knows":   {row("REVOKED", one, reviewer), false},
		"no state":                    {row("", one, reviewer), false},
		"not sent yet":                {row("PENDING", one, reviewer), true},
		"approved again":              {row("CHANGES_REQUESTED", one, reviewer) + "," + row("APPROVED", one, reviewer), true},
		"a comment":                   {row("COMMENTED", one, reviewer), true},
		"another commit approved too": {row("APPROVED", two, reviewer), true},
		"somebody else asks":          {row("CHANGES_REQUESTED", one, "stranger"), true},
	} {
		f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
			_, _ = fmt.Fprintf(w, "[%s,%s]", row("APPROVED", one, reviewer), tc.later)
		})
		if got, err := c.Approved(t.Context(), n, one, reviewer); err != nil || got != tc.want {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}
