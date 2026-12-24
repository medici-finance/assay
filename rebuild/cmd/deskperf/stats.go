package main

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// spread is nearest-rank percentiles, in milliseconds or calls.
type spread struct {
	P50Ms int64 `json:"p50Ms"`
	P90Ms int64 `json:"p90Ms"`
	MaxMs int64 `json:"maxMs"`
}

func spreadOf(xs []int64) spread {
	if len(xs) == 0 {
		return spread{}
	}
	xs = slices.Sorted(slices.Values(xs))
	rank := func(k float64) int64 { return xs[int(math.Ceil(k/100*float64(len(xs))))-1] }
	return spread{rank(50), rank(90), xs[len(xs)-1]}
}

func walls(rs []record) (ms []int64) {
	for _, r := range rs {
		ms = append(ms, r.WallMs)
	}
	return ms
}

// total saturates, so a huge history never shows a negative sum.
func total(xs []int64) (sum int64) {
	for _, x := range xs {
		if sum > math.MaxInt64-x {
			return math.MaxInt64
		}
		sum += x
	}
	return sum
}

func round(f float64, digits int) float64 {
	p := math.Pow10(digits)
	return math.Round(f*p) / p
}

// percent is part of whole to one digit, and 0 of nothing.
func percent(part, whole int64) float64 {
	if whole <= 0 {
		return 0
	}
	return round(100*float64(part)/float64(whole), 1)
}

func groupBy[K comparable, T any](xs []T, key func(T) K) map[K][]T {
	m := map[K][]T{}
	for _, x := range xs {
		m[key(x)] = append(m[key(x)], x)
	}
	return m
}

func toolOf(r record) string { return r.Tool }

type toolHead struct {
	Tool  string `json:"tool"`
	Count int    `json:"count"`
	spread
}

type toolShare struct {
	SharePct     float64 `json:"sharePct"`
	Refusals     int     `json:"refusals"`
	RefusalRatio float64 `json:"refusalRatio"`
}

type legacyTool struct {
	toolHead
	TotalMs int64 `json:"totalMs"`
	toolShare
}

type slowRun struct {
	TS     string `json:"ts"`
	Tool   string `json:"tool"`
	Verb   string `json:"verb"`
	WallMs int64  `json:"wallMs"`
}

type legacySummary struct {
	Records int          `json:"records"`
	TotalMs int64        `json:"totalMs"`
	Tools   []legacyTool `json:"tools"`
	Slowest []slowRun    `json:"slowest"`
}

// toolCosts gives every tool's runs, dearest first. These sums may wrap, as they always have.
func toolCosts(rs []record) (tools []legacyTool, sum int64) {
	for _, r := range rs {
		sum += r.WallMs
	}
	for tool, runs := range groupBy(rs, toolOf) {
		t := legacyTool{toolHead: toolHead{tool, len(runs), spreadOf(walls(runs))}}
		for _, r := range runs {
			t.TotalMs += r.WallMs
			if slices.Contains([]string{"refused", "unwritten", "unverifiable"}, r.Result) {
				t.Refusals++
			}
		}
		t.SharePct = percent(t.TotalMs, sum)
		t.RefusalRatio = round(float64(t.Refusals)/float64(t.Count), 3)
		tools = append(tools, t)
	}
	slices.SortFunc(tools, func(a, b legacyTool) int {
		return cmp.Or(cmp.Compare(b.TotalMs, a.TotalMs), cmp.Compare(a.Tool, b.Tool))
	})
	return tools, sum
}

func slowest(rs []record, top int) (out []slowRun) {
	rs = slices.Clone(rs)
	slices.SortStableFunc(rs, func(a, b record) int {
		return cmp.Or(cmp.Compare(b.WallMs, a.WallMs), cmp.Compare(a.TS, b.TS), cmp.Compare(a.Tool, b.Tool))
	})
	for _, r := range rs[:min(top, len(rs))] {
		out = append(out, slowRun{r.TS, r.Tool, r.Verb, r.WallMs})
	}
	return out
}

