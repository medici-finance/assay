package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// symlinkedDir returns a temporary directory in its resolved spelling and a
// symlink that reaches it.
func symlinkedDir(t *testing.T) (resolved, link string) {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(resolved, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	return resolved, link
}

func useBuiltLint(t *testing.T) {
	t.Helper()
	bin := sharedStatusgenBinary(t)
	old := diffLintExeFn
	t.Cleanup(func() { diffLintExeFn = old })
	diffLintExeFn = func() (string, error) { return bin, nil }
	resetNoticeReportState(t)
}

// useStubLint makes the inner lint a shell script with the given body.
func useStubLint(t *testing.T, body string) {
	t.Helper()
	stub := filepath.Join(t.TempDir(), "lint")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := diffLintExeFn
	t.Cleanup(func() { diffLintExeFn = old })
	diffLintExeFn = func() (string, error) { return stub, nil }
}

const deadLinkBoard = "---\nstream: demo\nstatus: active\npriority: P2\ntrack: platform\n---\n\n# demo\n\n" +
	"| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|-------|------|--------|--------|----------|----------|\n" +
	"| 03 | [Gone](./brief-03-gone.md) | 0 | S | todo | — | — |\n"

// unreadableBoard is a stream README statusgen cannot load.
const unreadableBoard = "---\nstream: [\n---\n\n# demo\n"

// twoCommitRepo commits base, points origin/main at it, then commits head.
func twoCommitRepo(t *testing.T, repo string, base, head map[string]string) {
	t.Helper()
	dhWrite(t, repo, base)
	gitRun(t, repo, "init", "-q")
	standingCommit(t, repo, "base")
	gitRun(t, repo, "update-ref", remoteMainRef, "HEAD")
	dhWrite(t, repo, head)
	standingCommit(t, repo, "head")
}

// A symlinked --root demotes a base-side problem exactly as the resolved
// spelling does, with the temporary base worktree behind a symlink too.
//
// regression: #9510
func TestDiffBaseSymlinkedRoot(t *testing.T) {
	useBuiltLint(t)
	for name, sub := range map[string]string{"top": "", "subdir": "product"} {
		t.Run(name, func(t *testing.T) {
			repo, link := symlinkedDir(t)
			_, tmp := symlinkedDir(t)
			board := filepath.ToSlash(filepath.Join(sub, "docs/streams/demo/README.md"))
			twoCommitRepo(t, repo, map[string]string{board: deadLinkBoard}, map[string]string{"change.txt": "x\n"})
			t.Setenv("TMPDIR", tmp)
			for spelling, root := range map[string]string{"resolved": repo, "symlinked": link} {
				res, err := runDiffLintOne(diffLintProductionConfig(filepath.Join(root, sub), remoteMainRef, nil, "", ""))
				if err != nil {
					t.Fatalf("%s: %v", spelling, err)
				}
				if res.couldNotCheck != "" || len(res.introduced) != 0 || len(res.demoted) != 1 {
					t.Errorf("%s root: could-not-check=%q introduced=%q demoted=%q, want the one base problem demoted",
						spelling, res.couldNotCheck, res.introduced, res.demoted)
				}
			}
		})
	}
}

// Both comparisons key a line the same whichever spelling of the tree root it
// carries.
//
// regression: #9510
func TestNormalizeSymlinkedRoot(t *testing.T) {
	resolved, link := symlinkedDir(t)
	for _, c := range []struct{ root, spelled string }{
		{resolved, resolved}, {link, link}, {link, resolved},
	} {
		line := c.spelled + "/docs/x.md: bad"
		if got := normalizeDiffProblem("PROBLEM: "+line, c.root); got != "docs/x.md: bad" {
			t.Errorf("problem, root %s, line %s: key %q", c.root, line, got)
		}
		if got := relativizeNoticeLine(line, c.root); got != "docs/x.md: bad" {
			t.Errorf("notice, root %s, line %s: %q", c.root, line, got)
		}
	}
}

// A tree the inner lint could not load stops the run as could-not-check; no
// base-vs-head comparison is printed.
//
// regression: #9510
func TestDiffBaseUnreadableTree(t *testing.T) {
	useBuiltLint(t)
	const board = "docs/streams/demo/README.md"
	for _, c := range []struct{ tree, base, head string }{
		{"base", unreadableBoard, deadLinkBoard},
		{"head", deadLinkBoard, unreadableBoard},
	} {
		t.Run(c.tree, func(t *testing.T) {
			repo := t.TempDir()
			twoCommitRepo(t, repo, map[string]string{board: c.base}, map[string]string{board: c.head})
			var exit int
			stdout, stderr := captureBoth(t, func() {
				exit = runDiffLintRoots([]string{repo}, remoteMainRef, nil, "", "")
			})
			if exit != 1 || !strings.Contains(stdout, "could not be linted") {
				t.Errorf("exit=%d stdout=%q, want a run that stopped", exit, stdout)
			}
			if !strings.Contains(stderr, "could-not-check: "+c.tree+" lint of ") {
				t.Errorf("stderr does not name the %s tree it could not read:\n%s", c.tree, stderr)
			}
			if strings.Contains(stderr, "diff-lint:") {
				t.Errorf("a comparison was printed over a tree that was not read:\n%s", stderr)
			}
		})
	}
}

// An inner run counts only when its verdict, exit status and PROBLEM lines
// agree.
//
// regression: #9510
func TestInnerLintMustComplete(t *testing.T) {
	for name, c := range map[string]struct {
		body     string
		problems int // -1 => the run did not complete
	}{
		"pass":             {`echo 'NOTICE: n'; echo 'LINT: PASS'`, 0},
		"fail":             {`echo 'PROBLEM: a' >&2; echo 'LINT: FAIL 1 problem(s)'; exit 1`, 1},
		"no_verdict":       {`echo 'NOTICE: n'`, -1},
		"cut_short":        {`echo 'PROBLEM: a'; exit 1`, -1},
		"count_no_lines":   {`echo 'statusgen: unreadable' >&2; echo 'LINT: FAIL 1 problem(s)'; exit 1`, -1},
		"stopped":          {`echo 'PROBLEM: a'; echo "` + runStoppedLine + `"; echo 'LINT: FAIL 1 problem(s)'; exit 1`, -1},
		"count_over_lines": {`echo 'PROBLEM: a'; echo 'LINT: FAIL 2 problem(s)'; exit 1`, -1},
		"pass_nonzero":     {`echo 'LINT: PASS'; exit 1`, -1},
		"refused":          {`echo 'LINT: REFUSED configuration'; exit 5`, -1},
		"killed":           {`echo 'LINT: PASS'; kill -9 $$`, -1},
	} {
		t.Run(name, func(t *testing.T) {
			useStubLint(t, c.body)
			exe, _ := diffLintExeFn()
			if _, err := productionLintRunner(t.TempDir(), exe); (err != nil) != (c.problems < 0) {
				t.Errorf("lint-audit runner: err=%v", err)
			}
			problems, _, err := productionDiffLintRunner(t.TempDir(), nil, "", "", recordBaseUnresolved, false)
			switch {
			case c.problems < 0 && (err == nil || !strings.Contains(err.Error(), "did not complete")):
				t.Errorf("err=%v problems=%q, want an incomplete-run error", err, problems)
			case c.problems >= 0 && (err != nil || len(problems) != c.problems):
				t.Errorf("err=%v problems=%q, want %d problem(s)", err, problems, c.problems)
			}
		})
	}
}

// Every inner `--lint` this package runs is read through collectInnerLint, so a
// new caller cannot take an unfinished run for a clean tree.
//
// regression: #9510
func TestInnerLintOneCollector(t *testing.T) {
	// scan returns the functions that run a `--lint` process: all of them, and
	// those that do not hand it to collectInnerLint.
	scan := func(name string, src any) (all, loose []string) {
		f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var lint, runs, collects bool
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.BasicLit:
					lint = lint || x.Value == `"--lint"`
				case *ast.SelectorExpr:
					pkg, ok := x.X.(*ast.Ident)
					runs = runs || ok && pkg.Name == "exec" && strings.HasPrefix(x.Sel.Name, "Command")
				case *ast.Ident:
					collects = collects || x.Name == "collectInnerLint"
				}
				return true
			})
			if lint && runs {
				all = append(all, name+":"+fn.Name.Name)
				if !collects {
					loose = append(loose, name+":"+fn.Name.Name)
				}
			}
		}
		return all, loose
	}

	// Positive control: the matcher flags a planted reader.
	_, planted := scan("planted.go", `package p
func planted(exe string) { out, _ := exec.Command(exe, "--lint").CombinedOutput(); _ = out }`)
	if !slices.Equal(planted, []string{"planted.go:planted"}) {
		t.Fatalf("the matcher no longer flags a planted reader: %q", planted)
	}

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var all, loose []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		a, l := scan(file, nil)
		all, loose = append(all, a...), append(loose, l...)
	}
	if len(all) < 2 {
		t.Errorf("found %q; the two known inner-lint callers should both match", all)
	}
	if len(loose) > 0 {
		t.Errorf("these read an inner --lint without collectInnerLint: %q", loose)
	}
}

