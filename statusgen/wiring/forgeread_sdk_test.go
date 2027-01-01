package wiring

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/statusgen/forge"
)

// The forge reader is a library others may build against. This module links its root package
// and no adapter, so reading an answer brings no way to sign in.

// oneIssue is what deskread prints for a repository with one open issue.
const oneIssue = `{"schema":1,"kind":"issues","repos":[{"repo":"example-org/app","issues":[{"number":7,"state":"open","title":"Read me","authorLogin":"ada","authorId":1,"authorType":"User","createdAt":"2026-11-01T00:00:00Z"}]}],"partial":[]}`

// readerMain reads the open issues as statusgen does. It is built, because a test binary also finds
// our programs on PATH and a build does not.
const readerMain = `package main

import (
	"context"
	"encoding/json"
	"os"

	"github.com/medici-finance/assay/statusgen/forge"
)

func main() {
	f := forge.Load(context.Background(), forge.Need{Repo: "example-org/app", OpenAll: true})
	titles := []string{}
	for _, i := range f.Issues {
		titles = append(titles, i.Title)
	}
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"titles": titles, "missing": f.Missing["issues"]}); err != nil {
		panic(err)
	}
}
`

// TestReaderSDKAuthorityBoundary: the released binary links no forgeread adapter, and the snapshot
// that statusgen/forge takes through deskread has no other source: without deskread beside the
// program it is unread. Requests that other packages make themselves, such as the one for a cut
// merge request text in statusgen/cli/judged.go, are not covered.
//
// regression: #10207
func TestReaderSDKAuthorityBoundary(t *testing.T) {
	for _, d := range strings.Split(goList(t, ".", "list", "-deps", "."), "\n") {
		if strings.Contains(d, "/forgeread/adapters") {
			t.Errorf("statusgen links %q", d)
		}
	}
	mod, err := os.ReadFile("../forgeread/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(mod), "require") {
		t.Errorf("forgeread/go.mod has a requirement:\n%s", mod)
	}

	t.Run("no deskread beside it, so the snapshot is unread", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the stand-ins are shell scripts")
		}
		var requests atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			_, _ = io.WriteString(w, "[]")
		}))
		defer srv.Close()

		install, onPath, started := t.TempDir(), t.TempDir(), t.TempDir()
		for _, name := range []string{"gh", "deskread"} {
			putBuilt(t, onPath, name, "#!/bin/sh\n: > '"+filepath.Join(started, name)+"'\nprintf '%s' '"+oneIssue+"'\n")
		}
		src := filepath.Join(t.TempDir(), "main.go")
		putFile(t, src, readerMain)
		reader := filepath.Join(install, "bin", "reader")
		goList(t, ".", "build", "-o", reader, src)
		read := func() (titles []string, missing string) {
			t.Helper()
			cmd := exec.Command(reader)
			cmd.Env = append(os.Environ(), "PATH="+filepath.Join(onPath, "bin"),
				"GH_TOKEN=made-up", "GITHUB_TOKEN=made-up", "GITLAB_TOKEN=made-up", "CI_JOB_TOKEN=made-up",
				"GITHUB_API_URL="+srv.URL, "CI_API_V4_URL="+srv.URL)
			out, err := cmd.Output()
			var got struct {
				Titles  []string
				Missing string
			}
			if err == nil {
				err = json.Unmarshal(out, &got)
			}
			if err != nil {
				t.Fatalf("the reader: %v\n%s", err, out)
			}
			return got.Titles, got.Missing
		}

		titles, missing := read()
		if len(titles) != 0 || !strings.Contains(missing, "deskread is started only from the folder of statusgen itself") {
			t.Errorf("issues %q, missing %q; want none, and that deskread could not be started", titles, missing)
		}
		if n := requests.Load(); n != 0 {
			t.Errorf("the server got %d requests", n)
		}
		ran, err := os.ReadDir(started)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ran {
			t.Errorf("the %s on PATH was started", e.Name())
		}

		// The same program reads once deskread stands beside it, so what stopped it was the folder.
		putBuilt(t, install, "deskread", "#!/bin/sh\nprintf '%s' '"+oneIssue+"'\n")
		if titles, missing := read(); len(titles) != 1 || titles[0] != "Read me" || missing != "" {
			t.Errorf("with deskread beside it: issues %q, missing %q", titles, missing)
		}
	})

	t.Run("a read that the caller supplies is used", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir()) // a test binary would find an installed deskread there
		f := forge.Load(context.Background(), forge.Need{Repo: "example-org/app", OpenAll: true,
			Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				if got := name + " " + strings.Join(args, " "); got != "deskread issues --repo example-org/app --live" {
					return nil, fmt.Errorf("asked %q", got)
				}
				return []byte(oneIssue), nil
			}})
		if i := f.Issues[7]; len(f.Issues) != 1 || i == nil || i.Title != "Read me" || f.Missing["issues"] != "" {
			t.Errorf("issues %v, missing %q", f.Issues, f.Missing["issues"])
		}
	})
}

