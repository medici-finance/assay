package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"
	"time"
)

// The four delivery measures: grouped by stream or goal from the status history, and as the published feed from the timing log.

const (
	timingLog      = "docs/streams/.dora-timing.jsonl"
	leadRecord     = "pr_lead_time"
	restoreRecord  = "restore_episode"
	fewBriefs      = 5
	deployRate     = "deployment_frequency"
	changeLead     = "change_lead_time"
	changeFailures = "change_failure_rate"
	reworkRate     = "rework_rate"
	untagged       = "untagged"
)

type doraMetric struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Family   string `json:"family"`
	Value    string `json:"value"`
	Needs    string `json:"needs,omitempty"`
	Computed bool   `json:"computed"`
	Detail   string `json:"detail,omitempty"`
}

func (m doraMetric) show(p *page) {
	needs := ""
	if m.Needs != "" {
		needs = "  [needs: " + m.Needs + "]"
	}
	p.line("  %-28s %s%s", m.Name, m.Value, needs)
	if m.Detail != "" {
		p.line("      %s", m.Detail)
	}
}

type doraGroup struct {
	Key     string                `json:"key"`
	Label   string                `json:"label"`
	N       int                   `json:"n"`
	SmallN  bool                  `json:"small_n"`
	Metrics map[string]doraMetric `json:"metrics"`
}

type doraReport struct {
	Since      string      `json:"since"`
	Until      string      `json:"until"`
	Generated  string      `json:"generated"`
	Note       string      `json:"note"`
	By         string      `json:"by"`
	Groups     []doraGroup `json:"groups"`
	GlobalMTTR doraMetric  `json:"global_mttr"`
}

// tally is what the history and the findings say of one group in the window.
type tally struct {
	done, reverts, findings int
	leads                   []time.Duration
}

func findingWithin(f Finding, w window) bool {
	opened, ok := isoDate(strings.TrimSpace(f.Date))
	return ok && !opened.Before(w.since) && opened.Before(w.until)
}

func backTo(from, to string) bool {
	return in(from, "implemented", "verified", "done") && in(to, "todo", "in-progress", "blocked")
}

// tallies counts by group; key names the group of a brief id or of what a finding affects.
func (v *View) tallies(w window, key func(string) string) map[string]*tally {
	out := map[string]*tally{}
	at := func(id string) *tally {
		k := key(id)
		if out[k] == nil {
			out[k] = &tally{}
		}
		return out[k]
	}
	began, done := map[string]time.Time{}, map[string]bool{}
	events, _ := v.statusMoves()
	for _, e := range events {
		t, err := time.Parse(time.RFC3339, e.TS)
		if err != nil {
			continue
		}
		start, seen := began[e.Brief]
		if e.To == "implemented" && !seen {
			began[e.Brief] = t
		}
		if t.Before(w.since) || t.After(w.until) {
			continue
		}
		if e.To == "done" {
			if !done[e.Brief] {
				done[e.Brief] = true
				at(e.Brief).done++
			}
			if seen {
				g := at(e.Brief)
				g.leads = append(g.leads, t.Sub(start))
			}
		}
		if backTo(e.From, e.To) {
			at(e.Brief).reverts++
		}
	}
	for _, f := range v.findings {
		if findingWithin(f, w) {
			for _, id := range f.Affects {
				at(id).findings++
			}
		}
	}
	return out
}

func (v *View) doraReport(w window, by string) doraReport {
	rep := doraReport{Since: w.since.Format(time.DateOnly), Until: w.until.Format(time.DateOnly), Generated: stampUTC(v.now), By: by,
		Note: "DORA metrics are DIAGNOSTIC, per-project, for continuous improvement — " +
			"never a target, an individual scorecard, or a cross-team comparison (Goodhart's law: a measure " +
			"that becomes a target ceases to be a good measure). A metric that starts driving perverse " +
			"behavior is itself a retro finding.",
		GlobalMTTR: doraMetric{Key: "failed_deploy_recovery_time", Name: "Failed-deploy recovery time (global)", Family: "throughput",
			Value: "unknown", Needs: "verify-desk|manual", Detail: "MTTR stays global-only in v1 -- per-group attribution is noisy; broken-main->green duration is not automated. Supply from verify-desk incident records or manual timing."}}
	goals := map[string]string{}
	for _, s := range v.streams {
		if goals[s.Name] = s.Serves; s.Serves == "" {
			goals[s.Name] = untagged
		}
	}
	key := func(id string) string {
		stream, _, _ := strings.Cut(id, "/")
		if by == "stream" {
			return stream
		}
		if goal, ok := goals[stream]; ok {
			return goal
		}
		return untagged
	}
	groups := v.tallies(w, key)
	for _, s := range v.streams {
		if groups[key(s.Name)] == nil {
			groups[key(s.Name)] = &tally{}
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if by == "goal" {
			if d := goalRank(a) - goalRank(b); d != 0 {
				return d
			}
		}
		return strings.Compare(a, b)
	})
	for _, k := range keys {
		rep.Groups = append(rep.Groups, groups[k].group(k, by, w))
	}
	return rep
}

