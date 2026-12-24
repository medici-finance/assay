package kit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
)

// Write limits. Local-only, refused and similar outcomes cost nothing; see chargesBudget.
const (
	PerPRLimit      = 20
	PerRepoLimit    = 100
	EvidenceLimit   = 30 // deskevidence writes that carry no PR number
	budgetWindow    = time.Hour
	breakerTrip     = 5
	backstopTrip    = 4 * breakerTrip
	breakerCooldown = 15 * time.Minute

	PRBoundVerbNew    = "new-bound"
	PRBoundVerbAttach = "attach-pr"

	// ScanOverrideVerb is the audit verb of a recorded scan override; it is not a write.
	ScanOverrideVerb = "scan_override"
)

// point is an audit entry as the meters see it.
type point struct {
	ts                 time.Time
	result, verb, repo string
	pr                 *int
}

func (p point) prBound(tool string) bool {
	return tool == "deskfile" && in(p.verb, PRBoundVerbNew, PRBoundVerbAttach)
}

func (p point) target() string {
	repo := or(p.repo, "(no repo)")
	if p.pr != nil {
		return fmt.Sprintf("%s#%d", repo, *p.pr)
	}
	return repo
}

func charges(tool string, p point) bool {
	if tool == "deskgit" && in(p.verb, "fetch", "heads") && in(p.result, ResultOK, ResultUnverifiable) {
		return false
	}
	return !in(p.result, ResultLocal, ResultRefused, ResultNoop, ResultRateLimited, ResultDisabled, ResultDryRun,
		ResultUnwritten, ResultContended)
}

func nonProgress(result string) bool { return in(result, ResultRefused, ResultUnwritten) }

func breakerIgnores(result string) bool {
	return in(result, ResultLocal, ResultRateLimited, ResultDisabled, ResultDryRun, ResultNoop, ResultContended)
}

// meter is one limit on a tool's writes. A budget counts charged writes in the last hour; a breaker counts the
// attempts in a row that changed nothing.
type meter struct {
	tool, tier, target string
	refusalTarget      string // target as a refusal words it, when that differs
	advice             string
	breaker, perTarget bool
	limit              int
	scope              func(point) bool
}

const loopAdvice = "This is a LOOP, not a queue: fix the input (the refusal reason is in the audit " +
	"detail) before attempting again, or hand the artifact back to the desk."

func everyPoint(point) bool { return true }

func onRepo(repo string) func(point) bool { return func(p point) bool { return p.repo == repo } }

// read returns how much is used and, when the meter is over its limit, the moment it admits again.
func (m meter) read(points []point, now time.Time) (used int, over bool, freeAt time.Time, members []point) {
	if m.breaker {
		for _, p := range slices.Backward(points) {
			if !m.scope(p) || breakerIgnores(p.result) {
				continue
			}
			if !nonProgress(p.result) {
				break
			}
			members = append(members, p)
		}
		if used = len(members); used >= m.limit {
			freeAt = members[0].ts.Add(breakerCooldown)
		}
		return used, used >= m.limit && now.Before(freeAt), freeAt, members
	}
	for _, p := range points {
		if !p.ts.Before(now.Add(-budgetWindow)) && charges(m.tool, p) && m.scope(p) {
			members = append(members, p)
		}
	}
	if used = len(members); used < m.limit {
		return used, false, freeAt, nil
	}
	return used, true, members[used-m.limit].ts.Add(budgetWindow + time.Second), nil
}

func (m meter) check(points []point, now time.Time) error {
	used, over, freeAt, members := m.read(points, now)
	if !over {
		return nil
	}
	wait := max(freeAt.Sub(now)+time.Second-1, time.Second).Truncate(time.Second)
	secs, free, target := int(wait/time.Second), freeAt.UTC().Format(time.RFC3339), or(m.refusalTarget, m.target)
	if !m.breaker {
		return RateLimitedAfter(fmt.Sprintf(
			"refused: %s hit its %s write budget (%d charged writes on %s in the last hour; max %d) — "+
				"retry-after: %ds (free at %s). DO NOT retry-loop: sleep the full retry-after and "+
				"attempt ONCE, hand the artifact back to the desk, or run the raw command manually. %s",
			m.tool, m.tier, used, target, m.limit, secs, free, m.advice), wait)
	}
	if m.tier == "backstop" {
		names := map[string]bool{}
		for _, p := range members {
			names[p.target()] = true
		}
		target = fmt.Sprintf("%d targets across the watched set (%s)", len(names), strings.Join(SortedKeys(names), ", "))
	}
	return RateLimitedAfter(fmt.Sprintf(
		"refused: %s has made %d consecutive attempts that changed nothing (refused/noop) on %s — "+
			"circuit breaker open (trips at %d) — retry-after: %ds (free at %s). %s "+
			"Retrying does not extend this wait, but it does not shorten it either.",
		m.tool, used, target, m.limit, secs, free, m.advice), wait)
}

