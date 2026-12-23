package index_test

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/index"
)

// A change under one label must leave the stored rows of the other labels in
// place, while a closed or unlabelled issue still leaves the list.
//
// regression: #9672
func TestPollKeepsOtherLabels(t *testing.T) {
	api := newFixtureAPI()
	srv := httptest.NewServer(api.handler())
	defer srv.Close()

	db, _ := openTemp(t)
	cfg := testConfig()
	p := &index.Poller{
		DB:      db,
		Fetcher: adapter.NewGitHub(srv.URL, "read-scoped-placeholder", nil),
		Config:  cfg,
		Dir:     index.NewDirectory(cfg),
	}
	poll := func(want ...string) {
		t.Helper()
		if res := p.PollOnce(context.Background()); res.Outcome != "ok" {
			t.Fatalf("cycle was not clean: %s", res.Outcome)
		}
		rows, err := db.Inbox("assay", false)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range rows {
			got = append(got, r.Title)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("stored rows = %q, want %q", got, want)
		}
	}

	urgent, gates, help := api.issues[418].Title, api.issues[367].Title, api.issues[504].Title
	poll(urgent, gates, help)

	added := api.issues[504]
	added.Number, added.Title = 600, "a second help request"
	api.issues[600] = added
	poll(urgent, gates, help, added.Title)

	delete(api.issues, 367) // closed
	poll(urgent, help, added.Title)

	unlabelled := api.issues[504]
	unlabelled.Labels = nil
	api.issues[504] = unlabelled
	poll(urgent, added.Title)
}
