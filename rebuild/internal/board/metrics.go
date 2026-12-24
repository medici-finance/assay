package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// The flow numbers: how fast work moves, how much of the time it waits, and how often it passes at first sight.

const enoughSamples = 5

type window struct{ since, until time.Time }

func (w window) has(ts string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, ts)
	return t.UTC(), err == nil && !t.Before(w.since) && t.Before(w.until)
}

func (v *View) window(since, until string) (w window, err error) {
	w.until = v.now
	if until != "" {
		if w.until, err = time.Parse(time.DateOnly, until); err != nil {
			return w, fmt.Errorf("--until must be YYYY-MM-DD: %w", err)
		}
	}
	w.since = w.until.AddDate(0, 0, -28)
	if since != "" {
		if w.since, err = time.Parse(time.DateOnly, since); err != nil {
			return w, fmt.Errorf("--since must be YYYY-MM-DD: %w", err)
		}
	}
	if w.since.After(w.until) {
		return w, fmt.Errorf("--since is after --until")
	}
	return w, nil
}

type spanJSON struct {
	Since string `json:"since"`
	Until string `json:"until"`
}

func (w window) json() spanJSON { return spanJSON{stampUTC(w.since), stampUTC(w.until)} }

func stampUTC(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// measured opens every report.
type measured struct {
	Generated string   `json:"generated"`
	Window    spanJSON `json:"window"`
	State     string   `json:"state"`
}

func (m *measured) known(ok bool) bool {
	m.State = couldNotCheck
	if ok {
		m.State = "ok"
	}
	return ok
}

// metric is one report. text, when it is asked for, goes under a line naming the report and its window.
type metric struct {
	title          string
	briefs, events bool // what is loaded first, and refused when it cannot be
	measure        func(v *View, w window, m measured) (report any, text string)
}

var metrics = map[string]metric{
	"throughput":       {"weighted throughput", true, true, throughput},
	"leadtime":         {"lead time authored->done, by size", true, true, leadTime},
	"net-flow":         {"per-stream net flow", true, true, netFlow},
	"flow-efficiency":  {"flow efficiency", false, true, flowEfficiency},
	"first-pass-yield": {"first-pass yield", true, true, firstPass},
	"review-rework":    {"review-rework", false, false, reviewRework},
	"decision-latency": {"decision latency", false, false, decisionLatency},
	"assayscore":       {"AssayScore", true, true, assayScore},
}

// Metric prints one of the metrics over a window of days.
func (v *View) Metric(name, since, until string) int {
	m := metrics[name]
	w, err := v.window(since, until)
	if err != nil {
		return failed(1, err)
	}
	if m.briefs {
		err = v.open(true)
	}
	if err == nil && m.events {
		_, err = v.statusMoves()
	}
	if err != nil {
		return failed(1, fmt.Errorf("%s: %w", name, err))
	}
	report, text := m.measure(v, w, measured{Generated: stampUTC(v.now), Window: w.json()})
	if v.JSON {
		return emitIndented(report)
	}
	fmt.Printf("%s -- %s ... %s%s\n", m.title, w.json().Since, w.json().Until, text)
	return 0
}

func emitIndented(value any) int {
	out, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return failed(1, err)
	}
	fmt.Println(string(out))
	return 0
}

func round1(f float64) float64 { return float64(int64(f*10+0.5)) / 10 }

// percentile is the value a share q of the way up the sorted values.
func percentile(values []float64, q float64) float64 {
	values = slices.Sorted(slices.Values(values))
	return round1(values[min(int(float64(len(values))*q), len(values)-1)])
}

func median(values []float64) float64 {
	values = slices.Sorted(slices.Values(values))
	n := len(values)
	if n%2 == 1 {
		return round1(values[n/2])
	}
	return round1((values[n/2-1] + values[n/2]) / 2)
}

