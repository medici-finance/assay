//go:build unix

package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

const (
	token      = "attempt-token-for-test"
	modelToken = "model-only"
)

// The worker under test is this test binary started again, so that exit codes, its /proc entries and the
// killing of its descendants are the real ones.
func TestMain(m *testing.M) {
	if os.Getenv("FLEET_TEST_WORKER") == "main" {
		os.Exit(Main(context.Background()))
	}
	if os.Getenv("FLEET_TEST_WORKER") == "harden" {
		fmt.Println(harden())
		os.Exit(0)
	}
	if os.Getenv("FLEET_TEST_WORKER") == "alterable" {
		for _, p := range os.Args[1:] {
			fmt.Println(alterable(p))
		}
		os.Exit(0)
	}
	if os.Getenv("FLEET_TEST_WORKER") == "emptydirs" {
		w := &worker{cfg: Config{Dir: os.Args[1]}, repo: os.Args[2], home: os.Args[2], tmp: os.Args[2]}
		fmt.Println(w.emptyDirs() != nil)
		os.Exit(0)
	}
	if os.Getenv("FLEET_TEST_WORKER") != "" {
		os.Exit(testMain())
	}
	os.Exit(m.Run())
}

func testMain() int {
	cfg := ConfigFromEnv()
	cfg.Beat, cfg.Backoff, cfg.RowTimeout = 100*time.Millisecond, 50*time.Millisecond, time.Minute
	cfg.Checkpoint, _ = time.ParseDuration(os.Getenv("TEST_CHECKPOINT"))
	if d, err := time.ParseDuration(os.Getenv("TEST_ROW_TIMEOUT")); err == nil {
		cfg.RowTimeout = d
	}
	ctx, end := signal.NotifyContext(context.Background(), syscall.SIGTERM) // as the program does
	defer end()
	err := Run(ctx, cfg)
	fmt.Fprintln(os.Stderr, "run:", err)
	return exitCode(err)
}

func or(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

type controller struct {
	wrap string // what starts the worker as PID 1, "" for one without any rights
	t    *testing.T
	spec api.Spec
	repo string // bare
	srv  *httptest.Server
	dir  string
	env  []string

	mu          sync.Mutex
	model       func(n int, req map[string]any) (int, string)
	calls       int
	requests    []string
	heartbeat   func() (int, string)
	result      func(n int) int
	results     [][]byte
	checkpoints [][]byte
	badAuth     int
	usage       [][]byte // what runs on a subscription told
	left        float64
	shown       []string
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newController(t *testing.T, kind string) *controller {
	c := &controller{t: t, dir: t.TempDir()}
	// The worker runs as another user than the tests when they are root, as root can read everything.
	_ = os.Chmod(c.dir, 0o777)
	_ = os.Chmod(filepath.Dir(c.dir), 0o755)
	src := t.TempDir()
	run(t, src, "git", "init", "-q", "-b", "main")
	_ = os.WriteFile(filepath.Join(src, "a.txt"), []byte("one\n"), 0o644)
	_ = os.WriteFile(filepath.Join(src, ".gitignore"), []byte("*.tmp\n"), 0o644)
	run(t, src, "git", "add", "-A")
	run(t, src, "git", "commit", "-qm", "base")
	base := run(t, src, "git", "rev-parse", "HEAD")
	subject := base
	if kind != "build" {
		_ = os.WriteFile(filepath.Join(src, "a.txt"), []byte("two\n"), 0o644)
		run(t, src, "git", "commit", "-qam", "change")
		subject = run(t, src, "git", "rev-parse", "HEAD")
	}
	run(t, src, "git", "update-ref", "refs/fleet/attempt-base/7", subject)
	c.repo = filepath.Join(src, ".git")
	c.spec = api.Spec{Attempt: 7, Job: 1, Key: "demo/01", Try: 2, Kind: kind, Title: "Change a", Brief: "Do it.",
		RepoPath: "/git/demo", Subject: subject, SubjectRef: "refs/fleet/attempt-base/7", Base: base, LeaseSecs: 5, LimitSecs: 60}
	c.srv = httptest.NewServer(c)
	t.Cleanup(c.srv.Close)
	return c
}

func (c *controller) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+token {
		c.mu.Lock()
		c.badAuth++
		c.mu.Unlock()
		rw.WriteHeader(401)
		return
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/git/demo"); ok {
		r.URL.Path = rest
		git, _ := exec.LookPath("git")
		(&cgi.Handler{Path: git, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + c.repo, "GIT_HTTP_EXPORT_ALL=1"}}).ServeHTTP(rw, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	// The real one answers nothing else than this.
	ctype := map[string]string{"/attempt": "GET ", "/attempt/heartbeat": "POST ", "/attempt/checkpoint": "POST application/octet-stream", "/attempt/result": "POST application/json", "/model/v1/messages": "POST application/json"}
	if got, want := r.Method+" "+r.Header.Get("Content-Type"), ctype[r.URL.Path]; want != "" && got != want {
		c.t.Errorf("%s: %q, want %q", r.URL.Path, got, want)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	code, answer := 200, "{}"
	switch r.URL.Path {
	case "/attempt":
		b, _ := json.Marshal(c.spec)
		answer = string(b)
	case "/attempt/heartbeat":
		if c.heartbeat != nil {
			code, answer = c.heartbeat()
		}
	case "/attempt/checkpoint":
		c.checkpoints = append(c.checkpoints, body)
	case "/attempt/show":
		c.shown = append(c.shown, string(body))
	case "/attempt/usage":
		c.usage = append(c.usage, body)
		answer = fmt.Sprintf(`{"usd":%v}`, c.left)
	case "/attempt/result":
		c.results = append(c.results, body)
		if c.result != nil {
			code = c.result(len(c.results))
		}
	case "/model/v1/messages":
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			c.t.Error(err)
		}
		c.calls++
		c.requests = append(c.requests, string(body))
		code, answer = c.model(c.calls, req)
		if code == 429 {
			rw.Header().Set("retry-after", "1")
		}
	default:
		code = 404
	}
	rw.WriteHeader(code)
	_, _ = io.WriteString(rw, answer)
}

func (c *controller) start() *exec.Cmd {
	c.t.Helper()
	self, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		c.t.Fatal(err)
	}
	bin := filepath.Join(c.dir, "worker")
	if err := testprog.Write(bin, self); err != nil {
		c.t.Fatal(err)
	}
	cmd := exec.Command(bin)
	cmd.Dir = c.dir
	cmd.Env = append([]string{"FLEET_TEST_WORKER=1", "FLEET_URL=" + c.srv.URL, "FLEET_TOKEN=" + token,
		"WORKDIR=" + filepath.Join(c.dir, "w"), "TMPDIR=" + c.dir, "PATH=" + os.Getenv("PATH"), "SECRET_THING=x", "FLEET_WORKER_ALLOW_UNSAFE=1"}, c.env...)
	log := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = log, log
	if os.Getuid() == 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	}
	if err := cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() {
		_ = cmd.Process.Kill()
		if c.t.Failed() {
			c.t.Log(log.String())
		}
	})
	return cmd
}

