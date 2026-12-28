package brief

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// Each kind of name that a rule goes by, and names that are only like one.
func TestNamesThatRulesGoBy(t *testing.T) {
	for what, c := range map[string]struct {
		re      *regexp.Regexp
		yes, no string
	}{
		"judges": {judgeName, "Makefile gnumakefile a/Makefile makefile.inc a/justfile taskfile.yml Taskfile.yaml a.sh b.bash c.zsh d.bats e.py f.js g.mjs h.cjs i.ts j.pl k.rb l.ps1 m.mk n.cmake o.awk p.sed q.jq r.lua s.php t.tcl run a/run",
			"makefile.d/x.txt a.go a.txt a.shx a.pyc .hidden a/.hidden a.sh/b.txt xmakefile.inc xtaskfile.yml Taskfile.yml.md"},
		"tests": {testName, "test/a tests/a a/tests/b a/testing/b testlib/b x/__tests__/a spec/a specs/a a_test.go a.test.js a.spec.ts test_a a/test_b.py",
			"contest/a a_tests.go atest_b.py a.testing.js latest_a.py respec/a my.special.js test a_test.d/b.txt a.test.d/b test_a/b.txt"},
		"new tests": {aTest, "a_test.go b/a_test.py a.test.js a.spec.ts test_a b/test_b.py", "test/a tests/a.go latest_a.py a_testing.go contest.go a_test/b.go a_test.d/b a.test.d/b test_a/b"},
		"source":    {source, "a.go a.rs a.c a.h a.cc a.cpp a.hpp a.java a.kt a.swift a.cs a.scala a.md", "a.py a.go.txt ago a.html a.sh a.ccc"},
		"modules":   {modules, "a.py a.js a.mjs a.cjs a.ts a.rb a.pl a.lua a.php A.PY", "a.pyc apy a.go a.js.txt a.jsx"},
		"programs":  {programs, "a.go a.py a.js a.mjs a.cjs a.jsx a.ts a.tsx a.sh a.bash a.bats a.rb a.rs a.c a.cc a.cpp a.h a.hpp a.java a.kt a.swift a.cs a.scala a.php a.pl a.lua a.ps1 a.sql", "a.md a.txt a.yaml a.json ago a.go.txt"},
		"lists": {lists, ".trivyignore ignore.txt a/ignore a/x-ignore.yml allow.txt allowlist allowed.txt deny.txt denylist.txt skip.txt skips.txt skipped.txt skiplist.txt baseline.json lint-baselines.txt known.txt known-failures.json " +
			"exclude.txt a.excluded.txt exception.txt exceptions.yaml exempt.txt exemptions.txt waiver.txt waivers.csv suppress.txt suppressions.tsv expected.txt expected-output.jsonl golden.txt cases.toml test_cases.lst quarantine.list quarantined.yml",
			"showcases.txt unknown.txt a/cases/b.txt cases.go golden.png skipper.txt allowance.txt knowledge.txt ignore.md a.txt"},
		"switches": {switches, ".gitattributes .gitignore pytest.ini .pytest.ini pytest.toml conftest.py tox.ini setup.cfg pyproject.toml .coveragerc mypy.ini .mypy.ini ruff.toml .ruff.toml .flake8 pylintrc .pylintrc package.json " +
			".prettierignore .trivyignore .semgrepignore .markdownlintignore .stylelintignore .markdownlint.json .markdownlint-cli2.yaml .semgrep.yml .hadolint.yaml .hadolint.yml biome.json biome.jsonc " +
			"jest.config.js vitest.config.ts vite.config.ts playwright.config.ts cypress.config.js karma.conf.js ava.config.js eslint.config.js vitest.workspace.ts .mocharc.yml .eslintrc .jestrc .nycrc.json .eslintignore " +
			".golangci.yml .golangci.yaml golangci.toml .golangci.json .shellcheckrc .gitleaks.toml .gitleaksignore .yamllint .yamllint.yml",
			"a.gitignore my.gitattributes prettierignore biome.js jest.setup.js jest.config a.jest.config.js xpackage.json package.json.md .golangci.txt .shellcheckrc.md .eslintignore.txt hadolint.md"},
	} {
		for _, n := range strings.Fields(c.yes) {
			if !c.re.MatchString(n) || !c.re.MatchString("dir/"+n) {
				t.Errorf("%s: %s is none", what, n)
			}
		}
		for _, n := range strings.Fields(c.no) {
			if c.re.MatchString(n) || c.re.MatchString("dir/"+n) {
				t.Errorf("%s: %s is one", what, n)
			}
		}
	}
}