// moves is the status history with a brief of this tree named the same way however a line spells it.
func (v *View) moves() []historyEvent {
	events, _ := v.statusMoves()
	reg, _ := v.aliases()
	if reg == nil {
		return events
	}
	own := reg.Self
	if own == "" {
		var published []string
		for alias, r := range reg.Repos {
			if !r.Unpublished {
				published = append(published, alias)
			}
		}
		if len(published) != 1 {
			return events
		}
		own = published[0]
	}
	if _, ok := reg.Repos[own]; !ok {
		return events
	}
	known := map[string]bool{}
	for c := range v.cards(v.streams) {
		if num, ok := briefNum(c.File.Path); ok && uuidV4.MatchString(c.File.ID) {
			known[filepath.Base(c.Stream.Dir)+"/"+num] = true
		}
	}
	events = slices.Clone(events)
	for i, e := range events {
		if at := strings.LastIndex(e.Brief, ":"); at > 0 && in(e.Brief[:at], own, reg.Cell+":"+own) && known[e.Brief[at+1:]] {
			events[i].Brief = e.Brief[at+1:]
		}
	}
	return events
}

var effortPoints = map[string]float64{"S": 1, "M": 3, "L": 8}

type points struct {
	Points  float64 `json:"points"`
	Count   int     `json:"count"`
	Unknown int     `json:"unknown_effort"`
}

// donePoints weighs the briefs finished in a window by effort; those of the issue loop are counted apart.
func (v *View) donePoints(events []historyEvent, w window) (authored, loop points) {
	effort := once(v, "efforts", func() map[string]string {
		out := map[string]string{}
		for _, s := range v.streams {
			for _, b := range s.Briefs {
				out[s.Name+"/"+b.Num] = b.Effort
			}
		}
		return out
	})
	for _, e := range events {
		if _, ok := w.has(e.TS); !ok || e.To != "done" {
			continue
		}
		into := &authored
		if strings.HasPrefix(e.Brief, "issue-loop/") {
			into = &loop
		}
		if p := effortPoints[effort[e.Brief]]; p > 0 {
			into.Points += p
			into.Count++
		} else {
			into.Unknown++
		}
	}
	return authored, loop
}

func throughput(v *View, w window, m measured) (any, string) {
	a, l := v.donePoints(v.moves(), w)
	all := points{a.Points + l.Points, a.Count + l.Count, a.Unknown + l.Unknown}
	m.known(all.Count > 0)
	return struct {
		measured
		Authored points `json:"authored"`
		Loop     points `json:"issue_loop"`
		Total    points `json:"total"`
	}{m, a, l, all}, fmt.Sprintf("\n  authored:   %.0f pts (%d briefs, %d unknown-effort)\n  issue-loop: %.0f pts (%d briefs, %d unknown-effort)\n"+
		"  total:      %.0f pts (%d briefs) [%s]", a.Points, a.Count, a.Unknown, l.Points, l.Count, l.Unknown, all.Points, all.Count, m.State)
}

// leadDays are the days from authoring to done of the briefs finished in a window, by effort.
func (v *View) leadDays(events []historyEvent, w window) map[string][]float64 {
	type origin struct {
		effort string
		at     time.Time
	}
	began := once(v, "authored", func() map[string]origin {
		out := map[string]origin{}
		for c := range v.cards(v.streams) {
			num, ok := briefNum(c.File.Path)
			if at, dated := isoDate(leadingDateRe.FindString(strings.TrimSpace(c.File.Authored))); ok && dated {
				out[filepath.Base(c.Stream.Dir)+"/"+num] = origin{c.File.Effort, at}
			}
		}
		return out
	})
	out := map[string][]float64{}
	for _, e := range events {
		if o := began[e.Brief]; e.To == "done" && effortPoints[o.effort] > 0 {
			if done, ok := w.has(e.TS); ok {
				out[o.effort] = append(out[o.effort], max(done.Sub(o.at).Hours()/24, 0))
			}
		}
	}
	return out
}

func leadTime(v *View, w window, m measured) (any, string) {
	type stat struct {
		Median float64 `json:"median_days,omitempty"`
		P85    float64 `json:"p85_days,omitempty"`
		N      int     `json:"n"`
		State  string  `json:"state,omitempty"`
	}
	days, sizes, text := v.leadDays(v.moves(), w), map[string]stat{}, ""
	for _, size := range []string{"S", "M", "L"} {
		if d := days[size]; len(d) > 0 {
			sizes[size] = stat{Median: median(d), P85: percentile(d, 0.85), N: len(d)}
			text += fmt.Sprintf("\n  %s: median=%.1fd p85=%.1fd (n=%d)", size, sizes[size].Median, sizes[size].P85, len(d))
		} else {
			sizes[size] = stat{State: couldNotCheck}
			text += "\n  " + size + ": could-not-check (n=0)"
		}
	}
	m.known(len(days) > 0)
	return struct {
		measured
		BySize map[string]stat `json:"by_size"`
	}{m, sizes}, text
}

