package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// forgeStubLint is an inner `--lint` stand-in. Without --acceptance-forge it
// reports both acceptance transitions could-not-check, as the real lint does.
// With it, the approved transition (s/1) passes and the unapproved one (s/2)
// fails on the recorded approval.
const forgeStubLint = `#!/bin/sh
case " $* " in
*" --acceptance-forge "*)
  echo "PROBLEM: s/2: protected table: acceptance transition: human approval could not be corroborated: no approval"
  n=1 ;;
*)
  echo "PROBLEM: s/1: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
  echo "PROBLEM: s/2: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
  n=2 ;;
esac
printf 'NOTICE: args %s\n' "$*"
echo "LINT: FAIL $n problem(s)"
exit 1
`

func withForgeStub(t *testing.T, forge bool) {
	t.Helper()
	stub := filepath.Join(t.TempDir(), "lint")
	if err := os.WriteFile(stub, []byte(forgeStubLint), 0o755); err != nil {
		t.Fatal(err)
	}
	oldExe, oldForge := diffLintExeFn, transitionForge
	t.Cleanup(func() { diffLintExeFn, transitionForge = oldExe, oldForge })
	diffLintExeFn = func() (string, error) { return stub, nil }
	transitionForge = forge
}

// Both inner runs carry --acceptance-forge exactly when the parent has it.
//
// regression: #7267
func TestDiffLintForwardsForge(t *testing.T) {
	for _, forge := range []bool{false, true} {
		withForgeStub(t, forge)
		cfg := diffLintProductionConfig(t.TempDir(), "refs/remotes/origin/main", nil, "", "")
		for name, run := range map[string]func(string, []string, string, string) ([]string, []string, error){
			"head": cfg.lintRunner, "base": cfg.baseLintRunner,
		} {
			_, notices, err := run(t.TempDir(), nil, "", "")
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Contains(strings.Join(notices, "\n"), "--acceptance-forge")
			if got != forge {
				t.Errorf("parent forge=%v: %s inner run carries --acceptance-forge=%v (%q)", forge, name, got, notices)
			}
		}
	}
}

// The issue's case: a run whose base resolves to HEAD (as on main) is a full
// lint. With the opt-in it reaches the whole-tree verdict: the approved
// transition passes and the unapproved one still fails. Without it both stay
// could-not-check, as before.
//
// regression: #7267
func TestDiffLintForgeVerdict(t *testing.T) {
	root, _ := standingRepo(t, "todo")
	want := map[bool][]string{
		true: {"s/2: protected table: acceptance transition: human approval could not be corroborated: no approval"},
		false: {
			"s/1: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required",
			"s/2: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required",
		},
	}
	for _, forge := range []bool{true, false} {
		withForgeStub(t, forge)
		res, err := runDiffLintOne(diffLintProductionConfig(root, "HEAD", nil, "", ""))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range res.introduced {
			got = append(got, stripProblemPrefix(p))
		}
		slices.Sort(got)
		if !slices.Equal(got, want[forge]) {
			t.Errorf("forge=%v: problems %q, want %q", forge, got, want[forge])
		}
	}
}
