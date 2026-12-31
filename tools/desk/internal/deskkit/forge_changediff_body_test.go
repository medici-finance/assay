package deskkit

import (
	"encoding/json"
	"fmt"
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
	put("z last.go", "one\n"+long+"two\n")
	git("add", ".")
	git("commit", "-qm", "base")
	put("edited.md", "1\n"+long+"diff --git a/x b/x\n@@ -1 +1 @@\n-- a comment\n2")
	git("rm", "-q", "gone.go")
	git("mv", "old name.go", "new name.go")
	put("caf\u00e9.go", "package cafe\n")
	put("empty", "")
	put("image", "\x00\x01")
	put("z last.go", "1\n"+long+"2\n")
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
		{"old_path": "z last.go", "new_path": "z last.go", "diff": hunks("z last.go")},
		{"old_path": "old name.go", "new_path": "new name.go", "renamed_file": true, "diff": ""},
	}
	read := func(raw string, list []map[string]any) (string, error) { return readChangeDiff(t, raw, list) }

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
	// Cut after each byte. The last file has two hunks, so not only the names decide.
	if tail := raw[strings.LastIndex(raw, "diff --git "):]; strings.Count(tail, "\n@@ ") != 2 {
		t.Fatalf("the last file should have two hunks:\n%s", tail)
	}
	missed := 0
	for i := range len(raw) {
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
	head := strings.Index(raw, "diff --git a/z last.go")
	if _, err := read(raw[:head]+raw[head:head+strings.Index(raw[head:], "@@")], list[:6]); err == nil {
		t.Error("a large file without its changes passes for whole")
	}
}

// TestGitLabChangeDiffPairsRenames: GitLab's list finds renames from 30% alike and its raw diff from
// Git's 50%, so the two can pair the same files differently. Such a diff is whole, and a short one is
// still found out. Both sides here are Git's own output for the same change.
func TestGitLabChangeDiffPairsRenames(t *testing.T) {
	lines := func(name string, from, to int) string {
		var b strings.Builder
		for i := from; i < to; i++ {
			fmt.Fprintf(&b, "%s line %d of the text\n", name, i)
		}
		return b.String()
	}
	cases := []struct {
		name          string
		before, after map[string]string
		pairs         string // what the list and the text make of it, to show that they differ
	}{
		{"moved and mostly rewritten",
			map[string]string{"store.go": lines("a", 0, 30)},
			map[string]string{"save.go": lines("a", 0, 12) + lines("b", 0, 18)}, "R | A D"},
		{"moved and mostly rewritten, odd names",
			map[string]string{"caf\u00e9 \"a\".go": lines("a", 0, 30)},
			map[string]string{"new \\ name.go": lines("a", 0, 12) + lines("b", 0, 18)}, "R | D A"},
		{"moved with small edits",
			map[string]string{"store.go": lines("a", 0, 30)},
			map[string]string{"save.go": lines("a", 0, 29) + "new\n"}, "R | R"},
		{"a name that ends like another",
			map[string]string{"README.md": "one\n", "Plan b/README.md": "one\n"},
			map[string]string{"README.md": "two\n", "Plan b/README.md": "two\n"}, "M M | M M"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, list, pairs := gitLabChange(t, tc.before, tc.after)
			if pairs != tc.pairs {
				t.Fatalf("the list and the text pair the files as %q, want %q", pairs, tc.pairs)
			}
			if got, err := readChangeDiff(t, raw, list); err != nil || got != raw {
				t.Fatalf("the whole diff: %v\n%s", err, raw)
			}
			for i := range len(raw) {
				if got, err := readChangeDiff(t, raw[:i], list); err == nil || got != "" {
					t.Fatalf("cut after %d of %d bytes passes for whole; it ends in %q", i, len(raw), raw[max(0, i-60):i])
				}
			}
		})
	}

	// Two old files compete for one new name: the list has x as moved and y as gone, the text has y as
	// moved and x as gone. The lines differ, and both are right.
	x, y, moved := lines("x", 0, 40), lines("y", 0, 60), lines("x", 0, 18)+lines("y", 0, 32)
	raw, _, _ := gitLabChange(t, map[string]string{"old/x.go": x, "old/y.go": y}, map[string]string{"new/x.go": moved})
	if !strings.Contains(raw, "rename from old/y.go\n") {
		t.Fatalf("Git pairs the files in another way:\n%s", raw)
	}
	patch := func(from, to string) string {
		_, list, _ := gitLabChange(t, map[string]string{"f": from}, map[string]string{"f": to})
		return list[0]["diff"].(string)
	}
	list := []map[string]any{
		{"old_path": "old/x.go", "new_path": "new/x.go", "renamed_file": true, "diff": patch(x, moved)},
		{"old_path": "old/y.go", "new_path": "old/y.go", "deleted_file": true, "diff": "@@ -1,60 +0,0 @@\n-" + strings.ReplaceAll(strings.TrimSuffix(y, "\n"), "\n", "\n-") + "\n"},
	}
	if _, err := readChangeDiff(t, raw, list); err != nil {
		t.Errorf("another pairing of the same files: %v", err)
	}
	if _, err := readChangeDiff(t, raw[:strings.LastIndex(raw, "diff --git ")], list); err == nil {
		t.Error("another pairing hides that a file is not there")
	}
}

