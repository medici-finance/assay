package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// Build modes (direct.go): the classic path, the internal direct path, and
// opt-in schemata. The tests prove direct reports the classic verdict for
// every case it accepts and keeps the classic path for everything it refuses;
// the benchmark measures the three modes on one compile-heavy fixture.

// muharBuild builds this package's binary, with buildMode set when mode is
// not empty.
func muharBuild(tb testing.TB, dir, mode string) string {
	tb.Helper()
	bin := filepath.Join(dir, "muhar-"+mode)
	if mode == "" {
		bin = filepath.Join(dir, "muhar-classic")
	}
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	args := []string{"build", "-o", bin}
	if mode != "" {
		args = append(args, "-ldflags=-X=main.buildMode="+mode)
	}
	build := exec.Command("go", append(args, ".")...)
	if out, err := build.CombinedOutput(); err != nil {
		tb.Fatalf("build muhar %s: %v\n%s", mode, err, out)
	}
	return bin
}

// muharRun runs bin on spec sp from work and returns stdout and stderr; the
// process state carries its resource usage.
func muharRun(tb testing.TB, bin, work string, sp map[string]any, jobs int) (string, string, *os.ProcessState) {
	tb.Helper()
	raw, err := json.Marshal(sp)
	if err != nil {
		tb.Fatal(err)
	}
	specPath := filepath.Join(work, "spec.json")
	if err := os.WriteFile(specPath, raw, 0o644); err != nil {
		tb.Fatal(err)
	}
	cmd := exec.Command(bin, "-j", fmt.Sprint(jobs), "-spec", specPath)
	cmd.Env = envWithout(os.Environ(), "GOFLAGS")
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := healthyRun(cmd.Run(), stdout.String()); err != nil {
		tb.Fatalf("muhar: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	return stdout.String(), stderr.String(), cmd.ProcessState
}

// verdicts is a report's per-mutant lines with each trailing reason removed,
// the form the README's parity rule compares.
func reportVerdicts(report string) []string {
	var out []string
	for _, line := range strings.Split(report, "\n") {
		if !strings.HasPrefix(line, "  ") {
			continue
		}
		if i := strings.Index(line, "  ("); i > 0 {
			line = line[:i]
		}
		out = append(out, strings.Join(strings.Fields(line), " "))
	}
	return out
}

func reportTotals(report string) string {
	for _, line := range strings.Split(report, "\n") {
		if strings.HasPrefix(line, "Totals:") {
			return line
		}
	}
	return ""
}

const parityCalc = `package calc

import "fmt"

func Sum(a, b int) int { return a + b }

func Max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func Unused(a int) int { return a * 2 }

func Third(a int) int { return a + 3 }

func Loop(n int) int {
	total := 0
	for i := 0; i < n; i++ {
		total += i
	}
	return total
}

func Half(a int) int { return a / 2 }

func Scale(x int) int { return x * 10 }

func Label(x int) string { return fmt.Sprintf("%d", x) }
`

const parityCalcTest = `package calc

import "testing"

func TestSum(t *testing.T) {
	if Sum(2, 3) != 5 {
		t.Fatal("sum")
	}
}

func TestMax(t *testing.T) {
	if Max(2, 3) != 3 || Max(4, 1) != 4 {
		t.Fatal("max")
	}
}

func TestLoop(t *testing.T) {
	if Loop(4) != 6 {
		t.Fatal("loop")
	}
}

func TestThird(t *testing.T) {
	if Third(1) != 4 {
		t.Fatal("third")
	}
}

func TestLabel(t *testing.T) {
	if Label(7) != "7" {
		t.Fatal("label")
	}
}
`

// parityFixture is a two-package module: calc carries every mutant, app
// depends on calc. The suite selects tests with -run, and TestThird is not
// selected.
func parityFixture(t *testing.T) (string, map[string]any) {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":            "module example.com/bm\n\ngo 1.21\n",
		"calc/calc.go":      parityCalc,
		"calc/calc_test.go": parityCalcTest,
		"app/app.go":        "package app\n\nimport \"example.com/bm/calc\"\n\nfunc Value() int { return calc.Scale(3) }\n",
		"app/app_test.go":   "package app\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) {\n\tif Value() != 30 {\n\t\tt.Fatal(\"value\")\n\t}\n}\n",
	})
	mut := func(name, old, new string) map[string]any {
		return map[string]any{"name": name, "file": "calc/calc.go", "old": old, "new": new}
	}
	sp := map[string]any{
		"root":    root,
		"test":    "go test -count=1 -run '^Test(Sum|Max|Loop|Label|Value)$' ./...",
		"timeout": map[string]any{"multiplier": 1, "floor": "6s"},
		"control": mut("sum subtracts", "a + b", "a - b"),
		"mutations": []map[string]any{
			mut("max picks the smaller", "if a > b {", "if a < b {"),
			mut("unused has no test", "a * 2", "a * 3"),
			mut("third is checked only by an unselected test", "a + 3", "a + 4"),
			mut("loop never advances", "i++", "i += 0"),
			mut("half does not compile", "a / 2", `a / "2"`),
			mut("scale gains a parameter its caller lacks", "func Scale(x int) int", "func Scale(x, y int) int"),
			mut("label hands vet a string", `fmt.Sprintf("%d", x)`, `fmt.Sprintf("%d", "x")`),
		},
	}
	return root, sp
}

