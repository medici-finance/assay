package forgetest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/forgechange"
)

// Client is what the cases ask for. *forgechange.Landing is one; a service with other signatures gives an adapter.
type Client interface {
	Ref(ctx context.Context, branch string) (string, error)
	FindPR(ctx context.Context, branch string) (int, error)
	OpenPR(ctx context.Context, branch, title, body string) (int, error)
	ClosePR(ctx context.Context, n int) error
	IsOpen(ctx context.Context, n int) (bool, error)
	Approved(ctx context.Context, n int, sha, login string) (bool, error)
	Approve(ctx context.Context, n int, sha, body string) error
	OpenPRs(ctx context.Context) ([]forgechange.OpenPR, error)
	Who(ctx context.Context) (forgechange.LandingAccount, error) // the cases don't look at the number
}

// Outcomes are the client's own errors, where they aren't those of forgechange.
type Outcomes struct {
	Refused error
	Moved   error
	// Paused returns the pause that an error asks for.
	Paused func(error) (time.Duration, bool)
}

type suite struct {
	kind string
	dial func(*testing.T, forgechange.LandingConfig) Client
	out  Outcomes
}

// Run holds a client to its promises on one kind of forge, github or gitlab.
func Run(t *testing.T, kind string, dial func(*testing.T, forgechange.LandingConfig) Client, out Outcomes) {
	if out.Moved == nil {
		out.Moved = forgechange.ErrMoved
	}
	if out.Refused == nil {
		out.Refused = forgechange.ErrRefused
	}
	if out.Paused == nil {
		out.Paused = func(err error) (time.Duration, bool) {
			var l forgechange.RateLimited
			return l.After, errors.As(err, &l)
		}
	}
	s := suite{kind, dial, out}
	for _, c := range []struct {
		name string
		run  func(suite, *testing.T)
	}{
		{"a branch", suite.ref},
		{"a hidden repository is not an absent branch", suite.hidden},
		{"finding a change", suite.find},
		{"opening a change", suite.open},
		{"closing a change", suite.close},
		{"approving a commit", suite.approve},
		{"approving right after a push", suite.behind},
		{"every open change", suite.openPRs},
		{"an endless list", suite.endless},
		{"a list that moves", suite.moving},
		{"a list that breaks off", suite.brokenPage},
		{"a change that comes back", suite.returning},
		{"many changes from forks are closed", suite.strangers},
		{"no command in a text", suite.commands},
		{"each outcome of each call", suite.outcomes},
		{"a lost answer", suite.lost},
		{"whose credential", suite.who},
		{"the caller gives up", suite.cancelled},
		{"a credential for every request", suite.credentials},
		{"no secret in an error", suite.secrets},
		{"no redirect", suite.redirect},
		{"a write that is sent elsewhere", suite.seeOther},
		{"bad names", suite.badNames},
		{"many at a time", suite.concurrent},
	} {
		t.Run(c.name, func(t *testing.T) { c.run(s, t) })
	}
}

const (
	worker, reviewer = "worker", "review-robot"
)

func (s suite) start(t *testing.T) (*Fake, Client, Client) {
	t.Helper()
	f := New(t, s.kind)
	return f, s.dial(t, f.Config(worker)), s.dial(t, f.Config(reviewer))
}

func must[T any](t *testing.T, want T) func(T, error) {
	t.Helper()
	return func(got T, err error) {
		t.Helper()
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, %v; want %v", got, err, want)
		}
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// unknown wants an error that promises nothing: neither that nothing was written, nor when to go on.
func (s suite) unknown(t *testing.T, err error) {
	t.Helper()
	if _, paused := s.out.Paused(err); err == nil || paused || errors.Is(err, s.out.Refused) {
		t.Fatalf("want an error with an unknown outcome, got %v", err)
	}
}

func (s suite) ref(t *testing.T) {
	f, c, _ := s.start(t)
	f.Push("fleet/a-1.2", SHA("one"))
	must(t, SHA("one"))(c.Ref(t.Context(), "fleet/a-1.2"))
	must(t, "")(c.Ref(t.Context(), "fleet/a"))
	f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
		_, _ = fmt.Fprintf(w, `{"ref":"refs/heads/other","name":"other","object":{"sha":%q},"commit":{"id":%[1]q}}`, SHA("one"))
	})
	_, err := c.Ref(t.Context(), "fleet/a-1.2")
	s.unknown(t, err)
}