func summariseLegacy(recs []record, top int) legacySummary {
	rs := keep(recs, isLegacy)
	tools, sum := toolCosts(rs)
	return legacySummary{len(rs), sum, tools, slowest(rs, top)}
}

type intervalTool struct {
	toolHead
	SumWallMs int64 `json:"sumWallMs"`
	toolShare
	CPUCount int   `json:"cpuCount"`
	CPUP50Ms int64 `json:"cpuP50Ms"`
	CPUP90Ms int64 `json:"cpuP90Ms"`
	CPUMaxMs int64 `json:"cpuMaxMs"`
}

type counterStats struct {
	Counter     perfrec.Counter `json:"counter"`
	Measured    int             `json:"measured"`
	Unavailable int             `json:"unavailable"`
	Total       int64           `json:"total"`
}

type phaseStats struct {
	Tool    string `json:"tool"`
	Phase   string `json:"phase"`
	Records int    `json:"records"`
	N       int64  `json:"n"`
	spread
}

type intervalSummary struct {
	Records      int            `json:"records"`
	SumWallMs    int64          `json:"sumWallMs"`
	Boundaries   map[string]int `json:"boundaries"`
	CPU          map[string]int `json:"cpu"`
	PhaseOverlap int            `json:"phaseOverlap"`
	Tools        []intervalTool `json:"tools"`
	Counters     []counterStats `json:"counters"`
	Phases       []phaseStats   `json:"phases"`
	Slowest      []slowRun      `json:"slowest"`
}

func summariseIntervals(recs []record, top int) *intervalSummary {
	rs := keep(recs, isInterval)
	if len(rs) == 0 {
		return nil
	}
	tools, sum := toolCosts(rs)
	s := &intervalSummary{Records: len(rs), SumWallMs: sum, Boundaries: map[string]int{}, CPU: map[string]int{}, Slowest: slowest(rs, top)}
	for _, c := range perfrec.Counters {
		s.Counters = append(s.Counters, counterStats{Counter: c})
	}
	type toolPhase struct{ tool, phase string }
	phases := map[toolPhase][]perfrec.PhaseStat{}
	cpu := map[string][]int64{}
	for _, r := range rs {
		s.Boundaries[r.Boundary]++
		s.CPU[r.CPU]++
		if r.PhaseOverlap {
			s.PhaseOverlap++
		}
		if r.CPU == perfrec.CPUMeasured {
			cpu[r.Tool] = append(cpu[r.Tool], *r.CPUMs)
		}
		for i := range s.Counters {
			c := &s.Counters[i]
			if n, has := r.Counters[c.Counter]; has {
				c.Measured++
				c.Total += n
			} else {
				c.Unavailable++
			}
		}
		for _, p := range r.Phases {
			k := toolPhase{r.Tool, p.Name}
			phases[k] = append(phases[k], p)
		}
	}
	for _, t := range tools {
		c := spreadOf(cpu[t.Tool])
		s.Tools = append(s.Tools, intervalTool{t.toolHead, t.TotalMs, t.toolShare, len(cpu[t.Tool]), c.P50Ms, c.P90Ms, c.MaxMs})
	}
	for k, ps := range phases {
		row := phaseStats{Tool: k.tool, Phase: k.phase, Records: len(ps)}
		var ms []int64
		for _, p := range ps {
			row.N += p.N
			ms = append(ms, p.Ms)
		}
		row.spread = spreadOf(ms)
		s.Phases = append(s.Phases, row)
	}
	slices.SortFunc(s.Phases, func(a, b phaseStats) int { return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Phase, b.Phase)) })
	return s
}

// forgeCalls is a run's forge requests, and whether they were counted at all: statusgen never counted its own.
func forgeCalls(r record) (calls int64, measured bool) {
	if isLegacy(r) {
		if r.Tool == "statusgen" || r.ForgeCalls < 0 {
			return 0, false
		}
		return r.ForgeCalls, true
	}
	calls, measured = r.Counters[perfrec.CounterHTTP]
	return calls, measured
}

// hourlyBudget is the smallest number of requests an App installation may make in an hour.
const hourlyBudget = 5000

