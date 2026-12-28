package issueflow

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// childGo is the binary a child command runs. Only the cause tests below
// point it elsewhere (at this test binary), to kill a child on purpose.
var childGo = "go"

// childCap is the build parallelism (-p) a child go command runs with. A
// cross-module consumer build compiles another module's whole dependency
// closure while sibling test binaries of `go test ./...` run beside it; an
// uncapped child adds NumCPU compiles to that load (#9229).
func childCap() int {
	n := runtime.NumCPU() / 2
	if n < 1 {
		n = 1
	}
	if n > 4 {
		n = 4
	}
	return n
}

// childArgs puts the -p cap straight after the go subcommand of a build-type
// command; other commands (go version, go env) pass through unchanged.
func childArgs(args []string) []string {
	switch args[0] {
	case "build", "test", "vet", "list", "run", "install":
		return append([]string{args[0], "-p=" + strconv.Itoa(childCap())}, args[1:]...)
	}
	return args
}

// childGrace is how much of the test binary's own -timeout is kept back so a
// killed child is reported by this test before the binary's panic fires.
const childGrace = 30 * time.Second

// childBudget is how long one child may run. floor is the fixed budget the
// test always had. When the test binary has its own deadline, the child may use
// what is left of it less childGrace: a cold module and build cache on a loaded
// runner is slow, not hung, and the child's own -timeout still bounds the run
// of the tests it executes. The child stays bounded either way.
func childBudget(t *testing.T, floor time.Duration) time.Duration {
	t.Helper()
	dl, ok := t.Deadline()
	return childBudgetAt(time.Now(), dl, ok, floor)
}

// childBudgetAt is childBudget's arithmetic at the instant now: floor when the
// test binary has no deadline (ok false), else what is left of deadline less
// childGrace, never less than floor.
func childBudgetAt(now, deadline time.Time, ok bool, floor time.Duration) time.Duration {
	if ok {
		if left := deadline.Sub(now) - childGrace; left > floor {
			return left
		}
	}
	return floor
}

// runChild is the one route for a child go command in this package's tests.
// It caps the child's build parallelism, bounds it by budget, and on failure
// says why the child stopped: killed by this test's own deadline, killed by a
// signal this test did not send, or an ordinary non-zero exit, with the
// command, its directory and the elapsed time.
func runChild(t *testing.T, budget time.Duration, dir string, env []string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	cmd := exec.CommandContext(ctx, childGo, childArgs(args)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	// A killed go command can leave compile processes holding the output pipe;
	// stop waiting for them rather than outliving the budget.
	cmd.WaitDelay = 10 * time.Second
	start := time.Now()
	raw, err := cmd.CombinedOutput()
	if err != nil {
		err = childCause(cmd, ctx.Err(), budget, time.Since(start), err)
	}
	return string(raw), err
}

// childCause turns a bare exec error ("signal: killed") into a statement of
// which of the possible causes it was, as far as this process can know.
func childCause(cmd *exec.Cmd, ctxErr error, budget, elapsed time.Duration, err error) error {
	line := fmt.Sprintf("child %q in %s (-p %d, %s elapsed)", strings.Join(cmd.Args, " "), cmd.Dir, childCap(), elapsed.Round(time.Millisecond))
	signaled := cmd.ProcessState != nil && !cmd.ProcessState.Exited()
	switch {
	case ctxErr != nil && signaled:
		return fmt.Errorf("%s: %w: killed by this test's own %s deadline (%v) while the child was still building or running; a cold cache or a loaded runner, not an outside kill", line, err, budget, ctxErr)
	case signaled:
		return fmt.Errorf("%s: %w by a signal this test did not send (its %s deadline had not passed); the runner's OOM killer, job preemption or shutdown are candidates this test cannot tell apart", line, err, budget)
	default:
		return fmt.Errorf("%s: %w", line, err)
	}
}

// TestChildHelper is the child the cause tests start; it does nothing unless
// they set ISSUEFLOW_CHILD.
func TestChildHelper(t *testing.T) {
	switch os.Getenv("ISSUEFLOW_CHILD") {
	case "selfkill":
		fmt.Println("child started")
		p, err := os.FindProcess(os.Getpid())
		if err == nil {
			_ = p.Kill()
		}
		time.Sleep(time.Minute)
	case "sleep":
		fmt.Println("child started")
		time.Sleep(time.Minute)
	}
}

// regression: #9229
func TestChildKillReportsCause(t *testing.T) {
	childGo = os.Args[0]
	t.Cleanup(func() { childGo = "go" })
	dir := t.TempDir()
	for _, tc := range []struct {
		mode   string
		budget time.Duration
		want   []string
	}{
		{"selfkill", time.Minute, []string{"signal: killed", "a signal this test did not send", "OOM killer", "-test.run=^TestChildHelper$", dir}},
		{"sleep", 500 * time.Millisecond, []string{"killed by this test's own 500ms deadline", "context deadline exceeded", "-test.run=^TestChildHelper$", dir}},
	} {
		out, err := runChild(t, tc.budget, dir, []string{"ISSUEFLOW_CHILD=" + tc.mode}, "-test.run=^TestChildHelper$", "-test.v")
		if err == nil {
			t.Fatalf("%s: child did not fail\n%s", tc.mode, out)
		}
		for _, w := range tc.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: cause %q lacks %q", tc.mode, err, w)
			}
		}
		if !strings.Contains(out, "child started") {
			t.Errorf("%s: child output lost: %q", tc.mode, out)
		}
	}
}

