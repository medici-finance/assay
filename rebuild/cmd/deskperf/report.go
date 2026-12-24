package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

type pooledJSON struct {
	Days           int                `json:"days"`
	Commands       commandSummary     `json:"commands"`
	Tool           string             `json:"tool,omitempty"`
	Role           string             `json:"role,omitempty"`
	Skipped        int                `json:"skipped"`
	Summary        legacySummary      `json:"summary"`
	V3             *perfrec.V3Summary `json:"perfV3,omitempty"`
	V4             *perfrec.V4Summary `json:"perfV4,omitempty"`
	V2             *intervalSummary   `json:"perfV2,omitempty"`
	Forge          *forgeSummary      `json:"forge,omitempty"`
	RequestsByTool []toolRequests     `json:"requestsByTool,omitempty"`
}

type byDayJSON struct {
	Days    int                `json:"days"`
	Tool    string             `json:"tool,omitempty"`
	Role    string             `json:"role,omitempty"`
	Skipped int                `json:"skipped"`
	ByDay   daySummary         `json:"byDay"`
	V4      *perfrec.V4Summary `json:"perfV4,omitempty"`
	V4ByDay []v4Day            `json:"perfV4ByDay,omitempty"`
}

func report(args []string) error {
	fs := flag.NewFlagSet("deskperf report", flag.ContinueOnError)
	days := fs.Int("days", perfrec.RetentionDays, "UTC days to read (1-7)")
	var sc scope
	fs.StringVar(&sc.tool, "tool", "", "only this tool (canonical key, e.g. deskpr)")
	fs.StringVar(&sc.role, "role", "", "only this desk role ($DESK_LOOP canonical name)")
	top := fs.Int("top", 10, "how many of the slowest invocations to list")
	daily := fs.Bool("by-day", false, "report a per-tool timeseries bucketed by UTC day instead of the pooled window")
	profile := fs.String("perf-profile", os.Getenv("ASSAY_PERF_PROFILE"), "workflow permits local attribution grouping and filtering")
	group := fs.String("group-by", "tool", "v3 group: tool, work, session, agent, deskRole, role (--by-day groups by tool only)")
	var filter perfrec.V3Filter
	fs.StringVar(&filter.SessionID, "session-id", "", "v3 workflow session filter")
	fs.StringVar(&filter.AgentID, "agent-id", "", "v3 workflow agent filter")
	fs.StringVar(&filter.DeskRole, "desk-role", "", "v3 workflow originating desk filter")
	fs.StringVar(&filter.Role, "assigned-role", "", "v3 workflow execution role filter")
	work := fs.String("work", "", "v3 workflow typed JSON-object locator filter")
	asJSON := fs.Bool("json", false, "emit the aggregates as one JSON object")
	if err := parse(fs, args); err != nil {
		return err
	}
	if err := checkWindow(*days); err != nil {
		return err
	}
	if *top < 0 {
		return kit.Refusedf("--top %d: must be 0 or more", *top)
	}
	if *daily && *group != "tool" {
		return kit.Refusedf("--group-by %s: --by-day rows are tool × UTC day, so --by-day takes no other grouping", *group)
	}
	if *work != "" {
		filter.Work = new(perfrec.WorkRef)
		dec := json.NewDecoder(strings.NewReader(*work))
		dec.DisallowUnknownFields()
		if dec.Decode(filter.Work) != nil || dec.Decode(new(any)) != io.EOF {
			return kit.Refused("invalid work filter")
		}
	}
	permission := perfrec.Profile(*profile)
	switch permission {
	case "", "off", perfrec.ProfileTool, perfrec.ProfileWorkflow:
	default:
		return kit.Refused("invalid performance profile")
	}
	if _, err := perfrec.ReduceV3(nil, permission, *group, filter); err != nil {
		return asRefusal(err)
	}
	h, err := needHistory(*days)
	if err != nil {
		return err
	}

	runs, mixed := perfrec.ExcludeMixedSchemaIdentities(keep(h.records, func(r record) bool { return !isStep(r) }))
	if len(runs) == 0 && mixed > 0 {
		return noMatch(fmt.Sprintf("mixed-schema identity selection excluded %d conflicting identities", mixed))
	} else if len(runs) == 0 {
		return noMatch("a verb-level report (only boot-step records are in the window — try `deskperf boot`)")
	}
	kept3, sel3, err := perfrec.SelectV3(runs, permission, filter)
	if err != nil {
		return asRefusal(err)
	}
	kept4, sel4, err := perfrec.SelectV4(runs, permission, filter)
	if err != nil {
		return asRefusal(err)
	}
	sel4.Conflicts += mixed
	recs := keep(append(kept3, kept4...), sc.has)
	plain := keep(runs, func(r record) bool { return r.V3 == nil && sc.has(r) })
	unattributed := 0
	if filter.Used() {
		unattributed = len(plain)
	} else {
		recs = append(recs, plain...)
	}
	narrowed := *group != "tool" || filter.Used()
	if len(recs) == 0 && sc != (scope{}) && (!narrowed || len(keep(runs, sc.has)) == 0) {
		if conflicts, invalid := sel3.Conflicts+sel4.Conflicts, sel3.Invalid+sel4.Invalid; conflicts+invalid > 0 {
			return noMatch(fmt.Sprintf("%s (whole-window identity selection excluded %d conflicting identities and %d invalid records)",
				sc, conflicts, invalid))
		}
		return noMatch(sc.String())
	}
	v3, err := perfrec.ReduceV3(recs, permission, *group, filter)
	if err != nil {
		return asRefusal(err)
	}
	v3.Duplicates, v3.Conflicts, v3.Invalid = sel3.Duplicates, sel3.Conflicts, sel3.Invalid
	v4, err := perfrec.ReduceV4(recs, permission, *group, filter)
	if err != nil {
		return asRefusal(err)
	}
	v4.Duplicates, v4.Conflicts, v4.Invalid = sel4.Duplicates, sel4.Conflicts, sel4.Invalid
	if narrowed && v3.Records+v4.Records == 0 {
		if len(keep(runs, isV4)) > 0 {
			return kit.Refused("no v3/v4 record matches the workflow filter")
		}
		return kit.Refused("no v3 record matches the workflow filter")
	}
	show3, show4 := &v3, &v4
	if v3.Records+v3.Conflicts+v3.Invalid == 0 {
		show3 = nil
	}
	if v4.Records+v4.Conflicts+v4.Invalid == 0 {
		show4 = nil
	}

	p := &page{}
	if *daily {
		s, byDay, err := summariseDays(recs, permission, filter)
		if err != nil {
			return asRefusal(err)
		}
		s.V3Duplicates, s.V3Conflicts, s.V3Invalid = sel3.Duplicates, sel3.Conflicts, sel3.Invalid
		out := byDayJSON{*days, sc.tool, sc.role, h.skipped, s, show4, byDay}
		if *asJSON {
			return printJSON(out)
		}
		p.byDay(out, sc)
		return p.err
	}
	commands := commandSummary{Unattributed: unattributed, V3Duplicates: sel3.Duplicates, V3Conflicts: sel3.Conflicts,
		V3Invalid: sel3.Invalid, V4Duplicates: sel4.Duplicates, V4Conflicts: sel4.Conflicts, V4Invalid: sel4.Invalid}
	commands.addRows(recs)
	byTool, err := requestsByTool(recs, permission, filter)
	if err != nil {
		return asRefusal(err)
	}
	out := pooledJSON{*days, commands, sc.tool, sc.role, h.skipped, summariseLegacy(recs, *top), show3, show4,
		summariseIntervals(recs, *top), summariseForge(recs), byTool}
	if *asJSON {
		return printJSON(out)
	}
	p.pooled(out, sc)
	return p.err
}

