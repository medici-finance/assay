package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

type commitFilesForge struct {
	requests int
	status   int
	change   func(path string, file, blob map[string]any) // what a bad answer looks like
}

func (f *commitFilesForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string
		Variables map[string]any
	}
	f.requests++
	if f.status != 0 || json.NewDecoder(r.Body).Decode(&req) != nil || req.Query != ghCommitFilesQuery {
		w.WriteHeader(max(f.status, http.StatusNotFound))
		return
	}
	repo := map[string]any{}
	for i := range commitFilesPage {
		if use, _ := req.Variables[fmt.Sprintf("use%d", i)].(bool); !use {
			continue
		}
		path := req.Variables[fmt.Sprintf("p%d", i)].(string)
		commit := req.Variables[fmt.Sprintf("c%d", i)].(string)
		text := "content of " + path
		blob := map[string]any{"oid": blobID(text, false), "isBinary": false, "isTruncated": false, "text": text}
		file := map[string]any{"mode": gitModeRegular, "object": blob}
		if f.change != nil {
			f.change(path, file, blob)
		}
		repo[fmt.Sprintf("a%d", i)] = map[string]any{"oid": commit, "message": "for " + path, "file": file}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": repo}})
}

func commitPaths(n int) (asked []CommitPath) {
	for i := range n {
		asked = append(asked, CommitPath{Commit: fmt.Sprintf("%040x", 0xfeed0000+i), Path: fmt.Sprintf("records/%d.json", i)})
	}
	return asked
}

