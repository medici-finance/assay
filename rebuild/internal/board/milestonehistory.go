package board

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// What a milestone's work was at earlier instants: which briefs its record listed, from the commits of the record, and
// what state each of them was in, from the status history. Briefs are followed by their uuid, so a renamed one stays one.

// membership is what one commit's record says of a milestone; not known when the record was gone or could not be read.
type membership struct {
	ref, revision  string
	at             time.Time
	known, partial bool     // partial when a listed brief has no uuid
	members        []string // uuid[@revision]
	before         []string // the milestones it requires
}

// rank orders observations of one instant: a known one wins, then the one with the larger fact id.
func (m *membership) rank(repo string) string {
	subject, lead := "unknown", "0"
	if m.known {
		sum := sha256.Sum256([]byte(strings.Join(m.members, "\n")))
		subject, lead = "sha256:"+hex.EncodeToString(sum[:]), "1"
	}
	fact := []string{"legacy-v1", "milestone-record", repo + ":" + m.ref, m.revision, "membership_observed", subject}
	sum := sha256.Sum256([]byte(strings.Join(fact, "\x00")))
	return lead + hex.EncodeToString(sum[:12])
}

type planHistory struct {
	repo  string
	owner *workref.Context
	known workref.Registry // with the uuid of every typed brief
	seen  []*membership
	moves map[string][]historyEvent // by uuid, oldest first
}

// planHistory replays the records of a stream and of the streams its milestones require. The second result says what
// could not be read.
func (v *View) planHistory(stream, repo string, reg *aliasRegistry, owner *workref.Context) (*planHistory, string) {
	h := &planHistory{repo: repo, owner: owner}
	var bindings []workref.Binding
	files, _ := filepath.Glob(filepath.Join(v.root, "docs", "streams", "*", "brief-*.md"))
	for _, file := range files {
		num, ok := briefNum(file)
		if bf, err := v.brief(file); ok && err == nil && bf != nil && uuidV4.MatchString(bf.ID) {
			id := workref.Identity{Kind: workref.Brief, Cell: owner.Cell, Repo: owner.Repo, Stream: filepath.Base(filepath.Dir(file)), Number: num}
			bindings = append(bindings, workref.Binding{Identity: id, Key: bf.ID})
		}
	}
	var err error
	if h.known, err = workref.NewRegistry(reg.roots(), bindings); err != nil {
		return h, "brief identities could not be read"
	}
	if !v.git.complete() {
		return h, "the clone is shallow or its depth is unknown, so the membership history is incomplete"
	}
	streams := []string{stream}
	var all []*membership
	for i := 0; i < len(streams); i++ {
		commits, err := v.commitsOf("docs/streams/"+streams[i]+"/milestones", "--first-parent")
		if err != nil {
			return h, "the commits of stream " + streams[i] + "'s milestone directory could not be read"
		}
		seen, err := v.replayRecords(h, streams[i], commits)
		if err != nil {
			return h, "the milestone membership replay failed for stream " + streams[i]
		}
		all = append(all, seen...)
		for _, m := range seen {
			for _, ref := range m.before {
				if q, err := workref.Parse(ref, workref.Milestone); err == nil && q.Cell == owner.Cell && q.Repo == owner.Repo {
					addOnce(&streams, q.Stream)
				}
			}
		}
	}
	h.seen = all
	return h, ""
}