// regression: F-direct-build-mode
func TestDirectParity(t *testing.T) {
	needGo(t)
	bins := t.TempDir()
	classicBin := muharBuild(t, bins, "")
	directBin := muharBuild(t, bins, "direct")

	root, sp := parityFixture(t)
	classic, _, _ := muharRun(t, classicBin, filepath.Dir(root), sp, 2)
	direct, directErr, _ := muharRun(t, directBin, filepath.Dir(root), sp, 2)
	if !strings.Contains(directErr, "muhar: build mode direct: one go test -c per mutant") {
		t.Fatalf("the direct build did not take the direct path\nstderr:\n%s", directErr)
	}
	const want = "Totals: 4 caught, 2 NOT CAUGHT, 1 could-not-mutate."
	for mode, report := range map[string]string{"classic": classic, "direct": direct} {
		if got := reportTotals(report); got != want {
			t.Errorf("%s: %q, want %q\n%s", mode, got, want, report)
		}
	}
	cv, dv := reportVerdicts(classic), reportVerdicts(direct)
	if strings.Join(cv, "\n") != strings.Join(dv, "\n") {
		t.Fatalf("per-mutant verdicts differ\nclassic:\n%s\ndirect:\n%s", classic, direct)
	}
	for _, line := range []string{
		"CAUGHT max picks the smaller",
		"NOT_CAUGHT unused has no test",
		"NOT_CAUGHT third is checked only by an unselected test",
		"CAUGHT loop never advances",
		"COULD_NOT_MUTATE half does not compile",
		"CAUGHT scale gains a parameter its caller lacks",
		"CAUGHT label hands vet a string",
	} {
		if !strings.Contains("\n"+strings.Join(dv, "\n")+"\n", "\n"+line+"\n") {
			t.Errorf("direct report lacks %q\n%s", line, direct)
		}
	}
	if !strings.Contains(direct, "loop never advances  (TIMEOUT") {
		t.Errorf("direct did not mark the non-terminating mutant TIMEOUT\n%s", direct)
	}
}

