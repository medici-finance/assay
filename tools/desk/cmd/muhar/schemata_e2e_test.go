package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fxSrc is a small package with one function of each shape schemata handles:
// plain results, named results, a void function, an untested function a
// source-reading test pins, and a package-level constant (not in a function).
const fxSrc = `package fx

import "strings"

// Limit is package-level: a mutant of it is not inside a function body.
const Limit = 10

func Clamp(n int) int {
	if n > Limit {
		return Limit
	}
	if n < 0 {
		return 0
	}
	return n
}

func Join(parts []string) string {
	return strings.Join(parts, ",")
}

func Count(s string) (n int) {
	for _, r := range s {
		if r == 'a' {
			n++
		}
	}
	return
}

func Touch(m map[string]int, k string) {
	m[k]++
}

func Double(n int) int { return n * 2 }
`

const fxTest = `package fx

import (
	"os"
	"strings"
	"testing"
)

func TestClamp(t *testing.T) {
	for in, want := range map[int]int{11: 10, 10: 10, -1: 0, 5: 5} {
		if got := Clamp(in); got != want {
			t.Fatalf("Clamp(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestJoin(t *testing.T) {
	if got := Join([]string{"a", "b"}); got != "a,b" {
		t.Fatal(got)
	}
}

func TestCount(t *testing.T) {
	if got := Count("aab"); got != 2 {
		t.Fatal(got)
	}
}

func TestTouch(t *testing.T) {
	m := map[string]int{}
	Touch(m, "k")
	if m["k"] != 1 {
		t.Fatal(m)
	}
}

// Double has no behaviour test; this one reads the source from disk, so only
// a mutant written to disk can trip it.
func TestDoubleSource(t *testing.T) {
	raw, err := os.ReadFile("fx.go")
	if err != nil || !strings.Contains(string(raw), "return n * 2") {
		t.Fatal("Double's body changed on disk")
	}
}
`

// fxMutations returns the fixture's mutations and their classic verdicts.
func fxMutations() ([]Mutation, []Result) {
	type mv struct {
		old, new string
		want     Result
	}
	list := []mv{
		{"n > Limit {", "n > Limit+1 {", Caught},
		{"return Limit", "return Limit - 1", Caught},
		{"n < 0", "n < -1", Caught},
		{"return 0", "return 1", Caught},
		{"return n\n}", "return n + 1\n}", Caught},
		{`parts, ","`, `parts, ";"`, Caught},
		{"Join(parts,", "Join(parts[1:],", Caught},
		{"r == 'a'", "r != 'a'", Caught},
		{"n++", "n += 2", Caught},
		{"\treturn\n}", "\tn = 0\n\treturn\n}", Caught},
		{"m[k]++", "m[k]--", Caught},
		{"m[k]++", "m[k] = 0", Caught},
		{"n * 2", "n * 3", Caught},                                         // only the source-reading test sees it
		{"Limit = 10", "Limit = 11", Caught},                               // not in a function: classic
		{"\treturn strings", "\tx := 1\n\treturn strings", CouldNotMutate}, // does not compile
		{"range s {", "range s + \"\" {", NotCaught},                       // an equivalent mutant
	}
	var ms []Mutation
	var want []Result
	for i, m := range list {
		ms = append(ms, Mutation{Name: "m" + string(rune('a'+i)), File: "fx.go", Old: m.old, New: m.new})
		want = append(want, m.want)
	}
	return ms, want
}

// The cost (#2635): every mutant recompiled its package. With schemata the
// eligible mutants share one build per worker, so a sweep compiles the
// mutated package far fewer times than it has mutants, and the verdicts are
// exactly the classic ones: the mutant only a source-reading test can see,
// the one that does not compile and the one outside any function all still
// come out as before, as does the one no test catches.
//
// regression: #2635
func TestSchemataOneBuildPerWorker(t *testing.T) {
	needGo(t)
	if runtime.GOOS == "windows" {
		t.Skip("the compile counter is a shell script")
	}
	work := t.TempDir()
	bin := filepath.Join(work, "muhar")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build muhar: %v\n%s", err, out)
	}
	root := filepath.Join(work, "fx")
	writeFiles(t, root, map[string]string{
		"go.mod":     "module example.com/fx\n\ngo 1.21\n",
		"fx.go":      fxSrc,
		"fx_test.go": fxTest,
	})
	logPath := filepath.Join(work, "compiles.log")
	counter := filepath.Join(work, "count.sh")
	script := "#!/bin/sh\ncase \"$1\" in */compile) for a in \"$@\"; do [ \"$a\" = example.com/fx ] && echo x >> " + logPath + "; done;; esac\nexec \"$@\"\n"
	if err := os.WriteFile(counter, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ms, want := fxMutations()
	out := runMuharSpec(t, bin, work, map[string]any{
		"root":      root,
		"test":      "go test -count=1 -toolexec=" + counter + " ./...",
		"control":   Mutation{Name: "control", File: "fx.go", Old: "return 0", New: "return -5"},
		"mutations": ms,
		"schemata":  true,
	})
	for i, m := range ms {
		line := ""
		for _, l := range strings.Split(out, "\n") {
			if strings.HasSuffix(l, " "+m.Name) || strings.Contains(l, " "+m.Name+" ") {
				line = l
			}
		}
		if !strings.Contains(line, want[i].String()+" ") {
			t.Errorf("mutation %s (%q -> %q): got line %q, want %s", m.Name, m.Old, m.New, line, want[i])
		}
	}
	if !strings.Contains(out, "Totals: 14 caught, 1 NOT CAUGHT, 1 could-not-mutate.") {
		t.Errorf("Totals line changed:\n%s", out)
	}
	logRaw, _ := os.ReadFile(logPath)
	compiles := strings.Count(string(logRaw), "x")
	if compiles >= len(ms) {
		t.Errorf("the sweep compiled the mutated package %d times for %d mutations: still a build per mutant", compiles, len(ms))
	}
	t.Logf("%d compiles of the mutated package for %d mutations", compiles, len(ms))
}

