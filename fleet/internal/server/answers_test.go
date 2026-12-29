//go:build unix

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/testprog"
	"github.com/medici-finance/assay/statusgen/fact"
)

// whole asks and gives the answer as it stands: status, every header but the date and the length, body.
func (f *fix) whole(method, path string, head map[string]string, body string) string {
	f.t.Helper()
	q, err := http.NewRequestWithContext(f.t.Context(), method, f.url+path, strings.NewReader(body))
	if err != nil {
		f.t.Fatal(err)
	}
	for k, v := range head {
		q.Header.Set(k, v)
	}
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		return err.Error()
	}
	defer func() { _ = r.Body.Close() }()
	b, _ := io.ReadAll(r.Body)
	out := []string{}
	for k, v := range r.Header {
		if k != "Date" && k != "Content-Length" {
			out = append(out, k+": "+strings.Join(v, ", "))
		}
	}
	slices.Sort(out)
	if r.Close {
		out = append(out, "closed")
	}
	return fmt.Sprintf("%d\n%s\n\n%s", r.StatusCode, strings.Join(out, "\n"), strings.TrimSuffix(string(b), "\n"))
}

// What each route answers, whole, in each state of the attempt and of the fleet: a worker, the board and the owner's commands act on the
// status, and a person reads the text.
func TestWhatEachRouteAnswers(t *testing.T) {
	f := setup(t, 2, "build", Config{OperatorToken: "op"})
	f.c.Pods = &countedPods{}
	seed(t, f, "refs/heads/main", "main")
	f.exec(`UPDATE jobs SET repo='', state='held' WHERE id=2`)
	f.exec(`UPDATE attempts SET live=false, outcome='lost' WHERE id=2`)
	const (
		text = "\nContent-Type: text/plain; charset=utf-8\nX-Content-Type-Options: nosniff\n\n"
		js   = "\nContent-Type: application/json\n\n"
		apiT = "\nContent-Type: text/plain; charset=utf-8\nX-Content-Type-Options: nosniff\nclosed\n\n"
		apiJ = "\nContent-Type: application/json\nclosed\n\n"
		ok   = "200\nContent-Type: text/plain; charset=utf-8\n\nok"
		over = "410" + text + "attempt is over"
		refs = "/git/repo/info/refs?service=git-upload-pack"
	)
	for _, c := range []struct{ sql, method, path, token, body, want string }{
		{"", "GET", "/healthz", "", "", ok},
		{"", "GET", "/livez", "", "", ok},
		{"", "GET", "/attempt", "", "", "401" + text + "attempt token needed"},
		{"", "GET", "/attempt", "m1", "", "401" + text + "attempt token needed"},
		{"", "POST", "/attempt/heartbeat", "op", "", "401" + text + "attempt token needed"},
		{"", "GET", refs, "m1", "", "401" + text + "attempt token needed"},
		{"", "GET", "/api/state", "1", "", "401" + apiT + "operator token needed"},
		{"", "POST", "/api/stop", "", "", "401" + apiT + "operator token needed"},
		{"", "POST", "/attempt/heartbeat", "1", "", "200" + js + `{"stop":false}`},
		{"", "GET", "/git/repo/info/refs", "1", "", "403" + text + "read only"},
		{"", "GET", "/git/repo/info/refs?service=git-receive-pack", "1", "", "403" + text + "read only"},
		{"", "GET", "/git/repo/HEAD?service=git-upload-pack", "1", "", "403" + text + "read only"},
		{"", "GET", "/git/repo/git-upload-pack", "1", "", "403" + text + "read only"},
		{"", "POST", refs, "1", "", "403" + text + "read only"},
		{"", "POST", "/git/repo/git-receive-pack", "1", "", "403" + text + "read only"},
		{"", "POST", "/attempt/result", "1", `{"outcome":"no such"}`, "422" + text + `bad result: outcome "no such"`},
		// The attempt that is over: nothing at all.
		{"", "GET", "/attempt", "2", "", over},
		{"", "POST", "/attempt/heartbeat", "2", "", over},
		{"", "POST", "/attempt/checkpoint", "2", "x", over},
		{"", "POST", "/attempt/result", "2", "{}", over},
		{"", "GET", refs, "2", "", over},
		{"", "POST", "/git/repo/git-upload-pack", "2", "", over},
		{"", "GET", "/api/jobs/7", "op", "", "409" + apiT + "not possible: no such job"},
		{"", "GET", "/api/jobs/x", "op", "", "409" + apiT + "not possible: job number"},
		{"", "POST", "/api/jobs/x/cancel", "op", "", "409" + apiT + "not possible: job number"},
		{"", "POST", "/api/jobs/2/look", "op", "", "409" + apiT + "not possible: unknown action"},
		{"", "POST", "/api/jobs", "op", `[{"key":"n","brief":"b"},{"key":"k2","brief":"b"},{"key":"o","brief":"b"}]`, "200" + apiJ + `{"added":2,"already_there":1}`},
		{"", "POST", "/api/jobs", "op", `[`, "409" + apiT + "not possible: unexpected EOF"},
		{"", "POST", "/api/jobs", "op", `[{"nme":"n"}]`, "409" + apiT + `not possible: json: unknown field "nme"`},
		{"", "POST", "/api/jobs", "op", `[] []`, "409" + apiT + "not possible: one JSON value is expected"},
		{"", "POST", "/api/jobs", "op", `[{"key":"n","KEY":"o"}]`, "409" + apiT + `not possible: "key" appears twice`},
		{"", "POST", "/api/settings", "op", `{"max_workers":1,"max_workers":2}`, "409" + apiT + `not possible: "max_workers" appears twice`},
		{"", "POST", "/api/settings", "op", `{"max_workers":1} {}`, "409" + apiT + "not possible: one JSON value is expected"},
		{"", "POST", "/api/jobs/2/approve", "op", `{"head":"a","head":"b"}`, "409" + apiT + `not possible: "head" appears twice`},
		{"", "POST", "/api/jobs/2/release", "op", "", "200" + apiJ + `{"ok":true}`},
		{"", "POST", "/api/jobs/2/cancel", "op", "", "200" + apiJ + `{"ok":true}`},
		{"", "POST", "/api/stop", "op", "", "200" + apiJ + `{"stopped":true}`},
		{"", "POST", "/attempt/heartbeat", "1", "", over},
		{"", "POST", "/attempt/heartbeat?wait", "1", "", over},
		{"", "GET", "/attempt", "1", "", over},
		{"", "GET", refs, "1", "", over}, // a worker that the stop ended reads nothing more of the repository
		{"", "POST", "/git/repo/git-upload-pack", "1", "", over},
		{"", "POST", "/api/resume", "op", "", "200" + apiJ + `{"stopped":false}`},
		{"", "GET", refs, "1", "", over},
	} {
		if c.sql != "" {
			f.exec(c.sql)
		}
		token := map[string]string{"1": f.c.Token(1), "2": f.c.Token(2), "m1": f.c.ModelToken(1), "op": "op"}[c.token]
		if got := f.whole(c.method, c.path, map[string]string{"Authorization": "Bearer " + token}, c.body); got != c.want {
			t.Errorf("%s %s as %q %s:\n%s\nwant\n%s", c.method, c.path, c.token, c.body, got, c.want)
		}
	}
	page := f.whole("GET", "/", nil, "")
	head := "200\nAccept-Ranges: bytes\nCache-Control: no-cache\nContent-Security-Policy: default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'\nContent-Type: text/html; charset=utf-8\n\n<!"
	if !strings.HasPrefix(page, head) {
		t.Errorf("the board's page is\n%.600s\nwant\n%s", page, head)
	}
	var state struct {
		Control struct {
			Workers int `json:"max_workers"`
		}
	}
	set := f.whole("POST", "/api/settings", map[string]string{"x-api-key": "op"}, `{"max_workers":3}`)
	before, body, _ := strings.Cut(set, "\n\n")
	if _ = json.Unmarshal([]byte(body), &state); before+"\n\n" != "200"+apiJ || state.Control.Workers != 3 {
		t.Errorf("a new setting answers\n%s", set)
	}
	f.db.Close()
	for path, want := range map[string]string{"/healthz": "503" + text + "database unreachable", "/livez": ok} {
		if got := f.whole("GET", path, nil, ""); got != want {
			t.Errorf("%s without a database:\n%s\nwant\n%s", path, got, want)
		}
	}
}

