package milestone

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Waits says for the board and the lint what a milestone waits for, here and in the repositories checked out
// next to this one. One counts as reached when its work is done, what it needs is reached, and Accepted says that
// it was accepted. It is not for several callers at once.
type Waits struct {
	// Accepted is what was decided, by full reference with the version. Whoever fills it has read the receipts;
	// a milestone that is not in it could not be checked. Set it before the first question.
	Accepted map[string]Acceptance

	own    *root
	next   map[string]*root // the other repositories, by the alias each has for itself
	states map[point]state
}

type state struct {
	is  fact.Result
	why string
}

type root struct {
	t     *tree.Tree
	alias string // "" is this repository
	sc    scope
	err   error
	plans map[string]*plan // by stream; nil: it has none
}

// point is a brief or one version of a milestone in the repository that owns it.
type point struct {
	in  *root
	ref tree.Ref // without a cell and a repository
}

func (p point) String() string {
	s := string(p.ref.ID)
	if p.ref.Milestone != "" {
		s = fmt.Sprintf("%s@%d", p.ref.Milestone, p.ref.Rev)
	}
	if p.in.alias != "" {
		s = p.in.alias + ":" + s
	}
	return s
}

// Reads is what a stream may ask of whoever holds work back by its records.
var Reads = readercaps.Advertisement{Schema: readercaps.AdvertisementSchema, Provider: "statusgen", Version: "1", Operations: []readercaps.Operation{
	{Operation: "syntax", Schemas: []string{"brief-v1", "brief-v2", "brief-v3", "brief-v4", schema}, Semantics: []string{schema}}}}

func NewWaits(t *tree.Tree) *Waits {
	return &Waits{own: newRoot(t, ""), next: map[string]*root{}, states: map[point]state{}}
}

func newRoot(t *tree.Tree, alias string) *root {
	r := &root{t: t, alias: alias, plans: map[string]*plan{}}
	r.sc, r.err = scopeOf(t)
	return r
}

// follow finds what a reference in one repository names. The string says why it could not.
func (w *Waits) follow(from *root, r tree.Ref) (point, string) {
	at := from
	if from.t.Foreign(r) {
		return point{}, "it is in another cell"
	}
	if !from.t.Mine(r) {
		var why string
		if at, why = w.beside(from, r.Repo); at == nil {
			return point{}, why
		}
	}
	p := point{at, tree.Ref{ID: r.ID, Milestone: r.Milestone}}
	if r.Milestone != "" {
		p.ref.Rev = r.Rev
		return p, ""
	}
	b := at.t.ByID[r.ID]
	switch {
	case b == nil:
		return p, "there is no brief " + p.String()
	case r.Rev != 0 && r.Rev != b.Revision:
		return p, fmt.Sprintf("version %d of %s is asked for, and it has version %d", r.Rev, p, b.Revision)
	}
	return p, ""
}

// beside opens the repository that one of those read calls alias.
func (w *Waits) beside(from *root, alias string) (*root, string) {
	here, listed := w.own.t.Reg.Aliases[alias]
	there, known := from.t.Reg.Aliases[alias]
	switch {
	case !listed || !known:
		return nil, "alias " + alias + " is not in docs/streams/graph-repos.yaml"
	case here.Repo != "" && there.Repo != "" && !strings.EqualFold(here.Repo, there.Repo):
		return nil, "alias " + alias + " does not mean one repository everywhere"
	case w.own.t.Mine(tree.Ref{Repo: alias}):
		return w.own, ""
	}
	t, why := w.own.t.NextTo(alias)
	if t == nil {
		return nil, "alias " + alias + " could not be followed: " + why
	}
	if w.next[t.Reg.Self] == nil {
		w.next[t.Reg.Self] = newRoot(t, t.Reg.Self)
	}
	return w.next[t.Reg.Self], ""
}

// record is what a milestone's page says, or why there is none to go by. Absent: it is certain that there
// is none.
func (p point) record() (r *record, why string, absent bool) {
	stream, _, _ := strings.Cut(p.ref.Milestone, ":")
	i := slices.IndexFunc(p.in.t.Streams, func(s *tree.Stream) bool { return s.Name == stream })
	if i < 0 {
		return nil, "there is no record of " + p.String() + ": no such stream", true
	} else if p.in.err != nil {
		return nil, "the records of " + p.String() + " could not be read: " + p.in.err.Error(), false
	}
	pl := p.in.plan(p.in.t.Streams[i])
	if pl == nil {
		return nil, "there is no record of " + p.String() + ": the README of its stream does not ask for " + schema + " under reader-requirements, so no record there counts", true
	}
	want := refOf(p.in.sc.owner.Cell+":"+p.in.sc.owner.Repo+":"+p.ref.Milestone, uint64(max(p.ref.Rev, 0)))
	for i := range pl.records {
		if pl.records[i].ref() == want {
			return &pl.records[i], "", false
		}
	}
	for _, u := range pl.unknown {
		if !slices.ContainsFunc(pl.records, func(r record) bool { return r.path == u.path }) {
			return nil, "the records of " + p.String() + " could not be read: " + u.path + ": " + u.why, false
		}
	}
	_, id, _ := strings.Cut(p.ref.Milestone, ":")
	why = fmt.Sprintf("there is no record of %s: no %s-<name>.md with contract-version %d in docs/streams/%s/milestones", p, id, p.ref.Rev, stream)
	for _, g := range pl.refused {
		why += "; " + g.path + ": " + g.why
	}
	return nil, why, true
}

