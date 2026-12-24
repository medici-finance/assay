package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/readers"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// brief-v4 writes references typed: b-<NN> for a brief, m-<NN>@<version> for a milestone, either with its repository and
// a pinned revision. A reader of older schemas would drop what they add, so the record must ask for one that knows them.

// pin is one depends: or unblocks: entry as it was spelled.
type pin struct {
	field, spelling, key string
	ref                  workref.Reference
}

func (r *fieldReader) v4Keys(bf *BriefFile) {
	if _, ok := r.data["version"]; !ok {
		r.badf("version is required under brief-v4 (the authored revision a reference may pin is never defaulted)")
	}
	if blankCell(bf.ID) {
		r.badf("id is required under brief-v4 (every alias and revision selector normalizes to this one uuid; none mints another)")
	}
	if val, ok := r.data["reader-requirements"]; !ok {
		r.badf("reader-requirements is required under brief-v4 (the envelope is what makes a reader that does not advertise brief-v4 syntax refuse the record; without it a legacy reader sees no requirement)")
	} else if why := weakEnvelope(val); why != "" {
		r.badf("reader-requirements: %s", why)
	}
	if bf.Brief != "" {
		ref, err := workref.Parse(bf.Brief, workref.Brief)
		if err != nil {
			r.badf("brief %q is not a typed brief id: %v", bf.Brief, err)
		} else if strings.Contains(bf.Brief, "/") || ref.Cell == "" || !prefixedID(bf.Brief) || ref.Revision != 0 {
			r.badf("brief %q must be the full colon-only definition id <cell>:<repo>:<stream>:b-<NN> (no slash, no @<version>; the revision is the separate version: key)", bf.Brief)
		} else {
			bf.typed, bf.Brief = true, ref.Compatibility()
		}
	}
	if val, ok := r.data["requires-milestones"]; ok {
		list, err := stringList(val)
		if err != nil {
			r.badf("requires-milestones: %v", err)
		}
		for _, m := range list {
			if strings.Contains(m, "/") {
				r.badf("requires-milestones: %q must be colon-only (<stream>:m-<NN>@<version>, <repo>:<stream>:m-<NN>@<version> or <cell>:<repo>:<stream>:m-<NN>@<version>)", m)
			} else if _, err := workref.Parse(m, workref.Milestone); err != nil {
				r.badf("requires-milestones: %q is not an exact versioned milestone reference: %v", m, err)
			} else if in(m, bf.Requires...) {
				r.badf("requires-milestones: %q is listed twice", m)
			} else {
				bf.Requires = append(bf.Requires, m)
			}
		}
	}
	bf.Depends = r.typedEdges("depends", bf.Depends, bf)
	bf.Unblocks = r.typedEdges("unblocks", bf.Unblocks, bf)
}

// weakEnvelope is why a reader that knows no brief-v4 would not refuse the record.
func weakEnvelope(val any) string {
	raw, err := json.Marshal(val)
	var need readers.Requirements
	if err == nil {
		need, err = readers.DecodeRequirements(raw)
	}
	if err != nil {
		return err.Error()
	}
	old := reads()
	old.Provider, old.Version = "legacy-brief-reader", "legacy"
	for i, op := range old.Operations {
		if op.Operation == "syntax" {
			old.Operations[i].Schemas = briefdoc.SchemaVersions()
		}
	}
	if r := readers.Assess(need, old); r.State != readers.Unsupported {
		return "must require syntax support for " + schemaV4 + " so a reader advertising only " + strings.Join(briefdoc.SchemaVersions(), ", ") +
			" refuses the record (a legacy reader was assessed " + string(r.State) + ")"
	}
	return ""
}

func (r *fieldReader) typedEdges(field string, spelled []string, bf *BriefFile) (out []string) {
	if spelled == nil {
		return nil
	}
	out = []string{}
	first := map[string]string{}
	for _, raw := range spelled {
		ref, err := workref.Parse(raw, "")
		if err != nil {
			r.badf("%s: %q is not a brief reference: %v", field, raw, err)
			continue
		}
		if ref.Kind != workref.Brief {
			r.badf("%s: %q names a milestone — %s names briefs only; a milestone start requirement belongs in requires-milestones", field, raw, field)
			continue
		}
		key := ref.Stream + "/" + ref.Number
		if prev, dup := first[key]; dup {
			r.badf("%s: %q and %q name the same brief %s — legacy and prefixed aliases are read once, never as two edges", field, prev, raw, key)
			continue
		}
		first[key] = raw
		out = append(out, key)
		bf.pins = append(bf.pins, pin{field, raw, key, ref})
	}
	return out
}