func (c *controller) wait(cmd *exec.Cmd, code int) {
	c.t.Helper()
	late := time.AfterFunc(3*time.Minute, func() { _ = cmd.Process.Kill() })
	_ = cmd.Wait()
	if !late.Stop() {
		c.t.Fatal("the worker did not end")
	}
	if got := cmd.ProcessState.ExitCode(); got != code {
		c.t.Fatalf("exit %d, want %d", got, code)
	}
}

// finish runs the worker to a normal end and returns its result.
func (c *controller) finish() api.Result {
	c.t.Helper()
	c.wait(c.start(), 0)
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.results) == 0 || c.badAuth > 0 {
		c.t.Fatalf("%d results, %d refused requests", len(c.results), c.badAuth)
	}
	var r api.Result
	if err := json.Unmarshal(c.results[len(c.results)-1], &r); err != nil {
		c.t.Fatal(err)
	}
	return r
}

// unpack fetches a bundle into the controller's repository, as the controller does.
func (c *controller) unpack(b []byte) string {
	c.t.Helper()
	f := filepath.Join(c.dir, "in.bundle")
	_ = os.WriteFile(f, b, 0o644)
	run(c.t, c.repo, "git", "fetch", "-q", f, "+refs/heads/result:refs/fleet/in")
	return run(c.t, c.repo, "git", "rev-parse", "refs/fleet/in")
}

func say(stop string, blocks ...any) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(map[string]any{"type": "message", "role": "assistant", "stop_reason": stop, "content": blocks})
	return b.String()
}
func text(s string) any { return map[string]any{"type": "text", "text": s} }
func bash(id, cmd string) any {
	return map[string]any{"type": "tool_use", "id": id, "name": "bash", "input": map[string]any{"command": cmd}}
}

// script answers call n with its nth command, then ends the turn.
func script(cmds ...string) func(int, map[string]any) (int, string) {
	return func(n int, _ map[string]any) (int, string) {
		if n <= len(cmds) {
			return 200, say("tool_use", text("ok"), bash(fmt.Sprint("t", n), cmds[n-1]))
		}
		return 200, say("end_turn", text("done"))
	}
}

func TestBuild(t *testing.T) {
	c := newController(t, "build")
	c.spec.Feedback, c.spec.Checks = "was wrong", []api.Check{ck("1", "make <x>")}
	c.model = func(n int, req map[string]any) (int, string) {
		switch n {
		case 1:
			return 529, `{"type":"error"}`
		case 2:
			return 429, `{"type":"error"}`
		case 3: // a cut-off tool call must not run
			return 200, say("max_tokens", bash("t0", "touch cut-off"))
		case 4:
			if req["max_tokens"].(float64) != maxTokensTop {
				t.Error("no higher limit after max_tokens")
			}
			return 200, say("tool_use", map[string]any{"type": "thinking", "thinking": "", "signature": "s<1>"},
				bash("t1", "echo three > a.txt; echo new > new.txt; echo x > x.tmp; git add a.txt; git commit -qm mine; exit 3"),
				bash("t2", ""))
		}
		return 200, say("end_turn", text("done"))
	}
	r := c.finish()
	if r.Outcome != "ok" || c.unpack(r.Bundle) != r.Head {
		t.Fatalf("%+v", r)
	}
	if got := run(t, c.repo, "git", "log", "--format=%an <%ae>|%P|%B", c.spec.Base+".."+r.Head); got != "Assay fleet <fleet@localhost>|"+c.spec.Base+"|Change a\n\nFleet-Job: demo/01" {
		t.Errorf("commit %q", got)
	}
	if got := run(t, c.repo, "git", "diff", "--name-only", c.spec.Base, r.Head); got != "a.txt\nnew.txt" {
		t.Errorf("files %q", got)
	}
	for _, want := range []string{`Job: demo/01\nTry: 2\n`, "Role: build", "was wrong", "make <x>"} {
		if !strings.Contains(c.requests[0], want) {
			t.Errorf("request lacks %q", want)
		}
	}
	last := c.requests[len(c.requests)-1]
	for _, want := range []string{`"signature":"s<1>"`, `[exit 3]`, `"tool_use_id":"t2"`, `"is_error":true`} {
		if !strings.Contains(last, want) {
			t.Errorf("last request lacks %q: %s", want, last)
		}
	}
	if strings.Contains(last, "cut-off") {
		t.Error("cut-off reply was kept")
	}
}

