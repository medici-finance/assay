package main

import (
	"html"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/medici-finance/assay/statusgen/streamview"
)

// Two payloads, because validation refuses C0 characters in some fields and not
// C1, bidirectional or separator characters. Both keep the value they decorate,
// so a reference stays distinct and still matches wherever else it occurs.
var mrpPayloads = map[string]func(string) string{
	"controls":  func(s string) string { return "\x1b[2J\r\nFORGED acceptance: Accepted.\x07\u009b1m\u202e" + s },
	"invisible": func(s string) string { return s + "\u2028\u009b1m\u202e" },
}

// mrpClosed are the fields validation limits to a fixed vocabulary or a checked
// shape. A hostile value there must be refused; anywhere else it must be shown
// safely. "invisible" values pass the shape check of a path or a URL.
var mrpClosed = map[string][]string{
	"controls": {
		"Contract", "Repo", "Coverage", "Provenance.Availability", "Provenance.Sources.Repo", "Provenance.Sources.Path", "Provenance.Sources.Revision",
		"Milestone.Work.State", "Milestone.Acceptance.State", "Milestone.Availability", "Milestone.Holds.Kind",
		"Milestone.Evidence.Kind", "Milestone.Evidence.Repo", "Milestone.Evidence.Path", "Milestone.Evidence.URL",
		"Points.Kind", "ScopeChanges.Coverage", "Receipts.Coverage",
		"Unfinished.Status", "Unfinished.Evidence.Kind", "Unfinished.Evidence.Repo", "Unfinished.Evidence.Path", "Unfinished.Evidence.URL",
		"Completed.Status", "Completed.Evidence.Kind", "Completed.Evidence.Repo", "Completed.Evidence.Path", "Completed.Evidence.URL",
		"Requirements.State", "Edges.Kind",
	},
}

func init() {
	for _, p := range mrpClosed["controls"] {
		if !strings.HasSuffix(p, ".Path") && !strings.HasSuffix(p, ".URL") {
			mrpClosed["invisible"] = append(mrpClosed["invisible"], p)
		}
	}
}

// mrpDense gives every string field of the document a value. The two fixtures
// differ in what is known, so together they reach every branch that prints one.
func mrpDense(t *testing.T, name string) *streamview.MilestoneReport {
	t.Helper()
	_, r := mrpFixture(t, name)
	link := &streamview.EvidenceRef{Kind: streamview.EvidenceURL, URL: "https://github.com/" + msAllowed + "/pull/7"}
	file := &streamview.EvidenceRef{Kind: streamview.EvidencePath, Repo: msAllowed, Path: "docs/plan.md"}
	r.Provenance.Reason, r.Provenance.Diagnostics = "a provenance reason", []string{"a diagnostic"}
	m := r.Milestone
	m.Owner, m.Aliases, m.Evidence = "an owner", []string{"an alias"}, []streamview.EvidenceRef{*link, *file}
	m.Acceptance = streamview.MilestoneAcceptance{State: streamview.AcceptanceCouldNotCheck, Reason: "an acceptance reason"}
	r.Points[0].Counts, r.Points[0].Unknown = nil, []string{"a gap"}
	last := &r.Points[len(r.Points)-1]
	last.Blocked, last.Sources = []string{"a blocked brief"}, []string{"a source"}
	if last.Counts != nil { // makes the history and the records disagree
		last.Counts.TotalWork, last.Counts.Remaining, last.Counts.NotStarted = last.Counts.TotalWork+1, last.Counts.Remaining+1, last.Counts.NotStarted+1
	}
	r.ScopeChanges = []streamview.ReportScopeChange{{At: last.At, Revision: msRev, Coverage: "observed", Added: []string{"an added brief"}, Removed: []string{"a removed brief"}}}
	r.Receipts = []streamview.ReportReceipt{{Receipt: "a receipt", State: "a receipt state", Coverage: "observed",
		Accepted: []string{"an accepted brief"}, AddedAfter: []string{"a later brief"}, Removed: []string{"a dropped brief"}}}
	for _, nodes := range [][]streamview.ReportNode{r.Unfinished, r.Completed} {
		for i := range nodes {
			nodes[i].Title, nodes[i].Effort, nodes[i].Gate, nodes[i].Reason, nodes[i].Evidence = "a title", "an effort", "a gate", "a node reason", link
		}
	}
	// One finished brief is enough for the graph; the second carries the path form.
	r.Unfinished[0].Evidence = file
	r.Completed = append(r.Completed, streamview.ReportNode{Ref: "another finished brief", Status: "done", Evidence: file})
	r.CriticalPath.Provisional, r.CriticalPath.Reasons = true, []string{"a path reason"}
	return r
}