func goalRank(goal string) int {
	order := []string{"example-app", "example-service", "assay", "platform"}
	if i := slices.Index(order, goal); i >= 0 {
		return i
	}
	return len(order)
}

func (t *tally) group(key, by string, w window) doraGroup {
	g := doraGroup{Key: key, Label: key, N: t.done, SmallN: t.done > 0 && t.done < fewBriefs}
	if by == "goal" && key == untagged {
		g.Label = "untagged (no serves: tag)"
	}
	small := ""
	if g.SmallN {
		small = fmt.Sprintf(" (n=%d)", t.done)
	}
	rate := doraMetric{Key: deployRate, Name: "Deployment frequency", Family: "throughput", Value: "no briefs done in window",
		Detail: "brief-completion proxy -- no briefs reached done in this group during the window"}
	if t.done > 0 {
		weeks := math.Max(w.until.Sub(w.since).Hours()/24/7, 1)
		rate.Computed, rate.Value = true, fmt.Sprintf("%.1f briefs/week", float64(t.done)/weeks)
		rate.Detail = fmt.Sprintf("%d brief(s) reaching done in window (proxy: brief-completion rate%s; aggregate deploy freq uses git commits)", t.done, small)
	}
	lead := doraMetric{Key: changeLead, Name: "Change lead time", Family: "throughput", Value: "unknown",
		Detail: "no implemented->done transitions recorded for this group in window"}
	if all := slices.Sorted(slices.Values(t.leads)); len(all) > 0 {
		lead.Computed = true
		lead.Value = shortDur(all[len(all)/2].Abs()) + " / " + shortDur(all[min(int(float64(len(all))*0.9), len(all)-1)].Abs())
		lead.Detail = fmt.Sprintf("median/p90 implemented->done over %d brief(s)%s", len(all), small)
		if g.SmallN {
			lead.Detail += " [small-n: a median over <5 briefs is an anecdote, not a metric]"
		}
	}
	fail := doraMetric{Key: changeFailures, Name: "Change failure rate", Family: "instability"}
	switch bad := t.findings + t.reverts; {
	case t.done == 0:
		fail.Value, fail.Detail = "unknown", "no briefs done in window -- cannot compute a rate"
	case bad == 0:
		fail.Value, fail.Detail = "0% (proxy)", fmt.Sprintf("0 findings/reverts / %d done brief(s) = 0%% (proxy)%s", t.done, small)
	default:
		percent := float64(bad) / float64(t.done) * 100
		fail.Computed, fail.Value = true, fmt.Sprintf("%.0f%% (proxy)", percent)
		fail.Detail = fmt.Sprintf("%d finding(s) + %d revert(s) / %d done brief(s) = %.0f%% (proxy: findings/reverts over done briefs)%s", t.findings, t.reverts, t.done, percent, small)
	}
	g.Metrics = map[string]doraMetric{deployRate: rate, changeLead: lead, changeFailures: fail,
		reworkRate: {Key: reworkRate, Name: "Rework rate", Family: "instability", Value: "unknown", Needs: "verify-desk|manual",
			Detail: fmt.Sprintf("follow-up briefs/bugs from post-merge defects / merged requires post-merge-defect classification (verify-desk/manual)%s", small)}}
	return g
}