// MeterGate names the set of meters a write passes.
type MeterGate string

const (
	GateWriteAt  MeterGate = "write-at"  // a write to one PR or issue
	GateRepoWide MeterGate = "repo-wide" // a write that creates its own target
	GatePRCreate MeterGate = "pr-create"
)

func meters(gate MeterGate, tool, repo string, pr int) []meter {
	scope := onRepo(repo)
	backstop := meter{tier: "backstop", target: tool + " (every target)", breaker: true, limit: backstopTrip, scope: everyPoint,
		advice: "This is a fleet-wide refusal storm, not necessarily YOUR loop: the run's members " +
			"are named above so the stall can be attributed — check the audit detail for " +
			"those targets before assuming your own input is at fault."}
	first := meter{tier: "repo-wide", target: repo, limit: PerPRLimit, refusalTarget: repo + " (all writes by this tool, numbered or not)",
		scope:  func(p point) bool { return scope(p) && !p.prBound(tool) },
		advice: "This verb creates the target it writes to, so it is held at the per-PR cap across the whole repo."}
	stuck := meter{tier: "breaker", target: repo, breaker: true, limit: breakerTrip, scope: scope, advice: loopAdvice,
		refusalTarget: repo + " (all writes by this tool)"}
	switch {
	case repo == "":
		whole := tool + " (no repo scope)"
		return owned(tool, meter{tier: "tool-wide", target: whole, limit: PerPRLimit, scope: everyPoint,
			advice: "This call site passes no repo, so it draws on one budget for the whole tool."},
			meter{tier: "breaker", target: whole, breaker: true, limit: breakerTrip, scope: everyPoint, advice: loopAdvice}, backstop)
	case gate == GatePRCreate:
		first = meter{tier: "new-PR", target: repo, limit: PerPRLimit,
			scope:  func(p point) bool { return scope(p) && !in(p.verb, "update", "edit") },
			advice: "Updates and body edits do not consume this creation budget; the aggregate write limit still applies."}
	case gate == GateWriteAt:
		onPR := func(p point) bool {
			got := 0
			if p.pr != nil {
				got = *p.pr
			}
			return scope(p) && got == pr
		}
		first = meter{tier: "per-PR", target: fmt.Sprintf("%s#%d", repo, pr), perTarget: true, limit: PerPRLimit, scope: onPR,
			advice: "Other writers on this PR may share this budget."}
		if pr == 0 {
			first.target, first.refusalTarget = repo+" (no PR number)", repo+" (writes carrying no PR/issue number)"
			first.perTarget, first.advice = false, "Every write on this repo that carries no PR number shares this one bucket."
			if tool == "deskevidence" {
				first.limit = EvidenceLimit
			}
		}
		stuck.target, stuck.refusalTarget, stuck.perTarget, stuck.scope = first.target, first.refusalTarget, first.perTarget, onPR
	}
	return owned(tool, first, meter{tier: "per-repo", target: repo, limit: PerRepoLimit, scope: scope,
		advice: "Other writers on this repo may share this budget."}, stuck, backstop)
}

func owned(tool string, ms ...meter) []meter {
	for i := range ms {
		ms[i].tool = tool
	}
	return ms
}

func allow(tool string, now time.Time, plan func(tool string) []meter) error {
	tool, err := requireTool(tool)
	if err != nil {
		return err
	}
	points, _, err := readPoints(tool, now)
	if err != nil {
		return err
	}
	for _, m := range plan(tool) {
		if err := m.check(points, now); err != nil {
			return err
		}
	}
	return nil
}