// A compile that cannot finish is never CAUGHT: direct reports it as an error,
// which classifyTest turns into COULD_NOT_MUTATE.
//
// regression: F-direct-build-mode
func TestDirectCompileTimeoutIsNotCaught(t *testing.T) {
	needGo(t)
	root, sp := parityFixture(t)
	s := spec{Root: root, Test: sp["test"].(string)}
	d, reason := directEligible(s, root, envWithout(os.Environ(), "GOFLAGS"), "", false)
	if d == nil {
		t.Fatalf("fixture not eligible: %s", reason)
	}
	h := &Harness{Build: func(string, Mutation, time.Duration) CommandResult { return CommandResult{} }}
	d.wire(h)
	m := Mutation{Name: "m", File: "calc/calc.go"}
	if out := h.Build(root, m, time.Minute); out != (CommandResult{}) {
		t.Fatalf("covered mutant build = %+v, want the deferred compile", out)
	}
	limit := 20 * time.Millisecond // starts the compile, which cannot finish in time
	result, err := classifyTest(h.RunTest(root, limit), limit)
	if result != CouldNotMutate || err == nil {
		t.Fatalf("compile timeout = %v, %v; want COULD_NOT_MUTATE with a reason", result, err)
	}
}

// regression: F-direct-build-mode
func TestDirectUnsupported(t *testing.T) {
	needGo(t)
	env := envWithout(os.Environ(), "GOFLAGS")
	module := map[string]string{
		"go.mod":      "module example.com/u\n\ngo 1.21\n",
		"p/p.go":      "package p\n\nfunc V() int { return 1 }\n",
		"q/q.go":      "package q\n\nfunc V() int { return 1 }\n",
		"q/q_test.go": "package q\n\nimport \"testing\"\n\nfunc TestV(t *testing.T) {}\n",
	}
	plain := "package p\n\nimport \"testing\"\n\nfunc TestV(t *testing.T) {\n\tif V() != 1 {\n\t\tt.Fatal(V())\n\t}\n}\n"
	cases := []struct {
		name, test, goflags, build, file, body string
		schemata, sel                          bool
		reason                                 string
	}{
		{name: "TestMain", test: "go test -count=1 ./...", file: "p/main_test.go",
			body: "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) { os.Exit(m.Run()) }\n", reason: "has a TestMain"},
		{name: "source-reading", test: "go test -count=1 ./...", file: "p/src_test.go",
			body: "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestSrc(t *testing.T) {\n\tif _, err := os.ReadFile(\"p.go\"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n", reason: "reads files or source from disk"},
		{name: "subprocess", test: "go test -count=1 ./...", file: "p/sub_test.go",
			body: "package p\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\nfunc TestSub(t *testing.T) { _ = exec.Command(\"true\") }\n", reason: "starts subprocesses"},
		{name: "pipeline", test: "go test -count=1 ./... | cat", reason: "not a plain go test"},
		{name: "leading cd", test: "cd p && go test -count=1 .", reason: "not a plain go test"},
		{name: "unmodelled flag", test: "go test -count=1 -tags x ./...", reason: "not a plain go test"},
		{name: "count", test: "go test -count=3 ./...", reason: "-count is not 1"},
		{name: "spec build", test: "go test -count=1 ./...", build: "go build ./...", reason: "own build command"},
		{name: "select", test: "go test -count=1 ./...", sel: true, reason: "-select"},
		{name: "schemata", test: "go test -count=1 ./...", schemata: true, reason: "schemata"},
		{name: "GOFLAGS", test: "go test -count=1 ./...", goflags: "-mod=mod", reason: "GOFLAGS"},
		{name: "no tests", test: "go test -count=1 ./p", reason: "no package with tests"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, module)
			if c.file != "" {
				writeFiles(t, root, map[string]string{"p/p_test.go": plain, c.file: c.body})
			}
			s := spec{Root: root, Test: c.test, Build: c.build, Schemata: c.schemata}
			d, reason := directEligible(s, root, env, c.goflags, c.sel)
			if d != nil || !strings.Contains(reason, c.reason) {
				t.Fatalf("directEligible = %v, %q; want refusal naming %q", d != nil, reason, c.reason)
			}
		})
	}

	// End to end: a direct build says why it refuses, then reports exactly what
	// the classic path reports.
	root := t.TempDir()
	writeFiles(t, root, module)
	writeFiles(t, root, map[string]string{
		"p/p_test.go":    plain,
		"p/main_test.go": cases[0].body,
	})
	sp := map[string]any{
		"root":    root,
		"test":    "go test -count=1 ./...",
		"control": map[string]any{"name": "v changes", "file": "p/p.go", "old": "return 1", "new": "return 2"},
		"mutations": []map[string]any{
			{"name": "v changes again", "file": "p/p.go", "old": "return 1", "new": "return 3"},
		},
	}
	bins := t.TempDir()
	classic, _, _ := muharRun(t, muharBuild(t, bins, ""), filepath.Dir(root), sp, 1)
	direct, directErr, _ := muharRun(t, muharBuild(t, bins, "direct"), filepath.Dir(root), sp, 1)
	if !strings.Contains(directErr, "muhar: build mode direct unavailable (package example.com/u/p has a TestMain)") {
		t.Fatalf("direct build did not refuse the TestMain suite loudly\nstderr:\n%s", directErr)
	}
	if classic != direct {
		t.Fatalf("refused direct run differs from classic\nclassic:\n%s\ndirect:\n%s", classic, direct)
	}
}

