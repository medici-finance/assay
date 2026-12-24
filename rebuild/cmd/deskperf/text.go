package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

func (p *page) pooled(r pooledJSON, sc scope) {
	p.commands(r.Commands, r.Days)
	p.line("")
	if s := r.Summary; s.Records > 0 {
		p.line("deskperf report — %d record(s) over the last %d UTC day(s)%s, total wall %d ms", s.Records, r.Days, sc.suffix(), s.TotalMs)
		p.skipped(r.Skipped)
		p.table("TOOL\tCOUNT\tP50 MS\tP90 MS\tMAX MS\tTOTAL MS\tSHARE %\tREFUSAL RATIO", func(row func(string, ...any)) {
			for _, t := range s.Tools {
				row("%s\t%d\t%d\t%d\t%d\t%d\t%.1f\t%.3f", t.Tool, t.Count, t.P50Ms, t.P90Ms, t.MaxMs, t.TotalMs, t.SharePct, t.RefusalRatio)
			}
		})
		p.slowest(s.Slowest)
	} else {
		p.skipped(r.Skipped)
	}
	if r.V2 != nil {
		if r.Summary.Records > 0 {
			p.line("")
		}
		p.intervals(r.V2, r.Days, sc)
	}
	if r.Forge != nil {
		p.line("")
		p.forge(r.Forge)
		if r.V3 != nil && r.V3.Records > 0 {
			p.line("(the pooled forge section above leaves out perf-v3 http counters, which report their requests " +
				"in the perf-v3 section; --by-day pools them into its per-day forge count, so its totals can be higher)")
		}
	}
	if r.V3 != nil {
		if r.Summary.Records > 0 || r.V2 != nil {
			p.line("")
		}
		p.line("perf-v3 — %d records; %d duplicates; %d conflicting identities excluded; %d invalid",
			r.V3.Records, r.V3.Duplicates, r.V3.Conflicts, r.V3.Invalid)
		p.boundaries(r.V3)
		for _, g := range r.V3.Groups {
			p.line("%s: %d records; summed own-process wall %d ms; measured own CPU %d ms (%d records)",
				g.Key, g.Records, g.SumOwnProcessWallMs, g.SumOwnCPUMs, g.CPURecords)
		}
		for _, x := range r.V3.Requests {
			p.request(x, fmt.Sprintf("%d ms", x.DurationSumMs), "")
		}
		p.line("Intervals overlap; request/child/handler time is never added to process elapsed time. " +
			"Missing measurements remain coverage gaps.")
	}
	if len(r.RequestsByTool) > 0 {
		p.line("\nperf-v3 requests by tool (latency p50/p90 estimated from the durationBins histogram — an " +
			"estimate names no observed duration; points summed where measured only):")
		for _, t := range r.RequestsByTool {
			p.line("\n%s (%d records):", t.Tool, t.Records)
			p.requests(t.Requests)
		}
	}
	if r.V4 != nil {
		p.line("perf-v4 — %d records; %d duplicates; %d conflicting identities excluded; %d invalid",
			r.V4.Records, r.V4.Duplicates, r.V4.Conflicts, r.V4.Invalid)
		p.v4(r.V4)
	}
}

