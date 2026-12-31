package deskkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/forgereads"
)

// sharedProgram is a GitHub backend as one read-only program of this host has it.
func sharedProgram(t *testing.T, url string) (*GitHubForge, *forgereads.Process) {
	t.Helper()
	NoteGitHubTokenFile("one", tokenFile(t, "worker-token-77", "one", "app o\n", `{"issues":"read"}`))
	p := forgereads.NewProcess()
	p.SetShared(true)
	o := sharedReadOptions(http.DefaultTransport)
	o.Process = p
	return &GitHubForge{Token: "one", BaseURL: url, Client: &http.Client{Transport: forgereads.New(o)}}, p
}

// Every batched read is a query to the shared layer, however its document begins: it is counted,
// it is joined, and it is not told to the host as a write.
func TestBatchedReadsAreShared(t *testing.T) {
	repo := ForgeRepo{Owner: "o", Name: "r"}
	for name, read := range map[string]func(*GitHubForge){
		"items":   func(f *GitHubForge) { ReadItems(f, repo, ItemIssue, []int{1, 2}) },
		"changes": func(f *GitHubForge) { _, _ = QueuedChanges(f, repo, []OpenChange{{Number: 1}}) },
		"commits": func(f *GitHubForge) {
			_, _ = f.commitBatch(repo, []string{strings.Repeat("a", 40)}, map[string][]CommitChange{})
		},
		"verifier": func(f *GitHubForge) {
			_, _, _ = f.githubReadBatch(repo, []int{1, 2}, verifierIssueBatchQuery)
		},
	} {
		t.Run(name, func(t *testing.T) {
			setup(t)
			batches := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/graphql" {
					batches++
					_, _ = io.WriteString(w, `{"data":{"repository":{"nameWithOwner":"o/r"}}}`)
					return
				}
				w.WriteHeader(404)
				_, _ = io.WriteString(w, `{}`)
			}))
			defer srv.Close()
			a, _ := sharedProgram(t, srv.URL)
			b, p := sharedProgram(t, srv.URL)
			read(a)
			one := batches
			read(b)
			if c := p.Counters(); one == 0 || c.Hit == 0 || c.Lookup != c.Hit+c.Miss {
				t.Errorf("after %d batches of another program: %+v", one, c)
			}
			root, err := SharedReadDir()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, "writes")); !errors.Is(err, os.ErrNotExist) {
				t.Error("a read was logged as a write")
			}
		})
	}
}

// GitHub's validator covers the rows of a page and not its Link header, and a 304 carries none. So
// a stored first page can name a last page that is not the last any more.
func TestReviewWindowPastAStoredLastPage(t *testing.T) {
	setup(t)
	reviews := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		pages := (reviews + 99) / 100
		rows := []map[string]any{}
		for id := (page-1)*100 + 1; id <= min(page*100, reviews); id++ {
			rows = append(rows, map[string]any{"id": id, "state": "APPROVED"})
		}
		tag := fmt.Sprintf(`"%d-%d"`, page, len(rows))
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(304)
			return
		}
		if page < pages {
			w.Header().Set("Link", fmt.Sprintf(`<https://x.invalid/?page=%d>; rel="next", <https://x.invalid/?page=%d>; rel="last"`, page+1, pages))
		}
		_ = json.NewEncoder(w).Encode(rows)
	}))
	defer srv.Close()
	f, _ := sharedProgram(t, srv.URL)
	for _, n := range []int{99, 100, 101, 150, 200, 250, 470, 500} {
		reviews = n
		got, why, err := f.inspectionReviewWindow(ForgeRepo{Owner: "o", Name: "r"}, 1)
		if err != nil || len(got) == 0 || got[len(got)-1].ID != int64(n) || strings.Contains(why, "unknown") || n <= 200 && len(got) != n || n > 100 && n <= 200 && why != "" {
			t.Errorf("of %d reviews the window has %d, %q, %v", n, len(got), why, err)
		}
		all, err := f.ReviewsAtHead(ForgeRepo{Owner: "o", Name: "r"}, 1)
		if err != nil || len(all) != n {
			t.Errorf("%d of %d reviews, %v", len(all), n, err)
		}
	}
}