// heavySrc is the benchmark's compile-heavy package: it links net/http,
// crypto/tls, go/types, encoding/json and text/template into every test
// binary, so each mutant's build and link dominate its suite run.
const heavySrc = `package heavy

import (
	"crypto/tls"
	"encoding/json"
	"go/types"
	"net/http"
	"text/template"
)

var keep = []any{http.StatusOK, tls.VersionTLS13, types.Typ, template.New, json.Marshal}

func Kept() int { return len(keep) }

func Clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func Fee(amount int) int {
	if amount >= 100 {
		return 0
	}
	return 5
}

func Even(n int) bool { return n%2 == 0 }

func Sign(n int) int {
	if n < 0 {
		return -1
	}
	if n > 0 {
		return 1
	}
	return 0
}
`

const heavyTest = `package heavy

import "testing"

func TestKept(t *testing.T) {
	if Kept() != 5 {
		t.Fatal("kept")
	}
}

func TestClamp(t *testing.T) {
	if Clamp(-1, 0, 9) != 0 || Clamp(10, 0, 9) != 9 || Clamp(4, 0, 9) != 4 {
		t.Fatal("clamp")
	}
}

func TestFee(t *testing.T) {
	if Fee(100) != 0 || Fee(99) != 5 {
		t.Fatal("fee")
	}
}

func TestEven(t *testing.T) {
	if !Even(4) || Even(3) {
		t.Fatal("even")
	}
}

func TestSign(t *testing.T) {
	if Sign(-3) != -1 || Sign(3) != 1 {
		t.Fatal("sign")
	}
}
`

const heavyApp = `package app

import (
	"net/http"

	"example.com/heavy/heavy"
)

func Status(amount int) int {
	if heavy.Fee(amount) == 0 {
		return http.StatusOK
	}
	return http.StatusPaymentRequired
}
`

const heavyAppTest = `package app

import "testing"

func TestStatus(t *testing.T) {
	if Status(150) != 200 || Status(5) != 402 {
		t.Fatal("status")
	}
}
`

