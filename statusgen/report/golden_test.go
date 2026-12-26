package report

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// midnight is the start of the day so many days before now.
func midnight(days int) time.Time { return now.Truncate(24*time.Hour).AddDate(0, 0, -days) }

// known is an export whose four dimensions can be worked out by hand: speed 50, flow 100, quality 80
// and value 40.
func known() *Export {
	x := &Export{V: 1, Repo: "acme/widgets", Now: now, Unread: map[string]string{}, Streams: []Stream{{Name: "one", Status: "active"}}}
	waited := []struct {
		day   int
		hours float64
	}{{2, 2}, {9, 2.5}, {16, 4}, {23, 4}, {30, 1}} // the last one is before the window
	for i, w := range waited {
		x.Questions = append(x.Questions, Question{i + 1, midnight(w.day).Add(-time.Duration(w.hours * float64(time.Hour))), midnight(w.day)})
	}
	sent := []int{0, 0, 1, 0, 0}
	for i, b := range []struct{ day, lead int }{{2, 10}, {3, 30}, {9, 20}, {16, 15}, {23, 25}} {
		id := fact.ID(fmt.Sprintf("one/%02d", i+1))
		x.Briefs = append(x.Briefs, Brief{ID: id, Listed: true, Effort: "S", Schema: "brief-v1", Status: fact.Done, Authored: midnight(b.day + b.lead).Format(time.DateOnly),
			Moves: []Move{{At: midnight(b.day + 1), To: fact.InProgress}, {At: midnight(b.day), From: fact.InProgress, To: fact.Done}}})
		x.Changes = append(x.Changes, Change{Number: i + 1, Merged: midnight(b.day), Briefs: []fact.ID{id}, Sent: &sent[i]})
	}
	return x
}

func TestTheScoreOfKnownFigures(t *testing.T) {
	for name, c := range map[string]struct {
		edit    func(*Export)
		score   any
		missing any
		parts   string // speed, flow, quality, value
	}{
		"all four":               {func(*Export) {}, 63.2, nil, "50 100 80 40"},
		"no question answered":   {func(x *Export) { x.Questions = nil }, 73.7, []any{"value"}, "50 100 80 <nil>"},
		"no time under way":      {func(x *Export) { onlyTheEnd(x) }, 54.3, []any{"flow"}, "50 <nil> 80 40"},
		"every change sent back": {func(x *Export) { sendBack(x) }, 0.0, nil, "50 100 0 40"},
		"nothing at all": {func(x *Export) { x.Briefs, x.Changes, x.Questions = nil, nil, nil }, nil,
			[]any{"flow", "quality", "speed", "value"}, "<nil> <nil> <nil> <nil>"},
	} {
		x := known()
		c.edit(x)
		m := ask(t, x, "assayscore")
		var parts []string
		for _, p := range []string{"speed", "flow", "quality", "value"} {
			v := dig(m, "subscores."+p+".score")
			parts = append(parts, fmt.Sprint(v))
			if state := dig(m, "subscores."+p+".state"); (v == nil) != (state == stateUnknown) {
				t.Errorf("%s: %s is %v and %v", name, p, v, state)
			}
		}
		if got := strings.Join(parts, " "); got != c.parts {
			t.Errorf("%s: %s, want %s", name, got, c.parts)
		}
		if m["score"] != c.score || m["incomplete"] != (c.missing != nil) || fmt.Sprint(m["missing"]) != fmt.Sprint(c.missing) {
			t.Errorf("%s: score %v, incomplete %v, missing %v", name, m["score"], m["incomplete"], m["missing"])
		}
		if (m["state"] == stateUnknown) != (c.score == nil) {
			t.Errorf("%s: state %v", name, m["state"])
		}
	}
}

func onlyTheEnd(x *Export) {
	for i := range x.Briefs {
		x.Briefs[i].Moves = x.Briefs[i].Moves[1:]
	}
}

func sendBack(x *Export) {
	for i := range x.Changes {
		x.Changes[i].Sent = ptr(1)
	}
}