// AllowWrite holds a tool's next write on repo#pr (0 for none) to its limits.
func AllowWrite(tool, repo string, pr int) error { return AllowWriteAt(tool, repo, pr, time.Now()) }

func AllowWriteAt(tool, repo string, pr int, now time.Time) error {
	return allow(tool, now, func(tool string) []meter { return meters(GateWriteAt, tool, repo, pr) })
}

// AllowWriteRepoWide is for a write that creates its own target.
func AllowWriteRepoWide(tool, repo string) error {
	return allow(tool, time.Now(), func(tool string) []meter { return meters(GateRepoWide, tool, repo, 0) })
}

func AllowPRCreate(repo string) error {
	return allow("deskpr", time.Now(), func(tool string) []meter { return meters(GatePRCreate, tool, repo, 0) })
}

// AllowPRBoundWrite is the larger ceiling for deskfile writes tied to a change request.
func AllowPRBoundWrite(repo string, limit int) error {
	if repo == "" || limit < 1 {
		return Unverifiable(fmt.Sprintf(
			"the PR-bound write ceiling cannot be applied (repo %q, limit %d) — holding rather than leaving it unmetered", repo, limit), nil)
	}
	return allow("deskfile", time.Now(), func(tool string) []meter {
		plan := meters(GateRepoWide, tool, repo, 0)
		bound := meter{tier: "PR-bound", target: repo + " (filings and replies bound to change requests)", limit: limit,
			scope:  func(p point) bool { return p.repo == repo && p.prBound(tool) },
			advice: "This is the larger runaway backstop for PR-bound writes (knob write.bound.repo_hour); unbound filings keep the fixed repo-wide ceiling."}
		return owned(tool, append([]meter{bound}, plan[2:]...)...)
	})
}

const (
	MeterAvailable = "available"
	MeterExhausted = "exhausted"
	MeterOpen      = "open"
	MeterHalfOpen  = "half-open" // a breaker past its cooldown: one attempt is let through

	LedgerScope = "this host's audit ledger only; other hosts and provider quota not observed"
)

type MeterReading struct {
	Tier, Target           string
	Breaker                bool
	Used, Limit, Remaining int
	State                  string
	FreeAt                 time.Time
}

type MeterSnapshot struct {
	Tool, Read string
	Meters     []MeterReading
	Admits     bool
	Remaining  int
	FreeAt     time.Time
	Unread     []string // meters that depend on a target the caller did not name
}

// agrees refuses a reading that differs from what the gate itself decides on the same entries.
func (m meter) agrees(used int, over bool, refusal error) error {
	if refusal != nil && !IsRateLimited(refusal) {
		return refusal
	}
	if over == (refusal != nil) && (used >= m.limit || !over) && (over || m.breaker || used < m.limit) {
		return nil
	}
	verdict := "admits"
	if refusal != nil {
		verdict = "refuses"
	}
	return Unverifiable(fmt.Sprintf(
		"the %s meter on %s counts %d against limit %d but its gate %s — the reading cannot match the gate, so no capacity is reported",
		m.tier, m.target, used, m.limit, verdict), nil)
}

// ReadMeters reports what the next write through gate would meet, without spending anything. sharedOnly leaves the
// meters of a single PR unread.
func ReadMeters(gate MeterGate, tool, repo string, pr int, sharedOnly bool, now time.Time) (*MeterSnapshot, error) {
	if gate == GatePRCreate {
		tool = "deskpr"
	}
	tool, err := requireTool(tool)
	if err != nil {
		return nil, err
	}
	points, how, err := readPoints(tool, now)
	if err != nil {
		return nil, err
	}
	snap := &MeterSnapshot{Tool: tool, Read: how, Admits: true, Remaining: -1}
	for _, m := range meters(gate, tool, repo, pr) {
		if sharedOnly && m.perTarget {
			snap.Unread = append(snap.Unread, m.tier+" "+m.target)
			continue
		}
		used, over, freeAt, _ := m.read(points, now)
		if err := m.agrees(used, over, m.check(points, now)); err != nil {
			return nil, err
		}
		r := MeterReading{Tier: m.tier, Target: m.target, Breaker: m.breaker, Used: used, Limit: m.limit, Remaining: -1, State: MeterAvailable}
		if !m.breaker {
			r.Remaining = max(m.limit-used, 0)
		}
		left := r.Remaining
		switch {
		case over:
			r.State, r.FreeAt, left, snap.Admits = MeterExhausted, freeAt, 0, false
			if m.breaker {
				r.State = MeterOpen
			}
			snap.FreeAt = latest(snap.FreeAt, freeAt)
		case m.breaker && used >= m.limit:
			r.State, left = MeterHalfOpen, 1
		}
		snap.Meters = append(snap.Meters, r)
		if left >= 0 && (snap.Remaining < 0 || left < snap.Remaining) {
			snap.Remaining = left
		}
	}
	snap.Remaining = max(snap.Remaining, 0)
	return snap, nil
}

