package handoff

import (
	"reflect"
	"slices"
	"strings"
)

// A Finding says what changed since the prior receipt. Its class is one of classes, in order of report: hold (could
// not be checked), reconcile (a conclusion depends on it), assess (product drift), preserved and ignored (nothing does).
type Finding struct {
	Scope  string `json:"scope"`
	Class  string `json:"class"`
	Reason string `json:"reason"`
}

var classes = []string{"hold", "reconcile", "assess", "preserved", "ignored"}

type Rechecked struct {
	Receipt  *Handoff
	Findings []Finding
}

func (r *Rechecked) Has(class string) bool {
	return slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.Class == class })
}

// Discover makes a receipt for a snapshot.
func Discover(s *Snapshot) (*Handoff, error) { return newIndex(s).discover() }

// Recheck compares a receipt with a newer snapshot. Its own receipt keeps the prior dispositions of what did not change.
func Recheck(prior *Handoff, s *Snapshot) (*Rechecked, error) { return newIndex(s).recheck(prior) }

type comparison struct {
	*index
	prior, fresh *Handoff
	Rechecked
	touched  map[string]bool // subjects needing reconciliation
	held     map[string]bool // prior subjects in unavailable sources
	explains map[string]bool // files some finding already accounts for
}

func (ix *index) recheck(prior *Handoff) (*Rechecked, error) {
	fresh, err := ix.discover()
	if err != nil {
		return nil, err
	}
	was, is := prior.Readiness.DecidingRole, fresh.Readiness.DecidingRole
	if prior.DeclaredBy != fresh.DeclaredBy {
		return nil, snapshotErr("prior receipt is declared by %s, the snapshot by %s", prior.DeclaredBy, fresh.DeclaredBy)
	}
	if prior.Product != nil && fresh.Product == nil {
		return nil, snapshotErr("the prior receipt carries product bindings but the snapshot supplies no product input: " +
			"they cannot be rechecked, and dropping them would lose their dispositions")
	}
	if err := checkProduct(prior.Product, was); err != nil {
		return nil, err
	}
	if prior.Product != nil && len(prior.Product.Dispositions) > 0 && was != is {
		return nil, snapshotErr("the snapshot changes the deciding role from %s to %s, but the prior receipt carries product dispositions "+
			"recorded by %s: they cannot be carried under another deciding role; discover a fresh receipt", was, is, was)
	}
	c := &comparison{index: ix, prior: prior, fresh: fresh, touched: map[string]bool{}, held: map[string]bool{}, explains: map[string]bool{}}
	c.compare()
	c.compareProduct()
	c.Receipt = c.merge()
	slices.SortStableFunc(c.Findings, func(a, b Finding) int {
		if a.Class != b.Class {
			return slices.Index(classes, a.Class) - slices.Index(classes, b.Class)
		}
		return strings.Compare(a.Scope, b.Scope)
	})
	return &c.Rechecked, nil
}

func (c *comparison) add(scope, class, reason string) {
	c.Findings = append(c.Findings, Finding{scope, class, reason})
}

func (c *comparison) reconcile(id, reason string) {
	c.touched[id] = true
	c.add("subject:"+id, "reconcile", reason)
}

func (c *comparison) touchAll() {
	for _, im := range c.fresh.Impacts {
		c.touched[im.Subject] = true
	}
}

func (h *Handoff) query(rule string) Query {
	for _, q := range h.Discovery.Queries {
		if q.Rule == rule {
			return q
		}
	}
	return Query{}
}

// byLocator splits <locator>@<revision> results.
func (q Query) byLocator() map[string]string {
	m := map[string]string{}
	for _, r := range q.Results {
		i := strings.LastIndexByte(r, '@')
		if i < 0 {
			m[r] = ""
			continue
		}
		m[r[:i]] = r[i+1:]
	}
	return m
}

func (h *Handoff) impacts() map[string]Impact {
	m := map[string]Impact{}
	for _, im := range h.Impacts {
		m[im.Subject] = im
	}
	return m
}

