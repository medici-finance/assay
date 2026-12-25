package forge

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// fake answers each kind of read with a canned envelope and records what was asked.
func fake(asked *[]string, answers map[string]string) func(context.Context, string, ...string) ([]byte, error) {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		*asked = append(*asked, name+" "+strings.Join(args, " "))
		key := args[0]
		if key == "comments" {
			key += args[1]
		}
		if a, ok := answers[key]; ok {
			return []byte(a), nil
		}
		return nil, errors.New("refused")
	}
}

var answers = map[string]string{
	"issues": `{"schema":1,"kind":"issues","repos":[{"repo":"acme/app","issues":[{"number":7,"state":"open","title":"Decide","authorLogin":"ada","authorId":1,"authorType":"User","createdAt":"2026-11-01T00:00:00Z"}]}],"partial":[]}`,
	"changes": `{"schema":1,"kind":"changes","repos":[{"repo":"acme/app","incomplete":false,"changes":[
		{"number":9,"state":"closed","headSha":"h9","mergedAt":"2026-11-02T00:00:00Z","body":"text\n\nBrief: x/1\nBrief: other:x:2\n\n` + "```\\nBrief: x/3\\n```" + `","author":{"login":"b[bot]","id":10,"type":"Bot"}}]}]}`,
	"issue": `{"schema":1,"items":[{"repo":"acme/app","number":7,"issue":{"state":"open","body":"marker"}}],"partial":[{"repo":"acme/app","number":8,"reason":"gone"}]}`,
	"comments--issue": `{"schema":1,"items":[{"repo":"acme/app","number":7,"comments":[
		{"authorLogin":"ada","authorId":1,"authorType":"User","createdAt":"2026-11-02T00:00:00Z","updatedAt":"2026-11-02T00:00:00Z","body":"approve x/1","databaseId":70},
		{"authorLogin":"ada","authorId":1,"createdAt":"2026-11-02T00:00:00Z","body":"x","databaseId":71},
		{"authorLogin":"b[bot]","authorId":10,"authorType":"User","createdAt":"2026-11-02T00:00:00Z","updatedAt":"2026-11-03T00:00:00Z","body":"x","databaseId":72}]}]}`,
	"change":           `{"schema":1,"items":[{"repo":"acme/app","number":9,"change":{"state":"closed","headSha":"h9","mergeCommitSha":"m9","mergedAt":"2026-11-02T00:00:00Z","body":"Brief: x/1","author":{"login":"b[bot]","id":10,"type":"Bot"}}}]}`,
	"comments--change": `{"schema":1,"items":[{"repo":"acme/app","number":9,"comments":[]}]}`,
	"reviews": `{"schema":1,"items":[{"repo":"acme/app","number":9,"reviews":[
		{"authorLogin":"r[bot]","authorId":12,"state":"approved","commitId":"h9","submittedAt":"2026-11-01T12:00:00Z"},
		{"authorLogin":"r[bot]","authorId":12,"state":"CHANGES_REQUESTED","commitId":"h8","submittedAt":"2026-11-01T11:00:00Z"}]}]}`,
	"change-trust": `{"schema":1,"items":[{"repo":"acme/app","number":9,"trust":{"bodyEditedAt":"2026-11-05T00:00:00Z","bodyHistoryKnown":true}}]}`,
	"heads":        `{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/heads/main","refs/heads/feat/a"]}`,
}

func need(asked *[]string, a map[string]string) Need {
	return Need{Repo: "acme/app", Issues: []int{8, 7, 7}, PRs: []int{9}, OpenAll: true, Merged: true, Branches: true, Run: fake(asked, a)}
}