func netFlow(v *View, w window, m measured) (any, string) {
	type row struct {
		Stream   string `json:"stream"`
		Arrivals int    `json:"arrivals"`
		Done     int    `json:"completions"`
		Net      int    `json:"net_flow"`
		Backlog  int    `json:"backlog"`
		Stalled  bool   `json:"stalled"`
		Last     string `json:"last_transition,omitempty"`
	}
	arrived, done, last := map[string]int{}, map[string]int{}, map[string]time.Time{}
	for _, e := range v.moves() {
		stream, _, _ := strings.Cut(e.Brief, "/")
		at, inside := w.has(e.TS)
		if inside && e.From == "" {
			arrived[stream]++
		}
		if inside && e.To == "done" {
			done[stream]++
		}
		if at.After(last[stream]) {
			last[stream] = at
		}
	}
	var rows []row
	text := ""
	for _, s := range v.streams {
		r := row{Stream: s.Name, Arrivals: arrived[s.Name], Done: done[s.Name], Net: arrived[s.Name] - done[s.Name]}
		for _, b := range s.Briefs {
			if in(b.Status, "todo", "in-progress") {
				r.Backlog++
			}
		}
		at := last[s.Name]
		r.Stalled = s.Status == "active" && r.Backlog > 0 && (at.IsZero() || v.now.Sub(at) >= 14*24*time.Hour)
		if !at.IsZero() {
			r.Last = stampUTC(at)
		}
		rows = append(rows, r)
		text += fmt.Sprintf("\n  %-24s arrivals=%d completions=%d net=%d backlog=%d", s.Name, r.Arrivals, r.Done, r.Net, r.Backlog)
		if r.Stalled {
			text += "  STALLED"
		}
	}
	m.known(len(rows) > 0)
	return struct {
		measured
		Streams []row `json:"streams"`
	}{m, rows}, text
}

// dwell is a stay in one status that a later line of the history ends.
type dwell struct {
	brief, status, next string
	start, end          time.Time
}

func dwells(events []historyEvent) (out []dwell) {
	of := map[string][]historyEvent{}
	for _, e := range events {
		of[e.Brief] = append(of[e.Brief], e)
	}
	for _, brief := range slices.Sorted(maps.Keys(of)) {
		own := of[brief]
		slices.SortStableFunc(own, func(a, b historyEvent) int { return strings.Compare(a.TS, b.TS) })
		for i := range own[1:] {
			start, err1 := time.Parse(time.RFC3339, own[i].TS)
			end, err2 := time.Parse(time.RFC3339, own[i+1].TS)
			if err1 == nil && err2 == nil && !end.Before(start) {
				out = append(out, dwell{brief, own[i].To, own[i+1].To, start, end})
			}
		}
	}
	return out
}

type efficiency struct {
	Efficiency   float64 `json:"efficiency,omitempty"`
	TouchSeconds int64   `json:"touch_seconds"`
	WaitSeconds  int64   `json:"wait_seconds"`
	Touches      int     `json:"touch_intervals"`
	Waits        int     `json:"wait_intervals"`
}

// efficiency is the share of the time between statuses that somebody was at work.
func (v *View) efficiency(w window) (e efficiency, ok bool) {
	events, _ := v.statusMoves()
	for _, d := range dwells(events) {
		if d.end.Before(w.since) || !d.end.Before(w.until) {
			continue
		}
		switch secs := int64(d.end.Sub(d.start).Seconds()); d.status {
		case "in-progress":
			e.TouchSeconds += secs
			e.Touches++
		case "todo", "implemented", "verified":
			e.WaitSeconds += secs
			e.Waits++
		}
	}
	all := e.TouchSeconds + e.WaitSeconds
	if e.Touches+e.Waits < enoughSamples || all == 0 {
		return e, false
	}
	e.Efficiency = float64(int64(float64(e.TouchSeconds)/float64(all)*1000+0.5)) / 1000
	return e, true
}

func flowEfficiency(v *View, w window, m measured) (any, string) {
	e, ok := v.efficiency(w)
	text := fmt.Sprintf(": could-not-check (%d completed dwell intervals)", e.Touches+e.Waits)
	if m.known(ok) {
		text = fmt.Sprintf(": %.2f (touch=%ds over %d, wait=%ds over %d)", e.Efficiency, e.TouchSeconds, e.Touches, e.WaitSeconds, e.Waits)
	}
	return struct {
		measured
		efficiency
	}{m, e}, text
}

