package handoff

import (
	"slices"
	"sort"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// The scope of a receipt without and with product bindings.
const (
	ArchitectureOnly = "architecture-only coverage: product alignment unchecked (no product binding is unchecked, not aligned)"
	ProductAssessed  = "architecture and product-binding coverage: product alignment is a projection over each brief's declared outcome-revision; " +
		"an unbound or undiscovered binding is unknown, never aligned"
)

const (
	unread    = "source unavailable to this run: could-not-check, scoped to this source"
	partial   = "partial"
	declared  = "declared-edge"
	guideline = "guideline-enumeration"
	proposal  = "approved-proposals"
	prose     = "prose-candidate"
	readSet   = "read-set"
)

type sourceFile struct {
	at, path, role string
	in             workref.Identity
	raw            []byte
}

type index struct {
	*Snapshot
	by     string
	briefs map[string]*brief
	ids    []string
	all    []sourceFile
	terms  []string
	twice  []string // the briefs whose id another one holds
}

func (s *Snapshot) index() *index {
	ix := &index{Snapshot: s, by: name(s.by), briefs: map[string]*brief{}, terms: slices.Clone(s.Terms)}
	for _, c := range s.target.Contracts {
		ix.terms = append(ix.terms, c.Name)
	}
	slices.Sort(ix.terms)
	ix.terms = slices.Compact(ix.terms)
	for _, src := range s.Sources {
		files, states := s.files[src.ID], map[string]map[string]string{}
		paths := kit.SortedKeys(files)
		for _, p := range paths {
			ix.all = append(ix.all, sourceFile{src.ID + ":" + escape(p), p, src.Role, workref.Identity{Cell: src.Cell, Repo: src.Repo}, files[p]})
			if m := readmePath.FindStringSubmatch(p); m != nil {
				states[m[1]] = lifecycles(files[p])
			}
		}
		for _, f := range ix.all[len(ix.all)-len(paths):] {
			m := briefPath.FindStringSubmatch(f.path)
			if m == nil || f.role != "plan" {
				continue
			}
			f.in.Stream, f.in.Number = m[1], m[2]
			b := readBrief(f.in, f.at, f.path, f.raw)
			if kept := ix.briefs[b.id]; kept != nil {
				ix.twice = append(ix.twice, "duplicate: brief id "+b.id+" is held by "+kept.file+"; "+b.file+" is ignored")
				continue
			}
			if state, ok := states[m[1]][m[2]]; ok {
				b.lifecycle = state
			}
			ix.briefs[b.id] = b
		}
	}
	ix.ids = kit.SortedKeys(ix.briefs)
	return ix
}

// unavailable says whether the brief is of a plan that could not be read.
func (ix *index) unavailable(id string) bool {
	of, _ := qualified(id, nil)
	for _, src := range ix.Sources {
		if src.Role == "plan" && src.Cell == of.Cell && src.Repo == of.Repo {
			return ix.files[src.ID] == nil
		}
	}
	return false
}

func (ix *index) mentions(s string) bool {
	return slices.ContainsFunc(ix.terms, func(t string) bool { return mentions(s, t) })
}

// next is the unfinished brief that takes a new obligation of a delivered one, and why.
func (ix *index) next(b *brief) (id, why string) {
	var follow, owners []string
	for _, o := range ix.ids {
		if other := ix.briefs[o]; o != b.id && other.unfinished() && slices.Contains(other.depends, b.id) {
			follow = append(follow, o)
		}
	}
	for _, o := range b.unblocks {
		if other := ix.briefs[o]; other != nil && other.unfinished() {
			follow = append(follow, o)
		}
	}
	for _, e := range ix.Edges {
		if o := ix.briefs[e.Subject]; e.Edge == "owns" && e.Subject != b.id && o != nil && o.unfinished() {
			owners = append(owners, e.Subject)
		}
	}
	if len(follow) > 0 {
		return slices.Min(follow), "linked follow-on"
	}
	if len(owners) > 0 {
		return slices.Min(owners), "unfinished owner"
	}
	return "", ""
}

type candidate struct {
	rank int
	Relationship
}

// Discover makes the receipt of a snapshot.
func Discover(s *Snapshot) (*Handoff, error) { return s.index().discover() }

func (ix *index) discover() (*Handoff, error) {
	h := &Handoff{Schema: SchemaV1, DeclaredBy: ix.by, Target: ix.target}
	found := map[string]candidate{}
	offer := func(id string, rank int, basis, edge, where string) {
		if old, ok := found[id]; id != ix.by && (!ok || rank < old.rank) {
			found[id] = candidate{rank, Relationship{Basis: basis, Edge: edge, Locator: where}}
		}
	}
	h.Discovery.Coverage.State = "complete"
	query := func(rule string, with map[string]string, results []string) []string {
		slices.Sort(results)
		results = slices.Compact(results)
		q := Query{Rule: rule, Version: "v1", Parameters: with, Results: results}
		if len(results) > maxResults {
			q.Results, q.Truncated = results[:maxResults], true
			h.Discovery.Coverage.State = partial
		}
		h.Discovery.Queries = append(h.Discovery.Queries, q)
		return q.Results
	}

	var res []string
	for _, e := range ix.Edges {
		version := e.Version
		if version == "" {
			version = "-"
		}
		res = append(res, e.Subject+";"+e.Edge+";"+e.Term+";"+e.Locator+"@"+version)
		offer(e.Subject, 0, "declared", e.Edge, e.Locator)
	}
	query(declared, map[string]string{"source": "snapshot"}, res)

	res = nil
	plan := func(of, edge, to, found, as, where string) {
		res = append(res, of+";"+edge+";"+to)
		offer(found, 2, "observed", as, where+"#"+edge)
	}
	for _, id := range ix.ids {
		b := ix.briefs[id]
		if slices.Contains(b.depends, ix.by) {
			plan(id, "depends", ix.by, id, "consumes", b.file)
		}
		if slices.Contains(b.unblocks, ix.by) {
			plan(id, "unblocks", ix.by, id, "provides", b.file)
		}
	}
	if own := ix.briefs[ix.by]; own != nil {
		for _, d := range own.depends {
			plan(ix.by, "depends", d, d, "provides", own.file)
		}
		for _, u := range own.unblocks {
			plan(ix.by, "unblocks", u, u, "consumes", own.file)
		}
	}
	query("plan-edge", map[string]string{"edges": "depends,unblocks"}, res)

	res = nil
	terms := map[string]string{"terms": strings.Join(ix.terms, ",")}
	for _, id := range ix.ids {
		if b := ix.briefs[id]; slices.ContainsFunc(b.consumers, ix.mentions) {
			res = append(res, id)
			offer(id, 1, "declared", "changes", b.file+"#consumers")
		}
	}
	query("consumers-field", terms, res)
	query("directory-enumeration", map[string]string{"pattern": "docs/streams/<stream>/brief-<NN>-*.md"}, slices.Clone(ix.ids))

	var texts, read, rules []string
	named := map[string]*brief{}
	for _, f := range ix.all {
		read = append(read, f.at+"@"+blob(f.raw))
		if f.role != "plan" {
			rules = append(rules, f.at+"@"+blob(f.raw))
			continue
		}
		if readmePath.MatchString(f.path) || !ix.mentions(string(f.raw)) {
			continue
		}
		entry := f.at
		if m := briefPath.FindStringSubmatch(f.path); m != nil {
			f.in.Stream, f.in.Number = m[1], m[2]
			if b := ix.briefs[name(f.in)]; b != nil && b.path == f.path {
				entry, named[b.id] = b.id, b
			}
		}
		texts = append(texts, entry)
	}
	for _, r := range query(prose, terms, texts) {
		if b := named[r]; b != nil {
			offer(r, 3, "inferred", "consumes", b.file)
		}
	}
	query(guideline, map[string]string{"role": "guideline"}, rules)
	res = nil
	for i, p := range ix.proposals {
		if p.Target.State == approved {
			res = append(res, escape(ix.Proposals[i])+"@"+p.Digest())
		}
	}
	query(proposal, map[string]string{"state": approved}, res)
	query(readSet, map[string]string{"files": "regular .md files under each available source"}, read)
	if ix.Product == nil {
		query("coverage-scope", map[string]string{"scope": "architecture", "product-alignment": "unchecked"}, []string{"architecture"})
	} else {
		query("coverage-scope", map[string]string{"scope": "architecture,product-binding", "product-alignment": "assessed"},
			[]string{"architecture", "product-binding"})
	}

	ix.cover(&h.Discovery)
	for _, id := range kit.SortedKeys(found) {
		im := ix.impact(id, found[id].Relationship)
		if im.Lifecycle == "withdrawn" {
			h.Schema = SchemaV2
		}
		h.Impacts = append(h.Impacts, im)
		if b := ix.briefs[id]; b != nil {
			h.History = append(h.History, b.history()...)
		}
		for _, c := range ix.Claims {
			if c.Subject == id {
				h.ActiveWork = append(h.ActiveWork, ActiveWork{c.Subject, c.Claim, c.BriefRevision, c.ObservedAt, c.Owner, c.Checkpoint, "reconcile", false})
			}
		}
	}
	sort.SliceStable(h.ActiveWork, func(i, j int) bool {
		a, b := h.ActiveWork[i], h.ActiveWork[j]
		return a.Subject < b.Subject || a.Subject == b.Subject && a.Claim < b.Claim
	})
	h.Discovery.DependencySlice = ix.needs()
	if ix.Product != nil {
		h.Product, h.Schema = ix.product(h.Impacts), SchemaV3
	}
	h.Readiness = Readiness{Unresolved: h.unresolved(), DecidingRole: ix.DecidingRole, Prerequisites: ix.prerequisites(h)}
	h.Readiness.Facts = Facts{SourceAvailable: len(h.Discovery.Coverage.Unavailable) == 0, ProposalApproved: h.Target.State == approved}
	h.Readiness.NextAct = h.nextAct()
	return h.settle()
}

func (ix *index) cover(d *Discovery) {
	for _, src := range ix.Sources {
		rec := Source{ID: src.ID, Membership: "included", Reason: src.Role + " source in the authorized universe"}
		if src.Required {
			rec.Reason = "required " + rec.Reason
		}
		if files := ix.files[src.ID]; files == nil {
			d.Coverage.Unavailable = append(d.Coverage.Unavailable, Unavailable{Source: src.ID, Reason: unread})
			d.Coverage.State = partial
		} else {
			var list strings.Builder
			for _, p := range kit.SortedKeys(files) {
				list.WriteString(escape(p) + "\x00" + blob(files[p]) + "\n")
			}
			revision := sha256Hex([]byte(list.String()))
			rec.Revision = &revision
			d.Coverage.Enumerated = append(d.Coverage.Enumerated, src.ID)
		}
		d.Sources = append(d.Sources, rec)
	}
}

func (ix *index) impact(id string, rel Relationship) Impact {
	im := Impact{Subject: id, Lifecycle: "unknown", Relationship: rel, Disposition: "unresolved",
		Reason: "found by " + rel.Basis + " " + rel.Edge + " edge; "}
	b := ix.briefs[id]
	if b == nil {
		if ix.unavailable(id) {
			im.Reason += "its source is unavailable: could-not-check"
		} else {
			im.Reason += "no brief with this identity is enumerated in the snapshot"
		}
		return im
	}
	im.Lifecycle = b.lifecycle
	im.Reason += "needs an author disposition"
	if b.evidence {
		where := b.file + "#evidence"
		im.Evidence = &where
	}
	if b.delivered() {
		if to, why := ix.next(b); to != "" {
			im.Disposition = "retain"
			im.Reason = "delivered with populated Evidence: left unchanged; a new obligation routes to " + to + " (" + why + ")"
		} else {
			im.Reason = "delivered with populated Evidence and no unfinished owner or linked follow-on: a new follow-on brief is needed"
		}
	}
	return im
}

// needs is everything that the declaring brief depends on.
func (ix *index) needs() []string {
	seen := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		if b := ix.briefs[id]; b != nil {
			for _, d := range b.depends {
				if !seen[d] {
					seen[d] = true
					walk(d)
				}
			}
		}
	}
	walk(ix.by)
	delete(seen, ix.by)
	return kit.SortedKeys(seen)
}

func (h *Handoff) unresolved() (out []string) {
	for _, im := range h.Impacts {
		if im.Disposition == "unresolved" {
			out = append(out, im.Subject)
		}
	}
	return out
}

func (ix *index) prerequisites(h *Handoff) []string {
	out := h.Product.scope()
	for _, src := range ix.Sources {
		if ix.files[src.ID] == nil {
			which := "source "
			if src.Required {
				which = "required source "
			}
			out = append(out, "hold: "+which+src.ID+" unavailable: could-not-check, scoped to this source")
		}
	}
	for _, q := range h.Discovery.Queries {
		if q.Truncated {
			out = append(out, "partial: query "+q.Rule+" truncated at the result limit")
		}
	}
	return append(out, ix.twice...)
}

func (h *Handoff) nextAct() string {
	switch {
	case len(h.Readiness.Unresolved) > 0 || h.Discovery.Coverage.State != "complete":
		return "explore"
	case h.Target.State != approved:
		return "approve"
	}
	return "publish"
}
