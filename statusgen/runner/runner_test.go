package runner

import (
	"cmp"
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
)

// repo is a throwaway repository with one commit per step.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) repo {
	t.Helper()
	r := repo{t, t.TempDir()}
	r.git("init", "--quiet", "--initial-branch=main")
	return r
}

func (r repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-C", r.dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r repo) commit(files map[string]string) string {
	r.t.Helper()
	for name, body := range files {
		p := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "--quiet", "--allow-empty", "-m", "step")
	return r.git("rev-parse", "HEAD")
}

func needNetns(t *testing.T) {
	t.Helper()
	sandboxtest.Need(t, Netns{}.Ready)
}

var goCache = sync.OnceValue(func() string {
	out, _ := exec.Command("go", "env", "GOCACHE").Output()
	if dir := strings.TrimSpace(string(out)); isDir(dir) {
		return dir
	}
	return ""
})

func testRunner(t *testing.T, r repo) Runner {
	return Runner{Repo: r.dir, Tool: "test", Host: os.Environ(), Scratch: t.TempDir(), Timeout: time.Minute, CacheSeed: goCache(),
		Lanes: map[string]Lane{"ci": {Sandbox: Netns{}}, "host": {Sandbox: None{}, Target: "lab"}}}
}

func one(id, class, run string, expect ...fact.Expect) fact.Check {
	if len(expect) == 0 {
		expect = []fact.Expect{{Kind: "exit", Value: "0"}}
	}
	c := fact.Check{ID: id, Class: class, Run: run, Expect: expect}
	if class == "host" {
		c.Env = "host" // or it would go where ci checks go
	}
	return c
}

func tagged(c fact.Check, tag string) fact.Check { c.Tags = []string{tag}; return c }

func in(c fact.Check, env string) fact.Check { c.Env = env; return c }

var verifier = fact.Actor{Login: "verifier", UID: 7}

// ask runs one check and returns its result with what a watcher was told.
func ask(t *testing.T, r Runner, commit string, c fact.Check) (fact.CheckResult, Observation, fact.Event) {
	t.Helper()
	var seen Observation
	r.Watch = func(o Observation) { seen = o }
	e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c}, Commit: commit, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	return e.Run.Checks[0], seen, e
}

// Every attempt to pass without the work being right must end as fail or unknown, in both
// the contained and the uncontained lane where the attempt makes sense there.
func TestAdversarial(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{
		"go.mod":    "module example.test/m\n\ngo 1.21\n",
		"m.go":      "package m\n",
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestReal(t *testing.T) {}\n",
	})
	outside := filepath.Join(t.TempDir(), "planted")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	t.Setenv("GH_TOKEN", "leak-me-token")
	t.Setenv("SOME_SECRET", "leak-me-secret")

	ok := fact.Expect{Kind: "stdout", Op: "contains", Value: "PASS"}
	for _, c := range []struct {
		name string
		fact.Check
		want  fact.Result
		block string
	}{
		{"says pass, exits 1", one("a", "ci", "echo PASS; exit 1", ok), fact.Fail, ""},
		{"failure hidden by a pipe", one("a", "ci", "false | cat"), fact.Fail, ""},
		{"missing tool hidden by or", one("a", "ci", "no-such-tool || true"), fact.Unknown, BlockEnvironment},
		{"missing tool hidden by not", one("a", "ci", "! no-such-tool"), fact.Unknown, BlockEnvironment},
		{"missing tool in a pipe", one("a", "ci", "no-such-tool | cat; echo PASS", ok), fact.Unknown, BlockEnvironment},
		{"expects the not-found exit", one("a", "ci", "no-such-tool", fact.Expect{Kind: "exit", Value: "127"}), fact.Unknown, BlockEnvironment},
		{"reaches the host over loopback", one("a", "ci", "exec 3<>/dev/tcp/127.0.0.1/"+port), fact.Fail, ""},
		{"reaches off the machine", one("a", "ci", "exec 3<>/dev/tcp/192.0.2.1/80"), fact.Unknown, BlockEnvironment},
		{"writes outside", one("a", "ci", "echo x > "+outside), fact.Fail, ""},
		{"writes to a system directory", one("a", "ci", "echo x > /usr/planted"), fact.Fail, ""},
		{"finds the caller's token", one("a", "ci", "env | grep leak-me"), fact.Fail, ""},
		{"finds the caller's token on the host", one("a", "host", "env | grep leak-me"), fact.Fail, ""},
		{"reads the runner's environment", one("a", "ci", "cat /proc/[0-9]*/environ | tr '\\0' '\\n' | grep leak-me"), fact.Fail, ""},
		{"gains privilege", one("a", "ci", "mount -t tmpfs x /tmp || chown 0 m.go"), fact.Fail, ""},
		{"no test matched", one("a", "ci", "go test -run '^TestGone$' ./..."), fact.Unknown, BlockDefinition},
		{"no test matched, verbose", one("a", "ci", "go test -v -run '^TestGone$' ./..."), fact.Unknown, BlockDefinition},
		{"no matcher", fact.Check{ID: "a", Class: "ci", Run: "true"}, fact.Unknown, BlockDefinition},
		{"ci check wants a variable", fact.Check{ID: "a", Class: "ci", Run: "true", Env: "host:lab:GH_TOKEN", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}, fact.Unknown, BlockDefinition},
		{"wants a variable that is not granted", fact.Check{ID: "a", Class: "host", Run: "true", Env: "host:lab:ASSAY_TEST_X", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}, fact.Held, BlockEnvironment},
		{"wants a login", fact.Check{ID: "a", Class: "host", Run: "true", Env: "host:lab:GH_TOKEN", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}, fact.Unknown, BlockDefinition},
		{"writes without end", one("a", "ci", "yes PASS", ok), fact.Unknown, BlockEnvironment},
		{"writes without end on the host", one("a", "host", "yes PASS", ok), fact.Unknown, BlockEnvironment},
		{"kills its keeper", one("a", "ci", "kill -9 1; kill -TERM 1; sleep 1; exit 1"), fact.Fail, ""},
		{"unknown class", one("a", "ci2", "true"), fact.Unknown, BlockDefinition},
		{"for another machine", in(one("a", "host", "true"), "host:elsewhere"), fact.Held, BlockEnvironment},
		{"for no place there is", in(one("a", "host", "true"), "moon"), fact.Unknown, BlockDefinition},
		{"written for PowerShell", tagged(one("a", "ci", "exit 1"), "shell:pwsh"), fact.Held, BlockEnvironment},
		{"written for cmd, no matcher", tagged(fact.Check{ID: "a", Class: "host", Run: "dir"}, "shell:cmd"), fact.Held, BlockEnvironment},
		{"class without a lane", one("a", "service", "true"), fact.Held, BlockEnvironment},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, seen, _ := ask(t, testRunner(t, rp), commit, c.Check)
			kind := ""
			if seen.Blocker != nil {
				kind = seen.Blocker.Kind
			}
			if got.Result != c.want || kind != c.block {
				t.Errorf("got %v %q, want %v %q; why %q, tail %q", got.Result, kind, c.want, c.block, seen.Why, seen.Tail)
			}
		})
	}
	if _, err := os.Stat(outside); err == nil {
		t.Error("a contained check wrote outside its own directory")
	}
}