func (s suite) hidden(t *testing.T) {
	f, c, _ := s.start(t)
	f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) { http.Error(w, "{}", http.StatusNotFound) })
	if sha, err := c.Ref(t.Context(), "main"); err == nil {
		t.Fatalf("got %q for a branch of a repository that the account can't see", sha)
	}
	if s.kind == "github" { // only the repository itself shows that it can be seen
		for _, answer := range []string{`null`, `{}`, `{"full_name":""}`, `{"full_name":"example-org/other"}`} {
			f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
				if strings.Contains(r.URL.Path, "/git/ref/") {
					forge.ServeHTTP(w, r)
					return
				}
				_, _ = fmt.Fprint(w, answer)
			})
			_, err := c.Ref(t.Context(), "missing")
			s.unknown(t, err)
		}
		return
	}
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) { // the project is there, but not its code
		if strings.Contains(r.URL.Path, "/repository/") {
			http.Error(w, `{"message":"404 Repository Not Found"}`, http.StatusNotFound)
			return
		}
		forge.ServeHTTP(w, r)
	})
	if sha, err := c.Ref(t.Context(), "main"); err == nil {
		t.Fatalf("got %q for a branch that the account can't see", sha)
	}
}

func (s suite) find(t *testing.T) {
	f, c, _ := s.start(t)
	must(t, 0)(c.FindPR(t.Context(), "a"))
	f.Open(Change{Branch: "a", Fork: true})
	f.Open(Change{Branch: "ab"})
	must(t, 0)(c.FindPR(t.Context(), "a"))
	open := f.Open(Change{Branch: "a"})
	closed := f.Open(Change{Branch: "a"})
	merged := f.Open(Change{Branch: "a"})
	f.End(closed, "closed")
	f.End(merged, "merged")
	must(t, open)(c.FindPR(t.Context(), "a"))
	elsewhere := f.Open(Change{Branch: "a", Base: "other"})
	must(t, open)(c.FindPR(t.Context(), "a"))
	f.End(open, "closed")
	must(t, elsewhere)(c.FindPR(t.Context(), "a"))
	f.End(elsewhere, "closed")
	must(t, elsewhere)(c.FindPR(t.Context(), "a"))
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) { // a forge that ignores the filter
		q := r.URL.Query()
		q.Del("head")
		q.Del("source_branch")
		r.URL.RawQuery = q.Encode()
		forge.ServeHTTP(w, r)
	})
	must(t, 0)(c.FindPR(t.Context(), "nobody"))
}

func (s suite) open(t *testing.T) {
	f, c, _ := s.start(t)
	f.Push("a", SHA("one"))
	body := "Brief: a\r\n/approve\n /merge\n\r/close"
	n, err := c.OpenPR(t.Context(), "a", "Add a", body)
	ok(t, err)
	got := f.Change(n)
	if !got.Draft || got.Base != "main" || got.State != "open" || !strings.HasSuffix(got.Title, "Add a") || !strings.HasPrefix(got.Body, "Brief: a") || got.Author != worker {
		t.Fatalf("%+v", got)
	}
	if len(got.Commands) > 0 || !strings.Contains(got.Body, "/approve") {
		t.Fatalf("the forge ran %q out of the text, and left %q", got.Commands, got.Body)
	}
	must(t, n)(c.OpenPR(t.Context(), "a", "Add a", body))
	f.End(n, "closed")
	must(t, n+1)(c.OpenPR(t.Context(), "a", "Add a", body))
	_, err = c.OpenPR(t.Context(), "missing", "Add a", body)
	if n, look := c.FindPR(t.Context(), "missing"); err == nil || look != nil || n != 0 {
		t.Fatalf("opened %d for a branch that isn't there: %v, %v", n, err, look)
	}
	f.Push("long", SHA("two"))
	n, err = c.OpenPR(t.Context(), "long", strings.Repeat("ü", 240)+" end of it", "")
	ok(t, err)
	if got := f.Change(n); !got.Draft || !strings.Contains(got.Title, strings.Repeat("ü", 240)) {
		t.Fatalf("a long title became %q", got.Title)
	}
}

func (s suite) close(t *testing.T) {
	f, c, _ := s.start(t)
	n, merged := f.Open(Change{Branch: "a"}), f.Open(Change{Branch: "b"})
	f.End(merged, "merged")
	must(t, true)(c.IsOpen(t.Context(), n))
	ok(t, c.ClosePR(t.Context(), n))
	must(t, false)(c.IsOpen(t.Context(), n))
	ok(t, c.ClosePR(t.Context(), n))
	must(t, false)(c.IsOpen(t.Context(), merged))
	ok(t, c.ClosePR(t.Context(), merged))
	if f.Change(merged).State != "merged" {
		t.Fatal("a merged change was changed")
	}
	if err := c.ClosePR(t.Context(), 99); err == nil {
		t.Fatal("closed a change that isn't there")
	}
}