// The job as each kind of worker gets it, field by field.
func TestTheJobThatAWorkerGets(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	main := seed(t, f, "refs/heads/main", "main")
	head := seed(t, f, "refs/fleet/head/1", "head")
	f.c.Cfg.Site, f.c.Cfg.BuildLimit, f.c.Cfg.CheckLimit = forge.Site{Git: "https://f.example", Repo: "o/r"}, 7*time.Second, 8*time.Second
	runs := api.Check{ID: "1", Class: "ci", Run: "grep -c . x", Expect: []fact.Expect{{Kind: "stdout", Op: "==", Value: "1"}}}
	asks := api.Check{ID: "2", Class: "human", Text: "look"}
	checks, _ := json.Marshal([]api.Check{runs, asks})
	f.exec(`UPDATE jobs SET key='s/01', title='T', brief='B', feedback='F', tries=2, base_sha=$1, checks=$2, idle='I', built=true`, main, checks)
	common := api.Spec{Attempt: 1, Job: 1, Key: "s/01", Title: "T", Brief: "B", Feedback: "F", Try: 3, RepoPath: "/git/repo", Origin: "https://f.example/o/r.git", SubjectRef: "refs/fleet/attempt/1", Base: main,
		Model: "claude-opus-5-6", LeaseSecs: 60}
	for kind, change := range map[string]func(*api.Spec){
		"build":  func(s *api.Spec) { s.Subject, s.Checks, s.LimitSecs = main, []api.Check{runs, asks}, 7 },
		"review": func(s *api.Spec) { s.Subject, s.Checks, s.LimitSecs, s.Idle = head, []api.Check{runs, asks}, 7, "I" },
		"check":  func(s *api.Spec) { s.Subject, s.Checks, s.LimitSecs = head, []api.Check{runs}, 8 },
	} {
		want := common
		want.Kind = kind
		change(&want)
		if kind != "check" { // whose programs nobody has reviewed
			want.ModelToken = f.c.ModelToken(1)
		}
		f.exec(`UPDATE attempts SET kind=$1, subject=$2`, kind, want.Subject)
		answer := f.whole("GET", "/attempt", map[string]string{"Authorization": "Bearer " + f.c.Token(1)}, "")
		_, body, _ := strings.Cut(answer, "\n\n")
		var got api.Spec
		if err := json.Unmarshal([]byte(body), &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v\n%s\nwant\n%+v", kind, err, answer, want)
		}
	}
}

