package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
	"github.com/medici-finance/assay/statusgen/runner"
)

const podImage = "ghcr.io/acme/pod@sha256:0123456789012345678901234567890123456789012345678901234567890123"

// TestInsidePod is no test of its own: pod starts it again in a network that has only loopback.
func TestInsidePod(t *testing.T) {
	args := os.Getenv("POD_ARGS")
	if args == "" {
		t.Skip("started by the other tests only")
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	lo, _ := unix.NewIfreq("lo")
	lo.SetUint16(unix.IFF_UP)
	if err := unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, lo); err != nil {
		t.Fatal(err)
	}
	db, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "GOPROXY=off", "ASSAY_TEST_POSTGRES_DSN=" + strings.Replace(db.Addr().String(), ":", "/", 1)}
	c := &Call{Version: "v9", Ctx: context.Background(), In: strings.NewReader(""), Out: os.Stderr, Err: os.Stderr, Env: env, Now: clock}
	os.Exit(c.Do(strings.Split(args, "\n")))
}

// pod runs statusgen where there is no network, no login and no roster, on a clone of the repository.
func (r repo) pod(args ...string) (int, string) {
	r.Helper()
	checkout := filepath.Join(r.TempDir(), "app")
	r.git("clone", "-q", "--no-local", r.dir, checkout)
	var out bytes.Buffer
	cmd := exec.Command(os.Args[0], "-test.run=^TestInsidePod$")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "POD_ARGS=" + strings.Join(append(args, "--root", checkout, "--swept", r.TempDir()), "\n")}
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET,
		UidMappings: []syscall.SysProcIDMap{{HostID: os.Getuid(), Size: 1}}, GidMappings: []syscall.SysProcIDMap{{HostID: os.Getgid(), Size: 1}}}
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		r.Fatal(err)
	}
	if left := (repo{r.T, checkout, r.now, r.me}).git("status", "--porcelain"); left != "" {
		r.Errorf("the pod wrote into its checkout: %s", left)
	}
	return cmd.ProcessState.ExitCode(), out.String()
}

func podRepo(t *testing.T, extra string) (r repo, at string) {
	sandboxtest.Need(t, runner.Netns{}.Ready)
	r = newRepo(t)
	path := "docs/streams/alpha/brief-01-one.md"
	r.write(path, strings.Replace(r.read(path), "checks:\n", "checks:\n"+extra, 1))
	r.commit(worker, "ask for it")
	r.write("src/01.txt", "done\n")
	r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
	r.run("reconcile", "--apply")
	return r, r.commit(worker, "record the delivery")
}

