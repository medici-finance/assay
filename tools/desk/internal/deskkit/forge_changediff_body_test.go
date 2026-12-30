package deskkit

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// TestChangeDiffReturnsAFailedBodyReadAsAnError: a diff response that ends before the length
// it declared is a failed read, not a short diff. The caller gets the error and no text.
func TestChangeDiffReturnsAFailedBodyReadAsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "4096")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("diff --git a/a.go b/a.go\n"))
	}))
	t.Cleanup(srv.Close)
	g := &GitHubForge{BaseURL: srv.URL, Token: "test-token"}
	diff, err := g.ChangeDiff(ForgeRepo{Owner: "example-org", Name: "tracker"}, 7)
	if err == nil {
		t.Fatalf("ChangeDiff returned %q and no error for a response that ended early", diff)
	}
	if diff != "" {
		t.Errorf("ChangeDiff returned part of the diff beside its error: %q", diff)
	}
	if ExitCodeOf(err) != ExitUnverifiable {
		t.Errorf("exit code = %d, want %d", ExitCodeOf(err), ExitUnverifiable)
	}
}

// TestGitLabChangeDiffGivesNoTextForAFailedRead: a cut, refused or foreign answer is an error,
// never a short or empty diff that a caller could judge.
func TestGitLabChangeDiffGivesNoTextForAFailedRead(t *testing.T) {
	const part = "diff --git a/a.go b/a.go\n"
	for name, c := range map[string]struct {
		status, length int
		body           string
	}{
		"cut short":            {http.StatusOK, 4096, part},
		"GitLab before 17.9":   {http.StatusNotFound, 0, `{"error":"404 Not Found"}`},
		"no permission":        {http.StatusForbidden, 0, `{"message":"403 Forbidden"}`},
		"a page, not a diff":   {http.StatusOK, 0, "<!DOCTYPE html><title>Sign in</title>"},
		"a page with a diff":   {http.StatusOK, 0, "<pre>\n" + part + "</pre>"},
		"an error in the text": {http.StatusOK, 0, `{"message":"try again"}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if c.length > 0 {
					w.Header().Set("Content-Length", strconv.Itoa(c.length))
				}
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			}))
			t.Cleanup(srv.Close)
			g := &GitLabForge{BaseURL: srv.URL, Token: "test-token"}
			diff, err := g.ChangeDiff(ForgeRepo{Owner: "example-org", Name: "tracker"}, 7)
			if err == nil || diff != "" {
				t.Fatalf("ChangeDiff = %q, %v; want no text and an error", diff, err)
			}
		})
	}
}