// TestGitLabChangeDiffStopsAfterAHead: an empty file has no changed line to miss, but its head alone is
// never all that Git writes.
func TestGitLabChangeDiffStopsAfterAHead(t *testing.T) {
	raw, list, _ := gitLabChange(t, map[string]string{"a": "1\n"}, map[string]string{"a": "2\n", "b": ""})
	if _, err := readChangeDiff(t, raw, list); err != nil {
		t.Fatalf("the whole diff: %v", err)
	}
	head := "diff --git a/b b/b\n"
	if _, err := readChangeDiff(t, raw[:strings.Index(raw, head)+len(head)], list); err == nil {
		t.Error("a text that stops after a head passes for whole")
	}
}

// TestGitLabChangeDiffNeedsTheList: without the list nobody can tell whether the text is whole.
func TestGitLabChangeDiffNeedsTheList(t *testing.T) {
	raw, _, _ := gitLabChange(t, map[string]string{"a": "1\n"}, map[string]string{"a": "2\n"})
	if got, err := readChangeDiff(t, raw, nil); err == nil || got != "" {
		t.Errorf("ChangeDiff = %q, %v; want no text and an error", got, err)
	}
}

// gitLabChange makes one change with Git and returns it as GitLab's raw diff and as GitLab's list, and
// how each of them pairs the files.
func gitLabChange(t *testing.T, before, after map[string]string) (raw string, list []map[string]any, pairs string) {
	t.Helper()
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
	git("init", "-q")
	for i, files := range []map[string]string{before, after} {
		if i > 0 {
			git("rm", "-qr", ".")
		}
		for name, text := range files {
			at := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		git("add", ".")
		git("commit", "-qm", "x")
	}
	status := func(limit string) (kinds string, rows [][]string) {
		f := strings.Split(strings.TrimSuffix(git("diff", "-z", "--name-status", limit, "HEAD~1", "HEAD"), "\x00"), "\x00")
		for len(f) > 1 {
			n := 2
			if f[0][0] == 'R' {
				n = 3
			}
			kinds += " " + f[0][:1]
			rows, f = append(rows, f[:n]), f[n:]
		}
		return strings.TrimSpace(kinds), rows
	}
	listed, rows := status("-M30%")
	shown, _ := status("-M50%")
	for _, row := range rows {
		from, to := row[1], row[len(row)-1]
		_, text, some := strings.Cut(git("diff", "-M30%", "HEAD~1", "HEAD", "--", from, to), "\n@@")
		if some {
			text = "@@" + text
		}
		list = append(list, map[string]any{"old_path": from, "new_path": to, "new_file": row[0] == "A", "deleted_file": row[0] == "D",
			"renamed_file": row[0][0] == 'R', "diff": text})
	}
	return git("diff", "--full-index", "HEAD~1", "HEAD"), list, listed + " | " + shown
}

// readChangeDiff reads the change from a server that gives this text and this list, or no list at all.
func readChangeDiff(t *testing.T, raw string, list []map[string]any) (string, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/raw_diffs") {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, raw)
			_ = http.NewResponseController(w).Flush() // no Content-Length, and a clean end
			return
		}
		if list == nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
	}))
	defer srv.Close()
	return (&GitLabForge{BaseURL: srv.URL, Token: "test-token"}).ChangeDiff(ForgeRepo{Owner: "example-org", Name: "tracker"}, 7)
}