// Each command that only looks, alone and not as the beginning of another word, and what of a program that can do more is only a look.
func TestCommandsThatOnlyLook(t *testing.T) {
	for _, r := range readers {
		if !onlyLooks(r+" a") || onlyLooks(r+"x a") {
			t.Error(r)
		}
	}
	for _, p := range prefixes {
		if !onlyLooks(p+" cat a") || onlyLooks(p+" ./run") {
			t.Error(p)
		}
	}
	for run, want := range map[string]bool{
		"go build .": true, "go vet .": true, "go list .": true, "go fmt .": true, "go mod tidy": true, "go version": true, "go env": true, "go -C a vet .": true, "go": false, "go generate": false, "go tool x": false, "go -C vet run .": false, "go builder": false,
		"git ls-files": true, "git ls-tree HEAD": true, "git diff": true, "git show": true, "git log": true, "git grep x": true, "git status": true, "git cat-file -e x": true, "git rev-parse x": true, "git rev-list x": true, "git merge-base a b": true,
		"git -C a -c b=c --no-pager log": true, "git clone x": false, "git x log": false, "git shower": false,
		"python -m py_compile a": true, "python -m compileall a": true, "python3 -m compileall a": true, "python3 -m py_compile a": true, "python3 -m pytest": false, "python3 a.py -m py_compile": false, "python a.py -m compileall": false,
		"node --check a": true, "node -c a": true, "node a --check b": false, "node --checked a": false, "bash -n a": true, "bash a -n b": false, "sh -n a": true, "sh a -n b": false,
		"cargo check": true, "cargo build": true, "cargo fmt": true, "cargo clippy": true, "cargo test": false, "cargo x check": false, "cargo checks": false,
		"for f in *.go; do cat $f; done": true, "for f in *.go; do ./run $f; done": false, "case x in a) cat b;; esac": true,
		"find . -name x": true, "find . -exec ./run {} +": false, "grep -e -exec a": true, "xargs": true, "ls | xargs -0 -n1 cat": true, "ls | xargs -0 ./run": false, "A=1": true, "A=1 B+=2 cat a": true, "A=1 ./run": false, "a-b=1 cat": false,
		"": false, "  \n": false, "# only words": false, "cat a # ; ./run": true, "cat a#b; ./run": false, `cat ""`: true, `"" cat`: false, `cat 'a; ./run'`: true, `cat 'a'; ./run`: false, `cat a\; ./run`: true, "cat a \\\n b": true, "cat a \\\n b; ./run": false,
		"cat a &\n./run": false, "cat a && ./run": false, "cat a 2>&1": true, "cat a &>b": true, "(cat a; ./run)": false, "(cat a)": true, "cat $((1+2))": true, "cat $(cat b; (cat c))": true, "cat $(cat b; (./run))": false, `cat "$(./run)"`: false,
		`cat $(echo \); ./run)`: false, `cat $(echo \)) b`: true, "cat `./run`": false, "cat `cat b` c": true, "cat $(./run": false, `cat "a \" ; ./run"`: true, `cat "it's"; ./run`: false, "cat a\t./run": true,
	} {
		if got := onlyLooks(run); got != want {
			t.Errorf("%q: %v", run, got)
		}
	}
	if got := commands(`A=1 x 'b c'd "" "$(y z)" > f`); !slices.EqualFunc(got, [][]string{{"y", "z"}, {"A=1", "x", "b cd", "", "$()", ">", "f"}}, slices.Equal) {
		t.Errorf("%q", got)
	}
}

// What a failed run says in each kind of tool, and how a command hides its exit.
func TestPatternsThatTakeAFailure(t *testing.T) {
	c := func(run, re string) api.Check {
		return api.Check{Run: run, Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}, {Kind: "output", Op: "regex", Value: re}}}
	}
	for i := range failures {
		re := "^(" + regexp.QuoteMeta(failures[i]) + "|" + regexp.QuoteMeta(passes[i%len(passes)]) + ")$"
		for _, run := range []string{"x || y", "x; y", "x\ny"} {
			if !takesFailure(c(run, re)) {
				t.Errorf("%q: %s", run, re)
			}
		}
		if takesFailure(c("x && y", re)) || takesFailure(c("x; y", regexp.QuoteMeta(failures[i])+"$")) {
			t.Errorf("no exit is hidden, or only a failure is wanted: %s", re)
		}
	}
	for i := range passes {
		if !takesFailure(c("x; y", "^(FAIL|"+regexp.QuoteMeta(passes[i])+")$")) {
			t.Error(passes[i])
		}
	}
	if takesFailure(c("x; y", "(")) || takesFailure(api.Check{Run: "x; y"}) {
		t.Error("nothing is known about these")
	}
}
