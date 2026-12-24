package author

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Exit codes of the checks an author runs. Not being able to look is never a pass.
const (
	Clean    = 0
	Found    = 1
	CouldNot = 2
)

// BuildProbe is the check mergecheck asks a runner to answer at the trial merge and at the head.
func BuildProbe() fact.Check {
	return fact.Check{ID: "go-build", Class: "ci", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}},
		Run: `mods=$(find . -name go.mod -not -path '*/testdata/*' -not -path '*/node_modules/*'); test -n "$mods" && for m in $mods; do (cd "$(dirname "$m")" && GOWORK=off GOPROXY=off GOTOOLCHAIN=local go build ./...) || exit 1; done`}
}

// Probe is what the runner said. The zero value means that nobody asked it.
type Probe struct {
	Asked              bool
	Merged, Head       fact.Result
	WhyMerged, WhyHead string
}

const ruleBook = "docs/brief-rules.md"

var ciPaths = []string{".github/scripts/", ".github/actions/", ".github/workflows/"}

// MergeCheck looks at the tree that merging would make, for what neither side shows alone.
func MergeCheck(m *tree.Merged, merged, base, head *tree.Tree, probe Probe) tree.Plan {
	var p tree.Plan
	worst := Clean
	found := func(format string, a ...any) { p.Say("checked-failed: "+format, a...); worst = max(worst, Found) }
	unknown := func(format string, a ...any) { p.Say("could-not-check: "+format, a...); worst = CouldNot }
	p.Say("statusgen mergecheck: %s onto %s, %d commits behind (advice only)", short(m.Head), short(m.Base), m.Behind)

	if len(m.Conflicts) > 0 {
		found("git cannot merge %s by itself", strings.Join(m.Conflicts, ", "))
	} else {
		p.Say("checked-clean: the texts merge.")
		for _, g := range merged.Gaps {
			if g.Blocks && !slices.Contains(base.Gaps, g) && !slices.Contains(head.Gaps, g) {
				unknown("%s: %s", g.Path, g.Why)
			}
		}
		own := map[subject]bool{}
		for _, f := range introduced(head, base) {
			own[subjectOf(f)] = true
			p.Say("notice: already on your branch: %s", line(f))
		}
		for _, f := range introduced(merged, base, head) {
			if !own[subjectOf(f)] {
				found("only the merge has this: %s", line(f))
			}
		}
		n, err := ruleNumbers(merged)
		mine, err2 := ruleNumbers(head)
		if err = errors.Join(err, err2); err != nil {
			unknown("the numbers in %s: %v", ruleBook, err)
		}
		for _, v := range slices.Sorted(maps.Keys(n)) {
			if n[v] > 1 && mine[v] > 1 {
				p.Say("notice: already on your branch: %s has %d rules numbered %d.", ruleBook, mine[v], v)
			} else if n[v] > 1 {
				found("only the merge has this: %s would have %d rules numbered %d. Renumber yours.", ruleBook, n[v], v)
			}
		}
	}

	if base.Paths == nil || head.Paths == nil {
		unknown("the files of the two sides could not be listed")
	} else {
		var gone []string
		for f, kind := range base.Paths {
			if kind != tree.Dir && head.Paths[f] == tree.Absent && slices.ContainsFunc(ciPaths, func(pre string) bool { return strings.HasPrefix(f, pre) }) {
				gone = append(gone, f)
			}
		}
		if slices.Sort(gone); gone != nil {
			p.Say("notice: your branch is stale: the base has %s, which CI calls and your head does not have. Update the branch before you look into a CI failure.", strings.Join(gone, ", "))
		}
	}

	switch {
	case !probe.Asked:
		p.Say("notice: nothing was compiled: pass --probe go-build to build the merged tree.")
	case probe.Merged == fact.Pass:
		p.Say("checked-clean: the merged tree builds.")
	case probe.Merged == fact.Fail && probe.Head == fact.Pass:
		found("the merged tree does not build and your head does: %s", probe.WhyMerged)
	case probe.Merged == fact.Fail && probe.Head == fact.Fail && probe.WhyMerged == probe.WhyHead:
		p.Say("notice: neither the merged tree nor your head builds, for the same reason: %s", probe.WhyMerged)
	default:
		unknown("the build probe did not settle it: merged %s (%s), head %s (%s)", probe.Merged, probe.WhyMerged, probe.Head, probe.WhyHead)
	}
	p.Say("Not seen here: contradictions that build, collisions with a pull request that is still open, anything newer than the last fetch.")
	p.Exit = worst
	p.Say("VERDICT: %s", [...]string{"checked-clean, for the questions above only.", "checked-failed.", "could-not-check. This is not a pass."}[worst])
	return p
}

func short(h string) string { return h[:min(12, len(h))] }

// ruleNumbers counts how often the rule book gives out each number.
func ruleNumbers(t *tree.Tree) (map[int]int, error) {
	raw, err := t.Read(ruleBook)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	n, fence := map[int]int{}, false
	for l := range strings.SplitSeq(string(raw), "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
		}
		num, rest, ok := strings.Cut(l, ".")
		if v, err := strconv.Atoi(num); ok && err == nil && !fence && strings.HasPrefix(strings.TrimLeft(rest, " \t"), "**") && rest[0] != '*' {
			n[v]++
		}
	}
	return n, err
}