func exchange(t *testing.T, from, to, was, now string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil || !bytes.Contains(b, []byte(was)) {
		t.Fatalf("%s has no %q: %v", from, was, err)
	}
	if err := os.WriteFile(to, bytes.Replace(b, []byte(was), []byte(now), 1), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A run in a pod counts for the account that ordered it and took it over, once, and for what was
// ordered only.
func TestPodRun(t *testing.T) {
	r, at := podRepo(t, `  - {id: db, class: service, env: "service:pg:ASSAY_TEST_POSTGRES_DSN", run: "exec 3<>/dev/tcp/$ASSAY_TEST_POSTGRES_DSN && echo reached", expect: [{kind: exit, value: "0"}]}
  - {id: who, class: ci, run: "cd && grep -qx ASSAY_BLESS_LOGIN=ada:20 .config/assay/roster.env", expect: [{kind: exit, value: "0"}]}`+"\n")
	t.Setenv("ASSAY_SERVICE_TARGET", "pg")
	jobRoster(t)
	d := t.TempDir()
	order, answer := filepath.Join(d, "order.json"), filepath.Join(d, "run.json")
	ask := []string{"verifyrun", "alpha/01", "--image", podImage, "--grant", "ASSAY_TEST_POSTGRES_DSN", "--order"}
	take := []string{"verifyrun", "--order", order, "--take-over"}

	r.identity(checker)
	if code, out, _ := r.run(append(ask, filepath.Join(r.dir, "order.json"))...); code == Yes {
		t.Errorf("an order inside the repository: %s", out)
	}
	token := *r.me
	*r.me = ""
	if code, _, _ := r.run(append(ask, order)...); code == Yes {
		t.Error("an order by nobody")
	}
	*r.me = token
	if code, out, errs := r.run(append(ask, order)...); code != Yes {
		t.Fatalf("the order: %d %s%s", code, out, errs)
	}
	if code, _, _ := r.run(append(ask, order)...); code == Yes {
		t.Error("an order was written over another")
	}
	code, out := r.pod("verifyrun", "--ordered", order, "--out", answer)
	if code != Yes || !strings.HasSuffix(out, "\nrun written to "+answer+"\n") {
		t.Fatalf("in the pod: %d\n%s", code, out)
	}
	if b, _ := os.ReadFile(answer); bytes.Contains(b, []byte("checker")) {
		t.Errorf("the pod says who ran it: %s", b)
	}
	if code, out := r.pod("verifyrun", "--ordered", order, "--out", answer); code == Yes || strings.Contains(out, "run written") {
		t.Errorf("the pod wrote over a file: %d\n%s", code, out)
	}

	refused := func(what string, args ...string) {
		t.Helper()
		if code, out, errs := r.run(args...); code != Unchecked || strings.Contains(out, "record: ") || r.git("status", "--porcelain") != "" {
			t.Errorf("%s: %d %s%s", what, code, out, errs)
		}
	}
	bad := filepath.Join(d, "bad.json")
	exchange(t, answer, bad, `"result": "pass"`, `"result": "held"`)
	refused("no answer with an exit and no reason", append(take, bad)...)
	exchange(t, order, bad, `"brief": "alpha/01"`, `"brief": "alpha/02"`)
	refused("an order changed to another brief", "verifyrun", "--order", bad, "--take-over", answer)
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := r.run(append(ask, bad)...); code != Yes {
		t.Fatal(errs)
	}
	refused("the answer to another order", "verifyrun", "--order", bad, "--take-over", answer)
	link := filepath.Join(d, "link.json")
	if err := os.Symlink(answer, link); err != nil {
		t.Fatal(err)
	}
	refused("a link", append(take, link)...)
	r.identity(worker)
	refused("somebody else's order", append(take, answer)...)
	r.identity(checker)
	path := "docs/streams/alpha/brief-01-one.md"
	was := r.read(path)
	r.write(path, strings.Replace(was, "test -f src/01.txt", "test -e src/01.txt", 1))
	if code, out, _ := r.run(append(take, answer)...); code != Unchecked || strings.Contains(out, "record: ") {
		t.Errorf("a check that was changed since: %d %s", code, out)
	}
	r.write(path, was)
	if code, out, errs := r.runIn([]string{"DESK_LOOP=verify"}, append(take, answer)...); code != Unchecked || strings.Contains(out, "record: ") || !strings.Contains(errs, "admitted") {
		t.Errorf("a verifier without an admission: %d %s%s", code, out, errs)
	}

	code, out, errs := r.run(append(take, answer)...)
	if code != Yes || !strings.Contains(out, "record: ") {
		t.Fatalf("taking it over: %d %s%s", code, out, errs)
	}
	_, name, _ := strings.Cut(out, "record: ")
	name, _, _ = strings.Cut(name, "\n")
	var e struct {
		By  struct{ Login string }
		Run struct {
			Order  string
			Checks []struct{ Sandbox string }
		}
	}
	if err := json.Unmarshal([]byte(r.read(name)), &e); err != nil || e.By.Login != "checker[bot]" && e.By.Login != "checker" || e.Run.Order == "" || len(e.Run.Checks) != 3 || e.Run.Checks[0].Sandbox != "sealed:"+podImage {
		t.Errorf("the record: %v %s", err, r.read(name))
	}
	r.commit(checker, "record the run")
	refused("a second time", append(take, answer)...)
	if err := os.Remove(order + ".taken"); err != nil {
		t.Fatal(err)
	}
	refused("a second time, without the mark", append(take, answer)...)
	if code, out, _ := r.run("verifyrun", "alpha/01", "--check", "--forge-snapshot", r.snapshot(r.merged(at+"^"))); code != Yes {
		t.Errorf("the run does not count: %s", out)
	}
	if code, out, errs := r.run("verifyflip", "--brief", "alpha/01", "--sha", at, "--runner", "checker[bot]", "--forge-snapshot", r.snapshot(r.merged(at+"^"))); code != Yes {
		t.Errorf("the flip: %d %s%s", code, out, errs)
	}
}

// Whoever wrote the work gains nothing by having a pod run its checks.
func TestPodRunOfOwnWork(t *testing.T) {
	r, at := podRepo(t, "")
	d := t.TempDir()
	order, answer := filepath.Join(d, "order.json"), filepath.Join(d, "run.json")
	r.identity(worker)
	if code, _, errs := r.run("verifyrun", "alpha/01", "--image", podImage, "--order", order); code != Yes {
		t.Fatal(errs)
	}
	if code, out := r.pod("verifyrun", "--ordered", order, "--out", answer); code != Yes {
		t.Fatal(out)
	}
	if code, out, errs := r.run("verifyrun", "--order", order, "--take-over", answer); code != Yes {
		t.Fatalf("%d %s%s", code, out, errs)
	}
	r.commit(worker, "record the run")
	if code, out, _ := r.run("verifyflip", "--brief", "alpha/01", "--sha", at, "--runner", "worker[bot]"); code != No {
		t.Errorf("the author's own run moved the brief: %d %s", code, out)
	}
}

// The operator's program gives every check a service of its own; what it says of it is one line.
func TestServiceHook(t *testing.T) {
	root, d := t.TempDir(), t.TempDir()
	put := func(dir, body string) string {
		at := filepath.Join(dir, "hook")
		if err := errors.Join(os.RemoveAll(at), os.WriteFile(at, []byte("#!/bin/sh\n"+body), 0o700)); err != nil {
			t.Fatal(err)
		}
		return at
	}
	call := func(at string) (runner.Lane, error) {
		c := &Call{Ctx: t.Context(), Env: []string{"PATH=" + os.Getenv("PATH")}}
		c.ServiceHook = at
		r := runner.Runner{Lanes: map[string]runner.Lane{}}
		err := c.hooked(&r, root)
		return r.Lanes["service"], err
	}
	for name, at := range map[string]string{"in the repository": put(root, ""), "not there": filepath.Join(d, "none"), "a folder": d} {
		if lane, err := call(at); err == nil || lane.Fresh != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, c := range map[string]struct {
		body    string
		at      string
		up, end bool
	}{
		"a server that stays": {`[ "$1" = down ] || { sleep 60 & echo "$!" >pid; echo here; exit; }; kill "$(cat pid)"`, "here", true, true},
		"no line":             {`echo "$1" >>said`, "", false, false},
		"two lines":           {`echo a; echo b`, "", false, false},
		"it fails":            {`echo a; exit 3`, "", false, false},
		"it does not end":     {`echo a; [ "$1" = up ]`, "a", true, false},
	} {
		lane, err := call(put(d, c.body))
		if err != nil {
			t.Fatal(err)
		}
		at, stop, err := lane.Fresh(t.Context())
		if (err == nil) != c.up || at != c.at {
			t.Errorf("%s: %q %v", name, at, err)
		} else if err == nil && (stop() == nil) != c.end {
			t.Errorf("%s: wrong answer to down", name)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(d, "said")); string(b) != "up\ndown\n" {
		t.Errorf("after a start that says nothing it was asked %q", b)
	}
}