func TestOpenChangesAndHistory(t *testing.T) {
	a := map[string]string{
		"changes":      `{"schema":1,"repos":[{"repo":"acme/app","changes":[{"number":4,"state":"open","crossRepo":"fork"}]}]}`,
		"change-files": `{"schema":1,"items":[{"repo":"acme/app","number":4,"changeFiles":{"changedFiles":3,"files":[{"filename":"b","previousFilename":"a"}]}}]}`,
		"label-events": `{"schema":1,"items":[{"repo":"acme/app","number":7,"labelEvents":{"complete":true,"events":[{"label":"go","createdAt":"2026-11-02T00:00:00Z","actorLogin":"ada","actorId":1}]}}]}`,
		"trust":        `{"schema":1,"items":[{"repo":"acme/app","number":7,"trust":{"bodyHistoryKnown":true,"bodyEditedAt":"2026-11-03T00:00:00Z"}}]}`,
		"issue":        answers["issue"], "comments--issue": answers["comments--issue"],
	}
	load := func(change func(map[string]string)) *tree.Forge {
		b := maps.Clone(a)
		change(b)
		var asked []string
		return Load(context.Background(), Need{Repo: "acme/app", Issues: []int{7}, OpenPRs: true, Files: true, History: true, Run: fake(&asked, b)})
	}
	f := load(func(map[string]string) {})
	if p := f.PRs[4]; p == nil || !p.Fork || p.MoreFiles != 2 || !reflect.DeepEqual(p.Files, tree.Read("b", "a")) {
		t.Errorf("%+v", p)
	}
	if i := f.Issues[7]; !i.History || !reflect.DeepEqual(ids(i.LabelLog, func(e tree.LabelEvent) int64 { return e.By.UID }), []int64{1}) || i.BodyEdited.IsZero() {
		t.Errorf("%+v", i)
	}
	for name, change := range map[string]func(map[string]string){
		"labels cut short": func(m map[string]string) {
			m["label-events"] = strings.Replace(m["label-events"], `"complete":true`, `"complete":false`, 1)
		},
		"no labels":       func(m map[string]string) { delete(m, "label-events") },
		"no comments":     func(m map[string]string) { delete(m, "comments--issue") },
		"edits not known": func(m map[string]string) { m["trust"] = strings.Replace(m["trust"], "true", "false", 1) },
	} {
		if f := load(change); f.Issues[7].History || len(lost(f)) == 0 {
			t.Errorf("%s: the history counts as known, missing %v", name, f.Missing)
		}
	}
	if f := load(func(m map[string]string) { delete(m, "changes") }); f.Missing["open-prs"] == "" {
		t.Error("an unread list looks empty")
	}
}

func TestLoadReadsEachKindOnce(t *testing.T) {
	var asked []string
	f := Load(context.Background(), need(&asked, answers))
	if len(asked) != 9 {
		t.Errorf("%d reads: %v", len(asked), asked)
	}
	for _, a := range asked {
		if !strings.HasPrefix(a, "deskread ") && a != "deskgit heads --repo acme/app" {
			t.Errorf("not a read: %s", a)
		}
	}
	i := f.Issues[7]
	if i == nil || i.Title != "" || i.Body != "marker" || len(ids(i.Comments, func(c tree.Comment) int64 { return c.ID })) != 3 {
		t.Fatalf("issue %+v", i)
	}
	at := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	want := []tree.Comment{
		{ID: 70, Author: fact.Actor{Login: "ada", UID: 1, Kind: "human"}, Body: "approve x/1", At: at},
		{ID: 71, Author: fact.Actor{Login: "ada", UID: 1, Kind: "unknown"}, Body: "x", At: at, Edited: true},
		{ID: 72, Author: fact.Actor{Login: "b[bot]", UID: 10, Kind: "app"}, Body: "x", At: at, Edited: true, EditedAt: at.AddDate(0, 0, 1)},
	}
	if !reflect.DeepEqual(i.Comments, tree.Read(want...)) {
		t.Errorf("comments %+v", i.Comments)
	}
	p := f.PRs[9]
	if p.Merge != "m9" || p.HeadSHA != "h9" || !p.BodyRead || p.BodyEdited.IsZero() || !reflect.DeepEqual(ids(p.Reviews, func(r tree.Review) string { return r.State })[1:], []string{"APPROVED"}) || !reflect.DeepEqual(p.Briefs, []fact.ID{"x/1"}) {
		t.Errorf("pull request %+v", p)
	}
	if !reflect.DeepEqual(f.Branches, tree.Read("main", "feat/a")) {
		t.Errorf("branches %v", f.Branches)
	}
	for _, k := range []string{"issue issue 8", "comments issue 8"} {
		if f.Missing[k] == "" {
			t.Errorf("%q is not missing: %v", k, f.Missing)
		}
	}
	if len(lost(f)) != 2 {
		t.Errorf("missing %v", lost(f))
	}
}

func TestBriefTrailersKeepTheirRepository(t *testing.T) {
	var asked []string
	f := Load(context.Background(), Need{Repo: "acme/app", Merged: true, Run: fake(&asked, answers)})
	if got := f.PRs[9].Briefs; !reflect.DeepEqual(got, []fact.ID{"x/1", "other:x:2"}) {
		t.Errorf("briefs %v", got)
	}
}