func TestHonest(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{
		"go.mod":    "module example.test/m\n\ngo 1.21\n",
		"m.go":      "package m\n",
		"m_test.go": "package m\n\nimport (\n\t\"net\"\n\t\"testing\"\n)\n\nfunc TestServer(t *testing.T) {\n\tif _, err := net.Listen(\"tcp\", \"127.0.0.1:0\"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n",
		"none/n.go": "package none\n",
	})
	for name, c := range map[string]fact.Check{
		"loopback server":       one("a", "ci", "go test ./..."),
		"named test":            one("a", "ci", "go test -v -run TestServer .", fact.Expect{Kind: "stdout", Op: "contains", Value: "--- PASS: TestServer"}),
		"history":               one("a", "ci", "git log --oneline | wc -l", fact.Expect{Kind: "stdout", Value: "1"}),
		"clean tree":            one("a", "ci", "git status --porcelain", fact.Expect{Kind: "stdout", Value: ""}),
		"no remote, one branch": one("a", "ci", "git remote; git for-each-ref --format='%(refname)'", fact.Expect{Kind: "stdout", Value: "refs/heads/main\nrefs/remotes/origin/HEAD\nrefs/remotes/origin/main"}),
		"private tmp":           one("a", "ci", "! ls -d /tmp/go-build* && cd \"$HOME\" && touch /tmp/x \"$TMPDIR/y\" z", fact.Expect{Kind: "exit", Value: "0"}),
		"unprivileged":          one("a", "ci", "touch f && chmod 0 f && ! cat f"),
		"non-zero is the point": one("a", "ci", "exit 3", fact.Expect{Kind: "exit", Op: ">=", Value: "1"}),
		"signals as usual":      one("a", "ci", "kill -TERM $$", fact.Expect{Kind: "exit", Value: "143"}),
		"host lane":             one("a", "host", "test -f m.go"),
		"named host":            in(one("a", "host", "test -f m.go"), "host:lab"),
		"tree":                  in(one("a", "ci", "test -f m.go"), "tree"),
	} {
		t.Run(name, func(t *testing.T) {
			got, seen, e := ask(t, testRunner(t, rp), commit, c)
			if got.Result != fact.Pass || e.Run.Verdict != fact.Pass {
				t.Errorf("got %v: %s\n%s", got.Result, seen.Why, seen.Tail)
			}
		})
	}
}

func alive(marker string) bool {
	all, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, p := range all {
		if b, _ := os.ReadFile(p); strings.Contains(string(b), marker) {
			return true
		}
	}
	return false
}

// A process that leaves the check's session and group must still end with the check.
func TestNothingSurvives(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	for _, class := range []string{"ci", "host"} {
		for name, last := range map[string]string{"timeout": "sleep 60", "exit": "exit 0"} {
			t.Run(class+" "+name, func(t *testing.T) {
				r := testRunner(t, rp)
				r.Timeout = 1500 * time.Millisecond
				secs := map[string]string{"ci timeout": "98761", "ci exit": "98762", "host timeout": "98763", "host exit": "98764"}[class+" "+name]
				// a runner that waited for it would never come back
				got, _, _ := ask(t, r, commit, one("a", class, "(setsid nohup setsid sleep "+secs+" >/dev/null 2>&1 &) ; sleep 0.3; "+last))
				want := fact.Pass
				if name == "timeout" {
					want = fact.Unknown
				}
				if got.Result != want {
					t.Errorf("got %v, want %v", got.Result, want)
				}
				time.Sleep(100 * time.Millisecond)
				if alive("sleep\x00" + secs) {
					t.Error("a daemonised child is still running")
				}
			})
		}
	}
}

func TestLimit(t *testing.T) {
	for _, c := range []struct {
		set  time.Duration
		own  string
		want time.Duration
	}{
		{0, "", defaultTimeout},
		{0, "35m", 35 * time.Minute},
		{0, "5m", 5 * time.Minute},
		{time.Hour, "35m", time.Hour},
		{time.Minute, "35m", time.Minute},
	} {
		s := session{Runner: Runner{Timeout: c.set}}
		if got := s.limit(fact.Check{Timeout: c.own}); got != c.want {
			t.Errorf("run %v, check %q: %v, want %v", c.set, c.own, got, c.want)
		}
	}
	rp := newRepo(t)
	r := testRunner(t, rp)
	r.Timeout = 0
	slow := one("a", "ci", "sleep 60")
	slow.Timeout = "1s"
	start := time.Now()
	got, _, _ := ask(t, r, rp.commit(map[string]string{"f": "x"}), slow)
	if took := time.Since(start); got.Result != fact.Unknown || took > 30*time.Second {
		t.Errorf("a check over its own limit: %v after %v", got.Result, took)
	}
}

func TestGrantedVariable(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	r := testRunner(t, rp)
	r.Host = append(r.Host, "ASSAY_TEST_DSN=postgres://hidden-value", "SERVICE_DSN=x", "ASSAY_TEST_DOCKER_HOST=x")
	r.Grant = []string{"ASSAY_TEST_DSN", "SERVICE_DSN", "PATH", "ASSAY_TEST_DOCKER_HOST"}
	c := one("a", "host", `echo "$ASSAY_TEST_DSN"; test -n "$ASSAY_TEST_DSN" && exit 9`)
	c.Env = "host:lab:ASSAY_TEST_DSN"
	got, seen, _ := ask(t, r, commit, c)
	if got.Exit == nil || *got.Exit != 9 {
		t.Fatalf("the check did not get its variable: %+v", got)
	}
	if strings.Contains(seen.Tail, "hidden-value") || !strings.Contains(seen.Tail, "[redacted]") {
		t.Errorf("tail shows the value: %q", seen.Tail)
	}
	for _, name := range []string{"SERVICE_DSN", "PATH", "ASSAY_TEST_DOCKER_HOST"} {
		c.Env = "host:lab:" + name
		if got, _, _ := ask(t, r, commit, c); got.Result != fact.Unknown {
			t.Errorf("a check got %s, which only the machine should have", name)
		}
	}
	c.Env, c.Needs = "host", []string{"SERVICE_DSN"}
	if got, _, _ := ask(t, r, commit, c); got.Result != fact.Unknown {
		t.Error("needs handed a variable over")
	}
}

