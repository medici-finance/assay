package deskkit

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
		"no sign-in":           {http.StatusUnauthorized, 0, `{"message":"401 Unauthorized"}`},
		"too many requests":    {http.StatusTooManyRequests, 0, `{"message":"429 Too Many Requests"}`},
		"GitLab is broken":     {http.StatusInternalServerError, 0, `{"message":"500 Internal Server Error"}`},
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

// TestGitLabChangeDiffIsWholeOrAnError: GitLab says 200 before it reads the diff, so a failure there
// leaves an empty or a short text with a clean end. The diff here is Git's own, and the list is GitLab's
// form of it.
func TestGitLabChangeDiffIsWholeOrAnError(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	long := strings.Repeat("line\n", 30)
	git("init", "-q")
	put("edited.md", "one\n"+long+"two\n")
	put("gone.go", "package gone\n")
	put("old name.go", long+"old\n")
	put("last.go", "one\n"+long+"two\n")
	git("add", ".")
	git("commit", "-qm", "base")
	put("edited.md", "1\n"+long+"diff --git a/x b/x\n@@ -1 +1 @@\n-- a comment\n2")
	git("rm", "-q", "gone.go")
	git("mv", "old name.go", "new name.go")
	put("caf\u00e9.go", "package cafe\n")
	put("empty", "")
	put("image", "\x00\x01")
	put("last.go", "1\n"+long+"2\n")
	git("add", ".")
	git("commit", "-qm", "change")
	raw := git("diff", "--full-index", "HEAD~1", "HEAD")

	hunks := func(paths ...string) string {
		_, text, _ := strings.Cut(git(append([]string{"diff", "HEAD~1", "HEAD", "--"}, paths...)...), "\n@@")
		if text == "" {
			return ""
		}
		return "@@" + text
	}
	list := []map[string]any{
		{"old_path": "caf\u00e9.go", "new_path": "caf\u00e9.go", "new_file": true, "diff": hunks("caf\u00e9.go")},
		{"old_path": "edited.md", "new_path": "edited.md", "diff": hunks("edited.md")},
		{"old_path": "empty", "new_path": "empty", "new_file": true, "diff": ""},
		{"old_path": "gone.go", "new_path": "gone.go", "deleted_file": true, "diff": hunks("gone.go")},
		{"old_path": "image", "new_path": "image", "new_file": true, "diff": "Binary files /dev/null and b/image differ\n"},
		{"old_path": "last.go", "new_path": "last.go", "diff": hunks("last.go")},
		{"old_path": "old name.go", "new_path": "new name.go", "renamed_file": true, "diff": ""},
	}
	read := func(raw string, list []map[string]any) (string, error) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/raw_diffs") {
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, raw)
				_ = http.NewResponseController(w).Flush() // no Content-Length, and a clean end
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(list)
		}))
		defer srv.Close()
		return (&GitLabForge{BaseURL: srv.URL, Token: "test-token"}).ChangeDiff(ForgeRepo{Owner: "example-org", Name: "tracker"}, 7)
	}

	if got, err := read(raw, list); err != nil || got != raw {
		t.Fatalf("the whole diff: %v\n%s", err, raw)
	}
	if got, err := read("", []map[string]any{}); err != nil || got != "" {
		t.Errorf("a change without files: %q, %v", got, err)
	}
	// The rename that only the list sees, as in GitLab, which finds renames that Git does not.
	apart := git("diff", "--full-index", "--no-renames", "HEAD~1", "HEAD")
	if _, err := read(apart, list); err != nil {
		t.Errorf("a rename as two files: %v", err)
	}
	// Cut after each line, and in the middle of each line. The last line of a rename adds no change.
	end := len(raw)
	if i := strings.LastIndex(raw, "\nsimilarity index"); i > 0 {
		end = i
	}
	missed := 0
	for i := range end {
		if got, err := read(raw[:i], list); err == nil || got != "" || ExitCodeOf(err) != ExitUnverifiable {
			missed++
			t.Errorf("cut after %d of %d bytes: %v; it ends in %q", i, len(raw), err, raw[max(0, i-40):i])
		}
		if missed > 5 {
			break
		}
	}
	// Two hunks of a file whose text the list leaves out: a text that has none of them is not whole.
	list[5]["diff"], list[5]["too_large"] = "", true
	if _, err := read(raw, list); err != nil {
		t.Errorf("a file that is too large for the list: %v", err)
	}
	head := strings.Index(raw, "diff --git a/last.go")
	if _, err := read(raw[:head]+raw[head:head+strings.Index(raw[head:], "@@")], list[:6]); err == nil {
		t.Error("a large file without its changes passes for whole")
	}
}
