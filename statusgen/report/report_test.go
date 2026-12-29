package report

import (
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var now = time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC) // a Monday

func ago(days float64) time.Time { return now.Add(-time.Duration(days * 24 * float64(time.Hour))) }

func ptr[T any](v T) *T { return &v }

// path is a brief that went through the given states, each some days ago.
func path(id fact.ID, effort string, steps ...any) Brief {
	b := Brief{ID: id, Listed: true, Effort: effort, Schema: "brief-v1", Status: fact.Todo}
	for i := 0; i < len(steps); i += 2 {
		to := steps[i].(fact.Status)
		m := Move{At: ago(steps[i+1].(float64)), To: to}
		if i > 0 {
			m.From = b.Status
		}
		b.Status, b.Moves = to, append(b.Moves, m)
	}
	return b
}

func sample() *Export {
	a := path("one/01", "M", fact.Todo, 40.0, fact.InProgress, 20.0, fact.Implemented, 10.0, fact.Verified, 6.0, fact.Done, 4.0)
	a.Authored, a.Domain, a.Runs = "2026-02-18", "clear", []Run{{ago(6), fact.Pass}}
	b := path("one/02", "S", fact.Todo, 12.0, fact.Implemented, 9.0, fact.Todo, 5.0)
	b.Depends = []string{"one/03"}
	c := path("one/03", "", fact.Todo, 50.0, fact.Implemented, 30.0, fact.Done, 2.0)
	d := path("two/01", "L", fact.Todo, 60.0, fact.Implemented, 20.0)
	d.Gate, d.Path, d.Queue = "human", "docs/streams/two/brief-01.md", &Queue{Bucket: "human gate", Act: "close-card"}
	i := path("issue-loop/issue-7", "M", fact.Todo, 3.0)
	i.Issue, i.Schema = true, "placeholder-v1"
	e := Brief{ID: "two/02", Listed: true, Status: fact.Blocked, Moves: []Move{{At: ago(1), To: fact.Blocked, Guess: true}}}
	return &Export{V: 1, Repo: "acme/widgets", Now: now, Unread: map[string]string{},
		Streams: []Stream{{Name: "one", Status: "active", Priority: "P1"}, {Name: "two", Status: "active", Priority: "P0", Issues: []string{"9"}}, {Name: "issue-loop", Status: "active"}},
		Briefs:  []Brief{a, b, c, d, e, i},
		Findings: []Entry{{ID: "F-old", Date: "2026-01-02", Status: "resolved", Affects: []string{"one/01"}},
			{ID: "F-new", Date: "2026-03-20", Affects: []string{"two/01"}, Title: "leak"},
			{ID: "F-parked", Date: "2026-03-01", Fields: map[string]any{"parked-until": "2026-03-10"}},
			{ID: "F-half", Date: "2026-03-02", Fields: map[string]any{"parked-until": "2099-03-10", "parked-by": "the desk", "parked-reason": "later"}},
			{ID: "F-undated"}},
		Intake: []Entry{{ID: "I-1", Date: "2026-03-20", Status: "new"}, {ID: "I-2", Date: "2026-03-29", Status: "new — later"},
			{ID: "I-3", Date: "2026-03-01", Status: "scoped", Fields: map[string]any{"scoped-to": "two", "triaged": "2026-03-02", "triaged-by": "intake-desk", "triager-tier": "any"}},
			{ID: "I-4", Status: "decision-needed", Fields: map[string]any{"decision-issue": "#12"}}, {ID: "I-5", Status: "newer thing"}},
		Intervals: []Interval{{"lead", ago(1), 3600}, {"lead", ago(2), 7200}, {"lead", ago(3), 36000}, {"lead", ago(90), 1}},
		Changes: []Change{{Number: 1, Merged: ago(10), Author: fact.Actor{Kind: "app"}, Briefs: []fact.ID{"one/01"}, Sent: ptr(2)},
			{Number: 2, Merged: ago(9), Author: fact.Actor{Kind: "human"}, Briefs: []fact.ID{"one/03"}, Sent: ptr(0)},
			{Number: 3, Merged: ago(8), Author: fact.Actor{Kind: "app"}, Briefs: []fact.ID{"two/01"}}, // reviews not read
			{Number: 4, Merged: ago(8)}},
		Questions: []Question{{5, ago(5), ago(4)}, {6, ago(3), time.Time{}}},
		Bugs:      []Bug{{7, ago(3)}, {8, ago(400)}},
	}
}