// commands puts something that can't be seen before a command, at the start of a text and later.
func (s suite) commands(t *testing.T) {
	f, c, r := s.start(t)
	for i, lead := range []string{"", " ", "\t", "\r", "\v", "\f", "\x00", "\x1b", "\u0085", "\u00a0", "\u00ad", "\u034f", "\u115f", "\u1680", "\u2003", "\u200b", "\u200e", "\u2028",
		"\u2029", "\u202e", "\u2060", "\u3000", "\u3164", "\ufe0f", "\ufeff", "\u00a0\ufeff \u200b", "\n\u00a0", "\u00a0\n"} {
		branch := fmt.Sprint("b", i)
		f.Push(branch, SHA("one"))
		body := lead + "/close\ntext\n" + lead + "/Merge\r/ready\r\n" + lead + "/draft"
		n, err := c.OpenPR(t.Context(), branch, "t", body)
		ok(t, err)
		ok(t, r.Approve(t.Context(), n, SHA("one"), body))
		must(t, true)(r.Approved(t.Context(), n, SHA("one"), reviewer))
		got := f.Change(n)
		if len(got.Commands) > 0 {
			t.Errorf("behind %q the forge ran %q", lead, got.Commands)
		}
		for _, text := range append(got.Texts(), got.Body) {
			if !strings.Contains(text, "/close") || !strings.Contains(text, "/Merge") {
				t.Errorf("behind %q the text became %q", lead, text)
			}
		}
	}
}

func (s suite) approve(t *testing.T) {
	f, c, r := s.start(t)
	one, two := SHA("one"), SHA("two")
	f.Push("a", one)
	n, err := c.OpenPR(t.Context(), "a", "Add a", "")
	ok(t, err)
	must(t, false)(c.Approved(t.Context(), n, one, reviewer))
	ok(t, r.Approve(t.Context(), n, one, "looks good\n/merge"))
	if cmds := f.Change(n).Commands; len(cmds) > 0 {
		t.Fatalf("the forge ran %q out of the text", cmds)
	}
	must(t, true)(c.Approved(t.Context(), n, one, reviewer))
	must(t, true)(c.Approved(t.Context(), n, one, strings.ToUpper(reviewer)))
	must(t, false)(c.Approved(t.Context(), n, one, worker))
	must(t, false)(c.Approved(t.Context(), n, two, reviewer))
	texts := f.Change(n).Texts()
	if len(texts) != 1 || !strings.HasPrefix(texts[0], "looks good\n") {
		t.Fatalf("the text of the approval became %q", texts)
	}
	ok(t, r.Approve(t.Context(), n, one, "again"))
	must(t, true)(c.Approved(t.Context(), n, one, reviewer))

	f.Push("a", two)
	must(t, false)(c.Approved(t.Context(), n, two, reviewer))
	if err := r.Approve(t.Context(), n, one, "late"); !errors.Is(err, s.out.Moved) {
		t.Fatalf("approving the commit before: %v", err)
	}
	must(t, false)(c.Approved(t.Context(), n, two, reviewer))
	ok(t, r.Approve(t.Context(), n, two, ""))
	must(t, true)(c.Approved(t.Context(), n, two, reviewer))
	f.End(n, "merged")
	f.Push("a", SHA("three"))
	must(t, false)(c.Approved(t.Context(), n, SHA("three"), reviewer))
}

// behind: until the forge has noticed a push, its answer has to be unknown, and never that the commit has moved.
func (s suite) behind(t *testing.T) {
	f, c, r := s.start(t)
	one, two := SHA("one"), SHA("two")
	f.Push("a", one)
	n, err := c.OpenPR(t.Context(), "a", "t", "")
	ok(t, err)
	ok(t, r.Approve(t.Context(), n, one, "first"))
	f.Slow = true
	f.Push("a", two)
	must(t, false)(c.Approved(t.Context(), n, two, reviewer))
	if err := r.Approve(t.Context(), n, two, "second"); err != nil {
		if s.unknown(t, err); errors.Is(err, s.out.Moved) {
			t.Fatalf("nothing moved: %v", err)
		}
		must(t, false)(c.Approved(t.Context(), n, two, reviewer))
		f.Settle()
		must(t, false)(c.Approved(t.Context(), n, two, reviewer))
		ok(t, r.Approve(t.Context(), n, two, "second"))
	}
	must(t, true)(c.Approved(t.Context(), n, two, reviewer))
}