// Dora prints the measures by stream or goal.
func (v *View) Dora(since, by string) int {
	if by == "" {
		by = "stream"
	}
	if by != "stream" && by != "goal" {
		return failed(1, fmt.Errorf("--by must be stream|goal, got %q", by))
	}
	w := window{since: v.now.AddDate(0, 0, -28), until: v.now}
	if since != "" {
		var err error
		if w.since, err = time.Parse(time.DateOnly, since); err != nil {
			return failed(1, fmt.Errorf("--since must be YYYY-MM-DD: %w", err))
		}
	}
	if w.since.After(w.until) {
		return failed(1, errors.New("--since is in the future"))
	}
	if err := v.open(false); err != nil {
		return failed(1, fmt.Errorf("loading streams: %w", err))
	}
	rep := v.doraReport(w, by)
	if v.JSON {
		out, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Print(string(out))
		return 0
	}
	p := &page{}
	p.line("DORA metrics by %s -- %s ... %s", rep.By, rep.Since, rep.Until)
	p.line("%s", rep.Note)
	p.line("Per-group proxy definitions:")
	p.line("  deploy freq = briefs reaching done / window weeks (proxy; aggregate uses git commits)")
	p.line("  lead time   = implemented->done median / p90 from historian")
	p.line("  change fail = (findings dated in window + reverts) / done briefs (proxy; aggregate uses bug issues / merged PRs)")
	p.line("  rework      = unknown (needs: verify-desk|manual, same as aggregate)")
	p.line("  MTTR        = global-only in v1 (per-group attribution noisy)")
	p.para("Groups with n < %d briefs annotate every figure with n=<x> (small-n honesty).", fewBriefs)
	for _, g := range rep.Groups {
		small := ""
		if g.SmallN {
			small = fmt.Sprintf(" [n=%d, small-n]", g.N)
		}
		p.line("=== %s%s ===", g.Label, small)
		for _, k := range []string{deployRate, changeLead, changeFailures, reworkRate} {
			g.Metrics[k].show(p)
		}
		p.line("")
	}
	p.line("=== MTTR (global) ===")
	rep.GlobalMTTR.show(p)
	fmt.Print(p.String())
	return 0
}

type timingRecord struct {
	Type           string `json:"type"`
	FailedRun      int64  `json:"failed_run_id"`
	RestoredAt     string `json:"restored_at"`
	RestoreSeconds int64  `json:"restore_seconds"`
	Repo           string `json:"repo"`
	PR             int    `json:"pr"`
	MergedAt       string `json:"merged_at"`
	LeadSeconds    int64  `json:"lead_seconds"`
}

func (v *View) timings() (out []timingRecord, err error) {
	raw, err := os.ReadFile(v.path(timingLog))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		var r timingRecord
		if err = json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("%s: malformed dora-timing line: %w", v.path(timingLog), oldNames(err))
		}
		out = append(out, r)
	}
	return out, nil
}

type timed struct {
	at      time.Time
	seconds int64
}

// spans are the records of one kind that ended in the window, oldest first.
func spans(records []timingRecord, kind string, w window) (out []timed) {
	for _, r := range records {
		at, seconds := r.MergedAt, r.LeadSeconds
		if kind == restoreRecord {
			at, seconds = r.RestoredAt, r.RestoreSeconds
		}
		if t, err := time.Parse(time.RFC3339, at); r.Type == kind && err == nil && !t.Before(w.since) && t.Before(w.until) {
			out = append(out, timed{t, seconds})
		}
	}
	slices.SortFunc(out, func(a, b timed) int {
		if d := a.at.Compare(b.at); d != 0 {
			return d
		}
		return int(a.seconds - b.seconds)
	})
	return out
}

func hoursAt(all []timed, q float64) float64 {
	hours := make([]float64, len(all))
	for i, t := range all {
		hours[i] = float64(t.seconds) / 3600
	}
	return percentile(hours, q)
}

type timingFigure struct {
	Unit  string   `json:"unit,omitempty"`
	P50   *float64 `json:"p50,omitempty"`
	P90   *float64 `json:"p90,omitempty"`
	State string   `json:"state,omitempty"`
	N     int      `json:"n"`
}

func figure(all []timed) timingFigure {
	if len(all) == 0 {
		return timingFigure{State: couldNotCheck}
	}
	p50, p90 := hoursAt(all, 0.5), hoursAt(all, 0.9)
	return timingFigure{Unit: "hours", P50: &p50, P90: &p90, N: len(all)}
}

func (f timingFigure) String() string {
	if f.State != "" {
		return fmt.Sprintf("could-not-check (n=%d)", f.N)
	}
	return fmt.Sprintf("p50=%.1fh p90=%.1fh (n=%d)", *f.P50, *f.P90, f.N)
}

// DoraTiming prints the recorded lead and restore times of the window.
func (v *View) DoraTiming(since, until string) int {
	w, err := v.window(since, until)
	if err != nil {
		return failed(1, err)
	}
	records, err := v.timings()
	if err != nil {
		return failed(1, fmt.Errorf("dora-timing: %w", err))
	}
	rep := struct {
		Generated string       `json:"generated"`
		Window    spanJSON     `json:"window"`
		Lead      timingFigure `json:"change_lead_time"`
		Restore   timingFigure `json:"time_to_restore"`
	}{stampUTC(v.now), w.json(), figure(spans(records, leadRecord, w)), figure(spans(records, restoreRecord, w))}
	if v.JSON {
		return emitIndented(rep)
	}
	fmt.Printf("DORA timing -- %s ... %s\n", rep.Window.Since, rep.Window.Until)
	fmt.Printf("  change_lead_time: %s\n  time_to_restore:  %s\n", rep.Lead, rep.Restore)
	return 0
}