func ask(t *testing.T, x *Export, name string) map[string]any {
	t.Helper()
	r := Find(name)
	if r == nil {
		t.Fatalf("no report %q", name)
	}
	o, _ := r.Ask(Q{Export: x})
	raw, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func dig(m any, path string) any {
	for _, k := range strings.Split(path, ".") {
		switch v := m.(type) {
		case map[string]any:
			m = v[k]
		case []any:
			m = nil
			for _, e := range v {
				if o := e.(map[string]any); o["stage"] == k || o["stream"] == k || o["id"] == k || o["item"] == k {
					m = e
				}
			}
		default:
			return nil
		}
	}
	return m
}

func TestFigures(t *testing.T) {
	for _, c := range []struct {
		report, path string
		want         any
	}{
		{"bottleneck", "stages.implemented.wip", 1.0},
		{"bottleneck", "stages.implemented.median_dwell", "20.0d"},
		{"bottleneck", "stages.blocked.unknown_dwell", 1.0},
		{"bottleneck", "constraint", "implemented"},
		{"bottleneck", "total_briefs", 5.0}, // the issue is not one
		{"net-flow", "streams.one.arrivals", 1.0},
		{"net-flow", "streams.one.completions", 2.0},
		{"net-flow", "streams.one.net_flow", -1.0},
		{"net-flow", "streams.one.backlog", 1.0},
		{"net-flow", "streams.one.stalled", false},
		{"throughput", "authored.points", 3.0},
		{"throughput", "authored.unknown_effort", 1.0},
		{"throughput", "total.count", 1.0},
		{"leadtime", "by_size.M.median_days", 36.5},
		{"leadtime", "by_size.S.state", "could-not-check"},
		{"leadtime", "by_size.S.median_days", nil},
		{"flow-efficiency", "touch_intervals", 1.0},
		{"flow-efficiency", "efficiency", round(10.0/(20+10+4+2+3+4+28+40), 1000)},
		{"first-pass-yield", "n", 2.0},
		{"first-pass-yield", "first_pass", 1.0},
		{"first-pass-yield", "yield", 50.0},
		{"first-pass-yield", "unlinked_excluded", 1.0},
		{"review-rework", "n", 2.0},
		{"review-rework", "mean_rounds", 1.0},
		{"review-rework", "rounds_distribution.2", 1.0},
		{"decision-latency", "latency.p50", 24.0},
		{"decision-latency", "wip", 1.0},
		{"decision-latency", "oldest_open_issue", 6.0},
		{"dora-json", "metrics.change_lead_time.value", 2.0},
		{"dora-json", "metrics.change_lead_time.state", "measured"},
		{"dora-json", "metrics.time_to_restore.value", nil},
		{"dora-json", "metrics.time_to_restore.state", "could-not-check"},
		{"dora-json", "metrics.change_failure_rate.value", 0.25}, // one bug over four merges
		{"dora", "streams.one.finished", 2.0},
		{"dora", "streams.one.change_failure_rate", nil},
		{"dora", "streams.two.change_failure_rate", nil},
		{"cynefin", "domains.clear.briefs", 0.0}, // finished briefs are not active
		{"cynefin", "domains.disorder.briefs", 2.0},
		{"autonomy", "merged_by.app.changes", 2.0},
		{"autonomy", "merged_by.human.changes", 1.0},
		{"autonomy", "merged_by.unknown.changes", 1.0},
		{"intake-debt", "untriaged", 2.0},
		{"intake-debt", "over_threshold", 1.0},
		{"intake-debt", "oldest_days", 10.0},
		{"intake-exits", "stamped", 1.0},
		{"intake-exits", "unstamped", 1.0},
		{"intake-exits", "unmapped", 1.0},
		{"intake-exits", "items.I-4.artifact", "#12"},
		{"alarms", "active", 3.0},
		{"alarms", "parks_run_out.F-parked.days", 29.0},
		{"alarms", "standing.F-new.days", 10.0},
		{"assayscore", "subscores.flow.state", "ok"},
		{"assayscore", "subscores.quality.score", 50.0},
		{"assayscore", "subscores.speed.score", nil},
		{"assayscore", "incomplete", true},
		{"roadmap", "streams.two.health", "red"},
		{"roadmap", "streams.two.blocker", "finding F-new"},
		{"roadmap", "streams.one.next_wave", 0.0},
	} {
		if got := dig(ask(t, sample(), c.report), c.path); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s = %v, want %v", c.report, c.path, got, c.want)
		}
	}
}

