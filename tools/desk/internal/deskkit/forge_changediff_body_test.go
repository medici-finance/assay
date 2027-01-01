package deskkit

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	read := func(raw string, list []map[string]any) (string, error) {
		return readChangeDiff(t, raw, list, "one\n"+long+"two\n", long+"old\n")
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
	if _, err := read(raw[:head]+raw[head:head+strings.Index(raw[head:], "@@")], list); err == nil {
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
		{"moved, its lines in another order",
			map[string]string{"store.go": lines("a", 0, 30)},
			map[string]string{"save.go": lines("a", 15, 30) + lines("a", 0, 15)}, "R | R"},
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
			old := slices.Collect(maps.Values(tc.before))
			if got, err := readChangeDiff(t, raw, list, old...); err != nil || got != raw {
				t.Fatalf("the whole diff: %v\n%s", err, raw)
			}
			everyCutIsRefused(t, raw, list, old...)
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
	if _, err := readChangeDiff(t, raw, list, x, y); err != nil {
		t.Errorf("another pairing of the same files: %v", err)
	}
	if _, err := readChangeDiff(t, raw[:strings.LastIndex(raw, "diff --git ")], list, x, y); err == nil {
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

// TestGitLabChangeDiffNeedsTheWholeList: on a very large change GitLab can cut the list too. When the text stops
// after the last file listed, only the count tells.
func TestGitLabChangeDiffNeedsTheWholeList(t *testing.T) {
	raw, list, _ := gitLabChange(t, map[string]string{"a": "1\n", "b": "1\n", "c": "1\n"}, map[string]string{"a": "2\n", "b": "2\n", "c": "2\n"})
	short, two := raw[:strings.Index(raw, "diff --git a/c")], list[:2]
	for _, count := range []string{"1", "3", "2+", "1000+", "", "many"} {
		two[0]["of"] = count
		if got, err := readChangeDiff(t, short, two, "1\n"); got != "" || err == nil || !strings.Contains(err.Error(), "/merge_requests/7/diffs lists 2 changed files and the count is") || ExitCodeOf(err) != ExitUnverifiable {
			t.Errorf("two files listed of %q: %q, %v; want no text and an error that says so", count, got, err)
		}
	}
	two[0]["of"], two[0]["iid"] = "2", 8
	if got, err := readChangeDiff(t, short, two, "1\n"); got != "" || err == nil || !strings.Contains(err.Error(), "answered with another change") {
		t.Errorf("the count of another change: %q, %v; want no text and an error", got, err)
	}
	two[0]["iid"] = 0
	if got, err := readChangeDiff(t, short, two, "1\n"); got != "" || err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Errorf("the count cannot be read: %q, %v; want no text and that error", got, err)
	}
	delete(two[0], "iid")
	if got, err := readChangeDiff(t, short, two, "1\n"); err != nil || got != short {
		t.Errorf("two files of two: %v", err)
	}
}

// TestGitLabChangeDiffNeedsTheList: without the list nobody can tell whether the text is whole.
func TestGitLabChangeDiffNeedsTheList(t *testing.T) {
	raw, _, _ := gitLabChange(t, map[string]string{"a": "1\n"}, map[string]string{"a": "2\n"})
	if got, err := readChangeDiff(t, raw, nil, "1\n"); got != "" || err == nil || !strings.Contains(err.Error(), "/diffs") {
		t.Errorf("ChangeDiff = %q, %v; want no text and the error of the list", got, err)
	}
}

// TestGitLabChangeDiffWithoutTheListsText: GitLab lists a large file without its text, so its size could
// hide that the raw diff stops between two hunks. Then the ids in the diff decide. Each kind of change is
// the last one here, where a short answer can end.
func TestGitLabChangeDiffWithoutTheListsText(t *testing.T) {
	long := strings.Repeat("line\n", 9)
	text, edited := "one\n"+long+"two\n", "1\n"+long+"2\n"
	for name, c := range map[string]struct{ before, after string }{
		"edited in two places":             {text, edited},
		"edited at the start only":         {text, "1\n" + long + "two\n"},
		"edited, and its last line is cut": {text, "1\n" + long + "2"},
		"its last line was cut":            {"1\n" + long + "2", edited},
		"lines added only":                 {long, "1\n" + long + "2\n"},
		"lines removed only":               {"1\n" + long + "2\n", long},
		"text that looks like a diff":      {text, "1\n" + long + "diff --git a/x b/x\n@@ -1 +1 @@\n\\ No newline at end of file\n"},
		"new":                              {"", text},
		"new and empty":                    {"", "empty"},
		"deleted":                          {text, ""},
		"another mode":                     {text, "#!" + text},
		"another mode and edited":          {text, "#!" + edited},
		"a link that became a file":        {"link to a", text},
		"a file that became a link":        {text, "link to a"},
		"binary":                           {"\x00", "\x00\x01"},
		"a submodule added":                {"", "module " + strings.Repeat("a", 40)},
		"a submodule moved on":             {"module " + strings.Repeat("a", 40), "module " + strings.Repeat("b", 40)},
		"a submodule removed":              {"module " + strings.Repeat("a", 40), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			before, after := map[string]string{"a": text}, map[string]string{"a": edited}
			if c.before != "" {
				before["z"] = c.before
			}
			if c.after == "empty" {
				after["z"] = ""
			} else if c.after != "" {
				after["z"] = c.after
			}
			raw, list, _ := gitLabChange(t, before, after)
			for _, f := range list {
				f["diff"], f["too_large"] = "", f["diff"] != "" // GitLab says it only of a text
			}
			onlyTheIDsDecide(t, raw, list, text, c.before)
			// The same in a file that is not the last.
			first := strings.Index(raw, "\n@@ ") + 1
			second, next := first+strings.Index(raw[first:], "\n@@ ")+1, strings.Index(raw, "diff --git a/z")
			if _, err := readChangeDiff(t, raw[:second]+raw[next:], list, text, c.before); err == nil {
				t.Error("a file without its second hunk passes for whole")
			}
		})
	}
	t.Run("moved", func(t *testing.T) {
		t.Parallel()
		for _, now := range []string{text, edited, "#!" + text, "#!" + edited} {
			raw, list, pairs := gitLabChange(t, map[string]string{"y": text}, map[string]string{"z": now})
			if pairs != "R | R" {
				t.Fatalf("Git pairs the files as %q", pairs)
			}
			list[0]["diff"], list[0]["too_large"] = "", list[0]["diff"] != ""
			onlyTheIDsDecide(t, raw, list, text)
		}
	})
	t.Run("moved, its lines in another order", func(t *testing.T) {
		t.Parallel()
		half := func(name string) (out string) {
			for i := range 15 {
				out += fmt.Sprintf("%s line %d of the text\n", name, i)
			}
			return out
		}
		first, second := half("a"), half("b")
		for _, now := range []string{second + first, "#!" + second + first} {
			for _, flag := range []string{"too_large", "collapsed"} {
				raw, list, _ := gitLabChange(t, map[string]string{"in/y": first + second}, map[string]string{"out/z": now})
				if !strings.Contains(raw, "similarity index 100%\n") || !strings.Contains(raw, "\n@@ ") {
					t.Fatalf("Git should call the two 100%% alike and show the edits:\n%s", raw)
				}
				listed := list[0]["diff"]
				list[0]["diff"], list[0][flag] = "", true
				onlyTheIDsDecide(t, raw, list, first+second)
				// And when it is not the last, where the list has the text.
				list[0]["diff"], list[0][flag] = listed, false
				list = append(list, map[string]any{"old_path": "zz", "new_path": "zz", "new_file": true, "diff": ""})
				last := "diff --git a/zz b/zz\nnew file mode 100644\nindex " + strings.Repeat("0", 40) + "..e69de29bb2d1d6434b8b29ae775ad8c2e48c5391\n"
				if _, err := readChangeDiff(t, raw+last, list, first+second); err != nil {
					t.Errorf("with another file after it: %v", err)
				}
				names := strings.Index(raw, "rename to out/z\n") + len("rename to out/z\n")
				if _, err := readChangeDiff(t, raw[:names]+last, list, first+second); err == nil {
					t.Error("a moved file without its edits passes for whole when another follows")
				}
			}
		}
	})
	t.Run("only moved", func(t *testing.T) {
		t.Parallel()
		// GitLab may leave out a text that is empty. A submodule is no file, but it moves the same way.
		for _, what := range []string{text, "#!" + text, "link to a", "module " + strings.Repeat("a", 40)} {
			raw, list, _ := gitLabChange(t, map[string]string{"in/caf\u00e9": what}, map[string]string{"\"z\"": what})
			list[0]["too_large"] = true
			onlyTheIDsDecide(t, raw, list) // Git quotes both names, the folder has them as they are
			raw, list, pairs := gitLabChange(t, map[string]string{"in/y": what}, map[string]string{"z": what})
			if pairs != "R | R" {
				t.Fatalf("Git pairs the files as %q", pairs)
			}
			list[0]["collapsed"] = true
			onlyTheIDsDecide(t, raw, list)
			for _, lost := range []string{"base_sha", "head_sha"} {
				list[0]["lost"] = lost
				if got, err := readChangeDiff(t, raw, list); got != "" || err == nil || !strings.Contains(err.Error(), "between which commits") {
					t.Errorf("without the %s of the change: %q, %v; want no text and that error", lost, got, err)
				}
			}
			delete(list[0], "lost")
			delete(list[0], "b_id")
			if got, err := readChangeDiff(t, raw, list); got != "" || err == nil || !strings.Contains(err.Error(), `whether "z" only moved`) || ExitCodeOf(err) != ExitUnverifiable {
				t.Errorf("without its entry in the folder: %q, %v; want no text and an error that names the file", got, err)
			}
			delete(list[0], "collapsed")
			if _, err := readChangeDiff(t, raw, list); err != nil {
				t.Errorf("when the list says that nothing else changed, it is not asked: %v", err)
			}
		}
	})
	t.Run("a binary file with another mode", func(t *testing.T) {
		t.Parallel()
		raw, list, _ := gitLabChange(t, map[string]string{"z": "\x00"}, map[string]string{"z": "#!\x00\x01"})
		list[0]["diff"] = "Binary files a/z and b/z differ\n"
		onlyTheIDsDecide(t, raw, list)
	})
	t.Run("the old content cannot be read", func(t *testing.T) {
		raw, list, _ := gitLabChange(t, map[string]string{"a": text}, map[string]string{"a": edited})
		list[0]["diff"], list[0]["too_large"] = "", true
		if got, err := readChangeDiff(t, raw, list); got != "" || err == nil || !strings.Contains(err.Error(), `the old content of "a"`) || ExitCodeOf(err) != ExitUnverifiable {
			t.Errorf("ChangeDiff = %q, %v; want no text and an error that names the file", got, err)
		}
	})
}

// onlyTheIDsDecide wants the whole text accepted, and every shorter one refused.
func onlyTheIDsDecide(t *testing.T, raw string, list []map[string]any, old ...string) {
	t.Helper()
	if got, err := readChangeDiff(t, raw, list, old...); err != nil || got != raw {
		t.Fatalf("the whole diff: %v\n%s", err, raw)
	}
	everyCutIsRefused(t, raw, list, old...)
}

// everyCutIsRefused cuts the text after each byte, and wants it refused for that.
func everyCutIsRefused(t *testing.T, raw string, list []map[string]any, old ...string) {
	t.Helper()
	for i := range len(raw) {
		why := "gave only a part of the diff"
		if i > 0 && i < len("diff --git ") {
			why = "something other than a diff"
		}
		if got, err := readChangeDiff(t, raw[:i], list, old...); got != "" || err == nil || !strings.Contains(err.Error(), why) {
			t.Fatalf("cut after %d of %d bytes, where it ends in %q: %v; want %q", i, len(raw), raw[max(0, i-60):i], err, why)
		}
	}
}

// TestDiffSections has what Git does not write.
func TestDiffSections(t *testing.T) {
	const head = "diff --git a/f b/f\n"
	for name, c := range map[string]struct {
		raw   string
		whole bool
	}{
		"nothing":                      {"", true},
		"text before the first head":   {"hello\n" + head, false},
		"an unexpected line in a hunk": {head + "@@ -1,2 +1,2 @@\n-a\n?b\n", false},
		"an empty line in a hunk":      {head + "@@ -1,2 +1,2 @@\n-a\n\n", false},
		"too many old lines":           {head + "@@ -1 +1,2 @@\n-a\n-b\n+c\n+d\n", false},
		"text after a hunk":            {head + "@@ -1 +1 @@\n-a\n+b\nmore\n", false},
		"a head inside a hunk":         {head + "@@ -1,2 +1 @@\n-a\n" + head, false},
		"one whole hunk":               {head + "@@ -1 +1 @@\n-a\n+b\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			if _, whole := diffSections(c.raw); whole != c.whole {
				t.Errorf("whole = %v, want %v", whole, c.whole)
			}
		})
	}
	// Two halves that differ name no file: the rename lines do.
	if s, _ := diffSections("diff --git a/x b/y\n"); s[0].from != "" || s[0].to != "" {
		t.Errorf("the names are %q and %q", s[0].from, s[0].to)
	}
	s, _ := diffSections("diff --git a/x b/y\nsimilarity index 100%\ncopy from x\ncopy to y\n")
	if ok, err := s[0].whole(nil); s[0].from != "x" || s[0].to != "y" || !ok || err != nil {
		t.Errorf("a copy: %+v, %v, %v", s[0], ok, err)
	}
	const id = "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391"
	s, _ = diffSections("diff --git a/lib b/lib\nindex " + strings.Repeat("a", 40) + ".." + id + " 160000\n--- a/lib\n+++ b/lib\n@@ -1 +1 @@\n-Subproject commit " + strings.Repeat("a", 40) + "\n+Subproject commit " + id + "\n")
	if ok, err := s[0].whole(nil); !ok || err != nil {
		t.Errorf("a submodule: %v, %v", ok, err)
	}
}