func budgetPct(calls int64) float64 { return round(100*float64(calls)/hourlyBudget, 2) }

type peak struct {
	PeakHour          string  `json:"peakHour,omitempty"`
	PeakHourCalls     int64   `json:"peakHourCalls"`
	PeakHourBudgetPct float64 `json:"peakHourBudgetPct"`
}

type forgeRow struct {
	Key         string  `json:"key"`
	Runs        int     `json:"runs"`
	Measured    int     `json:"measured"`
	Unavailable int     `json:"unavailable"`
	Calls       int64   `json:"calls"`
	P50PerRun   int64   `json:"p50PerRun"`
	P90PerRun   int64   `json:"p90PerRun"`
	MaxPerRun   int64   `json:"maxPerRun"`
	SharePct    float64 `json:"sharePct"`
	peak
	P90RunBudgetPct    float64 `json:"p90RunBudgetPct"`
	ReleaseTag         string  `json:"releaseTag,omitempty"`
	ReleaseTagConflict bool    `json:"releaseTagConflict,omitempty"`

	unhoured, fromV1 int
}

type forgeSummary struct {
	BudgetPerHour int   `json:"budgetPerHour"`
	Runs          int   `json:"runs"`
	Measured      int   `json:"measured"`
	Unavailable   int   `json:"unavailable"`
	FromV1        int   `json:"fromV1"`
	FromV2        int   `json:"fromV2"`
	Calls         int64 `json:"calls"`
	peak
	Unhoured int        `json:"unhoured"`
	Tools    []forgeRow `json:"tools"`
	Releases []forgeRow `json:"releases"`
}

func forgeRowOf(key string, rs []record) forgeRow {
	row := forgeRow{Key: key, Runs: len(rs)}
	var per []int64
	hours := map[string][]int64{}
	for _, r := range rs {
		calls, measured := forgeCalls(r)
		if !measured {
			row.Unavailable++
			continue
		}
		row.Measured++
		if isLegacy(r) {
			row.fromV1++
		}
		per = append(per, calls)
		if t, err := time.Parse(time.RFC3339, r.TS); err != nil {
			row.unhoured++
		} else {
			hour := t.UTC().Format("2006-01-02T15:00Z")
			hours[hour] = append(hours[hour], calls)
		}
	}
	row.Calls = total(per)
	s := spreadOf(per)
	row.P50PerRun, row.P90PerRun, row.MaxPerRun, row.P90RunBudgetPct = s.P50Ms, s.P90Ms, s.MaxMs, budgetPct(s.P90Ms)
	for _, h := range kit.SortedKeys(hours) {
		if n := total(hours[h]); row.PeakHour == "" || n > row.PeakHourCalls {
			row.peak = peak{h, n, budgetPct(n)}
		}
	}
	return row
}

func summariseForge(recs []record) *forgeSummary {
	rs := keep(recs, func(r record) bool { return r.V3 == nil })
	if len(rs) == 0 {
		return nil
	}
	all := forgeRowOf("", rs)
	rows := func(key func(record) string, tagged bool) (out []forgeRow) {
		for k, runs := range groupBy(rs, key) {
			row := forgeRowOf(k, runs)
			row.SharePct = percent(row.Calls, all.Calls)
			for _, r := range runs {
				if !tagged || r.ReleaseTag == "" || row.ReleaseTagConflict {
					continue
				}
				if row.ReleaseTag != "" && row.ReleaseTag != r.ReleaseTag {
					row.ReleaseTag, row.ReleaseTagConflict = "", true
				} else {
					row.ReleaseTag = r.ReleaseTag
				}
			}
			out = append(out, row)
		}
		slices.SortFunc(out, func(a, b forgeRow) int { return cmp.Or(cmp.Compare(b.Calls, a.Calls), cmp.Compare(a.Key, b.Key)) })
		return out
	}
	return &forgeSummary{BudgetPerHour: hourlyBudget, Runs: all.Runs, Measured: all.Measured, Unavailable: all.Unavailable,
		FromV1: all.fromV1, FromV2: all.Measured - all.fromV1, Calls: all.Calls, peak: all.peak, Unhoured: all.unhoured,
		Tools:    rows(func(r record) string { return perfrec.Label(r.Tool) }, false),
		Releases: rows(func(r record) string { return perfrec.SourceSHA(r.SourceSHA) }, true)}
}

