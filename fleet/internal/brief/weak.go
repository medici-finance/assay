package brief

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

var (
	// programs are files with behaviour, which a look at their text does not show.
	programs = regexp.MustCompile(`(?i)\.(go|py|js|mjs|cjs|jsx|ts|mts|cts|tsx|sh|bash|bats|awk|rb|rs|c|cc|cpp|h|hpp|java|kt|swift|cs|scala|php|pl|pm|lua|ps1|sql|exs?|erl|hs|mli?|clj|dart|r|jl|zig|nim|vue|svelte|fish|zsh|ksh|groovy)$`)
	// likeTest: the name says that the file looks at others, though no test runner goes by it.
	likeTest = regexp.MustCompile(`(?i)(^|[/._-])(tests?|checks?|verify|validate|lint|assert\w*|spec|ci)([._-][^/]*)?$`)
)

// Program: the file has behaviour, so a check of it can be measured.
func Program(p string) bool { return programs.MatchString(p) }

// IsTest: the file is a test or stands among tests.
func IsTest(p string) bool { return testName.MatchString(p) || strings.HasSuffix(p, ".bats") }

// LikeTest: the file is a test, or its name says that it checks something.
func LikeTest(p string) bool { return IsTest(p) || likeTest.MatchString(p) }

// OwnFiles says that all checks compare only files with each other that the change added, or a file with its checksum; "" when one does
// more. What the program files of a change do is measured elsewhere. This is for changes without any.
func OwnFiles(checks []api.Check, added []string) string {
	var ids []string
	for _, c := range checks {
		if !bothSides(c, added) {
			return ""
		}
		ids = append(ids, c.ID)
	}
	if len(ids) == 0 {
		return ""
	}
	return "The checks (" + list(ids) + ") compare only files with each other that this change wrote."
}

var compares = regexp.MustCompile(`^\s*(?:diff|cmp|(?:sha256|sha1|md5|sha512)sum(?:\s+-\S+)*\s+(?:-c|--check))\s([^|;&<>$()\n]*)$`)

func bothSides(c api.Check, added []string) bool {
	is := func(p string) bool {
		p = strings.Trim(p, `'"`)
		return strings.HasPrefix(p, "-") || slices.Contains(added, path.Clean(p))
	}
	if slices.ContainsFunc(c.Expect, func(x fact.Expect) bool { return x.Kind == "compare" && is(x.Path) && is(x.Value) }) {
		return true
	}
	m := compares.FindStringSubmatch(c.Run)
	return m != nil && !slices.ContainsFunc(strings.Fields(m[1]), func(w string) bool { return !is(w) })
}