var briefLineRe = regexp.MustCompile(`(?m)^[ \t]*Brief:[ \t]*(\S+)[ \t]*$`)

// mergedBriefs is the latest merged change of each brief that a change names, and how many name none.
func mergedBriefs(repo string, since time.Time) (of map[string]forgeChange, unlinked int, err error) {
	changes, err := mergedSince(repo, since)
	of = map[string]forgeChange{}
	for _, c := range changes {
		id := ""
		for _, line := range outsideFences(c.Body) {
			if m := briefLineRe.FindStringSubmatch(line); m != nil {
				id = strings.TrimRight(m[1], ".,;:")
				break
			}
		}
		if id == "" {
			unlinked++
		} else if had, ok := of[id]; !ok || c.MergedAt > had.MergedAt {
			of[id] = c
		}
	}
	return of, unlinked, err
}

type yield struct {
	N         int     `json:"n"`
	FirstPass int     `json:"first_pass"`
	Yield     float64 `json:"yield,omitempty"`
	Unlinked  int     `json:"unlinked_excluded"`
}

// yield counts the briefs finished in a window that no review, verdict or finding sent back.
func (v *View) yield(report string, w window) (y yield, ok bool) {
	repo := v.forgeRepo(report)
	if repo == "" {
		return y, false
	}
	of, unlinked, err := mergedBriefs(repo, w.since)
	if err != nil {
		return y, false
	}
	y.Unlinked = unlinked
	events, _ := v.statusMoves()
	for _, e := range events {
		change, linked := of[e.Brief]
		if _, inside := w.has(e.TS); !inside || e.To != "done" || !linked || !strings.Contains(e.Brief, "/") {
			continue
		}
		sent, err := changesRequested(repo, change.Number)
		if err != nil {
			continue
		}
		y.N++
		b := v.ownBrief(e.Brief)
		if sent == 0 && !v.found(e.Brief) && (b == nil || briefdoc.LastVerdict(b.Evidence, false) != briefdoc.VerdictFail) {
			y.FirstPass++
		}
	}
	if y.N > 0 {
		y.Yield = round1(float64(y.FirstPass) / float64(y.N) * 100)
	}
	return y, y.N > 0
}

func firstPass(v *View, w window, m measured) (any, string) {
	y, ok := v.yield("first-pass-yield", w)
	text := fmt.Sprintf(": could-not-check (unlinked=%d)", y.Unlinked)
	if m.known(ok) {
		text = fmt.Sprintf(": %.1f%% (%d/%d, unlinked=%d)", y.Yield, y.FirstPass, y.N, y.Unlinked)
	}
	return struct {
		measured
		yield
	}{m, y}, text
}

func reviewRework(v *View, w window, m measured) (any, string) {
	out := struct {
		measured
		N        int            `json:"n"`
		Unlinked int            `json:"unlinked_excluded"`
		Mean     float64        `json:"mean_rounds,omitempty"`
		Rounds   map[string]int `json:"rounds_distribution"`
	}{measured: m, Rounds: map[string]int{}}
	total := 0
	if repo := v.forgeRepo("review-rework"); repo != "" {
		if of, unlinked, err := mergedBriefs(repo, w.since); err == nil {
			out.Unlinked, out.Rounds = unlinked, map[string]int{"0": 0, "1": 0, "2": 0, "3+": 0}
			for _, id := range slices.Sorted(maps.Keys(of)) {
				sent, err := changesRequested(repo, of[id].Number)
				if err != nil {
					continue
				}
				out.N++
				total += sent
				if bucket := fmt.Sprint(sent); sent < 3 {
					out.Rounds[bucket]++
				} else {
					out.Rounds["3+"]++
				}
			}
		}
	}
	if !out.known(out.N > 0) {
		return out, fmt.Sprintf(": could-not-check (unlinked=%d)", out.Unlinked)
	}
	out.Mean = round1(float64(total) / float64(out.N))
	return out, fmt.Sprintf(": n=%d mean=%.1f dist=%v (unlinked=%d)", out.N, out.Mean, out.Rounds, out.Unlinked)
}

const decisionLabel = "needs-decision"