type commandRow struct {
	Tool      string `json:"tool"`
	Verb      string `json:"verb"`
	Schema    string `json:"schema"`
	Boundary  string `json:"boundary"`
	Count     int    `json:"count"`
	SumWallMs int64  `json:"sumWallMs"`
	spread
	CohortSharePct  float64        `json:"cohortSharePct"`
	Outcomes        map[string]int `json:"outcomes"`
	CPUCount        int            `json:"cpuCount"`
	CPUUnavailable  int            `json:"cpuUnavailable"`
	SumCPUMs        int64          `json:"sumCpuMs"`
	HTTPMeasured    int            `json:"httpMeasured"`
	HTTPUnavailable int            `json:"httpUnavailable"`
	HTTPAttempts    int64          `json:"httpAttempts"`
}

type commandSummary struct {
	Rows         []commandRow `json:"rows"`
	Unattributed int          `json:"unattributed"`
	NonProcess   int          `json:"nonProcess"`
	V3Duplicates int          `json:"v3Duplicates"`
	V3Conflicts  int          `json:"v3Conflicts"`
	V3Invalid    int          `json:"v3Invalid"`
	V4Duplicates int          `json:"v4Duplicates,omitempty"`
	V4Conflicts  int          `json:"v4Conflicts,omitempty"`
	V4Invalid    int          `json:"v4Invalid,omitempty"`
}

var outcomes = []string{"ok", "disabled", "refused", "unwritten", "unverifiable", perfrec.Other}

// cohort is the runs whose walls were measured the same way, so that their shares compare.
type cohort struct{ schema, boundary string }

func cohortOf(r record) cohort {
	if isLegacy(r) {
		return cohort{r.Schema, "legacy-wrapper"}
	}
	if isInterval(r) {
		return cohort{perfrec.SchemaV2, r.Boundary}
	}
	return cohort{r.Schema, r.Boundary}
}

func (s *commandSummary) addRows(recs []record) {
	type command struct {
		cohort
		tool, verb string
	}
	rs := keep(recs, func(r record) bool {
		if r.V3 != nil && r.V3.Kind != perfrec.ObservationProcess {
			s.NonProcess++
			return false
		}
		return r.WallMs >= 0
	})
	cohorts := groupBy(rs, cohortOf)
	for k, runs := range groupBy(rs, func(r record) command {
		return command{cohortOf(r), perfrec.Label(r.Tool), perfrec.Label(r.Verb)}
	}) {
		ms := walls(runs)
		row := commandRow{Tool: k.tool, Verb: k.verb, Schema: k.schema, Boundary: k.boundary, Count: len(runs), SumWallMs: total(ms),
			spread: spreadOf(ms), Outcomes: map[string]int{}}
		row.CohortSharePct = percent(row.SumWallMs, total(walls(cohorts[k.cohort])))
		var cpu, http []int64
		for _, r := range runs {
			if slices.Contains(outcomes, r.Result) {
				row.Outcomes[r.Result]++
			} else {
				row.Outcomes[perfrec.Other]++
			}
			if r.CPU == perfrec.CPUMeasured {
				cpu = append(cpu, *r.CPUMs)
			}
			if calls, measured := forgeCalls(r); measured {
				http = append(http, calls)
			}
		}
		row.CPUCount, row.CPUUnavailable, row.SumCPUMs = len(cpu), len(runs)-len(cpu), total(cpu)
		row.HTTPMeasured, row.HTTPUnavailable, row.HTTPAttempts = len(http), len(runs)-len(http), total(http)
		s.Rows = append(s.Rows, row)
	}
	slices.SortFunc(s.Rows, func(a, b commandRow) int {
		return cmp.Or(cmp.Compare(b.SumWallMs, a.SumWallMs), cmp.Compare(a.Schema, b.Schema), cmp.Compare(a.Boundary, b.Boundary),
			cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Verb, b.Verb))
	})
}

