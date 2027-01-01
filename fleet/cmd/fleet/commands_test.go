//go:build unix

package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// fleet runs the program as somebody at a terminal does.
func fleet(t *testing.T, env []string, args ...string) (out, errs string, code int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	var o, e strings.Builder
	cmd := exec.CommandContext(ctx, "/proc/self/exe", args...)
	cmd.Env, cmd.Stdout, cmd.Stderr = append(append(os.Environ(), "FLEET_TEST_MAIN=1"), env...), &o, &e
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return o.String(), e.String(), cmd.ProcessState.ExitCode()
}

// For every command: what the controller is asked, what the owner reads, and whether a script can tell that it failed.
func TestWhatEachCommandAsksAndSays(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := file("good", `[{"key":"a/01","brief":"b","waits":true,"Other":1},{"key":"a/02","unread":true,"hold":"no such file"}]`)
	const no = "409 Conflict: not in this state"
	for _, c := range []struct {
		args, asks, out, errs string
		refused               bool
		code                  int
	}{
		{args: "stop", asks: "POST /api/stop", out: `{"ok":1}`},
		{args: "stop", asks: "POST /api/stop", refused: true, errs: "fleet: " + no, code: 1},
		{args: "stop now", asks: "POST /api/stop", out: `{"ok":1}`},
		{args: "resume", asks: "POST /api/resume", out: `{"ok":1}`},
		{args: "resume", asks: "POST /api/resume", refused: true, errs: "fleet: " + no, code: 1},
		{args: "status", asks: "GET /api/state", out: `{"ok":1}`},
		{args: "submit " + good, asks: `POST /api/jobs [{"key":"a/01","brief":"b","Other":1}]`, out: `{"ok":1}`, errs: "left out: a/02: no such file"},
		{args: "submit " + good, asks: `POST /api/jobs [{"key":"a/01","brief":"b","Other":1}]`, refused: true, errs: "left out: a/02: no such file\nfleet: " + no, code: 1},
		{args: "submit", errs: "fleet: submit needs a file", code: 1},
		{args: "submit " + good + " " + good, errs: "fleet: submit needs a file", code: 1},
		{args: "submit " + dir + "/none", errs: "fleet: open " + dir + "/none: no such file or directory", code: 1},
		{args: "submit " + file("one", `{"key":"a/01"}`), errs: "fleet: the file is no list of jobs: …", code: 1},
		{args: "submit " + file("row", `[1]`), errs: "fleet: the file is no list of jobs: …", code: 1},
		{args: "submit " + file("empty", `[{"key":"a/02"}]`), errs: "left out: a/02: it has no text\nfleet: nothing in the file can be submitted", code: 1},
		{args: "approve 7 abc", asks: `POST /api/jobs/7/approve {"head":"abc"}`, out: `{"ok":1}`},
		{args: "approve 7", errs: "fleet: which job?", code: 1},
		{args: "approve 7 abc def", errs: "fleet: which job?", code: 1},
		{args: "sendback 7 abc no", asks: `POST /api/jobs/7/sendback {"head":"abc","text":"no"}`, out: `{"ok":1}`},
		{args: "sendback 7 abc no", asks: `POST /api/jobs/7/sendback {"head":"abc","text":"no"}`, refused: true, errs: "fleet: " + no, code: 1},
		{args: "sendback 7 abc", errs: "fleet: sendback needs the job, its commit and one text in quotes", code: 1},
		{args: "sendback 7 abc not quoted", errs: "fleet: sendback needs the job, its commit and one text in quotes", code: 1},
		{args: "release 7", asks: "POST /api/jobs/7/release", out: `{"ok":1}`},
		{args: "release", errs: "fleet: which job?", code: 1},
		{args: "cancel 7", asks: "POST /api/jobs/7/cancel", out: `{"ok":1}`},
		{args: "cancel", errs: "fleet: which job?", code: 1},
		{args: "set max_workers=5 merge_mode=auto daily_usd_cap=2.5", asks: `POST /api/settings {"daily_usd_cap":2.5,"max_workers":5,"merge_mode":"auto"}`, out: `{"ok":1}`},
		{args: "set max_workers=5", asks: `POST /api/settings {"max_workers":5}`, out: `{"ok":1}`},
		{args: "set max_workers=5 intake intake=on", errs: `fleet: "intake" is not NAME=VALUE`, code: 1},
		{args: "stop --db", errs: "fleet: database address is not valid", code: 1},
		{args: "", errs: strings.TrimSuffix(usage, "\n"), code: 2},
		{args: "halt", errs: strings.TrimSuffix(usage, "\n"), code: 2},
		{args: "briefs", errs: "fleet briefs import --dir D …", code: 2},
		{args: "briefs import --dir " + dir + "/none --json", errs: "fleet briefs: git rev-parse: exit status 128: fatal: cannot change to '" + dir + "/none'…", code: 2},
		{args: "worker", errs: "worker: no result: FLEET_URL and FLEET_TOKEN are required", code: 1},
	} {
		t.Run(c.args, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var asked []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				mu.Lock()
				asked = append(asked, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(b)))
				mu.Unlock()
				if r.Header.Get("Authorization") != "Bearer owner-token" {
					w.WriteHeader(http.StatusUnauthorized)
				}
				time.Sleep(30 * time.Millisecond) // a controller at work
				if c.refused {
					w.WriteHeader(http.StatusConflict)
					_, _ = io.WriteString(w, "not in this state\n")
					return
				}
				_, _ = io.WriteString(w, `{"ok":1}`)
			}))
			defer srv.Close()
			out, errs, code := fleet(t, []string{"FLEET_URL=" + srv.URL, "OPERATOR_TOKEN=owner-token", "DATABASE_URL=postgres://:no"}, strings.Fields(c.args)...)
			out, errs = strings.TrimSuffix(out, "\n"), strings.TrimSuffix(errs, "\n")
			if c.args == "worker" { // the log has the time before it
				_, errs, _ = strings.Cut(errs, " worker: ")
				errs = "worker: " + errs
			}
			if before, rest := strings.CutSuffix(c.errs, "…"); rest && strings.HasPrefix(errs, before) { // the rest is somebody else's text
				c.errs = errs
			}
			mu.Lock()
			defer mu.Unlock()
			if got := strings.Join(asked, "\n"); got != c.asks || out != c.out || errs != c.errs || code != c.code {
				t.Errorf("asks %q, want %q\nprints %q, want %q\nsays %q, want %q\nexit %d, want %d", got, c.asks, out, c.out, errs, c.errs, code, c.code)
			}
		})
	}
}