// answered are the hours each decision closed in the window had waited.
func answered(closed []forgeIssue, w window) (hours []float64) {
	for _, is := range closed {
		opened, err := time.Parse(time.RFC3339, is.CreatedAt)
		if at, ok := w.has(is.ClosedAt); ok && err == nil && !at.Before(opened) {
			hours = append(hours, at.Sub(opened).Hours())
		}
	}
	return hours
}

type hoursStat struct {
	Unit  string   `json:"unit,omitempty"`
	P50   *float64 `json:"p50,omitempty"`
	P90   *float64 `json:"p90,omitempty"`
	State string   `json:"state,omitempty"`
	N     int      `json:"n"`
}

func hoursOf(hours []float64) hoursStat {
	if len(hours) == 0 {
		return hoursStat{State: couldNotCheck}
	}
	p50, p90 := percentile(hours, 0.5), percentile(hours, 0.9)
	return hoursStat{Unit: "hours", P50: &p50, P90: &p90, N: len(hours)}
}

func (h hoursStat) String() string {
	if h.State != "" || h.P50 == nil {
		return fmt.Sprintf("could-not-check (n=%d)", h.N)
	}
	return fmt.Sprintf("p50=%.1fh p90=%.1fh (n=%d)", *h.P50, *h.P90, h.N)
}

func decisionLatency(v *View, w window, m measured) (any, string) {
	out := struct {
		measured
		Latency hoursStat `json:"latency"`
		WIP     int       `json:"wip"`
		Age     float64   `json:"oldest_open_age_hours,omitempty"`
		Oldest  int       `json:"oldest_open_issue,omitempty"`
	}{measured: m}
	var open, closed []forgeIssue
	repo := v.forgeRepo("decision-latency")
	ok := repo != ""
	if ok {
		var err1, err2 error
		open, err1 = forgeIssues(repo, "open", decisionLabel)
		closed, err2 = forgeIssues(repo, "closed", decisionLabel)
		ok = err1 == nil && err2 == nil
	}
	if !out.known(ok) {
		return out, ": could-not-check"
	}
	hours := answered(closed, w)
	for i, h := range hours { // counted in whole seconds
		hours[i] = math.Trunc(h*3600+1e-6) / 3600
	}
	out.Latency, out.WIP = hoursOf(hours), len(open)
	var first time.Time
	for _, is := range open {
		if at, err := time.Parse(time.RFC3339, is.CreatedAt); err == nil && (out.Oldest == 0 || at.Before(first)) {
			first, out.Oldest = at, is.Number
		}
	}
	if out.Oldest != 0 {
		out.Age = round1(v.now.Sub(first).Hours())
	}
	return out, fmt.Sprintf(": %s, wip=%d, oldest=%.1fh (#%d)", out.Latency, out.WIP, out.Age, out.Oldest)
}

// The score is the geometric mean of the dimensions that can be read. Two of them are placed in the band of the last 90 days.

type subScore struct {
	Score  *float64 `json:"score"`
	State  string   `json:"state"`
	Reason string   `json:"reason,omitempty"`
}

func unscored(format string, a ...any) subScore {
	return subScore{State: couldNotCheck, Reason: fmt.Sprintf(format, a...)}
}

func scored(share float64) subScore {
	s := round1(100 * min(max(share, 0), 1))
	return subScore{Score: &s, State: "ok"}
}

type band struct {
	Lo    float64 `json:"band_lo,omitempty"`
	Hi    float64 `json:"band_hi,omitempty"`
	N     int     `json:"n"`
	State string  `json:"state"`
}

func bandOf(seen []float64) band {
	if len(seen) < enoughSamples {
		return band{N: len(seen), State: couldNotCheck}
	}
	return band{percentile(seen, 0.10), percentile(seen, 0.90), len(seen), "ok"}
}

// place scores a value by where it falls in the band; up is whether more is better.
func (b band) place(dim, seen string, value float64, up bool) subScore {
	switch {
	case b.State != "ok":
		return unscored("%s baseline guard: %d trailing-90d %sobservations (<%d)", dim, b.N, seen, enoughSamples)
	case b.Hi <= b.Lo:
		return unscored("%s baseline band is degenerate (band_hi == band_lo)", dim)
	case up:
		return scored((value - b.Lo) / (b.Hi - b.Lo))
	}
	return scored((b.Hi - value) / (b.Hi - b.Lo))
}