type requestRow struct {
	Kind             perfrec.ObservationKind `json:"observationKind"`
	Class            perfrec.RequestClass    `json:"class"`
	Origin           perfrec.Origin          `json:"origin"`
	Protocol         string                  `json:"protocol"`
	Resource         string                  `json:"resource"`
	Outcome          string                  `json:"outcome"`
	Attempts         int64                   `json:"attempts"`
	DurationMeasured int64                   `json:"durationMeasured"`
	DurationSumMs    int64                   `json:"durationSumMs"`
	MaxMs            int64                   `json:"maxMs"`
	P50Ms            *int64                  `json:"p50Ms,omitempty"`
	P90Ms            *int64                  `json:"p90Ms,omitempty"`
	Points           *int64                  `json:"points,omitempty"`
	PointsUnit       perfrec.PointUnit       `json:"pointsUnit,omitempty"`
	PointsCoverage   perfrec.Coverage        `json:"pointsCoverage"`
	PointSamples     int64                   `json:"pointSamples"`
}

func requestRows(stats []perfrec.V3RequestStats) (rows []requestRow) {
	for _, x := range stats {
		r := requestRow{Kind: x.Kind, Class: x.Class, Origin: x.Origin, Protocol: x.Protocol, Resource: x.Resource, Outcome: x.Outcome,
			Attempts: x.Attempts, DurationMeasured: x.DurationCoverage[perfrec.CoverageMeasured], DurationSumMs: x.DurationSumMs,
			MaxMs: x.DurationMaxMs, PointsCoverage: x.Points.Coverage, PointSamples: x.PointSamples}
		if p50, ok := perfrec.EstimateDurationPercentile(x.DurationBins, 50); ok {
			p90, _ := perfrec.EstimateDurationPercentile(x.DurationBins, 90)
			r.P50Ms, r.P90Ms = &p50, &p90
		}
		if x.Points.Coverage == perfrec.CoverageMeasured && x.Points.Value != nil {
			r.Points, r.PointsUnit = x.Points.Value, x.Points.Unit
		}
		rows = append(rows, r)
	}
	return rows
}

type toolRequests struct {
	Tool     string       `json:"tool"`
	Records  int          `json:"records"`
	Requests []requestRow `json:"requests"`
}

func requestsByTool(recs []record, permission perfrec.Profile, filter perfrec.V3Filter) (out []toolRequests, err error) {
	byTool := groupBy(keep(recs, isV3), toolOf)
	for _, tool := range kit.SortedKeys(byTool) {
		s, err := perfrec.ReduceV3(byTool[tool], permission, "tool", filter)
		if err != nil {
			return nil, err
		}
		if rows := requestRows(s.Requests); len(rows) > 0 {
			out = append(out, toolRequests{tool, s.Records, rows})
		}
	}
	return out, nil
}

type dayWall struct {
	Records int `json:"records"`
	spread
	SumMs int64 `json:"sumMs"`
}

type dayRow struct {
	Day              string       `json:"day"`
	Tool             string       `json:"tool"`
	Count            int          `json:"count"`
	V1               *dayWall     `json:"perfV1,omitempty"`
	V2               *dayWall     `json:"perfV2,omitempty"`
	V3               *dayWall     `json:"perfV3,omitempty"`
	ForgeCalls       int64        `json:"forgeCalls"`
	ForgeMeasured    int          `json:"forgeMeasured"`
	ForgeUnavailable int          `json:"forgeUnavailable"`
	Requests         []requestRow `json:"requests,omitempty"`
}

type daySummary struct {
	Records      int      `json:"records"`
	Undated      int      `json:"undated"`
	Unattributed int      `json:"unattributed"` // always 0: a workflow filter has dropped such records before
	V3Records    int      `json:"v3Records"`
	V3Duplicates int      `json:"v3Duplicates"`
	V3Conflicts  int      `json:"v3Conflicts"`
	V3Invalid    int      `json:"v3Invalid"`
	Rows         []dayRow `json:"rows"`
}