func TestReadCommitFilesTogether(t *testing.T) {
	fake := &commitFilesForge{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	f := &GitHubForge{Token: "stub", BaseURL: srv.URL, Client: srv.Client()}
	asked := commitPaths(56)
	got := ReadCommitFiles(f, pagedRepo, append(asked, asked[0]))
	for _, a := range asked {
		if want := (CommitFile{Content: []byte("content of " + a.Path), Message: "for " + a.Path}); !reflect.DeepEqual(got[a], want) {
			t.Fatalf("%v: got %+v", a, got[a])
		}
	}
	t.Logf("56 files at 56 commits: %d requests with a read for each file, its kind and its commit, %d together", 3*56, fake.requests)
	if fake.requests != 3 {
		t.Errorf("%d requests, want 3", fake.requests)
	}
	fake.requests = 0
	if got := ReadCommitFiles(f, pagedRepo, asked[:1]); len(got) != 0 || fake.requests != 0 {
		t.Errorf("one file: %v after %d requests, want none", got, fake.requests)
	}
	fake.status = http.StatusTooManyRequests
	if got := ReadCommitFiles(f, pagedRepo, asked); len(got) != 0 || fake.requests != 1 {
		t.Errorf("a refusal: %d files after %d requests, want none after 1", len(got), fake.requests)
	}
}

// An answer that does not prove itself is left out, and costs the others nothing.
func TestReadCommitFilesProvesEachFile(t *testing.T) {
	for name, change := range map[string]func(file, blob map[string]any){
		"a symlink":          func(f, _ map[string]any) { f["mode"] = gitModeSymlink },
		"no object":          func(f, _ map[string]any) { f["object"] = nil },
		"a binary file":      func(_, b map[string]any) { b["isBinary"] = true; b["text"] = nil },
		"binary, not said":   func(_, b map[string]any) { b["isBinary"] = nil },
		"a cut text":         func(_, b map[string]any) { b["isTruncated"] = true },
		"a text of other id": func(_, b map[string]any) { b["text"] = "something else" },
		"no text":            func(_, b map[string]any) { b["text"] = nil },
		"a replaced invalid": func(_, b map[string]any) { b["oid"] = blobID("content \xff", false); b["text"] = "content \uFFFD" },
	} {
		fake := &commitFilesForge{change: func(path string, file, blob map[string]any) {
			if path == "records/1.json" {
				change(file, blob)
			}
		}}
		srv := httptest.NewServer(fake)
		asked := commitPaths(3)
		got := ReadCommitFiles(&GitHubForge{Token: "stub", BaseURL: srv.URL, Client: srv.Client()}, pagedRepo, asked)
		srv.Close()
		if _, bad := got[asked[1]]; bad || len(got) != 2 {
			t.Errorf("%s: %d files, the bad one among them: %v", name, len(got), bad)
		}
	}
}

func TestCommitFactsFromACheckout(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "a.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "a.json")
	git("commit", "-q", "-m", "one\n\nBinding: x")
	head := git("rev-parse", "HEAD")
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	t.Setenv(RootsEnv, repo.Slug()+"="+root)

	fake := &commitFilesForge{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	at := CommitPath{Commit: head, Path: "a.json"}
	got := ReadCommitFiles(&GitHubForge{Token: "stub", BaseURL: srv.URL, Client: srv.Client()}, repo, append(commitPaths(2), at))
	if want := (CommitFile{Content: []byte("{}\n"), Message: "one\n\nBinding: x\n"}); !reflect.DeepEqual(got[at], want) || len(got) != 3 || fake.requests != 1 {
		t.Errorf("got %+v of %d after %d requests", got[at], len(got), fake.requests)
	}

	for _, dir := range []string{root, filepath.Join(root, ".git", "..")} {
		if got, ok := localHead(dir); !ok || got != head {
			t.Errorf("HEAD of %s: %q, %v", dir, got, ok)
		}
	}
	git("commit", "-q", "--allow-empty", "-m", "two")
	if got, ok := localHead(root); !ok || got != git("rev-parse", "HEAD") {
		t.Errorf("HEAD after a commit: %q, %v", got, ok)
	}
	if got, ok := localHead(t.TempDir()); ok {
		t.Errorf("a folder that is no checkout has HEAD %q", got)
	}
}

// What git refuses or reads in another way is left to git.
func TestLocalHeadLeavesTheRestToGit(t *testing.T) {
	for name, setup := range map[string]string{
		"a bare repository inside a checkout": "git clone -q --bare . at",
		"a folder of the checkout":            "mkdir at",
		"another commit's bytes": `git clone -q . at && cd at/.git/objects
			head=$(git rev-parse HEAD | sed 's,^..,&/,') other=$(git rev-parse HEAD~1 | sed 's,^..,&/,')
			rm -f $head && cp $other $head`,
	} {
		root := t.TempDir()
		cmd := exec.Command("bash", "-ec", `export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
			git init -q -b main . && git commit -q --allow-empty -m one && git commit -q --allow-empty -m two
			`+setup)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		if got, ok := localHead(filepath.Join(root, "at")); ok {
			t.Errorf("%s: HEAD is %q", name, got)
		}
	}
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if uid := os.Geteuid(); runtime.GOOS != "windows" && (!gitTrustsOwner(root, uid) || gitTrustsOwner(root, uid+1)) {
		t.Errorf("the owner of a checkout is not told from another user")
	}
}

// The checkout answers for the intervals that the forge's own reads answer, and for no other.
func TestLocalIntervalKeepsTheForgesBounds(t *testing.T) {
	root := t.TempDir()
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	git := func(in string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Stdin = strings.NewReader(in)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	var in strings.Builder
	commit := func(ref string, mark, from, merge int, files string) {
		fmt.Fprintf(&in, "commit refs/heads/%s\nmark :%d\ncommitter t <t@example.com> %d +0000\ndata 1\nx\n", ref, mark, 1700000000+mark)
		if from > 0 {
			fmt.Fprintf(&in, "from :%d\n", from)
		}
		if merge > 0 {
			fmt.Fprintf(&in, "merge :%d\n", merge)
		}
		in.WriteString(files + "\n")
	}
	file := func(name, text string) string {
		return fmt.Sprintf("M 100644 inline %s\ndata %d\n%s\n", name, len(text), text)
	}
	many := func(n int) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(file(fmt.Sprintf("d/%d", i), "x"))
		}
		return b.String()
	}
	commit("main", 1, 0, 0, file("a", "1"))
	commit("base", 2, 1, 0, file("own", "1"))
	for i := 3; i <= 1002; i++ { // a thousand commits on main
		from := i - 1
		if i == 3 {
			from = 1
		}
		commit("main", i, from, 0, file("a", strconv.Itoa(i)))
	}
	commit("thousand", 2001, 2, 1001, file("a", "1001"))
	commit("more", 2002, 2, 1002, file("a", "1002"))
	commit("wide", 2003, 2, 0, many(2999))
	commit("wider", 2004, 2, 0, many(3000))
	git("", "init", "-q")
	git(in.String(), "fast-import", "--quiet")
	t.Setenv(RootsEnv, repo.Slug()+"="+root)
	base := git("", "rev-parse", "base")
	for _, tc := range []struct {
		tip   string
		f     Forge
		paths int
	}{{"thousand", &GitHubForge{}, 1}, {"more", &GitHubForge{}, 0}, {"wide", &GitHubForge{}, 2999}, {"wider", &GitHubForge{}, 0}, {"thousand", &GitLabForge{}, 0}} {
		got, ok := LocalIntervalPaths(tc.f, repo, base, git("", "rev-parse", tc.tip))
		if ok != (tc.paths > 0) || len(got) != tc.paths {
			t.Errorf("%s on %T: %d paths, %v; want %d", tc.tip, tc.f, len(got), ok, tc.paths)
		}
	}
}

// The forge's answers do not spell every name as Git stores it. An interval with such a name is no
// answer here: looked for among the forge's names, a changed file would seem unchanged.
func TestLocalIntervalLeavesOddNamesToTheForge(t *testing.T) {
	root := t.TempDir()
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	git := func(in string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Stdin = strings.NewReader(in)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("", "init", "-q")
	git("commit refs/heads/base\ncommitter t <t@example.com> 1700000000 +0000\ndata 1\nx\n\n", "fast-import", "--quiet")
	t.Setenv(RootsEnv, repo.Slug()+"="+root)
	base := git("", "rev-parse", "base")
	for i, tc := range []struct {
		path string
		ok   bool
	}{
		{"src/plain.go", true},
		{"src/a b \u00e9 \u65e5.go", true},
		{"src/caret^[.go", true},
		{"src/esc\x1b.go", false},
		{"src/tab\t.go", false},
		{"src/c1\u009b.go", false},
		{"od\x7fd/plain.go", false},
		{"src/latin\xe9.go", false},
		{`src/\u001b.go`, false},
	} {
		var quoted strings.Builder
		for _, c := range []byte(tc.path) {
			fmt.Fprintf(&quoted, "\\%03o", c)
		}
		ref := fmt.Sprintf("t%d", i)
		git(fmt.Sprintf("commit refs/heads/%s\ncommitter t <t@example.com> 1700000001 +0000\ndata 1\nx\nfrom %s\nM 100644 inline \"%s\"\ndata 1\nx\n\n", ref, base, quoted.String()), "fast-import", "--quiet")
		got, ok := LocalIntervalPaths(&GitHubForge{}, repo, base, git("", "rev-parse", ref))
		if ok != tc.ok || ok && !got[tc.path] {
			t.Errorf("%q: %v, %v; want an answer: %v", tc.path, got, ok, tc.ok)
		}
	}
}