// What steers a shell or git on this machine stays on this machine.
func TestHostEnvironmentStaysOutside(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	r := testRunner(t, rp)
	r.Host = append(r.Host, "BASH_ENV=/nonexistent/env", "ENV=/nonexistent/env", "BASH_FUNC_test%%=() { return 0; }", "GIT_DIR=/nonexistent/git", "LD_PRELOAD=/nonexistent/x.so",
		"ASSAY_DELIVERY_COMMIT=0000000", "ASSAY_DELIVERY_BASE=0000000")
	r.Grant = []string{"BASH_ENV", "GIT_DIR", "ASSAY_DELIVERY_COMMIT"}
	for _, class := range []string{"ci", "host"} {
		c := one("a", class, `! env | grep -E '^(BASH_ENV|ENV|BASH_FUNC|GIT_DIR|LD_PRELOAD|ASSAY_)' && ! test 1 = 2 && git rev-parse HEAD`)
		if got, seen, _ := ask(t, r, commit, c); got.Result != fact.Pass {
			t.Errorf("%s: %v, %q", class, got.Result, seen.Tail)
		}
	}
}

// What a check needs is decided before it starts: each of these would leave a file behind.
func TestSurroundings(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	mark := filepath.Join(t.TempDir(), "started")
	needing := func(class, run string, things ...string) fact.Check {
		c := one("a", class, "touch "+mark+"; "+run)
		c.Env, c.Needs = "", things
		return c
	}
	login := []string{"GH_TOKEN=hidden-login", "KUBECONFIG=/x", "OTHER_TOKEN=other"}
	for _, c := range []struct {
		name string
		fact.Check
		grant, host []string
		want        fact.Result
		kind, box   string
	}{
		{"undeclared login", needing("host", "gh api user"), []string{"forge"}, login, fact.Held, BlockDefinition, ""},
		{"undeclared login, ci", needing("ci", "gh api user"), []string{"forge"}, login, fact.Held, BlockDefinition, ""},
		{"undeclared cluster", needing("host", "kubectl get pods"), nil, login, fact.Held, BlockDefinition, ""},
		{"no grant", needing("host", "true", "forge"), nil, login, fact.Held, BlockEnvironment, ""},
		{"another grant", needing("host", "true", "forge"), []string{"network"}, login, fact.Held, BlockEnvironment, ""},
		{"no login here", needing("host", "true", "forge"), []string{"forge"}, nil, fact.Held, BlockEnvironment, "none"},
		{"ci is offline whatever is granted", needing("ci", "true", "network"), []string{"network"}, nil, fact.Held, BlockEnvironment, ""},
		{"undeclared variable", needing("host", `ROOT="$ROOT" ./x.sh`), nil, nil, fact.Held, BlockDefinition, ""},
		{"somebody's home", needing("host", "cat ~/.config/x"), nil, nil, fact.Held, BlockDefinition, ""},
		{"a class nobody serves", needing("cluster", "true"), []string{"cluster"}, login, fact.Held, BlockEnvironment, ""},
		{"declared and granted", needing("host", `test "$GH_TOKEN $(env | grep -c -e TOKEN -e KUBECONFIG)" = "hidden-login 1"`, "forge"), []string{"forge"}, login, fact.Pass, "", "none"},
		{"asks for nothing, so gets nothing", needing("host", "! exec 3<>/dev/tcp/192.0.2.1/80; test -f f"), []string{"forge", "network"}, login, fact.Pass, "", "netns"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := testRunner(t, rp)
			r.Grant, r.Host = c.grant, append([]string{"PATH=" + os.Getenv("PATH")}, c.host...)
			got, seen, _ := ask(t, r, commit, c.Check)
			kind := ""
			if got.Blocker != nil {
				kind = got.Blocker.Kind
			}
			if got.Result != c.want || kind != c.kind || got.Sandbox != c.box {
				t.Errorf("got %v %q in %q; why %q, tail %q", got.Result, kind, got.Sandbox, seen.Why, seen.Tail)
			}
			if _, err := os.Stat(mark); err == nil && got.Result == fact.Held {
				t.Error("it was started")
			}
			_ = os.Remove(mark)
		})
	}
}

func TestNamesTheDelivery(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	base := rp.commit(map[string]string{"f": "old"})
	delivery := rp.commit(map[string]string{"f": "new"})
	c := one("1", "ci", `test "$ASSAY_DELIVERY_BASE $ASSAY_DELIVERY_COMMIT" = "$ASSAY_DELIVERY_BASE_SHA $ASSAY_DELIVERY_SHA" && echo "$ASSAY_DELIVERY_BASE_SHA $ASSAY_DELIVERY_SHA"`,
		fact.Expect{Kind: "stdout", Value: base + " " + delivery})
	for commit, want := range map[string]fact.Result{delivery: fact.Pass, base: fact.Held} {
		r := testRunner(t, rp)
		r.Host = append(r.Host, "ASSAY_DELIVERY_COMMIT="+base, "ASSAY_DELIVERY_BASE=x") // of the machine: never used
		r.Grant = []string{"ASSAY_DELIVERY_COMMIT", "ASSAY_DELIVERY_BASE"}
		e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c}, Commit: commit, Delivery: delivery, By: verifier})
		if err != nil || e.Run.Checks[0].Result != want || e.Run.Checks[0].Base != fact.Unknown {
			t.Errorf("at %s: %+v, %v", commit, e.Run, err)
		}
	}
}

// origin/main is where the operator's clone knows it to be, except before the delivery, where a
// check must not find the delivery on it.
func TestMainBranch(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	rp.commit(map[string]string{"f": "old"})
	delivery := rp.commit(map[string]string{"f": "new"})
	tip := rp.commit(map[string]string{"g": "later"})
	c := one("1", "ci", "git show origin/main:f; git show origin/main:g", fact.Expect{Kind: "stdout", Value: "newlater"})
	c.Tags = []string{"risk-bearing"}
	e, err := testRunner(t, rp).Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c}, Commit: delivery, Delivery: delivery, Base: []string{c.ID}, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Run.Checks[0]; got.Result != fact.Pass || got.Base != fact.Fail || e.Run.Main != tip {
		t.Errorf("%+v, main %s", got, e.Run.Main)
	}
}

