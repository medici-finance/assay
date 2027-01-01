package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/cli"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
)

const (
	mrDir    = "testdata/milestone-support/13"
	mrRecord = "docs/streams/build/milestones/m-03-build-less-brittle.md"
	mrRef    = "assay:assay:build:m-03@1"
	mrRefY   = "assay:assay:stream-y:m-01@1"
	mrRefZ   = "assay:assay:stream-z:m-02@1"
)

var mrNow = time.Date(2026, 7, 24, 12, 0, 0, 0, time.UTC)

func mrFile(t *testing.T, p string) string {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// mrSwap replaces the one place where old is.
func mrSwap(t *testing.T, text, old, new string) string {
	t.Helper()
	if strings.Count(text, old) != 1 {
		t.Fatalf("%q is not there once", old)
	}
	return strings.Replace(text, old, new, 1)
}

func mrGit(t *testing.T, root, date string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", root, "-c", "commit.gpgsign=false"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid", "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// mrRoot commits the example: the record arrives on 5 July, gains brief 13 on 20 July, cannot be read
// on 22 July and is back on 23 July. With finished, every brief was done on 3 July.
func mrRoot(t *testing.T, finished bool) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(mrDir+"/tree")); err != nil {
		t.Fatal(err)
	}
	at := filepath.Join(root, mrRecord)
	first := mrFile(t, at)
	wider := mrSwap(t, first, `"assay:assay:build:b-12@2"]`, `"assay:assay:build:b-12@2", "assay:assay:build:b-13"]`)
	wider = mrSwap(t, wider, "`assay:assay:build:b-12` |", "`assay:assay:build:b-12`, `assay:assay:build:b-13` |")
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	if finished {
		for _, s := range []string{"build", "stream-y"} {
			p := filepath.Join(root, "docs/streams", s, "README.md")
			text := mrFile(t, p)
			for _, was := range []string{"todo", "in-progress", "implemented"} {
				text = strings.ReplaceAll(text, "| "+was+" | — | — |", "| done | 2026-07-02 | 2026-07-03 |")
			}
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	mrGit(t, root, "", "init", "-q", "-b", "main")
	for _, c := range []struct{ date, says, record string }{ // all of it is in the commits' names, which live.json has
		{"2026-07-01T12:00:00Z", "tree", ""},
		{"2026-07-05T10:00:00Z", "record", first},
		{"2026-07-20T10:00:00Z", "add brief 13", wider},
		{"2026-07-22T08:00:00Z", "break", "not a milestone record\n"},
		{"2026-07-23T08:00:00Z", "restore", wider},
	} {
		if c.record != "" {
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(c.record), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		mrGit(t, root, c.date, "add", "-A")
		mrGit(t, root, c.date, "commit", "-q", "-m", c.says)
	}
	return root
}

// mrReads makes this build say that it reads milestone records, or that it does not. The release that
// says so comes later in the stream; the command reads records only when its build says so.
func mrReads(t *testing.T, records bool) {
	t.Helper()
	was := rules.Schemas
	t.Cleanup(func() { rules.Schemas = was })
	rules.Schemas = slices.Clone(was)
	rules.Schemas = slices.DeleteFunc(rules.Schemas, func(s struct{ Name, Since string }) bool { return s.Name == "milestone-v1" })
	if records {
		rules.Schemas = append(rules.Schemas, struct{ Name, Since string }{Name: "milestone-v1"})
	}
}

// mrCommand runs the command as a person would.
func mrCommand(t *testing.T, args ...string) (code int, out, errs string) {
	t.Helper()
	var o, e bytes.Buffer
	c := &cli.Call{Version: "test", Ctx: context.Background(), In: strings.NewReader(""), Out: &o, Err: &e, Env: os.Environ(), Now: mrNow}
	code = c.Do(append([]string{"milestone-report"}, args...))
	return code, o.String(), e.String()
}

// mrJudged is the report of a host that knows what was accepted. The command knows of no such host.
func mrJudged(t *testing.T, root string, states map[string]string) *streamview.MilestoneReport {
	t.Helper()
	tr, err := tree.Load(context.Background(), tree.Options{Root: root, Now: mrNow})
	if err != nil {
		t.Fatal(err)
	}
	q := milestone.Request{Milestone: mrRef, Zone: "UTC", AsOf: mrNow, Accepted: map[string]milestone.Acceptance{},
		Reads: readercaps.Advertisement{Schema: readercaps.AdvertisementSchema, Provider: "statusgen", Version: "test",
			Operations: []readercaps.Operation{{Operation: "syntax", Schemas: []string{"brief-v4", "milestone-v1"}, Semantics: []string{}}}}}
	for ref, state := range states {
		a := milestone.Acceptance{State: state}
		if state != streamview.AcceptanceAccepted {
			a.Blockers = []string{"no receipt accepts the current subject"}
		}
		q.Accepted[ref] = a
	}
	r, err := milestone.Report(context.Background(), tr, q)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mrNodes(nodes []streamview.ReportNode) string {
	var out []string
	for _, n := range nodes {
		out = append(out, strings.TrimPrefix(n.Ref, "assay:assay:")+"="+n.Status)
	}
	return strings.Join(out, " ")
}

func mrNeed(t *testing.T, r *streamview.MilestoneReport, ref string) streamview.ReportRequirement {
	t.Helper()
	i := slices.IndexFunc(r.Requirements, func(q streamview.ReportRequirement) bool { return q.Ref == ref })
	if i < 0 {
		t.Fatalf("the report does not name the prerequisite %s", ref)
	}
	return r.Requirements[i]
}

// The command's report on the example: which milestone, what stands before it and how that came about
// agree with each other, and a report that lost one of these is refused.
//
// regression: milestone-support/13
func TestMilestoneReportReaders(t *testing.T) {
	mrReads(t, true)
	root := mrRoot(t, false)
	code, raw, errs := mrCommand(t, "--root", root, "--milestone", "build:m-03", "--tz", "UTC")
	if code != cli.Yes {
		t.Fatalf("exit %d: %s", code, errs)
	}
	live, err := streamview.DecodeMilestoneReport([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if raw != mrFile(t, mrDir+"/live.json") {
		t.Errorf("the report differs from live.json, which the board's tests read:\n%s", raw)
	}
	if len(live.Points) != 10 {
		t.Fatalf("%d points", len(live.Points))
	}

	t.Run("identity", func(t *testing.T) {
		head, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		if err != nil {
			t.Fatal(err)
		}
		want := streamview.SourceRef{Repo: "example-org/tracker", Path: "docs/streams/build/README.md", Revision: strings.TrimSpace(string(head))}
		if m := live.Milestone; live.Selected != mrRef || live.Repo != want.Repo || m == nil || m.Ref != mrRef || !slices.Equal(m.Prerequisites, []string{mrRefY, mrRefZ}) {
			t.Errorf("selected %s of %s: %+v", live.Selected, live.Repo, m)
		}
		if !slices.Equal(live.Provenance.Sources, []streamview.SourceRef{want}) {
			t.Errorf("sources %+v, want %+v", live.Provenance.Sources, want)
		}
		// Nobody told the command what was accepted, so it does not say that it read everything.
		if live.Coverage != streamview.CoverageUnknown || live.Provenance.Availability != streamview.Partial || len(live.Unknowns) == 0 {
			t.Errorf("coverage %s, %s, unknowns %q", live.Coverage, live.Provenance.Availability, live.Unknowns)
		}
	})

	t.Run("graph", func(t *testing.T) {
		if mrNodes(live.Unfinished) != "build:b-12=todo build:b-13=implemented build:b-14=in-progress stream-y:b-01=todo" ||
			mrNodes(live.Completed) != "build:b-11=done stream-z:b-01=done" {
			t.Errorf("unfinished %s\ncompleted %s", mrNodes(live.Unfinished), mrNodes(live.Completed))
		}
		if y := mrNeed(t, live, mrRefY); y.State != streamview.RequirementUnsatisfied || !y.Direct || y.Parked {
			t.Errorf("stream-y: %+v", y)
		}
		// Finished work is not acceptance, and a parked prerequisite stays parked.
		if z := mrNeed(t, live, mrRefZ); z.State != streamview.RequirementCouldNotCheck || !z.Parked {
			t.Errorf("stream-z: %+v", z)
		}
		dep := streamview.ReportEdge{From: "assay:assay:build:b-14", To: "assay:assay:build:b-12", Kind: streamview.EdgeDepends}
		if !slices.Contains(live.Edges, dep) {
			t.Errorf("no edge %+v", dep)
		}
		if c := live.CriticalPath; c.Weight != 6 || !slices.Equal(c.Nodes, []string{dep.From, dep.To, mrRef}) || !c.Provisional {
			t.Errorf("critical path %+v", c)
		}
	})

	t.Run("history", func(t *testing.T) {
		p := live.Points
		if p[0].Counts != nil || len(p[0].Unknown) == 0 || !strings.Contains(p[0].Unknown[0], "no membership observation") {
			t.Errorf("before the first record: %+v", p[0])
		}
		if p[7].Counts != nil || len(p[7].Unknown) == 0 || !strings.Contains(p[7].Unknown[0], "membership unknown") {
			t.Errorf("the record could not be read: %+v", p[7])
		}
		// 17 July counts the plan of that day, its prerequisites' included: brief 13 came later, and
		// stream-y and stream-z add a brief each.
		if c := p[2].Counts; c == nil || c.TotalWork != 4 || c.Remaining != 3 || c.Blocked != 1 || c.AwaitingFinalApproval != 1 || !slices.Equal(p[2].Blocked, []string{"assay:assay:build:b-12"}) {
			t.Errorf("17 July: %+v %+v", p[2], c)
		}
		if c := p[9].Counts; c == nil || c.TotalWork != 5 || c.Remaining != 3 || c.NotStarted != 2 || c.AwaitingVerification != 1 {
			t.Errorf("24 July: %+v", c)
		}
		s := live.ScopeChanges
		if len(s) != 4 || len(s[0].Added) != 4 || !slices.Contains(s[0].Added, "assay:assay:stream-y:b-01") || !slices.Equal(s[1].Added, []string{"assay:assay:build:b-13"}) ||
			s[2].Coverage != "unknown" || len(s[3].Added)+len(s[3].Removed) != 0 {
			t.Errorf("scope changes %+v", s)
		}
	})

	known := mrJudged(t, root, map[string]string{mrRef: streamview.AcceptanceOutstanding, mrRefY: streamview.AcceptanceOutstanding, mrRefZ: streamview.AcceptanceAccepted})

	t.Run("acceptance", func(t *testing.T) {
		if m, last := known.Milestone, known.Points[9].Counts; known.Coverage != streamview.CoverageKnown || m.Work.Remaining != 3 || m.Acceptance.State != streamview.AcceptanceNotDue ||
			known.CriticalPath.Provisional || last == nil || last.Remaining != m.Work.Remaining {
			t.Errorf("open work: %+v %+v", m, known.CriticalPath)
		}
		if z := mrNeed(t, known, mrRefZ); z.State != streamview.RequirementSatisfied {
			t.Errorf("an accepted prerequisite: %+v", z)
		}
		none := mrJudged(t, mrRoot(t, true), map[string]string{mrRef: streamview.AcceptanceOutstanding, mrRefY: streamview.AcceptanceAccepted, mrRefZ: streamview.AcceptanceAccepted})
		if m := none.Milestone; m.Work.Remaining != 0 || len(none.Unfinished) != 0 || m.Acceptance.State != streamview.AcceptanceOutstanding {
			t.Errorf("no work is left, and that is not acceptance: %+v", m)
		}
	})

	// The example of a milestone that is only proposed: nothing records it, so nothing about it is known.
	t.Run("no-record", func(t *testing.T) {
		r, err := streamview.DecodeMilestoneReport([]byte(mrFile(t, mrDir+"/cellctl-example.json")))
		if err != nil {
			t.Fatal(err)
		}
		code, raw, errs := mrCommand(t, "--root", root, "--milestone", "build:m-07@1", "--tz", "UTC")
		if code != cli.Yes {
			t.Fatalf("exit %d: %s", code, errs)
		}
		mine, err := streamview.DecodeMilestoneReport([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		for name, r := range map[string]*streamview.MilestoneReport{"the example": r, "read": mine} {
			if r.Milestone != nil || r.Coverage != streamview.CoverageUnknown || len(r.Unknowns) == 0 ||
				slices.ContainsFunc(r.Points, func(p streamview.ReportPoint) bool { return p.Counts != nil }) {
				t.Errorf("%s: it does not stay unknown: %+v", name, r)
			}
		}
	})

	// A build that does not read milestone records says so, and shows no count of what it did not read.
	t.Run("unsupported", func(t *testing.T) {
		mrReads(t, false)
		code, raw, errs := mrCommand(t, "--root", root, "--milestone", mrRef, "--tz", "UTC")
		if code != cli.Yes {
			t.Fatalf("exit %d: %s", code, errs)
		}
		r, err := streamview.DecodeMilestoneReport([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if r.Milestone != nil || r.Points[9].Counts != nil || len(r.ScopeChanges) != 0 || !strings.Contains(strings.Join(r.Unknowns, " "), "does not support") {
			t.Errorf("records were read: %s", raw)
		}
	})

	t.Run("dropped-fields", func(t *testing.T) {
		whole, err := streamview.EncodeMilestoneReport(known)
		if err != nil {
			t.Fatal(err)
		}
		gone := func(at ...string) func(map[string]any) {
			return func(m map[string]any) {
				for _, k := range at[:len(at)-1] {
					if k == "points" {
						m = m[k].([]any)[0].(map[string]any)
					} else {
						m = m[k].(map[string]any)
					}
				}
				if _, there := m[at[len(at)-1]]; !there {
					t.Errorf("the report has no %q to drop", at)
				}
				delete(m, at[len(at)-1])
			}
		}
		without := func(m map[string]any, field, ref string) {
			for _, f := range []string{field, "edges"} {
				was := m[f].([]any)
				left := slices.DeleteFunc(slices.Clone(was), func(x any) bool {
					n := x.(map[string]any)
					return n["ref"] == ref || n["from"] == ref || n["to"] == ref
				})
				if len(left) == len(was) {
					t.Errorf("%s does not name %s", f, ref)
				}
				m[f] = left
			}
		}
		for name, c := range map[string]struct {
			of   string
			drop func(map[string]any)
			says string
		}{
			// Edges and path go too, so nothing but the lost prerequisite or contributor is wrong.
			"prerequisite": {string(whole), func(m map[string]any) {
				without(m, "requirements", mrRefY)
				m["criticalPath"].(map[string]any)["nodes"] = []any{}
			}, mrRefY},
			"contributor": {raw, func(m map[string]any) { without(m, "unfinished", "assay:assay:build:b-13") }, `contributor "assay:assay:build:b-13"`},
			"coverage":    {raw, gone("coverage"), "coverage"},
			"unknowns":    {raw, gone("unknowns"), "unknown"},
			"sources":     {raw, gone("provenance", "sources"), "source"},
			"point-gap":   {raw, gone("points", "unknown"), "points[0]"},
			"open-work":   {string(whole), func(m map[string]any) { m["unfinished"] = m["unfinished"].([]any)[1:] }, "b-12"},
		} {
			var m map[string]any
			if err := json.Unmarshal([]byte(c.of), &m); err != nil {
				t.Fatal(err)
			}
			// Written again and whole it is accepted, so what follows is about the lost part.
			same, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := streamview.DecodeMilestoneReport(same); err != nil {
				t.Fatalf("%s: the whole report is refused: %v", name, err)
			}
			c.drop(m)
			b, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := streamview.DecodeMilestoneReport(b); err == nil {
				t.Errorf("%s: a report without it was accepted", name)
			} else if !strings.Contains(err.Error(), c.says) {
				t.Errorf("%s: refused for something else: %v", name, err)
			}
		}
	})
}