// runMuharSpec writes sp as the spec JSON and runs the muhar binary on it at
// -j 2 with GOFLAGS cleared, returning stdout. The spec is a plain map so the
// test also runs against a muhar that predates a field.
// TestSchemataUnderSymlinkedTempDir is the regression for #7819. Worker copies
// live under TMPDIR, and on macOS the default TMPDIR is reached through a
// symlink (/var -> /private/var). Every child muhar starts in a copy has an
// explicit environment, and os/exec then leaves PWD as muhar's own, so the go
// command named the copy by its physical path while the probe build named its
// package by the symlinked one: "outside main module", schemata off, and every
// mutant rebuilt. TMPDIR is pointed through a symlink here, so the property
// holds on every host, not only on one whose temp directory happens to be one.
func TestSchemataUnderSymlinkedTempDir(t *testing.T) {
	needGo(t)
	if runtime.GOOS == "windows" {
		t.Skip("symlinked TMPDIR is the unix shape")
	}
	work := t.TempDir()
	bin := filepath.Join(work, "muhar")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build muhar: %v\n%s", err, out)
	}
	realTmp := filepath.Join(work, "real-tmp")
	if err := os.Mkdir(realTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	linkTmp := filepath.Join(work, "link-tmp")
	if err := os.Symlink(realTmp, linkTmp); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(work, "fx")
	writeFiles(t, root, map[string]string{
		"go.mod":     "module example.com/fx\n\ngo 1.21\n",
		"fx.go":      fxSrc,
		"fx_test.go": fxTest,
	})
	ms, want := fxMutations()
	raw, err := json.Marshal(map[string]any{
		"root":      root,
		"test":      "go test -count=1 ./...",
		"control":   Mutation{Name: "control", File: "fx.go", Old: "return 0", New: "return -5"},
		"mutations": ms,
		"schemata":  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(work, "spec.json")
	if err := os.WriteFile(specPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-j", "2", "-spec", specPath)
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GOFLAGS=") && !strings.HasPrefix(e, "TMPDIR=") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	cmd.Env = append(cmd.Env, "TMPDIR="+linkTmp)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err := healthyRun(err, string(out)); err != nil {
		t.Fatalf("muhar: %v\nstdout:\n%s\nstderr:\n%s", err, out, stderr.String())
	}
	if strings.Contains(stderr.String(), "probe build failed") || !strings.Contains(stderr.String(), "share one build per worker") {
		t.Fatalf("schemata did not engage under a symlinked TMPDIR:\n%s", stderr.String())
	}
	for i, m := range ms {
		line := ""
		for _, l := range strings.Split(string(out), "\n") {
			if strings.HasSuffix(l, " "+m.Name) || strings.Contains(l, " "+m.Name+" ") {
				line = l
			}
		}
		if !strings.Contains(line, want[i].String()+" ") {
			t.Errorf("mutation %s (%q -> %q): got line %q, want %s", m.Name, m.Old, m.New, line, want[i])
		}
	}
	if !strings.Contains(string(out), "Totals: 14 caught, 1 NOT CAUGHT, 1 could-not-mutate.") {
		t.Errorf("Totals line changed:\n%s", out)
	}
}

func runMuharSpec(t *testing.T, bin, work string, sp map[string]any) string {
	t.Helper()
	return runMuharSpecArgs(t, bin, work, sp)
}

// runMuharSpecArgs is runMuharSpec with extra muhar flags (e.g. -select).
func runMuharSpecArgs(t *testing.T, bin, work string, sp map[string]any, extra ...string) string {
	t.Helper()
	raw, err := json.Marshal(sp)
	if err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(work, "spec.json")
	if err := os.WriteFile(specPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, append([]string{"-j", "2", "-spec", specPath}, extra...)...)
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GOFLAGS=") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err := healthyRun(err, string(out)); err != nil {
		t.Fatalf("muhar: %v\nstdout:\n%s\nstderr:\n%s", err, out, stderr.String())
	}
	return string(out)
}

// wireSrc and wireTest cross-check two views of Sep: this process encodes,
// a child started with a scrubbed environment decodes. A mutant of Sep
// changes both views the classic way, so the round trip holds and the mutant
// survives. Under schemata only this process sees the mutant, so the round
// trip breaks for a reason that is not the mutant.
const wireSrc = `package fx

import "strings"

func Sep() string {
	return ","
}

func Encode(parts []string) string { return strings.Join(parts, Sep()) }

func Decode(s string) []string { return strings.Split(s, Sep()) }
`

const wireTest = `package fx

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func TestDecodeHelper(t *testing.T) {
	if os.Getenv("FX_HELPER") != "1" {
		t.Skip("helper process only")
	}
	os.Stdout.WriteString("PARTS=" + strconv.Itoa(len(Decode(os.Getenv("FX_INPUT")))) + "\n")
}

func TestRoundTripAcrossProcesses(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestDecodeHelper$")
	cmd.Env = []string{"FX_HELPER=1", "FX_INPUT=" + Encode([]string{"a", "b", "c"})}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("helper: %v", err)
	}
	if !strings.Contains(string(out), "PARTS=3") {
		t.Fatalf("round trip lost parts: %s", out)
	}
}
`

// A spec that does not ask for schemata gets the classic verdicts, even for a
// suite schemata would misjudge: the Sep mutant survives the classic way and
// must be reported NOT CAUGHT, not CAUGHT through a schemata build.
//
// regression: #2635
func TestSchemataIsOptIn(t *testing.T) {
	needGo(t)
	work := t.TempDir()
	bin := filepath.Join(work, "muhar")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build muhar: %v\n%s", err, out)
	}
	root := filepath.Join(work, "fx")
	writeFiles(t, root, map[string]string{
		"go.mod":       "module example.com/fx\n\ngo 1.21\n",
		"fx.go":        fxSrc,
		"fx_test.go":   fxTest,
		"wire.go":      wireSrc,
		"wire_test.go": wireTest,
	})
	ms, _ := fxMutations()
	ms = append(ms, Mutation{Name: "sep-wire", File: "wire.go", Old: `return ","`, New: `return ";"`})
	out := runMuharSpec(t, bin, work, map[string]any{
		"root":      root,
		"test":      "go test -count=1 ./...",
		"control":   Mutation{Name: "control", File: "fx.go", Old: "return 0", New: "return -5"},
		"mutations": ms,
	})
	if !strings.Contains(out, "NOT_CAUGHT       sep-wire") {
		t.Errorf("the Sep mutant survives the classic way but was not reported NOT CAUGHT:\n%s", out)
	}
	if !strings.Contains(out, "COULD_NOT_MUTATE mo") || !strings.Contains(out, "Totals: 14 caught, 2 NOT CAUGHT, 1 could-not-mutate.") {
		t.Errorf("Totals line is not the classic one:\n%s", out)
	}
}

