package brief

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/deskcore/riskpath"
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
	case in(".github"), in(".gitlab"), in(".gitea"), in(".forgejo"), in(".circleci"), in(".buildkite"), in("ci/staged-workflows"), otherCI.MatchString(clean):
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
	return unnamed + Names(out)
}

var (
	judgeName = regexp.MustCompile(`(?i)(^|/)(gnu)?makefile(\.[^/]*)?$|(^|/)taskfile\.ya?ml$|` +
		`\.(sh|bash|zsh|bats|py|js|mjs|cjs|ts|pl|rb|ps1|mk|cmake|awk|sed|jq|lua|php|tcl)$|(^|/)[^./]+$`)
	// switches are files that no command names and that decide what git shows of the others, or which tests and rules a runner applies.
	switches = regexp.MustCompile(`(?i)(^|/)(\.gitattributes|\.gitignore|\.?pytest\.(ini|toml)|conftest\.py|tox\.ini|setup\.cfg|pyproject\.toml|\.coveragerc|\.?mypy\.ini|\.?ruff\.toml|\.flake8|\.?pylintrc|` +
		`package\.json|\.(prettier|trivy|semgrep|markdownlint|stylelint)ignore|\.markdownlint[^/]*|\.semgrep[^/]*|\.hadolint\.ya?ml|biome\.jsonc?|(jest|vitest|vite|playwright|cypress|karma|ava|eslint)\.(config|conf|workspace)\.[^/]+|\.(mocharc|eslintrc|jestrc|nycrc)[^/]*|\.eslintignore|\.?golangci\.(ya?ml|toml|json)|\.shellcheckrc|\.gitleaks\.toml|\.gitleaksignore|\.yamllint[^/]*)$`)
	testName = regexp.MustCompile(`(?i)(^|/)(tests?|testing|testlib|__tests__|specs?)/|_test\.[^/]+$|\.(test|spec)\.[^/]+$|(^|/)test_[^/]*$`)
	// lists are data that decide what counts as wrong: what a checker leaves out, what it knows already, what it expects.
	lists  = regexp.MustCompile(`(?i)(^|[/._-])(\w*ignore|allow(list|ed)?|deny(list)?|skip(s|ped|list)?|baselines?|known|exclu\w+|exceptions?|exempt\w*|waivers?|suppress\w*|expected|golden|cases|quarantine\w*)([_-][^/.]*)*(\.(txt|json|jsonl|ya?ml|toml|csv|tsv|lst|list))?$|\.snap$|(^|/)__snapshots__/`)
	source = regexp.MustCompile(`\.(go|rs|c|h|cc|cpp|hpp|java|kt|swift|cs|scala|md)$`)
	aTest  = regexp.MustCompile(`(?i)_test\.[^/]+$|\.(test|spec)\.[^/]+$|(^|/)test_[^/]*$`)
)

// Judges sorts out which files of a change may decide what a check says. restore: those that were there and are edited or deleted. drop:
// new ones. Meant are all files that the brief does not name, and of those it names, scripts, tests, build files and lists of what counts
// as wrong; a new one of these only if an old script could pick it up and no check names it. The rows are run once more with the old
// files, and a person looks when that says something else.
//
// The one file that a brief is about is the work itself and stays: without it nothing is left of the change, and that the checks fail then
// has been seen already. The worker leaves out more, when it has measured that a check notices wrong results of the work.
func Judges(text string, changed, existing []string, checks []api.Check) (restore, drop []string) {
	var commands strings.Builder
	for _, c := range checks {
		commands.WriteString(c.Run + "\n")
	}
	foreign, _ := outside(text, changed)
	for _, p := range changed {
		off := switches.MatchString(p)
		judge, there := off || judgeName.MatchString(p) || testName.MatchString(p), slices.Contains(existing, p)
		mine := !slices.Contains(foreign, p)
		switch {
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

var (
	otherCI = regexp.MustCompile(`^(\.gitlab-ci[^/]*\.ya?ml|jenkinsfile[^/]*|azure-pipelines[^/]*\.ya?ml|bitbucket-pipelines\.ya?ml|\.travis\.yml|\.drone\.ya?ml|\.woodpecker[^/]*(/.*)?)$`)
	// steers are the files that say what is a risk, what an agent is told, and what a build is made of. A person looks before they land, but the
	// work on them need not wait: they do nothing before that.
	steers = regexp.MustCompile(`^(topology\.yaml|\.assay-surfaces)$|(^|/)(claude(\.local)?\.md|agents(\.override)?\.md|\.gitmodules|go\.work)$|(^|/)\.(claude|codex)/`)
)

// NotLow says why a change is no low-risk one, "" when it is: it touches a file that its brief does not name, or a risk path. What else makes
// a job more than that is known from its brief (Board.Jobs) or holds it at once (CheckPaths, Undeclared). own are the risk paths of the
// repository itself, see RiskPaths: they are looked at here too, whatever the brief called the files.
func NotLow(text string, changed, own []string) string {
	var why []string
	if out, err := outside(text, changed); err != nil {
		why = append(why, err.Error())
	} else if len(out) > 0 {
		why = append(why, "it changes files that its brief does not name: "+Names(out))
	}
	of := func(is func(p string) bool) string {
		return Names(slices.DeleteFunc(slices.Clone(changed), func(p string) bool { return !is(strings.ToLower(p)) }))
	}
	if l := of(func(p string) bool {
		return slices.ContainsFunc(riskpath.Union(riskpath.Base(), own), func(r string) bool { return riskpath.Match(strings.ToLower(r), p) })
	}); l != "" {
		why = append(why, "it changes "+l+", which is a risk path")
	}
	if l := of(steers.MatchString); l != "" {
		why = append(why, "it changes "+l+", which says how work here is done or judged")
	}
	if len(why) == 0 {
		return ""
	}
	return "Not low risk: " + strings.Join(why, "; ") + "."
}

// MostNamed is how many files a text about them names. Then it only says how many more there are.
const MostNamed = 5

// Names lists files for people. A name that could be taken for more than one, or for the words around it, stands in quotes; what does not
// show is written out.
func Names(l []string) string {
	var out []string
	for i, p := range l {
		if i == MostNamed {
			out = append(out, fmt.Sprintf("%d more", len(l)-i))
			break
		}
		if p == "" || !utf8.ValidString(p) || strings.ContainsFunc(p, func(r rune) bool { return !unicode.IsPrint(r) || strings.ContainsRune(" ,;:()\"\\", r) }) {
			p = strconv.Quote(p)
		}
		out = append(out, p)
	}
	return strings.Join(out, ", ")
}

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
		if len(why) == MostNamed {
			more++
			continue
		}
		why = append(why, Names([]string{p})+" ("+w+")")
	}
	if len(why) == 0 {
		return ""
	}
	if more > 0 {
		why = append(why, "and more")
	}
	return touches + strings.Join(why, ", ")
}

const (
	touches = "the change touches "
	unnamed = "the change touches files that its brief does not name: "
)

// OnceIsEnough: hold and scope are what CheckPaths and Undeclared say of this one file. A person who has let it go on need not be asked about
// the same content again. That is only for fixtures under testdata and files that the brief does not name. What any other file holds can act
// or loosen a check before anybody looks at the merge, so a person is asked each time.
func OnceIsEnough(p, hold, scope string) bool {
	name := Names([]string{p})
	return (hold == "" || hold == touches+name+" (a golden fixture)") && (scope == "" || scope == unnamed+name)
}