// mrpStrings calls f with the field path and every string below v. With a zero
// type it still visits each field once, which is how the test finds new ones.
func mrpStrings(v reflect.Value, path string, zero bool, f func(string, reflect.Value)) {
	switch v.Kind() {
	case reflect.String:
		f(path, v)
	case reflect.Pointer:
		if zero {
			mrpStrings(reflect.New(v.Type().Elem()).Elem(), path, zero, f)
		} else if !v.IsNil() {
			mrpStrings(v.Elem(), path, zero, f)
		}
	case reflect.Slice:
		if zero {
			mrpStrings(reflect.New(v.Type().Elem()).Elem(), path, zero, f)
		}
		for i := range v.Len() {
			mrpStrings(v.Index(i), path, zero, f)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range v.NumField() {
			mrpStrings(v.Field(i), strings.TrimPrefix(path+"."+v.Type().Field(i).Name, "."), zero, f)
		}
	case reflect.Map, reflect.Interface:
		panic("mrpStrings cannot see the strings in " + path)
	}
}

// mrpUnsafe returns the first character a terminal could act on, or a line the
// payload forged.
func mrpUnsafe(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "FORGED") {
			return "forged line " + l
		}
		if i := strings.IndexFunc(l, func(c rune) bool { return !unicode.IsPrint(c) }); i >= 0 {
			return "raw character in " + l
		}
	}
	return ""
}

// regression: the milestone report — no document field may put control characters or forged lines on the terminal
func TestMilestoneReportHostileFields(t *testing.T) {
	var fields []string
	mrpStrings(reflect.ValueOf(&streamview.MilestoneReport{}), "", true, func(p string, _ reflect.Value) { fields = append(fields, p) })
	if len(fields) < 50 {
		t.Fatalf("the document walk found only %d string fields", len(fields))
	}
	for name, hostile := range mrpPayloads {
		for _, field := range fields {
			t.Run(name+"/"+field, func(t *testing.T) {
				filled, shown := false, false
				for _, fixture := range []string{"known", "live"} {
					r := mrpDense(t, fixture)
					values := map[string]bool{}
					mrpStrings(reflect.ValueOf(r), "", false, func(p string, v reflect.Value) {
						if p == field && v.String() != "" {
							values[v.String()] = true
						}
					})
					if len(values) == 0 {
						continue
					}
					filled = true
					// Every other use of a reference changes with it, so the document stays
					// valid. A closed field that holds the same word keeps it.
					mrpStrings(reflect.ValueOf(r), "", false, func(p string, v reflect.Value) {
						if values[v.String()] && (p == field || !slices.Contains(mrpClosed[name], p)) {
							v.SetString(hostile(v.String()))
						}
					})
					file := mrpWrite(t, r)
					for _, mode := range []string{"--table", "--html"} {
						code, out, errOut := msRun(t, "milestones", mode, file)
						shown = shown || code == 0
						if code != 0 && (code != 5 || out != "") {
							t.Errorf("%s %s: exit %d with %d bytes of output", fixture, mode, code, len(out))
						}
						for stream, text := range map[string]string{"stdout": out, "stderr": errOut} {
							if mode == "--html" && stream == "stdout" {
								text = strings.ReplaceAll(text, "\nFORGED", "") // a line break is only a space in HTML
							}
							if bad := mrpUnsafe(text); bad != "" {
								t.Errorf("%s %s %s: %q", fixture, mode, stream, bad)
							}
						}
					}
				}
				if !filled {
					t.Error("mrpDense gives this field no value, so nothing here tests it")
				}
				if closed := slices.Contains(mrpClosed[name], field); filled && shown == closed {
					t.Errorf("rendered = %v, but mrpClosed lists it as refused = %v", shown, closed)
				}
			})
		}
	}
}

