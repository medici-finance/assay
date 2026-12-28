package rules

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Standing turns the problems in fs, what table found in t, into notices where the base has the same
// ones, and counts them. The base is judged only when there is a problem. What the change moved is
// somewhere else and what it made worse is larger or says something else, so both stay problems.
func Standing(t *tree.Tree, table []tree.Rule, fs []tree.Finding) (n int) {
	problem := func(f tree.Finding) bool { return f.Sev == tree.Problem }
	if t.Base == nil || len(t.Base.Streams) == 0 || !slices.ContainsFunc(fs, problem) {
		return 0
	}
	type id struct {
		rule            string
		brief           fact.ID
		path, key, says string
	}
	of := func(f tree.Finding) id {
		x := id{rule: f.Rule, brief: f.Brief, key: f.Key, says: f.Msg}
		if f.Brief == "" {
			x.path = f.Path // a renamed file is still the same brief
		}
		if f.Size > 0 {
			x.says = "" // what it says holds the size
		} else if rest, ok := strings.CutPrefix(f.Msg, "line "); ok {
			x.says = strings.TrimLeft(rest, "0123456789") // other lines may have moved it
		}
		return x
	}
	had := map[id][]int{} // by size
	ofChange := func(r tree.Rule) bool { return r.Change }
	for _, f := range tree.Run(t.Base, slices.DeleteFunc(slices.Clone(table), ofChange)) {
		if problem(f) {
			had[of(f)] = append(had[of(f)], f.Size)
		}
	}
	// A problem that a brief may have while it stands still can be what should stop its next step.
	// A step back, or off the path, needs no repair first.
	moved := func(f tree.Finding) bool {
		return slices.ContainsFunc(append([]fact.ID{f.Brief}, f.About.Briefs...), func(id fact.ID) bool {
			b, was := t.ByID[id], t.Base.ByID[id]
			return (b == nil) != (was == nil) || b != nil && b.State.Status.Rank() > was.State.Status.Rank()
		})
	}
	for i := range fs {
		f := &fs[i]
		// Nobody can see what a change did to a file that does not read.
		unread := slices.Contains(t.Changed, f.Path) && slices.ContainsFunc(t.Gaps, func(g tree.Gap) bool { return g.Blocks && g.Path == f.Path })
		x := of(*f)
		if j := slices.IndexFunc(had[x], func(size int) bool { return size >= f.Size }); problem(*f) && j >= 0 && !unread && !moved(*f) {
			had[x] = slices.Delete(had[x], j, j+1)
			f.Sev, f.AtBase = tree.Notice, true
			n++
		}
	}
	return n
}