// What could not be read must say so in every report that needs it, with no figure beside it.
func TestUnreadIsNotZero(t *testing.T) {
	for part, reports := range map[string][]string{
		partHistory:   {"net-flow", "throughput", "leadtime", "flow-efficiency", "dora"},
		partChanges:   {"first-pass-yield", "review-rework", "autonomy"},
		partQuestions: {"decision-latency"},
		partIntake:    {"intake-debt"},
	} {
		x := sample()
		x.Unread[part] = "the read failed"
		for _, r := range reports {
			if got := ask(t, x, r)["state"]; got != stateUnknown {
				t.Errorf("%s without %s: state = %v", r, part, got)
			}
		}
	}
	x := sample()
	if x.Changes = nil; dig(ask(t, x, "dora-json"), "metrics.change_failure_rate.value") != nil {
		t.Error("a failure rate without a merge")
	}
	for _, part := range []string{partChanges, partBugs} {
		x = sample()
		x.Unread[part] = "the list is cut off"
		m := dig(ask(t, x, "dora-json"), "metrics.change_failure_rate").(map[string]any)
		if m["value"] != nil || m["state"] != stateUnknown || !strings.Contains(fmt.Sprint(m["needs"]), "cut off") {
			t.Errorf("failure rate with half of %s = %v", part, m)
		}
	}
}

// A number is what it would be with everything read, or it is not there.
func TestNoNumberFromAPartThatWasNotRead(t *testing.T) {
	for part, lose := range map[string]func(*Export){
		partBriefs: func(x *Export) { x.Briefs = x.Briefs[:1] }, partFindings: func(x *Export) { x.Findings = nil }, partIntake: func(x *Export) { x.Intake = nil },
		partIntervals: func(x *Export) { x.Intervals = nil }, partChanges: func(x *Export) { x.Changes = nil }, partQuestions: func(x *Export) { x.Questions = nil },
		partBugs: func(x *Export) { x.Bugs = nil },
		partHistory: func(x *Export) {
			for i := range x.Briefs {
				x.Briefs[i].Moves = nil
			}
		},
	} {
		x := sample()
		x.Unread[part] = "the read failed"
		lose(x)
		for _, r := range Table {
			full, got := map[string]float64{}, map[string]float64{}
			numbers("", ask(t, sample(), r.Name), full)
			numbers("", ask(t, x, r.Name), got)
			for at, n := range got {
				if was, there := full[at]; !there || was != n {
					t.Errorf("%s without %s: %s = %v, want %v or nothing", r.Name, part, at, n, was)
				}
			}
		}
	}
}

func numbers(at string, v any, into map[string]float64) {
	switch v := v.(type) {
	case float64:
		into[at] = v
	case map[string]any:
		for k, e := range v {
			numbers(at+"."+k, e, into)
		}
	case []any:
		for i, e := range v {
			if m, ok := e.(map[string]any); ok {
				numbers(at+"."+cmp.Or(fmt.Sprint(cmp.Or(m["stage"], m["stream"], m["id"], m["item"], m["period"])), strconv.Itoa(i)), e, into)
			}
		}
	}
}

func TestLimitMarksPartial(t *testing.T) {
	o, _ := Find("dora-json").Ask(Q{Export: sample(), Limit: 2})
	m := o.Get("metrics").(Obj).Get("change_lead_time").(Obj)
	if m.Get("state") != statePartial || m.Get("sample").(map[string]float64)["n"] != 2 {
		t.Errorf("capped metric = %v", m)
	}
}

func TestBacklogCurve(t *testing.T) {
	o, text := Find("verif-backlog").Ask(Q{Export: sample(), Since: ago(21), Period: "week"})
	var got []int
	for _, p := range o.Get("points").([]Obj) {
		got = append(got, p.Get("backlog").(int))
	}
	if want := []int{2, 4, 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("curve = %v, want %v", got, want)
	}
	if !strings.HasPrefix(text, "statusgen --verif-backlog — awaiting-verification backlog curve (weekly)\n") {
		t.Errorf("first line = %q", strings.SplitN(text, "\n", 2)[0])
	}
	if o, _ := Find("verif-backlog").Ask(Q{Export: &Export{Now: now}}); o.Get("state") != stateUnknown {
		t.Error("no history must not read as no backlog")
	}
}

