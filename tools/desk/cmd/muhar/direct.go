package main

// Direct execution: compile once per mutant, run the test binaries directly.
//
// The classic path checks a mutant with `go test -vet=off -c` and then runs the
// spec's whole `go test` command, which links the test binary again and runs
// vet before executing it. The direct path compiles every package the suite
// names with one `go test -c -o <dir>/` (vet included, as `go test` runs it)
// and then executes each package's test binary in a fresh process, in its
// package directory, with -test.count=1 and the suite's own run flags.
//
// It is internal. No flag or spec field turns it on: buildMode selects it, and
// a build sets that only with -ldflags "-X main.buildMode=direct" (the build-mode
// benchmark does so). The recorded default is in README.md ("build-mode
// default"), and classic stays the path every shipped muhar takes until the
// recorded measurements say otherwise.
//
// Verdict rules, so direct never invents a CAUGHT classic would not report:
//
//   - A mutant whose package is not among the suite's packages, and every
//     non-Go mutant, keeps the classic build step before the suite runs.
//   - When the one-shot compile fails, the classic build step decides: if the
//     mutated package itself does not compile, the mutant is
//     COULD_NOT_MUTATE, exactly as on the classic path. If it compiles, the
//     failure is one the spec's own `go test` would also exit non-zero on (a
//     vet finding, or a dependent package the mutant breaks), and the classic
//     path reports that as CAUGHT, so direct does too.
//   - A compile that times out or cannot run is never CAUGHT: it is an error,
//     so COULD_NOT_MUTATE (for the baseline, HARNESS BROKEN).
//   - A test binary killed by a termination or resource signal is an error,
//     as for any directly observed child (runBounded).
//
// Anything the path cannot model keeps the classic path, and directEligible
// names the reason: a command that is not a plain `go test` the selection
// parser accepts, -count other than 1, a spec build command, -select,
// schemata, GOFLAGS, a TestMain, a test that reads files or source from disk,
// a test that starts subprocesses, and two test packages with the same base
// name.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// buildMode is the internal build mode: "classic" (the default) or "direct".
// It is not a flag. See the file comment.
var buildMode = "classic"

type directPkg struct {
	rel string // package directory relative to the suite's root, slash-separated
	bin string // the file name `go test -c -o <dir>/` writes for the package
}

type directMode struct {
	pkgs    []string // package patterns, as the suite names them
	compile []string // go test -c flags carried from the suite
	run     []string // test binary flags carried from the suite
	tests   []directPkg
	env     []string

	mu      sync.Mutex
	pending map[string]directPending
}

type directPending struct {
	m       Mutation
	covered bool
}

var (
	// directTestMain finds a TestMain: it can run setup the direct path does
	// not model, so the package keeps the classic path.
	directTestMain = regexp.MustCompile(`(?m)^func\s+TestMain\s*\(`)
	// directReadsFiles finds a test that reads files, directories or source
	// from disk. Such a test can observe the tree in ways the direct path was
	// not measured for, so it keeps the classic path.
	directReadsFiles = regexp.MustCompile(`\b(os\.(ReadFile|Open|OpenFile|ReadDir|DirFS)|ioutil\.(ReadFile|ReadDir)|filepath\.(Walk|WalkDir|Glob)|fs\.(ReadFile|ReadDir|WalkDir|Glob)|runtime\.Caller)\s*\(|"go/(parser|build)"`)
	// directSpawns finds a test that starts processes (or re-executes its own
	// binary); a child does not inherit the direct path's guarantees.
	directSpawns = regexp.MustCompile(`"os/exec"|\bos\.Args\[0\]|\bos\.Executable\s*\(|\bsyscall\.(Exec|ForkExec)\s*\(`)
)

// directEligible reports whether the direct path can run spec s from root,
// and when it cannot, why. env is the environment the suite runs with; goflags
// is the GOFLAGS it inherits; useSelect is -select.
func directEligible(s spec, root string, env []string, goflags string, useSelect bool) (*directMode, string) {
	switch {
	case s.Build != "":
		return nil, "the spec sets its own build command"
	case useSelect:
		return nil, "-select owns the suite command"
	case s.Schemata:
		return nil, "the spec opts into schemata"
	case strings.TrimSpace(goflags) != "":
		return nil, "GOFLAGS is set"
	}
	cmd, err := parseGoTest(s.Test)
	if err != nil {
		return nil, "the test command is not a plain go test the direct path models"
	}
	d := &directMode{pkgs: cmd.pkgs, env: env, pending: map[string]directPending{}}
	if cmd.run != "" {
		d.run = append(d.run, "-test.run="+cmd.run)
	}
	timeout := "10m0s" // go test's own default
	count := ""
	for _, f := range cmd.flags {
		name, val, hasVal := strings.Cut(f, "=")
		name = strings.TrimLeft(name, "-")
		switch name {
		case "count":
			count = val
		case "timeout":
			timeout = val
		case "race":
			d.compile = append(d.compile, f)
		case "v", "short", "failfast":
			if hasVal {
				d.run = append(d.run, "-test."+name+"="+val)
			} else {
				d.run = append(d.run, "-test."+name)
			}
		case "skip":
			d.run = append(d.run, "-test.skip="+val)
		default:
			return nil, fmt.Sprintf("go test flag %q is not modelled", f)
		}
	}
	if count != "" && count != "1" {
		return nil, "-count is not 1"
	}
	d.run = append(d.run, "-test.paniconexit0", "-test.timeout="+timeout, "-test.count=1")

	base, err := directBase(root)
	if err != nil {
		return nil, "cannot resolve the suite's root: " + err.Error()
	}
	list := exec.Command("go", append([]string{"list", "-f",
		`{{.ImportPath}}{{"\t"}}{{.Dir}}{{"\t"}}{{join .TestGoFiles ","}}{{"\t"}}{{join .XTestGoFiles ","}}`}, cmd.pkgs...)...)
	list.Env = env
	startIn(list, base)
	out, err := trackedOutput(list, false)
	if err != nil {
		return nil, "go list of the suite's packages failed"
	}
	names := map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\r\n"), "\n") {
		line = strings.TrimRight(line, "\r")
		parts := strings.Split(line, "\t")
		if len(parts) != 4 {
			return nil, "go list printed an unexpected line"
		}
		var files []string
		for _, p := range parts[2:] {
			if p != "" {
				files = append(files, strings.Split(p, ",")...)
			}
		}
		if len(files) == 0 {
			continue
		}
		for _, f := range files {
			src, err := os.ReadFile(filepath.Join(parts[1], f))
			if err != nil {
				return nil, "cannot read test file " + f
			}
			switch {
			case directTestMain.Match(src):
				return nil, "package " + parts[0] + " has a TestMain"
			case directReadsFiles.Match(src):
				return nil, "a test in " + parts[0] + " reads files or source from disk"
			case directSpawns.Match(src):
				return nil, "a test in " + parts[0] + " starts subprocesses"
			}
		}
		dir, err := filepath.EvalSymlinks(parts[1])
		if err != nil {
			return nil, "cannot resolve package directory of " + parts[0]
		}
		rel, err := filepath.Rel(base, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, "package " + parts[0] + " lies outside the suite's root"
		}
		bin := path.Base(parts[0]) + ".test"
		if prev, dup := names[bin]; dup {
			return nil, "packages " + prev + " and " + parts[0] + " share a test binary name"
		}
		names[bin] = parts[0]
		d.tests = append(d.tests, directPkg{rel: filepath.ToSlash(rel), bin: bin})
	}
	if len(d.tests) == 0 {
		return nil, "the suite names no package with tests"
	}
	return d, ""
}