func (s suite) who(t *testing.T) {
	f, c, r := s.start(t)
	for login, c := range map[string]Client{worker: c, reviewer: r} {
		for _, ends := range []time.Time{{}, time.Date(2031, 2, 3, 0, 0, 0, 0, time.UTC)} {
			f.Ends = ends
			if got, err := c.Who(t.Context()); err != nil || got.Login != login || !got.Ends.Equal(ends) {
				t.Errorf("%+v, %v; want %s until %s", got, err, login, ends)
			}
		}
	}
}

func (s suite) openPRs(t *testing.T) {
	f, c, _ := s.start(t)
	got, err := c.OpenPRs(t.Context())
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	var want []forgechange.OpenPR
	for i := range 330 {
		ch := Change{Branch: fmt.Sprint("b", i), Body: fmt.Sprint("Brief: ", i), Fork: i%7 == 3}
		n := f.Open(ch)
		if i%11 == 5 {
			f.End(n, "closed")
		} else if !ch.Fork {
			want = append(want, forgechange.OpenPR{Number: n, Body: ch.Body})
		}
	}
	got, err = c.OpenPRs(t.Context())
	slices.SortFunc(got, func(a, b forgechange.OpenPR) int { return a.Number - b.Number })
	must(t, want)(got, err)
}

func (s suite) endless(t *testing.T) {
	f, c, _ := s.start(t)
	for i := range 5001 {
		f.Open(Change{Branch: fmt.Sprint("b", i)})
	}
	if got, err := c.OpenPRs(t.Context()); err == nil {
		t.Errorf("%d of 5001 changes and no error", len(got))
	}
	f, c, _ = s.start(t)
	for range 5001 {
		f.End(f.Open(Change{Branch: "a"}), "closed")
	}
	if n, err := c.FindPR(t.Context(), "a"); err == nil {
		t.Errorf("%d is the newest of the first 5000, and no error", n)
	}
}

func (s suite) moving(t *testing.T) {
	for _, tc := range []struct {
		open  int
		close []int
	}{{150, []int{3}}, {101, []int{3}}, {101, []int{3, 4}}, {102, []int{3, 4}}, {200, []int{100}}, {201, []int{150}}} {
		for after := 1; after <= 4; after++ { // closed right after this answer
			f, c, _ := s.start(t)
			for i := range tc.open {
				f.Open(Change{Branch: fmt.Sprint("b", i)})
			}
			var answers atomic.Int32
			f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
				forge.ServeHTTP(w, r)
				if int(answers.Add(1)) == after {
					for _, n := range tc.close { // all later ones move up, and some may be on no page
						f.End(n, "closed")
					}
				}
			})
			all := func() (missing []int, err error) {
				got, err := c.OpenPRs(t.Context())
				for n := 1; n <= tc.open; n++ {
					if !slices.Contains(tc.close, n) && !slices.ContainsFunc(got, func(p forgechange.OpenPR) bool { return p.Number == n }) {
						missing = append(missing, n)
					}
				}
				return missing, err
			}
			if missing, err := all(); err == nil && len(missing) > 0 {
				t.Errorf("%d changes, %v closed after answer %d: %v are open and missing, and no error", tc.open, tc.close, after, missing)
			}
			f.Around(nil)
			for _, n := range tc.close {
				f.End(n, "closed")
			}
			if missing, err := all(); err != nil || len(missing) > 0 {
				t.Errorf("%d changes, %v closed: %v are missing, %v", tc.open, tc.close, missing, err)
			}
		}
	}
}

// returning closes a change after the first page and opens it again after the second, so nothing in the list shows afterwards that
// another one fell between the pages. Only a second reading does.
func (s suite) returning(t *testing.T) {
	f, c, _ := s.start(t)
	for i := range 102 {
		f.Open(Change{Branch: fmt.Sprint("b", i)})
	}
	pages, grows := 0, false
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		forge.ServeHTTP(w, r)
		if r.URL.Query().Get("per_page") != "100" {
			return
		}
		switch pages++; {
		case grows:
			f.Open(Change{Branch: fmt.Sprint("new", pages)})
		case pages == 1:
			f.End(3, "closed")
		case pages == 2:
			f.End(3, "open")
		}
	})
	if got, err := c.OpenPRs(t.Context()); err != nil || len(got) != 102 {
		t.Errorf("%d of 102 changes, %v", len(got), err)
	}
	pages, grows = 0, true
	if got, err := c.OpenPRs(t.Context()); err == nil || pages > 12 {
		t.Errorf("no two readings agree, and after %d pages there are %d changes and no error", pages, len(got))
	}
}