// All that git is told when it serves a worker: which refs exist for this one, how much memory it may use, and nothing of what the
// controller's own environment or the worker's headers say.
func TestWhatGitIsToldWhenItServes(t *testing.T) {
	f := setup(t, 2, "build", Config{})
	bin := t.TempDir()
	if err := testprog.Write(filepath.Join(bin, "git"), []byte("#!/bin/sh\nprintf 'Content-Type: text/plain\\r\\n\\r\\n'\necho \"$@\"\nenv | grep -v '^PWD=\\|^PATH=\\|^SERVER_\\|^REMOTE_\\|^HTTP_HOST\\|^SCRIPT_\\|^LD_\\|^_=\\|^SHLVL=\\|^OLDPWD=' | LC_ALL=C sort\nprintf 'body '; cat\necho to stderr >&2\n")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("OPERATOR_TOKEN", "never")
	t.Setenv("GIT_DIR", "/elsewhere")
	config := []string{"transfer.hideRefs", "refs/", "transfer.hideRefs", "!refs/heads/main", "transfer.hideRefs", "!refs/fleet/attempt/2", "transfer.hideRefs", "!refs/fleet/earlier/2",
		"uploadpack.allowAnySHA1InWant", "false", "uploadpack.allowReachableSHA1InWant", "false", "uploadpack.allowTipSHA1InWant", "false", "safe.directory", "*",
		"pack.threads", "1", "pack.windowMemory", "32m", "pack.deltaCacheSize", "16m", "core.deltaBaseCacheLimit", "16m", "core.packedGitWindowSize", "8m", "core.packedGitLimit", "64m", "core.bigFileThreshold", "8m"}
	env := []string{"GATEWAY_INTERFACE=CGI/1.1", fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(config)/2), "GIT_CONFIG_NOSYSTEM=1", "GIT_HTTP_EXPORT_ALL=1", "GIT_PROJECT_ROOT=" + filepath.Dir(string(f.c.Mirror)),
		"HOME=/nonexistent", "HTTP_ACCEPT=a", "HTTP_CONTENT_ENCODING=ce", "HTTP_CONTENT_TYPE=ct", "CONTENT_TYPE=ct"}
	for i := 0; i < len(config); i += 2 {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i/2, config[i]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i/2, config[i+1]))
	}
	head := map[string]string{"Authorization": "Bearer " + f.c.Token(2), "Accept": "a", "Content-Type": "ct", "Content-Encoding": "ce", "Git-Protocol": "version=2", "Cookie": "c", "User-Agent": "u"}
	for _, c := range []struct{ method, path, query, body string }{{"GET", "/info/refs", "service=git-upload-pack", ""}, {"POST", "/git-upload-pack", "", "wants"}} {
		all := slices.Concat(env, []string{"PATH_INFO=/repo.git" + c.path, "QUERY_STRING=" + c.query, "REQUEST_METHOD=" + c.method, "REQUEST_URI=/git/repo" + c.path + strings.TrimSuffix("?"+c.query, "?")})
		if c.body != "" {
			all = append(all, fmt.Sprintf("CONTENT_LENGTH=%d", len(c.body)))
		}
		slices.Sort(all)
		want := "200\nContent-Type: text/plain\n\nhttp-backend\n" + strings.Join(all, "\n") + "\nbody " + c.body
		if got := f.whole(c.method, "/git/repo"+c.path+strings.TrimSuffix("?"+c.query, "?"), head, c.body); got != want {
			t.Errorf("%s: git got\n%s\nwant\n%s", c.path, got, want)
		}
	}
}

