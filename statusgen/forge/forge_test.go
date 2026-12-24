package forge

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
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
		return Load(context.Background(), Need{Repo: "acme/app", Issues: []int{7}, OpenPRs: true, History: true, Run: fake(&asked, b)})
	}
	f := load(func(map[string]string) {})
	if p := f.PRs[4]; p == nil || !p.Fork || p.MoreFiles != 2 || !reflect.DeepEqual(p.Files, []string{"b", "a"}) {
		t.Errorf("%+v", p)
	}
	if i := f.Issues[7]; !i.History || len(i.LabelLog) != 1 || i.LabelLog[0].By.UID != 1 || i.BodyEdited.IsZero() {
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
		if f := load(change); f.Issues[7].History || len(f.Missing) == 0 {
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
	if i == nil || i.Title != "" || i.Body != "marker" || len(i.Comments) != 3 {
		t.Fatalf("issue %+v", i)
	}
	at := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	want := []tree.Comment{
		{ID: 70, Author: fact.Actor{Login: "ada", UID: 1, Kind: "human"}, Body: "approve x/1", At: at},
		{ID: 71, Author: fact.Actor{Login: "ada", UID: 1, Kind: "unknown"}, Body: "x", At: at, Edited: true},
		{ID: 72, Author: fact.Actor{Login: "b[bot]", UID: 10, Kind: "app"}, Body: "x", At: at, Edited: true},
	}
	if !reflect.DeepEqual(i.Comments, want) {
		t.Errorf("comments %+v", i.Comments)
	}
	p := f.PRs[9]
	if p.Merge != "m9" || p.HeadSHA != "h9" || !p.BodyRead || p.BodyEdited.IsZero() || len(p.Reviews) != 2 || p.Reviews[1].State != "APPROVED" || !reflect.DeepEqual(p.Briefs, []fact.ID{"x/1"}) {
		t.Errorf("pull request %+v", p)
	}
	if !reflect.DeepEqual(f.Branches, []string{"main", "feat/a"}) {
		t.Errorf("branches %v", f.Branches)
	}
	for _, k := range []string{"issue issue 8", "comments issue 8"} {
		if f.Missing[k] == "" {
			t.Errorf("%q is not missing: %v", k, f.Missing)
		}
	}
	if len(f.Missing) != 2 {
		t.Errorf("missing %v", f.Missing)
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
		if len(f.PRs)+len(f.Issues)+len(f.Branches) != 0 {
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
		Git: &tree.Git{Touched: map[string]*tree.Commit{"came-with-its-change.json": c}, Landing: map[*tree.Commit]*tree.Commit{c: merge}, Delivered: map[fact.ID][]*tree.Commit{"x/1": {{PR: 11}}}}}
	n := NeedOf(tr)
	if !reflect.DeepEqual(n.Issues, []int{7, 5, 6, 8}) || !reflect.DeepEqual(n.PRs, []int{9, 12, 8, 11}) {
		t.Errorf("need %+v", n)
	}
}