// goList runs `go <args>` in dir with the workspace off and returns trimmed stdout.
func goList(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := goquiet.Cmd(cmd).Output()
	if err != nil {
		t.Fatalf("go %v in %s: %v\n%s", args, dir, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

const publishedVersion = "v1.2.0"

const forgereadPath = "github.com/medici-finance/assay/forgeread"

// publishToProxy writes the forgeread module into root as a GOPROXY=file:// layout.
func publishToProxy(t *testing.T, root string) {
	t.Helper()
	base := filepath.Join(root, filepath.FromSlash(forgereadPath), "@v")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	src := "../forgeread"
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		w, err := zw.Create(forgereadPath + "@" + publishedVersion + "/" + filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		_, err = io.Copy(w, f)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile(filepath.Join(src, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string][]byte{
		publishedVersion + ".zip":  buf.Bytes(),
		publishedVersion + ".mod":  gomod,
		publishedVersion + ".info": []byte(`{"Version":"` + publishedVersion + `","Time":"2026-10-11T00:00:00Z"}`),
		"list":                     []byte(publishedVersion + "\n"),
	} {
		if err := os.WriteFile(filepath.Join(base, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const consumerMain = `package main

import (
	"context"
	"fmt"

	"github.com/medici-finance/assay/forgeread"
)

func main() {
	res, _ := forgeread.OfflineReader{Why: "external consumer"}.OpenIssues(context.Background(), []string{"o/r"})
	frozen := forgeread.NewFrozenReader(forgeread.Result{Issues: map[string][]forgeread.Issue{"o/r": {}}})
	got, _ := frozen.OpenIssues(context.Background(), []string{"o/r", "o/missing"})
	fmt.Println(len(res.Unavailable), len(got.Issues), len(got.Unavailable), forgeread.APIVersion)
}
`

// buildConsumer builds a throwaway module that requires the library by version, with no
// workspace, no replace and only proxy as its module source. It returns the build error.
func buildConsumer(t *testing.T, proxy string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	gomod := "module example.test/consumer\n\ngo 1.25.0\n\nrequire " + forgereadPath + " " + publishedVersion + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(consumerMain), 0o644); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gomod, "replace") {
		t.Fatal("the consumer must not use a replace")
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GOWORK=off", "GOFLAGS=-mod=mod -modcacherw", "GOPROXY=file://"+proxy, "GOSUMDB=off",
			"GONOSUMDB=*", "GOMODCACHE="+filepath.Join(dir, "modcache"),
			"GOTOOLCHAIN=local", "GOPRIVATE=")
		out, err := goquiet.Cmd(cmd).CombinedOutput()
		return string(out), err
	}
	if out, err := run("build", "-o", filepath.Join(dir, "consumer"), "."); err != nil {
		return out, err
	}
	cmd := exec.Command(filepath.Join(dir, "consumer"))
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// regression: #2395
func TestReaderSDKExternalConsumer(t *testing.T) {
	if testing.Short() {
		t.Skip("builds modules")
	}
	t.Run("a consumer builds against the published module with no workspace", func(t *testing.T) {
		proxy := t.TempDir()
		publishToProxy(t, proxy)
		out, err := buildConsumer(t, proxy)
		if err != nil {
			t.Fatalf("external consumer failed: %v\n%s", err, out)
		}
		if strings.TrimSpace(out) != "1 1 1 1.2.0" {
			t.Errorf("consumer output = %q", out)
		}
	})

	t.Run("omitting the module publication fails the build", func(t *testing.T) {
		if _, err := buildConsumer(t, t.TempDir()); err == nil {
			t.Fatal("the consumer built with the module absent from the proxy — the test would pass without the publication step")
		}
	})

	t.Run("the release build of statusgen resolves the module with the workspace off", func(t *testing.T) {
		goList(t, ".", "build", "-o", filepath.Join(t.TempDir(), "statusgen"), ".")
	})

	t.Run("the release build of desk-tools resolves the module with the workspace off", func(t *testing.T) {
		goList(t, "../tools/desk", "build", "-o", filepath.Join(t.TempDir(), "deskread"), "./cmd/deskread")
	})

	t.Run("the repository has no root go.work", func(t *testing.T) {
		if _, err := os.Stat("../go.work"); err == nil {
			t.Fatal("a root go.work exists — the release builds and loopadmin's request test refuse it")
		}
	})
}

var belowRootImport = regexp.MustCompile(`"([^"]*/)?forgeread/[^"]+"`)

// belowRoot lists the lines outside tests that name an import path below the reader's root.
func belowRoot(t *testing.T, root string) (where []string) {
	t.Helper()
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		b, err := os.ReadFile(p)
		for i, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") && belowRootImport.MatchString(line) {
				where = append(where, fmt.Sprintf("%s:%d", p, i+1))
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return where
}

func TestStatusgenImportsNoFacadeBelowRoot(t *testing.T) {
	if where := belowRoot(t, "."); len(where) != 0 {
		t.Errorf("import paths below the reader's root: %v", where)
	}
	dir := t.TempDir()
	putFile(t, filepath.Join(dir, "planted.go"), "package planted\n\nimport _ \""+forgereadPath+"/adapters/github\"\n")
	if where := belowRoot(t, dir); len(where) != 1 {
		t.Fatalf("the planted import counted %d times", len(where))
	}
}