func (p *page) commands(s commandSummary, days int) {
	p.line("command performance — largest accumulated invocation costs first; shares stay within timing cohorts")
	p.line("Window: last %d UTC day(s), including the current partial UTC day.", days)
	p.line("Summed invocation work is not elapsed time; nested/concurrent runs overlap. CPU is own measured CPU; " +
		"HTTP is measured attempts, not points. Missing measurements are not zero. " +
		"Legacy CPU is unavailable here because its process-wide total is not an interval delta.")
	if s.Unattributed+s.NonProcess+s.V3Duplicates+s.V3Conflicts+s.V3Invalid > 0 {
		p.line("excluded: %d unattributed; %d non-process observations; %d v3 duplicates; %d conflicting identities; %d invalid",
			s.Unattributed, s.NonProcess, s.V3Duplicates, s.V3Conflicts, s.V3Invalid)
	}
	if s.V4Duplicates+s.V4Conflicts+s.V4Invalid > 0 {
		p.line("excluded perf-v4: %d duplicates; %d conflicting identities; %d invalid", s.V4Duplicates, s.V4Conflicts, s.V4Invalid)
	}
	p.table("TOOL\tCOMMAND\tCOUNT\tSUM WALL\tCOHORT SHARE %\tP50\tP90\tMAX\tOUTCOMES\tOWN CPU [N/MISSING]\tHTTP [N/MISSING]\tTIMING COHORT",
		func(row func(string, ...any)) {
			for _, r := range s.Rows {
				var ends []string
				for _, k := range outcomes {
					if n := r.Outcomes[k]; n > 0 {
						ends = append(ends, fmt.Sprintf("%s:%d", k, n))
					}
				}
				row("%s\t%s\t%d\t%s\t%.1f\t%s\t%s\t%s\t%s\t%v [%d/%d]\t%v [%d/%d]\t%s/%s", r.Tool, r.Verb, r.Count, clock(r.SumWallMs),
					r.CohortSharePct, clock(r.P50Ms), clock(r.P90Ms), clock(r.MaxMs), strings.Join(ends, ","),
					orDash(r.CPUCount > 0, clock(r.SumCPUMs)), r.CPUCount, r.CPUUnavailable,
					orDash(r.HTTPMeasured > 0, r.HTTPAttempts), r.HTTPMeasured, r.HTTPUnavailable, r.Boundary, r.Schema)
			}
		})
}

func (p *page) slowest(slow []slowRun) {
	if len(slow) == 0 {
		return
	}
	p.line("\nslowest %d invocation(s):", len(slow))
	p.table("TS\tTOOL\tVERB\tWALL MS", func(row func(string, ...any)) {
		for _, s := range slow {
			row("%s\t%s\t%s\t%d", s.TS, s.Tool, s.Verb, s.WallMs)
		}
	})
}

func (p *page) intervals(s *intervalSummary, days int, sc scope) {
	counts := func(m map[string]int, known ...string) string {
		for i, k := range known {
			known[i] = fmt.Sprintf("%s %d", k, m[k])
		}
		return strings.Join(known, ", ")
	}
	p.line("perf-v2 — %d record(s) over the last %d UTC day(s)%s, summed invocation wall %d ms "+
		"(a sum of per-invocation walls, not elapsed time; not comparable with the legacy total)", s.Records, days, sc.suffix(), s.SumWallMs)
	p.line("boundary: %s · cpu: %s · phase overlap: %d record(s)", counts(s.Boundaries, perfrec.BoundaryProcess, perfrec.BoundaryCaller),
		counts(s.CPU, perfrec.CPUMeasured, perfrec.CPUUnsupported, perfrec.CPUFailed, perfrec.CPUMissing), s.PhaseOverlap)
	p.table("TOOL\tCOUNT\tP50 MS\tP90 MS\tMAX MS\tSUM WALL MS\tSHARE %\tREFUSAL RATIO\tCPU N\tCPU P50 MS\tCPU P90 MS\tCPU MAX MS",
		func(row func(string, ...any)) {
			for _, t := range s.Tools {
				has := t.CPUCount > 0
				row("%s\t%d\t%d\t%d\t%d\t%d\t%.1f\t%.3f\t%d\t%v\t%v\t%v", t.Tool, t.Count, t.P50Ms, t.P90Ms, t.MaxMs, t.SumWallMs,
					t.SharePct, t.RefusalRatio, t.CPUCount, orDash(has, t.CPUP50Ms), orDash(has, t.CPUP90Ms), orDash(has, t.CPUMaxMs))
			}
		})
	p.line("\ncounters (TOTAL over measured records only; unavailable = not observed, never zero; " +
		"subprocessMs is inclusive child wall, never added to wall):")
	p.table("COUNTER\tMEASURED\tUNAVAILABLE\tTOTAL", func(row func(string, ...any)) {
		for _, c := range s.Counters {
			row("%s\t%d\t%d\t%v", c.Counter, c.Measured, c.Unavailable, orDash(c.Measured > 0, c.Total))
		}
	})
	if len(s.Phases) > 0 {
		p.line("\nphases (per-record ms inside the invocation wall; never summed with it):")
		p.table("TOOL\tPHASE\tRECORDS\tN\tP50 MS\tP90 MS\tMAX MS", func(row func(string, ...any)) {
			for _, x := range s.Phases {
				row("%s\t%s\t%d\t%d\t%d\t%d\t%d", x.Tool, x.Phase, x.Records, x.N, x.P50Ms, x.P90Ms, x.MaxMs)
			}
		})
	}
	p.slowest(s.Slowest)
}