type feedMetric struct {
	Computed bool               `json:"computed"`
	Needs    []string           `json:"needs,omitempty"`
	State    string             `json:"state"`
	Value    *float64           `json:"value"`
	Unit     string             `json:"unit"`
	Sample   map[string]float64 `json:"sample,omitempty"`
}

func feedTiming(all []timed, limit int, blank string) feedMetric {
	if len(all) == 0 {
		return feedMetric{State: couldNotCheck, Unit: "hours", Needs: []string{blank}}
	}
	m := feedMetric{Computed: true, State: "measured", Unit: "hours"}
	if len(all) > limit {
		all, m.State = all[len(all)-limit:], "partial"
		m.Needs = []string{"the recorded series exceeded the stated result cap; this aggregate covers the most recent capped slice of the window, not every record in it"}
	}
	p50 := hoursAt(all, 0.5)
	m.Value, m.Sample = &p50, map[string]float64{"n": float64(len(all)), "p50_hours": p50, "p90_hours": hoursAt(all, 0.9), "cap": float64(limit)}
	return m
}

func (v *View) failureFeed(w window) feedMetric {
	all := v.tallies(w, func(string) string { return "" })[""]
	if all == nil {
		all = &tally{}
	}
	defects := 0
	for _, f := range v.findings {
		if findingWithin(f, w) {
			defects++
		}
	}
	m := feedMetric{State: couldNotCheck, Unit: "ratio", Needs: []string{"linkage between a change and the incident it caused; this is an unlinked proxy over completed work items, recorded reversions and defect records dated in the stated window"}}
	if all.done == 0 {
		m.Needs = append(m.Needs, "completed work in the stated window to form a denominator")
		return m
	}
	rate := float64(int64(float64(defects+all.reverts)/float64(all.done)*10000+0.5)) / 10000
	m.Computed, m.State, m.Value = true, "partial", &rate
	m.Sample = map[string]float64{"completed_items": float64(all.done), "reversions": float64(all.reverts), "defect_notes_in_window": float64(defects)}
	return m
}

type feedCap struct {
	AppliesTo []string `json:"applies_to"`
	Probe     string   `json:"probe"`
	Limit     *int     `json:"limit"`
	AtLimit   string   `json:"behaviour_at_limit"`
}

// DoraFeed prints the measures as the published feed.
func (v *View) DoraFeed(since, until string, limit int) int {
	w, err := v.window(since, until)
	if err == nil && limit <= 0 {
		err = fmt.Errorf("--dora-limit must be a positive result cap, got %d", limit)
	}
	if err != nil {
		return failed(1, err)
	}
	records, err := v.timings()
	if err != nil {
		return failed(1, fmt.Errorf("dora-json: %w", err))
	}
	if err = v.open(false); err != nil {
		return failed(1, fmt.Errorf("loading streams: %w", err))
	}
	const (
		restore  = "time_to_restore"
		capped   = "at most this many records are aggregated; past the cap the most recent records in the window are used and the metric is marked partial"
		unread   = "; the timing log holds no such record for this window yet, so this interval is unread rather than zero"
		fromTime = " intervals, from the append-only timing log"
	)
	all := map[string]feedMetric{
		changeLead:     feedTiming(spans(records, leadRecord, w), limit, "recorded pull-request commit-to-merge history"+unread),
		restore:        feedTiming(spans(records, restoreRecord, w), limit, "recorded main-branch red-to-green history"+unread),
		changeFailures: v.failureFeed(w),
	}
	state, reason := couldNotCheck, "this feed carries only the metrics computed from this project's own recorded history; deployment frequency is sourced separately and is absent by design. A metric reading could-not-check has no recorded data for the stated window — it is unread, never a measured zero."
	for _, m := range all { // the failure rate is never better than partial, so neither is the feed
		if m.Computed {
			state = "partial"
		}
	}
	return emitIndented(struct {
		Generated string `json:"generated"`
		spanJSON
		State   string                `json:"state"`
		Reason  string                `json:"reason,omitempty"`
		Caps    []feedCap             `json:"caps"`
		Metrics map[string]feedMetric `json:"metrics"`
	}{stampUTC(v.now), w.json(), state, reason, []feedCap{
		{[]string{changeLead}, "recorded pull-request commit-to-merge" + fromTime, &limit, capped},
		{[]string{restore}, "recorded main-branch red-to-green" + fromTime, &limit, capped},
		{[]string{changeFailures}, "completed work items, recorded reversions and defect records dated in the stated window, from the in-repo registers", nil,
			"no result cap; bounded only by the stated window"},
	}, all})
}