func (v *View) replayRecords(h *planHistory, stream string, commits []pathCommit) (out []*membership, err error) {
	const gone = "\x00gone"
	dir := "docs/streams/" + stream + "/milestones/"
	last, refs := map[string]string{}, map[string]string{} // by file, what it held and the milestone it last was
	for _, c := range commits {
		note := func(m membership) {
			if c.when.Unix() > v.now.Unix() {
				err = errors.New("a commit from the future")
			}
			m.at, m.revision = c.when, c.sha
			out = append(out, &m)
		}
		listing, _ := v.git.run("show", c.sha+":"+dir)
		var present []string
		for name := range strings.SplitSeq(strings.TrimSpace(listing), "\n") {
			if name = path.Base(strings.TrimSpace(name)); milestoneFileRe.MatchString(name) {
				present = append(present, name)
			}
		}
		slices.Sort(present)
		for _, name := range present {
			raw, unread := v.git.run("show", c.sha+":"+dir+name)
			if was, had := last[name]; had && unread == nil && was == raw {
				continue
			}
			last[name] = raw
			r := planReader{milestonePlan: &milestonePlan{}, stream: stream, owner: h.owner, known: h.known, at: "milestones/" + name}
			var record milestone
			if unread == nil {
				record = r.record(raw)
			}
			if unread != nil || r.bad {
				if refs[name] != "" {
					note(membership{ref: refs[name]})
				}
				continue
			}
			refs[name] = record.ref()
			m := membership{ref: record.ref(), known: true}
			for _, w := range record.contributes {
				switch {
				case !uuidV4.MatchString(w.LogicalKey):
					m.partial = true
				case w.Revision > 0:
					m.members = append(m.members, w.LogicalKey+"@"+strconv.FormatUint(w.Revision, 10))
				default:
					m.members = append(m.members, w.LogicalKey)
				}
			}
			slices.Sort(m.members)
			for _, r := range record.requires {
				m.before = append(m.before, milestoneRef(r.Identity.String(), r.Revision))
			}
			note(m)
		}
		for _, name := range sortedPaths(refs) {
			if !slices.Contains(present, name) && last[name] != gone {
				last[name] = gone
				note(membership{ref: refs[name]})
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// at is the newest observation of a milestone at an instant.
func (h *planHistory) at(ref string, when time.Time) (best *membership) {
	for _, m := range h.seen {
		if m.ref != ref || m.at.After(when) {
			continue
		}
		if best == nil || m.at.After(best.at) || m.at.Equal(best.at) && m.rank(h.repo) > best.rank(h.repo) {
			best = m
		}
	}
	return best
}

// planThen is all work of a milestone at an instant, with that of the milestones it required.
type planThen struct {
	records []*membership
	members []string
	unknown []string
	partial bool
}

func (h *planHistory) plan(ref string, when time.Time) (p planThen) {
	queue := []string{ref}
	for i := 0; i < len(queue); i++ {
		m := h.at(queue[i], when)
		switch {
		case m == nil:
			p.unknown = append(p.unknown, queue[i]+": no membership observation at or before this point")
		case !m.known:
			p.unknown = append(p.unknown, queue[i]+": membership unknown at "+m.revision)
		default:
			p.records = append(p.records, m)
			p.members = append(p.members, m.members...)
			p.partial = p.partial || m.partial
			for _, before := range m.before {
				addOnce(&queue, before)
			}
		}
	}
	slices.Sort(p.members)
	p.members = slices.Compact(p.members)
	return p
}

// follow files every recorded status change under the uuid of its brief.
func (h *planHistory) follow(events []historyEvent) {
	h.moves = map[string][]historyEvent{}
	for _, e := range events {
		_, badTime := time.Parse(time.RFC3339, e.TS)
		if id, err := workref.Resolve(e.Brief, h.owner, h.known, workref.Brief); badTime == nil && err == nil && uuidV4.MatchString(id.LogicalKey) {
			h.moves[id.LogicalKey] = append(h.moves[id.LogicalKey], e)
		}
	}
	for _, moves := range h.moves {
		slices.SortStableFunc(moves, func(a, b historyEvent) int { return strings.Compare(a.TS, b.TS) })
	}
}

type planCounts struct {
	TotalWork             int `json:"totalWork"`
	Remaining             int `json:"remaining"`
	NotStarted            int `json:"notStarted"`
	BeingImplemented      int `json:"beingImplemented"`
	AwaitingVerification  int `json:"awaitingVerification"`
	AwaitingFinalApproval int `json:"awaitingFinalApproval"`
	Blocked               int `json:"blocked"`
	Withdrawn             int `json:"withdrawn"`
}

type planPoint struct {
	Kind             string      `json:"kind"`
	Label            string      `json:"label"`
	At               time.Time   `json:"at"`
	Counts           *planCounts `json:"counts"`
	Incomplete       bool        `json:"incomplete"`
	UnknownLifecycle int         `json:"unknownLifecycle"`
	Unknown          []string    `json:"unknown,omitempty"`
	Blocked          []string    `json:"blocked,omitempty"`
	Sources          []string    `json:"sources,omitempty"`
}

// points counts the work at the ends of three weeks and then of seven days, the last one the day of asOf.
func (h *planHistory) points(ref, zone string, asOf time.Time) (out []planPoint, err error) {
	if zone == "Local" {
		return nil, errors.New("historical counts need an explicit IANA timezone")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, fmt.Errorf("timezone %q: %v", zone, err)
	}
	if asOf.IsZero() {
		return nil, errors.New("historical counts need an explicit as-of instant")
	}
	year, month, day := asOf.In(loc).Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, loc)
	for _, back := range []int{21, 14, 7, 6, 5, 4, 3, 2, 1, 0} {
		start := today.AddDate(0, 0, -back)
		end := start.AddDate(0, 0, 1).Add(-time.Nanosecond)
		if end.After(asOf) {
			end = asOf
		}
		p := planPoint{Kind: "day", Label: start.Format(time.DateOnly) + " " + zone, At: end.UTC()}
		if back >= 7 {
			p.Kind = "period"
		}
		h.count(&p, h.plan(ref, end), end)
		out = append(out, p)
	}
	return out, nil
}

func (h *planHistory) count(p *planPoint, plan planThen, at time.Time) {
	p.Unknown, p.Incomplete = plan.unknown, plan.partial
	for _, m := range plan.records {
		p.Sources = append(p.Sources, m.ref+"@"+m.revision)
	}
	if len(p.Unknown) > 0 {
		return
	}
	n := &planCounts{}
	p.Counts = n
	stages := map[string]*int{"todo": &n.NotStarted, "in-progress": &n.BeingImplemented, "implemented": &n.AwaitingVerification,
		"verified": &n.AwaitingFinalApproval, "blocked": &n.Blocked}
	var ids []string
	for _, m := range plan.members {
		id, _, _ := strings.Cut(m, "@")
		addOnce(&ids, id)
	}
	for _, id := range ids {
		status := ""
		for _, e := range h.moves[id] {
			if when, _ := time.Parse(time.RFC3339, e.TS); !when.After(at) {
				status = e.To
			}
		}
		switch stage := stages[status]; {
		case status == "withdrawn":
			n.Withdrawn++
			continue
		case stage != nil:
			*stage++
			n.Remaining++
		case status != "done":
			p.UnknownLifecycle++
			p.Incomplete = true
			continue
		}
		if n.TotalWork++; status == "blocked" {
			p.Blocked = append(p.Blocked, id)
		}
	}
}

type scopeChange struct {
	At       time.Time `json:"at"`
	Revision string    `json:"revision"`
	Coverage string    `json:"coverage"`
	Added    []string  `json:"added,omitempty"`
	Removed  []string  `json:"removed,omitempty"`
}

// changes are the commits after from and up to to that changed the work of a milestone, or what is known of it.
func (h *planHistory) changes(ref string, from, to time.Time, name func([]string) []string) (out []scopeChange) {
	seen := slices.DeleteFunc(slices.Clone(h.seen), func(m *membership) bool { return m.at.After(to) })
	slices.SortStableFunc(seen, func(a, b *membership) int { return cmp.Compare(a.at.Unix(), b.at.Unix()) })
	seen = slices.CompactFunc(seen, func(a, b *membership) bool { return a.at.Equal(b.at) })
	var last []string
	blind, partial := false, false
	without := func(list, drop []string) (rest []string) {
		return slices.DeleteFunc(slices.Clone(list), func(x string) bool { return slices.Contains(drop, x) })
	}
	for _, m := range seen {
		if h.at(ref, m.at) == nil {
			continue
		}
		plan, changed := h.plan(ref, m.at), false
		c := scopeChange{At: m.at, Revision: m.revision, Coverage: "observed"}
		if i := slices.IndexFunc(plan.records, func(r *membership) bool { return r.at.Equal(m.at) }); i >= 0 {
			c.Revision = plan.records[i].revision
		}
		if len(plan.unknown) > 0 {
			c.Coverage, changed, blind = "unknown", !blind, true
		} else {
			if plan.partial {
				c.Coverage = "partial"
			}
			c.Added, c.Removed = name(without(plan.members, last)), name(without(last, plan.members))
			changed = blind || plan.partial != partial || len(c.Added)+len(c.Removed) > 0
			last, blind, partial = plan.members, false, plan.partial
		}
		if changed && m.at.After(from) {
			out = append(out, c)
		}
	}
	return out
}