func TestGateTelemetry(t *testing.T) {
	files := map[string][]byte{
		"pr-verdicts.json":     []byte(`[{"number":1,"appVerdict":"APPROVED","outcome":"merged"},{"number":2,"appVerdict":"APPROVED","outcome":"reworked"}]`),
		"defect-findings.json": []byte(`[{"pr":1},{"pr":99}]`),
		"gates.json":           []byte(`[{"class":"lint","mutationTested":true,"fires":[{"pr":1,"blockedDefect":true},{"pr":2}]}]`),
		"audit.jsonl":          []byte("{\"tool\":\"deskpost\",\"verb\":\"ready\",\"pr\":1,\"result\":\"ok\"}\n"),
	}
	o, _ := Find("gate-telemetry").Ask(Q{Export: sample(), Files: files})
	if r := o.Get("approved_then_overruled").(Obj); r.Get("count") != 1 || r.Get("of") != 2 {
		t.Errorf("overruled = %v", r)
	}
	if r := o.Get("merged_then_defect").(Obj); r.Get("count") != 1 || r.Get("of") != 1 {
		t.Errorf("defects = %v", r)
	}
	if r := o.Get("ready_then_undone").(Obj); r.Get("state") != stateUnknown {
		t.Errorf("no reversal on record must stay unknown, got %v", r)
	}
	three := `[{"class":"deskpost-refusal","auditSourced":true},{"class":"app-review-request-changes","auditSourced":true},{"class":"security-review-request-changes","auditSourced":true},{"class":"silent"}]`
	files["gates.json"] = []byte(three)
	for _, c := range []struct {
		log   string
		fires any
	}{
		{`{"tool":"deskpost","verb":"ready","pr":1,"result":"ok"}`, 0},
		{`{"tool":"deskpost","verb":"ready","pr":1,"result":"refused"}`, 1},
		{`{"tool":"deskboard","verb":"stalled","result":"ok"}`, nil}, // another tool's lines only
	} {
		files["audit.jsonl"] = []byte(c.log)
		o, _ := Find("gate-telemetry").Ask(Q{Export: sample(), Files: files})
		for _, g := range o.Get("gates").([]Obj) {
			want := c.fires
			switch g.Get("class") {
			case "silent":
				want = nil
			case "deskpost-refusal":
			default:
				if want != nil {
					want = 0
				}
			}
			if got := g.Get("fires"); got != want || (got == nil) != (g.Get("state") == stateUnknown) {
				t.Errorf("%s with %s: fires %v, want %v", g.Get("class"), c.log, got, want)
			}
		}
	}
	files["audit.jsonl"] = nil
	if _, why := rows(&Q{Files: files}, "audit.jsonl", func(auditLine) bool { return true }); why == "" {
		t.Error("an empty log must not read as a quiet window")
	}
}

func TestClosedPeriod(t *testing.T) {
	for _, c := range []struct{ period, since, name string }{{"week", "2026-03-23", "2026-W13"}, {"month", "2026-02-01", "2026-02"}} {
		since, _, name := ClosedPeriod(now, c.period)
		if got := since.Format(time.DateOnly); got != c.since || name != c.name {
			t.Errorf("%s: %s %s", c.period, got, name)
		}
	}
}

// Every report must answer, as an object and as text, whatever is missing.
func TestEveryReportAnswersEmpty(t *testing.T) {
	x := Of(&tree.Tree{Now: now}, Sources{Timing: []byte("not json\n")})
	if x.Unread[partIntervals] == "" || x.Unread[partChanges] == "" {
		t.Errorf("unread = %v", x.Unread)
	}
	for _, r := range Table {
		o, _ := r.Ask(Q{Export: x})
		if raw, err := json.Marshal(o); err != nil || raw[0] != '{' {
			t.Errorf("%s: %s %v", r.Name, raw, err)
		}
	}
}