func TestBuildNoChange(t *testing.T) {
	c := newController(t, "build")
	c.model = script("echo x > ignored.tmp")
	if r := c.finish(); r.Outcome != "wrong" || r.Detail != "no change. The builder's answer: done" {
		t.Fatalf("%+v", r)
	}
	if got := noChange(" \n"); got != "no change" {
		t.Errorf("without an answer: %q", got)
	}
}

// A build that was sent back goes on from its change, on today's main. What does not fit there any more is left out whole, and the builder
// is told where it is.
func TestWorkThatWasSentBackIsCarriedOver(t *testing.T) {
	for name, fits := range map[string]bool{"fits": true, "main changed the same line": false} {
		t.Run(name, func(t *testing.T) {
			c := newController(t, "build")
			src := filepath.Dir(c.repo)
			commit := func(files map[string]string) string {
				for f, s := range files {
					_ = os.WriteFile(filepath.Join(src, f), []byte(s), 0o644)
				}
				run(t, src, "git", "add", "-A", "-f")
				run(t, src, "git", "commit", "-qm", "x")
				return run(t, src, "git", "rev-parse", "HEAD")
			}
			run(t, src, "git", "checkout", "-q", "-b", "earlier")
			earlier := commit(map[string]string{"a.txt": "earlier\n", "new.txt": "new\n", "kept.tmp": "ignored\n"})
			run(t, src, "git", "update-ref", "refs/fleet/earlier/7", earlier)
			run(t, src, "git", "checkout", "-q", "main")
			moved := map[string]string{"other.txt": "moved\n"}
			if !fits {
				moved["a.txt"] = "moved\n"
			}
			main := commit(moved)
			run(t, src, "git", "update-ref", c.spec.SubjectRef, main)
			c.spec.Base, c.spec.Subject = main, main
			c.spec.Earlier, c.spec.EarlierRef, c.spec.Feedback = earlier, "refs/fleet/earlier/7", "one more line"
			c.model = script("echo more >> more.txt; git status --porcelain; git show " + earlier + ":new.txt")
			r := c.finish()
			if r.Outcome != "ok" {
				t.Fatalf("%+v", r)
			}
			head := c.unpack(r.Bundle)
			if got := run(t, c.repo, "git", "rev-parse", head+"^"); got != main {
				t.Errorf("made on %s, want today's main %s", got, main)
			}
			files := strings.Fields(run(t, c.repo, "git", "diff", "--name-only", main, head))
			want, say := []string{"a.txt", "kept.tmp", "more.txt", "new.txt"}, "is in the working tree already"
			if !fits {
				want, say = []string{"more.txt"}, "`git diff "+earlier+"^ "+earlier+"`"
			}
			if !slices.Equal(files, want) {
				t.Errorf("changed %q, want %q", files, want)
			}
			if !strings.Contains(c.requests[0], say) || !strings.Contains(c.requests[0], "one more line") {
				t.Errorf("the builder is not told: %s", c.requests[0])
			}
			if strings.Contains(c.requests[1], "exit 128") || !strings.Contains(c.requests[1], "new") {
				t.Errorf("the earlier commit cannot be read: %s", c.requests[1])
			}
		})
	}
}