func TestFailedReadsAreMissingNotEmpty(t *testing.T) {
	bad := map[string]string{}
	for k := range answers {
		bad[k] = `{"schema":2}`
	}
	silent := map[string]string{}
	for k := range answers {
		silent[k] = `{"schema":1}`
	}
	garbled := map[string]string{}
	for k := range answers {
		garbled[k] = `not json`
	}
	for name, a := range map[string]map[string]string{"refused": nil, "another schema": bad, "no answer": silent, "garbled": garbled} {
		var asked []string
		f := Load(context.Background(), need(&asked, a))
		if len(f.PRs)+len(f.Issues) != 0 || read(f.Branches) {
			t.Errorf("%s: something was read: %+v", name, f)
		}
		for _, k := range []string{"issues", "prs", "branches", "issue issue 7", "comments issue 7", "change change 9", "comments change 9", "reviews change 9", "change-trust change 9"} {
			if f.Missing[k] == "" {
				t.Errorf("%s: %q is not reported missing", name, k)
			}
		}
	}
	if f := Load(context.Background(), Need{}); f.Missing["all"] == "" {
		t.Error("an unknown repository is not reported")
	}
}

func TestSnapshotFile(t *testing.T) {
	var asked []string
	f := Load(context.Background(), need(&asked, answers))
	raw, err := Encode("acme/app", f)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "forge.json")
	write := func(s string) {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.Used = "" // of the read, not of the file
	write(string(raw))
	if got := Load(context.Background(), Need{Repo: "acme/app", File: p}); !reflect.DeepEqual(got, f) {
		t.Errorf("round trip:\n%+v\n%+v", got, f)
	}
	for name, s := range map[string]string{
		"another repository": strings.Replace(string(raw), "acme/app", "evil/app", 1),
		"another schema":     strings.Replace(string(raw), `"schema": 1`, `"schema": 9`, 1),
		"an unknown field":   strings.Replace(string(raw), `"schema": 1`, `"schema": 1, "extra": 1`, 1),
		"nothing":            `{"schema":1,"repo":"acme/app"}`,
		"a misfiled issue":   strings.Replace(string(raw), `"Number": 7`, `"Number": 70`, 1),
		"garbage":            "{",
	} {
		write(s)
		if got := Load(context.Background(), Need{Repo: "acme/app", File: p}); got.Missing["all"] == "" || len(got.PRs) != 0 {
			t.Errorf("%s was accepted: %+v", name, got)
		}
	}
	if got := Load(context.Background(), Need{Repo: "acme/app", File: p + "x"}); got.Missing["all"] == "" {
		t.Error("a missing file was accepted")
	}
}

func TestNeedOf(t *testing.T) {
	b := &tree.Brief{ID: "x/1", DecisionIssue: 7, Gates: []fact.Edge{{Ref: "#5"}, {Ref: "me#6"}, {Ref: "sib#3"}, {Ref: "x/2"}}, Events: []fact.Event{
		{Kind: fact.KDelivery, Delivery: &fact.Delivery{PR: 9}},
		{Kind: fact.KDelivery, Src: "came-with-its-change.json", Delivery: &fact.Delivery{}},
		{Kind: fact.KApproval, Approval: &fact.Approval{Repo: "acme/app", Issue: 8}},
		{Kind: fact.KApproval, Approval: &fact.Approval{Repo: "evil/app", Issue: 99}}}}
	done := &tree.Brief{ID: "x/2", DecisionIssue: 70, State: fact.State{Status: fact.Done}}
	c, merge := &tree.Commit{}, &tree.Commit{PR: 12}
	reg := tree.Registers{Aliases: map[string]tree.Alias{"me": {Repo: "acme/app"}, "sib": {Repo: "acme/sib"}}}
	tr := &tree.Tree{Repo: "acme/app", Reg: reg, Streams: []*tree.Stream{{Briefs: []*tree.Brief{b, done}}},
		Git: &tree.Git{Records: map[tree.Written]*tree.Commit{{Path: "came-with-its-change.json"}: c}, Landing: map[*tree.Commit]*tree.Commit{c: merge}, Delivered: map[fact.ID][]*tree.Commit{"x/1": {{PR: 11}, {Hash: "on main"}}}}}
	n := NeedOf(tr, nil)
	if !reflect.DeepEqual(n.Issues, []int{5, 6, 7, 8}) || !reflect.DeepEqual(n.PRs, []int{8}) || !reflect.DeepEqual(n.Merges, []int{9, 12, 11}) || !reflect.DeepEqual(n.Commits, []string{"on main"}) {
		t.Errorf("need %+v", n)
	}
}

