package wiring

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

// shardedFixture lays out a throwaway module that test-sharded.sh can run on:
// the script and the splitter it calls, copied unchanged into the layout the
// script expects (<root>/m/test-sharded.sh, <root>/.github/scripts/...). The
// root package's tests pass and register a -custom flag; package a has a
// failing test. It returns the module dir and the child environment, with
// GOFLAGS unset and the go env file off unless a case sets them.
func shardedFixture(t *testing.T) (string, []string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("test-sharded.sh is a bash script")
	}
	for _, bin := range []string{"bash", "python3"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not on PATH: %v", bin, err)
		}
	}
	script, err := os.ReadFile("test-sharded.sh")
	if err != nil {
		t.Fatal(err)
	}
	splitter, err := os.ReadFile(filepath.Join("..", ".github", "scripts", "go-test-shard.py"))
	if err != nil {
		t.Fatal(err)
	}
	cache, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Fatalf("go env GOCACHE GOMODCACHE: %v", err)
	}
	caches := strings.Split(strings.TrimSpace(string(cache)), "\n")
	if len(caches) != 2 {
		t.Fatalf("go env GOCACHE GOMODCACHE printed %q", cache)
	}
	root := t.TempDir()
	mod := filepath.Join(root, "m")
	for path, body := range map[string]string{
		filepath.Join(root, ".github", "scripts", "go-test-shard.py"): string(splitter),
		filepath.Join(mod, "test-sharded.sh"):                         string(script),
		filepath.Join(mod, "go.mod"):                                  "module example.com/fx\n\ngo 1.21\n",
		filepath.Join(mod, "fx.go"):                                   "package fx\n",
		filepath.Join(mod, "root_test.go"): "package fx\n\nimport (\n\t\"flag\"\n\t\"testing\"\n)\n\n" +
			"var custom = flag.Bool(\"custom\", false, \"fixture flag\")\n\n" +
			"func TestAlpha(t *testing.T) {}\n\nfunc TestBeta(t *testing.T) {}\n",
		filepath.Join(mod, "a", "a_test.go"): "package a\n\nimport \"testing\"\n\n" +
			"func TestFailsInA(t *testing.T) { t.Fatal(\"package a fails\") }\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var env []string
	for _, kv := range os.Environ() {
		switch k, _, _ := strings.Cut(kv, "="); k {
		case "GOFLAGS", "GOENV", "GOWORK", "GOTOOLCHAIN", "GOPROXY", "GOCACHE", "GOMODCACHE",
			"TEST_SHARDED_LIST_ONLY":
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off",
		"GOCACHE="+caches[0], "GOMODCACHE="+caches[1], "TMPDIR="+t.TempDir())
	return mod, env
}

// runSharded runs the fixture's copy of the script and returns its exit code
// and combined output.
func runSharded(t *testing.T, mod string, env []string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{filepath.Join(mod, "test-sharded.sh")}, args...)...)
	cmd.Dir = mod
	cmd.Env = env
	out, err := goquiet.Cmd(cmd).CombinedOutput()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, string(out)
	case errors.As(err, &exit):
		return exit.ExitCode(), string(out)
	}
	t.Fatalf("running test-sharded.sh %v: %v\n%s", args, err, out)
	return -1, ""
}

// A flag go test does not know, placed before the package list, made go test
// hand the packages to the test binary and test the root package instead, so
// the failing package a never ran and the script exited 0.
// regression: F-unknown-flag-reroutes-packages
func TestShardedUnknownFlag(t *testing.T) {
	mod, env := shardedFixture(t)
	// The class: every go test call in the script puts the caller's flags
	// after its packages. A shard or -list call names only ".", the current
	// directory, so there the misparse reaches the same package and no run
	// below can see it; this check holds those calls to the same order.
	script, err := os.ReadFile("test-sharded.sh")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for n, line := range strings.Split(string(script), "\n") {
		code := strings.TrimSpace(line)
		if !strings.HasPrefix(strings.TrimPrefix(code, "if ! "), "go test ") {
			continue
		}
		calls++
		_, rest, ok := strings.Cut(code, `"$@"`)
		rest = strings.TrimSpace(rest)
		if !ok || rest != "" && !strings.ContainsAny(rest[:1], ">|;") {
			t.Errorf("test-sharded.sh:%d: caller flags are not the last arguments: %s", n+1, code)
		}
	}
	if calls != 3 {
		t.Fatalf("found %d go test calls in test-sharded.sh, want 3 (-list, other packages, shards)", calls)
	}

	if code, out := runSharded(t, mod, env, "1"); code != 1 || !strings.Contains(out, "FAIL\texample.com/fx/a") {
		t.Fatalf("control: no extra flag: exit %d, want 1 with package a failing\n%s", code, out)
	}
	for _, flag := range []string{"-custom", "-custom=true", "-test.paniconexit0"} {
		t.Run(flag, func(t *testing.T) {
			code, out := runSharded(t, mod, env, "1", "--", flag)
			if code != 1 || !strings.Contains(out, "FAIL\texample.com/fx/a") {
				t.Fatalf("exit %d, want 1 with package a reported FAIL\n%s", code, out)
			}
		})
	}
}

// GOFLAGS was checked only on the first line of the environment variable, so
// a -skip or -run after a newline, or set with `go env -w`, passed every check.
// regression: A-goflags-goenv-file
func TestShardedGoflagsSources(t *testing.T) {
	mod, env := shardedFixture(t)
	for _, tc := range []struct {
		name    string
		goflags string // GOFLAGS environment variable; empty leaves it unset
		goenv   string // go env file body; empty keeps GOENV=off
		where   string
	}{
		{name: "newline", goflags: "-v\n-skip=TestFailsInA", where: "GOFLAGS: '-skip=TestFailsInA'"},
		{name: "carriage-return", goflags: "-v\r-run=TestAlpha", where: "GOFLAGS: '-run=TestAlpha'"},
		{name: "envfile-skip", goenv: "GOFLAGS=-skip=TestFailsInA\n", where: "go env GOFLAGS: '-skip=TestFailsInA'"},
		{name: "envfile-run", goenv: "GOFLAGS=-v -run=TestAlpha\n", where: "go env GOFLAGS: '-run=TestAlpha'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caseEnv := append([]string(nil), env...)
			if tc.goflags != "" {
				caseEnv = append(caseEnv, "GOFLAGS="+tc.goflags)
			}
			if tc.goenv != "" {
				file := filepath.Join(t.TempDir(), "go.env")
				if err := os.WriteFile(file, []byte(tc.goenv), 0o644); err != nil {
					t.Fatal(err)
				}
				caseEnv = append(caseEnv, "GOENV="+file)
			}
			code, out := runSharded(t, mod, caseEnv, "1")
			if code != 2 || !strings.Contains(out, tc.where) {
				t.Fatalf("exit %d, want 2 refusing %q\n%s", code, tc.where, out)
			}
		})
	}
}