// TestPatchedRefusesHunksThatDoNotFit: their counts come from outside.
func TestPatchedRefusesHunksThatDoNotFit(t *testing.T) {
	for _, patch := range []string{"@@ -1 +1 @@\n-a\n+\n\\ No newline at end of file\n\\ No newline at end of file\n", "@@ -9 +9 @@\n-a\n+b\n", "@@ -2 +2 @@\n-b\n+c\n@@ -1 +1 @@\n-a\n+b\n", "@@ -1,4 +1 @@\n-a\n-b\n-c\n-d\n+e\n", "@@ -99999999999999999999 +1 @@\n-a\n+b\n"} {
		if text, ok := patched([]byte("a\nb\n"), patch, '+'); ok {
			t.Errorf("%q gives %q", patch, text)
		}
	}
	if hasGitID(nil, "e69de29") || !hasGitID(nil, "473a0f4c3be8a93681a267e3b1e9a7dcda1185436fe141f7749120a303721813") {
		t.Error("an id of another length: only the two that Git has count")
	}
}

// gitLabChange makes one change with Git and returns it as GitLab's raw diff and as GitLab's list, and
// how each of them pairs the files. A text that starts with "#!" is that of a file that can be run, one
// that starts with "link to " is a link, and one that starts with "module " is a submodule at that commit.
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
		modules := []string{}
		for name, text := range files {
			if id, ok := strings.CutPrefix(text, "module "); ok {
				modules = append(modules, "160000,"+id+","+name)
				continue
			}
			at := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
				t.Fatal(err)
			}
			var err error
			if to, ok := strings.CutPrefix(text, "link to "); ok {
				err = os.Symlink(to, at)
			} else {
				err = os.WriteFile(at, []byte(strings.TrimPrefix(text, "#!")), 0o600)
			}
			if err == nil && strings.HasPrefix(text, "#!") {
				err = os.Chmod(at, 0o700)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		git("add", ".")
		for _, m := range modules {
			git("update-index", "--add", "--cacheinfo", m)
		}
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
		entry := map[string]any{"old_path": from, "new_path": to, "new_file": row[0] == "A", "deleted_file": row[0] == "D",
			"renamed_file": row[0][0] == 'R', "diff": text}
		for side, at := range map[string][2]string{"a_id": {"HEAD~1", from}, "b_id": {"HEAD", to}} { // for readChangeDiff, GitLab has no such field
			if f := strings.Fields(git("ls-tree", at[0], "--", at[1])); len(f) > 2 {
				entry[side] = f[2]
			}
		}
		list = append(list, entry)
	}
	return git("diff", "--full-index", "HEAD~1", "HEAD"), list, listed + " | " + shown
}