func TestAFigureInItsBand(t *testing.T) {
	for _, c := range []struct {
		b     band
		share float64
		want  any
	}{
		{band{10, 30, fewest}, 0.5, 50.0}, {band{10, 30, fewest}, 1.7, 100.0}, {band{10, 30, fewest}, -0.2, 0.0},
		{band{10, 30, fewest - 1}, 0.5, nil}, {band{10, 10, fewest}, 0.5, nil}, {band{n: -1}, 0.5, nil},
	} {
		p := c.b.against("speed", func() float64 { return c.share })
		var got any
		if p.score != nil {
			got = *p.score
		}
		if got != c.want || (got == nil) != (p.why != "") {
			t.Errorf("%+v with %v: %v %q, want %v", c.b, c.share, got, p.why, c.want)
		}
	}
}

// A kind of problem that is missing or not one of the four is counted apart, and the brief is named.
func TestKindsOfProblem(t *testing.T) {
	x := &Export{V: 1, Now: now, Unread: map[string]string{}}
	for _, b := range []struct {
		id, domain, schema string
		at                 fact.Status
	}{{"one/01", "clear", "brief-v1", fact.Todo}, {"one/02", "", "brief-v1", fact.Todo}, {"one/03", "complex", "brief-v1", fact.Done},
		{"one/04", "complicated", "brief-v3", fact.InProgress}, {"two/01", "wicked", "brief-v2", fact.Implemented}, {"two/02", "clear", "placeholder-v1", fact.Todo}} {
		x.Briefs = append(x.Briefs, Brief{ID: fact.ID(b.id), Listed: true, Domain: b.domain, Schema: b.schema, Status: b.at})
	}
	m := ask(t, x, "cynefin")
	for domain, want := range map[string]float64{"clear": 1, "complicated": 1, "complex": 0, "chaotic": 0, "disorder": 2} {
		if got := dig(m, "domains."+domain+".briefs"); got != want {
			t.Errorf("%s: %v, want %v", domain, got, want)
		}
	}
	if ids := fmt.Sprint(dig(m, "domains.disorder.ids")); ids != "[one/02 two/01]" || m["total"] != 4.0 {
		t.Errorf("without a kind: %s of %v", ids, m["total"])
	}
}

func TestOpenFindingsByAge(t *testing.T) {
	f := func(id string, days int, status string) Entry {
		return Entry{ID: id, Date: midnight(days).Format(time.DateOnly), Status: status, Affects: []string{"one/01"}}
	}
	x := &Export{V: 1, Now: now, Unread: map[string]string{}, Findings: []Entry{f("F-two", 2, ""), f("F-thirty", 30, ""), f("F-seven", 7, ""), f("F-eight", 8, ""), f("F-over", 20, "resolved")}}
	m := ask(t, x, "alarms")
	for key, want := range map[string]any{"opened": 5.0, "opened_last_week": 2.0, "per_week": 1.17, "active": 4.0, "past_standing": 2.0, "flood": false} {
		if m[key] != want {
			t.Errorf("%s: %v, want %v", key, m[key], want)
		}
	}
	var order []string
	for _, row := range m["standing"].([]any) {
		order = append(order, fmt.Sprint(row.(map[string]any)["id"], " ", row.(map[string]any)["days"]))
	}
	if got := strings.Join(order, ", "); got != "F-thirty 30, F-eight 8, F-seven 7, F-two 2" {
		t.Errorf("the oldest comes first: %s", got)
	}
	for n := len(x.Findings) - 1; n <= floodCount+1; n++ { // so many are open
		if got := ask(t, x, "alarms"); got["active"] != float64(n) || got["flood"] != (n > floodCount) {
			t.Errorf("%d open: active %v, flood %v", n, got["active"], got["flood"])
		}
		x.Findings = append(x.Findings, f(fmt.Sprintf("F-more-%d", n), 1, ""))
	}
}

