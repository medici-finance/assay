package brief

import (
	"regexp"
	"strings"
	"testing"
)

// Each kind of name that a rule goes by, and names that are only like one.
func TestNamesThatRulesGoBy(t *testing.T) {
	for what, c := range map[string]struct {
		re      *regexp.Regexp
		yes, no string
	}{
		"judges": {judgeName, "Makefile gnumakefile a/Makefile makefile.inc a/justfile taskfile.yml Taskfile.yaml a.sh b.bash c.zsh d.bats e.py f.js g.mjs h.cjs i.ts j.pl k.rb l.ps1 m.mk n.cmake o.awk p.sed q.jq r.lua s.php t.tcl run a/run",
			"makefile.d/x.txt a.go a.txt a.shx a.pyc .hidden a/.hidden a.sh/b.txt xmakefile.inc xtaskfile.yml Taskfile.yml.md"},
		"like a test": {likeTest, "test.sh tests.py check.sh run-checks.sh a_check.py verify validate.js lint.sh ci.sh ci-run.sh assert_equal.py",
			"contest.sh checkout.sh decide.py city.py unverify.sh latest.py"},
		"tests": {testName, "test/a tests/a a/tests/b a/testing/b testlib/b x/__tests__/a spec/a specs/a a_test.go a.test.js a.spec.ts test_a a/test_b.py",
			"contest/a a_tests.go atest_b.py a.testing.js latest_a.py respec/a my.special.js test a_test.d/b.txt a.test.d/b test_a/b.txt"},
		"new tests": {aTest, "a_test.go b/a_test.py a.test.js a.spec.ts test_a b/test_b.py", "test/a tests/a.go latest_a.py a_testing.go contest.go a_test/b.go a_test.d/b a.test.d/b test_a/b"},
		"source":    {source, "a.go a.rs a.c a.h a.cc a.cpp a.hpp a.java a.kt a.swift a.cs a.scala a.md", "a.py a.go.txt ago a.html a.sh a.ccc"},
		"programs":  {programs, "a.go a.py a.js a.mjs a.cjs a.jsx a.ts a.tsx a.sh a.bash a.bats a.rb a.rs a.c a.cc a.cpp a.h a.hpp a.java a.kt a.swift a.cs a.scala a.php a.pl a.lua a.ps1 a.sql a.awk a.mts a.cts", "a.md a.txt a.yaml a.json ago a.go.txt"},
		"lists": {lists, ".trivyignore ignore.txt a/ignore a/x-ignore.yml allow.txt allowlist allowed.txt deny.txt denylist.txt skip.txt skips.txt skipped.txt skiplist.txt baseline.json lint-baselines.txt known.txt known-failures.json " +
			"exclude.txt a.excluded.txt exception.txt exceptions.yaml exempt.txt exemptions.txt waiver.txt waivers.csv suppress.txt suppressions.tsv expected.txt expected-output.jsonl golden.txt a.snap cases.toml test_cases.lst quarantine.list quarantined.yml",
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