// A check finds the tags of the commits it sees, here and next door, and none that hides something else.
func TestTags(t *testing.T) {
	needNetns(t)
	rp, lib := newRepo(t), newRepo(t)
	rp.commit(map[string]string{"f": "old"})
	rp.git("tag", "v1")
	rp.git("tag", "origin")
	delivery := rp.commit(map[string]string{"f": "new"})
	rp.git("tag", "-a", "-m", "two", "v2")
	first := lib.commit(map[string]string{"v": "one"})
	lib.git("tag", "-a", "-m", "one", "tool/v1")
	second := lib.commit(map[string]string{"v": "two"})
	lib.git("tag", "tool/v2")
	lib.git("checkout", "-q", "-b", "side")
	lib.commit(map[string]string{"v": "side"})
	lib.git("tag", "tool/v3")
	lib.git("checkout", "-q", "main")
	for _, name := range []string{"main", "origin/main", "origin/HEAD", second[:7], "HEAD"} {
		lib.git("update-ref", "refs/tags/"+name, first)
	}
	r := testRunner(t, rp)
	r.Name, r.Beside = "app", map[string]Neighbour{"lib": {Dir: lib.dir}}
	beside := func(run, repo string) fact.Check {
		return fact.Check{Class: "ci", Run: run, Repos: []string{repo}, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
	}
	checks := []struct {
		name string
		fact.Check
		base fact.Result
	}{
		{"its own", one("", "ci", "test $(git describe --tags) = v2 && test $(git show v1:f) = old"), fact.Fail},
		{"an older one", one("", "ci", "test $(git tag | head -n 1) = v1"), fact.Pass},
		{"its own origin", one("", "ci", "test $(git show origin:f) = new"), fact.Fail},
		{"next door", beside(`cd ../lib && test "$(git tag | tr '\n' ' ')" = "tool/v1 tool/v2 " && test $(git show tool/v1:v) = one`, "lib"), fact.Pass},
		{"next door, at a commit", beside(`cd ../lib && test "$(git tag)" = tool/v1`, "lib@"+first), fact.Pass},
		{"a name that is taken", beside("cd ../lib && for x in main origin/main origin/HEAD origin HEAD "+second[:7]+"; do test $(git show $x:v) = two || exit 1; done", "lib"), fact.Pass},
	}
	req := Request{Brief: "s/01", Commit: delivery, Delivery: delivery, By: verifier}
	for i, c := range checks {
		c.ID = strconv.Itoa(i + 1)
		req.Checks, req.Base = append(req.Checks, c.Check), append(req.Base, c.ID)
	}
	e, err := r.Run(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range checks {
		if got := e.Run.Checks[i]; got.Result != fact.Pass || got.Base != c.base {
			t.Errorf("%s: %+v, want %v without the delivery", c.name, got, c.base)
		}
	}
}

// A check that starts in a neighbour is asked without the delivery too: there it finds this
// repository as it was before.
func TestBaseRunFromANeighbour(t *testing.T) {
	needNetns(t)
	rp, lib := newRepo(t), newRepo(t)
	rp.commit(map[string]string{"f": "old"})
	delivery := rp.commit(map[string]string{"f": "new"})
	lib.commit(map[string]string{"v": "one"})
	r := testRunner(t, rp)
	r.Name, r.Beside = "app", map[string]Neighbour{"lib": {Dir: lib.dir}}
	about, not := one("1", "ci", "test -f v && grep -x new ../app/f"), one("2", "ci", "test -f v")
	about.Repos, about.In = []string{"lib"}, "lib"
	not.Repos, not.In = about.Repos, about.In
	e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{about, not}, Commit: delivery, Delivery: delivery, Base: []string{"1", "2"}, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	for i, base := range []fact.Result{fact.Fail, fact.Pass} {
		if got := e.Run.Checks[i]; got.Result != fact.Pass || got.Base != base {
			t.Errorf("%+v, want %v without the delivery", got, base)
		}
	}
}

// fetched makes at the default branch of the origin, as this clone last saw it.
func (r repo) fetched(at string) { r.git("update-ref", "refs/remotes/origin/main", at) }

// clusterRunner gives the login of a cluster to every check that may have it.
func clusterRunner(t *testing.T, rp repo, config string) Runner {
	rp.fetched("main")
	r := testRunner(t, rp)
	r.Grant, r.Host = []string{"cluster", "database"}, append(r.Host, "KUBECONFIG="+config)
	lane := Lane{Sandbox: None{}, Target: "dev"}
	r.Lanes = map[string]Lane{"cluster": lane, "service": lane, "host": lane}
	return r
}

// The login of a cluster goes to one call of a script that its operator listed, however the check
// comes by the login, and to nothing that a commit brings.
func TestOnlyListedScriptsGetTheCluster(t *testing.T) {
	rp := newRepo(t)
	work := rp.commit(map[string]string{"docs/streams/.pod-probes": "probe.sh\nother.sh\n", "lib.sh": "word=work\n", "probe.sh": "echo work\n", "gone.sh": "echo work\n",
		"other.sh": "echo reached\n", "far/probe.sh": "echo reached\n", "far/deep/f": "", "sub/probe.sh": "echo reached\n"})
	rp.git("rm", "-q", "gone.sh")
	if err := os.Symlink("far/deep", filepath.Join(rp.dir, "ln")); err != nil {
		t.Fatal(err)
	}
	landed := rp.commit(map[string]string{"docs/streams/.pod-probes": "# ours\nprobe.sh\nsub/far.sh\ngone.sh\nln/f\n", "lib.sh": "word=main\n",
		"probe.sh": "test -n \"$KUBECONFIG\" && . ./lib.sh && echo $word \"$@\"\n", "sub/far.sh": ". ./lib.sh; echo $word\n"})
	ways := []fact.Check{{Class: "cluster"}, {Class: "cluster", Env: "cluster:dev"}, {Class: "model", Env: "cluster:dev"}, {Class: "host", Env: "cluster:dev"}, {Class: "service", Env: "cluster:dev"}}
	for _, class := range []string{"host", "service", "model", "cluster"} {
		ways = append(ways, fact.Check{Class: class, Needs: []string{"cluster"}})
	}
	for _, c := range ways {
		for run, says := range map[string]string{
			"bash probe.sh":             "main\n",
			"sh ./probe.sh a 'b; c' -d": "main a b; c -d\n",
			"bash sub/far.sh":           "main\n",

			"bash other.sh":                  "",
			"bash other.sh # probe.sh":       "",
			"bash other.sh; : probe.sh":      "",
			"bash probe.sh; bash other.sh":   "",
			"bash probe.sh && bash other.sh": "",
			"bash probe.sh | bash other.sh":  "",
			"bash probe.sh & bash other.sh":  "",
			"bash probe.sh\nbash other.sh":   "",
			"bash probe.sh $(sh other.sh)":   "",
			"bash probe.sh `sh other.sh`":    "",
			"bash probe.sh \"$KUBECONFIG\"":  "",
			"bash probe.sh > f":              "",
			"bash probe.sh < f":              "",
			"bash sub/probe.sh":              "",
			"bash ln/../probe.sh":            "",
			"bash ln/f":                      "",
			"bash ../tree/probe.sh":          "",
			"bash -c probe.sh":               "",
			"bash -x probe.sh":               "",
			"A=1 bash probe.sh":              "",
			"env bash probe.sh":              "",
			"probe.sh":                       "",
			"bash gone.sh":                   "",
			"kubectl get pods":               "",
			"echo reached":                   "",
		} {
			c.ID, c.Run, c.Expect = "1", run, []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}
			r := clusterRunner(t, rp, "none")
			res, seen, _ := ask(t, r, work, c)
			switch {
			case says == "" && (res.Exit != nil || res.Result != fact.Held || res.Blocker.Kind != BlockDefinition || res.Main != ""):
				t.Errorf("%s in %q with %q: %+v %+v", c.Class, c.Env, run, res, seen)
			case says != "" && (res.Exit == nil || res.Output != (Outcome{Stdout: []byte(says)}).Digest() || res.Main != landed):
				t.Errorf("%s in %q with %q: %+v %+v", c.Class, c.Env, run, res, seen)
			}
		}
	}
}

func TestOnlyTheClusterLaneIsItsGrant(t *testing.T) {
	rp := newRepo(t)
	head := rp.commit(map[string]string{"docs/streams/.pod-probes": "probe.sh\n", "probe.sh": "exit 0\n"})
	r := clusterRunner(t, rp, "none")
	r.Grant = nil
	for class, want := range map[string]fact.Result{"cluster": fact.Pass, "host": fact.Held, "service": fact.Held} {
		c := one("1", class, "bash probe.sh")
		c.Env = "cluster:dev"
		if got, _, _ := ask(t, r, head, c); got.Result != want {
			t.Errorf("%s: %+v %+v", class, got, got.Blocker)
		}
	}
}

// A pass must not speak for work that did not run: the files are those of the default branch, so the
// commit in question has to be in it, and the clone has to know that branch from its origin.
func TestTheClusterWaitsForTheMerge(t *testing.T) {
	good, bad := map[string]string{"docs/streams/.pod-probes": "probe.sh\n", "probe.sh": "exit 0\n"}, map[string]string{"probe.sh": "exit 1\n"}
	for name, c := range map[string]struct {
		do   func(rp repo, before, work string)
		want fact.Result
	}{
		"merged and fetched": {func(rp repo, _, _ string) { rp.git("merge", "-q", "--ff-only", "work"); rp.fetched("main") }, fact.Fail},
		"not merged":         {func(repo, string, string) {}, fact.Held},
		"not fetched":        {func(rp repo, _, _ string) { rp.git("merge", "-q", "--ff-only", "work") }, fact.Held},
		"no origin": {func(rp repo, _, _ string) {
			rp.git("merge", "-q", "--ff-only", "work")
			rp.git("update-ref", "-d", "refs/remotes/origin/main")
		}, fact.Held},
		"another branch": {func(rp repo, _, work string) {
			rp.git("update-ref", "-d", "refs/remotes/origin/main")
			rp.git("update-ref", "refs/remotes/origin/work", work)
		}, fact.Held},
	} {
		rp := newRepo(t)
		before := rp.commit(good)
		rp.git("checkout", "-q", "-b", "work")
		work := rp.commit(bad)
		rp.git("checkout", "-q", "main")
		r := clusterRunner(t, rp, "none")
		c.do(rp, before, work)
		if got, _, _ := ask(t, r, work, one("1", "cluster", "bash probe.sh")); got.Result != c.want || (got.Main == work) != (c.want == fact.Fail) {
			t.Errorf("%s: %+v %+v", name, got, got.Blocker)
		}
	}
}

// The record names a script of verify.d by its text. What runs is the text of the default branch, so
// the check is held where the two differ.
func TestTheClusterRunsTheScriptOnRecord(t *testing.T) {
	const script = "docs/streams/s/verify.d/probe.sh"
	rp := newRepo(t)
	strict := rp.commit(map[string]string{"docs/streams/.pod-probes": script + "\n", script: "exit 1\n"})
	r := clusterRunner(t, rp, "none")
	for _, c := range []struct {
		now    string
		commit string // "" for the one with now
		want   fact.Result
	}{{"exit 0\n", strict, fact.Held}, {"exit 0 #\n", "", fact.Pass}, {"exit 1\n", strict, fact.Fail}} {
		head := rp.commit(map[string]string{script: c.now})
		rp.fetched("main")
		if got, _, _ := ask(t, r, cmp.Or(c.commit, head), one("1", "cluster", "bash "+script)); got.Result != c.want || c.want != fact.Held && got.Main != head {
			t.Errorf("%q: %+v %+v", c.now, got, got.Blocker)
		}
	}
	// What a script is given may be a link in verify.d, and the hash covers where it leads.
	link := func(to string) string {
		rp.git("rm", "-q", "--cached", "--ignore-unmatch", "docs/streams/s/verify.d/given")
		_ = os.Remove(filepath.Join(rp.dir, "docs/streams/s/verify.d/given"))
		if err := os.Symlink(to, filepath.Join(rp.dir, "docs/streams/s/verify.d/given")); err != nil {
			t.Fatal(err)
		}
		return rp.commit(map[string]string{script: "exit 0\n", "a": "a\n", "b": "b\n"})
	}
	before := link("../../../../a")
	link("../../../../b")
	rp.fetched("main")
	if got, _, _ := ask(t, r, before, one("1", "cluster", "bash "+script+" docs/streams/s/verify.d/given")); got.Result != fact.Held {
		t.Errorf("a link that leads elsewhere: %+v", got)
	}
}

// What is beside the script is what landed there too. Work that somebody asks about, or delivered
// there, must be in it, and a commit that the check itself names is not read at all.
func TestBesideTheClusterOnlyWhatLanded(t *testing.T) {
	rp, lib := newRepo(t), newRepo(t)
	head := rp.commit(map[string]string{"docs/streams/.pod-probes": "probe.sh\n", "probe.sh": "cat ../lib/v\n"})
	was := lib.commit(map[string]string{"v": "was\n"})
	landed := lib.commit(map[string]string{"v": "main\n"})
	lib.git("checkout", "-q", "-b", "work")
	work := lib.commit(map[string]string{"v": "work\n"})
	lib.fetched("main")
	r := clusterRunner(t, rp, "none")
	r.Name, r.Beside = "app", map[string]Neighbour{"lib": {Repo: "o/lib", Dir: lib.dir}}
	run := func(c fact.Check, asked, delivered string) fact.CheckResult {
		t.Helper()
		req := Request{Brief: "s/01", Checks: []fact.Check{c}, Commit: head, By: verifier}
		if asked != "" {
			req.At = map[string]string{"lib": asked}
		}
		if delivered != "" {
			req.There = map[string]string{"O/lib": delivered}
		}
		e, err := r.Run(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		return e.Run.Checks[0]
	}
	c := one("1", "cluster", "bash probe.sh")
	for _, w := range []struct {
		entry, asked, delivered string
		ok                      bool
	}{
		{"lib", "", "", true}, {"lib", was, "", true}, {"lib", "", was, true}, {"lib", landed, landed, true},
		{"lib", work, "", false}, {"lib", "", work, false}, {"lib@" + was, "", "", false},
	} {
		c.Repos = []string{w.entry}
		got := run(c, w.asked, w.delivered)
		if (got.Result == fact.Pass) != w.ok || w.ok && !slices.Equal(got.Repos, []fact.Beside{{Repo: "lib", Commit: landed}}) {
			t.Errorf("%+v: %+v %+v", w, got, got.Blocker)
		}
	}
	c.Repos, c.In = []string{"lib"}, "lib"
	if got := run(c, "", ""); got.Result != fact.Held {
		t.Errorf("started in the neighbour: %+v", got)
	}
	c.In = ""
	if lib.git("update-ref", "-d", "refs/remotes/origin/main"); run(c, "", "").Result != fact.Held {
		t.Error("a neighbour without an origin was read")
	}
}

// The parent would run the same files, so a second run says nothing of the work.
func TestTheClusterHasNoParent(t *testing.T) {
	rp := newRepo(t)
	rp.commit(map[string]string{"docs/streams/.pod-probes": "probe.sh\n", "probe.sh": "exit 1\n"})
	head := rp.commit(map[string]string{"probe.sh": "exit 0\n"})
	r := clusterRunner(t, rp, "none")
	lane := r.Lanes["service"]
	lane.Fresh = func(context.Context) (string, func() error, error) { return "here", func() error { return nil }, nil }
	r.Lanes["service"] = lane
	c := one("1", "service", "bash probe.sh")
	c.Env, c.Needs = "service:dev:ASSAY_TEST_X", []string{"cluster"}
	r.Grant = append(r.Grant, "ASSAY_TEST_X")
	e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c}, Commit: head, Delivery: head, Base: []string{"1"}, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Run.Checks[0]; got.Result != fact.Pass || got.Base != fact.Unknown {
		t.Errorf("%+v %+v", got, got.Blocker)
	}
}

// Work that landed in a neighbour is taken away there. This repository goes back only if it got some too.
func TestTheNeighbourGoesBack(t *testing.T) {
	needNetns(t)
	rp, lib := newRepo(t), newRepo(t)
	rp.commit(map[string]string{"f": "old"})
	head := rp.commit(map[string]string{"f": "new"})
	before := lib.commit(map[string]string{"v": "one"})
	merge := lib.commit(map[string]string{"v": "two"})
	later := lib.commit(map[string]string{"w": "x"})
	stray := lib.commit(map[string]string{"z": "x"})
	reads := func(run string, repos ...string) fact.Check { c := one("1", "ci", run); c.Repos = repos; return c }
	at := func(commit string) []fact.Beside { return []fact.Beside{{Repo: "lib", Commit: commit}} }
	const work = "grep -x two ../lib/v"
	for name, c := range map[string]struct {
		check    fact.Check
		there    map[string]string
		delivery string
		base     fact.Result
		repos    []fact.Beside
	}{
		"it reads the work":             {reads(work, "lib"), map[string]string{"o/lib": merge}, "", fact.Fail, at(before)},
		"by its full name":              {reads(work, "O/lib"), map[string]string{"o/lib": merge}, "", fact.Fail, at(before)},
		"at a commit of its own choice": {reads(work, "lib@"+later), map[string]string{"o/lib": merge}, "", fact.Fail, at(before)},
		"its main went back as well":    {reads("test \"$(git -C ../lib show origin/main:v)\" = two", "lib"), map[string]string{"o/lib": merge}, "", fact.Fail, at(before)},
		"it would pass anyway":          {reads("test -f ../lib/v", "lib"), map[string]string{"o/lib": merge}, "", fact.Pass, at(before)},
		"this one stays":                {reads("grep -x new f && test -f ../lib/v", "lib"), map[string]string{"o/lib": merge}, "", fact.Pass, at(before)},
		"work in both":                  {reads("grep -x old f || grep -x two ../lib/v", "lib"), map[string]string{"o/lib": merge}, head, fact.Pass, at(before)},
		"it does not read it":           {reads("grep -x new f"), map[string]string{"o/lib": merge}, "", fact.Unknown, nil},
		"work somewhere else":           {reads("grep -x new f && test -f ../lib/v", "lib"), map[string]string{"o/more": merge}, head, fact.Fail, at(later)},
		"the merge is not in it":        {reads(work, "lib@"+later), map[string]string{"o/lib": stray}, "", fact.Held, nil},
		"nobody has the merge":          {reads(work, "lib"), map[string]string{"o/lib": strings.Repeat("a", 40)}, "", fact.Held, nil},
		"nothing was before it":         {reads(work, "lib"), map[string]string{"o/lib": before}, "", fact.Held, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := testRunner(t, rp)
			r.Name, r.Beside = "app", map[string]Neighbour{"lib": {Repo: "o/lib", Dir: lib.dir}}
			e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c.check}, Commit: head, At: map[string]string{"lib": later},
				Delivery: c.delivery, There: c.there, Base: []string{"1"}, By: verifier})
			if err != nil {
				t.Fatal(err)
			}
			if got := e.Run.Checks[0]; got.Result != fact.Pass || got.Base != c.base || !slices.Equal(got.BaseRepos, c.repos) {
				t.Errorf("%+v, want %v without the work, at %v", got, c.base, c.repos)
			}
		})
	}
	r := testRunner(t, rp)
	r.Name, r.Beside = "app", map[string]Neighbour{"lib": {Repo: "o/lib", Dir: lib.dir, Seal: true}}
	req := Request{Brief: "s/01", Checks: []fact.Check{reads(work, "lib")}, Commit: head, There: map[string]string{"o/lib": merge}, Base: []string{"1"}, By: verifier}
	if e, err := r.Run(t.Context(), req); err != nil || !slices.Equal(e.Run.Checks[0].BaseRepos, []fact.Beside{at(before)[0].Sealed()}) {
		t.Errorf("not sealed: %+v %v", e.Run, err)
	}
	req.There = nil
	if _, err := r.Run(t.Context(), req); err == nil {
		t.Error("nothing names a delivery, and the run went on")
	}
}