// Figures of the whole repository that nothing was recorded for stay in the feed, without a number.
func TestTheFeedKeepsWhatItCannotSay(t *testing.T) {
	m := ask(t, &Export{V: 1, Now: now, Unread: map[string]string{}}, "dora-json")
	metrics, _ := m["metrics"].(map[string]any)
	if len(metrics) != 3 || m["state"] != stateUnknown {
		t.Errorf("state %v with %v", m["state"], metrics)
	}
	for _, name := range []string{"change_failure_rate", "change_lead_time", "time_to_restore"} {
		is, _ := metrics[name].(map[string]any)
		v, there := is["value"]
		if needs, _ := is["needs"].([]any); !there || v != nil || is["state"] != stateUnknown || is["computed"] != false || len(needs) == 0 {
			t.Errorf("%s: %v", name, is)
		}
	}
}

// With fewer than five finished briefs a stream's figures say little, and the row says so.
func TestAStreamWithFewFinishedBriefs(t *testing.T) {
	for _, n := range []int{fewest - 1, fewest} {
		x := &Export{V: 1, Now: now, Unread: map[string]string{}, Streams: []Stream{{Name: "one", Status: "active"}, {Name: "two", Status: "active"}}}
		for i := range n {
			x.Briefs = append(x.Briefs, path(fact.ID(fmt.Sprintf("one/%02d", i+1)), "M", fact.Implemented, 6.0, fact.Done, 5.0))
		}
		m := ask(t, x, "dora")
		row, none := dig(m, "streams.one").(map[string]any), dig(m, "streams.two").(map[string]any)
		if row["finished"] != float64(n) || row["few"] != (n < fewest) || row["per_week"] != round(float64(n)/4, 10) || dig(row, "lead_hours.p50") != 24.0 {
			t.Errorf("%d finished: %v", n, row)
		}
		if none["finished"] != 0.0 || none["few"] != true || dig(none, "lead_hours.state") != stateUnknown {
			t.Errorf("a stream with nothing: %v", none)
		}
	}
}