// Who else brought work into a delivery is asked once a pass depends on it.
func TestNeedOfWhatADeliveryHolds(t *testing.T) {
	one, two := fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "2", Class: "ci", Run: "b"}
	pass := func(cs ...fact.Check) *fact.Event {
		e := &fact.Event{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Pass}}
		for _, c := range cs {
			e.Run.Checks = append(e.Run.Checks, fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: fact.Pass})
		}
		return e
	}
	for name, c := range map[string]struct {
		at    fact.Status
		run   *fact.Event
		hand  bool
		named bool
		want  []string
	}{
		"nothing was run":              {at: fact.Implemented},
		"every check passed":           {at: fact.Implemented, run: pass(one, two), want: []string{"inner", "side"}},
		"one of two passed":            {at: fact.Implemented, run: pass(one)},
		"a consumer waits for the one": {at: fact.Implemented, run: pass(one), hand: true, want: []string{"inner", "side"}},
		"it is done":                   {at: fact.Done, run: pass(one, two)},
		"it is done, and asked about":  {at: fact.Done, run: pass(one, two), named: true, want: []string{"inner", "side"}},
	} {
		merge, inner, side, other := &tree.Commit{Hash: "merge", PR: 9, Parents: []string{"a", "b"}}, &tree.Commit{Hash: "inner"}, &tree.Commit{Hash: "side"}, &tree.Commit{Hash: "other"}
		b := &tree.Brief{ID: "x/1", Checks: []fact.Check{one, two}}
		if c.run != nil {
			b.Events = append(b.Events, *c.run)
		}
		b.Events = append(b.Events, fact.Event{Kind: fact.KState, At: time.Now(), State: &fact.StateChange{To: c.at}})
		b.State = fact.Reduce(b.Checks, b.Events)
		if c.hand {
			b.Handoffs = []fact.Handoff{{Consumer: "x/2", Contract: "1"}}
		}
		var named []*tree.Brief
		if c.named {
			named = append(named, b)
		}
		n := NeedOf(&tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}, Git: &tree.Git{
			Commits: []*tree.Commit{merge, inner, side, other}, Landing: map[*tree.Commit]*tree.Commit{merge: merge, inner: merge, side: merge, other: other},
			Delivered: map[fact.ID][]*tree.Commit{"x/1": {merge}}}}, nil, named...)
		slices.Sort(n.Commits)
		if got := slices.Compact(n.Commits); !slices.Equal(got, c.want) {
			t.Errorf("%s: asks about %q, want %q", name, got, c.want)
		}
	}
}

func TestTheReadsSayWhatTheyCost(t *testing.T) {
	var asked []string
	n := need(&asked, answers)
	if f := Load(context.Background(), n); !strings.Contains(f.Used, "did not say how many requests they took") {
		t.Errorf("a read that names no cost: %q", f.Used)
	}
	do, left := n.Run, 50
	n.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		raw, err := do(ctx, name, args...)
		left--
		return []byte(strings.Replace(string(raw), "{", fmt.Sprintf(`{"usage":{"requests":3,"remaining":%d},`, left), 1)), err
	}
	asked = nil
	f := Load(context.Background(), n)
	reads := 0
	for _, a := range asked {
		if strings.HasPrefix(a, "deskread ") {
			reads++
		}
	}
	if !strings.HasPrefix(f.Used, fmt.Sprintf("the forge was asked with %d request(s) in %d read(s); ", 3*reads, reads)) {
		t.Errorf("%d reads: %q", reads, f.Used)
	}
	if s := (usage{reads: 1, left: 1}).String(); !strings.HasSuffix(s, "; 0 are left this hour") {
		t.Errorf("used up: %q", s)
	}
}

func TestAJobReadsWithItsOwnToken(t *testing.T) {
	var asked []string
	n := need(&asked, answers)
	n.Workflow = true
	Load(context.Background(), n)
	for _, a := range asked {
		if strings.HasPrefix(a, "deskread ") != strings.HasSuffix(a, " --ci-workflow-token") {
			t.Errorf("asked %q", a)
		}
	}
}

// A brief that comes with a change and leaves the decision to a model has the labels of its issues read.
// Who took an answer off a page without records is asked where a pass depends on it.
func TestNeedOfWhoTookAnAnswer(t *testing.T) {
	one := fact.Check{ID: "1", Class: "ci", Run: "a"}
	for _, native := range []bool{false, true} {
		b := &tree.Brief{ID: "x/1", Stream: &tree.Stream{Native: native}, Checks: []fact.Check{one}, Events: []fact.Event{
			{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: one.Hash(), Result: fact.Pass}}}}}}
		b.State = fact.Reduce(b.Checks, b.Events)
		tr := &tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}, Git: &tree.Git{}}
		tr.ErasedBy(func(*tree.Brief) ([]tree.Erased, error) {
			return []tree.Erased{{CheckResult: fact.CheckResult{ID: "1", Hash: one.Hash()}, Gone: []*tree.Commit{{Hash: "took"}}}, {CheckResult: fact.CheckResult{ID: "1", Hash: "old"}, Gone: []*tree.Commit{{Hash: "long ago"}}}}, nil
		})
		if n := NeedOf(tr, nil); slices.Contains(n.Commits, "took") == native || slices.Contains(n.Commits, "long ago") {
			t.Errorf("native %t: %v", native, n.Commits)
		}
	}
}