// A worker that sends its fetch slowly, or takes the answer slowly, holds one of the few places for git for a limited time.
func TestAStalledFetchIsLeft(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	w := &timed{ResponseWriter: httptest.NewRecorder()}
	at := time.Now()
	if err := f.s.git(w, httptest.NewRequest("GET", "/git/repo/info/refs?service=git-upload-pack", nil), 1); err != nil {
		t.Fatal(err)
	}
	near := func(until []time.Time, limit time.Duration) bool {
		return len(until) == 2 && !until[0].Before(at.Add(limit)) && !until[0].After(time.Now().Add(limit)) && until[1].IsZero()
	}
	if !near(w.until, 20*time.Second) || !near(w.write, gitTime) {
		t.Errorf("since %v: read until %v, written until %v", at, w.until, w.write)
	}
}

// Before a job is told, there must be memory for the saved work that it goes on from, with all the copies that are made of it, and for no other.
func TestSavedWorkNeedsRoom(t *testing.T) {
	f := setup(t, 1, "build", Config{})
	f.exec(`UPDATE attempts SET subject=$1`, seed(t, f, "refs/heads/main", "main"))
	const size = 1000
	ask := func(room int64) error {
		if err := f.s.lim.mem.Acquire(t.Context(), memBudget-room); err != nil {
			t.Fatal(err)
		}
		defer f.s.lim.mem.Release(memBudget - room)
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond) // and not the whole wait
		defer cancel()
		err := f.s.spec(httptest.NewRecorder(), httptest.NewRequest("GET", "/attempt", nil).WithContext(ctx), 1)
		if !errors.Is(err, errBusy) {
			err = nil // it had its room
		}
		return err
	}
	f.exec(`INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'head','h',$1)`, make([]byte, size))
	if err := ask(0); err != nil {
		t.Error("room was asked for that nobody needs:", err)
	}
	f.exec(`UPDATE bundles SET kind='checkpoint'`)
	if ask(storeFactor*size) != nil || ask(storeFactor*size-1) == nil {
		t.Error("the room is not that of its copies")
	}
}