// strangers loses the same change at two ends of a page, one after the other, only by closing many changes from forks. Those have
// to count when two readings are compared.
func (s suite) strangers(t *testing.T) {
	f, c, _ := s.start(t)
	for range 200 {
		f.Open(Change{Branch: "a", Fork: true})
	}
	own := f.Open(Change{Branch: "b"})
	page, ends := 0, map[int][2]int{2: {1, 1}, 3: {2, 100}, 4: {101, 101}} // after this page, from and to
	f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
		forge.ServeHTTP(w, r)
		page++
		for n := max(ends[page][0], 1); n <= ends[page][1]; n++ {
			f.End(n, "closed")
		}
	})
	if got, err := c.OpenPRs(t.Context()); err != nil || len(got) != 1 || got[0].Number != own {
		t.Errorf("want change %d, got %v, %v", own, got, err)
	}
}

// brokenPage: a list whose second page fails isn't complete with the first.
func (s suite) brokenPage(t *testing.T) {
	f, c, _ := s.start(t)
	for range 101 {
		f.End(f.Open(Change{Branch: "a"}), "closed")
	}
	for i := range 101 {
		f.Open(Change{Branch: fmt.Sprint("b", i)})
	}
	for _, status := range []int{http.StatusBadGateway, http.StatusNotFound} {
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			if r.URL.Query().Get("page") == "2" {
				http.Error(w, "{}", status)
				return
			}
			forge.ServeHTTP(w, r)
		})
		if got, err := c.OpenPRs(t.Context()); err == nil {
			t.Errorf("a second page with %d: %d changes and no error", status, len(got))
		}
		if n, err := c.FindPR(t.Context(), "a"); err == nil {
			t.Errorf("a second page with %d: change %d and no error", status, n)
		}
	}
}

// calls is every call, as something that only fails or doesn't. A write is not made more than once.
func calls(ctx context.Context, c Client) map[string]func() error {
	sha := SHA("one")
	return map[string]func() error{
		"Ref":      func() error { _, err := c.Ref(ctx, "a"); return err },
		"FindPR":   func() error { _, err := c.FindPR(ctx, "a"); return err },
		"OpenPR":   func() error { _, err := c.OpenPR(ctx, "a", "t", "b"); return err },
		"ClosePR":  func() error { return c.ClosePR(ctx, 1) },
		"IsOpen":   func() error { _, err := c.IsOpen(ctx, 1); return err },
		"Approved": func() error { _, err := c.Approved(ctx, 1, sha, reviewer); return err },
		"Approve":  func() error { return c.Approve(ctx, 1, sha, "b") },
		"OpenPRs":  func() error { _, err := c.OpenPRs(ctx); return err },
		"Who":      func() error { _, err := c.Who(ctx); return err },
	}
}

func isWrite(request string) bool { return !strings.HasPrefix(request, "GET ") }

func (s suite) outcomes(t *testing.T) {
	for name, tc := range map[string]struct {
		status  int
		header  string
		body    string
		refused bool
		pause   time.Duration
	}{
		"500":          {status: 500, body: "{}"},
		"502 page":     {status: 502, body: "<html>bad gateway</html>"},
		"503":          {status: 503, body: "{}"},
		"408":          {status: 408, body: "{}"},
		"499":          {status: 499, body: "{}"},
		"401":          {status: 401, body: `{"message":"401 Unauthorized"}`},
		"400":          {status: 400, body: "{}", refused: true},
		"403":          {status: 403, body: `{"message":"not for you"}`, refused: true},
		"429":          {status: 429, body: "Retry later", pause: time.Minute},
		"429 seconds":  {status: 429, header: "Retry-After: 7", body: "Retry later", pause: 7 * time.Second},
		"429 nothing":  {status: 429, header: "Retry-After: 0", body: "Retry later", pause: time.Second},
		"200 page":     {status: 200, body: "<html>log in</html>"},
		"200 nothing":  {status: 200},
		"200 cut":      {status: 200, body: `[{"number":1,"iid":1`},
		"200 no value": {status: 200, body: "null"},
	} {
		for op := range calls(t.Context(), nil) {
			for _, onlyWrites := range []bool{false, true} {
				if onlyWrites && !slices.Contains([]string{"OpenPR", "ClosePR", "Approve"}, op) {
					continue
				}
				t.Run(fmt.Sprintf("%s/%s/writes=%v", name, op, onlyWrites), func(t *testing.T) {
					f, _, r := s.start(t)
					f.Push("a", SHA("one"))
					if op != "OpenPR" {
						f.Open(Change{Branch: "a", Author: worker})
					}
					f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
						if onlyWrites && r.Method == "GET" {
							forge.ServeHTTP(w, r)
							return
						}
						if k, v, ok := strings.Cut(tc.header, ": "); ok {
							w.Header().Set(k, v)
						}
						w.WriteHeader(tc.status)
						_, _ = w.Write([]byte(tc.body))
					})
					err := calls(t.Context(), r)[op]()
					after, paused := s.out.Paused(err)
					refused := errors.Is(err, s.out.Refused)
					if op == "Approve" && s.kind == "gitlab" && onlyWrites && name == "401" {
						refused = !refused // GitLab's no to this account: the credential still works
					}
					if err == nil || paused != (tc.pause > 0) || after != tc.pause || refused != tc.refused {
						t.Fatalf("%v: refused %v, pause %v", err, refused, after)
					}
					writes := 0
					for _, r := range f.Requests() {
						if isWrite(r) {
							writes++
						}
					}
					if writes > 1 {
						t.Fatalf("%d writes after a failed one", writes)
					}
				})
			}
		}
	}
}