func heavyFixture(tb testing.TB, root string, schemata bool) map[string]any {
	tb.Helper()
	files := map[string]string{
		"go.mod":              "module example.com/heavy\n\ngo 1.21\n",
		"heavy/heavy.go":      heavySrc,
		"heavy/heavy_test.go": heavyTest,
		"app/app.go":          heavyApp,
		"app/app_test.go":     heavyAppTest,
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			tb.Fatal(err)
		}
	}
	mut := func(name, old, new string) map[string]any {
		return map[string]any{"name": name, "file": "heavy/heavy.go", "old": old, "new": new}
	}
	return map[string]any{
		"root":     root,
		"test":     heavyTestCmd,
		"schemata": schemata,
		"control":  mut("even inverts", "n%2 == 0", "n%2 != 0"),
		"mutations": []map[string]any{
			mut("clamp low bound becomes inclusive", "v < lo", "v <= lo"),
			mut("clamp returns the low bound", "return lo", "return hi"),
			mut("clamp high bound flips", "v > hi", "v < hi"),
			mut("fee threshold becomes exclusive", "amount >= 100", "amount > 100"),
			mut("fee rises", "return 5", "return 6"),
			mut("sign of negatives", "return -1", "return 1"),
			mut("sign zero case", "return 0\n}\n", "return 1\n}\n"),
			mut("kept list shrinks", "tls.VersionTLS13, ", ""),
		},
	}
}

const heavyTestCmd = "go test -count=1 ./..."

// BenchmarkMutationBuildModes runs one sweep of the compile-heavy fixture per
// mode, -j 1, each in a fresh copy and a fresh muhar process. ns/op is wall
// time; cpu-s/op is the user+system time of muhar and every process it waited
// for; peak-rss-MB is the largest resident set among them.
func BenchmarkMutationBuildModes(b *testing.B) {
	if _, err := exec.LookPath("go"); err != nil {
		b.Skip("go command not on PATH")
	}
	bins := b.TempDir()
	classicBin := muharBuild(b, bins, "")
	directBin := muharBuild(b, bins, "direct")

	probe := b.TempDir()
	heavyFixture(b, probe, false)
	direct := "eligible"
	if d, reason := directEligible(spec{Root: probe, Test: heavyTestCmd}, probe, envWithout(os.Environ(), "GOFLAGS"), "", false); d == nil {
		direct = reason
	}
	schemata := "eligible"
	if !schemataUsable(heavyTestCmd, "", os.TempDir()) {
		schemata = "needs a go test -count=1 suite, no -overlay and a TMPDIR without spaces"
	}
	fmt.Printf("mode-eligibility: classic=eligible\n")
	fmt.Printf("mode-eligibility: direct=%s\n", direct)
	fmt.Printf("mode-eligibility: schemata=%s\n", schemata)

	reports := map[string]string{}
	for _, mode := range []struct {
		name     string
		bin      string
		schemata bool
	}{{"classic", classicBin, false}, {"direct", directBin, false}, {"schemata", classicBin, true}} {
		b.Run(mode.name, func(b *testing.B) {
			var cpu time.Duration
			var rss int64
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				root := filepath.Join(b.TempDir(), "fx")
				sp := heavyFixture(b, root, mode.schemata)
				b.StartTimer()
				out, stderr, ps := muharRun(b, mode.bin, filepath.Dir(root), sp, 1)
				b.StopTimer()
				if mode.name == "direct" && !strings.Contains(stderr, "muhar: build mode direct: one go test -c per mutant") {
					b.Fatalf("direct mode did not engage\n%s", stderr)
				}
				cpu += ps.UserTime() + ps.SystemTime()
				if r := peakRSS(ps); r > rss {
					rss = r
				}
				reports[mode.name] = out
				b.StartTimer()
			}
			b.ReportMetric(cpu.Seconds()/float64(b.N), "cpu-s/op")
			b.ReportMetric(float64(rss)/(1<<20), "peak-rss-MB")
		})
	}
	names := make([]string, 0, len(reports))
	for name := range reports {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Printf("mode-totals: %s %s timeouts=%d\n", name, reportTotals(reports[name]), strings.Count(reports[name], "  (TIMEOUT"))
		if name != "classic" {
			same := strings.Join(reportVerdicts(reports[name]), "\n") == strings.Join(reportVerdicts(reports["classic"]), "\n")
			fmt.Printf("mode-parity: %s vs classic per-mutant verdicts identical=%v\n", name, same)
		}
	}
	fmt.Printf("mode-host: %s %s/%s cpus=%d\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
}