func (c *comparison) compare() {
	for _, src := range c.sources {
		if src.unavailable {
			c.add("source:"+src.ID, "hold", unavailableReason)
		}
	}
	for _, im := range c.prior.Impacts {
		c.held[im.Subject] = c.unavailable(im.Subject)
	}
	c.holdPartial("prior", c.prior)
	c.holdPartial("snapshot", c.fresh)
	if !reflect.DeepEqual(c.prior.Target, c.fresh.Target) {
		c.add("target", "reconcile", "the selected target, its approval or its transition changed")
		c.touchAll()
	}
	c.compareEntries("guideline-enumeration", "guideline:", "guideline")
	c.compareEntries("approved-proposals", "proposal:", "approved proposal")
	for _, p := range c.proposals {
		if p.Target.State != "approved" {
			c.add("proposal:"+escapePath(p.locator), "ignored", "an unapproved rival proposal cannot invalidate approved work")
		}
	}
	edges := func(h *Handoff) map[string][]string {
		m := map[string][]string{}
		for _, r := range h.query("declared-edge").Results {
			id, _, _ := strings.Cut(r, ";")
			m[id] = append(m[id], r)
		}
		return m
	}
	wasEdges, isEdges := edges(c.prior), edges(c.fresh)
	for _, id := range unionKeys(wasEdges, isEdges) {
		if !slices.Equal(wasEdges[id], isEdges[id]) {
			c.reconcile(id, "a declared semantic owner, producer version or planned replacement changed")
		}
	}

	priorSet, freshSet := c.prior.query("read-set"), c.fresh.query("read-set")
	priorRead, freshRead := priorSet.byLocator(), freshSet.byLocator()
	outside := func(locator string) string {
		if _, read := priorRead[locator]; locator == "" || !read && !priorSet.Truncated {
			return " outside the prior read set"
		}
		return ""
	}
	was, is := c.prior.impacts(), c.fresh.impacts()
	for _, id := range unionKeys(was, is) {
		p, inPrior := was[id]
		f, inFresh := is[id]
		b, locator := c.briefs[id], ""
		if b != nil {
			locator = b.locator("")
			c.explains[locator] = true
		}
		rev, read := priorRead[locator]
		switch {
		case c.held[id]:
		case !inPrior:
			c.reconcile(id, "new consumer"+outside(locator))
		case !inFresh:
			c.reconcile(id, "consumer no longer found")
		case p.Relationship != f.Relationship || p.Lifecycle != f.Lifecycle || !reflect.DeepEqual(p.Evidence, f.Evidence):
			c.reconcile(id, "relationship, lifecycle or evidence changed")
		case b == nil || read && rev == blobID(b.raw):
		case !read && priorSet.Truncated:
			c.touched[id] = true
			c.add("subject:"+id, "hold",
				"the prior receipt's read set was truncated before this brief, so its revision cannot be compared: could-not-check")
		default:
			c.reconcile(id, "the brief changed since the prior receipt")
		}
	}
	for _, r := range c.fresh.query("prose-candidate").Results {
		if _, known := is[r]; !known && !slices.Contains(c.prior.query("prose-candidate").Results, r) {
			c.explains[r] = true
			c.add("prose:"+r, "reconcile", "new prose candidate"+outside(r))
		}
	}
	if !reflect.DeepEqual(c.prior.Discovery.DependencySlice, c.fresh.Discovery.DependencySlice) {
		c.add("dependency-slice", "reconcile", "the declaring brief's dependency slice changed")
	}
	for _, at := range unionKeys(priorRead, freshRead) {
		p, inPrior := priorRead[at]
		f, inFresh := freshRead[at]
		if p != f && !c.explains[at] && !c.unread(at) && (inPrior || !priorSet.Truncated) && (inFresh || !freshSet.Truncated) {
			c.add("file:"+at, "preserved", "unrelated edit: no conclusion depends on it")
		}
	}
}

// holdPartial: a receipt over partial coverage can never be confirmed current.
func (c *comparison) holdPartial(side string, h *Handoff) {
	cov, stated := h.Discovery.Coverage, false
	for _, q := range h.Discovery.Queries {
		if q.Truncated {
			stated = true
			c.add("coverage:"+side+":"+q.Rule, "hold",
				"query truncated at the result limit: coverage is partial, so the receipt cannot be confirmed current")
		}
	}
	for _, u := range cov.Unavailable {
		stated = true
		if side == "prior" { // the snapshot's own already hold as source:<id>
			c.add("coverage:prior:source:"+u.Source, "hold",
				"the prior receipt could not read this source, so its conclusions there were never checked: could-not-check")
		}
	}
	if !stated && cov.State != "complete" {
		c.add("coverage:"+side, "hold", "coverage is "+cov.State+", not complete: could-not-check")
	}
}

// unread reports whether a locator lies in a source this run could not read.
func (c *comparison) unread(locator string) bool {
	id, _, _ := strings.Cut(locator, ":")
	return slices.ContainsFunc(c.sources, func(s source) bool { return s.ID == id && s.unavailable })
}