func assayScore(v *View, w window, m measured) (any, string) {
	const week = 7
	type speed struct {
		Median float64 `json:"median_lead_days,omitempty"`
		N      int     `json:"n"`
		State  string  `json:"state"`
	}
	type flow struct {
		Efficiency float64 `json:"efficiency,omitempty"`
		State      string  `json:"state"`
	}
	type quality struct {
		FirstPass int     `json:"first_pass"`
		N         int     `json:"n"`
		Yield     float64 `json:"yield,omitempty"`
		State     string  `json:"state"`
	}
	type value struct {
		Points float64 `json:"throughput_points"`
		Hours  float64 `json:"decision_hours,omitempty"`
		Raw    float64 `json:"v_raw,omitempty"`
		State  string  `json:"state"`
		Note   string  `json:"note,omitempty"`
	}
	type inputs struct {
		Speed   speed   `json:"speed"`
		Flow    flow    `json:"flow"`
		Quality quality `json:"quality"`
		Value   value   `json:"value"`
	}
	type baseline struct {
		spanJSON
		Speed band `json:"speed"`
		Value band `json:"value"`
	}
	events, _ := v.statusMoves()
	base := window{w.until.AddDate(0, 0, -90), w.until}
	subs := map[string]subScore{
		"speed": unscored("speed lead-time could-not-check"), "flow": unscored("flow primitive could-not-check"),
		"quality": unscored("quality first-pass-yield could-not-check"),
		"value":   unscored("value V_raw could-not-check (no in-window decision-hours)"),
	}
	used := inputs{speed{State: couldNotCheck}, flow{State: couldNotCheck}, quality{State: couldNotCheck}, value{State: couldNotCheck,
		Note: "denominator = decision-queue dwell; review-latency + gate-touch terms are future substrate"}}
	leads := func(w window) (all []float64) {
		for _, days := range v.leadDays(events, w) {
			all = append(all, days...)
		}
		return all
	}
	was := baseline{base.json(), bandOf(leads(base)), band{State: couldNotCheck}}
	if days := leads(w); len(days) > 0 {
		used.Speed = speed{median(days), len(days), "ok"}
		subs["speed"] = was.Speed.place("speed", "", used.Speed.Median, false)
	}
	if e, ok := v.efficiency(w); ok {
		used.Flow = flow{e.Efficiency, "ok"}
		subs["flow"] = scored(e.Efficiency)
	}
	y, ok := v.yield("assayscore/quality", w)
	used.Quality.FirstPass, used.Quality.N = y.FirstPass, y.N
	if ok {
		share := float64(y.FirstPass) / float64(y.N)
		used.Quality.State, used.Quality.Yield = "ok", round1(share*1000)/1000
		subs["quality"] = scored(share)
	}
	earned := func(w window) float64 { authored, _ := v.donePoints(events, w); return authored.Points }
	used.Value.Points = earned(w)
	repo := v.forgeRepo("assayscore/value")
	var closed []forgeIssue
	err := fmt.Errorf("no target repo resolved")
	if repo != "" {
		closed, err = forgeIssues(repo, "closed", decisionLabel)
	}
	perHour := func(w window) (hours, raw float64) {
		for _, h := range answered(closed, w) {
			hours += h
		}
		if hours <= 0 {
			return 0, 0
		}
		return hours, earned(w) / hours
	}
	if hours, raw := perHour(w); err != nil {
		subs["value"] = unscored("value V_raw could-not-check (decision queue unreadable)")
	} else if hours > 0 {
		used.Value.Hours, used.Value.Raw, used.Value.State = round1(hours), round1(raw*1000)/1000, "ok"
		var weeks []float64
		for end := w.until; end.After(base.since); end = end.AddDate(0, 0, -week) {
			if hours, raw := perHour(window{end.AddDate(0, 0, -week), end}); hours > 0 {
				weeks = append(weeks, raw)
			}
		}
		was.Value = bandOf(weeks)
		subs["value"] = was.Value.place("value", "weekly ", raw, true)
	}
	var missing []string
	product, n, text := 1.0, 0, ""
	for _, dim := range []string{"speed", "flow", "quality", "value"} {
		if s := subs[dim]; s.Score != nil {
			product *= *s.Score
			n++
			text += fmt.Sprintf("\n  %-7s %.1f", dim, *s.Score)
		} else {
			missing = append(missing, dim)
			text += fmt.Sprintf("\n  %-7s could-not-check (%s)", dim, s.Reason)
		}
	}
	slices.Sort(missing)
	var score *float64
	head := ": could-not-check (no dimension available)"
	if m.known(n > 0) {
		mean := round1(math.Pow(product, 1/float64(n)))
		score, head = &mean, fmt.Sprintf(": %.1f", mean)
		if len(missing) > 0 {
			head += fmt.Sprintf(" (incomplete; missing: %v)", missing)
		}
	}
	return struct {
		measured
		Score      *float64            `json:"score"`
		Incomplete bool                `json:"incomplete"`
		Missing    []string            `json:"missing,omitempty"`
		Subscores  map[string]subScore `json:"subscores"`
		Inputs     inputs              `json:"inputs"`
		Baseline   baseline            `json:"baseline_window"`
	}{m, score, len(missing) > 0, missing, subs, used, was}, head + text
}

