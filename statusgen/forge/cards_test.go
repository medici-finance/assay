package forge

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func TestSignOffCards(t *testing.T) {
	base := map[string]string{
		"issue-list": `{"schema":1,"repos":[{"repo":"acme/app","incomplete":false,"issues":[
			{"number":20,"state":"closed","title":"verify-gate: x/01 — Do it","createdAt":"2026-11-01T00:00:00Z","closedAt":"2026-11-03T00:00:00Z"},
			{"number":21,"state":"open","title":"verify-gate: x/011 — Another","createdAt":"2026-11-01T00:00:00Z"}]}]}`,
		"issue":           `{"schema":1,"items":[{"repo":"acme/app","number":20,"issue":{"state":"closed","body":"b","author":{"login":"w[bot]","id":13,"type":"Bot"}}}]}`,
		"comments--issue": `{"schema":1,"items":[{"repo":"acme/app","number":20,"comments":[]}]}`,
		"issue-states": `{"schema":1,"items":[{"repo":"acme/app","number":20,"issueStates":{"complete":true,"closingChanges":[],"events":[
			{"kind":"reopened","createdAt":"2026-11-02T00:00:00Z"},
			{"kind":"closed","actor":{"login":"ada","id":1,"type":"User"},"createdAt":"2026-11-03T00:00:00Z","reason":"completed","via":"hand"}]}}]}`,
		"label-events": `{"schema":1,"items":[{"repo":"acme/app","number":20,"labelEvents":{"complete":true,"events":[]}}]}`,
		"trust":        `{"schema":1,"items":[{"repo":"acme/app","number":20,"trust":{"bodyHistoryKnown":true}}]}`,
	}
	load := func(change func(map[string]string)) (*tree.Forge, []string) {
		m, asked := maps.Clone(base), []string{}
		if change != nil {
			change(m)
		}
		return Load(context.Background(), Need{Repo: "acme/app", Cards: []string{"x/01"}, Run: fake(&asked, m)}), asked
	}
	f, asked := load(nil)
	i := f.Issues[20]
	at := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	want := tree.StateEvent{Closed: true, By: fact.Actor{Login: "ada", UID: 1, Kind: "human"}, At: at, Reason: "completed", Via: tree.ByHand}
	if len(lost(f)) > 0 || len(f.Issues) != 1 || !read(i.States) || !i.History || i.Author.UID != 13 || i.Created.IsZero() || !i.Closed.Equal(at) || !reflect.DeepEqual(ids(i.States, func(e tree.StateEvent) tree.StateEvent { return e })[1:], []tree.StateEvent{want}) || ids(i.States, func(e tree.StateEvent) bool { return e.Closed })[0] {
		t.Errorf("%+v, missing %v", i, lost(f))
	}
	if asked[0] != "deskread issue-list --repo acme/app --state all --label verify-gate --live" {
		t.Errorf("asked %q", asked[0])
	}

	for name, c := range map[string]struct {
		change func(map[string]string)
		area   string
	}{
		"refused":                    {func(m map[string]string) { delete(m, "issue-list") }, "cards"},
		"another schema":             {func(m map[string]string) { m["issue-list"] = `{"schema":2}` }, "cards"},
		"no answer":                  {func(m map[string]string) { m["issue-list"] = `{"schema":1}` }, "cards"},
		"more than one read returns": {func(m map[string]string) { m["issue-list"] = strings.Replace(m["issue-list"], "false", "true", 1) }, "cards"},
		"closes cut off":             {func(m map[string]string) { m["issue-states"] = strings.Replace(m["issue-states"], "true", "false", 1) }, "issue-states issue 20"},
		"no closes":                  {func(m map[string]string) { delete(m, "issue-states") }, "issue-states issue 20"},
		"an undated close": {func(m map[string]string) {
			m["issue-states"] = strings.Replace(m["issue-states"], "2026-11-03T00:00:00Z", "", 1)
		}, "issue-states issue 20"},
		"another word": {func(m map[string]string) {
			m["issue-states"] = strings.Replace(m["issue-states"], "reopened", "merged", 1)
		}, "issue-states issue 20"},
	} {
		t.Run(name, func(t *testing.T) {
			f, _ := load(c.change)
			if f.Missing[c.area] == "" {
				t.Errorf("%s is not missing: %v", c.area, f.Missing)
			}
			if i := f.Issues[20]; c.area != "cards" && read(i.States) {
				t.Error("the closes count as read")
			}
		})
	}
}

func TestLabelledIssues(t *testing.T) {
	const answer = `{"schema":1,"repos":[{"repo":"acme/app","incomplete":false,"issues":[
		{"number":7,"state":"closed","title":"It breaks","createdAt":"2026-11-01T00:00:00Z","closedAt":"2026-11-03T00:00:00Z"}]}]}`
	for name, c := range map[string]struct {
		answers map[string]string
		missing bool
	}{
		"read":    {map[string]string{"issue-list": answer}, false},
		"cut off": {map[string]string{"issue-list": strings.Replace(answer, "false", "true", 1)}, true},
		"refused": {nil, true},
	} {
		var asked []string
		f := Load(context.Background(), Need{Repo: "acme/app", Labelled: true, Run: fake(&asked, c.answers)})
		if len(asked) != 2 || asked[0] != "deskread issue-list --repo acme/app --state all --label bug" || !strings.HasSuffix(asked[1], " needs-decision --live") {
			t.Errorf("%s: asked %q", name, asked)
		}
		if !read(f.Decisions) == !c.missing || (f.Missing[tree.DecisionIssues] != "") != c.missing {
			t.Errorf("%s: questions %v, missing %v", name, f.Decisions, f.Missing)
		}
		if read(f.Bugs) == c.missing || (f.Missing[tree.BugIssues] != "") != c.missing || c.answers != nil && (f.Issues[7] == nil || f.Issues[7].Created.IsZero()) {
			t.Errorf("%s: %v, missing %v", name, f.Bugs, f.Missing)
		}
	}
}
