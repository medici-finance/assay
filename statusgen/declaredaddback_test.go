package main

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	pgVar   = "ASSAY_TEST_POSTGRES_DSN"
	testVar = "ASSAY_TEST_OTHER"
	pgTag   = "service:pg:" + pgVar
)

// Keep the complete environment at the actual exec boundary. Only the test's
// own commands run, on an empty commit, with a synthetic caller environment.
type sampleBox struct {
	runner.None
	calls []runner.Spec
}

func (b *sampleBox) Exec(ctx context.Context, s runner.Spec) runner.Outcome {
	b.calls = append(b.calls, s)
	return b.None.Exec(ctx, s)
}

type serviceTrial struct {
	r      runner.Runner
	box    *sampleBox
	commit string
	seen   runner.Observation
}

func serviceSetup(t *testing.T, vars ...string) *serviceTrial {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("-c", "user.name=sample", "-c", "user.email=test@example.invalid", "commit", "-q", "--allow-empty", "-m", "sample")
	x := &serviceTrial{box: &sampleBox{}, commit: git("rev-parse", "HEAD")}
	x.r = runner.Runner{Repo: dir, Tool: "test", Scratch: t.TempDir(),
		Host:  append([]string{"PATH=/usr/bin:/bin"}, vars...),
		Grant: []string{pgVar, testVar},
		Lanes: map[string]runner.Lane{"host": {Sandbox: x.box}, "service": {Sandbox: x.box, Target: "pg"}},
		Watch: func(o runner.Observation) { x.seen = o },
	}
	return x
}

func serviceRow(tag, command string) fact.Check {
	class := "host"
	if tag != "" {
		class = "service"
	}
	return fact.Check{ID: "1", Class: class, Env: tag, Run: command, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
}

func (x *serviceTrial) run(t *testing.T, c fact.Check, want fact.Result) fact.CheckResult {
	t.Helper()
	x.box.calls = nil
	x.seen = runner.Observation{}
	e, err := x.r.Run(t.Context(), runner.Request{Brief: "s/01", Checks: []fact.Check{c}, Commit: x.commit, By: fact.Actor{Login: "sample", UID: 1}})
	if err != nil {
		t.Fatal(err)
	}
	got := e.Run.Checks[0]
	ran := want == fact.Pass || want == fact.Fail
	if got.Result != want || ran != (len(x.box.calls) == 1) || !ran && (len(x.box.calls) > 0 || got.Exit != nil || got.Output != "" || len(got.Inputs) > 0) {
		t.Fatalf("%q: want %v; calls=%d, result=%+v, observation=%+v", c.Env, want, len(x.box.calls), got, x.seen)
	}
	return got
}

func (x *serviceTrial) requirePrefix(t *testing.T, prefix string, want ...string) {
	t.Helper()
	var rows []string
	for _, v := range x.box.calls[0].Env {
		if strings.HasPrefix(v, prefix) {
			rows = append(rows, v)
		}
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("with %q got %q, want %q", prefix, rows, want)
	}
}

// regression: #10162
func TestDeclaredNameAddBack(t *testing.T) {
	x := serviceSetup(t, pgVar+"=fixture-address", testVar+"=other-address", "ASSAY_EXTRA=unused")
	x.run(t, serviceRow(pgTag, `test "$ASSAY_TEST_POSTGRES_DSN" = fixture-address`), fact.Pass)
	x.requirePrefix(t, "ASSAY_", pgVar+"=fixture-address")
	x.run(t, serviceRow("", "true"), fact.Pass)
	x.requirePrefix(t, "ASSAY_")
	x.run(t, serviceRow("service:pg:"+testVar, "true"), fact.Pass)
	x.requirePrefix(t, "ASSAY_", testVar+"=other-address")
	x.r.Grant = nil
	x.run(t, serviceRow(pgTag, "true"), fact.Held)
}

func lintService(t *testing.T, c fact.Check, name, text string, problem bool) {
	t.Helper()
	b := &tree.Brief{ID: "s/01", Meta: map[string]any{"schema": "brief-v2"}, Checks: []fact.Check{c}}
	tr := &tree.Tree{Base: &tree.Tree{}, Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}}
	for _, rule := range rules.Table {
		if rule.ID == name {
			fs := tree.Run(tr, []tree.Rule{rule})
			if slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Sev == tree.Problem && strings.Contains(f.Msg, text) }) != problem {
				t.Fatalf("%s got %+v, want problem=%v", c.Env, fs, problem)
			}
			return
		}
	}
	t.Fatalf("missing lint rule %s", name)
}

// regression: #10162
func TestDeclaredDockerNameScrubbed(t *testing.T) {
	const name = "ASSAY_TEST_DOCKER_HOST"
	x := serviceSetup(t, name+"=test-host")
	x.r.Grant = append(x.r.Grant, name)
	c := serviceRow("service:pg:"+name, "true")
	lintService(t, c, "check-schema", name, true)
	x.run(t, c, fact.Unknown)
	x.run(t, serviceRow("service:pg", "true"), fact.Pass)
	x.requirePrefix(t, "ASSAY_")
}

