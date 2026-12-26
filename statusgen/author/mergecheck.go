package author

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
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

// What a module's build ends with when it does not answer for the code of the module.
const (
	exitNotLoaded  = 3 // it fails, and Go cannot even load the packages and what they need
	exitNoPackages = 4 // there is nothing in it to build
)

// Modules lists the folders of the Go modules of t.
func Modules(t *tree.Tree) (dirs []string) {
	for p, kind := range t.Paths {
		at := strings.Split(p, "/")
		if at[len(at)-1] == "go.mod" && kind != tree.Dir && !slices.ContainsFunc(at, func(d string) bool {
			return d == ".git" || d == "vendor" || d == "node_modules" || d == "testdata"
		}) {
			dirs = append(dirs, path.Dir(p))
		}
	}
	slices.Sort(dirs)
	return dirs
}

// BuildProbe is what mergecheck asks a runner at the trial merge, and at the head about what does
// not build there: one check for each module, named by its folder, so that no failure hides another.
func BuildProbe(modules []string) (out []fact.Check) {
	for _, dir := range modules {
		out = append(out, fact.Check{ID: dir, Class: "ci", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}},
			Run: fmt.Sprintf(`cd ./'%s' && export GO111MODULE=on GOWORK=off GOENV=off GOPROXY=off GOTOOLCHAIN=local || exit %d
if go build ./...; then test -n "$(go list ./...)" || exit %d
else go list -deps ./... >/dev/null 2>&1 || exit %[2]d; exit 1; fi`, strings.ReplaceAll(dir, "'", `'\''`), exitNotLoaded, exitNoPackages)})
	}
	return out
}

// Built is what the runner said of one module.
type Built struct {
	Result fact.Result
	Exit   int
	Output string // digest
	Why    string
}

// Probe is what the runner said, by module. The zero value means that nobody asked it.
type Probe struct {
	Asked        bool
	Merged, Head map[string]Built
	Why          string // why it could not be asked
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
	case probe.Why != "":
		unknown("the build probe did not run: %s", probe.Why)
	case len(probe.Merged) == 0:
		unknown("the build probe found no Go module in the merged tree")
	}
	good := 0
	for _, dir := range slices.Sorted(maps.Keys(probe.Merged)) {
		here := probe.Merged[dir]
		mine, both := probe.Head[dir]
		switch {
		case here.Result == fact.Pass:
			good++
		case here.Result != fact.Fail || here.Exit == exitNoPackages:
			unknown("the build probe did not settle module %s: merged %s", dir, here)
		case !both:
			unknown("module %s does not build in the merged tree, and there is no answer for your head: %s", dir, here.Why)
		case mine.Result == fact.Pass:
			found("module %s of the merged tree does not build and your head does: %s", dir, here.Why)
		case mine.Result == fact.Fail && here.Exit == 1 && mine.Exit == 1 && here.Output == mine.Output:
			p.Say("notice: module %s builds neither in the merged tree nor at your head, for the same reason: %s", dir, here.Why)
		default:
			unknown("the build probe did not settle module %s: merged %s, head %s", dir, here, mine)
		}
	}
	if good > 0 && good == len(probe.Merged) {
		p.Say("checked-clean: the merged tree builds, in %d Go modules.", good)
	}
	p.Say("Not seen here: contradictions that build, collisions with a pull request that is still open, anything newer than the last fetch.")
	p.Exit = worst
	p.Say("VERDICT: %s", [...]string{"checked-clean, for the questions above only.", "checked-failed.", "could-not-check. This is not a pass."}[worst])
	return p
}

func (b Built) String() string {
	switch why := fmt.Sprintf("%v (%s)", b.Result, b.Why); b.Exit {
	case exitNotLoaded:
		return "its packages or what they need cannot be loaded here: " + why
	case exitNoPackages:
		return "there is no package in it to build: " + why
	default:
		return why
	}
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
