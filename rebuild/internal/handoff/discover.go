package handoff

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	// ArchitectureOnly is the scope of a receipt over a snapshot with no product section.
	ArchitectureOnly = "architecture-only coverage: product alignment unchecked (no product binding is unchecked, not aligned)"
	// ProductAssessed is the scope of a receipt over a snapshot with one.
	ProductAssessed = "architecture and product-binding coverage: product alignment is a projection over each brief's declared outcome-revision; " +
		"an unbound or undiscovered binding is unknown, never aligned"

	unavailableReason = "source unavailable to this run: could-not-check, scoped to this source"
)

// An index is a snapshot with its briefs parsed.
type index struct {
	*Snapshot
	briefs map[string]*brief
	ids    []string // of the briefs, sorted
	files  []file
	terms  []string
	dups   []string // briefs left out because another file has their number
}

type file struct {
	src  *source
	path string
	raw  []byte
}

func (f file) locator() string { return f.src.locator(f.path) }

func newIndex(s *Snapshot) *index {
	ix := &index{Snapshot: s, briefs: map[string]*brief{}, terms: slices.Clone(s.Terms)}
	for _, c := range s.target.Contracts {
		ix.terms = append(ix.terms, c.Name)
	}
	ix.terms = sortedSet(ix.terms)
	for i := range s.sources {
		src := &s.sources[i]
		paths := kit.SortedKeys(src.files)
		lifecycles := map[string]map[string]string{}
		for _, p := range paths {
			ix.files = append(ix.files, file{src, p, src.files[p]})
			if m := readmePathRe.FindStringSubmatch(p); m != nil {
				lifecycles[m[1]] = readmeLifecycles(src.files[p])
			}
		}
		for _, p := range paths {
			m := briefPathRe.FindStringSubmatch(p)
			if m == nil || src.Role != "plan" {
				continue
			}
			b := parseBrief(src, p, m)
			if kept := ix.briefs[b.id]; kept != nil {
				ix.dups = append(ix.dups, "duplicate: brief id "+b.id+" is held by "+kept.locator("")+"; "+b.locator("")+" is ignored")
				continue
			}
			if lc, ok := lifecycles[m[1]][m[2]]; ok {
				b.lifecycle = lc
			}
			ix.briefs[b.id] = b
		}
	}
	ix.ids = kit.SortedKeys(ix.briefs)
	return ix
}

func sortedSet(list []string) []string {
	slices.Sort(list)
	return slices.Compact(list)
}

// unavailable reports whether the first plan source for a brief's repository could not be read.
func (ix *index) unavailable(id string) bool {
	for _, src := range ix.sources {
		if src.Role == "plan" && strings.HasPrefix(id, src.Cell+":"+src.Repo+":") {
			return src.unavailable
		}
	}
	return false
}

// route finds the unfinished brief that can take a new obligation on delivered work.
func (ix *index) route(b *brief) (to, how string) {
	var follow, owners []string
	for _, id := range ix.ids {
		o := ix.briefs[id]
		if o != b && o.unfinished() && (slices.Contains(o.depends, b.id) || slices.Contains(b.unblocks, id)) {
			follow = append(follow, id)
		}
	}
	for _, e := range ix.Edges {
		if o := ix.briefs[e.Subject]; e.Edge == "owns" && o != nil && o != b && o.unfinished() {
			owners = append(owners, o.id)
		}
	}
	switch {
	case len(follow) > 0:
		return follow[0], "linked follow-on"
	case len(owners) > 0:
		return slices.Min(owners), "unfinished owner"
	}
	return "", ""
}

func (ix *index) mentions(text string) bool {
	text = strings.ToLower(text)
	return slices.ContainsFunc(ix.terms, func(t string) bool { return hasTerm(text, strings.ToLower(t)) })
}