func (p *page) forge(f *forgeSummary) {
	busiest := "-"
	if f.PeakHour != "" {
		busiest = fmt.Sprintf("%s %d call(s), %.2f%%", f.PeakHour, f.PeakHourCalls, f.PeakHourBudgetPct)
	}
	p.line("forge calls — %d call(s) over %d run(s) (legacy forgeCalls %d, perf-v2 http %d, unavailable %d); "+
		"busiest UTC hour %s of the %d/hour App budget floor", f.Calls, f.Runs, f.FromV1, f.FromV2, f.Unavailable, busiest, f.BudgetPerHour)
	p.line("(HTTP attempts, not GraphQL points; unavailable = not observed, never zero; the hour pools every "+
		"tool and App installation against one installation's %d/hour REST floor, so a percentage gauges pressure "+
		"and is no installation's measured draw)", f.BudgetPerHour)
	for _, g := range []struct {
		head string
		rows []forgeRow
	}{{"TOOL", f.Tools}, {"RELEASE", f.Releases}} {
		p.line("")
		p.table(g.head+"\tRUNS\tUNAVAILABLE\tCALLS\tP50/RUN\tP90/RUN\tMAX/RUN\tSHARE %\tPEAK HOUR CALLS\tPEAK HOUR %\tP90 RUN %",
			func(row func(string, ...any)) {
				for _, r := range g.rows {
					label, figures := r.Key, "-"+strings.Repeat("\t-", 7)
					if r.ReleaseTagConflict {
						label += " (tag conflict)"
					} else if r.ReleaseTag != "" {
						label = r.ReleaseTag + " (" + r.Key + ")"
					}
					if r.Measured > 0 {
						figures = fmt.Sprintf("%d\t%d\t%d\t%d\t%.1f\t%d\t%.2f\t%.2f", r.Calls, r.P50PerRun, r.P90PerRun, r.MaxPerRun, r.SharePct,
							r.PeakHourCalls, r.PeakHourBudgetPct, r.P90RunBudgetPct)
					}
					row("%s\t%d\t%d\t%s", label, r.Runs, r.Unavailable, figures)
				}
			})
	}
}

func (p *page) boundaries(s *perfrec.V3Summary) {
	p.line("logical service queries %d; service transport attempts %d; handlers %d (separate boundaries)",
		s.LogicalQueries, s.ServiceTransports, s.Handlers)
}

func (p *page) request(x perfrec.V3RequestStats, took, method string) {
	points := "unavailable"
	if x.Points.Value != nil {
		points = fmt.Sprint(*x.Points.Value)
	}
	p.line("%s %s %s %s/%s: %d own attempts; measured request work %s; points %s %s (%s, %d samples)%s", x.Kind, x.Class, x.Origin,
		x.Protocol, x.Resource, x.Attempts, took, points, x.Points.Unit, x.Points.Coverage, x.PointSamples, method)
}

func (p *page) v4(s *perfrec.V4Summary) {
	p.boundaries(&s.V3Summary)
	for _, g := range s.Groups {
		p.line("%s: %d records; summed own-process wall %s; measured own CPU %s (%d records)",
			g.Key, g.Records, clock(g.SumOwnProcessWallMs), clock(g.SumOwnCPUMs), g.CPURecords)
	}
	p.line("unavailable facets: process %d; attribution %d; requests %d; query %d; query not applicable %d; unsupported extensions %d",
		s.ProcessUnavailable, s.AttributionUnavailable, s.RequestsUnavailable, s.QueryUnavailable, s.QueryNotApplicable, s.UnsupportedExtensions)
	for _, x := range s.Requests {
		method := ""
		if x.Points.Coverage == perfrec.CoverageEstimated {
			method = " method " + x.Points.Method + "/" + x.Points.Version
		}
		p.request(x, clock(x.DurationSumMs), method)
	}
	p.line("Intervals overlap; process wall is invocation work, not elapsed human wait or wasted CPU. " +
		"Unavailable observations remain coverage gaps.")
}