func (s suite) lost(t *testing.T) {
	f, c, r := s.start(t)
	f.Push("a", SHA("one"))
	drop := func(path string) {
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			if r.Method == "GET" || !strings.HasSuffix(r.URL.Path, path) {
				forge.ServeHTTP(w, r)
				return
			}
			forge.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler)
		})
	}
	drop("")
	_, err := c.OpenPR(t.Context(), "a", "t", "b")
	s.unknown(t, err)
	f.Around(nil)
	must(t, 1)(c.FindPR(t.Context(), "a"))
	must(t, 1)(c.OpenPR(t.Context(), "a", "t", "b"))

	for _, path := range []string{"/reviews", "/approve", "/unapprove", "/notes"} {
		if s.kind == "github" != (path == "/reviews") {
			continue
		}
		f.Push("a", SHA(path))
		f.ApproveByHand(1, "somebody")
		f.Around(nil)
		_ = r.Approve(t.Context(), 1, SHA(path), "")
		f.Push("a", SHA("after "+path))
		drop(path)
		s.unknown(t, r.Approve(t.Context(), 1, SHA("after "+path), ""))
		f.Around(nil)
		done, err := c.Approved(t.Context(), 1, SHA("after "+path), reviewer)
		ok(t, err)
		if !done {
			ok(t, r.Approve(t.Context(), 1, SHA("after "+path), ""))
			must(t, true)(c.Approved(t.Context(), 1, SHA("after "+path), reviewer))
		}
		if n := strings.Count(strings.Join(f.Change(1).Texts(), "\n"), SHA("after "+path)); n != 1 && s.kind == "gitlab" {
			t.Errorf("%d notes for one commit after a lost answer to %s", n, path)
		}
	}

	drop("")
	s.unknown(t, c.ClosePR(t.Context(), 1))
	must(t, false)(c.IsOpen(t.Context(), 1))
}

func (s suite) cancelled(t *testing.T) {
	f, _, r := s.start(t)
	f.Around(func(_ http.ResponseWriter, r *http.Request, _ http.Handler) {
		_, _ = io.Copy(io.Discard, r.Body) // only then the server notices that the client is gone
		<-r.Context().Done()
	})
	for op := range calls(t.Context(), nil) {
		ctx, stop := context.WithTimeout(t.Context(), 30*time.Millisecond)
		began := time.Now()
		err := calls(ctx, r)[op]()
		stop()
		if s.unknown(t, err); !errors.Is(err, context.DeadlineExceeded) || time.Since(began) > 5*time.Second {
			t.Errorf("%s: %v after %v", op, err, time.Since(began))
		}
	}
}