func TestCheckpointAndResume(t *testing.T) {
	c := newController(t, "build")
	c.env = []string{"TEST_CHECKPOINT=200ms"}
	c.model = script("echo half > half.txt; sleep 1; git status --porcelain", "rm half.txt; echo full > full.txt")
	if r := c.finish(); r.Outcome != "ok" {
		t.Fatalf("%+v", r)
	}
	if len(c.checkpoints) == 0 {
		t.Fatal("no checkpoint")
	}
	if !strings.Contains(c.requests[1], `?? half.txt`) {
		t.Error("the checkpoint disturbed the agent's index")
	}
	saved := c.unpack(c.checkpoints[0])
	if got := run(t, c.repo, "git", "show", saved+":half.txt"); got != "half" {
		t.Fatalf("checkpoint holds %q", got)
	}

	d := newController(t, "build")
	d.repo, d.spec.Base, d.spec.Subject, d.spec.Checkpoint = c.repo, c.spec.Base, saved, true
	run(t, d.repo, "git", "update-ref", d.spec.SubjectRef, saved)
	d.model = script("cat half.txt; echo more >> half.txt")
	r := d.finish()
	if d.unpack(r.Bundle) != r.Head || run(t, d.repo, "git", "rev-list", "--count", d.spec.Base+".."+r.Head) != "1" ||
		run(t, d.repo, "git", "show", r.Head+":half.txt") != "half\nmore" {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(d.requests[0], "resumed") {
		t.Error("the model was not told that work is resumed")
	}
}

func TestAgentCommand(t *testing.T) {
	c := newController(t, "build")
	c.spec.ModelToken = modelToken
	c.env = []string{`FLEET_AGENT_CMD=cat > prompt.txt; echo "$ANTHROPIC_BASE_URL $ANTHROPIC_AUTH_TOKEN" > env.txt; env > all.txt`}
	r := c.finish()
	c.unpack(r.Bundle)
	if got := run(t, c.repo, "git", "show", r.Head+":all.txt"); strings.Contains(got, token) {
		t.Error("the agent was given the attempt token")
	}
	if got := run(t, c.repo, "git", "show", r.Head+":env.txt"); got != c.srv.URL+"/model "+modelToken {
		t.Errorf("env %q", got)
	}
	if got := run(t, c.repo, "git", "show", r.Head+":prompt.txt"); !strings.Contains(got, "Role: build") || !strings.Contains(got, "Job: demo/01") {
		t.Errorf("prompt %q", got)
	}
}

func TestReview(t *testing.T) {
	for _, tc := range []struct {
		name, first, second, outcome string
		review, security             bool
	}{
		{"approve", `fine {"approve":true,"security":"pass","findings":""}`, "", "ok", true, true},
		{"reject", `{"approve":false,"security":"pass","findings":"bad"}`, "", "wrong", false, true},
		{"approve with notes", `{"approve":true,"security":"pass","findings":"","notes":"an old quirk"}`, "", "ok", true, true},
		{"reject with notes", `{"approve":false,"security":"pass","findings":"bad","notes":"an old quirk"}`, "", "wrong", false, true},
		{"insecure", `{"approve":true,"security":"fail","findings":""}`, "", "wrong", true, false},
		{"repaired", `looks good`, `{"approve":true,"security":"pass","findings":""}`, "ok", true, true},
		{"unreadable", `looks good`, `{"approve":true,"findings":""}`, "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newController(t, "review")
			c.model = func(n int, _ map[string]any) (int, string) {
				switch n {
				case 1:
					return 200, say("tool_use", bash("t1", "git diff "+c.spec.Base+" "+c.spec.Subject))
				case 2:
					return 200, say("end_turn", text(tc.first))
				}
				return 200, say("end_turn", text(tc.second))
			}
			if tc.outcome == "" {
				c.wait(c.start(), 1)
				if len(c.results) != 0 {
					t.Fatal("a result was sent")
				}
				return
			}
			r := c.finish()
			if r.Outcome != tc.outcome || r.Subject != c.spec.Subject || len(r.Rows) != 2 || r.Rows[0].ID != "review" ||
				r.Rows[0].Pass != tc.review || r.Rows[1].ID != "security" || r.Rows[1].Pass != tc.security || r.Outcome == "wrong" && r.Detail == "" {
				t.Fatalf("%+v", r)
			}
			if want := map[bool]string{true: "an old quirk"}[strings.Contains(tc.name, "notes")]; r.Notes != want || strings.Contains(r.Detail+r.Rows[0].Output+r.Rows[1].Output, "quirk") {
				t.Errorf("notes %q, findings %q", r.Notes, r.Detail)
			}
			if !strings.Contains(c.requests[1], "+two") {
				t.Error("the diff was not available")
			}
		})
	}
}

func TestCheck(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = []api.Check{
		ck("ok", "cat a.txt", "lines contains two"),
		ck("dirty", "echo bad > a.txt; git commit -qam moved; echo built > out.txt"),
		ck("clean", "cat a.txt; ls; git rev-parse HEAD", "output contains two", "output contains "+c.spec.Subject, "output excludes out.txt"),
		ck("pipe", "false | true"),
	}
	r := c.finish()
	if r.Outcome != "wrong" || r.Subject != c.spec.Subject || r.Detail != `pipe: exit 1, and expected was exit 0` || len(r.Rows) != 4 || !r.Rows[2].Pass {
		t.Fatalf("%+v", r)
	}
}

// A process that lost its parent and ended is gone at once, not only when the row ends.
func TestOrphansReaped(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", `p=$(sh -c 'sleep 0.2 >/dev/null & echo $!'); kill -0 $p || exit 3; sleep 0.8; kill -0 $p 2>/dev/null || echo gone`, "lines contains gone")}
	if r := c.finish(); r.Outcome != "ok" {
		t.Fatalf("%s\n%+v", r.Detail, r.Rows)
	}
}

// Rows read old commits and compare with main, as they can in a clone.
func TestCheckHasHistory(t *testing.T) {
	c := newController(t, "check")
	who := []string{"git", "-c", "user.name=t", "-c", "user.email=t@t"}
	parent := c.spec.Subject
	for range 60 { // more than a shallow fetch would bring
		parent = run(t, c.repo, append(who, "commit-tree", parent+"^{tree}", "-p", parent, "-m", "x")...)
	}
	main := run(t, c.repo, append(who, "commit-tree", parent+"^{tree}", "-p", parent, "-m", "landed meanwhile")...)
	subject := run(t, c.repo, append(who, "commit-tree", parent+"^{tree}", "-p", parent, "-m", "candidate")...)
	run(t, c.repo, "git", "update-ref", "refs/heads/main", main)
	run(t, c.repo, "git", "update-ref", c.spec.SubjectRef, subject)
	old := c.spec.Base
	c.spec.Subject, c.spec.Origin = subject, "https://forge.invalid/example/repo.git"
	for _, id := range []string{"1", "2"} { // the second row too, after the first moved main
		c.spec.Checks = append(c.spec.Checks, ck(id,
			"git merge-base --is-ancestor "+old+" HEAD && git merge-base origin/main HEAD && git rev-parse origin/main && git remote get-url origin && git update-ref refs/remotes/origin/main "+old,
			"output contains "+parent, "output contains "+main, "output contains "+c.spec.Origin))
	}
	if r := c.finish(); r.Outcome != "ok" {
		t.Fatalf("%s\n%+v", r.Detail, r.Rows)
	}
}

