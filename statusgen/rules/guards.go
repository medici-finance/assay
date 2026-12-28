package rules

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// guards are the files whose change adds or alters a guard. The list is short on purpose: a rule
// that also fires on other work gets exemptions, not checks. It leaves out what no path shows: the
// settings that the forge keeps, and a guard inside a product, which looks like any other code.
var guards = []*regexp.Regexp{
	regexp.MustCompile(`^statusgen/.+\.go$`),                    // the tool that guards the board
	regexp.MustCompile(`^tools/desk/.+\.go$`),                   // what holds a desk back when it writes
	regexp.MustCompile(`^\.github/workflows/[^/]+\.ya?ml$`),     // what a merge has to pass
	regexp.MustCompile(`^docs/streams/[^/]+/verify\.d/.+\.sh$`), // scripts that decide a verdict
}

// guard: a test is not one, and neither is what a test reads.
func guard(p string) bool {
	return !strings.HasSuffix(p, "_test.go") && !strings.Contains(p, "/testdata/") &&
		slices.ContainsFunc(guards, func(r *regexp.Regexp) bool { return r.MatchString(p) })
}

func declares(b *tree.Brief, p string) bool {
	return slices.ContainsFunc(b.Files, func(f string) bool {
		f = path.Clean(f)
		return f == p || strings.HasPrefix(p, f+"/")
	})
}

// guardUnproven: a guard that nobody saw refuse anything may be one that cannot. A brief is asked
// when the change edits both its file and a guard it declares, so work from before is left alone.
// It is asked for the check, not for a good one: that is for a reviewer to say.
func guardUnproven(t *tree.Tree, b *tree.Brief, out say) {
	if t.Base == nil || !slices.Contains(t.Changed, b.Path) ||
		slices.ContainsFunc(b.Checks, func(c fact.Check) bool { return slices.Contains(c.Tags, "mutation") }) {
		return
	}
	i := slices.IndexFunc(t.Changed, func(p string) bool { return guard(p) && declares(b, p) })
	if i >= 0 {
		out("mutation", "this change alters a guard, %s, and no check shows that the guard can fail: add a check that breaks what it guards and sees it refuse, and tag it mutation (tools/desk/cmd/muhar does this for Go). Whether that check is good enough is for the reviewer.", t.Changed[i])
	}
}

var guardRules = []tree.Rule{
	{ID: "guard-unproven", Sev: tree.Problem, Doc: "A change to a guard has a check that sees the guard fail.", Check: eachBrief(typed, guardUnproven), Change: true},
}
