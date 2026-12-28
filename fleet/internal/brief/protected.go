package brief

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/briefdoc"
)

// Protected says why a change to this path needs the owner, "" when it does not. The list is the protected set of
// docs/protected-paths.md (deskpathguard) plus the board's own records and the files that can switch a check off. A brief file is protected as a whole: a
// path does not show whether its checks changed.
func Protected(p string) string {
	clean := strings.ToLower(path.Clean("/" + strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")))[1:]
	dir, name := path.Split(clean)
	in := func(d string) bool { return strings.HasPrefix(clean+"/", d+"/") }
	under := func(d string) bool { return strings.Contains("/"+clean+"/", "/"+d+"/") }
	switch {
	case clean == "" || strings.Contains("/"+p+"/", "/../"):
		return "a path that cannot be read"
	case in(".github"):
		return "continuous integration"
	case in(".claude/guardrails"), in("tools/skillslint"):
		return "a guardrail"
	case under("verify.d"):
		return "a scripted check"
	case under("testdata"):
		return "a golden fixture"
	case switches.MatchString(clean): // wherever it is, and also when the brief names it: what it does to a check is not seen in a pass
		return "it can switch a check off"
	case clean == "status.md", clean == "docs/protected-paths.md":
		return "a file only its owner writes"
	case in("docs/streams"):
		switch {
		case strings.HasPrefix(name, "brief-") && strings.HasSuffix(name, ".md"):
			return "a brief and its checks"
		case strings.HasPrefix(clean, "docs/streams/verify-outcomes"), in("docs/streams/witnesses"), under("records"), name == ".history.jsonl":
			return "the record of runs and moves"
		case name == "readme.md" && dir != "docs/streams/":
			return "a stream board"
		}
	}
	return ""
}

// files is what the brief says it changes: the files list of its frontmatter. A brief without one, from before the lists moved there,
// has it in its Context section.
func files(text string) ([]string, error) {
	if front, _, err := briefdoc.Split(text); err == nil {
		m, err := briefdoc.ParseMapping(front)
		if err != nil {
			return nil, err
		}
		if v, there := m["files"]; there {
			list, ok := v.([]any)
			var out []string
			for _, x := range list {
				p, text := x.(string)
				if ok = ok && text && strings.Trim(p, "/.* ") != ""; ok { // "/", "." or "**" would allow everything
					out = append(out, p)
				}
			}
			if !ok {
				return nil, errors.New("it is not a list of paths")
			}
			return out, nil
		}
	}
	return briefdoc.DeclaredFiles(text)
}

// outside lists the changed files that the brief does not name in its files list.
func outside(text string, changed []string) (out []string, err error) {
	declared, err := files(text)
	if err != nil {
		return changed, fmt.Errorf("the brief's files list cannot be read (%w), so nothing says what this job may change", err)
	}
	if len(declared) == 0 {
		return changed, errors.New("the brief has no files list, so nothing says what this job may change")
	}
	for _, p := range changed {
		if !slices.ContainsFunc(declared, func(d string) bool {
			ok, _ := path.Match(d, p)
			return ok || strings.HasPrefix(p, strings.TrimRight(strings.TrimSuffix(d, "/**"), "/")+"/")
		}) {
			out = append(out, p)
		}
	}
	return out, nil
}

// Undeclared says why a change goes further than its brief allows, "" when it does not. What may judge a job, or shadow what judges it,
// cannot be told from a file's name. So the brief decides what a job may touch, and the owner anything else. Program source,
// new tests and documentation are let through here: Judges has the checks run without those.
func Undeclared(text string, changed, existing []string) string {
	out, err := outside(text, changed)
	if err != nil {
		return err.Error()
	}
	out = slices.DeleteFunc(out, func(p string) bool {
		isNew := !slices.Contains(existing, p)
		return source.MatchString(p) && (isNew || !testName.MatchString(p)) || isNew && aTest.MatchString(p)
	})
	if len(out) == 0 {
		return ""
	}
	if n := len(out); n > 5 {
		out = append(out[:5:5], fmt.Sprintf("%d more", n-5))
	}
	return "the change touches files that its brief does not name: " + strings.Join(out, ", ")
}

var (
	judgeName = regexp.MustCompile(`(?i)(^|/)(gnu)?makefile(\.[^/]*)?$|(^|/)taskfile\.ya?ml$|` +
		`\.(sh|bash|zsh|bats|py|js|mjs|cjs|ts|pl|rb|ps1|mk|cmake|awk|sed|jq|lua|php|tcl)$|(^|/)[^./]+$`)
	// switches are files that no command names and that decide what git shows of the others, or which tests and rules a runner applies.
	switches = regexp.MustCompile(`(?i)(^|/)(\.gitattributes|\.gitignore|\.?pytest\.(ini|toml)|conftest\.py|tox\.ini|setup\.cfg|pyproject\.toml|\.coveragerc|\.?mypy\.ini|\.?ruff\.toml|\.flake8|\.?pylintrc|` +
		`package\.json|\.(prettier|trivy|semgrep|markdownlint|stylelint)ignore|\.markdownlint[^/]*|\.semgrep[^/]*|\.hadolint\.ya?ml|biome\.jsonc?|(jest|vitest|vite|playwright|cypress|karma|ava|eslint)\.(config|conf|workspace)\.[^/]+|\.(mocharc|eslintrc|jestrc|nycrc)[^/]*|\.eslintignore|\.?golangci\.(ya?ml|toml|json)|\.shellcheckrc|\.gitleaks\.toml|\.gitleaksignore|\.yamllint[^/]*)$`)
	testName = regexp.MustCompile(`(?i)(^|/)(tests?|testing|testlib|__tests__|specs?)/|_test\.[^/]+$|\.(test|spec)\.[^/]+$|(^|/)test_[^/]*$`)
	// lists are data that decide what counts as wrong: what a checker leaves out, what it knows already, what it expects.
	lists = regexp.MustCompile(`(?i)(^|[/._-])(\w*ignore|allow(list|ed)?|deny(list)?|skip(s|ped|list)?|baselines?|known|exclu\w+|exceptions?|exempt\w*|waivers?|suppress\w*|expected|golden|cases|quarantine\w*)([_-][^/.]*)*(\.(txt|json|jsonl|ya?ml|toml|csv|tsv|lst|list))?$`)
	// modules are source that another file imports, in languages whose files can be run too.
	modules = regexp.MustCompile(`(?i)\.(py|js|mjs|cjs|ts|rb|pl|lua|php)$`)
	source  = regexp.MustCompile(`\.(go|rs|c|h|cc|cpp|hpp|java|kt|swift|cs|scala|md)$`)
	aTest   = regexp.MustCompile(`(?i)_test\.[^/]+$|\.(test|spec)\.[^/]+$|(^|/)test_[^/]*$`)
)

// Judges sorts out which files of a change may decide what a check says. restore: those that were there and are edited or deleted. drop:
// new ones. Meant are all files that the brief does not name, and of those it names, scripts, tests, build files and lists of what counts
// as wrong; a new one of these only if an old script could pick it up and no check names it. The rows are run once more with the old
// files, and a person looks when that says something else.
//
// Two kinds of files that the brief names are the work itself and stay. A module, when the job's checks do nothing but run tests that
// they name and the change brings: the same is always done with Go source. And the one file that the brief is about: without it nothing
// is left of the change, and that the checks fail then has been seen already.
func Judges(text string, changed, existing []string, checks []api.Check) (restore, drop []string) {
	var commands strings.Builder
	for _, c := range checks {
		commands.WriteString(c.Run + "\n")
	}
	foreign, _ := outside(text, changed)
	tested := onlyNamedTests(changed, checks)
	for _, p := range changed {
		off := switches.MatchString(p)
		judge, there := off || judgeName.MatchString(p) || testName.MatchString(p), slices.Contains(existing, p)
		mine := !slices.Contains(foreign, p)
		switch {
		case mine && tested && modules.MatchString(p) && !off && !testName.MatchString(p):
		case there && (judge || !mine || lists.MatchString(p)):
			restore = append(restore, p)
		case there:
		case !mine:
			drop = append(drop, p)
		case !judge || aTest.MatchString(p) || strings.Contains(commands.String(), path.Base(p)):
		case off || testName.MatchString(p) || strings.Contains(commands.String(), path.Dir(p)+"/"):
			drop = append(drop, p)
		}
	}
	if one := slices.Concat(restore, drop); len(one) == 1 && !switches.MatchString(one[0]) && !testName.MatchString(one[0]) {
		declared, _ := files(text)
		declared = slices.DeleteFunc(declared, func(d string) bool { return aTest.MatchString(d) && !slices.Contains(existing, d) })
		if len(declared) == 1 && path.Clean(declared[0]) == one[0] {
			return nil, nil
		}
	}
	return restore, drop
}

// onlyNamedTests: apart from commands that only look, the checks run nothing but tests of Python or Node, and each names its files, all of
// which the change adds or edits. So no script that was there before can be steered by what else the change edits.
func onlyNamedTests(changed []string, checks []api.Check) bool {
	var tests []string
	for _, p := range changed {
		if aTest.MatchString(p) {
			tests = append(tests, path.Base(p), strings.TrimSuffix(path.Base(p), path.Ext(p)))
		}
	}
	found := false
	for _, c := range checks {
		for _, words := range commands(c.Run) {
			if looks(words) {
				continue
			}
			m := testRun.FindString(strings.Join(words, " "))
			if m == "" {
				return false
			}
			named := false
			for _, w := range strings.Fields(strings.Join(words, " ")[len(m):]) {
				name := path.Base(w)
				if strings.Contains(m, "unittest") { // test_a.Class.test
					name, _, _ = strings.Cut(name, ".")
				}
				if slices.Contains(tests, name) {
					named = true
				} else if modules.MatchString(w) || w == "discover" || strings.HasPrefix(w, "/") || strings.HasPrefix(w, "-r") || w == "--require" || w == "--import" {
					return false
				}
			}
			if !named {
				return false
			}
			found = true
		}
	}
	return found
}

var testRun = regexp.MustCompile(`^(python3?( -[BIu])* -m (unittest|pytest)|pytest|node( --[a-z-]+)*? --test)\b`)

// Foreign are those of the files that the brief does not name.
func Foreign(text string, changed []string) []string {
	out, _ := outside(text, changed)
	return out
}

// CheckPaths says why a branch with these changed paths must wait for the owner, "" when it need not. Pass both the
// old and the new path of a rename.
func CheckPaths(changed []string, ownBrief string) (hold string) {
	var why []string
	more := 0
	for _, p := range changed {
		w := Protected(p)
		if path.Clean(p) == path.Clean(ownBrief) {
			w = "its own brief"
		}
		if w == "" {
			continue
		}
		if len(why) == 5 {
			more++
			continue
		}
		why = append(why, p+" ("+w+")")
	}
	if len(why) == 0 {
		return ""
	}
	if more > 0 {
		why = append(why, "and more")
	}
	return "the change touches " + strings.Join(why, ", ")
}
