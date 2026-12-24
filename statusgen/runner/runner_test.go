package runner

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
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
	if runtime.GOOS != "linux" {
		t.Skip("network namespaces are Linux only")
	}
	if err := (Netns{}).Ready(t.Context()); err != nil {
		t.Skip("this machine allows no user namespaces: ", err)
	}
}

func testRunner(t *testing.T, r repo) Runner {
	seed, _ := os.UserCacheDir()
	if seed = filepath.Join(seed, "go-build"); !isDir(seed) {
		seed = ""
	}
	return Runner{Repo: r.dir, Tool: "test", Host: os.Environ(), Scratch: t.TempDir(), Timeout: time.Minute, CacheSeed: seed,
		Lanes: map[string]Lane{"ci": {Sandbox: Netns{}}, "host": {Sandbox: None{}, Target: "lab"}}}
}

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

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
		{"wants a variable that is not granted", fact.Check{ID: "a", Class: "host", Run: "true", Env: "host:lab:GH_TOKEN", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}, fact.Held, BlockEnvironment},
		{"writes without end", one("a", "ci", "yes PASS", ok), fact.Unknown, BlockEnvironment},
		{"writes without end on the host", one("a", "host", "yes PASS", ok), fact.Unknown, BlockEnvironment},
		{"kills its keeper", one("a", "ci", "kill -9 1; kill -TERM 1; sleep 1; exit 1"), fact.Fail, ""},
		{"unknown class", one("a", "ci2", "true"), fact.Unknown, BlockDefinition},
		{"for another machine", in(one("a", "host", "true"), "host:elsewhere"), fact.Held, BlockEnvironment},
		{"for no place there is", in(one("a", "host", "true"), "moon"), fact.Unknown, BlockDefinition},
		{"written for PowerShell", tagged(one("a", "ci", "exit 1"), "shell:pwsh"), fact.Held, BlockEnvironment},
		{"written for cmd, no matcher", tagged(fact.Check{ID: "a", Class: "host", Run: "dir"}, "shell:cmd"), fact.Held, BlockEnvironment},
		{"class without a lane", one("a", "cluster", "true"), fact.Held, BlockEnvironment},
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
				start := time.Now()
				got, _, _ := ask(t, r, commit, one("a", class, "(setsid nohup setsid sleep "+secs+" >/dev/null 2>&1 &) ; sleep 0.3; "+last))
				want := fact.Pass
				if name == "timeout" {
					want = fact.Unknown
				}
				if got.Result != want {
					t.Errorf("got %v, want %v", got.Result, want)
				}
				if took := time.Since(start); took > 10*time.Second {
					t.Errorf("took %v", took)
				}
				time.Sleep(100 * time.Millisecond)
				if alive("sleep\x00" + secs) {
					t.Error("a daemonised child is still running")
				}
			})
		}
	}
}

func TestGrantedVariable(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	r := testRunner(t, rp)
	r.Host = append(r.Host, "SERVICE_DSN=postgres://hidden-value")
	r.Grant = []string{"SERVICE_DSN"}
	c := one("a", "host", `echo "$SERVICE_DSN"; test -n "$SERVICE_DSN" && exit 9`)
	c.Env = "host:lab:SERVICE_DSN=map"
	got, seen, _ := ask(t, r, commit, c)
	if got.Exit == nil || *got.Exit != 9 {
		t.Fatalf("the check did not get its variable: %+v", got)
	}
	if strings.Contains(seen.Tail, "hidden-value") || !strings.Contains(seen.Tail, "[redacted]") {
		t.Errorf("tail shows the value: %q", seen.Tail)
	}
	c.Env, c.Needs = "host", []string{"SERVICE_DSN"}
	if got, _, _ := ask(t, r, commit, c); got.Exit == nil || *got.Exit != 9 {
		t.Errorf("asked for in needs: %+v", got)
	}
	c.Class, c.Env = "ci", ""
	if got, _, _ := ask(t, r, commit, c); got.Result != fact.Unknown {
		t.Error("a ci check got a variable of this machine")
	}
	c.Class, c.Needs = "host", nil
	c.Env = "host:lab:PATH"
	if got, _, _ := ask(t, r, commit, c); got.Result != fact.Unknown {
		t.Error("a check may not redefine what the runner sets")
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
		e, err := testRunner(t, rp).Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{c}, Commit: commit, Delivery: delivery, By: verifier})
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
	r.Now = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC) }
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
	if e.Commit != head || e.Run.Tree != rp.git("rev-parse", head+"^{tree}") || e.By != verifier || e.Kind != fact.KRun || e.Basis != fact.Recorded {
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
	commit := subject.commit(map[string]string{"f": "x"})
	first := lib.commit(map[string]string{"go.mod": "module example.test/lib\n\ngo 1.21\n", "v": "one", "sub/n": "x",
		"l_test.go": "package lib\n\nimport \"testing\"\n\nfunc TestLib(t *testing.T) {}\n"})
	second := lib.commit(map[string]string{"v": "two"})
	if err := os.WriteFile(filepath.Join(lib.dir, "v"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := testRunner(t, subject)
	r.Name = "app"
	r.Beside = map[string]Neighbour{"lib": {Dir: lib.dir}, "secret-lib": {Dir: lib.dir, Seal: true}, "away": {}, "plain": {Dir: t.TempDir()}}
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
		{"its main by name", with(one("a", "ci", "git -C ../lib show origin/main:v", two), "lib"), fact.Pass, []fact.Beside{read}},
		{"the commit the check names", with(one("a", "ci", "cat ../lib/v", fact.Expect{Kind: "stdout", Value: "one"}), "lib@"+first), fact.Pass, []fact.Beside{{Repo: "lib", Commit: first}}},
		{"its tests", with(one("a", "ci", "cd ../lib && go test ."), "lib"), fact.Pass, []fact.Beside{read}},
		{"it finds the subject", with(one("a", "ci", "cd ../lib && test -f ../app/f"), "lib", "app"), fact.Pass, []fact.Beside{read}},
		{"starts there, and may write", starts("lib", with(one("a", "ci", "echo x > v2 && git show HEAD:v && test -f ../app/f", two), "lib")), fact.Pass, []fact.Beside{read}},
		{"written for another repository", one("a", "ci", "cat sub/n"), fact.Held, nil},
		{"starts where it does not look", starts("lib", one("a", "ci", "true")), fact.Unknown, nil},
		{"read-only", with(one("a", "ci", "echo x > ../lib/v"), "lib"), fact.Fail, []fact.Beside{read}},
		{"not asked for", one("a", "ci", "cd ..; cat lib/v"), fact.Fail, nil},
		{"on the host", with(one("a", "host", "cat ../lib/v", two), "lib"), fact.Pass, []fact.Beside{read}},
		{"no clone", with(one("a", "ci", "true"), "lib", "away"), fact.Held, nil},
		{"does not say so", one("a", "ci", "cat ../lib/v"), fact.Held, nil},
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
		"passes":      with(one("a", "ci", "cat ../secret-lib/v", two), "secret-lib"),
		"prints it":   with(one("a", "ci", "echo ../secret-lib/v "+second+" >&2; exit 127"), "secret-lib"),
		"is not here": with(one("a", "ci", "true"), "secret-lib@"+commit),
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