// A stream directory whose name carries a newline and a PROBLEM: line cannot
// make a stopped lint look like a completed one: the head is not read, so the
// run stops, whatever lines the name adds to the output.
//
// regression: #9510
func TestDiffBaseLineInjection(t *testing.T) {
	useBuiltLint(t)
	const board = "docs/streams/demo/README.md"
	base := map[string]string{board: strings.Replace(deadLinkBoard, "priority: P2", "priority: P9", 1)}
	const known = `PROBLEM: demo: invalid priority "P9"`
	for name, dir := range map[string]string{
		"plain":           "zz",
		"problem":         "zz\n" + known + "\nq",
		"problem+verdict": "zz\n" + known + "\nLINT: FAIL 1 problem(s)\nq",
		"pass verdict":    "zz\nLINT: PASS\nq",
	} {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			twoCommitRepo(t, repo, base, map[string]string{"docs/streams/" + dir + "/note.txt": "x\n"})
			var exit int
			stdout, stderr := captureBoth(t, func() {
				exit = runDiffLintRoots([]string{repo}, remoteMainRef, nil, "", "")
			})
			if exit != 1 || !strings.Contains(stdout, "could not be linted") ||
				!strings.Contains(stderr, "could-not-check: head lint of ") {
				t.Errorf("exit=%d stdout=%q, want a run stopped on the unread head; stderr:\n%s", exit, stdout, stderr)
			}
		})
	}
}

// Every stop before the checks prints runStoppedLine as a line of its own; a
// run that reaches the checks never does.
//
// regression: #9510
func TestRunStoppedLine(t *testing.T) {
	const board = "docs/streams/demo/README.md"
	for name, c := range map[string]struct {
		files   map[string]string
		budget  []string
		stopped bool
	}{
		"unreadable board": {map[string]string{board: unreadableBoard}, nil, true},
		"budget error":     {map[string]string{board: deadLinkBoard, "big/x": "x\n"}, []string{"big=5"}, true},
		"red board":        {map[string]string{board: deadLinkBoard}, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dhWrite(t, root, c.files)
			var exit int
			_, stderr := captureBoth(t, func() { exit = run(root, "lint", c.budget, nil, "") })
			if got := slices.Contains(strings.Split(stderr, "\n"), runStoppedLine); exit != 1 || got != c.stopped {
				t.Errorf("exit=%d stopped line printed=%v, want exit 1 and %v; stderr:\n%s", exit, got, c.stopped, stderr)
			}
		})
	}
}