func TestExportOf(t *testing.T) {
	s := &tree.Stream{Name: "one", Status: "active"}
	b := &tree.Brief{ID: "one/01", Stream: s, InTable: true, Meta: map[string]any{"authored": "2026-02-18 by someone"},
		Checks: []fact.Check{{ID: "1", Class: "ci"}},
		Events: []fact.Event{
			{Kind: fact.KState, At: ago(3), State: &fact.StateChange{To: fact.Implemented, From: fact.Todo}, Basis: fact.Inferred, DateOnly: true},
			{Kind: fact.KState, At: ago(5), State: &fact.StateChange{To: fact.Todo}, Basis: fact.Inferred},
		}}
	b.State = fact.Reduce(b.Checks, b.Events)
	s.Briefs = []*tree.Brief{b}
	forge := &tree.Forge{PRs: map[int]*tree.PR{
		3: {Number: 3, MergedAt: ago(1), Into: "main", Author: fact.Actor{Login: "ada", UID: 1, Kind: "human"}, Briefs: []fact.ID{"one/01"}, Reviews: tree.Read(tree.Review{State: "CHANGES_REQUESTED"}, tree.Review{State: "APPROVED"})},
		4: {Number: 4, MergedAt: ago(1), Into: "main", Briefs: []fact.ID{"one/01"}}, 5: {Number: 5}, 6: {Number: 6, MergedAt: ago(1), Into: "wip"},
	}, Issues: map[int]*tree.Issue{8: {Number: 8, Created: ago(2)}, 9: {Number: 9}}, Bugs: tree.Read(9), Decisions: tree.Read(8)}
	x := Of(&tree.Tree{Now: now, Streams: []*tree.Stream{s}, Forge: forge}, Sources{Queues: map[fact.ID]Queue{}, Delivered: map[int][]fact.ID{3: {"one/01"}}, Timing: []byte{}})
	got := x.Briefs[0]
	if got.Authored != "2026-02-18" || got.Status != fact.Implemented || len(got.Moves) != 2 || got.Moves[0].Guess || !got.Moves[1].Guess {
		t.Errorf("brief = %+v", got)
	}
	if _, ok := got.entered(); ok {
		t.Error("a guessed move does not say when")
	}
	if len(x.Changes) != 2 || *x.Changes[0].Sent != 1 || len(x.Changes[0].Briefs) != 1 || len(x.Changes[1].Briefs) != 0 || x.Changes[1].Sent != nil {
		t.Errorf("changes = %+v", x.Changes)
	}
	if a := x.Changes[0].Author; a != (fact.Actor{Kind: "human"}) {
		t.Errorf("the export names a person: %+v", a)
	}
	if len(x.Questions) != 1 || len(x.Bugs) != 1 || len(x.Unread) != 0 {
		t.Errorf("questions = %v, unread = %v", x.Questions, x.Unread)
	}
	delete(forge.PRs, 3)
	forge.PRs[4].Into = "master"
	if x := Of(&tree.Tree{Now: now, Streams: []*tree.Stream{s}, Forge: forge}, Sources{Queues: map[fact.ID]Queue{}, Timing: []byte{}}); len(x.Changes) != 0 || x.Unread[partChanges] == "" {
		t.Errorf("the main branch has another name: %+v, unread = %v", x.Changes, x.Unread)
	}
	forge.PRs[4].Into, forge.PRs[6].Into = "main", ""
	if x := Of(&tree.Tree{Now: now, Streams: []*tree.Stream{s}, Forge: forge}, Sources{Queues: map[fact.ID]Queue{}, Timing: []byte{}}); len(x.Changes) != 1 || x.Unread[partChanges] == "" {
		t.Errorf("nobody read where one was merged: %+v, unread = %v", x.Changes, x.Unread)
	}
	forge.Missing = map[string]string{tree.OlderPRs: "only the last 3 were read"}
	if x := Of(&tree.Tree{Now: now, Streams: []*tree.Stream{s}, Forge: forge}, Sources{Queues: map[fact.ID]Queue{}, Timing: []byte{}}); !strings.Contains(x.Unread[partChanges], "only the last 3") || !strings.Contains(x.Unread[partChanges], "into which branch") {
		t.Errorf("nor all of them: unread = %v", x.Unread)
	}
}

func TestARunWithAFailedCheckIsExportedAsFailed(t *testing.T) {
	b := &tree.Brief{ID: "a/01", Path: "docs/streams/a/brief-01-x.md", Events: []fact.Event{{Kind: fact.KRun, At: ago(1), Brief: "a/01",
		Run: &fact.Run{Verdict: fact.Held, Checks: []fact.CheckResult{{ID: "1", Result: fact.Fail}}}}}}
	b.Stream = &tree.Stream{Name: "a", Path: "docs/streams/a", Status: "active", Native: true, Briefs: []*tree.Brief{b}}
	x := Of(&tree.Tree{Now: ago(0), Repo: "o/r", Streams: []*tree.Stream{b.Stream}, ByID: map[fact.ID]*tree.Brief{b.ID: b}, Config: &tree.Config{}}, Sources{})
	if len(x.Briefs) != 1 || len(x.Briefs[0].Runs) != 1 || x.Briefs[0].Runs[0].Verdict != fact.Fail {
		t.Errorf("%+v", x.Briefs)
	}
}