// directBase is the physical directory the suite runs in.
func directBase(root string) (string, error) {
	base := root
	if base == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		base = wd
	}
	abs, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// wire puts the direct path behind h's command boundary. classic stays the
// build step for every mutant the one-shot compile does not cover, and the
// arbiter of could-not-mutate when that compile fails.
func (d *directMode) wire(h *Harness) {
	classic := h.Build
	h.Build = func(root string, m Mutation, timeout time.Duration) CommandResult {
		covered := d.covers(root, m)
		d.mu.Lock()
		d.pending[root] = directPending{m: m, covered: covered}
		d.mu.Unlock()
		if covered {
			return CommandResult{} // the suite's one compile proves it
		}
		return classic(root, m, timeout)
	}
	h.RunTest = func(root string, timeout time.Duration) CommandResult {
		d.mu.Lock()
		p, ok := d.pending[root]
		delete(d.pending, root)
		d.mu.Unlock()
		return d.runTest(root, timeout, ok && p.covered, p.m, classic)
	}
}

// covers reports whether m is a Go file in one of the suite's test packages.
func (d *directMode) covers(root string, m Mutation) bool {
	if !strings.HasSuffix(m.File, ".go") {
		return false
	}
	base, err := directBase(root)
	if err != nil {
		return false
	}
	p := resolve(root, m.File)
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(base, dir)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	for _, t := range d.tests {
		if t.rel == rel {
			return true
		}
	}
	return false
}

var errDirectNoCompile = errors.New("mutated package does not compile")

func (d *directMode) runTest(root string, timeout time.Duration, covered bool, m Mutation,
	classic func(string, Mutation, time.Duration) CommandResult) CommandResult {
	base, err := directBase(root)
	if err != nil {
		return CommandResult{Err: err}
	}
	out, err := os.MkdirTemp("", "muhar-direct-*")
	if err != nil {
		return CommandResult{Err: err}
	}
	defer func() { _ = os.RemoveAll(out) }()
	args := append([]string{"test", "-c", "-o", out + string(os.PathSeparator)}, d.compile...)
	built := runGoArgs(base, append(args, d.pkgs...), d.env, timeout)
	switch {
	case built.TimedOut:
		return CommandResult{Err: fmt.Errorf("direct: go test -c timed out after %s", timeout)}
	case built.Err != nil:
		return CommandResult{Err: fmt.Errorf("direct: go test -c: %w", built.Err)}
	case built.Failed && covered:
		proof := classic(root, m, timeout)
		switch {
		case proof.TimedOut:
			return CommandResult{Err: fmt.Errorf("direct: mutated package build timed out after %s", timeout)}
		case proof.Err != nil:
			return CommandResult{Err: fmt.Errorf("direct: mutated package build: %w", proof.Err)}
		case proof.Failed:
			return CommandResult{Err: errDirectNoCompile}
		}
		return CommandResult{Failed: true}
	case built.Failed:
		return CommandResult{Failed: true}
	}
	deadline := time.Now().Add(timeout)
	var res CommandResult
	for _, t := range d.tests {
		bin := filepath.Join(out, t.bin)
		if _, err := os.Stat(bin); err != nil {
			return CommandResult{Err: fmt.Errorf("direct: go test -c wrote no %s", t.bin)}
		}
		left := time.Until(deadline)
		if timeout > 0 && left <= 0 {
			return CommandResult{TimedOut: true}
		}
		if timeout <= 0 {
			left = 0
		}
		r := runBounded(filepath.Join(base, filepath.FromSlash(t.rel)), d.env, left, func(ctx context.Context) *exec.Cmd {
			return exec.CommandContext(ctx, bin, d.run...) //nolint:gosec // the binary go test -c just wrote
		})
		switch {
		case r.Err != nil:
			return r
		case r.TimedOut:
			return r
		case r.Failed:
			res.Failed = true
		}
	}
	return res
}