func TestNeedOfCitedIssues(t *testing.T) {
	of := func(gate, status string, issues ...string) *tree.Tree {
		b := &tree.Brief{ID: "x/1", Meta: map[string]any{}, Gate: gate, Issues: issues, State: fact.State{Status: fact.Status(status)}}
		return &tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}, ByID: map[fact.ID]*tree.Brief{"x/1": b}}
	}
	for name, c := range map[string]struct {
		now, base *tree.Tree
		want      []int
	}{
		"new":             {of("model", "todo", "acme/app#4", "evil/app#5"), &tree.Tree{}, []int{4}},
		"new and done":    {of("model", "done", "acme/app#4"), &tree.Tree{}, []int{4}},
		"one more":        {of("model", "todo", "acme/app#4", "acme/app#6"), of("model", "todo", "acme/app#4"), []int{4, 6}},
		"on file":         {of("model", "todo", "acme/app#4"), of("model", "todo", "acme/app#4"), []int{4}},
		"one less":        {of("model", "todo", "acme/app#4"), of("model", "todo", "acme/app#4", "acme/app#6"), []int{4, 6}},
		"a person's":      {of("human", "todo", "acme/app#4"), &tree.Tree{}, nil},
		"not in a change": {of("model", "todo", "acme/app#4"), nil, []int{4}},
		"finished":        {of("model", "done", "acme/app#4"), nil, nil},
	} {
		c.now.Base = c.base
		if n := NeedOf(c.now, nil); !slices.Equal(n.Labels, c.want) || n.Issues != nil {
			t.Errorf("%s: %v %v", name, n.Labels, n.Issues)
		}
	}
	linked := of("model", "todo", "acme/app#4")
	linked.Streams[0].Briefs[0].Sources, linked.Base = []string{"see #4 and #8"}, &tree.Tree{}
	if n := NeedOf(linked, nil); !slices.Equal(n.Labels, []int{4, 8}) {
		t.Errorf("linked as a source: %v", n.Labels)
	}
	a := maps.Clone(answers)
	a["label-events"] = `{"schema":1,"items":[{"repo":"acme/app","number":7,"labelEvents":{"complete":true,"events":[{"label":"risk:high","removed":true,"createdAt":"2026-11-03T00:00:00Z","actorLogin":"ada","actorId":1,"via":"app"}]}}]}`
	var asked []string
	f := Load(context.Background(), Need{Repo: "acme/app", Labels: []int{7}, Run: fake(&asked, a)})
	if !reflect.DeepEqual(ids(f.Issues[7].LabelLog, func(e tree.LabelEvent) string { return e.Via }), []string{"app"}) || f.Issues[7].History {
		t.Errorf("%+v %v", f.Issues[7], f.Missing)
	}
}

func ids[T, K any](l tree.List[T], of func(T) K) (out []K) {
	items, _ := l.All()
	for _, x := range items {
		out = append(out, of(x))
	}
	return out
}

func read[T any](l tree.List[T]) bool { _, ok := l.All(); return ok }

// lost is what was asked for and is missing.
func lost(f *tree.Forge) map[string]string {
	m := maps.Clone(f.Missing)
	maps.DeleteFunc(m, func(_, why string) bool { return why == tree.NotAsked })
	return m
}

func TestOnlyItsOwnWords(t *testing.T) {
	long := strings.Repeat("x", 400)
	for in, want := range map[string]string{
		"deskread: identity: transport=x\ndeskread: refused: no \x1b[2Jrole\n": "refused: no  [2Jrole",
		"deskread: refused [ci-transport:token]: it is not set\n":              "refused [ci-transport:token]: it is not set",
		"refused: no lease\n":                      "refused: no lease",
		"HTTP 422: approve a/01, says the forge\n": "it gave no reason of its own",
		"":                                   "it gave no reason of its own",
		"deskread: could-not-check: " + long: "could-not-check: " + long[:283] + "…",
	} {
		if got := Said(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