type v4Day struct {
	Day     string            `json:"day"`
	Tool    string            `json:"tool"`
	Summary perfrec.V4Summary `json:"summary"`
}

type dayTool struct{ day, tool string }

// byDay sorts records into days and tools; the day "" holds those whose time does not parse.
func byDay(rs []record) (keys []dayTool, days map[dayTool][]record) {
	days = groupBy(rs, func(r record) dayTool {
		t, err := time.Parse(time.RFC3339, r.TS)
		if err != nil {
			return dayTool{}
		}
		return dayTool{t.UTC().Format(time.DateOnly), r.Tool}
	})
	for k := range days {
		if k.day != "" {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b dayTool) int { return cmp.Or(cmp.Compare(a.day, b.day), cmp.Compare(a.tool, b.tool)) })
	return keys, days
}

func summariseDays(recs []record, permission perfrec.Profile, filter perfrec.V3Filter) (s daySummary, v4 []v4Day, err error) {
	rs := keep(recs, func(r record) bool { return !isV4(r) })
	s.Records, s.V3Records = len(rs), len(keep(rs, isV3))
	keys, days := byDay(rs)
	s.Undated = len(days[dayTool{}])
	wall := func(rs []record) *dayWall {
		if len(rs) == 0 {
			return nil
		}
		return &dayWall{len(rs), spreadOf(walls(rs)), total(walls(rs))}
	}
	for _, k := range keys {
		runs := days[k]
		row := dayRow{Day: k.day, Tool: k.tool, Count: len(runs),
			V1: wall(keep(runs, isLegacy)), V2: wall(keep(runs, isInterval)), V3: wall(keep(runs, isV3))}
		var calls []int64
		for _, r := range runs {
			if n, measured := forgeCalls(r); measured {
				calls = append(calls, n)
			}
		}
		row.ForgeCalls, row.ForgeMeasured, row.ForgeUnavailable = total(calls), len(calls), len(runs)-len(calls)
		v3, err := perfrec.ReduceV3(runs, permission, "tool", filter)
		if err != nil {
			return s, nil, err
		}
		row.Requests = requestRows(v3.Requests)
		s.Rows = append(s.Rows, row)
	}
	keys, days = byDay(keep(recs, isV4))
	for _, k := range keys {
		sum, err := perfrec.ReduceV4(days[k], permission, "tool", filter)
		if err != nil {
			return s, nil, err
		}
		v4 = append(v4, v4Day{k.day, k.tool, sum})
	}
	return s, v4, nil
}

type stepRow struct {
	Step  string `json:"step"`
	Count int    `json:"count"`
	spread
}

type bootRole struct {
	Role    string    `json:"role"`
	Steps   []stepRow `json:"steps"`
	TotalMs int64     `json:"totalMs"`
}

type bootSummary struct {
	Records int        `json:"records"`
	Roles   []bootRole `json:"roles"`
}

func summariseSteps(rs []record) bootSummary {
	s := bootSummary{Records: len(rs)}
	roles := groupBy(rs, func(r record) string { return r.Role })
	for _, role := range kit.SortedKeys(roles) {
		b := bootRole{Role: role}
		for verb, runs := range groupBy(roles[role], func(r record) string { return r.Verb }) {
			b.Steps = append(b.Steps, stepRow{strings.TrimPrefix(verb, stepPrefix), len(runs), spreadOf(walls(runs))})
		}
		for _, r := range roles[role] {
			b.TotalMs += r.WallMs
		}
		slices.SortFunc(b.Steps, func(a, b stepRow) int {
			return cmp.Or(cmp.Compare(rank(a.Step), rank(b.Step)), cmp.Compare(a.Step, b.Step))
		})
		s.Roles = append(s.Roles, b)
	}
	return s
}

// rank is a step's place in a boot; an unknown step comes last.
func rank(step string) int {
	if i := slices.Index(kit.PerfSteps, step); i >= 0 {
		return i
	}
	return len(kit.PerfSteps)
}
