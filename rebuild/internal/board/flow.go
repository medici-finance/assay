package board

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// Flow says for every brief how long it waited, was worked on, stood blocked and stood unverified. Gate telemetry says how often
// the gates fired and caught something, from files a collector left in the root.

const exitUnchecked = 3

type stretch struct {
	Status  string `json:"status"`
	Seconds int64  `json:"seconds,omitempty"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

func (s stretch) String() string {
	if s.Status == "measured" {
		return fmt.Sprintf("%ds", s.Seconds)
	}
	return s.Status
}

// flowReader reads the history of single briefs. grain is the usual time between two recordings: nothing shorter is measured.
type flowReader struct {
	of    map[string][]historyEvent
	stays map[string][]dwell
	grain int64
	window
}

func newFlowReader(events []historyEvent, w window) *flowReader {
	f := &flowReader{of: map[string][]historyEvent{}, stays: map[string][]dwell{}, grain: -1, window: w}
	var times, gaps []int64
	for _, e := range events {
		f.of[e.Brief] = append(f.of[e.Brief], e)
		if at, err := time.Parse(time.RFC3339, e.TS); err == nil {
			times = append(times, at.Unix())
		}
	}
	for _, own := range f.of {
		slices.SortStableFunc(own, func(a, b historyEvent) int { return strings.Compare(a.TS, b.TS) })
	}
	for _, d := range dwells(events) {
		f.stays[d.brief] = append(f.stays[d.brief], d)
	}
	slices.Sort(times)
	times = slices.Compact(times)
	for i := 1; i < len(times); i++ {
		gaps = append(gaps, times[i]-times[i-1])
	}
	if slices.Sort(gaps); len(gaps) > 0 {
		f.grain = gaps[len(gaps)/2]
	}
	return f
}

func unmeasured(format string, a ...any) stretch {
	return stretch{Status: couldNotCheck, Reason: fmt.Sprintf(format, a...)}
}

func (f *flowReader) stretch(secs int64, from, to time.Time) stretch {
	if secs < f.grain {
		return stretch{Status: "< resolution"}
	}
	return stretch{Status: "measured", Seconds: secs, From: stampUTC(from), To: stampUTC(to)}
}

// first is when a brief first entered one of the statuses.
func (f *flowReader) first(id string, after time.Time, statuses ...string) (time.Time, bool) {
	for _, e := range f.of[id] {
		if at, err := time.Parse(time.RFC3339, e.TS); in(e.To, statuses...) && err == nil && !at.Before(after) {
			return at, true
		}
	}
	return time.Time{}, false
}

// queued is the time from the last dependency finishing to the work starting.
func (f *flowReader) queued(id string, deps []string, handedOver map[string]bool) stretch {
	var free time.Time
	if own := f.of[id]; len(deps) == 0 {
		if len(own) == 0 {
			return unmeasured("%s: no historian record at all", id)
		}
		at, err := time.Parse(time.RFC3339, own[0].TS)
		if err != nil {
			return unmeasured("%s: unparsable first historian timestamp", id)
		}
		free = at
	}
	for _, dep := range deps {
		at, ok := f.first(dep, time.Time{}, "done", "verified")
		if handedOver[dep] {
			at, ok = f.first(dep, time.Time{}, "implemented", "done", "verified")
		}
		if !ok {
			return unmeasured("%s: dependency %s has no recorded done/verified transition in the historian", id, dep)
		}
		if at.After(free) {
			free = at
		}
	}
	start, ok := f.first(id, free, "in-progress")
	switch {
	case !ok:
		return unmeasured("%s: no recorded in-progress observation at/after its eligible-at instant", id)
	case start.Before(f.since) || !start.Before(f.until):
		return unmeasured("%s: in-progress instant falls outside the requested [since, until) window", id)
	}
	return f.stretch(int64(start.Sub(free).Seconds()), free, start)
}

// handedOver is the producers whose delivery a receipt already lets the brief build on.
func (v *View) handedOver(id string) map[string]bool {
	from := map[string]bool{}
	if e := v.eligibility()[id]; e != nil {
		for _, h := range e.handoffs {
			from[h.Producer] = h.State == satisfied
		}
	}
	return from
}

// spent adds up the stays that match; none is what to say when there are none.
func (f *flowReader) spent(id, none string, is func(dwell) bool) stretch {
	var secs int64
	var from, to time.Time
	for _, d := range f.stays[id] {
		if !is(d) || d.end.Before(f.since) || !d.end.Before(f.until) {
			continue
		}
		if to.IsZero() || d.start.Before(from) {
			from = d.start
		}
		if d.end.After(to) {
			to = d.end
		}
		secs += int64(d.end.Sub(d.start).Seconds())
	}
	if to.IsZero() {
		return unmeasured("%s: %s", id, none)
	}
	return f.stretch(secs, from, to)
}

func typical(all []stretch) any {
	var secs []int64
	for _, s := range all {
		if s.Status == "measured" {
			secs = append(secs, s.Seconds)
		}
	}
	out := struct {
		Status string `json:"status"`
		N      int    `json:"n"`
		Median int64  `json:"median_seconds,omitempty"`
	}{couldNotCheck, len(secs), 0}
	if slices.Sort(secs); len(secs) >= enoughSamples {
		out.Status, out.Median = "ok", secs[len(secs)/2]
	}
	return out
}

type flowValue struct {
	Status  string  `json:"status"`
	Seconds int64   `json:"seconds,omitempty"`
	Value   float64 `json:"value,omitempty"`
	Reason  string  `json:"reason,omitempty"`
}

// runners says why the load on the CI runners is not known; nothing yet reads how long a check runs.
func (v *View) runners(forge bool, hours float64) flowValue {
	reason := ""
	switch {
	case !forge:
		reason = "--forge not set — no network access attempted (the gate is the flag, never credential presence)"
	case strings.TrimSpace(os.Getenv("GH_TOKEN")) == "" && strings.TrimSpace(os.Getenv("GITHUB_TOKEN")) == "":
		reason = "no GH_TOKEN/GITHUB_TOKEN in the environment — the forge-derived term is unread, never zero"
	case hours <= 0:
		reason = "--ci-hours-per-day not declared — the divisor is never invented"
	default:
		repo := v.targetRepo()
		if repo == "" {
			reason = "no target repo resolved ($GITHUB_REPOSITORY, git remote origin both unset)"
			break
		}
		fmt.Fprintf(os.Stderr, "flow: querying %s for ci_slot_saturation\n", repo)
		pulls, err := newRest(tokenIn(dotcomTokens)).pulls(repo)
		if err != nil {
			reason = err.Error()
			break
		}
		merged := 0
		for _, p := range pulls {
			if p.MergedAt != "" {
				merged++
			}
		}
		reason = fmt.Sprintf("merged-PR term read (%d merged PR(s) in the fetched set) but the median-CI-wall-clock-per-PR term has no check-run reader in this brief — never reported as a number from one term alone", merged)
	}
	return flowValue{Status: couldNotCheck, Reason: reason}
}

// Flow prints the stretches of every brief.
func (v *View) Flow(since, until string, forge bool, hours float64) int {
	w, err := v.window(since, until)
	if err != nil {
		return failed(1, err)
	}
	if _, err = v.statusMoves(); err == nil {
		err = v.open(true)
	}
	if err != nil {
		return failed(1, fmt.Errorf("flow: %w", err))
	}
	f := newFlowReader(v.moves(), w)
	type row struct {
		ID     string  `json:"id"`
		Queue  stretch `json:"eligible_to_start"`
		Work   stretch `json:"active_work_time"`
		Wait   stretch `json:"external_wait"`
		Verify stretch `json:"verification_time"`
	}
	var rows []row
	parts := make([][]stretch, 4)
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			id := s.Name + "/" + b.Num
			idle := "no completed in-progress dwell in the historian"
			if own := f.of[id]; len(own) > 0 && own[len(own)-1].To == "in-progress" {
				idle = "currently in-progress with no later historian record — the interval is OPEN, never fabricated as a duration"
			}
			r := row{id, f.queued(id, b.Depends, v.handedOver(id)),
				f.spent(id, idle, func(d dwell) bool { return d.status == "in-progress" }),
				f.spent(id, "no completed blocked / blocked-bound-implemented dwell observed", func(d dwell) bool {
					return d.status == "blocked" || d.status == "implemented" && d.next == "blocked"
				}),
				f.spent(id, "no completed implemented→(non-blocked) dwell in the historian", func(d dwell) bool {
					return d.status == "implemented" && d.next != "blocked"
				})}
			rows = append(rows, r)
			for i, s := range []stretch{r.Queue, r.Work, r.Wait, r.Verify} {
				parts[i] = append(parts[i], s)
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b row) int { return strings.Compare(a.ID, b.ID) })
	grain, cadence := flowValue{Status: couldNotCheck}, couldNotCheck
	if f.grain >= 0 {
		grain, cadence = flowValue{Status: "measured", Seconds: f.grain}, fmt.Sprint(f.grain)
	}
	ci, gates := v.runners(forge, hours), v.gateCatches()
	if v.JSON {
		type environment struct {
			Version string `json:"statusgen_version"`
			Since   string `json:"window_since"`
			Until   string `json:"window_until"`
			Cadence string `json:"regen_cadence"`
			Models  string `json:"model_versions"`
		}
		type medians struct {
			Queue  any `json:"eligible_to_start"`
			Work   any `json:"active_work_time"`
			Wait   any `json:"external_wait"`
			Verify any `json:"verification_time"`
		}
		span := w.json()
		if code := emitIndented(struct {
			Generated   string      `json:"generated"`
			Window      spanJSON    `json:"window"`
			Environment environment `json:"environment"`
			Grain       flowValue   `json:"resolution"`
			Briefs      []row       `json:"briefs"`
			Medians     medians     `json:"medians"`
			CI          flowValue   `json:"ci_slot_saturation"`
			Gates       gateCatches `json:"gate_catch_override"`
		}{stampUTC(v.now), span, environment{Version, span.Since, span.Until, cadence, couldNotCheck}, grain, rows,
			medians{typical(parts[0]), typical(parts[1]), typical(parts[2]), typical(parts[3])}, ci, gates}); code != 0 {
			return code
		}
		return exitUnchecked // the load on the runners is never known
	}
	fmt.Printf("flow -- %s ... %s (resolution: %s)\n", w.json().Since, w.json().Until, cadence)
	for _, r := range rows {
		fmt.Printf("  %-24s eligible_to_start=%s active_work_time=%s external_wait=%s verification_time=%s\n", r.ID, r.Queue, r.Work, r.Wait, r.Verify)
	}
	for _, part := range [][3]string{{"ci_slot_saturation", ci.Status, ci.Reason}, {"gate_catch_override", gates.Status, gates.Reason}} {
		fmt.Printf("%s: %s\n", part[0], part[1])
		if part[2] != "" {
			fmt.Printf("  ↳ %s\n", part[2])
		}
	}
	return exitUnchecked
}

type prVerdict struct {
	Number  int    `json:"number"`
	Verdict string `json:"appVerdict"`
	Outcome string `json:"outcome"`
}

func (p prVerdict) real() bool     { return p.Number != 0 }
func (p prVerdict) approved() bool { return p.Verdict == "APPROVED" }
func (p prVerdict) reversed() bool {
	return p.approved() && in(p.Outcome, "human-rejected", "reworked", "closed-unmerged")
}

type defectFinding struct {
	PR int `json:"pr"`
}

func (d defectFinding) real() bool { return d.PR != 0 }

type gateClass struct {
	Class   string       `json:"class"`
	Tested  bool         `json:"mutationTested"`
	Audited bool         `json:"auditSourced"`
	Fires   []gtGateFire `json:"fires"`
}

type gtGateFire struct {
	PR      int   `json:"pr"`
	Blocked *bool `json:"blockedDefect"`
}

func (g gateClass) real() bool { return g.Class != "" }

// caught counts the fires that stopped a defect, and those nobody judged.
func (g gateClass) caught() (blocked, unknown int) {
	for _, f := range g.Fires {
		if f.Blocked == nil {
			unknown++
		} else if *f.Blocked {
			blocked++
		}
	}
	return blocked, unknown
}

// collected reads a file of rows that a collector left. missing says why there is nothing to read in it.
func collected[T interface{ real() bool }](v *View, name string) (rows []T, missing string, err error) {
	raw, err := os.ReadFile(v.path(name))
	if os.IsNotExist(err) {
		return nil, name + " missing", nil
	} else if err != nil {
		return nil, "", err
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, "", fmt.Errorf("malformed JSON: %w", oldNames(err))
	}
	if len(rows) > 0 && !slices.ContainsFunc(rows, T.real) {
		return nil, fmt.Sprintf("%s: %d row(s), 0 recognized — schema mismatch, not an absence of records", name, len(rows)), nil
	}
	return rows, "", nil
}

type rate struct {
	Num int `json:"num"`
	Den int `json:"den"`
}

// overridden is how many approvals of the review app a human took back.
func overridden(all []prVerdict) (r rate, names []string) {
	for _, p := range all {
		if p.approved() {
			r.Den++
			if p.reversed() {
				r.Num++
				names = append(names, fmt.Sprintf("#%d", p.Number))
			}
		}
	}
	slices.Sort(names)
	return r, names
}

type gateCatches struct {
	Status  string      `json:"status"`
	Rate    *rate       `json:"override_rate,omitempty"`
	Classes []gateCatch `json:"gate_classes,omitempty"`
	Reason  string      `json:"reason,omitempty"`
}

type gateCatch struct {
	Class   string `json:"class"`
	Fires   int    `json:"fires"`
	Blocked int    `json:"blocked"`
	Unknown int    `json:"unknown,omitempty"`
	Known   bool   `json:"catch_known"`
}

func (v *View) gateCatches() (out gateCatches) {
	verdicts, noVerdicts, err := collected[prVerdict](v, "pr-verdicts.json")
	if err != nil {
		return gateCatches{Status: couldNotCheck, Reason: "pr-verdicts.json: " + err.Error()}
	}
	gates, noGates, err := collected[gateClass](v, "gates.json")
	if err != nil {
		return gateCatches{Status: couldNotCheck, Reason: "gates.json: " + err.Error()}
	}
	var gaps []string
	if noVerdicts != "" {
		gaps = append(gaps, "override-rate: "+noVerdicts)
	} else {
		r, _ := overridden(verdicts)
		out.Rate = &r
	}
	if noGates != "" {
		gaps = append(gaps, "gate-classes: "+noGates)
	}
	slices.SortStableFunc(gates, func(a, b gateClass) int { return strings.Compare(a.Class, b.Class) })
	for _, g := range gates {
		if blocked, unknown := g.caught(); !g.Audited {
			out.Classes = append(out.Classes, gateCatch{g.Class, len(g.Fires), blocked, unknown, unknown == 0})
			if unknown > 0 {
				gaps = append(gaps, fmt.Sprintf("gate-class %s: %d of %d fire(s) carry no blockedDefect verdict", g.Class, unknown, len(g.Fires)))
			}
		}
	}
	out.Status, out.Reason = "ok", strings.Join(gaps, "; ")
	if len(gaps) > 0 {
		out.Status = couldNotCheck
	}
	return out
}

type auditLine struct {
	Tool   string `json:"tool"`
	Verb   string `json:"verb"`
	PR     *int   `json:"pr"`
	Result string `json:"result"`
}

// auditGates tells which lines of the audit log are fires of a gate.
var auditGates = map[string]func(auditLine) bool{
	"deskpost-refusal": func(l auditLine) bool { return l.Result == "refused" },
	"app-review-request-changes": func(l auditLine) bool {
		return l.Tool == "deskpost" && in(l.Verb, "review:request-changes", "review:correctness:request-changes")
	},
	"security-review-request-changes": func(l auditLine) bool { return l.Tool == "deskpost" && l.Verb == "review:security:request-changes" },
}

func (v *View) auditLog() (out []auditLine, missing string, err error) {
	f, err := os.Open(v.path("audit.jsonl"))
	if os.IsNotExist(err) {
		return nil, "audit.jsonl missing", nil
	} else if err != nil {
		return nil, "", err
	}
	defer f.Close()
	n := 0
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for lines.Scan() {
		if len(lines.Bytes()) == 0 {
			continue
		}
		n++
		var l auditLine
		if err := json.Unmarshal(lines.Bytes(), &l); err != nil {
			return nil, "", fmt.Errorf("malformed line %d: %w", n, oldNames(err))
		}
		if l.Tool != "" && l.Result != "" {
			out = append(out, l)
		}
	}
	switch {
	case lines.Err() != nil:
		return nil, "", lines.Err()
	case n == 0:
		return nil, "audit.jsonl present but empty — an append-only log with no lines is a collection failure, not a quiet window", nil
	case len(out) == 0:
		return nil, fmt.Sprintf("audit.jsonl: %d line(s), 0 recognized as deskkit audit records — schema mismatch, not an absence of events", n), nil
	}
	return out, "", nil
}

func (r rate) String() string {
	switch s := fmt.Sprintf("%d/%d", r.Num, r.Den); {
	case r.Den == 0:
		return s + " n=0 (no data — not a rate)"
	case r.Den < enoughSamples:
		return fmt.Sprintf("%s small-n (n=%d)", s, r.Den)
	default:
		return s
	}
}

// GateTelemetry prints how often approvals were taken back, and what each gate caught.
func (v *View) GateTelemetry() int {
	verdicts, noVerdicts, err1 := collected[prVerdict](v, "pr-verdicts.json")
	findings, noFindings, err2 := collected[defectFinding](v, "defect-findings.json")
	gates, noGates, err3 := collected[gateClass](v, "gates.json")
	log, noLog, err4 := v.auditLog()
	for i, err := range []error{err1, err2, err3, err4} {
		if err != nil {
			return failed(1, fmt.Errorf("gate-telemetry: %s: %w", []string{"pr-verdicts.json", "defect-findings.json", "gates.json", "audit.jsonl"}[i], err))
		}
	}
	code := 0
	unread := func(what, why string) {
		fmt.Printf("%s: could-not-check (%s)\n", what, why)
		code = exitUnchecked
	}
	named := func(r rate, names []string) string {
		s := r.String()
		if len(names) == 0 {
			return s
		}
		share, rest, _ := strings.Cut(s, " ")
		if rest != "" {
			rest = " " + rest
		}
		return share + " (" + strings.Join(names, " ") + ")" + rest
	}
	fmt.Printf("GATE-TELEMETRY root=%s\noverride-rate:\n", v.root)
	if noVerdicts != "" {
		unread("  a) app-approved-then-human-reversed", noVerdicts)
	} else {
		fmt.Printf("  a) app-approved-then-human-reversed: override-rate %s\n", named(overridden(verdicts)))
	}
	if why := cmp.Or(noFindings, noVerdicts); why != "" {
		unread("  b) merged-PR-named-by-defect-finding", why)
	} else {
		merged, outside := map[int]bool{}, 0
		for _, p := range verdicts {
			merged[p.Number] = merged[p.Number] || p.approved() && p.Outcome == "merged"
		}
		var r rate
		for _, ok := range merged {
			if ok {
				r.Den++
			}
		}
		var names []string
		for _, f := range findings {
			if ok, known := merged[f.PR]; !known {
				outside++
			} else if name := fmt.Sprintf("#%d", f.PR); ok && !in(name, names...) {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		r.Num = len(names)
		fmt.Printf("  b) merged-PR-named-by-defect-finding: override-rate %s\n", named(r, names))
		if outside > 0 {
			fmt.Printf("     note: %d defect finding(s) named PRs outside this window's pr-verdicts.json — not counted\n", outside)
		}
	}
	const reversal = "ready-reversal"
	ready, back := map[int]bool{}, map[int]bool{}
	for _, l := range log {
		if l.PR != nil && l.Tool == "deskpost" {
			if l.Verb == reversal {
				back[*l.PR] = true
			}
			if l.Verb == reversal || l.Verb == "ready" && l.Result == "ok" {
				ready[*l.PR] = true
			}
		}
	}
	switch what := "  c) human-gate-flip-reversal"; {
	case noLog != "":
		unread(what, noLog)
	case len(back) == 0:
		unread(what, fmt.Sprintf("numerator unobservable: no desk tool emits a %q record; %d ready-flip(s) seen", reversal, len(ready)))
	default:
		fmt.Printf("%s: override-rate %s\n", what, rate{len(back), len(ready)})
	}
	if noGates != "" {
		unread("gate-classes", noGates)
	}
	slices.SortStableFunc(gates, func(a, b gateClass) int { return strings.Compare(a.Class, b.Class) })
	for _, g := range gates {
		what, fires, audited := "gate-class "+g.Class, len(g.Fires), auditGates[g.Class]
		blocked, unknown := g.caught()
		if g.Audited {
			if noLog != "" || audited == nil {
				unread(what, cmp.Or(noLog, "auditSourced, but no audit selector is defined for this class — a fire count of 0 would be unmeasured"))
				continue
			}
			fires, blocked, unknown = 0, 0, 0
			for _, l := range log {
				if audited(l) {
					fires++
				}
			}
		}
		if unknown > 0 || g.Audited && fires > 0 {
			code = exitUnchecked
		}
		fmt.Printf("%s: fires=%d", what, fires)
		switch {
		case fires == 0 && !g.Tested:
			fmt.Println(" mutationTested=false ceremonial-or-untested")
		case fires == 0:
			fmt.Println(" mutationTested=true proven-able-to-fire (operator-asserted in gates.json; NOT corroborated against a mutation-test artifact)")
		case g.Audited:
			fmt.Printf(" mutationTested=%t catch-rate=could-not-check (this surface records that the gate fired, not whether the fire blocked a real defect)\n",
				g.Tested)
		case unknown > 0:
			fmt.Printf(" blocked=%d unknown=%d mutationTested=%t catch-rate=could-not-check "+
				"(%d of %d fire(s) carry no blockedDefect verdict; blocked counts only the %d measured)\n",
				blocked, unknown, g.Tested, unknown, fires, fires-unknown)
		case blocked == 0:
			fmt.Printf(" blocked=0 mutationTested=%t catch-rate=%s\n", g.Tested, strings.Replace(rate{0, fires}.String()+" ", " ", " fires-without-catching ", 1))
		default:
			fmt.Printf(" blocked=%d mutationTested=%t catch-rate=%s\n", blocked, g.Tested, rate{blocked, fires})
		}
	}
	return code
}
