package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/streamview"
)

const (
	mrDir  = "testdata/milestone-support/13"
	mrRef  = "assay:assay:build:m-03@1"
	mrRepo = "example-org/tracker"
	mrRel  = "docs/streams/build/milestones/m-03-build-less-brittle.md"
)

// mrTree commits the fixture tree with dated milestone records: the record
// arrives on 5 July, gains brief 13 on 20 July, is unreadable on 22 July and is
// restored on 23 July.
func mrTree(t *testing.T, edits map[string]func(string) string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(mrDir+"/tree")); err != nil {
		t.Fatal(err)
	}
	for name, edit := range edits {
		p := filepath.Join(root, "docs", "streams", filepath.FromSlash(name))
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(edit(string(raw))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, mrRel))
	if err != nil {
		t.Fatal(err)
	}
	v1 := string(raw)
	v2 := strings.Replace(v1, `"assay:assay:build:b-12@2"]`, `"assay:assay:build:b-12@2", "assay:assay:build:b-13"]`, 1)
	v2 = strings.Replace(v2, "`assay:assay:build:b-12` |", "`assay:assay:build:b-12`, `assay:assay:build:b-13` |", 1)
	if v1 == v2 {
		t.Fatal("fixture milestone did not gain brief 13")
	}
	if err := os.Remove(filepath.Join(root, mrRel)); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "init", "-q", "-b", "main")
	for _, kv := range [][2]string{{"user.email", "test@example.com"}, {"user.name", "test"}, {"commit.gpgsign", "false"}} {
		runGit(t, root, "config", kv[0], kv[1])
	}
	runGit(t, root, "add", ".")
	date := "2026-07-01T12:00:00Z"
	runGitEnv(t, root, []string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}, "commit", "-q", "-m", "tree")
	mhCommit(t, root, mrRel, v1, "record", "2026-07-05T10:00:00Z")
	mhCommit(t, root, mrRel, v2, "add brief 13", "2026-07-20T10:00:00Z")
	mhCommit(t, root, mrRel, "not a milestone record\n", "break", "2026-07-22T08:00:00Z")
	mhCommit(t, root, mrRel, v2, "restore", "2026-07-23T08:00:00Z")
	return root
}

var mrAsOf = mhTime("2026-07-24T12:00:00Z")

