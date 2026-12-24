package handoff

import (
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The classes of a finding, the most serious first.
const (
	Hold      = "hold"
	Reconcile = "reconcile"
	Assess    = "assess"
	Preserved = "preserved"
	Ignored   = "ignored"
)

var classes = []string{Hold, Reconcile, Assess, Preserved, Ignored}

type Finding struct {
	Scope  string `json:"scope"`
	Class  string `json:"class"`
	Reason string `json:"reason"`
}

type comparison struct {
	*index
	prior, fresh  *Handoff
	findings      []Finding
	touched, held map[string]bool // subjects that changed, and those whose source cannot be read
	explained     map[string]bool // files whose change another finding covers
	was, now      map[string]Impact
}

// Recheck compares a receipt with one made of the snapshot now. It returns what differs, and the receipt that keeps every
// conclusion of the prior one that still holds.
func Recheck(prior *Handoff, s *Snapshot) (*Handoff, []Finding, error) {
	return s.index().recheck(prior)
}

func (ix *index) recheck(prior *Handoff) (*Handoff, []Finding, error) {
	fresh, err := ix.discover()
	if err != nil {
		return nil, nil, err
	}
	was, now := prior.Readiness.DecidingRole, fresh.Readiness.DecidingRole
	switch {
	case prior.DeclaredBy != fresh.DeclaredBy:
		return nil, nil, bad("prior receipt is declared by %s, the snapshot by %s", prior.DeclaredBy, fresh.DeclaredBy)
	case prior.Product != nil && fresh.Product == nil:
		return nil, nil, bad("the prior receipt carries product bindings but the snapshot supplies no product input: " +
			"they cannot be rechecked, and dropping them would lose their dispositions")
	case prior.Product != nil && len(prior.Product.Dispositions) > 0 && was != now:
		return nil, nil, bad("the snapshot changes the deciding role from %s to %s, but the prior receipt carries product dispositions recorded by %s: "+
			"they cannot be carried under another deciding role; discover a fresh receipt", was, now, was)
	}
	c := &comparison{index: ix, prior: prior, fresh: fresh, touched: map[string]bool{}, held: map[string]bool{}, explained: map[string]bool{},
		was: prior.bySubject(), now: fresh.bySubject()}
	c.compare()
	c.compareProduct()
	merged := c.merge()
	sort.SliceStable(c.findings, func(i, j int) bool {
		a, b := c.findings[i], c.findings[j]
		if a.Class != b.Class {
			return slices.Index(classes, a.Class) < slices.Index(classes, b.Class)
		}
		return a.Scope < b.Scope
	})
	return merged, c.findings, nil
}

func (c *comparison) add(scope, class, reason string) {
	c.findings = append(c.findings, Finding{scope, class, reason})
}

func (c *comparison) change(id, reason string) {
	c.touched[id] = true
	c.add("subject:"+id, Reconcile, reason)
}

func (c *comparison) touchAll() {
	for id := range c.now {
		c.touched[id] = true
	}
}

func (h *Handoff) bySubject() map[string]Impact {
	out := map[string]Impact{}
	for _, im := range h.Impacts {
		out[im.Subject] = im
	}
	return out
}

func (h *Handoff) query(rule string) Query {
	for _, q := range h.Discovery.Queries {
		if q.Rule == rule {
			return q
		}
	}
	return Query{}
}

// versions splits the "<what>@<version>" results of a query.
func (h *Handoff) versions(rule string) map[string]string {
	out := map[string]string{}
	for _, r := range h.query(rule).Results {
		what, version := r, ""
		if i := strings.LastIndexByte(r, '@'); i >= 0 {
			what, version = r[:i], r[i+1:]
		}
		out[what] = version
	}
	return out
}

// owners groups the declared edges by subject.
func (h *Handoff) owners() map[string]string {
	out := map[string]string{}
	for _, r := range h.query(declared).Results {
		id, _, _ := strings.Cut(r, ";")
		out[id] += r + "\n"
	}
	return out
}

func union[A, B any](a map[string]A, b map[string]B) []string {
	keys := append(kit.SortedKeys(a), kit.SortedKeys(b)...)
	slices.Sort(keys)
	return slices.Compact(keys)
}

func (c *comparison) unread(file string) bool {
	id, _, _ := strings.Cut(file, ":")
	return c.files[id] == nil && slices.ContainsFunc(c.fresh.Discovery.Sources, func(s Source) bool { return s.ID == id })
}

func (c *comparison) compare() {
	for _, u := range c.fresh.Discovery.Coverage.Unavailable {
		c.add("source:"+u.Source, Hold, unread)
	}
	for id := range c.was {
		if c.unavailable(id) {
			c.held[id] = true
		}
	}
	c.coverage("prior", c.prior)
	c.coverage("snapshot", c.fresh)
	if !reflect.DeepEqual(c.prior.Target, c.fresh.Target) {
		c.add("target", Reconcile, "the selected target, its approval or its transition changed")
		c.touchAll()
	}
	c.entries(guideline, "guideline:", "guideline")
	c.entries(proposal, "proposal:", "approved proposal")
	for i, p := range c.proposals {
		if p.Target.State != approved {
			c.add("proposal:"+escape(c.Proposals[i]), Ignored, "an unapproved rival proposal cannot invalidate approved work")
		}
	}
	before, after := c.prior.owners(), c.fresh.owners()
	for _, id := range union(before, after) {
		if before[id] != after[id] {
			c.change(id, "a declared semantic owner, producer version or planned replacement changed")
		}
	}

	before, after = c.prior.versions(readSet), c.fresh.versions(readSet)
	wasCut, nowCut := c.prior.query(readSet).Truncated, c.fresh.query(readSet).Truncated
	outside := func(file string) string {
		if _, read := before[file]; read || wasCut && file != "" {
			return ""
		}
		return " outside the prior read set"
	}
	for _, id := range union(c.was, c.now) {
		p, inPrior := c.was[id]
		f, inFresh := c.now[id]
		b, file := c.briefs[id], ""
		if b != nil {
			file = b.file
			c.explained[file] = true
		}
		version, read := before[file]
		switch {
		case c.held[id]:
		case !inPrior:
			c.change(id, "new consumer"+outside(file))
		case !inFresh:
			c.change(id, "consumer no longer found")
		case p.Relationship != f.Relationship || p.Lifecycle != f.Lifecycle || !same(p.Evidence, f.Evidence):
			c.change(id, "relationship, lifecycle or evidence changed")
		case b == nil || read && version == blob(b.raw):
		case !read && wasCut:
			c.touched[id] = true
			c.add("subject:"+id, Hold, "the prior receipt's read set was truncated before this brief, so its revision cannot be compared: could-not-check")
		default:
			c.change(id, "the brief changed since the prior receipt")
		}
	}
	for _, r := range c.fresh.query(prose).Results {
		if _, known := c.now[r]; known || slices.Contains(c.prior.query(prose).Results, r) {
			continue
		}
		c.explained[r] = true
		why := "new prose candidate"
		if _, read := before[r]; !read && !wasCut {
			why += " outside the prior read set"
		}
		c.add("prose:"+r, Reconcile, why)
	}
	if !slices.Equal(c.prior.Discovery.DependencySlice, c.fresh.Discovery.DependencySlice) {
		c.add("dependency-slice", Reconcile, "the declaring brief's dependency slice changed")
	}
	for _, file := range union(before, after) {
		p, inPrior := before[file]
		f, inFresh := after[file]
		if p == f || c.explained[file] || c.unread(file) || !inPrior && wasCut || !inFresh && nowCut {
			continue
		}
		c.add("file:"+file, Preserved, "unrelated edit: no conclusion depends on it")
	}
}

// coverage holds a receipt that says it is partial.
func (c *comparison) coverage(side string, h *Handoff) {
	whole := true
	for _, q := range h.Discovery.Queries {
		if q.Truncated {
			whole = false
			c.add("coverage:"+side+":"+q.Rule, Hold,
				"query truncated at the result limit: coverage is partial, so the receipt cannot be confirmed current")
		}
	}
	cover := h.Discovery.Coverage
	for _, u := range cover.Unavailable {
		whole = false
		if h == c.prior {
			c.add("coverage:prior:source:"+u.Source, Hold,
				"the prior receipt could not read this source, so its conclusions there were never checked: could-not-check")
		}
	}
	if whole && cover.State != "complete" {
		c.add("coverage:"+side, Hold, "coverage is "+cover.State+", not complete: could-not-check")
	}
}

func (c *comparison) entries(rule, prefix, what string) {
	before, after := c.prior.versions(rule), c.fresh.versions(rule)
	for _, k := range union(before, after) {
		c.explained[k] = true
		was, inPrior := before[k]
		now, inFresh := after[k]
		switch {
		case inPrior && inFresh && was == now:
			continue
		case !(inPrior && inFresh) && c.unread(k) && (inPrior || rule == guideline):
			continue
		case !inPrior:
			c.add(prefix+k, Reconcile, what+" added")
		case !inFresh:
			c.add(prefix+k, Reconcile, what+" removed")
		default:
			c.add(prefix+k, Reconcile, what+" changed")
		}
		c.touchAll()
	}
}

func (c *comparison) merge() *Handoff {
	h := *c.fresh
	kept := func(id string) bool {
		_, ok := c.was[id]
		return ok && !c.touched[id] && !c.held[id]
	}
	h.Impacts, h.History, h.Amendments, h.ActiveWork = nil, nil, nil, nil
	for _, im := range c.fresh.Impacts {
		if p := c.was[im.Subject]; kept(im.Subject) {
			im.Disposition, im.Reason = p.Disposition, p.Reason
		}
		h.Impacts = append(h.Impacts, im)
	}
	for _, p := range c.prior.Impacts {
		if _, found := c.now[p.Subject]; c.held[p.Subject] && !found {
			p.Disposition = "unresolved"
			p.Reason = "hold: its source is unavailable; the prior conclusion cannot be rechecked"
			h.Impacts = append(h.Impacts, p)
		}
	}
	sort.SliceStable(h.Impacts, func(i, j int) bool { return h.Impacts[i].Subject < h.Impacts[j].Subject })
	for _, a := range c.prior.Amendments {
		if kept(a.Subject) {
			h.Amendments = append(h.Amendments, a)
		}
	}
	for _, x := range c.prior.History {
		if kept(x.Subject) || c.held[x.Subject] {
			h.History = append(h.History, x)
		}
	}
	for _, x := range c.fresh.History {
		if !kept(x.Subject) {
			h.History = append(h.History, x)
		}
	}
	sort.SliceStable(h.History, func(i, j int) bool { return h.History[i].Subject < h.History[j].Subject })
	for _, w := range c.fresh.ActiveWork {
		known := false
		for _, p := range slices.Backward(c.prior.ActiveWork) {
			if p.Subject == w.Subject && p.Claim == w.Claim && p.BriefRevision == w.BriefRevision {
				if known = true; kept(w.Subject) {
					w = p
				}
				break
			}
		}
		if !known {
			c.add("active-work:"+w.Subject, Reconcile, "a claim not bound in the prior receipt")
		}
		h.ActiveWork = append(h.ActiveWork, w)
	}
	h.Readiness.Unresolved = h.unresolved()
	h.Product = c.mergeProduct()
	h.Readiness.Prerequisites = c.mergePrerequisites(h.Product)
	h.Readiness.NextAct = c.mergeNextAct(&h)
	out, err := h.settle()
	if len(h.Impacts) == 0 { // an old mistake: a receipt without impacts is never admitted
		err = unfit(refuse(ruleType, "$.impacts", "want array, got null"))
	}
	if err != nil {
		c.add("receipt", Reconcile, "the merged receipt did not validate; the fresh receipt is returned: "+err.Error())
		return c.fresh
	}
	return out
}

func (c *comparison) mergePrerequisites(p *Product) (out []string) {
	push := func(line string) {
		if !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	lines := func(of []string, skip ...string) {
		for _, line := range of {
			if !isScope(line) && !slices.ContainsFunc(skip, func(s string) bool { return strings.HasPrefix(line, s) }) {
				push(line)
			}
		}
	}
	for _, line := range p.scope() {
		push(line)
	}
	lines(c.fresh.Readiness.Prerequisites)
	lines(c.prior.Readiness.Prerequisites, "reconcile: ", "hold: ", "partial: ", "duplicate: ")
	for _, f := range c.findings {
		if f.Class == Reconcile || f.Class == Hold {
			push(f.Class + ": " + f.Scope + ": " + f.Reason)
		}
	}
	return out
}

// mergeNextAct keeps the prior receipt's next act where it is still allowed.
func (c *comparison) mergeNextAct(h *Handoff) string {
	act, prior := h.nextAct(), c.prior.Readiness.NextAct
	allowed := false
	switch prior {
	case "approve":
		allowed = h.Target.State != approved
	case "publish", "dispatch":
		allowed = h.Target.State == approved && len(h.Readiness.Unresolved) == 0
	}
	switch {
	case len(c.touched) > 0 || slices.ContainsFunc(c.findings, func(f Finding) bool { return f.Class == Reconcile }):
		return "explore"
	case act != "explore" && allowed:
		return prior
	}
	return act
}