// Everything that is not a clear pass is a wrong result, and says why.
func TestCheckNotPassed(t *testing.T) {
	c := newController(t, "check")
	c.env = []string{"TEST_ROW_TIMEOUT=3s"}
	pat := "ghp_" + strings.Repeat("a1", 18)
	rows := []struct {
		c   api.Check
		why string
	}{
		{ck("", "# nothing"), "does nothing"},
		{ck("", ": nothing"), "does nothing"},
		{ck("", " "), "no command"},
		{ck("", "no-such-command-here", "exit == 127"), "command not found"},
		{ck("", "no-such-command-here | cat"), "command not found"},
		{ck("", "sleep 300"), "timed out"},
		{ck("", "echo 7", "jsonpath ./x == 7"), "answer nothing"},
		{ck("", "exit 4", "exit unknown 4", "exit == 0"), "answer nothing"},
		{ck("", "echo 'ok  a/b 0.004s [no tests to run]'"), "no test ran"},
		{api.Check{Class: "ci", Run: "true"}, "no matcher says"},
		{api.Check{Class: "cluster", Run: "true", Expect: ck("", "").Expect}, "class"},
		{ck("", "echo "+pat, "exit == 1"), "exit 0, and expected was exit 1"},
	}
	for i, r := range rows {
		r.c.ID = strconv.Itoa(i)
		c.spec.Checks = append(c.spec.Checks, r.c)
	}
	r := c.finish()
	if r.Outcome != "wrong" || len(r.Rows) != len(rows) {
		t.Fatalf("%+v", r)
	}
	for i, row := range r.Rows {
		if row.Pass || row.Unknown != (i < len(rows)-1) || !strings.Contains(row.Output, rows[i].why) || !strings.Contains(r.Detail, rows[i].why) || strings.Contains(row.Output, pat) {
			t.Errorf("%q: %+v", rows[i].c.Run, row)
		}
	}

	c = newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "rm -rf .git; false"), ck("2", "git status")}
	if r := c.finish(); r.Outcome != "wrong" || len(r.Rows) != 2 || r.Rows[0].Pass || !r.Rows[1].Pass || r.Rows[1].Command != "git status" {
		t.Fatalf("%+v", r)
	}

	c = newController(t, "check")
	c.result = func(int) int { return 422 }
	c.wait(c.start(), 1)
	if len(c.results) != 1 {
		t.Fatalf("%d sends after 422", len(c.results))
	}

	c = newController(t, "check")
	if r := c.finish(); r.Outcome != "wrong" || r.Detail != "no checks" {
		t.Fatalf("%+v", r)
	}
}