// regression: #10162
func TestDisposablePostgresDeclarationLint(t *testing.T) {
	const tag = "service:disposable-postgres"
	x := serviceSetup(t, pgVar+"=fixture-address")
	x.r.Lanes["service"] = runner.Lane{Target: "disposable-postgres", Sandbox: x.box}
	for _, suffix := range []string{"", ":" + testVar, ":" + pgVar} {
		lintService(t, serviceRow(tag+suffix, "true"), "check-address-new", pgVar, suffix != ":"+pgVar)
	}
	x.run(t, serviceRow(tag, "true"), fact.Pass)
	x.requirePrefix(t, "ASSAY_")
}

// regression: #10162
func TestDeclaredNameCouldNotRun(t *testing.T) {
	for _, vars := range [][]string{nil, {pgVar + "="}, {pgVar + "=fixture-value"}} {
		x := serviceSetup(t, vars...)
		x.run(t, serviceRow("", `test -n "$ASSAY_TEST_POSTGRES_DSN"`), fact.Held)
		if !strings.Contains(x.seen.Why, "scrub") || !strings.Contains(x.seen.Why, pgVar) {
			t.Error(x.seen.Why)
		}
		if len(vars) == 0 || vars[0] == pgVar+"=" {
			x.run(t, serviceRow(pgTag, "exit 3"), fact.Held)
			if !strings.Contains(x.seen.Why, "declares "+pgVar+", but this run has no value") {
				t.Error(x.seen.Why)
			}
		}
	}
}

// regression: #10162
func TestRowRedactionAndOrigin(t *testing.T) {
	const short = "sample-address"
	const long = short + "-private"
	x := serviceSetup(t, pgVar+"="+short, testVar+"="+long)
	for _, want := range []fact.Result{fact.Pass, fact.Fail} {
		cmd := `echo "$ASSAY_TEST_OTHER"; echo "$ASSAY_TEST_POSTGRES_DSN" >&2`
		if want == fact.Fail {
			cmd += "; exit 3"
		}
		res := x.run(t, serviceRow(pgTag+","+testVar, cmd), want)
		data, err := json.Marshal([]any{res, x.seen})
		if err != nil {
			t.Fatal(err)
		}
		const output = "[redacted]\n[redacted]\n"
		if strings.Contains(string(data), short) || !slices.Equal(res.Inputs, []string{pgVar + "=inherited", testVar + "=inherited"}) || res.Output != (runner.Outcome{Stdout: []byte(output)}).Digest() || want == fact.Fail && x.seen.Tail != output {
			t.Fatalf("unexpected record or observation %s", data)
		}
	}

	// The digest is of both streams as one text, so a value split over them must go too.
	res := x.run(t, serviceRow(pgTag, "printf sample-; printf address >&2"), fact.Pass)
	if res.Output != (runner.Outcome{Stdout: []byte("[redacted]")}).Digest() {
		t.Errorf("the digest is of a value split over two streams: %+v", res)
	}

	for _, value := range []string{"abc", "redacted"} {
		serviceSetup(t, pgVar+"="+value).run(t, serviceRow(pgTag, "exit 3"), fact.Held)
	}
	serviceSetup(t, pgVar+"="+long, pgVar+"="+short).run(t, serviceRow(pgTag, "exit 3"), fact.Unknown)
	x.run(t, serviceRow(pgTag+","+pgVar, "exit 3"), fact.Unknown)
}

// regression: #10162
func TestAdmittedScrubbedInputCouldNotRun(t *testing.T) {
	x := serviceSetup(t, pgVar+"=hidden")
	res := x.run(t, serviceRow("", `test -n "$ASSAY_TEST_POSTGRES_DSN"`), fact.Held)
	if res.Blocker == nil || !strings.Contains(res.Blocker.Ref, "not permission to run it outside admission") {
		t.Error(x.seen.Why)
	}
}

// regression: #10162
func TestAdmittedRowScrubbedRefs(t *testing.T) {
	x := serviceSetup(t, pgVar+"=hidden")
	for _, cmd := range []string{`test -n "$ASSAY_TEST_POSTGRES_DSN"`, `test -n "${ASSAY_TEST_OTHER}"`, `echo "$ASSAY_EXTRA"`} {
		x.run(t, serviceRow("", cmd), fact.Held)
		if !strings.Contains(x.seen.Why, "scrub") {
			t.Error(x.seen.Why)
		}
	}
	// The name of a folder is no service input. Check 8 of statusgen/50 expects this line as it stands.
	x.run(t, serviceRow("", `ls "$ASSAY_INPUT_A"`), fact.Held)
	if x.seen.Why != "needs the variable ASSAY_INPUT_A, which it does not declare" {
		t.Error(x.seen.Why)
	}
	for _, cmd := range []string{`test "${ASSAY_TEST_OTHER:-local}" = local`, `ASSAY_TEST_OTHER=local; test "$ASSAY_TEST_OTHER" = local`} {
		x.run(t, serviceRow("", cmd), fact.Pass)
	}
}