// regression: #9229
func TestChildCarriesParallelCap(t *testing.T) {
	n := childCap()
	if n < 1 || n > 4 {
		t.Fatalf("cap %d outside 1..4", n)
	}
	got := strings.Join(childArgs([]string{"test", "-count=1", "./x"}), " ")
	if want := "test -p=" + strconv.Itoa(n) + " -count=1 ./x"; got != want {
		t.Fatalf("child args = %q, want %q", got, want)
	}
	if got := strings.Join(childArgs([]string{"version"}), " "); got != "version" {
		t.Fatalf("non-build child changed: %q", got)
	}
}

// regression: #9229
func TestChildBudgetFromDeadline(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	floor := 90 * time.Second
	for _, tc := range []struct {
		name     string
		deadline time.Time
		ok       bool
		want     time.Duration
	}{
		{"no deadline", now.Add(20 * time.Minute), false, floor},
		{"far deadline", now.Add(20 * time.Minute), true, 20*time.Minute - childGrace},
		{"just past floor", now.Add(floor + childGrace + time.Second), true, floor + time.Second},
		{"near deadline", now.Add(floor), true, floor},
	} {
		if got := childBudgetAt(now, tc.deadline, tc.ok, floor); got != tc.want {
			t.Errorf("%s: budget %s, want %s", tc.name, got, tc.want)
		}
	}
	// childBudget must hand this test binary's own deadline to childBudgetAt.
	dl, ok := t.Deadline()
	got := childBudget(t, time.Second)
	want := childBudgetAt(time.Now(), dl, ok, time.Second)
	if d := got - want; d < 0 || d > time.Second {
		t.Errorf("childBudget = %s, want %s (deadline %v, set %v)", got, want, dl, ok)
	}
}

// strayChildCalls names every exec.Command/CommandContext call in src that is
// not inside runChild.
func strayChildCalls(name, src string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		return nil, err
	}
	var stray []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name == "runChild" {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "exec" && strings.HasPrefix(sel.Sel.Name, "Command") {
					stray = append(stray, name+": "+fn.Name.Name)
				}
			}
			return true
		})
	}
	return stray, nil
}

// regression: #9229
func TestChildGoOnlyViaHelper(t *testing.T) {
	// Positive control: a planted direct child must be flagged.
	planted := "package p\nimport \"os/exec\"\nfunc f() { _ = exec.Command(\"go\", \"build\") }\n"
	if stray, err := strayChildCalls("planted.go", planted); err != nil || len(stray) != 1 {
		t.Fatalf("guard missed the planted child: %v %v", stray, err)
	}
	files, err := filepath.Glob("*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files read: %v", err)
	}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		stray, err := strayChildCalls(file, string(src))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range stray {
			t.Errorf("child process started outside runChild: %s", s)
		}
	}
}
