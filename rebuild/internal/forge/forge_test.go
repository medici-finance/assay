package forge_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var repo = forge.Repo{Owner: "medici-finance", Name: "assay"}

// serve answers every request with answer and records what was asked.
func serve(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (base string, seen *[]string) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", os.Getenv("HOME"))
	seen = new([]string)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*seen = append(*seen, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		w.Header().Set("Content-Type", "application/json")
		answer(w, r)
	}))
	t.Cleanup(s.Close)
	return s.URL, seen
}

func TestOpenIssuesFollowsEveryPage(t *testing.T) {
	base, seen := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			w.Header().Set("Link", `<http://x/?page=2>; rel="next"`)
			fmt.Fprint(w, `[{"number":3,"title":"a","user":{"login":"x"}},{"number":4,"pull_request":{}}]`)
			return
		}
		fmt.Fprint(w, `[{"number":1,"title":"[worker-attestation] a","user":{"login":"stranger"}}]`)
	})
	got, err := (&forge.GitHub{Token: "t", Base: base}).ListOpenIssues(repo)
	if err != nil || len(got) != 2 || got[0].Number != 3 || got[1].Number != 1 {
		t.Fatalf("got %+v, %v; want issues 3 and 1, the second not the desk's own", got, err)
	}
	want := "GET /repos/medici-finance/assay/issues?page=2&per_page=100&state=open"
	if len(*seen) != 2 || (*seen)[1] != want {
		t.Errorf("asked %q; want the last to be %q", *seen, want)
	}
}

func TestOpenIssuesRefusesAPart(t *testing.T) {
	base, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<http://x/?page=9>; rel="next"`)
		fmt.Fprint(w, `[{"number":3}]`)
	})
	got, err := (&forge.GitHub{Token: "t", Base: base}).ListOpenIssues(repo)
	if got != nil || kit.ExitCodeOf(err) != kit.ExitUnverifiable {
		t.Errorf("got %v, %v; want no issues and could-not-check", got, err)
	}
}

func TestEmptyTokenSendsNothing(t *testing.T) {
	base, seen := serve(t, func(http.ResponseWriter, *http.Request) {})
	for name, f := range map[string]forge.Forge{"github": &forge.GitHub{Base: base}, "gitlab": &forge.GitLab{Base: base}} {
		if _, err := f.GetIssue(repo, 1); !forge.TokenMissing(err) {
			t.Errorf("%s: %v; want a missing token", name, err)
		}
	}
	if len(*seen) > 0 {
		t.Errorf("sent %q", *seen)
	}
}

func TestFailuresKeepTheirMeaning(t *testing.T) {
	for _, c := range []struct {
		status                int
		message               string
		missing, denied, slow bool
	}{
		{status: 404, missing: true},
		{status: 403, denied: true},
		{status: 403, message: "API rate limit exceeded for x", denied: true}, // the quota: a poll goes on
		{status: 403, message: "You have exceeded a secondary rate limit", denied: true, slow: true},
		{status: 429, slow: true},
		{status: 422},
	} {
		base, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			fmt.Fprintf(w, `{"message":%q}`, c.message)
		})
		_, err := (&forge.GitHub{Token: "t", Base: base}).GetIssue(repo, 1)
		if err == nil || forge.NotFound(err) != c.missing || forge.RateLimited(err) != c.slow || forge.Forbidden(err) != c.denied {
			t.Errorf("%d %s: %v: notfound=%v ratelimited=%v forbidden=%v", c.status, c.message, err,
				forge.NotFound(err), forge.RateLimited(err), forge.Forbidden(err))
		}
	}
}

func TestVerdictLines(t *testing.T) {
	for body, want := range map[string]string{
		"Verdict: approve":                                     "APPROVED",
		"**Verdict:** approve\r":                               "APPROVED",
		"```\nVerdict: approve\n```":                           "",
		"```\nVerdict: request-changes\n```":                   "CHANGES_REQUESTED",
		"Verdict: approve\nSecurity-Review: fail":              "CHANGES_REQUESTED",
		"Verdict: approve, mostly":                             "",
		"I would say Verdict: approve":                         "",
		"Verdict: approve\n~~~\nVerdict: request-changes\n~~~": "CHANGES_REQUESTED",
	} {
		if got := forge.NoteState(body); got != want {
			t.Errorf("%q is %q; want %q", body, got, want)
		}
	}
}

func TestRemotes(t *testing.T) {
	for url, ssh := range map[string]bool{
		"git@github.com:a/b.git": true, "ssh://git@x/a": true, "SSH+GIT://x/a": true, "alias:a/b": true,
		"https://github.com/a/b": false, "/srv/a:b": false, "C:/a/b": false, "file:///a": false,
	} {
		if forge.SSHTransport(url) != ssh {
			t.Errorf("ssh(%q) = %v", url, !ssh)
		}
	}
	for raw, want := range map[string]string{
		"https://u:secret@github.com/a/b": "https://<redacted>@github.com/a/b",
		"see 'https://tok@x/a' now":       "see 'https://<redacted>@x/a' now",
		"git@github.com:a/b":              "git@github.com:a/b",
		"plain":                           "plain",
	} {
		if got := forge.RedactURL(raw); got != want {
			t.Errorf("redact(%q) = %q; want %q", raw, got, want)
		}
	}
}
