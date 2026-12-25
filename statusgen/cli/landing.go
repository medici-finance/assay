package cli

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
)

// landing is the answer for a commit that the board job wants to put on main by itself. LeaveOut are
// the briefs it may land without; Refused is why it may not land at all.
type landing struct {
	LeaveOut []fact.ID `json:"leaveOut"`
	Refused  string    `json:"refused,omitempty"`
}

// landing keeps the problems that stop the commit. Those of briefs it does not move are left
// aside, but only for a commit that does nothing else than what this program does to records and tables.
func (c *Call) landing(t *tree.Tree, fs []tree.Finding) (*landing, []tree.Finding) {
	out := &landing{LeaveOut: []fact.ID{}}
	ids, why := c.lands(t)
	isProblem := func(f tree.Finding) bool { return f.Sev == tree.Problem }
	switch {
	case why != "":
		out.Refused = why
	case slices.ContainsFunc(fs, func(f tree.Finding) bool { return isProblem(f) && f.About.Everything() }):
		out.Refused = "a problem may be of any brief"
	case slices.ContainsFunc(t.Gaps, func(g tree.Gap) bool { return g.Blocks }):
		out.Refused = "a source could not be read"
	}
	if out.Refused != "" {
		return out, fs
	}
	stops, rest := gate.Stops(t, ids, slices.DeleteFunc(slices.Clone(fs), func(f tree.Finding) bool { return !isProblem(f) }))
	for _, f := range rest {
		c.note("a problem elsewhere, which stops nothing here: %s", text(f))
	}
	out.LeaveOut = append(out.LeaveOut, together(t, ids, stops)...)
	fs = slices.DeleteFunc(fs, isProblem)
	for _, id := range out.LeaveOut {
		fs = append(fs, stops[id]...)
	}
	return out, fs
}

// lands are the briefs that the change moves. It is refused as soon as it does anything but add a
// record of a known brief, or bring the table of a stream to what its records say. In a table that is
// still kept by hand it may write the state of a brief.
func (c *Call) lands(t *tree.Tree) (ids []fact.ID, why string) {
	if t.Base == nil {
		return nil, "there is no base to compare it with"
	}
	raw, err := c.git(t.Root, "diff", "--no-renames", "--relative", "--raw", "-z", t.Base.Rev, "--")
	if err != nil {
		return nil, "what it changes could not be read: " + err.Error()
	}
	how := map[string]string{} // by path: the modes before and after, and the kind of change
	for at := strings.Split(raw, "\x00"); len(at) > 1; at = at[2:] {
		if f := strings.Fields(at[0]); len(f) == 5 {
			how[at[1]] = f[0] + " " + f[1] + " " + f[4]
		}
	}
	home, tables := map[string]fact.ID{}, map[string]*tree.Stream{}
	for _, s := range t.Streams {
		tables[s.Path+"/README.md"] = s
		for _, b := range s.Briefs {
			if s.Native {
				home[s.Path+"/records/"+b.ID.Num()] = b.ID
			}
		}
	}
	for _, p := range t.Changed {
		id, s := home[path.Dir(p)], tables[p]
		ok := false
		switch {
		case id != "" && path.Ext(p) == ".json" && how[p] == ":000000 100644 A":
			ids, ok = append(ids, id), true
		case s != nil && how[p] == ":100644 100644 M":
			was, err := t.Base.Read(p)
			now, err2 := t.Read(p)
			if err != nil || err2 != nil {
				return nil, fmt.Sprintf("%q could not be read", p)
			}
			var moved []fact.ID
			moved, ok = record.Moves(string(was), string(now), s)
			ids = append(ids, moved...)
		}
		if !ok {
			return nil, fmt.Sprintf("it changes %q, and it may only add records and bring the tables of streams up to date", p)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), ""
}

// together adds to the briefs that are left out those that share a table kept by hand with them. It
// is put back as a whole.
func together(t *tree.Tree, ids []fact.ID, stops map[fact.ID][]tree.Finding) []fact.ID {
	back := map[*tree.Stream]bool{}
	for id := range stops {
		if s := t.ByID[id].Stream; !s.Native {
			back[s] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(ids), func(id fact.ID) bool {
		return len(stops[id]) == 0 && !back[t.ByID[id].Stream]
	})
}