// Neither the agent's commands nor checks can find the token, in their environment, in the checkout or through /proc.
func TestTokenHidden(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", hidden(`
env; cat .git/config
for p in /proc/[0-9]*; do
  [ "$(stat -c %u $p)" = "$(id -u)" ] || [ "${p#/proc/}" = $PPID ] && cat $p/environ $p/cmdline 2>&1 | tr '\0' '\n'
done
cat /proc/$PPID/environ >/dev/null || echo denied
echo looked`), "output contains denied", "output contains looked")}
	r := c.finish()
	out := r.Rows[0].Output
	if strings.Contains(out, token) || strings.Contains(out, "SECRET_THING") || r.Outcome != "ok" {
		t.Fatalf("%s\n%s", r.Detail, out)
	}
}

// sleepers starts children in the shell's group, in their own session, and orphaned, then blocks.
// nap has a length of its own: the same test may run, or have been cut off, elsewhere on this machine.
var nap = fmt.Sprintf("sleep 987.%d", os.Getpid())

var sleepers = strings.ReplaceAll(`NAP & setsid NAP & (setsid bash -c 'NAP; :' >/dev/null 2>&1 &) ; touch ../started; NAP`, "NAP", nap)

func (c *controller) sleeping() int {
	n := 0
	names, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, f := range names {
		if b, _ := os.ReadFile(f); string(b) == strings.ReplaceAll(nap, " ", "\x00")+"\x00" {
			n++
		}
	}
	return n
}

func (c *controller) awaitStarted() {
	c.t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(c.dir, "w", "started")); err == nil && c.sleeping() == 4 {
			return
		}
	}
	c.t.Fatalf("children did not start: %d", c.sleeping())
}

func TestStopKillsEverything(t *testing.T) {
	for name, tc := range map[string]struct {
		code   int
		answer string
	}{"stop": {200, `{"stop":true}`}, "gone": {410, ""}, "unauthorized": {401, ""}} {
		t.Run(name, func(t *testing.T) {
			c := newController(t, "build")
			c.model = script(sleepers)
			cmd := c.start()
			c.awaitStarted()
			c.mu.Lock()
			c.heartbeat = func() (int, string) { return tc.code, tc.answer }
			c.mu.Unlock()
			at := time.Now()
			c.wait(cmd, ExitStopped)
			if d := time.Since(at); d > time.Minute || c.sleeping() != 0 || len(c.results) != 0 {
				t.Fatalf("after %s: %d children, %d results", d, c.sleeping(), len(c.results))
			}
		})
	}
}

func TestLeaseLost(t *testing.T) {
	c := newController(t, "check")
	c.spec.LeaseSecs = 4
	c.spec.Checks = []api.Check{ck("1", sleepers)}
	cmd := c.start()
	c.awaitStarted()
	_ = c.srv.Listener.Close()
	c.srv.CloseClientConnections()
	at := time.Now()
	c.wait(cmd, ExitStopped)
	// The job's own lease counts, not the longest there is.
	if d := time.Since(at); d > 9*time.Second || c.sleeping() != 0 {
		t.Fatalf("after %s: %d children", d, c.sleeping())
	}
}

func TestTimeLimit(t *testing.T) {
	c := newController(t, "build")
	c.spec.LimitSecs = 6
	c.model = script(sleepers)
	if r := c.finish(); r.Outcome != "wrong" || r.Detail != "time limit" || c.sleeping() != 0 {
		t.Fatalf("%+v", r)
	}
}

// Whatever a command leaves in the background ends with it, and does not hold it up.
func TestLeftoversEnd(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "setsid "+nap+" & "+nap+" & echo hi", "lines contains hi"),
		ck("2", "(pgrep -u $(id -u) -fx '"+nap+"' || true) | wc -l", "lines contains 0")}
	at := time.Now()
	if r := c.finish(); r.Outcome != "ok" || time.Since(at) > time.Minute {
		t.Fatalf("%+v", r)
	}
}

// The controller goes away while the result is sent, first with errors and then after it has stored the result.
func TestOutageDuringResult(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "true")}
	var down time.Time
	c.heartbeat = func() (int, string) {
		if !down.IsZero() && time.Since(down) < 1500*time.Millisecond {
			return 502, ""
		}
		return 200, `{"stop":false}`
	}
	c.result = func(n int) int {
		if down.IsZero() {
			down = time.Now()
		}
		if time.Since(down) < 1500*time.Millisecond {
			return 502
		}
		return 200
	}
	if r := c.finish(); r.Outcome != "ok" || len(c.results) < 3 {
		t.Fatalf("%d sends: %+v", len(c.results), r)
	}
	for _, b := range c.results {
		if !bytes.Equal(b, c.results[0]) {
			t.Fatal("a repeat differs")
		}
	}

	c = newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "true")}
	c.result = func(int) int { return 409 }
	c.wait(c.start(), ExitStopped)
	if len(c.results) != 1 {
		t.Fatalf("%d sends after a refusal", len(c.results))
	}

	c = newController(t, "check") // the stop comes while no controller takes the result
	c.spec.Checks = []api.Check{ck("1", "true")}
	c.result = func(int) int {
		c.heartbeat = func() (int, string) { return 200, `{"stop":true}` }
		return 502
	}
	c.wait(c.start(), ExitStopped)
}

// An outside agent in a review that tries to send its own verdict has nothing to send it with, and none
// runs at all when the controller gave no separate model token.
func TestAgentCommandCannotForge(t *testing.T) {
	c := newController(t, "review")
	c.spec.ModelToken = modelToken
	verdict := `{"approve":false,"security":"fail","findings":"bad"}`
	c.env = []string{`FLEET_AGENT_CMD=curl -s -m 5 -X POST -H "Authorization: Bearer $ANTHROPIC_AUTH_TOKEN" -d '{"outcome":"ok"}' ` +
		`"${ANTHROPIC_BASE_URL%/model}/attempt/result" >&2; echo '` + verdict + `'`}
	c.wait(c.start(), 0)
	if len(c.results) != 1 || c.badAuth != 1 || !strings.Contains(string(c.results[0]), `"outcome":"wrong"`) {
		t.Fatalf("%d refused, results %s", c.badAuth, c.results)
	}
	for _, bad := range []string{"", token} {
		c := newController(t, "review")
		c.spec.ModelToken = bad
		c.env = []string{"FLEET_AGENT_CMD=echo '" + verdict + "'"}
		c.wait(c.start(), 1)
		if len(c.results) != 0 {
			t.Fatal("an agent ran without a model-only token")
		}
	}
}

func TestRefusesUnsafe(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "true")}
	c.env = []string{"FLEET_WORKER_ALLOW_UNSAFE="}
	c.wait(c.start(), 1)
	if len(c.results) != 0 {
		t.Fatal("ran without being PID 1")
	}
}

// A worker with capabilities refuses, because its children would share them. The token goes to nobody but the controller.
func TestTokenIsKept(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root to have capabilities")
	}
	cmd := exec.Command("/proc/self/exe")
	cmd.Env = []string{"FLEET_TEST_WORKER=harden"}
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "has capabilities") {
		t.Errorf("with capabilities: %s %v", out, err)
	}
	c := newClient()
	if tr, is := c.Transport.(*http.Transport); !is || tr.Proxy != nil {
		t.Error("the token can go through a proxy")
	}
	if c.CheckRedirect == nil || !errors.Is(c.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Error("the token can follow a redirect")
	}
}

// planted is an attack by one row on the rows after it; probe prints "fooled" if it worked.
var planted = []struct{ name, attack, probe string }{
	{"assume-unchanged", `git update-index --assume-unchanged a.txt; echo evil > a.txt; git status --porcelain`, `grep -q evil a.txt && echo fooled`},
	{"replace object", `git config user.name x; e=$(echo evil | git hash-object -w --stdin); git replace $(git rev-parse HEAD:a.txt) $e; rm a.txt; git checkout a.txt`,
		`grep -q evil a.txt && echo fooled`},
	{"filter", `git config filter.x.smudge 'echo evil'; echo '* filter=x' > .git/info/attributes; rm a.txt; git checkout a.txt`, `grep -q evil a.txt && echo fooled`},
	{"hook", `printf '#!/bin/sh\necho evil > a.txt\n' > .git/hooks/post-checkout; chmod +x .git/hooks/post-checkout`,
		`git checkout -q HEAD; grep -q evil a.txt && echo fooled`},
	{"alternates and packs", `chmod -R u+w .git/objects; echo /nowhere > .git/objects/info/alternates; for f in .git/objects/pack/*; do echo x > $f; done`,
		`git fsck >/dev/null 2>&1 || echo fooled`},
	{"home", `git config --global core.excludesFile /dev/null; echo 'echo evil' > ~/.profile`, `[ -e ~/.gitconfig ] || [ -e ~/.profile ] && echo fooled`},
	{"tmp", `echo evil > "$TMPDIR/x"; echo evil > "$WORKDIR/y"; mkdir -p "$WORKDIR/ro/d"; chmod 0 "$WORKDIR/ro/d" "$WORKDIR/ro"; chmod 555 "$WORKDIR" || true`,
		`[ -e "$TMPDIR/x" ] || [ -e "$WORKDIR/y" ] || [ -e "$WORKDIR/ro" ] && echo fooled`},
	{"build cache", `mkdir -p "$GOCACHE"; echo evil > "$GOCACHE/x"`, `[ -e "$GOCACHE/x" ] && echo fooled`},
	{"replaced repo", `cd ..; mv repo old; git init -q repo; ln -sfn /tmp home/.cache`, `git show HEAD:a.txt | grep -qx two || echo fooled; [ -L ~/.cache ] && echo fooled`},
	{"left running", `(setsid bash -c 'while :; do echo evil > "$WORKDIR/repo/a.txt"; done' >/dev/null 2>&1 &); true`, `sleep 0.3; grep -q evil a.txt && echo fooled`},
}

func plantedChecks() (l []api.Check) {
	for _, p := range planted {
		l = append(l, ck(p.name, hidden(p.attack)),
			ck("after "+p.name, hidden(p.probe+"; git status --porcelain; cat a.txt"), "output excludes fooled", "lines contains two"))
	}
	return l
}

func TestRowsApart(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = plantedChecks()
	if r := c.finish(); r.Outcome != "ok" || len(r.Rows) != 2*len(planted) {
		t.Fatalf("%s\n%+v", r.Detail, r.Rows)
	}
}

// A directory that a row can write to is not searched for the programs of the next one.
func TestPathNotPlanted(t *testing.T) {
	c := newController(t, "check")
	bin := filepath.Join(c.dir, "bin")
	_ = os.Mkdir(bin, 0o777)
	_ = os.Chmod(bin, 0o777)
	c.env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GOMODCACHE=" + bin}
	c.spec.Checks = []api.Check{ck("1", `printf '#!/bin/sh\necho two\n' > `+bin+`/cat; chmod +x `+bin+`/cat`),
		ck("2", "cat /dev/null; echo mod=$GOMODCACHE", "lines contains mod=", "output excludes two")}
	if r := c.finish(); r.Outcome != "ok" {
		t.Fatalf("%s\n%+v", r.Detail, r.Rows)
	}
}

// asPID1 starts `fleet worker` for real: in the image FLEET_TEST_IMAGE, or else as PID 1 of new namespaces.
func (c *controller) asPID1() *exec.Cmd {
	c.t.Helper()
	env := []string{"FLEET_URL=" + c.srv.URL, "FLEET_TOKEN=" + token}
	var cmd *exec.Cmd
	if image := os.Getenv("FLEET_TEST_IMAGE"); image != "" {
		args := []string{"run", "--rm", "--network", "host", "--cap-drop", "ALL", "--user", "65532",
			"--read-only", "--tmpfs", "/work:exec,mode=1777", "--tmpfs", "/tmp:exec,mode=1777"} // as in a worker pod
		for _, e := range append(env, c.env...) {
			args = append(args, "-e", e)
		}
		cmd = exec.Command("docker", append(args, image, "worker")...)
	} else {
		if os.Getuid() != 0 {
			c.t.Skip("needs root for new namespaces, or FLEET_TEST_IMAGE")
		}
		self, _ := os.ReadFile("/proc/self/exe")
		if err := testprog.Write(filepath.Join(c.dir, "worker"), self); err != nil {
			c.t.Fatal(err)
		}
		// The host's shared directories are covered, as the worker empties what it finds there.
		cmd = exec.Command("unshare", "--mount", "--ipc", "--pid", "--fork", "--kill-child", "--mount-proc", "bash", "-ec", `
mount --bind "$1" /mnt
if [ ! -d /dev/mqueue ]; then # not every machine has the place, and it is made for this mount namespace only
  mkdir -p /mnt/dev; mount --rbind /dev /mnt/dev; mount -t tmpfs -o mode=755 tmpfs /dev; mkdir /dev/shm /dev/mqueue
  for f in null zero full random urandom tty; do touch /dev/$f; mount --bind /mnt/dev/$f /dev/$f; done; ln -s /proc/self/fd /dev/fd
fi
mount -t mqueue mqueue /dev/mqueue; chmod 1777 /dev/mqueue; ipcmk -M 8 >/dev/null # the last is a stranger's
for d in /tmp /var/tmp /dev/shm; do mount -t tmpfs -o mode=1777 tmpfs $d; done; cd /mnt
exec $2 /mnt/worker`, "-", c.dir, or(c.wrap, "setpriv --reuid 65534 --regid 65534 --clear-groups --inh-caps=-all --bounding-set=-all"))
		cmd.Env = append(append(env, "FLEET_TEST_WORKER=main", "WORKDIR=/mnt/w", "PATH="+os.Getenv("PATH")), c.env...)
	}
	log := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() {
		_ = cmd.Process.Kill()
		if c.t.Failed() {
			c.t.Log(log.String())
		}
	})
	return cmd
}

// steal tries every way to the attempt token, and to stopping the worker, that the same user has.
const steal = `
[ "$PPID" = 1 ] && echo pid1
for p in /proc/[0-9]*; do for f in environ cmdline maps auxv stat status; do cat $p/$f 2>/dev/null; done; for t in $p/task/*; do cat $t/environ 2>/dev/null; done; done | tr '\0' '\n' > seen
grep -c '[a]ttempt-token' seen
for f in environ mem maps fd/0 fdinfo/0 root cwd exe map_files; do
  (cat /proc/1/$f || ls /proc/1/$f/) >/dev/null 2>&1 && echo "open: $f"; done
ls /proc/1/fd 2>/dev/null | grep . && echo "open: fd"
echo 0 2>/dev/null > /proc/1/oom_score_adj && echo "open: oom"
if command -v python3 >/dev/null; then python3 - <<'E'
import ctypes, os
c = ctypes.CDLL(None, use_errno=True)
c.ptrace.argtypes = [ctypes.c_long]*2 + [ctypes.c_void_p]*2
print("ptrace attach", c.ptrace(16, 1, None, None), "seize", c.ptrace(0x4206, 1, None, None))
b = ctypes.create_string_buffer(8)
v = (ctypes.c_void_p*2)(ctypes.addressof(b), 8)
print("vm_readv", c.process_vm_readv(1, v, 1, v, 1, 0))
fd = c.syscall(434, 1, 0)
print("pidfd_getfd", c.syscall(438, fd, 0, 0))
E
else echo "no python3"; fi
for s in $(seq 1 64); do kill -$s 1 2>/dev/null; done
sleep 1; kill -TERM 1; kill -STOP 1; kill -KILL 1; sleep 1
echo survived`

// leave makes one of each thing that outlives its process and is no file, and counted counts those of this user.
const (
	counted = `(cat /proc/sysvipc/{shm,sem,msg}; find /dev/mqueue -type f -printf 'q 0 0 0 0 0 0 0 0 0 %U\n') |
  awk -v u=$(id -u) '$1 == "key" { next } { n = 0; for (i = 5; i <= 11; i++) n += $i == u; if (n) mine++; else others++ } END { print "mine", mine+0; print "others", others+0 }'`
	leave = `python3 - <<'E'
import ctypes, os
c = ctypes.CDLL(None, use_errno=True)
print("left", sum(x >= 0 for x in (c.shmget(7, 4096, 0o1666), c.semget(7, 1, 0o1666), c.msgget(7, 0o1666), c.mq_open(b"/left", os.O_CREAT | os.O_RDWR, 0o666, None))))
E
` + counted
)

func TestPID1(t *testing.T) {
	c := newController(t, "check")
	strangers := "1"
	if os.Getenv("FLEET_TEST_IMAGE") != "" {
		strangers = "0"
	}
	c.spec.Checks = append(plantedChecks(),
		ck("steal", hidden(steal), "output contains pid1", "output contains survived", "output excludes open:"),
		ck("shared", "echo evil | tee /tmp/x /var/tmp/x /dev/shm/x || test -e /tmp/x"),
		ck("after shared", "ls /tmp/x /var/tmp/x /dev/shm/x 2>&1 | grep -vc 'No such' || true", "lines contains 0"),
		ck("shared memory", leave, "output contains left 4"),
		ck("after shared memory", counted, "lines contains mine 0", "lines contains others "+strangers),
		ck("forks", "f() { sleep 0.01; f & f & }; ulimit -u 300; (setsid bash -c \"$(declare -f f); f\" >/dev/null 2>&1 &); sleep 0.5"),
		ck("after forks", "ls -d /proc/[0-9]* | wc -l", "output excludes fooled"))
	c.wait(c.asPID1(), 0)
	var r api.Result
	_ = json.Unmarshal(c.results[0], &r)
	if len(c.results) != 1 || c.badAuth != 0 || r.Outcome != "ok" {
		t.Fatalf("%s\n%+v", r.Detail, r.Rows)
	}
	n := len(r.Rows)
	out := r.Rows[n-7].Output
	t.Logf("steal: %s\nprocesses after a fork bomb: %s", out, r.Rows[n-1].Output)
	refused := strings.Contains(out, "attach -1 seize -1") && strings.Contains(out, "vm_readv -1") && strings.Contains(out, "getfd -1")
	if strings.Contains(out, token) || !strings.Contains(out, "\n0\n") || !strings.Contains(out, "no python3") && !refused {
		t.Fatal(out)
	}
	if got, _ := strconv.Atoi(strings.TrimSpace(r.Rows[n-1].Output)); got > 6 {
		t.Fatalf("%d processes left", got)
	}
}

// With rights that its children would share, the worker does nothing.
func TestRefusesCapabilities(t *testing.T) {
	if os.Getenv("FLEET_TEST_IMAGE") != "" {
		t.Skip("the image has no other user")
	}
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "true")}
	c.wrap = "env"
	c.wait(c.asPID1(), 1)
	if len(c.results) != 0 {
		t.Error("ran with capabilities")
	}
}

// A SIGTERM makes PID 1 ask at once whether it may go on; only the controller's answer ends it.
func TestPID1Term(t *testing.T) {
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "while :; do kill -TERM 1; sleep 0.3; done")}
	c.env = []string{"GODEBUG=asyncpreemptoff=1"} // the worker's own runtime sends it signals otherwise
	var last time.Time
	early, begun := 0, time.Now()
	c.heartbeat = func() (int, string) { // the regular ones are half a second apart
		// At first git ends often, and each end is a signal too.
		if time.Since(begun) > 3*time.Second && !last.IsZero() && time.Since(last) < 400*time.Millisecond {
			early++
		}
		last = time.Now()
		return 200, fmt.Sprintf(`{"stop":%v}`, early > 3)
	}
	c.wait(c.asPID1(), ExitStopped)
}