func TestTheColourOfAStream(t *testing.T) {
	todo := func(id fact.ID, days float64, needs ...string) Brief {
		b := path(id, "M", fact.Todo, days)
		b.Depends = needs
		return b
	}
	for name, c := range map[string]struct {
		priority string
		briefs   []Brief
		edit     func(*Export)
		want     string
	}{
		"nothing to say":                  {"P1", []Brief{todo("one/01", 1)}, nil, "green "},
		"a finding on the first stream":   {"P0", []Brief{todo("one/01", 1)}, finds, "red a P0 stream has an open finding"},
		"a finding on another":            {"P1", []Brief{todo("one/01", 1)}, finds, "green "},
		"it was not read":                 {"P1", []Brief{todo("one/01", 1)}, func(x *Export) { x.Unread[partHistory] = "cut off" }, "unknown it could not be read in full"},
		"work that does not move":         {"P1", []Brief{path("one/01", "M", fact.InProgress, 8.0)}, nil, "red work in progress has not moved for a week"},
		"work of this week":               {"P1", []Brief{path("one/01", "M", fact.InProgress, 6.0)}, nil, "green "},
		"two that wait for a check":       {"P1", []Brief{path("one/01", "M", fact.Implemented, 4.0), path("one/02", "M", fact.Verified, 4.0)}, nil, "amber two or more delivered briefs have waited over three days"},
		"one that waits for a check":      {"P1", []Brief{path("one/01", "M", fact.Implemented, 4.0)}, nil, "green "},
		"one that could have been begun":  {"P1", []Brief{todo("one/01", 4)}, nil, "amber a brief that nothing holds back has waited over three days"},
		"one that another one holds back": {"P1", []Brief{path("one/01", "M", fact.InProgress, 1.0), todo("one/02", 4, "one/01")}, nil, "green "},
		"the worst comes first": {"P0", []Brief{path("one/01", "M", fact.Implemented, 4.0), path("one/02", "M", fact.Implemented, 4.0), todo("one/03", 9)}, finds,
			"red a P0 stream has an open finding"},
	} {
		x := &Export{V: 1, Now: now, Unread: map[string]string{}, Streams: []Stream{{Name: "one", Status: "active", Priority: c.priority}}, Briefs: c.briefs}
		if c.edit != nil {
			c.edit(x)
		}
		row := dig(ask(t, x, "roadmap"), "streams.one")
		if got := fmt.Sprintf("%v %v", dig(row, "health"), dig(row, "why")); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// The exceptions stand above all streams: each stream that is not green, with its colour and why.
func TestRoadmapListsTheExceptionsFirst(t *testing.T) {
	late := []Brief{path("b/01", "M", fact.InProgress, 8.0), path("c/01", "M", fact.Implemented, 4.0), path("c/02", "M", fact.Implemented, 4.0), path("d/01", "M", fact.Todo, 1.0)}
	streams := []Stream{{Name: "d", Status: "active", Priority: "P0"}, {Name: "c", Status: "active", Priority: "P1"}, {Name: "b", Status: "active", Priority: "P2"}, {Name: "past", Archived: true}}
	const moved, waited = "red work in progress has not moved for a week", "amber two or more delivered briefs have waited over three days"
	for name, c := range map[string]struct {
		x    Export
		want []string
		says string
	}{
		"two of three":   {Export{Streams: streams, Briefs: late}, []string{"c " + waited, "b " + moved}, `<td><a href="#c">c</a><td class="amber">amber<td>two or more`},
		"none":           {Export{Streams: streams, Briefs: late[3:]}, nil, "No exceptions: every stream is green."},
		"unread":         {Export{Streams: streams[:1], Unread: map[string]string{partBriefs: "cut off"}}, []string{"d unknown it could not be read in full"}, `class="unknown">unknown`},
		"without any":    {Export{}, nil, "No stream was read."},
		"only past ones": {Export{Streams: streams[3:]}, nil, "No stream was read."},
	} {
		c.x.V, c.x.Now = 1, now
		o, page := Find("roadmap").Ask(Q{Export: &c.x})
		var got []string
		for _, e := range o.Get("exceptions").([]Obj) {
			got = append(got, fmt.Sprintf("%v %v %v", e.Get("stream"), e.Get("health"), e.Get("why")))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		top, _, _ := strings.Cut(page, "<h2>Streams</h2>")
		if !strings.Contains(top, c.says) {
			t.Errorf("%s: above the streams the page says\n%s", name, top)
		}
	}
}

func finds(x *Export) { x.Findings = []Entry{{ID: "F-a", Affects: []string{"one/01"}}} }

// The page lists the streams by priority and name, whatever order they were read in, says what moved
// in the window, and comes out the same each time.
func TestThePageHasOneOrder(t *testing.T) {
	x := &Export{V: 1, Repo: "acme/widgets", Now: now, Unread: map[string]string{},
		Streams: []Stream{{Name: "none", Status: "active"}, {Name: "b", Status: "active", Priority: "P1"}, {Name: "z", Status: "active", Priority: "P0"}, {Name: "a", Status: "active", Priority: "P1"},
			{Name: "past", Status: "active", Priority: "P0", Archived: true}},
		Briefs: []Brief{path("z/01", "M", fact.Todo, 40.0, fact.InProgress, 9.0, fact.Implemented, 2.0), path("a/01", "M", fact.Todo, 60.0, fact.Implemented, 50.0)}}
	was := ""
	for range 2 {
		o, page := Find("roadmap").Ask(Q{Export: x})
		var order []string
		for _, row := range o.Get("streams").([]Obj) {
			order = append(order, fmt.Sprintf("%v%v", row.Get("stream"), row.Get("moves")))
		}
		if got := strings.Join(order, " "); got != "z[01 → implemented] a[] b[] none[]" {
			t.Errorf("order and moves: %s", got)
		}
		if was != "" && page != was {
			t.Error("the page depends on the order the streams were read in")
		}
		was = page
		slices.Reverse(x.Streams)
	}
	if !strings.Contains(was, `<tr id="z">`) || strings.Contains(was, "<script") || strings.Contains(was, "past") {
		t.Errorf("the page:\n%s", was)
	}
}