func mrRead(t *testing.T, root, ref string) *streamview.MilestoneReport {
	t.Helper()
	r, err := readMilestoneReport(root, ref, "UTC", mrAsOf, mrAsOf)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// mrObserved rebuilds the report with explicit acceptance observations, as a
// host that selects a subject would supply them.
func mrObserved(t *testing.T, root string, states map[string]evaluation.AcceptanceState) *streamview.MilestoneReport {
	t.Helper()
	streams, _, err := loadHydratedStreams(root)
	if err != nil {
		t.Fatal(err)
	}
	var s *Stream
	for _, x := range streams {
		if x.Name == "build" {
			s = x
		}
	}
	obs := &evaluation.MilestoneInput{Graph: evaluation.BuildMilestoneGraph(s.MilestoneGraph.Input), Subjects: map[string]evaluation.ReadinessSubject{}}
	for ref, state := range states {
		sub := evaluation.ReadinessSubject{Token: "subject-" + ref, Environment: "fixture", Interface: "cli", Profile: "default"}
		obs.Subjects[ref] = sub
		a := evaluation.AcceptanceObservation{Milestone: ref, Subject: sub, State: state, Availability: evaluation.AvailabilitySupported}
		if state != evaluation.AcceptanceAccepted {
			a.Availability, a.Blockers = evaluation.AvailabilityBlocked, []string{"no receipt accepts the current subject"}
		}
		obs.Acceptance = append(obs.Acceptance, a)
	}
	ready := evaluation.EvaluateReadiness(evaluation.EligibilityInput{Milestones: obs})
	members, ids, gap := readReportMembership(root, "build", mrRepo, mrAsOf)
	history, err := LoadHistory(historyAbsPath(root))
	if err != nil {
		t.Fatal(err)
	}
	r, err := buildMilestoneReport(milestoneReportInput{Ref: mrRef, Repo: mrRepo, Observed: mrAsOf, Stream: s, Streams: streams,
		Source: streamview.SourceRef{Repo: mrRepo, Path: "docs/streams/build/README.md", Revision: mhHead(t, root)},
		Graph:  s.MilestoneGraph, Readiness: &ready, Membership: members, MembershipGap: gap, History: history, Identities: ids, TZ: "UTC", AsOf: mrAsOf})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// mrGolden pins the checked-in reader output the deskboard contract test reads.
// STATUSGEN_UPDATE_GOLDEN=1 rewrites it after an intended change.
func mrGolden(t *testing.T, name string, r *streamview.MilestoneReport) []byte {
	t.Helper()
	got, err := streamview.EncodeMilestoneReport(r)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(mrDir, name)
	if os.Getenv("STATUSGEN_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the checked-in reader output:\n%s", name, got)
	}
	return got
}

func mrRefs(nodes []streamview.ReportNode) string {
	var out []string
	for _, n := range nodes {
		out = append(out, strings.TrimPrefix(n.Ref, "assay:assay:")+"="+n.Status)
	}
	return strings.Join(out, " ")
}

// regression: milestone-support/13
func TestMilestoneReportReaders(t *testing.T) {
	advertiseMilestones(t)
	root := mrTree(t, nil)
	live := mrRead(t, root, "build:m-03")
	raw := mrGolden(t, "live.json", live)

	t.Run("graph", func(t *testing.T) {
		if live.Selected != mrRef || mrRefs(live.Unfinished) != "build:b-12=todo build:b-13=implemented build:b-14=in-progress stream-y:b-01=todo" ||
			mrRefs(live.Completed) != "build:b-11=done stream-z:b-01=done" {
			t.Errorf("selected %s\nunfinished %s\ncompleted %s", live.Selected, mrRefs(live.Unfinished), mrRefs(live.Completed))
		}
		q := map[string]streamview.ReportRequirement{}
		for _, x := range live.Requirements {
			q[x.Ref] = x
		}
		if y := q["assay:assay:stream-y:m-01@1"]; y.State != streamview.RequirementUnsatisfied || !y.Direct || y.Parked {
			t.Errorf("stream-y: %+v", y)
		}
		// Finished work is not acceptance, and a parked prerequisite stays parked.
		if z := q["assay:assay:stream-z:m-02@1"]; z.State != streamview.RequirementCouldNotCheck || !z.Parked {
			t.Errorf("stream-z: %+v", z)
		}
		dep := streamview.ReportEdge{From: "assay:assay:build:b-14", To: "assay:assay:build:b-12", Kind: streamview.EdgeDepends}
		if !slices.Contains(live.Edges, dep) {
			t.Errorf("no prerequisite edge %+v", dep)
		}
		c := live.CriticalPath
		if c.Weight != 6 || len(c.Nodes) != 3 || c.Nodes[0] != dep.From || !c.Provisional {
			t.Errorf("critical path %+v", c)
		}
	})

	t.Run("history", func(t *testing.T) {
		p := live.Points
		if p[0].Counts != nil || !strings.Contains(p[0].Unknown[0], "no membership observation") {
			t.Errorf("before the first record: %+v", p[0])
		}
		if p[7].Counts != nil || !strings.Contains(p[7].Unknown[0], "membership unknown") {
			t.Errorf("unreadable record: %+v", p[7])
		}
		// 17 July counts the scope then in force, not today's.
		if c := p[2].Counts; c == nil || c.TotalWork != 2 || c.Blocked != 1 || c.AwaitingFinalApproval != 1 || !slices.Equal(p[2].Blocked, []string{"assay:assay:build:b-12"}) {
			t.Errorf("17 July: %+v %+v", p[2], c)
		}
		if c := p[9].Counts; c == nil || c.TotalWork != 3 || c.Remaining != 2 || c.NotStarted != 1 || c.AwaitingVerification != 1 {
			t.Errorf("24 July: %+v", c)
		}
		s := live.ScopeChanges
		if len(s) != 4 || !slices.Equal(s[1].Added, []string{"assay:assay:build:b-13"}) || s[2].Coverage != "unknown" || len(s[3].Added)+len(s[3].Removed) != 0 {
			t.Errorf("scope changes %+v", s)
		}
	})

	t.Run("observed", func(t *testing.T) {
		accept, open := evaluation.AcceptanceAccepted, evaluation.AcceptanceOutstanding
		known := mrObserved(t, root, map[string]evaluation.AcceptanceState{mrRef: open, "assay:assay:stream-y:m-01@1": open, "assay:assay:stream-z:m-02@1": accept})
		mrGolden(t, "known.json", known)
		if m := known.Milestone; m.Work.Remaining != 3 || m.Acceptance.State != streamview.AcceptanceNotDue || known.CriticalPath.Provisional {
			t.Errorf("known: %+v %+v", m, known.CriticalPath)
		}
		for _, q := range known.Requirements {
			if strings.Contains(q.Ref, "stream-z") && q.State != streamview.RequirementSatisfied {
				t.Errorf("accepted prerequisite: %+v", q)
			}
		}

		done := func(s string) string {
			for _, st := range []string{"todo", "in-progress", "implemented"} {
				s = strings.ReplaceAll(s, "| "+st+" | — | — |", "| done | 2026-07-02 | 2026-07-03 |")
			}
			return s
		}
		all := mrTree(t, map[string]func(string) string{"build/README.md": done, "stream-y/README.md": done})
		zero := mrObserved(t, all, map[string]evaluation.AcceptanceState{mrRef: open, "assay:assay:stream-y:m-01@1": accept, "assay:assay:stream-z:m-02@1": accept})
		mrGolden(t, "outstanding.json", zero)
		if m := zero.Milestone; m.Work.Remaining != 0 || len(zero.Unfinished) != 0 || m.Acceptance.State != streamview.AcceptanceOutstanding {
			t.Errorf("zero remaining must leave acceptance outstanding: %+v", m)
		}
	})

	// The pinned source example is a proposed promise with no canonical record:
	// docs/streams/desk-containers/README.md at the revision below.
	t.Run("cellctl", func(t *testing.T) {
		r, err := buildMilestoneReport(milestoneReportInput{
			Ref: "assay:assay:desk-containers:m-01@1", Repo: "medici-finance/assay", Observed: mrAsOf, TZ: "UTC", AsOf: mrAsOf,
			Source: streamview.SourceRef{Repo: "medici-finance/assay", Path: "docs/streams/desk-containers/README.md", Revision: "cbdf138f52132bafb302969f0e1aa55b673d5990"},
			Stream: &Stream{Name: "desk-containers", Status: "active"}, MembershipGap: "the milestone has no canonical record, so it has no membership history",
		})
		if err != nil {
			t.Fatal(err)
		}
		mrGolden(t, "cellctl-example.json", r)
		if r.Milestone != nil || r.Coverage != streamview.CoverageUnknown || slices.ContainsFunc(r.Points, func(p streamview.ReportPoint) bool { return p.Counts != nil }) {
			t.Errorf("a proposal without a record must stay unknown: %+v", r)
		}
	})

	t.Run("dropped-fields", func(t *testing.T) {
		for name, drop := range map[string]func(map[string]any){
			// Its edges and path go too, so only the lost prerequisite is wrong.
			"prerequisite": func(m map[string]any) {
				gone := m["milestone"].(map[string]any)["prerequisites"].([]any)[0]
				lacks := func(field string, keys ...string) {
					kept := []any{}
					for _, x := range m[field].([]any) {
						hit := false
						for _, k := range keys {
							hit = hit || x.(map[string]any)[k] == gone
						}
						if !hit {
							kept = append(kept, x)
						}
					}
					m[field] = kept
				}
				lacks("requirements", "ref")
				lacks("edges", "from", "to")
				m["criticalPath"].(map[string]any)["nodes"] = []any{}
			},
			"coverage":  func(m map[string]any) { delete(m, "coverage") },
			"unknowns":  func(m map[string]any) { delete(m, "unknowns") },
			"sources":   func(m map[string]any) { delete(m["provenance"].(map[string]any), "sources") },
			"point-gap": func(m map[string]any) { delete(m["points"].([]any)[0].(map[string]any), "unknown") },
			"open-work": func(m map[string]any) { m["unfinished"] = m["unfinished"].([]any)[1:] },
		} {
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			drop(m)
			b, _ := json.Marshal(m)
			if _, err := streamview.DecodeMilestoneReport(b); err == nil {
				t.Errorf("%s: a report without it was accepted", name)
			}
		}
	})
}

// regression: milestone-support/13
func TestMilestoneReportVerb(t *testing.T) {
	root := mrTree(t, nil)
	run := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := runMilestoneReport(args, &out, &errb)
		return code, out.String(), errb.String()
	}
	base := []string{"--root", root, "--tz", "UTC", "--as-of", "2026-07-24T12:00:00Z", "--milestone"}
	// This statusgen does not advertise milestone-v1: no record, no history.
	code, out, errs := run(append(base, mrRef)...)
	if code != milestoneReportExitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	r, err := streamview.DecodeMilestoneReport([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if r.Milestone != nil || r.Points[9].Counts != nil || len(r.ScopeChanges) != 0 || !strings.Contains(strings.Join(r.Unknowns, " "), "does not support") {
		t.Errorf("an unsupported reader must read no record: %s", out)
	}
	if code, out, _ := run(append(base, "build:m-03")...); code != milestoneReportExitCouldNotCheck || out != "" {
		t.Errorf("an unversioned reference with no readable version: exit %d %q", code, out)
	}
	if code, _, _ := run("--root", root, "--milestone", mrRef); code != milestoneReportExitUsage {
		t.Errorf("no timezone: exit %d", code)
	}
	advertiseMilestones(t)
	if code, _, errs := run(append(base, "assay:other:build:m-03@1")...); code != milestoneReportExitCouldNotCheck || !strings.Contains(errs, "another root") {
		t.Errorf("foreign root: exit %d %s", code, errs)
	}
	if code, out, _ := run(append(base, "build:m-03@7")...); code != 0 || !strings.Contains(out, "no record of this version") {
		t.Errorf("a missing version must be unknown: exit %d %s", code, out)
	}
}