func (p *page) requests(rows []requestRow) {
	estimate := func(ms *int64) any {
		if ms == nil {
			return "-"
		}
		return *ms
	}
	p.table("KIND\tCLASS\tORIGIN\tPROTOCOL/RESOURCE\tOUTCOME\tATTEMPTS\tP50 MS~\tP90 MS~\tMAX MS\tSUM MS\tPOINTS", func(row func(string, ...any)) {
		for _, q := range rows {
			points := "unavailable"
			if q.Points != nil {
				points = fmt.Sprintf("%d %s", *q.Points, q.PointsUnit)
			}
			row("%s\t%s\t%s\t%s/%s\t%s\t%d\t%v\t%v\t%d\t%d\t%s", q.Kind, q.Class, q.Origin, q.Protocol, q.Resource, q.Outcome, q.Attempts,
				estimate(q.P50Ms), estimate(q.P90Ms), q.MaxMs, q.DurationSumMs, points)
		}
	})
}

func (p *page) byDay(r byDayJSON, sc scope) {
	s, undated := r.ByDay, ""
	if s.Undated > 0 {
		undated = fmt.Sprintf(", %d undated (timestamp did not parse: counted, never assigned a day)", s.Undated)
	}
	p.line("deskperf report --by-day — %d invocation record(s) over the last %d UTC day(s)%s%s", s.Records, r.Days, sc.suffix(), undated)
	p.skipped(r.Skipped)
	kept := func(schema string, n, duplicates, conflicts, invalid int) {
		p.line("%s — %d record(s) kept; %d duplicate(s); %d conflicting identities excluded; %d invalid "+
			"(selected over the whole window before any day bucket)", schema, n, duplicates, conflicts, invalid)
	}
	if s.V3Records+s.V3Duplicates+s.V3Conflicts+s.V3Invalid > 0 {
		kept("perf-v3", s.V3Records, s.V3Duplicates, s.V3Conflicts, s.V3Invalid)
	}
	if v := r.V4; v != nil {
		kept("perf-v4", v.Records, v.Duplicates, v.Conflicts, v.Invalid)
	}
	p.line("walls stay per schema group (each schema measures over its own boundary — legacy, perf-v2 and " +
		"perf-v3 walls are never mixed); the forge count pools legacy forgeCalls and the perf-v2/perf-v3 http counter as one budget")
	p.table("DAY\tTOOL\tSCHEMA\tRECORDS\tP50 MS\tP90 MS\tMAX MS\tSUM MS", func(row func(string, ...any)) {
		for _, d := range s.Rows {
			for i, w := range []*dayWall{d.V1, d.V2, d.V3} {
				if w != nil {
					row("%s\t%s\tperf-v%d\t%d\t%d\t%d\t%d\t%d", d.Day, d.Tool, i+1, w.Records, w.P50Ms, w.P90Ms, w.MaxMs, w.SumMs)
				}
			}
		}
	})
	p.line("\nforge calls by UTC day (pooled over every schema; unavailable = not observed, never zero):")
	if s.V3Records > 0 {
		p.line("(the pooled report's forge section leaves out perf-v3 http counters, so these totals can be higher than it)")
	}
	p.table("DAY\tTOOL\tCALLS\tMEASURED RUNS\tUNAVAILABLE RUNS", func(row func(string, ...any)) {
		for _, d := range s.Rows {
			row("%s\t%s\t%v\t%d\t%d", d.Day, d.Tool, orDash(d.ForgeMeasured > 0, d.ForgeCalls), d.ForgeMeasured, d.ForgeUnavailable)
		}
	})
	for _, d := range s.Rows {
		if len(d.Requests) > 0 {
			p.line("\n%s %s — perf-v3 requests:", d.Day, d.Tool)
			p.requests(d.Requests)
		}
	}
	if slices.ContainsFunc(s.Rows, func(d dayRow) bool { return len(d.Requests) > 0 }) {
		p.line("request-latency p50/p90 are estimated from the durationBins histogram — an estimate names no " +
			"observed duration; points are summed where measured only")
	}
	for _, d := range r.V4ByDay {
		p.line("\n%s %s — perf-v4 — %d records in this bucket (exclusions are counted once for the whole window, above)",
			d.Day, d.Tool, d.Summary.Records)
		p.v4(&d.Summary)
	}
}

func clock(ms int64) string {
	s := ms / 1000
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh%02dm%02ds", s/3600, s%3600/60, s%60)
	case s >= 60:
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	case s >= 1:
		return fmt.Sprintf("%d.%03ds", s, ms%1000)
	}
	return fmt.Sprintf("%dms", ms)
}