func prefixedID(id string) bool {
	return strings.HasPrefix(id[strings.LastIndexByte(id, ':')+1:], "b-")
}

// v4 resolves a brief's typed references against the alias registry.
func (c *briefChecker) v4(bf *BriefFile) {
	cell, alias, _, _, ok := splitGlobalID(bf.Brief)
	reg := c.registry()
	if reg == nil || !bf.typed || !ok {
		return
	}
	var roots []workref.Root
	for _, a := range slices.Sorted(maps.Keys(reg.Repos)) {
		roots = append(roots, workref.Root{Cell: reg.Cell, Repo: a})
		if other := reg.Repos[a].Cell; other != "" && other != reg.Cell {
			roots = append(roots, workref.Root{Cell: other, Repo: a})
		}
	}
	known, err := workref.NewRegistry(roots, nil)
	if err != nil {
		c.prob("%s: docs/streams/graph-repos.yaml cannot serve as a typed-reference registry: %v", bf.Path, err)
		return
	}
	here := &workref.Context{Cell: cell, Repo: alias}
	asked, spelled := map[string]uint64{}, map[string]string{}
	for _, m := range bf.Requires {
		r, err := workref.Resolve(m, here, known, workref.Milestone)
		if err != nil {
			c.prob("%s: requires-milestones %q does not resolve: %v", bf.Path, m, err)
			continue
		}
		key := r.LogicalKey
		if prev, dup := asked[key]; !dup {
			asked[key], spelled[key] = r.Revision, m
		} else if prev == r.Revision {
			c.prob("%s: requires-milestones %q and %q name the same milestone version %s@%d", bf.Path, spelled[key], m, key, prev)
		} else {
			c.prob("%s: requires-milestones %q and %q are conflicting revision requirements on %s (@%d vs @%d) — surface the conflict, never pick one", bf.Path, spelled[key], m, key, prev, r.Revision)
		}
	}
	for _, p := range bf.pins {
		if p.ref.Cell+p.ref.Repo == "" {
			continue
		}
		r, err := workref.Resolve(p.spelling, here, known, "")
		if err != nil {
			c.prob("%s: %s %q does not resolve: %v", bf.Path, p.field, p.spelling, err)
			continue
		}
		own, err := workref.Resolve(p.ref.Stream+":b-"+p.ref.Number, here, known, workref.Brief)
		if err != nil {
			c.prob("%s: %s %q cannot be compared with this brief's own root: %v", bf.Path, p.field, p.spelling, err)
		} else if r.Cell != own.Cell || r.Repo != own.Repo {
			c.prob("%s: %s %q names brief work in another root (%s:%s) — %s is same-root; declare a cross-root brief edge in gates:/feathers:", bf.Path, p.field, p.spelling, r.Cell, r.Repo, p.field)
		}
	}
}

// bindPins holds a brief whose dependency is pinned to a revision the tree does not carry.
func (c *briefChecker) bindPins() {
	for _, w := range c.pinned {
		version, present := c.versions[w.key]
		why := snapshot{version, present}.pinned(w.key, w.ref.Revision)
		if why == "" {
			continue
		}
		c.note("%s: %s %q is unknown: %s", w.path, w.field, w.spelling, why)
		if w.field == "depends" {
			w.row.Gates = append(slices.Clone(w.row.Gates), GraphEdge{Ref: w.spelling, Type: "build-dep", Reason: "pinned brief revision is unknown: " + why})
		}
	}
}

type pinnedRow struct {
	pin
	path string
	row  *Brief
}

// consumerKey reads the consumer of a handoff: <stream>/<NN>, or under brief-v4 any brief reference.
func consumerKey(raw, schema string) (key string, err error) {
	if refInRepoBrief.MatchString(raw) {
		return raw, nil
	}
	if schema != schemaV4 {
		return "", errors.New("is not an in-repo brief id (<stream>/<NN>)")
	}
	ref, err := workref.Parse(raw, "")
	if err != nil {
		return "", fmt.Errorf("is not a brief reference: %v", err)
	}
	if ref.Kind != workref.Brief {
		return "", errors.New("names a milestone; a handoff names one consumer brief")
	}
	return ref.Stream + "/" + ref.Number, nil
}
