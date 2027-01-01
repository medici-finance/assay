package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

// TestAsDeskread is this tool for the next test: the test binary, started under the name deskread.
func TestAsDeskread(t *testing.T) {
	base := os.Getenv("DESKREAD_TEST_FORGE")
	if base == "" {
		t.Skip("only the test below starts it")
	}
	forgeAPIBase = base
	mintTokenFn = func(string, string) (string, string, error) { return "a-token-that-is-refused", "", nil }
	sessionRoleFn = func(string) (string, string, error) { return "worker-desk", "", nil }
	os.Exit(run(strings.Fields(os.Getenv("DESKREAD_TEST_ARGS")), os.Stdout, os.Stderr))
}

// TestReconcileOnARefusedLogin: the forge answers every read with 401. `statusgen reconcile --apply`
// has that from this tool, says so, ends with could-not-check and writes nothing, though the local
// history has a delivery that it would write. A job ends as soon as a read has failed.
func TestReconcileOnARefusedLogin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for the installed tool is a shell script")
	}
	bin, dir := t.TempDir(), t.TempDir()
	if out, err := goquiet.Cmd(exec.Command("go", "build", "-o", filepath.Join(bin, "statusgen"), "github.com/medici-finance/assay/statusgen")).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	script := "#!/bin/sh\nDESKREAD_TEST_ARGS=\"$*\" exec '" + os.Args[0] + "' -test.run='^TestAsDeskread$'\n"
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		refuse(w, http.StatusUnauthorized, "Bad credentials")
	}))
	defer srv.Close()
	t.Setenv("HOME", t.TempDir())

	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=ada", "-c", "user.email=ada@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(message string, files map[string]string) {
		t.Helper()
		for p, text := range files {
			p = filepath.Join(dir, p)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git("add", "-A")
		git("commit", "-q", "-m", message)
	}
	git("init", "-q", "-b", "main")
	git("config", "remote.origin.url", "https://github.com/example-org/alpha.git")
	commit("start", map[string]string{
		"docs/streams/graph-repos.yaml":          "schema: graph-repos-v1\ncell: acme\nrepos:\n  app: {cell: acme, repo: example-org/alpha}\n",
		"docs/streams/a/README.md":               "---\nstream: a\ntitle: A\nstatus: active\npriority: P1\nrepo: example-org/alpha\nboard: generated\n---\n# A\n\n<!-- statusgen:briefs:begin -->\n<!-- statusgen:briefs:end -->\n",
		"docs/streams/a/records/01/import.jsonl": "",
		"docs/streams/a/brief-01-one.md": `---
schema: brief-v2
brief: acme:app:a:01
title: One
authored: 2026-09-01
wave: 1
effort: S
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
depends: []
issues: []
unblocks: []
sources: [s]
checks:
  - {id: c1, class: ci, run: "test -f one.txt", expect: [{kind: exit, value: "0"}]}
---
# One
`})
	commit("add it (#7)\n\nBrief: a/01", map[string]string{"one.txt": "done\n"})
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	reconcile := func(job string, more ...string) (int, string) {
		cmd := exec.Command(filepath.Join(bin, "statusgen"), append([]string{"reconcile", "--apply", "--root", dir}, more...)...)
		cmd.Dir = dir // whose origin says which forge it is
		// Nothing else: the job that runs this test has a roster and an event of its own.
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "DESKREAD_TEST_FORGE=" + srv.URL, "GITHUB_ACTIONS=" + job}
		out, _ := cmd.CombinedOutput()
		return cmd.ProcessState.ExitCode(), string(out)
	}
	for job, says := range map[string]string{"": "nothing was written", "true": "nothing was decided"} {
		asked.Store(0)
		code, out := reconcile(job, "--repo", "example-org/alpha")
		if code != 2 || !strings.Contains(out, "HTTP 401") || !strings.Contains(out, says) || asked.Load() == 0 {
			t.Errorf("GITHUB_ACTIONS=%q: exit %d, asked %d times\n%s", job, code, asked.Load(), out)
		}
		if left := git("status", "--porcelain"); left != "" {
			t.Errorf("GITHUB_ACTIONS=%q: it wrote\n%s", job, left)
		}
	}
	if code, out := reconcile("", "--offline"); code != 0 || git("status", "--porcelain") == "" {
		t.Errorf("there was nothing to write anyway: exit %d\n%s", code, out)
	}
}