// inMemory answers requests without a socket: a test that reads thousands of times would use up the ports.
type inMemory http.HandlerFunc

func (h inMemory) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	h(w, r)
	return w.Result(), nil
}

// readChangeDiff reads the change from a server that gives this text and this list, or no list at all,
// and that has these old contents.
func readChangeDiff(t *testing.T, raw string, list []map[string]any, old ...string) (string, error) {
	t.Helper()
	srv := inMemory(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/raw_diffs") {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, raw)
			return
		}
		if _, id, ok := strings.Cut(r.URL.Path, "/repository/blobs/"); ok {
			for _, text := range old {
				if hasGitID([]byte(text), strings.TrimSuffix(id, "/raw")) {
					_, _ = io.WriteString(w, text)
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if list == nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		base, head := strings.Repeat("b", 40), strings.Repeat("c", 40)
		refs := map[string]any{"base_sha": base, "head_sha": head, "start_sha": head}
		count, iid := strconv.Itoa(len(list)), 7
		for _, f := range list {
			if lost, ok := f["lost"].(string); ok {
				delete(refs, lost)
			}
			if of, ok := f["of"].(string); ok {
				count = of
			}
			if other, ok := f["iid"].(int); ok {
				iid = other
			}
		}
		if strings.HasSuffix(r.URL.Path, "/merge_requests/7") {
			if iid == 0 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"iid": iid, "diff_refs": refs, "changes_count": count})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/repository/tree") {
			side := map[string][2]string{base: {"old_path", "a_id"}, head: {"new_path", "b_id"}}[r.URL.Query().Get("ref")]
			entries := []map[string]any{{"path": "another", "id": strings.Repeat("d", 40)}}
			for _, f := range list {
				name, _ := f[side[0]].(string)
				if dir, _, _ := strings.Cut(name, "/"); f[side[1]] != nil && (r.URL.Query().Get("path") == "" && dir == name || r.URL.Query().Get("path") == dir && dir != name) {
					entries = append(entries, map[string]any{"path": name, "id": f[side[1]]})
				}
			}
			_ = json.NewEncoder(w).Encode(entries)
			return
		}
		_ = json.NewEncoder(w).Encode(list)
	})
	return (&GitLabForge{BaseURL: "https://gitlab.example.com", Client: &http.Client{Transport: srv}, Token: "test-token"}).ChangeDiff(ForgeRepo{Owner: "example-org", Name: "tracker"}, 7)
}