// Backlog draws how many briefs were waiting for a verdict at the end of each day or week.
func (v *View) Backlog(file, since string, daily bool) int {
	name, step, period := historyFile, 7, "weekly"
	if file != "" {
		name = file
	}
	if daily {
		step, period = 1, "daily"
	}
	events, err := v.historyAt(name)
	var from time.Time
	if err == nil && since != "" {
		if from, err = time.Parse(time.DateOnly, since); err != nil {
			err = fmt.Errorf("--since %q is not YYYY-MM-DD: %w", since, err)
		}
	}
	type move struct {
		at time.Time
		historyEvent
	}
	var moves []move
	if err == nil && len(events) > 1 {
		for _, e := range events {
			at, bad := time.Parse(time.RFC3339, e.TS)
			if bad != nil {
				err = fmt.Errorf("malformed timestamp %q for %s: %w", e.TS, e.Brief, bad)
				break
			}
			moves = append(moves, move{at.UTC(), e})
		}
	}
	if err != nil {
		return failed(1, fmt.Errorf("verif-backlog: %w", err))
	}
	slices.SortStableFunc(moves, func(a, b move) int { return a.at.Compare(b.at) })
	begin := func(t time.Time) time.Time { return periodStart(t, daily) }
	var start, last time.Time
	if len(moves) > 0 {
		start, last = begin(moves[0].at), begin(moves[len(moves)-1].at)
	}
	scope := "all history"
	if !from.IsZero() {
		scope = "since " + since
		if s := begin(from); s.After(start) {
			start = s
		}
	}
	if len(moves) == 0 || start.After(last) {
		fmt.Println("insufficient history — need at least two recorded transitions to form a backlog curve")
		return 0
	}
	status, next, rows := map[string]string{}, 0, &page{}
	var waiting []int
	for ; !start.After(last); start = start.AddDate(0, 0, step) {
		for ; next < len(moves) && moves[next].at.Before(start.AddDate(0, 0, step)); next++ {
			status[moves[next].Brief] = moves[next].To
		}
		n := 0
		for _, s := range status {
			if in(s, "implemented", "verified") {
				n++
			}
		}
		waiting = append(waiting, n)
		rows.line("%-12s %8d", start.Format(time.DateOnly), n)
	}
	periods := "periods"
	if len(waiting) == 1 {
		periods = "period"
	}
	p := &page{}
	p.line("statusgen --verif-backlog — awaiting-verification backlog curve (%s)", period)
	p.line("_methodology metric (lead-time debt: impl+verif, merged-not-done) — retained; " +
		"commodity DORA/velocity is DevLake's (oss-replacement/06)_")
	p.para("%s · %d %s · %d transitions", scope, len(waiting), periods, len(events))
	p.line("%-12s %8s\n%s", "period", "backlog", rows)
	bars, ends := sparkline(waiting)
	p.line("awaiting-verification backlog:   %s  (%s)  ← lead-time debt (impl+verif, merged-not-done)", bars, ends)
	fmt.Print(p)
	return 0
}

func sparkline(values []int) (bars, ends string) {
	const runes = "▁▂▃▄▅▆▇█"
	levels := []rune(runes)
	low, high := slices.Min(values), slices.Max(values)
	for _, n := range values {
		at := len(levels) / 2
		if high > low {
			at = (n - low) * (len(levels) - 1) / (high - low)
		}
		bars += string(levels[at])
	}
	if ends = fmt.Sprint(values[0]); len(values) > 1 {
		ends += fmt.Sprintf(" → %d", values[len(values)-1])
	}
	return bars, ends
}
