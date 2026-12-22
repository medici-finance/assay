package main

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/streamview"
)

// mrpFixture is one document the statusgen reader test wrote and checks.
func mrpFixture(t *testing.T, name string) (string, *streamview.MilestoneReport) {
	t.Helper()
	p := filepath.Join("..", "..", "..", "..", "statusgen", "testdata", "milestone-support", "13", name+".json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	r, err := streamview.DecodeMilestoneReport(b)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return p, r
}

// mrpWrite writes r without validating it, so a test can supply a bad document.
func mrpWrite(t *testing.T, r *streamview.MilestoneReport) string {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func mrpHas(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q", w)
		}
	}
}

func mrpOK(t *testing.T, args ...string) string {
	t.Helper()
	code, out, errOut := msRun(t, args...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	return out
}

// regression: the milestone report — finished work is not acceptance, and a gap is not zero
func TestMilestoneReportContract(t *testing.T) {
	t.Run("done-work-is-not-acceptance", func(t *testing.T) {
		p, r := mrpFixture(t, "outstanding")
		if r.Milestone.Work.Remaining != 0 || len(r.Unfinished) != 0 {
			t.Fatal("fixture must have no remaining work")
		}
		for _, mode := range []string{"--html", "--table"} {
			out := html.UnescapeString(mrpOK(t, "milestones", mode, p))
			mrpHas(t, out, "0 remaining", "Acceptance outstanding. No briefs remain, but the outcome has not been accepted.",
				countsNotice, `The latest history reading ("2026-07-24 UTC") has 3 remaining; the current records have 0.`,
				"assay:assay:build:b-13")
			if strings.Contains(out, "Accepted.") {
				t.Errorf("%s: finished work reads as an accepted outcome", mode)
			}
		}
	})

	// Both numbers must count the same briefs before they can disagree.
	t.Run("current-records-do-not-disagree", func(t *testing.T) {
		p, r := mrpFixture(t, "known")
		if !slices.Contains(r.Milestone.Work.Pending, "assay:assay:stream-y:b-01") {
			t.Fatal("fixture must have open work in a prerequisite milestone")
		}
		// Withdrawn work is pending for readiness and is not remaining in history.
		withdrawn := *r
		withdrawn.Unfinished = slices.Clone(r.Unfinished)
		i := slices.IndexFunc(withdrawn.Unfinished, func(n streamview.ReportNode) bool { return n.Ref == "assay:assay:stream-y:b-01" })
		withdrawn.Unfinished[i].Status = "withdrawn"
		withdrawn.Points = slices.Clone(r.Points)
		c := *r.Points[9].Counts
		c.TotalWork, c.Remaining, c.NotStarted, c.Withdrawn = c.TotalWork-1, c.Remaining-1, c.NotStarted-1, 1
		withdrawn.Points[9].Counts = &c
		for name, file := range map[string]string{"known": p, "withdrawn": mrpWrite(t, &withdrawn)} {
			for _, mode := range []string{"--html", "--table"} {
				if strings.Contains(mrpOK(t, "milestones", mode, file), "The latest history reading") {
					t.Errorf("%s %s: current history is reported as behind the records", name, mode)
				}
			}
		}
		// A reading that lacks some lifecycles is marked; it proves no disagreement.
		partial := *r
		partial.Points = slices.Clone(r.Points)
		c.Withdrawn = 0
		partial.Points[9].Counts, partial.Points[9].Incomplete, partial.Points[9].UnknownLifecycle = &c, true, 1
		if d := reportDisagreements(&partial); d != nil {
			t.Errorf("an incomplete reading is compared: %v", d)
		}
	})

	// The report and the stream-view board must describe one milestone alike.
	t.Run("agrees-with-stream-view", func(t *testing.T) {
		for _, name := range []string{"live", "known", "outstanding"} {
			p, r := mrpFixture(t, name)
			section := msSection(msAllowed)
			section.Items, section.Membership = []streamview.MilestoneItem{*r.Milestone}, nil
			for _, w := range r.Milestone.Scope {
				section.Membership = append(section.Membership, streamview.MilestoneMembership{Brief: w, Milestones: []string{r.Selected}})
			}
			if r.Milestone.Work.State != streamview.WorkKnown {
				section.Coverage, section.Unknowns = streamview.CoverageUnknown, r.Unknowns
			}
			view := msWrite(t, t.TempDir(), "view.json", msView(msAllowed, "build", section))
			var board milestonesReport
			var report milestoneReportOut
			for path, into := range map[string]any{view: &board, p: &report} {
				if err := json.Unmarshal([]byte(mrpOK(t, "milestones", path)), into); err != nil {
					t.Fatal(err)
				}
			}
			if len(board.Milestones) != 1 {
				t.Fatalf("%s: %d board rows", name, len(board.Milestones))
			}
			if d := milestoneDiff(board.Milestones[0], *report.Report.Milestone); d != "" {
				t.Errorf("%s: the two consumers %s", name, d)
			}
		}
	})

	t.Run("history-keeps-scope-and-gaps", func(t *testing.T) {
		p, r := mrpFixture(t, "known")
		page := mrpOK(t, "milestones", "--html", p)
		var row string
		for _, l := range strings.Split(page, "<tr>") {
			if strings.HasPrefix(l, `<th scope="row">Total work`) {
				row = l
			}
		}
		var cells []string
		for _, m := range regexp.MustCompile(`<td>([^<]*)</td>`).FindAllStringSubmatch(row, -1) {
			cells = append(cells, m[1])
		}
		want := make([]string, len(r.Points))
		for i, pt := range r.Points {
			want[i] = "unknown"
			if pt.Counts != nil {
				want[i] = countCell(pt, reportLines[0])
			}
		}
		if strings.Join(cells, ",") != strings.Join(want, ",") || want[0] != "unknown" || want[1] == want[9] {
			t.Errorf("total-work readings = %v, want %v with the earlier scope and the gap kept", cells, want)
		}
		panels, _ := chartPanels(r.Points)
		// Points 0 and 7 are unread: one run of six, one of two, two marked gaps.
		if len(panels) != 6 || len(panels[0].Lines) != 2 || len(panels[0].Gaps) != 2 || len(panels[0].Dots) != 8 {
			t.Errorf("the chart bridges or drops a missing reading: %+v", panels[0])
		}
		mrpHas(t, page, "Scope changes", "Blocked (in remaining)", "Withdrawn", "Total work", "All work remaining",
			"Not started", "Being implemented", "Awaiting verification", "Awaiting final approval")
	})

	t.Run("graph-shows-open-work-only", func(t *testing.T) {
		p, r := mrpFixture(t, "known")
		g := prerequisiteGraph(r)
		seen := map[string]int{}
		for _, b := range g.Boxes {
			seen[b.Ref] = b.X
		}
		for _, n := range r.Completed {
			if _, ok := seen[n.Ref]; ok {
				t.Errorf("completed %s is in the open graph", n.Ref)
			}
		}
		if _, ok := seen["assay:assay:stream-z:m-02@1"]; ok || len(seen) != 6 || len(g.Lines) != len(r.Edges) {
			t.Errorf("graph boxes = %v with %d lines", seen, len(g.Lines))
		}
		if seen["assay:assay:build:b-14"] >= seen["assay:assay:build:b-12"] || seen["assay:assay:build:b-12"] >= seen[r.Selected] {
			t.Errorf("prerequisites are not left of what needs them: %v", seen)
		}
		mrpHas(t, mrpOK(t, "milestones", "--html", p), "docs/evidence/", "assay:assay:stream-z:m-02@1</code> requirement satisfied [parked; this report does not activate it]")
	})

	t.Run("incomplete-path-is-provisional", func(t *testing.T) {
		p, _ := mrpFixture(t, "live")
		for _, mode := range []string{"--html", "--table"} {
			mrpHas(t, mrpOK(t, "milestones", mode, p), "(PROVISIONAL)", "milestone coverage is unknown", "could-not-check", "Could not check: ")
		}
		p, _ = mrpFixture(t, "known")
		if strings.Contains(mrpOK(t, "milestones", "--html", p), "PROVISIONAL") {
			t.Error("a complete reading is labelled provisional")
		}
	})

	t.Run("inconsistent-reports-are-refused", func(t *testing.T) {
		for name, c := range map[string]struct {
			mutate func(*streamview.MilestoneReport)
			want   string
		}{
			"done-work-left-pending": {func(r *streamview.MilestoneReport) {
				// Listed as done, while the milestone still counts it as remaining.
				i := slices.IndexFunc(r.Unfinished, func(n streamview.ReportNode) bool { return slices.Contains(r.Milestone.Work.Pending, n.Ref) })
				n := r.Unfinished[i]
				n.Status, n.Reason = "done", ""
				r.Unfinished, r.Completed = slices.Delete(r.Unfinished, i, i+1), append(r.Completed, n)
				r.Edges, r.CriticalPath.Nodes = nil, nil
			}, "remains but is not in the unfinished graph"},
			"stages-do-not-add-up":   {func(r *streamview.MilestoneReport) { r.Points[9].Counts.Remaining++ }, "inconsistent"},
			"gap-without-reason":     {func(r *streamview.MilestoneReport) { r.Points[0].Unknown = nil }, "no counts and no reason"},
			"dropped-prerequisite":   {func(r *streamview.MilestoneReport) { r.Requirements = r.Requirements[1:] }, "not among the requirements"},
			"unknown-shown-as-known": {func(r *streamview.MilestoneReport) { r.Coverage = streamview.CoverageUnknown }, "no unknown is listed"},
			"accepted-over-open-work": {func(r *streamview.MilestoneReport) {
				m := r.Milestone
				m.Work.Remaining, m.Work.Pending, m.Acceptance = 0, nil, streamview.MilestoneAcceptance{State: streamview.AcceptanceAccepted}
			}, "none remain"},
			"malformed-item-evidence": {func(r *streamview.MilestoneReport) {
				r.Completed[0].Evidence = &streamview.EvidenceRef{Kind: streamview.EvidencePath, Repo: msAllowed, Path: "../plan.md"}
			}, "completed[0] evidence"},
			"other-contract": {func(r *streamview.MilestoneReport) { r.Contract = "milestone-report/v2" }, "milestone-report/v2"},
		} {
			_, r := mrpFixture(t, "known")
			c.mutate(r)
			code, out, errOut := msRun(t, "milestones", "--html", mrpWrite(t, r))
			if code != 5 || out != "" || !strings.Contains(errOut, c.want) {
				t.Errorf("%s: exit %d, %d bytes, %s", name, code, len(out), errOut)
			}
		}
	})

	t.Run("unread-milestone", func(t *testing.T) {
		p, r := mrpFixture(t, "cellctl-example")
		page := mrpOK(t, "milestones", "--html", p)
		mrpHas(t, page, "assay:assay:desk-containers:m-01@1", "Milestone could not be read", "Could not check: the milestone record was not read.", "(PROVISIONAL)", "No sequence could be established.")
		if strings.Contains(page, "No unfinished briefs were found") {
			t.Error("an unread milestone reads as finished")
		}
		r.Repo = msHidden
		if code, _, errOut := msRun(t, "milestones", mrpWrite(t, r)); code != 5 || strings.Contains(errOut, msHidden) {
			t.Errorf("a repository outside the allow-list: exit %d %s", code, errOut)
		}
	})

	t.Run("page-is-self-contained-and-inert", func(t *testing.T) {
		_, r := mrpFixture(t, "known")
		r.Milestone.Title = "</title><script>alert(1)</script>\x1b[31m"
		r.Unfinished[0].Title = `<img src=x onerror="alert(1)">`
		hidden := streamview.EvidenceRef{Kind: streamview.EvidencePath, Repo: msHidden, Path: "secret/plan.md"}
		r.Completed[0].Evidence = &hidden
		r.Milestone.Evidence = append(r.Milestone.Evidence, hidden)
		r.Provenance.Sources = append(r.Provenance.Sources, streamview.SourceRef{Repo: msHidden, Path: "docs/x.md", Revision: msRev})
		p := mrpWrite(t, r)
		page := mrpOK(t, "milestones", "--html", p)
		if bad := regexp.MustCompile(`(?i)<script|<img|<link|<iframe|@import|url\(|(?:src|href)="[^#]|\x1b`).FindString(page); bad != "" {
			t.Errorf("the page can load or run something: %q", bad)
		}
		if !strings.HasPrefix(page, "<!DOCTYPE html>") || !strings.HasSuffix(strings.TrimSpace(page), "</html>") || strings.Contains(page, "ZgotmplZ") {
			t.Error("the page is not one complete document")
		}
		for _, args := range [][]string{{"--html"}, {"--table"}, {}} {
			out := mrpOK(t, append(append([]string{"milestones"}, args...), p)...)
			if strings.Contains(out, "hidden-org") || strings.Contains(out, "secret/plan") {
				t.Errorf("%v names a repository outside the allow-list", args)
			}
		}
		mrpHas(t, page, "Evidence: "+withheldLocator, "3 locator(s) are withheld")
	})

	t.Run("refused-combinations", func(t *testing.T) {
		p, _ := mrpFixture(t, "known")
		view := msWrite(t, t.TempDir(), "view.json", msView(msAllowed, "shared", msSection(msAllowed)))
		for _, args := range [][]string{
			{"milestones", "--html", "--table", p}, {"milestones", "--html", "--json", p}, {"milestones", "--html", "--quiet", p},
			{"milestones", "--html", view}, {"milestones", p, view}, {"milestones", p, p}, {"prs", "--html"},
		} {
			if code, out, _ := msRun(t, args...); code != 5 || out != "" {
				t.Errorf("%v: exit %d with %d bytes, want a refusal", args[:len(args)-1], code, len(out))
			}
		}
	})
}
