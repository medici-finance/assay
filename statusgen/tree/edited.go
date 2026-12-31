package tree

import (
	"cmp"
	"errors"
	"reflect"
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// PageEdit is a landing that changed what the page of a brief says in its fields.
type PageEdit struct {
	Landing *Commit
	Fields  []string // by name; empty when the page came in with it
}

// told are fields that describe the brief and decide nothing, and those that have rules of their own:
// which page it is, and its checks.
var told = []string{"title", "wave", "effort", "sources", "unblocks", "why", "gate-why", "exec-tier-why", "schema", "id", "brief", "checks"}

// FieldsChanged names the fields of a page that differ and that something is decided by. Any field that
// is not known to decide nothing is one of them. A version that goes up is none: approvals and handoffs name
// theirs, so it takes some away and gives none.
func FieldsChanged(was, is map[string]any) (out []string) {
	for _, m := range []map[string]any{was, is} {
		for k := range m {
			if slices.Contains(told, k) || slices.Contains(out, k) || reflect.DeepEqual(was[k], is[k]) || k == "version" && versionOf(is) >= versionOf(was) {
				continue
			}
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// versionOf a page; one without the field has version 1, and what is no number is below all.
func versionOf(m map[string]any) int {
	if m["version"] == nil {
		return 1
	}
	return (&front{m: m}).num("version")
}

// FieldsBy replaces how the fields of a page at a commit are read; nil is a commit without the page.
func (t *Tree) FieldsBy(f func(b *Brief, commit string) (map[string]any, error)) { t.fieldsAt = f }

// FirstDelivery is the landing of the oldest delivery that is in the history here.
func (t *Tree) FirstDelivery(b *Brief) (first *Commit) {
	g := t.Landed()
	if g == nil {
		return nil
	}
	for i := range b.Events {
		e := &b.Events[i]
		if e.Delivery == nil || e.Basis == fact.Inferred {
			continue
		}
		c := g.ByHash[e.Delivery.Merge]
		if c == nil && e.Delivery.Merge == "" {
			c = g.Carrier(e)
		}
		if in := g.Landing[c]; in != nil {
			c = in
		}
		if c != nil && (first == nil || c.At.Before(first.At)) {
			first = c
		}
	}
	if first == nil { // a table names no merge
		for _, c := range g.Delivered[b.ID] {
			if first == nil || c.At.Before(first.At) {
				first = c
			}
		}
	}
	return first
}

// PageEdits lists the landings after another one that changed the fields of a brief, oldest first. The
// one that converted the board is not among them: it wrote down what the pages said.
func (t *Tree) PageEdits(b *Brief, since *Commit) (out []PageEdit, err error) {
	g := t.Landed()
	if g == nil || g.Shallow {
		return nil, errors.New("the history of the page was not read")
	}
	touched := map[*Commit]bool{}
	for _, c := range t.pageCommits(b, false) {
		in := g.Landing[c]
		if in == nil {
			in = c
		}
		touched[in] = true
	}
	var ahead []string
	for _, in := range g.Chain() { // newest first
		if in == since {
			break
		} else if touched[in] && in != g.Converted && len(in.Parents) > 0 {
			ahead = append(ahead, in.Parents[0], in.Hash)
		}
	}
	t.Expect(b, ahead)
	for _, in := range g.Chain() {
		if in == since {
			break
		}
		if !touched[in] || in == g.Converted || len(in.Parents) == 0 {
			continue
		} else if t.fieldsAt == nil {
			return nil, errors.New("the history of the page was not read")
		}
		was, err1 := t.fieldsAt(b, in.Parents[0])
		is, err2 := t.fieldsAt(b, in.Hash)
		if err := errors.Join(err1, err2); err != nil {
			return nil, err
		} else if is == nil {
			continue
		} else if was == nil {
			out = append(out, PageEdit{Landing: in})
		} else if fields := FieldsChanged(was, is); len(fields) > 0 {
			out = append(out, PageEdit{in, fields})
		}
	}
	slices.Reverse(out)
	return out, nil
}

// touching are the places in the history of the commits that touched each path, and any script of a check. A
// landing is among them for all that it brought in. unread are those of which nobody knows what they did.
type touching struct {
	paths           map[string][]int
	scripts, unread []int
	with            map[*Commit][]*Commit // landing → what it brought in and itself, newest first
}

// Share makes ready what several may then ask of the tree at once.
func (t *Tree) Share() {
	if t.objects == nil {
		t.objects = objectsOf(t.Root)
	}
	if t.failed == nil {
		t.failed = &failure{}
	}
	if t.touching == nil {
		t.touching = &memo[*Commit, touching]{}
	}
	if t.nextTo == nil {
		t.nextTo = &memo[string, nextTo]{}
	}
	if t.works == nil {
		t.works = &memo[*Commit, Work]{}
	}
}

// touchers knows them for what has landed.
func (t *Tree) touchers() touching {
	g := t.Landed()
	if g == nil || len(g.Commits) == 0 {
		return touching{}
	}
	t.Share()
	return t.touching.get(g.Commits[0], func() touching {
		landing := map[*Commit]bool{}
		for _, c := range g.Chain() {
			landing[c] = true
		}
		by := touching{paths: map[string][]int{}, with: map[*Commit][]*Commit{}}
		for i, c := range g.Commits {
			in := cmp.Or(g.Landing[c], c)
			by.with[in] = append(by.with[in], c)
			files := c.Files
			if landing[c] && len(c.Parents) > 1 {
				if files = c.Net; files == nil {
					by.unread = append(by.unread, i)
				}
			}
			for _, f := range files {
				by.paths[f] = append(by.paths[f], i)
			}
			if slices.ContainsFunc(files, needs.RunsScript) {
				by.scripts = append(by.scripts, i)
			}
		}
		return by
	})
}

// Brings is everything that a landing did to the default branch, as one work.
func (t *Tree) Brings(in *Commit) Work {
	return Together(in, t.touchers().with[in], !t.Landed().Shallow)
}

// NewestLanding is the last one that changed a file, or that may have done so.
func (t *Tree) NewestLanding(file string) *Commit {
	by, g := t.touchers(), t.Landed()
	at := slices.Concat(by.paths[file][:min(1, len(by.paths[file]))], by.unread[:min(1, len(by.unread))])
	if len(at) == 0 {
		return nil
	}
	c := g.Commits[slices.Min(at)]
	return cmp.Or(g.Landing[c], c)
}

// pagesOfBrief are the paths at which its page is or may have been.
func (t *Tree) pagesOfBrief(b *Brief) []string {
	if t.names == nil {
		return []string{b.Path}
	}
	return t.names(b)
}

// pageCommits are those that touched the page of a brief, wherever it was, or, when asked, a script of any
// check, in the order of the history. A landing is among them for what it brought in.
func (t *Tree) pageCommits(b *Brief, scripts bool) []*Commit {
	by, at := t.touchers(), []int(nil)
	if scripts {
		at = append(at, by.scripts...)
	}
	for _, f := range t.pagesOfBrief(b) {
		at = append(at, by.paths[f]...)
	}
	return t.landedAt(at)
}

// LandedWriters are the landed commits that changed a file, newest first. A merge is one when it did so itself,
// also inside of what a landing brought in.
func (t *Tree) LandedWriters(file string) []*Commit {
	by := t.touchers()
	var may []*Commit
	for _, c := range t.landedAt(slices.Clone(by.paths[file])) {
		if len(c.Parents) < 2 {
			may = append(may, c)
			continue
		}
		may = append(may, slices.DeleteFunc(slices.Clone(by.with[c]), func(c *Commit) bool { return len(c.Parents) < 2 })...)
	}
	return t.WhoWrote(file, may)
}

// WhoWrote are those of the commits that changed a file themselves.
func (t *Tree) WhoWrote(file string, of []*Commit) (out []*Commit) {
	for _, w := range t.Works(of) {
		if w.Touches(func(p string) bool { return p == file }) {
			out = append(out, w.Commit)
		}
	}
	return out
}

// landedAt are the commits at these places in the history, and those of which nobody knows what they did.
func (t *Tree) landedAt(at []int) (out []*Commit) {
	at = append(at, t.touchers().unread...)
	slices.Sort(at)
	for _, i := range slices.Compact(at) {
		out = append(out, t.Landed().Commits[i])
	}
	return out
}