// regression: #10162
func TestAdmittedRowEnvShape(t *testing.T) {
	x := serviceSetup(t, "HOME=/ignored", "SHELL=/ignored", "ASSAY_EXTRA=ignore", "GH_TOKEN=ignore", "GIT_DIR=/ignored", "GOPROXY=ignore", "BASH_ENV=/ignored", "HTTPS_PROXY=https://login@example.invalid", pgVar+"=untagged")
	x.run(t, serviceRow("", "true"), fact.Pass)
	spec := x.box.calls[0]
	dir := filepath.Dir(filepath.Dir(spec.Dir))
	root := filepath.Dir(dir)
	home := filepath.Join(dir, "home")
	want := []string{
		"PATH=/usr/bin:/bin", "HOME=" + home, "TMPDIR=" + filepath.Join(dir, "tmp"),
		"USER=check", "LOGNAME=check", "SHELL=/bin/bash", "LANG=C.UTF-8", "TZ=UTC", "TERM=dumb",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_ATTR_NOSYSTEM=1",
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0",
		"GOENV=off", "GOTELEMETRY=off", "GOTOOLCHAIN=local", "GOPATH=" + filepath.Join(home, "go"),
		"GOCACHE=" + filepath.Join(root, "check-gocache"), "GOMODCACHE=" + filepath.Join(root, "modcache"),
		"GOFLAGS=-count=1", "GOPROXY=off", "GOSUMDB=off", "BASH_ENV=" + filepath.Join(dir, "go", "env"),
	}
	if !slices.Equal(spec.Env, want) {
		t.Fatalf("got %q, want %q", spec.Env, want)
	}
}

// regression: #10162
func TestAdmittedRowsDropForgeTokens(t *testing.T) {
	x := serviceSetup(t, "GH_TOKEN=ignore", "GITHUB_TOKEN=ignore", "GITLAB_TOKEN=ignore", pgVar+"=fixture-address")
	x.r.Grant = append(x.r.Grant, "forge")
	for _, tag := range []string{"", pgTag} {
		x.run(t, serviceRow(tag, `! env | grep -E '^(GH|GITHUB|GITLAB)_TOKEN='`), fact.Pass)
	}
}

// regression: #10162
func TestAdmittedEnvDropsForgeTokens(t *testing.T) {
	for _, key := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GITLAB_TOKEN", "GH_ENTERPRISE_TOKEN", "GLAB_TOKEN"} {
		x := serviceSetup(t, key+"=ignore")
		x.r.Grant = append(x.r.Grant, key)
		x.run(t, serviceRow("", "true"), fact.Pass)
		x.requirePrefix(t, key+"=")
		x.run(t, serviceRow("service:pg:"+key, "true"), fact.Unknown)
	}
}

// regression: #10162
func TestAdmittedEnvNarrowOnly(t *testing.T) {
	x := serviceSetup(t, "HTTP_PROXY=http://example.invalid", "HTTPS_PROXY=http://login@example.invalid", "BASH_FUNC_x%%=ignore", "GIT_CONFIG_COUNT=4", "KUBECONFIG=/ignored", "LD_PRELOAD=ignore", "ASSAY_DELIVERY_SHA=ignore")
	x.run(t, serviceRow("", "true"), fact.Pass)
	x.requirePrefix(t, "HTTP_PROXY=", "HTTP_PROXY=http://example.invalid")
	for _, key := range []string{"HTTPS_PROXY", "BASH_FUNC_", "GIT_CONFIG_COUNT", "KUBECONFIG", "LD_PRELOAD", "ASSAY_"} {
		x.requirePrefix(t, key)
	}
}

// regression: #10162
func TestServiceInputGeneratedOriginAndPassword(t *testing.T) {
	x := serviceSetup(t, pgVar+"=inherited-fixture")
	lane := x.r.Lanes["service"]
	stopped := 0
	lane.Fresh = func(context.Context) (string, func() error, error) {
		addr := url.URL{Scheme: "postgres", User: url.UserPassword("sample", "sample@address"), Host: "127.0.0.1:5432"}
		return addr.String(), func() error { stopped++; return nil }, nil
	}
	x.r.Lanes["service"] = lane
	c := serviceRow(pgTag, `echo "$ASSAY_TEST_POSTGRES_DSN"; p=${ASSAY_TEST_POSTGRES_DSN#*sample:}; p=${p%%@*}; echo "$p" >&2; echo "${p/%40/@}" >&2; exit 3`)
	res := x.run(t, c, fact.Fail)
	const want = "[redacted]\n[redacted]\n[redacted]\n"
	if stopped != 1 || !slices.Equal(res.Inputs, []string{pgVar + "=generated"}) || res.Output != (runner.Outcome{Stdout: []byte(want)}).Digest() || x.seen.Tail != want {
		t.Fatalf("unexpected generated input record %+v or capture %q", res, x.seen.Tail)
	}
}
