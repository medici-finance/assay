package milestone

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/streamview"
)

// A report that lost what it rests on is refused, although the rest of it is whole.
func TestAReportThatLostAPart(t *testing.T) {
	known, live := read(t, filepath.Join(fixture, "known.json")), read(t, filepath.Join(fixture, "live.json"))
	for _, raw := range []string{known, live} {
		if _, err := streamview.DecodeMilestoneReport([]byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	for name, drop := range map[string]func(map[string]any){
		// Its edges and its place on the path go too, so nothing but the lost prerequisite is wrong.
		"a prerequisite": func(m map[string]any) {
			gone := m["milestone"].(map[string]any)["prerequisites"].([]any)[0]
			without := func(field string, keys ...string) {
				left := []any{}
				for _, x := range m[field].([]any) {
					hit := false
					for _, k := range keys {
						hit = hit || x.(map[string]any)[k] == gone
					}
					if !hit {
						left = append(left, x)
					}
				}
				m[field] = left
			}
			without("requirements", "ref")
			without("edges", "from", "to")
			m["criticalPath"].(map[string]any)["nodes"] = []any{}
		},
		"how much of the source was read": func(m map[string]any) { delete(m, "coverage") },
		"what is not known":               func(m map[string]any) { delete(m, "unknowns") },
		"its sources":                     func(m map[string]any) { delete(m["provenance"].(map[string]any), "sources") },
		"why a day has no counts":         func(m map[string]any) { delete(m["points"].([]any)[0].(map[string]any), "unknown") },
		"open work":                       func(m map[string]any) { m["unfinished"] = m["unfinished"].([]any)[1:] },
	} {
		raw := known
		if name == "what is not known" {
			raw = live // the other one knows everything
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		drop(m)
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := streamview.DecodeMilestoneReport(b); err == nil {
			t.Errorf("a report without %s was accepted", name)
		}
	}
}

// A milestone that is only proposed has no record. Its report says so and counts nothing, and so does
// the example that the board's tests read.
func TestAMilestoneWithoutARecord(t *testing.T) {
	root := repo(t, func(name, text string) string {
		if name != "build" {
			return text
		}
		_, rest, ok := strings.Cut(text, "reader-requirements:\n")
		_, rest, end := strings.Cut(rest, "\n---\n")
		if !ok || !end {
			t.Fatal("the stream does not say that it has milestones")
		}
		head, _, _ := strings.Cut(text, "reader-requirements:\n")
		return head + "---\n" + rest
	})
	r, err := report(t, root, Request{})
	if err != nil {
		t.Fatal(err)
	}
	example, err := streamview.DecodeMilestoneReport([]byte(read(t, filepath.Join(fixture, "cellctl-example.json"))))
	if err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]*streamview.MilestoneReport{"read": r, "the example": example} {
		if r.Milestone != nil || r.Coverage != streamview.CoverageUnknown || r.Provenance.Availability != streamview.CouldNotCheck || len(r.Unknowns) == 0 || !r.CriticalPath.Provisional {
			t.Errorf("%s: it does not stay unknown: %+v", name, r)
		}
		for _, p := range r.Points {
			if p.Counts != nil || len(p.Unknown) == 0 {
				t.Errorf("%s: %s has counts, or no reason why not", name, p.Label)
			}
		}
	}
}
