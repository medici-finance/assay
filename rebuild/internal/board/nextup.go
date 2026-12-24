package board

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Next-up is the short ranked list of briefs that can be started now.

// historyEvent is one recorded status change.
type historyEvent struct {
	TS     string `json:"ts"`
	Brief  string `json:"brief"`
	From   string `json:"from"`
	To     string `json:"to"`
	SHA    string `json:"sha"`
	Source string `json:"source,omitempty"`
}

const historyFile = "docs/streams/.history.jsonl"

// humanActs are members the history may not carry: it records status changes, never who acted.
var humanActs = []string{"record", "act_id", "category", "taxonomy", "brief_uuids", "attribution", "effects", "submission",
	"initiator_role", "executor_role"}

func refuseHumanAct(line []byte) error {
	var members map[string]json.RawMessage
	if json.Unmarshal(line, &members) == nil {
		for _, k := range humanActs {
			if _, ok := members[k]; ok {
				return errors.New("history line carries a human-act or actor member; the board historian records status transitions only and refuses it (member value not shown)")
			}
		}
	}
	return nil
}

func (v *View) statusMoves() ([]historyEvent, error) { return v.historyAt(historyFile) }

func (v *View) historyAt(name string) (events []historyEvent, err error) {
	file := name
	if !filepath.IsAbs(name) {
		file = v.path(name)
	}
	raw, err := v.read(file)
	if missing(file) {
		return nil, nil
	}
	if fault := (*fs.PathError)(nil); errors.As(err, &fault) && fault.Op == "read" {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if err != nil {
		return nil, err
	}
	lines := bufio.NewScanner(bytes.NewReader(raw))
	lines.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for lines.Scan() {
		line := bytes.TrimSpace(lines.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := refuseHumanAct(line); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		var e historyEvent
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, fmt.Errorf("%s: malformed history line: %s", file, strings.Replace(err.Error(), "historyEvent", "HistoryEntry", 1))
		}
		events = append(events, e)
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return events, nil
}

// lastMoves is when each brief last changed status, as the history has it.
func (v *View) lastMoves() map[string]time.Time {
	at := map[string]time.Time{}
	events, _ := v.statusMoves()
	for _, e := range events {
		if t, err := time.Parse(time.RFC3339, e.TS); err == nil && (at[e.Brief].IsZero() || t.After(at[e.Brief])) {
			at[e.Brief] = t
		}
	}
	return at
}

// lastTouched is when a path under the root last changed on HEAD's history, else its time on disk.
func (v *View) lastTouched(rel string) time.Time {
	if c := v.git.lastCommit(rel); c != nil {
		return time.Unix(c.unix, 0).UTC()
	}
	if info, err := os.Stat(v.path(rel)); err == nil {
		return info.ModTime().UTC()
	}
	return time.Time{}
}

type pick struct {
	s            *Stream
	b            *Brief
	score, boost int
	drive        string
	critical     string
}

func (p pick) id() string { return p.s.Name + "/" + p.b.Num }

type nextUp struct {
	claims              claims
	picks               []pick
	eligible            int
	capped              map[string]int // held back by their stream's cap
	overDrive           int
	unserialized        []string // streams that limit concurrency while the claims are unknown
	drained, unmeasured []string // instrumentation held for its queue, or for a queue nobody can read
	coverage            []string
}

func (n *nextUp) boosted() bool {
	return slices.ContainsFunc(n.picks, func(k pick) bool { return k.boost > 0 })
}

func (n *nextUp) heldBack() int { return n.eligible - len(n.picks) }

func (n *nextUp) cappedTotal() (sum int) {
	for _, c := range n.capped {
		sum += c
	}
	return sum
}

func (v *View) heldReason(n *nextUp) string {
	capped := n.cappedTotal()
	switch span := n.heldBack() - capped - n.overDrive; {
	case capped == 0:
		return fmt.Sprintf("span-of-control cap %d", v.Span)
	case span <= 0:
		return fmt.Sprintf("per-stream caps; span-of-control cap %d not reached", v.Span)
	default:
		return fmt.Sprintf("%d by per-stream caps, %d by the span-of-control cap %d", capped, span, v.Span)
	}
}

// scorer weighs a brief by its stream's priority, how long it has waited, its value and what waits on it.
type scorer struct {
	now    time.Time
	moved  map[string]time.Time
	needs  map[string][]string // brief → the briefs that depend on it
	mutual map[string][]string // the same, where the brief also names them in unblocks:
	status map[string]string
}

func (v *View) scorer() *scorer {
	return once(v, "scorer", func() *scorer {
		sc := &scorer{moved: v.lastMoves(), needs: map[string][]string{}, mutual: map[string][]string{}, status: map[string]string{}}
		unblocks := map[string][]string{}
		for _, s := range v.streams {
			if s.LastTouch.After(sc.now) {
				sc.now = s.LastTouch
			}
			for _, b := range s.Briefs {
				id := s.Name + "/" + b.Num
				sc.status[id] = b.Status
				if len(b.Unblocks) > 0 {
					unblocks[id] = b.Unblocks
				}
			}
		}
		for _, t := range sc.moved {
			if t.After(sc.now) {
				sc.now = t
			}
		}
		for _, s := range v.streams {
			for _, b := range s.Briefs {
				id := s.Name + "/" + b.Num
				for _, dep := range b.Depends {
					sc.needs[dep] = append(sc.needs[dep], id)
					if dep != id && slices.Contains(unblocks[dep], id) {
						sc.mutual[dep] = append(sc.mutual[dep], id)
					}
				}
			}
		}
		return sc
	})
}

// waiting counts the unfinished briefs that depend on one, however far.
func (sc *scorer) waiting(edges map[string][]string, id string) (n int) {
	seen, todo := map[string]bool{id: true}, slices.Clone(edges[id])
	for len(todo) > 0 {
		at := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[at] {
			continue
		}
		seen[at] = true
		if sc.status[at] != "done" {
			n++
		}
		todo = append(todo, edges[at]...)
	}
	return n
}

func (sc *scorer) score(s *Stream, b *Brief) (score, blocked int) {
	id := s.Name + "/" + b.Num
	since, ok := sc.moved[id]
	if !ok {
		since = s.LastTouch
	}
	days := min(max(int(sc.now.Sub(since).Hours()/24), 0), 30)
	score = 1000 + 10*days
	switch s.Priority {
	case "P0":
		score += 2000
	case "P1":
		score += 1000
	}
	switch b.Value {
	case "low":
		score -= 200
	case "high":
		score += 200
	}
	blocked = sc.waiting(sc.needs, id)
	return score + 500*blocked, blocked
}

// ready is whether a brief could start now, leaving aside what it measures.
func (v *View) ready(s *Stream, b *Brief, held map[string]bool) bool {
	if s.Status != "active" || b.StaleRef != "" || b.HomedIn != "" || b.MergedInSibling != "" || b.PhantomHeld != "" ||
		b.RecordOwed != nil || held[s.Name+"/"+b.Num] {
		return false
	}
	switch {
	case b.Status == "in-progress":
		return true
	case b.Status != "todo":
		return false
	case b.Schema == placeholderV1:
		return b.Blocked == "" && b.IntakeOpen == ""
	case b.Schema != "":
		return !v.eligibility()[s.Name+"/"+b.Num].held()
	}
	return !slices.ContainsFunc(s.Briefs, func(o Brief) bool { return o.Wave < b.Wave && !settled(o.Status) && !isWithdrawn(o.Status) })
}

// critical is why a brief outranks every steer while a drive is on, or "".
func (v *View) critical(s *Stream, b *Brief) string {
	id := s.Name + "/" + b.Num
	who, _ := v.stampAuthorities()
	switch by := criticalStamp(b); {
	case slices.ContainsFunc(b.IssueRefs, func(ref string) bool { return v.MainHealth.Fixes[ref] }):
		return "main-red"
	case by != "" && in(by, who...):
		return "security"
	case v.scorer().waiting(v.scorer().mutual, id) >= 3:
		return "high-unblocks"
	}
	if v.found(id) {
		return "reviewer-finding"
	}
	return ""
}

// found is whether an open finding names the brief.
func (v *View) found(id string) bool {
	names := func(ref string) bool {
		stream, num, ok := strings.Cut(strings.TrimSpace(ref), "/")
		return ok && stream+"/"+strings.TrimPrefix(num, "brief-") == id
	}
	return slices.ContainsFunc(v.findings, func(f Finding) bool {
		return !f.Resolved && (names(f.Control) || slices.ContainsFunc(f.Affects, names))
	})
}

func (v *View) nextUp() *nextUp { return v.nextUpWith(v.claims()) }

func (v *View) nextUpWith(c claims) *nextUp {
	n := &nextUp{claims: c, capped: map[string]int{}}
	if len(v.streams) == 0 {
		return n
	}
	ds := v.drives()
	_, _, _, breached := v.debt(v.streams)
	var all []pick
	for _, s := range v.streams {
		for i := range s.Briefs {
			b := &s.Briefs[i]
			if !v.ready(s, b, n.claims.held) {
				continue
			}
			if b.Status == "todo" && b.Measures != nil {
				if known := strings.TrimSpace(*b.Measures) == "verification-debt"; !known {
					n.unmeasured = append(n.unmeasured, s.Name+"/"+b.Num)
					continue
				} else if breached {
					n.drained = append(n.drained, s.Name+"/"+b.Num)
					continue
				}
			}
			p := pick{s: s, b: b}
			if len(ds.active) > 0 {
				p.critical = v.critical(s, b)
			}
			p.score, _ = v.scorer().score(s, b)
			all = append(all, p)
		}
	}
	n.eligible = len(all)
	slices.Sort(n.drained)
	slices.Sort(n.unmeasured)
	share, notices := ds.share(all)
	n.coverage = notices
	for i, p := range all {
		all[i].boost, all[i].drive = ds.boost(p.s.Name, p.id(), share)
	}
	slices.SortFunc(all, func(a, b pick) int {
		if (a.critical != "") != (b.critical != "") {
			return strings.Compare(b.critical, a.critical)
		}
		if d := b.score + b.boost - a.score - a.boost; d != 0 {
			return d
		}
		return strings.Compare(a.s.Name+"\x00"+a.b.Num, b.s.Name+"\x00"+b.b.Num)
	})
	v.choose(n, all, v.streamRoom(n))
	return n
}

// streamRoom is how many more briefs each stream may have picked.
func (v *View) streamRoom(n *nextUp) map[string]int {
	room := map[string]int{}
	for _, s := range v.streams {
		limit := perStreamCap
		if s.MaxConcurrent != nil {
			if !n.claims.known {
				n.unserialized = append(n.unserialized, s.Name)
				continue
			}
			limit = min(limit, *s.MaxConcurrent)
		}
		limit = v.drives().streamCap(s.Name, limit)
		for id := range n.claims.held {
			if path.Dir(id) == s.Name {
				limit--
			}
		}
		room[s.Name] = limit
	}
	slices.Sort(n.unserialized)
	return room
}

// choose fills the span from the ranked list. Boosted briefs get at most driveSlots until the rest have had their turn.
func (v *View) choose(n *nextUp, all []pick, room map[string]int) {
	take := func(p pick) bool {
		if room[p.s.Name] <= 0 {
			n.capped[p.s.Name]++
			return false
		}
		room[p.s.Name]--
		n.picks = append(n.picks, p)
		return true
	}
	var waiting []pick
	boosted := 0
	for _, p := range all {
		if len(n.picks) >= v.Span {
			break
		}
		if p.boost > 0 && boosted >= driveSlots && room[p.s.Name] > 0 {
			waiting = append(waiting, p)
		} else if take(p) && p.boost > 0 {
			boosted++
		}
	}
	for _, p := range waiting {
		if len(n.picks) >= v.Span {
			n.overDrive++
			continue
		}
		take(p)
	}
}

// nextUpNotices is what the list has to say about itself. claimed is the notice that claims could not be read, if any.
func (v *View) nextUpNotices(n *nextUp) (r report, claimed string) {
	r.N = append(r.N, n.coverage...)
	if len(v.streams) > 0 && len(v.drives().active) > 0 && v.MainHealth.State == "" {
		r.note("%s", mainUnknown)
	}
	if !n.claims.known {
		claimed = fmt.Sprintf("claim filtering UNAVAILABLE — %s. Next-up's %d eligible brief(s) are an UNFILTERED SUPERSET: briefs already claimed by an open origin branch are still listed. Do not dispatch from this run; use --require-claims to fail instead of degrading", n.claims.why(), n.eligible)
		r.N = append(r.N, claimed)
	}
	if d := strings.TrimSpace(n.claims.decayed); d != "" {
		r.note("could-not-check: claims not decayed — %s. Branches whose PR/merge request has already merged or closed are still counted as claims, so the briefs they hold may be silently held back (HeldByStreamCap) and the Next-up rows below are a SUBSET, not the full dispatchable set", d)
	}
	if n.eligible > v.Overflow {
		r.note("Next-up overflow: %d of %d eligible shown, %d held back (%s) — WIP pressure", len(n.picks), n.eligible, n.heldBack(), v.heldReason(n))
	}
	if k := len(n.unserialized); k > 0 {
		r.note("Next-up could-not-check: %d stream(s) declare max-concurrent (%s) but claim filtering did not run — in-flight is unknowable, so they are held back to zero rather than offered unserialized", k, strings.Join(n.unserialized, ", "))
	}
	for _, p := range n.picks {
		a := v.artifacts(p.s, p.b.Num)
		if p.b.Status != "todo" || p.b.Schema == placeholderV1 || a == nil {
			continue
		}
		if bf, err := v.brief(a.path); err == nil && bf != nil && bf.Gate == "human" && bf.DecisionIssue == 0 {
			r.note("%s: brief %s is gate:human and picked for Next-up at todo but has no decision-issue — file one via --decision-issues", a.path, bf.Brief)
		}
	}
	return r, claimed
}

// MainHealth is what the caller says of main: green, or red with the issues whose fixes come first. Empty is unknown.
type MainHealth struct {
	State string
	Fixes map[string]bool
}

func (m MainHealth) String() string {
	switch m.State {
	case "":
		return couldNotCheck
	case "red":
		return "red:" + strings.Join(slices.Sorted(maps.Keys(m.Fixes)), ",")
	}
	return m.State
}

func ParseMainHealth(text string) (m MainHealth, err error) {
	text = strings.TrimSpace(text)
	if text == "" || text == "green" {
		return MainHealth{State: text}, nil
	}
	refs, red := strings.CutPrefix(text, "red:")
	if !red {
		return m, fmt.Errorf("--main-health: %q is not one of green | red:<owner/repo#N>[,...] (omit the flag for could-not-check)", text)
	}
	m = MainHealth{"red", map[string]bool{}}
	for _, r := range strings.FieldsFunc(refs, func(c rune) bool { return c == ',' || c == ' ' }) {
		if !fullIssueRe.MatchString(r) {
			return MainHealth{}, fmt.Errorf("--main-health: %q is not a full owner/repo#N issue ref (a bare #N is ambiguous across repos)", r)
		}
		m.Fixes[r] = true
	}
	if len(m.Fixes) == 0 {
		return MainHealth{}, errors.New("--main-health: red: needs at least one owner/repo#N tracking issue — a red main with no tracking issue names no fix to rank")
	}
	return m, nil
}

const mainUnknown = "main-red arm could not check — no `--main-health` input was supplied, so whether main is red is unknown here (statusgen does not read live CI). A main-red fix cannot be lifted into the critical tier on this run; this is not a reading that main is green."
