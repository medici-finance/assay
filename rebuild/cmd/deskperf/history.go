package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

type record = perfrec.Record

type history struct {
	records  []record
	skipped  int // lines no reader understands
	dayFiles int
	days     int
}

func readHistory(days int) (history, error) {
	h := history{days: days}
	fail := func(err error) (history, error) {
		return h, kit.Unverifiable("cannot read the perf history directory", err)
	}
	state, err := kit.StateDir()
	if err != nil {
		return fail(err)
	}
	dir := filepath.Join(state, "perf")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fail(err)
	}
	now := time.Now()
	for _, e := range entries {
		day, ok := perfrec.DayOf(e.Name())
		if !ok || !e.Type().IsRegular() || day.Before(perfrec.OldestDay(now, days)) || day.After(perfrec.OldestDay(now, 1)) {
			continue
		}
		h.dayFiles++
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			h.skipped++
		}
		for line := range bytes.SplitSeq(data, []byte("\n")) {
			if long := len(line) >= perfrec.MaxV4LineBytes; !long && len(bytes.TrimSpace(line)) == 0 {
				continue
			} else if r, err := perfrec.Decode(line); long || err != nil {
				h.skipped++
			} else {
				h.records = append(h.records, r)
			}
		}
	}
	return h, nil
}

// needHistory is readHistory where an empty history is an error.
func needHistory(days int) (history, error) {
	h, err := readHistory(days)
	if err == nil && len(h.records) == 0 {
		err = kit.Unverifiable(h.whyEmpty(), nil)
	}
	return h, err
}

func (h history) whyEmpty() string {
	if !kit.PerfEnabled() {
		return fmt.Sprintf("no perf history: local perf logging is off (ASSAY_TELEMETRY is not 1) — "+
			"%d day file(s) and no record in the last %d day(s). Export ASSAY_TELEMETRY=1 "+
			"in the desk's environment to start recording.", h.dayFiles, h.days)
	}
	return fmt.Sprintf("no perf history: local perf logging is on (ASSAY_TELEMETRY=1) but no wrapped verb "+
		"has recorded in the last %d day(s) (%d day file(s), %d unparseable line(s) skipped)", h.days, h.dayFiles, h.skipped)
}

const stepPrefix = "step:"

func isStep(r record) bool {
	return r.Schema == perfrec.Schema && strings.HasPrefix(r.Verb, stepPrefix)
}
func isLegacy(r record) bool   { return r.Schema == perfrec.Schema }
func isInterval(r record) bool { return r.Schema == perfrec.SchemaV2 || r.Schema == perfrec.SchemaV5 }
func isV3(r record) bool       { return r.Schema == perfrec.SchemaV3 }
func isV4(r record) bool       { return r.Schema == perfrec.SchemaV4 }

func keep(rs []record, want func(record) bool) (out []record) {
	for _, r := range rs {
		if want(r) {
			out = append(out, r)
		}
	}
	return out
}

// scope is --tool and --role. A role is something only the older records are filed under.
type scope struct{ tool, role string }

func (s scope) has(r record) bool {
	return (s.tool == "" || r.Tool == s.tool) && (s.role == "" || r.V3 == nil && r.Role == s.role)
}

func (s scope) String() string {
	switch {
	case s.tool != "" && s.role != "":
		return "--tool " + s.tool + " --role " + s.role
	case s.tool != "":
		return "--tool " + s.tool
	case s.role != "":
		return "--role " + s.role
	}
	return "the request"
}

func (s scope) suffix() string {
	if s == (scope{}) {
		return ""
	}
	return " (" + s.String() + ")"
}
