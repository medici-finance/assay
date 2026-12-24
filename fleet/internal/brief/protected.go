package brief

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/briefdoc"
)

// Protected says why a change to this path needs the owner, "" when it does not. The list is the protected set of
// docs/protected-paths.md (deskpathguard) plus the board's own records. A brief file is protected as a whole: a
// path does not show whether its Verify table changed.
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
	case clean == "status.md", clean == "docs/protected-paths.md":
		return "a file only its owner writes"
	case in("docs/streams"):
		switch {
		case strings.HasPrefix(name, "brief-") && strings.HasSuffix(name, ".md"):
			return "a brief and its checks"
		case strings.HasPrefix(clean, "docs/streams/verify-outcomes"), in("docs/streams/witnesses"), name == ".history.jsonl":
			return "the record of runs and moves"
		case name == "readme.md" && dir != "docs/streams/":
			return "a stream board"
		}
	}
	return ""
}

// outside lists the changed files that the brief does not name in its files list. Two things are free: a new test beside a declared file,
// and a new changelog entry.
func outside(text string, changed, existing []string) (out []string, err error) {
	declared, err := briefdoc.DeclaredFiles(text)
	if err != nil {
		return changed, fmt.Errorf("the brief's files list cannot be read (%w), so nothing says what this job may change", err)
	}
	if len(declared) == 0 {
		return changed, errors.New("the brief has no files list, so nothing says what this job may change")
	}
	for _, p := range changed {
		isNew := !slices.Contains(existing, p)
		if isNew && strings.HasPrefix(p, "changelog/") && path.Ext(p) == ".md" {
			continue
		}
		if !slices.ContainsFunc(declared, func(d string) bool {
			ok, _ := path.Match(d, p)
			return ok || strings.HasPrefix(p, strings.TrimSuffix(d, "/**")+"/") || isNew && aTest.MatchString(p) && path.Dir(p) == path.Dir(d)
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
	out, err := outside(text, changed, existing)
	if err != nil {
		return err.Error()
	}
	out = slices.DeleteFunc(out, func(p string) bool {
		return source.MatchString(p) && (!testName.MatchString(p) || !slices.Contains(existing, p))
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
	judgeName = regexp.MustCompile(`(?i)(^|/)(gnu)?makefile(\.[^/]*)?$|(^|/)(justfile|taskfile\.ya?ml|package\.json|conftest\.py|pytest\.ini|tox\.ini|setup\.cfg|pyproject\.toml|\.?golangci\.(ya?ml|toml|json))$|` +
		`\.(sh|bash|zsh|bats|py|js|mjs|cjs|ts|pl|rb|ps1|mk|cmake|awk|sed|jq|lua|php|tcl)$|(^|/)[^./]+$`)
	testName = regexp.MustCompile(`(?i)(^|/)(tests?|testing|testlib|__tests__|specs?)/|_test\.[^/]+$|\.(test|spec)\.[^/]+$|(^|/)test_[^/]*$`)
	source   = regexp.MustCompile(`\.(go|rs|c|h|cc|cpp|hpp|java|kt|swift|cs|scala|md)$`)
	aTest    = regexp.MustCompile(`(?i)_test\.[^/]+$|\.(test|spec)\.[^/]+$|(^|/)test_[^/]*$`)
)

// Judges sorts out which files of a change may decide what a check says. restore: those that were there and are edited or deleted. drop:
// new ones. Meant are all files that the brief does not name, and of those it names, scripts, tests and build files; a new one of these
// only if an old script could pick it up and no check names it. The rows are run once more with the old files, and a person looks when
// that says something else.
func Judges(text string, changed, existing []string, checks []api.Check) (restore, drop []string) {
	var commands strings.Builder
	for _, c := range checks {
		commands.WriteString(c.Command + "\n")
	}
	foreign, _ := outside(text, changed, existing)
	for _, p := range changed {
		judge, there := judgeName.MatchString(p) || testName.MatchString(p), slices.Contains(existing, p)
		switch {
		case there && (judge || slices.Contains(foreign, p)):
			restore = append(restore, p)
		case there:
		case slices.Contains(foreign, p):
			drop = append(drop, p)
		case !judge || aTest.MatchString(p) || strings.Contains(commands.String(), path.Base(p)):
		case testName.MatchString(p) || path.Base(p) == "conftest.py" || strings.Contains(commands.String(), path.Dir(p)+"/"):
			drop = append(drop, p)
		}
	}
	return restore, drop
}

// Unread names the checks whose Expect says something that no run can settle: neither an exit status nor quoted output. Such a check
// is run, but only its exit status is judged, so a person must look before the work lands or its brief counts as verified.
func Unread(checks []api.Check) string {
	var ids []string
	for _, c := range checks {
		if strings.TrimSpace(c.Expect) == "" || c.Class != "" && !strings.HasPrefix(c.Class, "check") {
			continue
		}
		if e := parseExpect(c.Expect); !e.hasMin && e.line == "" && len(e.claims) == 0 && !e.unreadable && !exitIs.MatchString(quoted.ReplaceAllString(c.Expect, " ")) {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return "Look at check " + strings.Join(ids, ", ") + ": what it expects is written for a person, and the fleet judges only that it exits with 0."
}

// CheckPaths says why a branch with these changed paths must wait for the owner, "" when it need not. Pass both the
// old and the new path of a rename.
func CheckPaths(changed []string, ownBrief string) (hold string) {
	var why []string
	more := 0
	for _, p := range changed {
		w := Protected(p)
		if ownBrief != "" && path.Clean(p) == path.Clean(ownBrief) {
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