func boot(args []string) error {
	fs := flag.NewFlagSet("deskperf boot", flag.ContinueOnError)
	days := fs.Int("days", perfrec.RetentionDays, "UTC days to read (1-7)")
	role := fs.String("role", "", "only this desk role ($DESK_LOOP canonical name)")
	asJSON := fs.Bool("json", false, "emit the aggregates as one JSON object")
	if err := parse(fs, args); err != nil {
		return err
	}
	if err := checkWindow(*days); err != nil {
		return err
	}
	h, err := needHistory(*days)
	if err != nil {
		return err
	}
	steps := keep(h.records, isStep)
	if len(steps) == 0 {
		return noMatch("a boot-step report (no deskboot step record in the window)")
	}
	sc := scope{role: *role}
	if steps = keep(steps, sc.has); len(steps) == 0 {
		return noMatch(sc.String())
	}
	s := summariseSteps(steps)
	if *asJSON {
		return printJSON(struct {
			Days    int         `json:"days"`
			Role    string      `json:"role,omitempty"`
			Skipped int         `json:"skipped"`
			Summary bootSummary `json:"summary"`
		}{*days, *role, h.skipped, s})
	}
	p := &page{}
	p.line("deskperf boot — %d step record(s) over the last %d UTC day(s)%s", s.Records, *days, sc.suffix())
	p.skipped(h.skipped)
	for _, r := range s.Roles {
		p.line("\nrole %s — summed boot cost %d ms", r.Role, r.TotalMs)
		p.table("STEP\tCOUNT\tP50 MS\tP90 MS\tMAX MS", func(row func(string, ...any)) {
			for _, s := range r.Steps {
				row("%s\t%d\t%d\t%d\t%d", s.Step, s.Count, s.P50Ms, s.P90Ms, s.MaxMs)
			}
		})
	}
	return p.err
}