// discover enumerates the briefs the declaring brief's target may touch, and says of each how it was found.
func (ix *index) discover() (*Handoff, error) {
	declID := ix.DeclaredBy
	type candidate struct {
		Relationship
		rank int // lower wins: declared edge, consumers field, plan edge, prose
	}
	found := map[string]candidate{}
	offer := func(id string, rank int, basis, edge, locator string) {
		if old, ok := found[id]; id != declID && (!ok || rank < old.rank) {
			found[id] = candidate{Relationship{basis, edge, locator}, rank}
		}
	}
	var queries []Query
	query := func(rule string, parameters map[string]string, results []string) []string {
		results = sortedSet(append([]string{}, results...))
		q := Query{rule, "v1", parameters, results, len(results) > maxResults}
		q.Results = results[:min(len(results), maxResults)]
		queries = append(queries, q)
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
	query("declared-edge", map[string]string{"source": "snapshot"}, res)

	res = nil
	link := func(from *brief, field, to, other, edge string) {
		res = append(res, from.id+";"+field+";"+to)
		offer(other, 2, "observed", edge, from.locator(field))
	}
	for _, id := range ix.ids {
		b := ix.briefs[id]
		if slices.Contains(b.depends, declID) {
			link(b, "depends", declID, id, "consumes")
		}
		if slices.Contains(b.unblocks, declID) {
			link(b, "unblocks", declID, id, "provides")
		}
	}
	if decl := ix.briefs[declID]; decl != nil {
		for _, d := range decl.depends {
			link(decl, "depends", d, d, "provides")
		}
		for _, u := range decl.unblocks {
			link(decl, "unblocks", u, u, "consumes")
		}
	}
	query("plan-edge", map[string]string{"edges": "depends,unblocks"}, res)

	terms := map[string]string{"terms": strings.Join(ix.terms, ",")}
	res = nil
	for _, id := range ix.ids {
		if b := ix.briefs[id]; slices.ContainsFunc(b.consumers, ix.mentions) {
			res = append(res, id)
			offer(id, 1, "declared", "changes", b.locator("consumers"))
		}
	}
	query("consumers-field", terms, res)
	query("directory-enumeration", map[string]string{"pattern": "docs/streams/<stream>/brief-<NN>-*.md"}, ix.ids)

	res = nil
	prose, readSet, guidelines := map[string]*brief{}, []string{}, []string{}
	for _, f := range ix.files {
		entry := f.locator() + "@" + blobID(f.raw)
		readSet = append(readSet, entry)
		if f.src.Role == "guideline" {
			guidelines = append(guidelines, entry)
			continue
		}
		if readmePathRe.MatchString(f.path) || !ix.mentions(string(f.raw)) {
			continue
		}
		name := f.locator()
		if m := briefPathRe.FindStringSubmatch(f.path); m != nil {
			id := f.src.Cell + ":" + f.src.Repo + ":" + m[1] + ":" + m[2]
			if b := ix.briefs[id]; b.path == f.path {
				name, prose[id] = id, b
			}
		}
		res = append(res, name)
	}
	for _, id := range query("prose-candidate", terms, res) {
		if b := prose[id]; b != nil {
			offer(id, 3, "inferred", "consumes", b.locator(""))
		}
	}
	query("guideline-enumeration", map[string]string{"role": "guideline"}, guidelines)

	res = nil
	for _, p := range ix.proposals {
		if p.Target.State == "approved" {
			res = append(res, escapePath(p.locator)+"@"+p.Digest())
		}
	}
	query("approved-proposals", map[string]string{"state": "approved"}, res)
	query("read-set", map[string]string{"files": "regular .md files under each available source"}, readSet)
	if ix.Product == nil {
		query("coverage-scope", map[string]string{"scope": "architecture", "product-alignment": "unchecked"}, []string{"architecture"})
	} else {
		query("coverage-scope", map[string]string{"scope": "architecture,product-binding", "product-alignment": "assessed"},
			[]string{"architecture", "product-binding"})
	}

	h := &Handoff{Schema: schemaV1, DeclaredBy: declID, Target: ix.target, Discovery: ix.coverage(queries), Impacts: []Impact{},
		Amendments: []Amendment{}, History: []History{}, ActiveWork: []ActiveWork{}}
	unresolved := []string{}
	for _, id := range kit.SortedKeys(found) {
		im := ix.impact(id, found[id].Relationship)
		if im.Lifecycle == "withdrawn" {
			h.Schema = schemaV2
		}
		if im.Disposition == "unresolved" {
			unresolved = append(unresolved, id)
		}
		h.Impacts = append(h.Impacts, im)
		h.History = append(h.History, ix.history(id)...)
	}
	for _, c := range ix.Claims {
		if _, ok := found[c.Subject]; ok {
			h.ActiveWork = append(h.ActiveWork,
				ActiveWork{c.Subject, c.Claim, c.BriefRevision, c.ObservedAt, c.Owner, c.Checkpoint, "reconcile", false})
		}
	}
	slices.SortStableFunc(h.ActiveWork, func(a, b ActiveWork) int {
		return strings.Compare(a.Subject+"\x00"+a.Claim, b.Subject+"\x00"+b.Claim)
	})
	h.Discovery.DependencySlice = ix.dependencies()
	if h.Product = ix.product(h.Impacts); h.Product != nil {
		h.Schema = schemaV3
	}
	h.Readiness = Readiness{Unresolved: unresolved, DecidingRole: ix.DecidingRole, Prerequisites: ix.prerequisites(h),
		Facts: Facts{SourceAvailable: len(h.Discovery.Coverage.Unavailable) == 0, ProposalApproved: h.Target.State == "approved"}}
	h.Readiness.NextAct = nextAct(h)
	return roundTrip(h)
}

func (ix *index) coverage(queries []Query) Discovery {
	d := Discovery{Sources: []Source{}, Queries: queries, Coverage: Coverage{"complete", []string{}, []Unavailable{}}}
	for _, src := range ix.sources {
		rec := Source{ID: src.ID, Membership: "included", Reason: src.Role + " source in the authorized universe"}
		if src.Required {
			rec.Reason = "required " + rec.Reason
		}
		if src.unavailable {
			d.Coverage.Unavailable = append(d.Coverage.Unavailable, Unavailable{src.ID, unavailableReason})
		} else {
			var list strings.Builder
			for _, p := range kit.SortedKeys(src.files) {
				list.WriteString(escapePath(p) + "\x00" + blobID(src.files[p]) + "\n")
			}
			rev := kit.Sha256Hex([]byte(list.String()))
			rec.Revision = &rev
			d.Coverage.Enumerated = append(d.Coverage.Enumerated, src.ID)
		}
		d.Sources = append(d.Sources, rec)
	}
	if len(d.Coverage.Unavailable) > 0 || slices.ContainsFunc(queries, func(q Query) bool { return q.Truncated }) {
		d.Coverage.State = "partial"
	}
	return d
}

func (ix *index) impact(id string, rel Relationship) Impact {
	im := Impact{Subject: id, Lifecycle: "unknown", Relationship: rel, Disposition: "unresolved"}
	edge := "found by " + rel.Basis + " " + rel.Edge + " edge; "
	b := ix.briefs[id]
	switch {
	case b == nil && ix.unavailable(id):
		im.Reason = edge + "its source is unavailable: could-not-check"
		return im
	case b == nil:
		im.Reason = edge + "no brief with this identity is enumerated in the snapshot"
		return im
	}
	im.Lifecycle, im.Reason = b.lifecycle, edge+"needs an author disposition"
	if b.evidence {
		at := b.locator("evidence")
		im.Evidence = &at
	}
	if b.delivered() {
		im.Reason = "delivered with populated Evidence and no unfinished owner or linked follow-on: a new follow-on brief is needed"
		if to, how := ix.route(b); to != "" {
			im.Disposition = "retain"
			im.Reason = "delivered with populated Evidence: left unchanged; a new obligation routes to " + to + " (" + how + ")"
		}
	}
	return im
}

func (ix *index) history(id string) (out []History) {
	b, seen := ix.briefs[id], map[string]int{}
	if b == nil {
		return nil
	}
	for _, r := range b.protected {
		anchor := r.anchor
		if seen[anchor]++; seen[anchor] > 1 {
			anchor = fmt.Sprintf("%s-%d", anchor, seen[anchor])
		}
		out = append(out, History{Kind: r.kind, Subject: id, Locator: b.locator(anchor), Digest: PatchDigest([]byte(r.text))})
	}
	return out
}

// dependencies are what the declaring brief depends on, at any distance.
func (ix *index) dependencies() []string {
	seen := map[string]bool{ix.DeclaredBy: true}
	out, next := []string{}, []string{ix.DeclaredBy}
	for len(next) > 0 {
		b := ix.briefs[next[0]]
		next = next[1:]
		if b == nil {
			continue
		}
		for _, d := range b.depends {
			if !seen[d] {
				seen[d] = true
				out, next = append(out, d), append(next, d)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (ix *index) prerequisites(h *Handoff) []string {
	out := withProductScope(nil, h.Product)
	for _, src := range ix.sources {
		if src.unavailable {
			name := "source " + src.ID
			if src.Required {
				name = "required " + name
			}
			out = append(out, "hold: "+name+" unavailable: could-not-check, scoped to this source")
		}
	}
	for _, q := range h.Discovery.Queries {
		if q.Truncated {
			out = append(out, "partial: query "+q.Rule+" truncated at the result limit")
		}
	}
	return append(out, ix.dups...)
}

func nextAct(h *Handoff) string {
	switch {
	case len(h.Readiness.Unresolved) > 0 || h.Discovery.Coverage.State != "complete":
		return "explore"
	case h.Target.State != "approved":
		return "approve"
	}
	return "publish"
}

// roundTrip holds a receipt made here to the contract every reader holds it to.
func roundTrip(h *Handoff) (*Handoff, error) {
	raw, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	if h, err = DecodeHandoff(raw); err != nil {
		return nil, fmt.Errorf("resolver produced a receipt the contract refuses: %w", err)
	}
	return h, nil
}