// -select with "schemata": true runs every mutant whose suite -select narrows
// the classic way (selectNarrows), so the pair reports byte-for-byte what a
// classic run reports, even for the Sep mutant schemata misjudges. The
// source-reading test is on the always-run list, as the -select doc asks of a
// test that catches mutants without executing them.
//
// regression: #2636
func TestSelectWithSchemataMatchesClassic(t *testing.T) {
	needGo(t)
	work := t.TempDir()
	bin := filepath.Join(work, "muhar")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build muhar: %v\n%s", err, out)
	}
	root := filepath.Join(work, "fx")
	writeFiles(t, root, map[string]string{
		"go.mod":       "module example.com/fx\n\ngo 1.21\n",
		"fx.go":        fxSrc,
		"fx_test.go":   fxTest,
		"wire.go":      wireSrc,
		"wire_test.go": wireTest,
	})
	ms, _ := fxMutations()
	ms = append(ms, Mutation{Name: "sep-wire", File: "wire.go", Old: `return ","`, New: `return ";"`})
	spec := func(schemata bool) map[string]any {
		return map[string]any{
			"root":      root,
			"test":      "go test -count=1 ./...",
			"control":   Mutation{Name: "control", File: "fx.go", Old: "return 0", New: "return -5"},
			"mutations": ms,
			"schemata":  schemata,
		}
	}
	classic := runMuharSpec(t, bin, work, spec(false))
	sel := spec(true)
	sel["select"] = map[string]any{"always": []string{"TestDoubleSource"}}
	paired := runMuharSpecArgs(t, bin, work, sel, "-select")
	if paired != classic {
		t.Errorf("-select with schemata differs from classic\n--- classic:\n%s\n--- -select + schemata:\n%s", classic, paired)
	}
	if !strings.Contains(paired, "NOT_CAUGHT       sep-wire") {
		t.Errorf("the Sep mutant survives the classic way but was not reported NOT CAUGHT:\n%s", paired)
	}
}
