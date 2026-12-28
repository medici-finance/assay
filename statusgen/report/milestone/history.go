package milestone

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

// membership is what a milestone was made of from one commit on. Not known: the record was
// taken away or could not be read there.
type membership struct {
	ref, commit string
	at          time.Time
	known       bool
	partial     bool     // a contributor has no lasting identity
	members     []string // brief[@revision], sorted
	requires    []string
}

// replay follows the milestone files of a stream through its commits.
func (g *graph) replay(stream string, vs []tree.Version) (out []membership) {
	last := map[string][]byte{} // by file; what it held when it was last looked at
	refs := map[string]string{}
	for _, v := range vs {
		for _, name := range slices.Sorted(maps.Keys(v.Files)) {
			raw := v.Files[name]
			if was, seen := last[name]; !fileRe.MatchString(name) || seen && raw != nil && bytes.Equal(was, raw) {
				continue
			}
			last[name] = raw
			m := membership{commit: v.Commit, at: v.At}
			if raw != nil {
				if r, ok := parse(&plan{}, g.sc, stream, "milestones/"+name, string(raw), nil); ok {
					refs[name], m.known = r.ref(), true
					for _, x := range r.contributes {
						if !g.bound(x.LogicalKey) {
							m.partial = true
						} else if x.Revision > 0 {
							m.members = append(m.members, refOf(x.LogicalKey, x.Revision))
						} else {
							m.members = append(m.members, x.LogicalKey)
						}
					}
					slices.Sort(m.members)
					for _, x := range r.requires {
						m.requires = append(m.requires, pin(x))
					}
				}
			}
			if m.ref = refs[name]; m.ref != "" {
				out = append(out, m)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(last)) {
			if _, there := v.Files[name]; !there {
				delete(last, name)
				if refs[name] != "" {
					out = append(out, membership{ref: refs[name], commit: v.Commit, at: v.At})
				}
			}
		}
	}
	return out
}

// memberships replays the milestones of a stream and of every stream they ever led to.
func (g *graph) memberships(ctx context.Context, stream string) ([]membership, error) {
	uuids := map[string]string{}
	for key, b := range g.briefs {
		if !g.bound(key) {
			continue
		}
		if uuids[b.UUID] != "" {
			return nil, errors.New("brief identities could not be read")
		}
		uuids[b.UUID] = key
	}
	if g.t.Git == nil || g.t.Git.Err != nil || g.t.Git.Shallow {
		return nil, errors.New("the clone is shallow or its depth is unknown, so the membership history is incomplete")
	}
	var out []membership
	for queue, i := []string{stream}, 0; i < len(queue); i++ {
		vs, err := g.t.Versions(ctx, path.Join("docs/streams", queue[i], "milestones"))
		if err != nil {
			return nil, fmt.Errorf("the commits of stream %s's milestone directory could not be read", queue[i])
		}
		ms := g.replay(queue[i], vs)
		out = append(out, ms...)
		for _, m := range ms {
			for _, ref := range m.requires {
				q, err := workref.Parse(ref, workref.TypedMilestone)
				if err == nil && q.Cell == g.sc.owner.Cell && q.Repo == g.sc.owner.Repo && !slices.Contains(queue, q.Stream) {
					queue = append(queue, q.Stream)
				}
			}
		}
	}
	return out, nil
}

// at is the membership of ref in force at an instant. Of two in one commit the known one holds:
// a renamed record leaves one name and arrives under another.
func at(ms []membership, ref string, when time.Time) (best *membership) {
	for i := range ms {
		m := &ms[i]
		if m.ref != ref || m.at.After(when) {
			continue
		}
		if best == nil || m.at.After(best.at) || m.at.Equal(best.at) && (m.known || !best.known) {
			best = m
		}
	}
	return best
}

// extent is all the work a milestone took in at an instant, its prerequisites' included.
type extent struct {
	members []string
	from    []*membership
	unknown []string
	partial bool
}

func extentAt(ms []membership, ref string, when time.Time) (e extent) {
	for queue, i := []string{ref}, 0; i < len(queue); i++ {
		if slices.Index(queue, queue[i]) != i {
			continue
		}
		m := at(ms, queue[i], when)
		switch {
		case m == nil:
			e.unknown = append(e.unknown, queue[i]+": no membership observation at or before this point")
		case !m.known:
			e.unknown = append(e.unknown, queue[i]+": membership unknown at "+m.commit)
		default:
			e.from, e.members, e.partial = append(e.from, m), append(e.members, m.members...), e.partial || m.partial
			queue = append(queue, m.requires...)
		}
	}
	slices.Sort(e.members)
	e.members = slices.Compact(e.members)
	return e
}

// points are three weekly readings and the last seven days, each at the end of its day.
func (g *graph) points(ms []membership, gap, ref, zone string, asOf time.Time) ([]streamview.ReportPoint, error) {
	if zone == "" || zone == "Local" {
		return nil, errors.New("historical counts need an explicit IANA timezone")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, fmt.Errorf("timezone %q: %v", zone, err)
	}
	y, m, d := asOf.In(loc).Date()
	var out []streamview.ReportPoint
	for _, back := range []int{21, 14, 7, 6, 5, 4, 3, 2, 1, 0} {
		day := time.Date(y, m, d-back, 0, 0, 0, 0, loc)
		p := streamview.ReportPoint{Kind: streamview.PointDay, Label: day.Format("2006-01-02") + " " + zone, At: day.AddDate(0, 0, 1).Add(-time.Nanosecond).UTC()}
		if back >= 7 {
			p.Kind = streamview.PointPeriod
		}
		if p.At.After(asOf) {
			p.At = asOf.UTC()
		}
		g.count(&p, extentAt(ms, ref, p.At))
		if gap != "" {
			p.Unknown, p.Counts, p.Blocked = append([]string{gap}, p.Unknown...), nil, nil
		}
		out = append(out, p)
	}
	return out, nil
}

func (g *graph) count(p *streamview.ReportPoint, e extent) {
	p.Unknown, p.Incomplete, p.Sources = e.unknown, e.partial, []string{}
	for _, m := range e.from {
		p.Sources = append(p.Sources, m.ref+"@"+m.commit)
	}
	if len(e.unknown) > 0 {
		return
	}
	c := &streamview.ReportCounts{}
	p.Counts = c
	seen := map[string]bool{}
	for _, m := range e.members {
		key, _, _ := strings.Cut(m, "@")
		if seen[key] {
			continue
		}
		seen[key] = true
		s := statusAt(g.briefs[key], p.At)
		cell := map[fact.Status]*int{fact.Todo: &c.NotStarted, fact.InProgress: &c.BeingImplemented, fact.Implemented: &c.AwaitingVerification,
			fact.Verified: &c.AwaitingFinalApproval, fact.Blocked: &c.Blocked, fact.Withdrawn: &c.Withdrawn}[s]
		if cell != nil {
			*cell++
		}
		switch s {
		case "":
			p.UnknownLifecycle, p.Incomplete = p.UnknownLifecycle+1, true
			continue
		case fact.Withdrawn:
			continue
		case fact.Blocked:
			p.Blocked = append(p.Blocked, key)
		}
		if c.TotalWork++; s != fact.Done {
			c.Remaining++
		}
	}
}

// statusAt is the last recorded change up to an instant. A change whose date was guessed from
// other evidence is left out: it would put today's state into the past.
func statusAt(b *tree.Brief, when time.Time) (s fact.Status) {
	for _, e := range b.Events {
		if e.State != nil && !e.At.After(when) && (!e.DateOnly || e.Basis != fact.Inferred) {
			s = e.State.To
		}
	}
	return s
}

// changes lists when the work a milestone takes in grew, shrank or could not be told.
func changes(ms []membership, ref string, from, to time.Time) (out []streamview.ReportScopeChange) {
	when := map[time.Time]bool{}
	for _, m := range ms {
		if !m.at.After(to) {
			when[m.at] = true
		}
	}
	var last []string
	blind, partial := false, false
	for _, t := range slices.SortedFunc(maps.Keys(when), time.Time.Compare) {
		if at(ms, ref, t) == nil {
			continue
		}
		e := extentAt(ms, ref, t)
		c := streamview.ReportScopeChange{At: t.UTC(), Coverage: "observed"}
		for _, m := range e.from {
			if c.Revision == "" && m.at.Equal(t) {
				c.Revision = m.commit
			}
		}
		for _, m := range ms {
			if c.Revision == "" && m.at.Equal(t) {
				c.Revision = m.commit
			}
		}
		changed := !blind
		if len(e.unknown) > 0 {
			c.Coverage, blind = "unknown", true
		} else {
			if e.partial {
				c.Coverage = "partial"
			}
			c.Added, c.Removed = without(e.members, last), without(last, e.members)
			changed = blind || e.partial != partial || len(c.Added)+len(c.Removed) > 0
			last, blind, partial = e.members, false, e.partial
		}
		if changed && t.After(from) {
			out = append(out, c)
		}
	}
	return out
}

func without(list, drop []string) (out []string) {
	for _, x := range list {
		if !slices.Contains(drop, x) {
			out = append(out, x)
		}
	}
	return out
}