func (r *root) plan(s *tree.Stream) *plan {
	p, read := r.plans[s.Name]
	if !read {
		p = readPlan(r.t, s, r.sc, Reads)
		r.plans[s.Name] = p
	}
	return p
}

// needs is what p waits for, and what of it could not be found. Finished work waits for nothing.
func (w *Waits) needs(p point) (out []point, lost []string) {
	add := func(ref string, rev uint64) {
		r, ok := tree.ParseRef(ref)
		r.Rev = cmp.Or(r.Rev, int(rev))
		q, why := w.follow(p.in, r)
		if !ok || r.Issue != 0 {
			why = ref + " is not a brief or a milestone"
		}
		if why != "" {
			lost = append(lost, why)
		} else {
			out = append(out, q)
		}
	}
	if p.ref.Milestone != "" {
		r, why, _ := p.record()
		if r == nil {
			return nil, []string{why}
		}
		for _, x := range r.contributes {
			add(x.LogicalKey, x.Revision)
		}
		for _, x := range r.requires {
			add(pin(x), 0)
		}
		return out, lost
	}
	b := p.in.t.ByID[p.ref.ID]
	switch b.State.Status {
	case fact.Verified, fact.Done, fact.Withdrawn:
		return nil, nil
	}
	for _, ref := range slices.Concat(b.Depends, b.Milestones) {
		add(ref, 0)
	}
	return out, lost
}

// reach is p and all that it leads to, and what of that could not be found.
func (w *Waits) reach(p point) (out []point, lost []string) {
	out = []point{p}
	seen := map[point]bool{p: true}
	for i := 0; i < len(out); i++ {
		to, not := w.needs(out[i])
		lost = append(lost, not...)
		for _, q := range to {
			if !seen[q] {
				seen[q] = true
				out = append(out, q)
			}
		}
	}
	return out, lost
}

// circular reports whether something that p leads to waits for p.
func (w *Waits) circular(p point) bool {
	all, _ := w.reach(p)
	return slices.ContainsFunc(all, func(q point) bool {
		to, _ := w.needs(q)
		return slices.Contains(to, p)
	})
}

// State is what holds the work that waits for ref: Fail while something is known to be left, Pass once it is
// reached, and otherwise Unknown.
func (w *Waits) State(ref string) (fact.Result, string) {
	p, why := w.milestone(ref)
	if why != "" {
		return fact.Unknown, why
	}
	return w.state(p)
}

func (w *Waits) milestone(ref string) (point, string) {
	r, ok := tree.ParseRef(ref)
	if !ok || r.Milestone == "" || r.Rev == 0 {
		return point{}, "not a versioned milestone reference"
	}
	return w.follow(w.own, r)
}

func (w *Waits) state(p point) (fact.Result, string) {
	if s, ok := w.states[p]; ok {
		return s.is, s.why
	}
	r, why, _ := p.record()
	if r == nil {
		return fact.Unknown, why
	}
	if w.circular(p) {
		return fact.Fail, p.String() + " waits for itself"
	}
	to, lost := w.needs(p)
	s := state{fact.Unknown, "whether " + p.String() + " was accepted could not be checked"}
	switch is, why := accepted(w.Accepted, r.ref()); is {
	case satisfied:
		s = state{is: fact.Pass}
		stream, _, _ := strings.Cut(p.ref.Milestone, ":")
		pl := p.in.plans[stream]
		for _, u := range pl.unknown {
			// What is open about another milestone's record is no matter here; a page that is no record may hide one.
			if !slices.ContainsFunc(pl.records, func(o record) bool { return o.path == u.path && o.path != r.path }) {
				s = state{fact.Unknown, "the records of " + p.String() + " could not all be read: " + u.path + ": " + u.why}
				break
			}
		}
	case unsatisfied:
		s = state{fact.Fail, p.String() + ": " + why}
	}
	if len(lost) > 0 && s.is != fact.Fail {
		s = state{fact.Unknown, lost[0]}
	}
	for _, q := range slices.Backward(to) { // the first that is left is named
		if q.ref.Milestone == "" {
			if at := q.in.t.ByID[q.ref.ID].State.Status; at != fact.Done {
				s = state{fact.Fail, q.String() + " is " + string(at)}
			}
		} else if is, why := w.state(q); is == fact.Fail || is != fact.Pass && s.is != fact.Fail {
			s = state{is, why}
		}
	}
	w.states[p] = s
	return s.is, s.why
}

// Look tells whether a brief may name ref as something it waits for. Fail: there is no such milestone, or one
// that waits for itself keeps it from ever being reached. Unknown: not all that it leads to was found.
func (w *Waits) Look(ref string) (fact.Result, string) {
	p, why := w.milestone(ref)
	if why != "" {
		return fact.Unknown, why
	}
	if r, why, absent := p.record(); absent {
		return fact.Fail, why
	} else if r == nil {
		return fact.Unknown, why
	}
	all, lost := w.reach(p)
	for _, q := range all {
		if q.ref.Milestone != "" && w.circular(q) {
			return fact.Fail, q.String() + " waits for itself"
		}
	}
	if len(lost) > 0 {
		return fact.Unknown, lost[0]
	}
	return fact.Pass, ""
}

// Circles lists the milestones of a stream here that wait for themselves.
func (w *Waits) Circles(s *tree.Stream) (out []string) {
	if w.own.err != nil {
		return nil
	}
	pl := w.own.plan(s)
	if pl == nil {
		return nil
	}
	for _, r := range pl.records {
		x, _ := tree.ParseRef(r.ref())
		if p := (point{w.own, tree.Ref{Milestone: x.Milestone, Rev: x.Rev}}); w.circular(p) {
			out = append(out, p.String())
		}
	}
	return out
}