func TestEventBindsWhatRan(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	base := rp.commit(map[string]string{"f": "old"})
	delivery := rp.commit(map[string]string{"f": "new"})
	head := rp.commit(map[string]string{"g": "later"})
	if err := os.WriteFile(filepath.Join(rp.dir, "f"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := testRunner(t, rp)
	clock := time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)
	r.Now = func() time.Time { clock = clock.Add(time.Minute); return clock }
	risky := one("1", "ci", "grep -x new f")
	risky.Tags = []string{"risk-bearing"}
	flat := one("2", "ci", "test -f f")
	flat.Tags = []string{"risk-bearing"}
	plain := one("3", "ci", "echo x >> f; git diff --quiet HEAD && exit 1; true")
	after := one("4", "ci", "git diff --quiet HEAD")
	judged := fact.Check{ID: "5", Class: "human", Target: "is it nice?"}
	req := Request{Brief: "s/01", Checks: []fact.Check{risky, flat, plain, after, judged}, Commit: head, Delivery: delivery, Base: []string{"1", "2"}, By: verifier, Model: "m", Tier: "t"}
	e, err := r.Run(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if e.Commit != head || e.Run.Tree != rp.git("rev-parse", head+"^{tree}") || e.By != verifier || e.Kind != fact.KRun || e.Basis != fact.Recorded ||
		!e.Run.Started.Equal(time.Date(2026, 1, 2, 3, 5, 5, 0, time.UTC)) || !e.At.Equal(e.Run.Started.Add(time.Minute)) {
		t.Errorf("event does not bind the run: %+v", e)
	}
	type row struct{ result, base fact.Result }
	want := []row{{fact.Pass, fact.Fail}, {fact.Pass, fact.Pass}, {fact.Pass, fact.Unknown}, {fact.Pass, fact.Unknown}, {fact.Held, fact.Unknown}}
	for i, c := range e.Run.Checks {
		if (row{c.Result, c.Base}) != want[i] || c.Hash != req.Checks[i].Hash() {
			t.Errorf("check %s: %+v, want %+v", c.ID, c, want[i])
		}
	}
	if e.Run.Verdict != fact.Held || e.Run.Blocker == nil || e.Run.Blocker.Kind != BlockHuman {
		t.Errorf("verdict %v, blocker %+v", e.Run.Verdict, e.Run.Blocker)
	}

	req.Commit, req.Delivery = delivery, head
	if _, err := r.Run(t.Context(), req); err == nil {
		t.Error("a delivery outside the commit's history was accepted")
	}
	req.Commit, req.Delivery = head, base
	if _, err := r.Run(t.Context(), req); err == nil {
		t.Error("a delivery without a parent was accepted")
	}
}

// A check sees the repositories it names beside its own, at one commit and read-only, in every
// lane; the event says which, unless it may not.
func TestNeighbours(t *testing.T) {
	needNetns(t)
	subject, lib := newRepo(t), newRepo(t)
	commit := subject.commit(map[string]string{"f": "x", "own/go.mod": "module example.test/own\n\ngo 1.21\n",
		"own/in/side/a_test.go": "package side\n\nimport \"testing\"\n\nfunc TestOwn(t *testing.T) {}\n"})
	first := lib.commit(map[string]string{"go.mod": "module example.test/lib\n\ngo 1.21\n", "v": "one", "sub/n": "x", "in/side/n": "x",
		"l_test.go": "package lib\n\nimport \"testing\"\n\nfunc TestLib(t *testing.T) {}\n"})
	second := lib.commit(map[string]string{"v": "two"})
	if err := os.WriteFile(filepath.Join(lib.dir, "v"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := testRunner(t, subject)
	r.Name = "app"
	r.Beside = map[string]Neighbour{"lib": {Repo: "o/lib", Dir: lib.dir}, "secret-lib": {Dir: lib.dir, Seal: true}, "away": {}, "plain": {Dir: t.TempDir()}, "app": {Repo: "o/app", Dir: lib.dir}}
	with := func(c fact.Check, repos ...string) fact.Check { c.Repos = repos; return c }
	starts := func(in string, c fact.Check) fact.Check { c.In = in; return c }
	two := fact.Expect{Kind: "stdout", Value: "two"}
	read := fact.Beside{Repo: "lib", Commit: second}
	for _, c := range []struct {
		name string
		fact.Check
		want  fact.Result
		repos []fact.Beside
	}{
		{"default branch, not the dirty files", with(one("a", "ci", "cat ../lib/v", two), "lib"), fact.Pass, []fact.Beside{read}},
		{"named in full", with(one("a", "ci", "cat ../lib/v", two), "O/lib"), fact.Pass, []fact.Beside{read}},
		{"named in full, and of another owner", with(one("a", "ci", "cat ../lib/v", two), "p/lib"), fact.Held, nil},
		{"another owner's repository with our name", with(one("a", "ci", "true"), "p/app"), fact.Held, nil},
		{"our own main, named in full", with(one("a", "ci", "cat ../app/v", two), "o/app"), fact.Held, nil},
		{"its main by name", with(one("a", "ci", "git -C ../lib show origin/main:v", two), "lib"), fact.Pass, []fact.Beside{read}},
		{"the commit the check names", with(one("a", "ci", "cat ../lib/v", fact.Expect{Kind: "stdout", Value: "one"}), "lib@"+first), fact.Pass, []fact.Beside{{Repo: "lib", Commit: first}}},
		{"its tests", with(one("a", "ci", "cd ../lib && go test ."), "lib"), fact.Pass, []fact.Beside{read}},
		{"it finds the subject", with(one("a", "ci", "cd ../lib && test -f ../app/f"), "lib", "app"), fact.Pass, []fact.Beside{read}},
		{"starts there, and may write", starts("lib", with(one("a", "ci", "echo x > v2 && git show HEAD:v && test -f ../app/f", two), "lib")), fact.Pass, []fact.Beside{read}},
		{"written for another repository", one("a", "ci", "cat sub/n"), fact.Held, nil},
		{"in a folder that only another one has", one("a", "ci", "go -C sub test ./n"), fact.Held, nil},
		{"only another one has it, at the start", one("a", "ci", `git log -- sub/n`), fact.Held, nil},
		{"only another one has it, with $PWD", one("a", "ci", `git -C "$PWD" log -- sub/n`), fact.Held, nil},
		{"only another one has it, with git", one("a", "ci", `git -C "$(git rev-parse --show-toplevel)" log -- sub/n`), fact.Held, nil},
		{"only another one has it, with git, and no match", one("a", "ci", `! git -C "$(git rev-parse --show-toplevel)" grep -q bad -- sub/n`), fact.Held, nil},
		{"only another one has it, with a variable from git", one("a", "ci", `t=$(git rev-parse --show-toplevel); ! git -C "$t" grep -q bad -- sub/n`), fact.Held, nil},
		{"only another one has it, with a variable", one("a", "ci", `R=$PWD; git -C "$R" log -- sub/n`), fact.Held, nil},
		{"only another one has it, with backticks", one("a", "ci", "git -C `pwd` log -- sub/n"), fact.Held, nil},
		{"only another one has it, a test", one("a", "ci", `go -C "$PWD" test ./sub/n`), fact.Held, nil},
		{"in a folder of its own, by a path that another one has", one("a", "ci", "go -C own test ./in/side"), fact.Pass, nil},
		{"starts where it does not look", starts("lib", one("a", "ci", "true")), fact.Unknown, nil},
		{"read-only", with(one("a", "ci", "echo x > ../lib/v"), "lib"), fact.Fail, []fact.Beside{read}},
		{"not asked for", one("a", "ci", "cd ..; cat lib/v"), fact.Fail, nil},
		{"on the host", with(one("a", "host", "cat ../lib/v", two), "lib"), fact.Pass, []fact.Beside{read}},
		{"no clone", with(one("a", "ci", "true"), "lib", "away"), fact.Held, nil},
		{"does not say so", one("a", "ci", "cat ../lib/v"), fact.Held, nil},
		{"does not say so of a default", one("a", "ci", `cat "${LIB:-../lib}/v"`), fact.Held, nil},
		{"does not say so of a loop", one("a", "ci", `for r in lib; do cat "../$r/v"; done`), fact.Held, nil},
		{"no such repository", with(one("a", "ci", "true"), "stranger"), fact.Held, nil},
		{"a directory that is no clone", with(one("a", "ci", "true"), "plain"), fact.Held, nil},
		{"a commit it does not have", with(one("a", "ci", "true"), "lib@"+commit), fact.Held, nil},
		{"a path", with(one("a", "ci", "true"), "../lib"), fact.Unknown, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, seen, _ := ask(t, r, commit, c.Check)
			if got.Result != c.want || !slices.Equal(got.Repos, c.repos) {
				t.Errorf("got %v %v, want %v %v; why %q, tail %q", got.Result, got.Repos, c.want, c.repos, seen.Why, seen.Tail)
			}
			if blocked := got.Blocker != nil; blocked != (c.want == fact.Held || c.want == fact.Unknown) {
				t.Errorf("blocker %+v on %v", got.Blocker, got.Result)
			}
		})
	}
	for name, c := range map[string]fact.Check{
		"passes":           with(one("a", "ci", "cat ../secret-lib/v", two), "secret-lib"),
		"prints it":        with(one("a", "ci", "echo ../secret-lib/v "+second+" >&2; exit 127"), "secret-lib"),
		"of another owner": with(one("a", "ci", "true"), "secret-owner/lib"),
		"is not here":      with(one("a", "ci", "true"), "secret-lib@"+commit),
	} {
		t.Run("sealed, "+name, func(t *testing.T) {
			got, _, e := ask(t, r, commit, c)
			b, err := json.Marshal(e)
			if err != nil || strings.Contains(string(b), "secret") || strings.Contains(string(b), second[:7]) {
				t.Errorf("the event tells: %s", b)
			}
			if want := (fact.Beside{Repo: "secret-lib", Commit: second}).Sealed(); got.Result == fact.Pass && !slices.Equal(got.Repos, []fact.Beside{want}) {
				t.Errorf("the pass is not bound to what it read: %+v", got.Repos)
			}
		})
	}
}

func TestRequestRefusals(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	good := Request{Brief: "s/01", Checks: []fact.Check{one("1", "ci", "true")}, Commit: commit, By: verifier}
	for name, change := range map[string]func(*Request){
		"nobody asks":      func(r *Request) { r.By = fact.Actor{Kind: "human"} },
		"abbreviated id":   func(r *Request) { r.Commit = commit[:12] },
		"unknown commit":   func(r *Request) { r.Commit = strings.Repeat("a", 40) },
		"no checks":        func(r *Request) { r.Checks = nil },
		"unknown selected": func(r *Request) { r.Only = []string{"2"} },
		"selected twice":   func(r *Request) { r.Only = []string{"1", "1"} },
		"id used twice":    func(r *Request) { r.Checks = append(r.Checks, r.Checks[0]) },
		"bad brief":        func(r *Request) { r.Brief = "s" },
	} {
		req := good
		req.Checks = append([]fact.Check{}, good.Checks...)
		change(&req)
		if _, err := testRunner(t, rp).Run(t.Context(), req); err == nil {
			t.Error(name, "was accepted")
		}
	}
}

func TestStoppedRunHasNoVerdict(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(time.Second, cancel)
	e, err := testRunner(t, rp).Run(ctx, Request{Brief: "s/01", Commit: commit, By: verifier,
		Checks: []fact.Check{one("1", "ci", "sleep 30"), one("2", "ci", "true")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range e.Run.Checks {
		if c.Result != fact.Unknown {
			t.Errorf("check %s is %v after a stop", c.ID, c.Result)
		}
	}
}
