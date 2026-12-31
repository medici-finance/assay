package index_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/domain"
	"github.com/medici-finance/assay/deskd/internal/index"
	"github.com/medici-finance/assay/deskd/internal/priority"
)

type fixedToken struct{}

func (fixedToken) Resolve(owners []string) (map[string]string, []adapter.MissingToken) {
	got := map[string]string{}
	for _, o := range owners {
		got[o] = "read-scoped-placeholder"
	}
	return got, nil
}

// shippedPoller is a poller wired as cmd/deskd wires it: the decision feed over
// the reloading router. full counts the list requests sent with no ETag.
func shippedPoller(t *testing.T, api *fixtureAPI) (p *index.Poller, feed *priority.Feed, storeFails func(bool), full *atomic.Int32) {
	t.Helper()
	full = new(atomic.Int32)
	h := api.handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" && r.Header.Get("If-None-Match") == "" {
			full.Add(1)
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	db, file := openTemp(t)
	side, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := side.Close(); err != nil {
			t.Error(err)
		}
	})
	storeFails = func(on bool) {
		t.Helper()
		stmt := `DROP TRIGGER refuse_rows`
		if on {
			stmt = `CREATE TRIGGER refuse_rows BEFORE INSERT ON derived_escalations BEGIN SELECT RAISE(ABORT, 'refused by test'); END`
		}
		if _, err := side.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	feed = &priority.Feed{Source: adapter.NewReloadingRouter(srv.URL, fixedToken{}, []string{"owner"}, nil)}
	return newPoller(db, feed), feed, storeFails, full
}

// wantRows checks which issues are stored, not only how many.
func wantRows(t *testing.T, p *index.Poller, want ...string) {
	t.Helper()
	rows, err := p.DB.Inbox("assay", false)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, path.Base(r.Links["platform"]))
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("stored issues %v, want %v", got, want)
	}
}

// replaceIssue swaps issue 504 for 600. The list changes and its length does
// not, so the poller's row count cannot stand in for a store that failed.
func replaceIssue(api *fixtureAPI) {
	iss := api.issues[504]
	iss.Number, iss.Title = 600, "a second help request"
	delete(api.issues, 504)
	api.issues[600] = iss
}

// regression: #9674
func TestFailedStoreIsReread(t *testing.T) {
	api := newFixtureAPI()
	p, _, storeFails, full := shippedPoller(t, api)
	cycle := func(ok bool, wantFull int32) {
		t.Helper()
		full.Store(0)
		if res := p.PollOnce(context.Background()); (res.Outcome == "ok") != ok {
			t.Fatalf("outcome %q, want ok: %v", res.Outcome, ok)
		}
		if got := full.Load(); got != wantFull {
			t.Errorf("%d list requests were unconditional, want %d", got, wantFull)
		}
	}
	cycle(true, 4)
	cycle(true, 0)

	replaceIssue(api)
	storeFails(true)
	cycle(false, 0)
	wantRows(t, p, "367", "418", "504")
	cycle(false, 4)
	storeFails(false)
	cycle(true, 4)
	wantRows(t, p, "367", "418", "600")
	cycle(true, 0)
	wantRows(t, p, "367", "418", "600")
}

// --rebuild-derived beside a live server drops the rows under it. An unchanged
// list must not leave the inbox empty.
//
// regression: #9674
func TestDroppedRowsAreReread(t *testing.T) {
	p, _, _, full := shippedPoller(t, newFixtureAPI())
	cycle := func(wantFull int32) {
		t.Helper()
		full.Store(0)
		if res := p.PollOnce(context.Background()); res.Outcome != "ok" {
			t.Fatalf("outcome %q, want ok", res.Outcome)
		}
		if got := full.Load(); got != wantFull {
			t.Errorf("%d list requests were unconditional, want %d", got, wantFull)
		}
		wantRows(t, p, "367", "418", "504")
	}
	cycle(4)
	cycle(0)
	if err := p.DB.DropDerived(); err != nil {
		t.Fatal(err)
	}
	wantRows(t, p)
	cycle(4)
	cycle(0)
}

// unchangedSource always says "not modified" and has no Forget.
type unchangedSource int

func (n unchangedSource) FetchEscalations(_ context.Context, repo adapter.Repo) adapter.FetchResult {
	pr := domain.Probe{Source: "test double", Method: domain.MethodRESTList, Window: "fixture"}
	return adapter.FetchResult{
		Repo:       repo,
		Health:     adapter.RepoHealth{Repo: repo.String(), NotModified: true, Assessment: domain.Clean(pr)},
		Candidates: domain.NewCount(int(n), pr),
	}
}

// regression: #9674
func TestUnchangedWithoutRows(t *testing.T) {
	db, _ := openTemp(t)
	if res := newPoller(db, unchangedSource(0)).PollOnce(context.Background()); res.Outcome != "ok" {
		t.Errorf("unchanged empty list: outcome %q, want ok", res.Outcome)
	}
	res := newPoller(db, unchangedSource(2)).PollOnce(context.Background())
	if h := res.Health[0]; res.Outcome == "ok" || h.NotModified || h.Assessment.Confidence != domain.CouldNotCheck {
		t.Errorf("two listed issues, no rows: outcome %q, health %+v, want could-not-check", res.Outcome, h)
	}
}

// beforeFetch runs a hook ahead of each repo fetch.
type beforeFetch struct {
	*priority.Feed
	hook func()
}

func (b beforeFetch) FetchEscalations(ctx context.Context, repo adapter.Repo) adapter.FetchResult {
	b.hook()
	return b.Feed.FetchEscalations(ctx, repo)
}

// Config validation refuses a repeated repo. If one reaches the poller anyway,
// a first store that failed must not make the second fetch read "not modified".
//
// regression: #9674
func TestRepeatedRepoFailedStore(t *testing.T) {
	api := newFixtureAPI()
	p, feed, storeFails, _ := shippedPoller(t, api)
	p.Config.Cells[0].Repos = []string{"owner/alpha", "owner/alpha"}
	if res := p.PollOnce(context.Background()); res.Outcome != "ok" {
		t.Fatalf("first cycle: outcome %q, want ok", res.Outcome)
	}
	replaceIssue(api)
	storeFails(true)
	fetches := 0
	p.Fetcher = beforeFetch{feed, func() {
		if fetches++; fetches == 2 {
			storeFails(false)
		}
	}}
	if res := p.PollOnce(context.Background()); !strings.Contains(res.Outcome, "1 of 2") {
		t.Fatalf("outcome %q, want the first of two stores to fail", res.Outcome)
	}
	wantRows(t, p, "367", "418", "600")
}