func (s suite) credentials(t *testing.T) {
	f := New(t, s.kind)
	f.Push("a", SHA("one"))
	f.Open(Change{Branch: "a", Author: worker})
	cfg := f.Config(reviewer)
	var asked atomic.Int32
	good := cfg.Tokens
	cfg.Tokens = forgechange.TokenFunc(func(ctx context.Context) (string, error) { asked.Add(1); return good.Token(ctx) })
	c := s.dial(t, cfg)
	for op := range calls(t.Context(), nil) {
		asked.Store(0)
		f.Requests()
		ok(t, calls(t.Context(), c)[op]())
		if n := len(f.Requests()); n == 0 || int(asked.Load()) != n {
			t.Errorf("%s: %d requests with %d credentials", op, n, asked.Load())
		}
	}
	for name, src := range map[string]forgechange.TokenFunc{
		"fails":     func(context.Context) (string, error) { return "", errNoCredential },
		"refused":   func(context.Context) (string, error) { return "", forgechange.ErrRefused },
		"empty":     func(context.Context) (string, error) { return "", nil },
		"line":      func(context.Context) (string, error) { return Token(reviewer) + "\n", nil },
		"space":     func(context.Context) (string, error) { return Token(reviewer) + " x", nil },
		"is paused": func(context.Context) (string, error) { return "", forgechange.RateLimited{After: 3 * time.Second} },
	} {
		cfg.Tokens = src
		c := s.dial(t, cfg)
		f.Requests()
		for op, call := range calls(t.Context(), c) {
			err := call()
			if name == "is paused" {
				if after, _ := s.out.Paused(err); after != 3*time.Second {
					t.Errorf("%s: %v", op, err)
				}
			} else {
				s.unknown(t, err)
				hidden(t, err, reviewer)
			}
		}
		if got := f.Requests(); len(got) != 0 {
			t.Errorf("%s: sent %v", name, got)
		}
	}
}

// Within gives every error inside an error, at any depth: a caller may write them down one by one.
func Within(err error) (all []error) {
	var next []error
	switch in := err.(type) {
	case interface{ Unwrap() error }:
		if e := in.Unwrap(); e != nil {
			next = []error{e}
		}
	case interface{ Unwrap() []error }:
		next = in.Unwrap()
	}
	for _, e := range next {
		all = append(append(all, e), Within(e)...)
	}
	return all
}

// hidden finds the credential of an account in an error or within it, and any part of it that would help to guess the rest.
func hidden(t *testing.T, err error, login string) {
	t.Helper()
	text := err.Error()
	for _, e := range Within(err) {
		text += "\n" + e.Error()
	}
	for _, secret := range []string{Token(login), basic("x-access-token", Token(login)), basic("oauth2", Token(login))} {
		for i := 0; i+10 <= len(secret); i++ {
			if strings.Contains(text, secret[i:i+10]) {
				t.Fatalf("%q of the credential is in: %s", secret[i:i+10], text)
			}
		}
	}
}

func (s suite) secrets(t *testing.T) {
	f, _, r := s.start(t)
	all := Token(reviewer) + " " + basic("x-access-token", Token(reviewer)) + " " + basic("oauth2", Token(reviewer))
	for _, status := range []int{200, 400, 401, 403, 404, 409, 422, 500} {
		f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"message": all, "error": all, "errors": []any{all, map[string]string{"message": all}}})
		})
		for op, call := range calls(t.Context(), r) {
			if err := call(); err != nil {
				hidden(t, err, reviewer)
			} else if status != 200 {
				t.Errorf("%s took a %d", op, status)
			}
		}

		for _, pad := range []int{0, 900, 960, 985, 5000} { // an error that is cut must not be cut in the middle of a secret
			f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
				w.WriteHeader(status)
				_, _ = fmt.Fprintf(w, "%s%s", all, strings.Repeat("x", pad))
			})
			for op, call := range calls(t.Context(), r) {
				err := call()
				if err == nil {
					t.Fatalf("%s took a %d", op, status)
				}
				hidden(t, err, reviewer)
				if len(err.Error()) > 1500 {
					t.Errorf("%s: an error of %d bytes", op, len(err.Error()))
				}
			}
		}
	}

	// A secret that only the caller knows has to be whole, or the caller can't find it. One behind its name has to be found before
	// the cut takes the name away.
	const other, named = "correct-horse-battery-staple", "swordfish"
	for pad := 900; pad <= 1010; pad++ {
		for _, end := range []string{" end", ""} {
			f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
				w.WriteHeader(422)
				_, _ = fmt.Fprint(w, strings.Repeat("y ", 100), "password = ", named, " ", other, end, strings.Repeat("x", pad), end)
			})
			_, err := r.IsOpen(t.Context(), 1)
			if err == nil || !strings.HasSuffix(err.Error(), strings.TrimSpace(end)) || strings.Contains(err.Error(), named) ||
				strings.Contains(strings.ReplaceAll(err.Error(), other, ""), "staple") {
				t.Fatalf("%d: %v", pad, err)
			}
		}
	}

	// Bytes that are taken out of the text must not put the credential together again.
	for _, odd := range []string{"\x01", "\xff"} {
		f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
			w.WriteHeader(422)
			_, _ = fmt.Fprint(w, Token(reviewer)[:9], odd, Token(reviewer)[9:])
		})
		for _, call := range calls(t.Context(), r) {
			if err := call(); err != nil {
				hidden(t, err, reviewer)
			}
		}
	}

	// A good answer with the credential in every place.
	tok := Token(reviewer)
	f.Around(func(w http.ResponseWriter, _ *http.Request, _ http.Handler) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/" + tok, "name": tok, "state": tok, "sha": tok, "commit_id": tok, "number": 1, "iid": 1,
			"id": 1, "username": tok, "login": tok, "expires_at": tok, "commit": map[string]string{"id": tok}, "object": map[string]string{"sha": tok}})
	})
	for _, call := range calls(t.Context(), r) {
		if err := call(); err != nil {
			hidden(t, err, reviewer)
		}
	}
}

