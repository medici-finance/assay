package index_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/medici-finance/assay/deskd/internal/adapter"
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

	db, path := openTemp(t)
	side, err := sql.Open("sqlite", path)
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

func wantRows(t *testing.T, p *index.Poller, want int) {
	t.Helper()
	rows, err := p.DB.Inbox("assay", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != want {
		t.Errorf("%d stored rows, want %d", len(rows), want)
	}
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

	added := api.issues[504]
	added.Number, added.Title = 600, "a second help request"
	api.issues[600] = added
	storeFails(true)
	cycle(false, 0)
	wantRows(t, p, 3)
	cycle(false, 4)
	storeFails(false)
	cycle(true, 4)
	wantRows(t, p, 4)
	cycle(true, 0)
	wantRows(t, p, 4)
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
	p, feed, storeFails, _ := shippedPoller(t, newFixtureAPI())
	p.Config.Cells[0].Repos = []string{"owner/alpha", "owner/alpha"}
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
	wantRows(t, p, 3)
}