func toPoint(e Entry) (point, error) {
	ts, err := time.Parse(time.RFC3339, e.TS)
	if e.Verb == ScanOverrideVerb && e.Result == ResultOK {
		e.Result = ResultLocal
	}
	return point{ts: ts, result: e.Result, verb: e.Verb, repo: e.Repo, pr: e.PR}, err
}

// readPoints returns the tool's audit entries by time, at least all that can still matter. It reads backwards from
// the newest line and falls back to the whole log when that cannot settle every meter.
func readPoints(tool string, now time.Time) (points []point, how string, err error) {
	how = "bounded reverse read"
	points, ok := recentPoints(tool, now)
	if !ok {
		how = "whole-ledger parse"
		entries, err := LoadEntries()
		if err != nil {
			return nil, "", err
		}
		for _, e := range entries {
			if canonicalToolOr(e.Tool) != tool {
				continue
			}
			p, err := toPoint(e)
			if err != nil {
				return nil, "", Unverifiable(fmt.Sprintf("audit entry for %q has an unparseable ts %q"+recoverAdvice, tool, e.TS, "line"), err)
			}
			points = append(points, p)
		}
	}
	slices.SortStableFunc(points, func(a, b point) int { return a.ts.Compare(b.ts) })
	return points, how, nil
}

// streak follows one breaker scope backwards until its run of refusals is known.
type streak struct {
	trip, run     int
	ended, needed bool // needed: a refusal is recent enough for the breaker to be open
}

func (s *streak) observe(result string, recent bool) {
	if breakerIgnores(result) {
		return
	}
	s.needed = s.needed || nonProgress(result) && recent
	if !s.ended {
		s.run++
		s.ended = !nonProgress(result) || s.run >= s.trip
	}
}

func recentPoints(tool string, now time.Time) ([]point, bool) {
	const (
		maxLines, maxBytes = 200_000, 200 << 20
		skew               = 15 * time.Minute // hosts sharing a log may disagree on the time
	)
	paths, err := auditPaths()
	if err != nil {
		return nil, false
	}
	var points []point
	streaks := map[string]*streak{"*": {trip: backstopTrip}}
	settled, giveUp := false, false
	lines, size := 0, 0
	done := func() bool {
		for _, s := range streaks {
			if s.needed && !s.ended {
				return false
			}
		}
		return settled
	}
	for i := len(paths) - 1; i >= 0 && !giveUp && !done(); i-- {
		err := scanBackwards(paths[i], func(line []byte) bool {
			lines, size = lines+1, size+len(line)
			var e Entry
			if lines > maxLines || size > maxBytes || json.Unmarshal(line, &e) != nil {
				giveUp = true
				return false
			}
			p, err := toPoint(e)
			settled = settled || err == nil && p.ts.Before(now.Add(-budgetWindow-skew))
			if canonicalToolOr(e.Tool) != tool {
				return !done()
			}
			if err != nil {
				giveUp = true
				return false
			}
			points = append(points, p)
			pr := 0
			if p.pr != nil {
				pr = *p.pr
			}
			for _, key := range []string{"*", "r:" + p.repo, fmt.Sprintf("p:%s#%d", p.repo, pr)} {
				if streaks[key] == nil {
					streaks[key] = &streak{trip: breakerTrip}
				}
				streaks[key].observe(p.result, !p.ts.Before(now.Add(-breakerCooldown-skew)))
			}
			return !done()
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, false
		}
	}
	slices.Reverse(points)
	return points, !giveUp
}