// Without an address the commands ask the port that `kubectl port-forward` opens.
func TestCommandsAskThisMachine(t *testing.T) {
	t.Setenv("FLEET_URL", "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := request(ctx, "GET", "/api/state", nil); !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), `"http://127.0.0.1:8080/api/state"`) {
		t.Error(err)
	}
}

// A command that is interrupted, with Ctrl-C or by a service manager, does not look like one that did its work.
func TestAnInterruptedCommandHasFailed(t *testing.T) {
	t.Parallel()
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for command, want := range map[string]string{"stop": "fleet: NOT STOPPED: ", "release 7": "fleet: Post "} {
			asked := make(chan struct{}, 100)
			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { asked <- struct{}{}; <-r.Context().Done() }))
			var out strings.Builder
			cmd := exec.Command("/proc/self/exe", strings.Fields(command)...)
			cmd.Env, cmd.Stderr = append(os.Environ(), "FLEET_TEST_MAIN=1", "FLEET_URL="+srv.URL), &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			<-asked
			_ = cmd.Process.Signal(sig)
			if _ = cmd.Wait(); cmd.ProcessState.ExitCode() != 1 || !strings.HasPrefix(out.String(), want) {
				t.Errorf("%s after %s: %s, %q", command, sig, cmd.ProcessState, out.String())
			}
			srv.Close()
		}
	}
}

// Whoever presses stop and sees nothing happen is told of the other way while the first is still tried.
func TestAStopThatNobodyTakesSaysSo(t *testing.T) {
	t.Parallel()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) < 6 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = io.WriteString(w, `{"stopped":true}`)
	}))
	defer srv.Close()
	out, errs, code := fleet(t, []string{"FLEET_URL=" + srv.URL}, "stop")
	if out != "{\"stopped\":true}\n" || errs != "fleet: no controller has taken the stop yet; still asking. `fleet stop --db` writes it straight to the database\n" || code != 0 {
		t.Errorf("%d %q %q", code, out, errs)
	}
}

// The owner's machine may reach the controller only through a proxy.
func TestCommandsUseTheProxyOfTheMachine(t *testing.T) {
	t.Parallel()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "for "+r.URL.String()) }))
	defer proxy.Close()
	out, errs, code := fleet(t, []string{"FLEET_URL=http://fleet.test", "HTTP_PROXY=" + proxy.URL, "http_proxy=", "NO_PROXY=", "no_proxy="}, "status")
	if out != "for http://fleet.test/api/state\n" || code != 0 {
		t.Errorf("%d %q %q", code, out, errs)
	}
}