// compareEntries reconciles everything when a guideline or an approved proposal came, went or changed.
func (c *comparison) compareEntries(rule, prefix, what string) {
	was, is := c.prior.query(rule).byLocator(), c.fresh.query(rule).byLocator()
	for _, k := range unionKeys(was, is) {
		c.explains[k] = true
		p, inPrior := was[k]
		f, inFresh := is[k]
		change := " changed"
		switch {
		case !inPrior && rule == "guideline-enumeration" && c.unread(k), inPrior && !inFresh && c.unread(k), inPrior && inFresh && p == f:
			continue
		case !inPrior:
			change = " added"
		case !inFresh:
			change = " removed"
		}
		c.add(prefix+k, "reconcile", what+change)
		c.touchAll()
	}
}

func (c *comparison) merge() *Handoff {
	h, was, is := *c.fresh, c.prior.impacts(), c.fresh.impacts()
	preserved := func(id string) bool {
		_, ok := was[id]
		return ok && !c.touched[id] && !c.held[id]
	}
	// Impacts starts as nil: with none at all the merged receipt is refused below, as it always was.
	h.Impacts, h.Amendments, h.History, h.ActiveWork = nil, []Amendment{}, []History{}, []ActiveWork{}
	for _, im := range c.fresh.Impacts {
		if p := was[im.Subject]; preserved(im.Subject) {
			im.Disposition, im.Reason = p.Disposition, p.Reason
		}
		h.Impacts = append(h.Impacts, im)
	}
	for _, p := range c.prior.Impacts {
		if _, seen := is[p.Subject]; c.held[p.Subject] && !seen {
			p.Disposition, p.Reason = "unresolved", "hold: its source is unavailable; the prior conclusion cannot be rechecked"
			h.Impacts = append(h.Impacts, p)
		}
	}
	slices.SortStableFunc(h.Impacts, func(a, b Impact) int { return strings.Compare(a.Subject, b.Subject) })
	for _, a := range c.prior.Amendments {
		if preserved(a.Subject) {
			h.Amendments = append(h.Amendments, a)
		}
	}
	for _, x := range c.prior.History {
		if preserved(x.Subject) || c.held[x.Subject] {
			h.History = append(h.History, x)
		}
	}
	for _, x := range c.fresh.History {
		if !preserved(x.Subject) {
			h.History = append(h.History, x)
		}
	}
	slices.SortStableFunc(h.History, func(a, b History) int { return strings.Compare(a.Subject, b.Subject) })
	claim := func(w ActiveWork) [3]string { return [3]string{w.Subject, w.Claim, w.BriefRevision} }
	bound := map[[3]string]ActiveWork{}
	for _, w := range c.prior.ActiveWork {
		bound[claim(w)] = w
	}
	for _, w := range c.fresh.ActiveWork {
		p, ok := bound[claim(w)]
		if !ok {
			c.add("active-work:"+w.Subject, "reconcile", "a claim not bound in the prior receipt")
		} else if preserved(w.Subject) {
			w = p
		}
		h.ActiveWork = append(h.ActiveWork, w)
	}
	h.Readiness.Unresolved = []string{}
	for _, im := range h.Impacts {
		if im.Disposition == "unresolved" {
			h.Readiness.Unresolved = append(h.Readiness.Unresolved, im.Subject)
		}
	}
	h.Product = c.mergeProduct()

	// The run's own lines first, then what an author added to the prior receipt, then this run's open findings.
	lines := withProductScope(c.fresh.Readiness.Prerequisites, h.Product)
	for _, l := range c.prior.Readiness.Prerequisites {
		made := slices.ContainsFunc([]string{"reconcile: ", "hold: ", "partial: ", "duplicate: "}, func(p string) bool { return strings.HasPrefix(l, p) })
		if !made && !isScope(l) {
			lines = append(lines, l)
		}
	}
	for _, f := range c.Findings {
		if f.Class == "reconcile" || f.Class == "hold" {
			lines = append(lines, f.Class+": "+f.Scope+": "+f.Reason)
		}
	}
	h.Readiness.Prerequisites = nil
	for _, l := range lines {
		if !slices.Contains(h.Readiness.Prerequisites, l) {
			h.Readiness.Prerequisites = append(h.Readiness.Prerequisites, l)
		}
	}

	act, prior := nextAct(&h), c.prior.Readiness.NextAct
	approved := h.Target.State == "approved"
	switch {
	case len(c.touched) > 0 || c.Has("reconcile"):
		act = "explore"
	case act != "explore" && (prior == "approve" && !approved || (prior == "publish" || prior == "dispatch") && approved):
		act = prior
	}
	h.Readiness.NextAct = act
	out, err := roundTrip(&h)
	if err != nil {
		c.add("receipt", "reconcile", "the merged receipt did not validate; the fresh receipt is returned: "+err.Error())
		return c.fresh
	}
	return out
}
