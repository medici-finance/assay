package forge_test

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// A server or proxy that repeats the request's credential in its answer: git prints that answer, and it must not get into an error,
// which goes to the log and the board.
func TestCredentialInAGitAnswerIsHidden(t *testing.T) {
	b, none := newBench(t), ""
	encoded := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + secret))
	seen := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Basic "+encoded {
			seen++
		}
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprintf(w, "refused for %s, that is %s\n", r.Header.Get("Authorization"), secret)
	}))
	defer srv.Close()
	f := forge.NewGitHub(srv.URL, srv.URL, forge.StaticToken(secret))
	_, fetch := f.Fetch(t.Context(), b.local, repo)
	_, ref := f.FetchRef(t.Context(), b.local, repo, "refs/dispatch/a")
	for what, err := range map[string]error{"fetch": fetch, "fetch a ref": ref, "push": f.Push(t.Context(), b.local, repo, "fleet/a", b.origin, &none),
		"swap": f.SwapRef(t.Context(), b.local, repo, "refs/dispatch/a", b.origin, "")} {
		if s := fmt.Sprint(err); !strings.Contains(s, "refused for Basic [redacted], that is [redacted]") || strings.Contains(s, secret) || strings.Contains(s, encoded) {
			t.Errorf("%s: %s", what, s)
		}
	}
	if seen < 4 {
		t.Errorf("the credential was sent %d times: the test proves nothing", seen)
	}
}

// A redirect must not carry the credential to another server, neither from the API nor from git.
func TestCredentialDoesNotFollowRedirects(t *testing.T) {
	b, none := newBench(t), ""
	var got []string
	elsewhere := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = append(got, r.Method+" "+r.URL.Path) }))
	defer elsewhere.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.RequestURI(), http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	f := forge.NewGitHub(srv.URL, srv.URL, forge.StaticToken(secret))
	_, open := f.OpenPR(t.Context(), repo, "topic", "t", "b")
	_, fetch := f.Fetch(t.Context(), b.local, repo)
	for what, err := range map[string]error{"open": open, "fetch": fetch, "push": f.Push(t.Context(), b.local, repo, "fleet/a", b.origin, &none)} {
		if err == nil {
			t.Errorf("%s: a redirect was taken for success", what)
		}
	}
	if len(got) != 0 {
		t.Errorf("requests went elsewhere: %q", got)
	}
}

// The credential is for the forge alone. Git may end up at another server without any redirect, by a setting of the machine or the mirror.
func TestCredentialIsForTheForgeAlone(t *testing.T) {
	b := newBench(t)
	var got []string
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusNotFound)
	}))
	defer elsewhere.Close()
	b.git("config", "url."+elsewhere.URL+"/.insteadOf", b.url+"/")
	if _, err := b.forge.Fetch(t.Context(), b.local, repo); err == nil {
		t.Error("another server was taken for the forge")
	}
	if len(got) == 0 {
		t.Error("nothing was asked there: the test proves nothing")
	}
	for _, a := range got {
		if a != "" {
			t.Errorf("the other server was given %q", a)
		}
	}
}

// Lists are read to their end: a pull request on the last page holds its brief as well as one on the first.
func TestListsAreReadToTheEnd(t *testing.T) {
	const n = 201
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		per, _ := strconv.Atoi(q.Get("per_page"))
		page, _ := strconv.Atoi(q.Get("page"))
		pages = append(pages, q.Get("page"))
		item := func(i int) string {
			return fmt.Sprintf(`{"number":%d,"body":"Brief: s/%d","head":{"repo":{"full_name":%q}}}`, i, i, repo)
		}
		if strings.HasSuffix(r.URL.Path, "/reviews") {
			item = func(i int) string {
				return fmt.Sprintf(`{"state":%q,"commit_id":"c","user":{"login":"rev[bot]"}}`, map[bool]string{true: "APPROVED", false: "COMMENTED"}[i == n])
			}
		}
		var l []string
		for i := (page-1)*per + 1; i <= min(page*per, n); i++ {
			l = append(l, item(i))
		}
		_, _ = io.WriteString(w, "["+strings.Join(l, ",")+"]")
	}))
	defer srv.Close()
	f := forge.NewGitHub(srv.URL, srv.URL, forge.StaticToken(secret))
	prs, err := f.OpenPRs(t.Context(), repo)
	if err != nil || len(prs) != n || prs[n-1].Number != n || !slices.Equal(pages, []string{"1", "2", "3"}) {
		t.Errorf("%d pull requests from pages %v (%v), want %d", len(prs), pages, err, n)
	}
	if ok, err := f.Approved(t.Context(), repo, 1, "c", "rev[bot]"); !ok || err != nil {
		t.Errorf("an approval on the last page was not found: %v", err)
	}
	if ok, err := f.Approved(t.Context(), repo, 1, "other", "rev[bot]"); ok || err != nil {
		t.Errorf("an approval of another commit was taken: %v", err)
	}
}

// Main moves only forward and only from a known commit; a branch or repository name cannot become an option or another ref.
func TestPushRefusesWhatIsNotALanding(t *testing.T) {
	b := newBench(t)
	aside := b.commit("", "another history")
	next := b.commit(b.origin, "next")
	want(t, "main without a parent", b.forge.Push(t.Context(), b.local, repo, "main", next, nil), "unknown")
	want(t, "main to another history", b.forge.Push(t.Context(), b.local, repo, "main", aside, &b.origin), "refused")
	want(t, "a short commit id", b.forge.Push(t.Context(), b.local, repo, "topic", next[:12], nil), "unknown")
	short := b.origin[:12]
	want(t, "a short old id", b.forge.Push(t.Context(), b.local, repo, "topic", next, &short), "unknown")
	for _, name := range []string{"-f", "a..b", "a b", "a/", "refs:x", ""} {
		if err := b.forge.Push(t.Context(), b.local, repo, name, next, nil); err == nil {
			t.Errorf("pushed to a branch named %q", name)
		}
	}
	for _, name := range []string{"-x/y", "a/../b", "a", "a/b/c", "a/b?x"} {
		if _, err := b.forge.Ref(t.Context(), name, "main"); err == nil {
			t.Errorf("read a repository named %q", name)
		}
	}
	if got := b.ref("main"); got != b.origin {
		t.Errorf("main moved to %s", got)
	}
}

// A forge that repeats the credential in its answer does not get it into an error, which is stored and shown.
func TestCredentialInAnAPIAnswerIsHidden(t *testing.T) {
	seen := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+secret {
			seen++
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprintf(w, "refused for %s%s", r.Header.Get("Authorization"), strings.Repeat("x", 990)) // the end alone would cut the key in half
	}))
	defer srv.Close()
	_, err := forge.NewGitHub(srv.URL, srv.URL, forge.StaticToken(secret)).OpenPRs(t.Context(), repo)
	if s := fmt.Sprint(err); seen == 0 || !strings.Contains(s, "answered 403") || strings.Contains(s, secret) || strings.Contains(s, secret[len(secret)-6:]) {
		t.Errorf("sent %d times: %s", seen, s)
	}
}