func (s suite) redirect(t *testing.T) {
	var seen atomic.Int32
	other := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { seen.Add(1) }))
	defer other.Close()
	f, _, r := s.start(t)
	for _, to := range []string{other.URL, "/elsewhere"} {
		f.Around(func(w http.ResponseWriter, r *http.Request, _ http.Handler) {
			if strings.Contains(r.URL.Path, "elsewhere") {
				seen.Add(1)
			}
			http.Redirect(w, r, to, http.StatusTemporaryRedirect)
		})
		for op, call := range calls(t.Context(), r) {
			if err := call(); !errors.Is(err, s.out.Refused) || seen.Load() != 0 {
				t.Errorf("%s: %v, followed %d times", op, err, seen.Load())
			}
		}
	}
}

// A redirect of a write may mean that it is done, but for the two that ask for the same request again.
func (s suite) seeOther(t *testing.T) {
	for status, refused := range map[int]bool{301: false, 302: false, 303: false, 307: true, 308: true} {
		f, _, r := s.start(t)
		f.Push("a", SHA("one"))
		f.Open(Change{Branch: "a", Author: worker})
		writes := map[string]func() error{"ClosePR": calls(t.Context(), r)["ClosePR"], "Approve": calls(t.Context(), r)["Approve"]}
		f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
			if r.Method == "GET" {
				forge.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(status)
		})
		for op, call := range writes {
			if err := call(); err == nil || errors.Is(err, s.out.Refused) != refused {
				t.Errorf("%s after a %d: %v", op, status, err)
			}
		}
	}
}

func (s suite) badNames(t *testing.T) {
	f, _, r := s.start(t)
	for _, b := range []string{"", "a b", "a..b", "/a", "a/", "a.lock", "a?x=1", "a\nb", "a:b", "../a", "a//b", "@{", "a\\b"} {
		if _, err := r.Ref(t.Context(), b); err == nil {
			t.Errorf("Ref took %q", b)
		}
		if _, err := r.FindPR(t.Context(), b); err == nil {
			t.Errorf("FindPR took %q", b)
		}
		if _, err := r.OpenPR(t.Context(), b, "t", "b"); err == nil {
			t.Errorf("OpenPR took %q", b)
		}
	}
	for _, n := range []int{0, -1} {
		if _, err := r.IsOpen(t.Context(), n); err == nil || r.ClosePR(t.Context(), n) == nil || r.Approve(t.Context(), n, SHA("one"), "") == nil {
			t.Errorf("took change %d", n)
		}
	}
	for _, sha := range []string{"", "main", SHA("one")[:12], strings.ToUpper(SHA("one..."))} {
		if _, err := r.Approved(t.Context(), 1, sha, reviewer); err == nil || r.Approve(t.Context(), 1, sha, "") == nil {
			t.Errorf("took commit %q", sha)
		}
	}
	if _, err := r.Approved(t.Context(), 1, SHA("one"), ""); err == nil {
		t.Error("nobody's approval")
	}
	if got := f.Requests(); len(got) != 0 {
		t.Errorf("sent %v", got)
	}
}

func (s suite) concurrent(t *testing.T) {
	f, c, r := s.start(t)
	var all sync.WaitGroup
	for i := range 12 {
		b := fmt.Sprint("b", i)
		f.Push(b, SHA(b))
		all.Go(func() {
			n, err := c.OpenPR(t.Context(), b, "t", b)
			if err != nil {
				t.Error(err)
				return
			}
			if err := r.Approve(t.Context(), n, SHA(b), ""); err != nil {
				t.Error(err)
			}
			if done, err := c.Approved(t.Context(), n, SHA(b), reviewer); err != nil || !done || f.Change(n).Branch != b {
				t.Error(b, n, done, err)
			}
		})
	}
	all.Wait()
}