// regression: the milestone report — an unread acceptance must not be made to read as accepted
func TestMilestoneReportForgedAcceptance(t *testing.T) {
	r := mrpDense(t, "known")
	r.Milestone.Acceptance.Reason = "not read.\n  work: 0 remaining | acceptance: Accepted. | coverage: known"
	r.Points[len(r.Points)-1].Label = "2026-07-24\x1b[1A\n  acceptance: Accepted."
	out := mrpOK(t, "milestones", "--table", mrpWrite(t, r))
	mrpHas(t, out, `acceptance: Could not check: "not read.\n  work: 0 remaining`, `The latest history reading ("2026-07-24\x1b[1A\n  acceptance: Accepted.") has 4 remaining`)
	if n := strings.Count(out, "\n  work: ") + strings.Count(out, "\n  acceptance: "); n != 1 {
		t.Errorf("%d state lines, want the one the renderer wrote:\n%s", n, out)
	}
}

// regression: the milestone report — a refusal must not name a repository outside the allow-list
func TestMilestoneReportRefusalNames(t *testing.T) {
	hidden := streamview.EvidenceRef{Kind: streamview.EvidencePath, Repo: msHidden, Path: "../secret/plan.md"}
	for name, mutate := range map[string]func(*streamview.MilestoneReport){
		"hidden-report-bad-edge": func(r *streamview.MilestoneReport) { r.Repo, r.Edges[0].From = msHidden, msHidden+":b-01" },
		"hidden-source": func(r *streamview.MilestoneReport) {
			r.Provenance.Sources[0] = streamview.SourceRef{Repo: msHidden, Path: "../secret"}
		},
		"hidden-item-evidence": func(r *streamview.MilestoneReport) { r.Completed[0].Evidence = &hidden },
		"hidden-evidence":      func(r *streamview.MilestoneReport) { r.Milestone.Evidence = []streamview.EvidenceRef{hidden} },
	} {
		_, r := mrpFixture(t, "known")
		mutate(r)
		code, out, errOut := msRun(t, "milestones", mrpWrite(t, r))
		if code != 5 || out != "" || !strings.Contains(errOut, "outside the board's allow-list") {
			t.Errorf("%s: exit %d, %d bytes, %s", name, code, len(out), errOut)
		}
		if strings.Contains(errOut, "hidden-org") || strings.Contains(errOut, "secret") {
			t.Errorf("%s: the refusal names what it withholds: %s", name, errOut)
		}
	}
}

// regression: the milestone report — a very large graph must not stall the page
func TestMilestoneReportGraphLimit(t *testing.T) {
	_, r := mrpFixture(t, "known")
	prev := r.Selected
	for i := range graphNodeLimit {
		n := streamview.ReportNode{Ref: "extra-" + strings.Repeat("x", i), Status: "todo"}
		r.Unfinished = append(r.Unfinished, n)
		r.Edges = append(r.Edges, streamview.ReportEdge{From: n.Ref, To: prev, Kind: streamview.EdgeDepends})
		prev = n.Ref
	}
	if g := prerequisiteGraph(r); len(g.Boxes) != 0 || len(g.Lines) != 0 || g.Omitted <= graphNodeLimit {
		t.Errorf("%d boxes, %d lines, omitted %d", len(g.Boxes), len(g.Lines), g.Omitted)
	}
	page := html.UnescapeString(mrpOK(t, "milestones", "--html", mrpWrite(t, r)))
	mrpHas(t, page, "The drawing is left out", "Every dependency shown, as a list", "<code>"+prev+"</code>")
}
