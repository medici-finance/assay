package gate

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// board finds briefs by either of their two names, and keeps every record that claims one.
type board struct {
	all    []*tree.Brief
	byID   map[fact.ID][]*tree.Brief
	byUUID map[string][]*tree.Brief
}

func index(t *tree.Tree) *board {
	bd := &board{byID: map[fact.ID][]*tree.Brief{}, byUUID: map[string][]*tree.Brief{}}
	seen := map[*tree.Brief]bool{}
	add := func(b *tree.Brief) {
		if b == nil || seen[b] {
			return
		}
		seen[b] = true
		bd.all = append(bd.all, b)
		bd.byID[normID(b.ID)] = append(bd.byID[normID(b.ID)], b)
		if b.UUID != "" {
			u := strings.ToLower(b.UUID)
			bd.byUUID[u] = append(bd.byUUID[u], b)
		}
	}
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		for _, b := range s.Briefs {
			add(b)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(t.ByID)) {
		add(t.ByID[id])
	}
	slices.SortStableFunc(bd.all, func(a, b *tree.Brief) int { return cmp.Compare(a.ID, b.ID) })
	return bd
}

// sharing is every record with the same uuid as b, b included.
func (bd *board) sharing(b *tree.Brief) []*tree.Brief {
	if b.UUID == "" {
		return []*tree.Brief{b}
	}
	return bd.byUUID[strings.ToLower(b.UUID)]
}

// normID makes every spelling of a brief number one key: 7, 07 and 007 are the same brief.
func normID(id fact.ID) fact.ID {
	num := id.Num()
	if t := strings.TrimLeft(num, "0"); t != "" && t[0] >= '0' && t[0] <= '9' {
		num = t
	} else if t != num {
		num = "0" + t
	}
	return fact.ID(id.Stream() + "/" + num)
}

// before is the base record of the same brief: the same id, or a one-to-one renumber, in
// which the old id is gone, the new id is new, and the uuid names one brief on each side.
func (g *Gate) before(b *tree.Brief) *tree.Brief {
	if g.base == nil {
		return nil
	}
	if was := g.base.byID[normID(b.ID)]; len(was) > 0 {
		return strictest(was)
	}
	if b.UUID == "" {
		return nil
	}
	was, now := g.base.sharing(b), g.head.sharing(b)
	if len(was) == 1 && len(now) == 1 && len(g.head.byID[normID(was[0].ID)]) == 0 {
		return was[0]
	}
	return nil
}

// strictest picks the record that asks for most when an id already had several.
func strictest(bs []*tree.Brief) *tree.Brief {
	return slices.MinFunc(bs, func(a, b *tree.Brief) int {
		return cmp.Or(-cmp.Compare(flagsOf(a).count(), flagsOf(b).count()), cmp.Compare(a.State.Status.Rank(), b.State.Status.Rank()))
	})
}

// flags are what makes a brief need a human.
type flags struct {
	human bool
	risk  fact.Risk
}

func flagsOf(b *tree.Brief) flags { return flags{b.Gate == "human", b.Risk} }

func (f flags) guarded() bool { return f.human || f.risk.Any() }

func (f flags) list() []struct {
	name string
	on   bool
} {
	return []struct {
		name string
		on   bool
	}{
		{"gate", f.human}, {"regulatory", f.risk.Regulatory}, {"customer", f.risk.Customer},
		{"irreversible", f.risk.Irreversible}, {"sensitive-data", f.risk.SensitiveData},
	}
}

func (f flags) count() (n int) {
	for _, x := range f.list() {
		if x.on {
			n++
		}
	}
	return n
}

// lost names the first flag f has and now does not.
func (f flags) lost(now flags) string {
	after := now.list()
	for i, x := range f.list() {
		if x.on && !after[i].on {
			return x.name
		}
	}
	return ""
}

func (f flags) or(o flags) flags {
	return flags{f.human || o.human, fact.Risk{
		Regulatory:    f.risk.Regulatory || o.risk.Regulatory,
		Customer:      f.risk.Customer || o.risk.Customer,
		Irreversible:  f.risk.Irreversible || o.risk.Irreversible,
		SensitiveData: f.risk.SensitiveData || o.risk.SensitiveData,
	}}
}

// eventKey identifies an event by everything it says except the brief's number, which a
// renumber rewrites.
func eventKey(e *fact.Event) string {
	c := *e
	c.Brief, c.At = "", e.At.UTC()
	return canon(c)
}

func canon(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// landedEvent reports whether the event was there before the change under judgement.
// Without a base, what the tree holds is what has landed.
func (s *subject) landedEvent(e *fact.Event) bool {
	if s.base == nil {
		return true
	}
	if s.was == nil {
		return false
	}
	key := eventKey(e)
	return slices.ContainsFunc(s.was.Events, func(o fact.Event) bool { return eventKey(&o) == key })
}
