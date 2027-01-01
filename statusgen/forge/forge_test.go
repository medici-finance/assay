package forge

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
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
		{"authorLogin":"b[bot]","authorId":10,"authorType":"User","createdAt":"2026-11-02T00:00:00Z","updatedAt":"2026-11-03T00:00:00Z","body":"x","databaseId":72},
		{"authorLogin":"ada","authorId":1,"authorType":"User","createdAt":"2026-11-02T00:00:00.123Z","updatedAt":"2026-11-02T00:00:00.124Z","body":"x","databaseId":73,"internal":true}]}]}`,
	"change":           `{"schema":1,"items":[{"repo":"acme/app","number":9,"change":{"state":"closed","headSha":"h9","mergeCommitSha":"m9","mergedAt":"2026-11-02T00:00:00Z","body":"Brief: x/1","author":{"login":"b[bot]","id":10,"type":"Bot"}}}]}`,
	"comments--change": `{"schema":1,"items":[{"repo":"acme/app","number":9,"comments":[]}]}`,
	"reviews": `{"schema":1,"items":[{"repo":"acme/app","number":9,"reviews":[
		{"authorLogin":"r[bot]","authorId":12,"state":"approved","commitId":"h9","submittedAt":"2026-11-01T12:00:00Z"},
		{"authorLogin":"r[bot]","authorId":12,"state":"CHANGES_REQUESTED","commitId":"h8","submittedAt":"2026-11-01T11:00:00Z"}]}]}`,
	"change-trust": `{"schema":1,"items":[{"repo":"acme/app","number":9,"trust":{"bodyEditedAt":"2026-11-05T00:00:00Z","bodyHistoryKnown":true}}]}`,
	"heads":        `{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/heads/main","refs/heads/feat/a"],"tips":{"refs/heads/feat/a":"77"}}`,
}

func need(asked *[]string, a map[string]string) Need {
	return Need{Repo: "acme/app", Issues: []int{8, 7, 7}, PRs: []int{9}, OpenAll: true, Merged: true, Branches: true, Run: fake(asked, a)}
}

// The edits of a body are asked for after the body itself: an edit between the two reads shows then,
// and the other way round it would be read as a body that nobody edited.
func TestTheEditsAreReadAfterTheText(t *testing.T) {
	var asked []string
	before, after := `{"schema":1,"items":[{"repo":"acme/app","number":7,"issue":{"state":"open","body":"as it was"}}]}`, `{"schema":1,"items":[{"repo":"acme/app","number":7,"issue":{"state":"open","body":"slipped in"}}]}`
	reads := 0
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if args[0] != "issue" && args[0] != "trust" {
			return fake(&asked, map[string]string{"comments--issue": answers["comments--issue"],
				"label-events": `{"schema":1,"items":[{"repo":"acme/app","number":7,"labelEvents":{"complete":true,"events":[]}}]}`})(ctx, name, args...)
		}
		// Somebody edits the body right after the first of the two reads.
		reads++
		edited := reads > 1
		if args[0] == "issue" {
			if edited {
				return []byte(after), nil
			}
			return []byte(before), nil
		}
		at := ""
		if edited {
			at = `,"bodyEditedAt":"2026-11-03T00:00:00Z"`
		}
		return []byte(`{"schema":1,"items":[{"repo":"acme/app","number":7,"trust":{"bodyHistoryKnown":true` + at + `}}]}`), nil
	}
	i := Load(context.Background(), Need{Repo: "acme/app", Issues: []int{7}, History: true, Run: run}).Issues[7]
	if reads != 2 || i == nil || !i.History || i.Body != "as it was" || i.BodyEdited.IsZero() {
		t.Errorf("%d reads, and the edit between them does not show: %+v", reads, i)
	}
}

// Whoever has a number and no name is nobody, wherever the forge tells of an account.
func TestAnAccountHasANumberAndAName(t *testing.T) {
	a := maps.Clone(answers)
	a["label-events"] = `{"schema":1,"items":[{"repo":"acme/app","number":7,"labelEvents":{"complete":true,"events":[{"label":"go","createdAt":"2026-11-02T00:00:00Z","actorLogin":"ada","actorId":1}]}}]}`
	a["trust"] = `{"schema":1,"items":[{"repo":"acme/app","number":7,"trust":{"bodyHistoryKnown":true}}]}`
	a["issue"] = strings.Replace(a["issue"], `"body":"marker"`, `"body":"marker","author":{"login":"ada","id":1,"type":"User"}`, 1)
	// read gives the numbers of the accounts, and which reads failed. A list that failed is not there.
	read := func(a map[string]string) (map[string][]int64, []string) {
		var asked []string
		n := need(&asked, a)
		n.OpenAll, n.Merged, n.History = false, false, true
		f := Load(context.Background(), n)
		i, p := f.Issues[7], f.PRs[9]
		if i == nil || p == nil || i.Body != "marker" || p.Merge != "m9" {
			t.Fatalf("missing %v", f.Missing)
		}
		who := map[string][]int64{"issue": {i.Author.UID}, "change": {p.Author.UID}}
		if _, ok := i.Comments.All(); ok {
			who["comment"] = ids(i.Comments, func(c tree.Comment) int64 { return c.Author.UID })
		}
		if _, ok := p.Reviews.All(); ok {
			who["review"] = ids(p.Reviews, func(r tree.Review) int64 { return r.Author.UID })
		}
		if _, ok := i.LabelLog.All(); ok {
			who["label"] = ids(i.LabelLog, func(e tree.LabelEvent) int64 { return e.By.UID })
		}
		var failed []string
		for what, why := range f.Missing {
			if why == errHalf.Error() {
				failed = append(failed, what)
			}
		}
		if slices.Sort(failed); i.History != (len(failed) == 0) {
			t.Errorf("the history counts as known: %v, missing %v", i.History, f.Missing)
		}
		return who, failed
	}
	half, gone := maps.Clone(a), maps.Clone(a) // of a deleted account the forge gives neither
	for k := range a {
		half[k] = regexp.MustCompile(`"(login|authorLogin|actorLogin)":"[^"]*"`).ReplaceAllString(a[k], `"$1":""`)
		gone[k] = regexp.MustCompile(`"(authorLogin|actorLogin)":"[^"]*","(authorId|actorId)":\d+(,"authorType":"[^"]*")?`).ReplaceAllString(a[k], `"$1":"","$2":0`)
		gone[k] = regexp.MustCompile(`"author":\{[^}]*\}`).ReplaceAllString(gone[k], `"author":null`)
	}
	for name, c := range map[string]struct {
		answers map[string]string
		who     map[string][]int64
		failed  []string
	}{
		"both":    {a, map[string][]int64{"issue": {1}, "change": {10}, "comment": {1, 1, 10, 1}, "review": {12, 12}, "label": {1}}, nil},
		"neither": {gone, map[string][]int64{"issue": {0}, "change": {0}, "comment": {0, 0, 0, 0}, "review": {0, 0}, "label": {0}}, nil},
		"no name": {half, map[string][]int64{"issue": {0}, "change": {0}}, []string{"comments issue 7", "label-events issue 7", "reviews change 9"}},
	} {
		if who, failed := read(c.answers); !reflect.DeepEqual(who, c.who) || !slices.Equal(failed, c.failed) {
			t.Errorf("%s: %v, failed %q; want %v, %q", name, who, failed, c.who, c.failed)
		}
	}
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

// A record answers several kinds at once. What it lacks is asked for by itself, or named as missing
// under the kind it belongs to, and a used-up limit stops the run.
func TestARecordStandsForItsKinds(t *testing.T) {
	record := func(labels, eight string) string {
		return `{"schema":1,"items":[{"repo":"acme/app","number":7,"issue":{"state":"open","body":"marker","labels":["bug"]},"comments":[],"trust":{"bodyHistoryKnown":true}` + labels + `},
			{"repo":"acme/app","number":8,"issue":{"state":"open"},"trust":{"bodyHistoryKnown":true},"labelEvents":{"complete":true,"events":[]}` + eight + `}]}`
	}
	event := func(label string, removed bool) string {
		return fmt.Sprintf(`,"labelEvents":{"complete":true,"events":[{"label":%q,"removed":%t,"createdAt":"2026-11-02T00:00:00Z","actorLogin":"ada","actorId":1}]}`, label, removed)
	}
	for name, c := range map[string]struct {
		labels, eight string
		alone         bool   // the label events of #7 are asked for
		missing       string // what #8 lacks
		down          bool
	}{
		"all is there":             {labels: event("risk:high", false), eight: `,"comments":[]`},
		"a label that weighs less": {labels: event("bug", true), eight: `,"comments":[]`},
		"it was taken off":         {labels: event("risk:high", true), eight: `,"comments":[]`, alone: true},
		"it had no name":           {labels: event("", true), eight: `,"comments":[]`, alone: true},
		"the labels are left out":  {eight: `,"comments":[]`, alone: true},
		"a kind failed":            {labels: event("bug", false), eight: `,"failed":{"comments":"HTTP 502"}`, missing: "HTTP 502"},
		"a kind is just not there": {labels: event("bug", false), missing: "no such field"},
		"the limit":                {labels: event("bug", false), eight: `,"failed":{"comments":"could-not-check: the forge's rate limit is used up"}`, missing: "used up", down: true},
	} {
		var asked []string
		a := map[string]string{"issue-record": record(c.labels, c.eight),
			"label-events": `{"schema":1,"items":[{"repo":"acme/app","number":7,"labelEvents":{"complete":true,"events":[{"label":"risk:high","removed":true,"createdAt":"2026-11-02T00:00:00Z","via":"hand"}]}}]}`}
		f := Load(context.Background(), Need{Repo: "acme/app", Issues: []int{7, 8}, History: true, Weighs: func(l string) bool { return l == "risk:high" }, Run: fake(&asked, a)})
		want := []string{"deskread issue-record --issue acme/app#7 --issue acme/app#8"}
		if c.alone {
			want = append(want, "deskread label-events --issue acme/app#7")
		}
		if !slices.Equal(asked, want) {
			t.Errorf("%s: asked %q", name, asked)
		}
		if log, read := f.Issues[7].LabelLog.All(); !read || len(log) != 1 || (log[0].Via != "") != c.alone || !f.Issues[7].History {
			t.Errorf("%s: %+v, %v", name, f.Issues[7], f.Missing)
		}
		if why := f.Missing["comments issue 8"]; (why != "") != (c.missing != "") || !strings.Contains(why, c.missing) || f.Issues[8].History != (c.missing == "") {
			t.Errorf("%s: #8 lacks %q", name, why)
		}
		if (len(f.Down) > 0) != c.down {
			t.Errorf("%s: down %q", name, f.Down)
		}
	}
	// A kind that the record holds for no item is asked for by itself. Refused there too, it is a whole read that failed.
	const failed = `,"failed":{"issue-states":"HTTP 502"}`
	for refused, states := range map[bool]string{false: `{"schema":1,"items":[{"repo":"acme/app","number":7,"issueStates":{"complete":true,"events":[]}}]}`, true: ""} {
		var asked []string
		f := Load(context.Background(), Need{Repo: "acme/app", Labels: []int{8}, Ended: []int{7}, Weighs: func(string) bool { return false },
			Run: fake(&asked, map[string]string{"issue-record": record(failed, `,"comments":[]`+failed), "issue-states": states})})
		if !slices.Contains(asked, "deskread issue-states --issue acme/app#7") || (len(f.Down) > 0) != refused || (f.Missing["issue-states issue 7"] != "") != refused {
			t.Errorf("refused %t: asked %q, down %q, missing %q", refused, asked, f.Down, f.Missing)
		}
	}
	// A label that the issue shows settles it, so its history is not asked for.
	var asked []string
	Load(context.Background(), Need{Repo: "acme/app", Labels: []int{7, 8}, Weighs: func(l string) bool { return l == "bug" }, Run: fake(&asked, map[string]string{"issue-record": record("", "")})})
	if len(asked) != 1 {
		t.Errorf("asked %q", asked)
	}
}

// The pull requests of the branches are read only as far as a claim hangs on them.
func TestWhatIsReadAboutABranch(t *testing.T) {
	const heads = `{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/heads/a","refs/heads/b","refs/heads/main"],"tips":{"refs/heads/a":"a1"}}`
	list := func(incomplete bool, prs string) string {
		return fmt.Sprintf(`{"schema":1,"repos":[{"repo":"acme/app","incomplete":%t,"changes":[%s]}]}`, incomplete, prs)
	}
	open := `{"number":5,"state":"open","headRef":"a","headSha":"a1","baseRef":"main","crossRepo":"same","headRepo":"Acme/App"}`
	merged := `{"number":4,"state":"merged","headRef":"a","headSha":"a1","mergeCommitSha":"m4","baseRef":"wip","crossRepo":"same"},{"number":3,"state":"merged","headRef":"main","headSha":"m","crossRepo":"same"}`
	closed := `{"number":2,"state":"closed","headRef":"b","headSha":"b1","baseRef":"main","crossRepo":"fork","author":{"login":"eve","id":66,"type":"User"}},{"number":1,"state":"closed","headRef":"b","headSha":"b1","baseRef":"main","crossRepo":"same","headRepo":"other/app"}`
	pr := func(n int, branch, commit, state, from string) tree.BranchPR {
		return tree.BranchPR{Number: n, Branch: branch, Commit: commit, State: state, From: from, Into: "main"}
	}
	forked := pr(2, "b", "b1", "CLOSED", "fork")
	forked.Author = fact.Actor{Login: "eve", UID: 66, Kind: "human"}
	aside := pr(4, "a", "a1", "MERGED", "same")
	aside.Into, aside.Merge = "wip", "m4"
	for name, c := range map[string]struct {
		holds   string
		answers map[string]string
		reads   string
		want    tree.List[tree.BranchPR]
		missing string // of BranchPRs
		older   bool
	}{
		"no branch holds a brief": {"", nil, "", tree.Read[tree.BranchPR](), "", false},
		"one is open":             {"a", map[string]string{"open": list(false, open)}, "open", tree.Read(pr(5, "a", "a1", "OPEN", "same")), "", false},
		"none is open": {"ab", map[string]string{"open": list(false, strings.Replace(open, "same", "fork", 1)), "merged": list(true, merged), "closed": list(false, closed)}, "open merged closed",
			tree.Read(pr(5, "a", "a1", "OPEN", "fork"), aside, forked, pr(1, "b", "b1", "CLOSED", "")), "", true},
		"more are open than listed": {"a", map[string]string{"open": list(true, "")}, "open", tree.List[tree.BranchPR]{}, "there are more open pull requests than one read returns", false},
		"no answer":                 {"a", map[string]string{"open": list(false, ""), "merged": list(false, merged)}, "open merged closed", tree.List[tree.BranchPR]{}, "refused", false},
	} {
		for _, given := range []bool{false, true} { // the branches, by the caller
			var states []string
			n := Need{Repo: "acme/app", Branches: !given, Holds: func(b string) bool { return b != "main" && strings.Contains(c.holds, b) }}
			n.Run = func(_ context.Context, name string, args ...string) ([]byte, error) {
				if name == "deskgit" {
					return []byte(heads), nil
				}
				state := args[len(args)-1]
				states = append(states, state)
				if a := c.answers[state]; a != "" {
					return []byte(a), nil
				}
				return nil, errors.New("refused")
			}
			if given {
				n.Heads = &tree.Forge{Branches: tree.Read("a", "b", "main"), Tips: tree.Read(tree.Tip{Branch: "a", SHA: "a1"})}
			}
			f := Load(context.Background(), n)
			if got := strings.Join(states, " "); got != c.reads {
				t.Errorf("%s: read %q, want %q", name, got, c.reads)
			}
			if !reflect.DeepEqual(f.Made, c.want) || f.Missing[tree.BranchPRs] != c.missing || (f.Missing[tree.OlderBranchPRs] != "") != c.older {
				t.Errorf("%s: %+v, missing %v", name, f.Made, f.Missing)
			}
			if !reflect.DeepEqual(f.Tips, tree.Read(tree.Tip{Branch: "a", SHA: "a1"})) || f.Missing["branches"] != "" || len(f.Down) > 0 || len(f.PRs) > 0 {
				t.Errorf("%s: tips %v, missing %v, down %v, %d pull requests", name, f.Tips, f.Missing, f.Down, len(f.PRs))
			}
		}
	}
	// A list that something else asked for is not read again.
	var asked []string
	Load(context.Background(), Need{Repo: "acme/app", Branches: true, Merged: true, Holds: func(b string) bool { return b == "a" },
		Run: fake(&asked, map[string]string{"heads": heads, "changes": list(false, "")})})
	if n := len(slices.DeleteFunc(asked, func(a string) bool { return !strings.HasSuffix(a, "--state merged") })); n != 1 {
		t.Errorf("the merged ones were read %d times", n)
	}
}

func TestLoadReadsEachKindOnce(t *testing.T) {
	var asked []string
	f := Load(context.Background(), need(&asked, answers))
	if len(asked) != 11 { // with the record of the one pull request, which is refused here
		t.Errorf("%d reads: %v", len(asked), asked)
	}
	for _, a := range asked {
		if !strings.HasPrefix(a, "deskread ") && a != "deskgit heads --repo acme/app" {
			t.Errorf("not a read: %s", a)
		}
	}
	i := f.Issues[7]
	if i == nil || i.Title != "" || i.Body != "marker" || len(ids(i.Comments, func(c tree.Comment) int64 { return c.ID })) != 4 {
		t.Fatalf("issue %+v", i)
	}
	at := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	want := []tree.Comment{
		{ID: 70, Author: fact.Actor{Login: "ada", UID: 1, Kind: "human"}, Body: "approve x/1", At: at},
		{ID: 71, Author: fact.Actor{Login: "ada", UID: 1, Kind: "unknown"}, Body: "x", At: at, Edited: true},
		{ID: 72, Author: fact.Actor{Login: "b[bot]", UID: 10, Kind: "app"}, Body: "x", At: at, Edited: true, EditedAt: at.AddDate(0, 0, 1)},
		{ID: 73, Author: fact.Actor{Login: "ada", UID: 1, Kind: "human"}, Body: "x", At: at.Add(123 * time.Millisecond), Edited: true, EditedAt: at.Add(124 * time.Millisecond), Internal: true},
	}
	if !reflect.DeepEqual(i.Comments, tree.Read(want...)) {
		t.Errorf("comments %+v", i.Comments)
	}
	p := f.PRs[9]
	if p.Merge != "m9" || p.HeadSHA != "h9" || !p.BodyRead || p.BodyEdited.IsZero() || !reflect.DeepEqual(ids(p.Reviews, func(r tree.Review) string { return r.State })[1:], []string{"APPROVED"}) || !reflect.DeepEqual(p.Briefs, []fact.ID{"x/1"}) {
		t.Errorf("pull request %+v", p)
	}
	if !reflect.DeepEqual(f.Tips, tree.Read(tree.Tip{Branch: "feat/a", SHA: "77"})) {
		t.Errorf("tips %v", f.Tips)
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

// Two approvals on pull requests are no failed read of issues, and the other way round; two numbers
// that answer as neither are one.
func TestANumberThatMayBeEither(t *testing.T) {
	said := func(kind string, there ...int) string {
		var items, partial []string
		for _, n := range []int{8, 9} {
			if at := fmt.Sprintf(`{"repo":"acme/app","number":%d,`, n); slices.Contains(there, n) {
				items = append(items, at+kind+`}`)
			} else {
				partial = append(partial, at+`"reason":"another kind"}`)
			}
		}
		return `{"schema":1,"items":[` + strings.Join(items, ",") + `],"partial":[` + strings.Join(partial, ",") + `]}`
	}
	const change, issue = `"change":{"state":"closed","headSha":"h","author":{"login":"a","id":1,"type":"User"}}`, `"issue":{"state":"open"}`
	for name, c := range map[string]struct {
		changes, issues []int
		down            bool
	}{"both pull requests": {[]int{8, 9}, nil, false}, "both issues": {nil, []int{8, 9}, false}, "one of each": {[]int{8}, []int{9}, false}, "neither": {nil, nil, true}} {
		var asked []string
		a := map[string]string{"issue": said(issue, c.issues...), "comments--issue": said(`"comments":[]`, c.issues...), "change": said(change, c.changes...),
			"comments--change": said(`"comments":[]`, c.changes...), "reviews": said(`"reviews":[]`, c.changes...), "change-trust": said(`"trust":{"bodyHistoryKnown":true}`, c.changes...)}
		both := []int{8, 9}
		if f := Load(context.Background(), Need{Repo: "acme/app", Issues: both, PRs: both, Run: fake(&asked, a)}); (len(f.Down) > 0) != c.down {
			t.Errorf("%s: down is %q", name, f.Down)
		}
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

// Of another repository only what an issue came to is kept, and no word of it. A job doesn't ask.
func TestIssuesElsewhere(t *testing.T) {
	var asked []string
	a := map[string]string{
		"issue": `{"schema":1,"items":[{"repo":"acme/sib","number":3,"issue":{"state":"closed","title":"Secret","body":"words","labels":["bug"],"author":{"login":"ada","id":1}}},
			{"repo":"acme/sib","number":4,"issue":{"state":"open"}}],"partial":[{"repo":"acme/sib","number":5,"reason":"gone"}]}`,
		"issue-states": `{"schema":1,"items":[{"repo":"acme/sib","number":3,"issueStates":{"complete":true,"events":[{"kind":"closed","createdAt":"2026-11-02T00:00:00Z","reason":"completed","actor":{"login":"ada","id":1}}]}}]}`,
	}
	n := Need{Repo: "acme/app", Others: map[string][]int{"acme/sib": {3, 4, 5}, "acme/off": {1}}, Run: fake(&asked, a)}
	f := Load(context.Background(), n)
	if len(f.Issues) != 0 || len(f.Down) != 0 || f.Elsewhere["acme/off"].Missing["issue issue 1"] == "" || f.Elsewhere["acme/sib"].Missing["issue issue 5"] != "gone" {
		t.Errorf("here %v, down %q, elsewhere %+v", f.Issues, f.Down, f.Elsewhere)
	}
	i := f.Elsewhere["acme/sib"].Issues[3]
	if st, read := i.States.All(); !read || len(st) != 1 || st[0].By != (fact.Actor{}) || i.State != "closed" || !slices.Equal(i.Labels, []string{"bug"}) || i.Title+i.Body+i.Author.Login != "" {
		t.Errorf("got %+v", i)
	}
	if want := "deskread issue-states --issue acme/sib#3"; !slices.Contains(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
	raw, err := Encode("acme/app", f)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "forge.json")
	for name, c := range map[string]struct{ old, new string }{"whole": {}, "misfiled": {`"Number": 4`, `"Number": 40`}, "misnamed": {`"acme/sib"`, `"Acme/Sib"`}} {
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), c.old, c.new, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadFile(p, "acme/app"); (err == nil) != (name == "whole") || err == nil && !reflect.DeepEqual(got.Elsewhere, f.Elsewhere) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	asked, n.Workflow = nil, true
	if f := Load(context.Background(), n); len(asked) != 0 || f.Elsewhere != nil {
		t.Errorf("a job asked %q", asked)
	}
}

// A reference to an issue may be the number of a pull request. That is an answer and no failed read.
func TestANumberThatIsAPullRequest(t *testing.T) {
	var asked []string
	a := map[string]string{
		"issue": `{"schema":1,"items":[],"partial":[{"repo":"acme/app","number":3,"reason":"could-not-check: acme/app#3 is a change, not an issue"},{"repo":"acme/app","number":4,"reason":"could-not-check: acme/app#4 is a change, not an issue"},
			{"repo":"acme/sib","number":3,"reason":"could-not-check: acme/sib#3 is a change, not an issue"}]}`,
		"change": `{"schema":1,"items":[{"repo":"acme/app","number":3,"change":{"state":"closed","mergedAt":"2026-11-02T00:00:00Z"}},{"repo":"acme/app","number":4,"change":{"state":"open"}},
			{"repo":"acme/sib","number":3,"change":{"state":"open","baseRef":"next","title":"Secret","body":"words","headRef":"secret","author":{"login":"ada","id":1}}}]}`,
	}
	f := Load(context.Background(), Need{Repo: "acme/app", Ended: []int{3, 4}, Others: map[string][]int{"acme/sib": {3}}, Run: fake(&asked, a)})
	if len(f.Down) != 0 || len(f.Issues) != 0 || len(f.PRs) != 2 || f.PRs[3].MergedAt.IsZero() || f.PRs[4].State != "open" {
		t.Errorf("down %q, issues %v, pull requests %v", f.Down, f.Issues, f.PRs)
	}
	if want := (&tree.PR{Number: 3, State: "open", Into: "next"}); !reflect.DeepEqual(f.Elsewhere["acme/sib"].PRs[3], want) {
		t.Errorf("elsewhere %+v, want %+v", f.Elsewhere["acme/sib"].PRs[3], want)
	}
	asked = nil // one that is read anyway is not asked for twice
	Load(context.Background(), Need{Repo: "acme/app", Issues: []int{3, 4}, PRs: []int{3}, Merges: []int{4}, Run: fake(&asked, a)})
	if n := slices.DeleteFunc(asked, func(s string) bool { return !strings.HasPrefix(s, "deskread change ") }); len(n) != 1 {
		t.Errorf("asked %q", n)
	}
}

func TestNeedOf(t *testing.T) {
	b := &tree.Brief{ID: "x/1", DecisionIssue: 7, Gates: []fact.Edge{{Ref: "#5"}, {Ref: "me#6"}, {Ref: "sib#3"}, {Ref: "Acme/Sib#3"}, {Ref: "dark#4"}, {Ref: "acme/hidden#4"}, {Ref: "near#4"}, {Ref: "x/2"}}, Events: []fact.Event{
		{Kind: fact.KDelivery, Delivery: &fact.Delivery{PR: 9}},
		{Kind: fact.KDelivery, Src: "came-with-its-change.json", Delivery: &fact.Delivery{}},
		{Kind: fact.KApproval, Approval: &fact.Approval{Repo: "acme/app", Issue: 8}},
		{Kind: fact.KApproval, Approval: &fact.Approval{Repo: "evil/app", Issue: 99}}}}
	done := &tree.Brief{ID: "x/2", DecisionIssue: 70, State: fact.State{Status: fact.Done}}
	c, merge := &tree.Commit{}, &tree.Commit{PR: 12}
	reg := tree.Registers{Aliases: map[string]tree.Alias{"me": {Repo: "acme/app"}, "sib": {Repo: "acme/sib"}, "dark": {Repo: "acme/dark", Unpublished: true}, "near": {Repo: "acme/near"}}}
	tr := &tree.Tree{Config: &tree.Config{Repos: map[string]string{"acme/sib": "public", "acme/near": "private"}}, Repo: "acme/app", Reg: reg, Streams: []*tree.Stream{{Briefs: []*tree.Brief{b, done}}},
		Git: &tree.Git{Records: map[tree.Written]*tree.Commit{{Path: "came-with-its-change.json"}: c}, Landing: map[*tree.Commit]*tree.Commit{c: merge}, Delivered: map[fact.ID][]*tree.Commit{"x/1": {{PR: 11}, {Hash: "on main"}}}}}
	n := NeedOf(tr, nil)
	if !reflect.DeepEqual(n.Issues, []int{5, 6, 7, 8}) || !reflect.DeepEqual(n.Ended, []int{5, 6}) || !reflect.DeepEqual(n.PRs, []int{8}) || !reflect.DeepEqual(n.Merges, []int{9, 12, 11}) || !reflect.DeepEqual(n.Commits, []string{"on main"}) || !reflect.DeepEqual(n.Others, map[string][]int{"acme/sib": {3}}) {
		t.Errorf("need %+v", n)
	}
}

// A job reads only the briefs whose verdict hinges on the forge, but its board says of every brief whose turn it is.
func TestNeedOfAPersonsAct(t *testing.T) {
	run := func(kind, ref string) fact.Event {
		return fact.Event{Kind: fact.KRun, Run: &fact.Run{Blocker: &fact.Blocker{Kind: kind, Ref: ref}}}
	}
	at := func(st fact.Status, e fact.Event) *tree.Brief {
		return &tree.Brief{ID: "x/1", DecisionIssue: 70, State: fact.State{Status: st}, Events: []fact.Event{e}}
	}
	tr := &tree.Tree{Repo: "acme/app", Config: &tree.Config{Repos: map[string]string{"acme/sib": "public"}}, Streams: []*tree.Stream{{Briefs: []*tree.Brief{
		at(fact.Implemented, run("human-action", "acme/app#5 - only he can")), at(fact.Verified, run("human-action", "#6")),
		at(fact.Implemented, run("human-action", "acme/sib#7")), at(fact.Implemented, run("environment", "#8")), at(fact.Todo, run("human-action", "#9")),
	}}}}
	if n := NeedOf(tr, func(*tree.Brief) bool { return false }); !reflect.DeepEqual(n.Issues, []int{5, 6}) || !reflect.DeepEqual(n.Others, map[string][]int{"acme/sib": {7}}) {
		t.Errorf("issues %v, others %v", n.Issues, n.Others)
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
		tr := &tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}, Git: &tree.Git{
			Commits: []*tree.Commit{merge, inner, side, other}, Landing: map[*tree.Commit]*tree.Commit{merge: merge, inner: merge, side: merge, other: other},
			Delivered: map[fact.ID][]*tree.Commit{"x/1": {merge}}}}
		// Whoever pressed the button is asked about when the merge holds something of its own, or nobody can tell.
		for _, own := range []error{nil, errors.New("it wrote something")} {
			want := slices.Clone(c.want)
			if tr.RemadeBy(func(string) ([]string, []string, error) { return merge.Parents, nil, own }); own != nil && want != nil {
				want = slices.Insert(want, 1, "merge")
			}
			n := NeedOf(tr, nil, named...)
			slices.Sort(n.Commits)
			if got := slices.Compact(n.Commits); !slices.Equal(got, want) {
				t.Errorf("%s, %v: asks about %q, want %q", name, own, got, want)
			}
		}
	}
}

// A landing that only its title ties to a brief counts when it changed a file of the brief, also when only the
// merge itself did.
func TestNeedOfALandingByItsTitle(t *testing.T) {
	for file, want := range map[string][]int{"app/a.go": {9}, "app/b.go": nil} {
		merge, inner := &tree.Commit{Hash: "merge", PR: 9, Title: "x/1", Parents: []string{"start", "inner"}, Net: []string{file}}, &tree.Commit{Hash: "inner", Files: []string{"app/c.go"}}
		b := &tree.Brief{ID: "x/1", Files: []string{"app/a.go"}, State: fact.State{Status: fact.InProgress}}
		tr := &tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}, Git: &tree.Git{Commits: []*tree.Commit{merge, inner},
			ByHash: map[string]*tree.Commit{"merge": merge, "inner": inner}, Landing: map[*tree.Commit]*tree.Commit{merge: merge, inner: merge}}}
		if n := NeedOf(tr, nil); !slices.Equal(n.Merges, want) {
			t.Errorf("%s: asks about the merges %v, want %v", file, n.Merges, want)
		}
	}
}

// Who wrote a later change of the page decides whose review of it counts, so that is asked for each part of it.
func TestNeedOfALaterChangeOfThePage(t *testing.T) {
	merge := &tree.Commit{Hash: "merge", PR: 9, Parents: []string{"start"}, At: time.Unix(1, 0)}
	edit, inner, side := &tree.Commit{Hash: "edit", PR: 10, Parents: []string{"merge", "side"}, At: time.Unix(3, 0)}, &tree.Commit{Hash: "inner", Parents: []string{"merge"}}, &tree.Commit{Hash: "side", Parents: []string{"inner"}}
	for st, want := range map[fact.Status][]string{fact.InProgress: {"merge"}, fact.Implemented: {"inner", "merge", "side"}, fact.Verified: {"inner", "merge", "side"}, fact.Done: {"merge"}} {
		b := &tree.Brief{ID: "x/1", Path: "docs/streams/x/brief-1.md", State: fact.State{Status: st}, Events: []fact.Event{{Kind: fact.KDelivery, Delivery: &fact.Delivery{Repo: "acme/app", PR: 9, Merge: "merge"}}}}
		all := []*tree.Commit{edit, side, inner, merge}
		git := &tree.Git{Head: "edit", Commits: all, ByHash: map[string]*tree.Commit{}, Landing: map[*tree.Commit]*tree.Commit{merge: merge, inner: edit, side: edit, edit: edit}, Touched: map[string]*tree.Commit{b.Path: edit}}
		for _, c := range all {
			git.ByHash[c.Hash] = c
		}
		inner.Files = []string{b.Path}
		tr := &tree.Tree{Repo: "acme/app", Git: git, Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}}
		tr.FieldsBy(func(_ *tree.Brief, at string) (map[string]any, error) { return map[string]any{"files": at}, nil })
		tr.RemadeBy(func(string) ([]string, []string, error) { return edit.Parents, nil, nil })
		n := NeedOf(tr, nil, b)
		slices.Sort(n.Commits)
		if got := slices.Compact(n.Commits); !slices.Equal(got, want) || slices.Contains(n.Merges, 10) != (len(want) > 1) {
			t.Errorf("%s: asks about the commits %q and the merges %v, want %q", st, got, n.Merges, want)
		}
	}
}

func TestTheReadsSayWhatTheyCost(t *testing.T) {
	var asked []string
	all := maps.Clone(answers)
	all["issue-record"], all["change-record"] = `{"schema":1,"items":[]}`, `{"schema":1,"items":[]}`
	n := need(&asked, all)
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
	if s := (usage{reads: 1, requests: 4, alone: 3}).String(); !strings.Contains(s, "4 request(s) in 1 read(s); 3 item(s) were read one by one") {
		t.Errorf("read alone: %q", s)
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

// TestNeedOfWhoChangedItsChecks asks who made the commits only where the answer decides something.
func TestNeedOfWhoChangedItsChecks(t *testing.T) {
	old, now := fact.Check{ID: "1", Class: "ci", Run: "a"}, fact.Check{ID: "1", Class: "ci", Run: "b"}
	compared := &fact.Approval{Compared: &fact.Compared{Reader: "agent two"}}
	for name, c := range map[string]struct {
		gate     string
		approval *fact.Approval
		moved    bool // the page came with the later commit
		want     bool
	}{
		"another agent may approve":  {want: true},
		"a person has to":            {gate: "human"},
		"somebody compared them":     {gate: "human", approval: compared, want: true},
		"and nobody says who":        {gate: "human", approval: &fact.Approval{Compared: &fact.Compared{}}},
		"the page came later":        {gate: "human", approval: compared, moved: true},
		"and it is known where from": {gate: "human", approval: &fact.Approval{Earlier: &fact.Earlier{Reader: "agent two"}}, moved: true, want: true},
	} {
		work, later := &tree.Commit{Hash: "work", PR: 9}, &tree.Commit{Hash: "later", Parents: []string{"work"}, Files: []string{"page.md"}}
		b := &tree.Brief{ID: "x/1", Path: "page.md", Gate: c.gate, Checks: []fact.Check{now}, Events: []fact.Event{
			{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: now.Hash(), Result: fact.Pass}}}},
			{Kind: fact.KState, At: time.Now(), State: &fact.StateChange{To: fact.Implemented}}}}
		if c.approval != nil {
			b.Events = append(b.Events, fact.Event{Kind: fact.KApproval, Approval: c.approval})
		}
		b.State = fact.Reduce(b.Checks, b.Events)
		tr := &tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}, Git: &tree.Git{
			Commits: []*tree.Commit{later, work}, ByHash: map[string]*tree.Commit{"later": later, "work": work}, Delivered: map[fact.ID][]*tree.Commit{"x/1": {work}}}}
		tr.AroundBy(func(_ *tree.Brief, at *tree.Commit) (before, after []fact.Check, _ error) {
			switch {
			case at == later && c.moved:
				return nil, []fact.Check{now}, nil
			case at == later:
				return []fact.Check{old}, []fact.Check{now}, nil
			case c.moved:
				return nil, nil, nil
			}
			return []fact.Check{old}, []fact.Check{old}, nil
		})
		if n := NeedOf(tr, nil); slices.Contains(n.Commits, "later") != c.want {
			t.Errorf("%s: asks about %q", name, n.Commits)
		}
	}
}

// A change of the page after the delivery needs a review, so its pull request is read.
func TestNeedOfWhoChangedItsPage(t *testing.T) {
	const page = "docs/streams/x/brief-01.md"
	for name, c := range map[string]struct {
		at     fact.Status
		files  []any
		tables bool
		base   fact.Status // before the change under judgement
		want   bool
	}{
		"it changed":           {at: fact.Verified, files: []any{"b"}, want: true},
		"it did not":           {at: fact.Verified, files: []any{"a"}},
		"before it is done":    {at: fact.Implemented, files: []any{"b"}, want: true},
		"afterwards":           {at: fact.Done, files: []any{"b"}},
		"a table names no one": {at: fact.Verified, files: []any{"b"}, tables: true, want: true},
		"a change finishes it": {at: fact.Done, files: []any{"b"}, base: fact.Verified, want: true},
		"it was finished":      {at: fact.Done, files: []any{"b"}, base: fact.Done},
	} {
		check := fact.Check{ID: "1", Class: "ci", Run: "a"}
		was := &tree.Commit{Hash: "was"}
		work := &tree.Commit{Hash: "work", PR: 9, Parents: []string{"was"}, At: time.Now()}
		later := &tree.Commit{Hash: "later", PR: 10, Parents: []string{"work"}, Files: []string{page}}
		b := &tree.Brief{ID: "x/01", Path: page, Checks: []fact.Check{check}, Events: []fact.Event{
			{Kind: fact.KRun, Basis: fact.Imported, Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: check.Hash(), Result: fact.Pass}}}},
			{Kind: fact.KState, At: time.Now(), State: &fact.StateChange{To: c.at}}}}
		g := &tree.Git{Head: "later", Commits: []*tree.Commit{later, work, was}, ByHash: map[string]*tree.Commit{"later": later, "work": work, "was": was}, Delivered: map[fact.ID][]*tree.Commit{}}
		if c.tables {
			g.Delivered["x/01"] = []*tree.Commit{work}
		} else {
			b.Events = append(b.Events, fact.Event{Kind: fact.KDelivery, Basis: fact.Recorded, Delivery: &fact.Delivery{PR: 9, Merge: "work"}})
		}
		b.State = fact.Reduce(b.Checks, b.Events)
		tr := &tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}, Git: g}
		tr.FieldsBy(func(_ *tree.Brief, at string) (map[string]any, error) {
			if at == "later" {
				return map[string]any{"files": c.files}, nil
			}
			return map[string]any{"files": []any{"a"}}, nil
		})
		if c.base != "" {
			before := *b
			before.State.Status = c.base
			tr.Base = &tree.Tree{Repo: tr.Repo, Git: g, ByID: map[fact.ID]*tree.Brief{b.ID: &before}}
			tr.ByID = map[fact.ID]*tree.Brief{b.ID: b}
		}
		if n := NeedOf(tr, nil); slices.Contains(n.Merges, 10) != c.want || slices.Contains(n.Commits, "later") != c.want {
			t.Errorf("%s: asks about %v and %v", name, n.Merges, n.Commits)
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

// Whose pull request a change is, its commits tell. A merge among them is asked about when it wrote something.
func TestNeedOfAChangeWithAMerge(t *testing.T) {
	landed, work := &tree.Commit{Hash: "landed"}, &tree.Commit{Hash: "work", Parents: []string{"landed"}}
	merge := &tree.Commit{Hash: "merge", Parents: []string{"work", "landed"}}
	base := &tree.Git{Commits: []*tree.Commit{landed}, ByHash: map[string]*tree.Commit{"landed": landed}}
	b := &tree.Brief{ID: "x/1"}
	for _, own := range []error{nil, errors.New("the merge holds something of its own")} {
		tr := &tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Briefs: []*tree.Brief{b}}}, ByID: map[fact.ID]*tree.Brief{b.ID: b}, Base: &tree.Tree{Repo: "acme/app", Git: base},
			Git: &tree.Git{Commits: []*tree.Commit{merge, work, landed}, ByHash: map[string]*tree.Commit{"landed": landed, "work": work, "merge": merge}}}
		tr.RemadeBy(func(string) (sides, files []string, err error) { return merge.Parents, nil, own })
		want := []string{"work"}
		if own != nil {
			want = []string{"merge", "work"}
		}
		if n := NeedOf(tr, nil, b); !n.Merged || !slices.Equal(n.Commits, want) {
			t.Errorf("%v: asks about %q, want %q", own, n.Commits, want)
		}
	}
}

// A brief that a change deletes is gone from the board, and a person agrees to that on its issue.
func TestNeedOfReadsTheIssueOfADeletedBrief(t *testing.T) {
	was := &tree.Tree{Repo: "acme/app", ByID: map[fact.ID]*tree.Brief{"x/1": {ID: "x/1", DecisionIssue: 4}, "x/2": {ID: "x/2"}}}
	if n := NeedOf(&tree.Tree{Repo: "acme/app", ByID: map[fact.ID]*tree.Brief{}, Base: was}, nil); !slices.Equal(n.Issues, []int{4}) {
		t.Errorf("%v", n.Issues)
	}
}

// The issue of a placeholder that leaves the board says whether it may.
func TestNeedOfReadsTheIssueOfAPlaceholderThatLeaves(t *testing.T) {
	board := func(status fact.Status, away bool) *tree.Tree {
		b := &tree.Brief{ID: "x/issue-4", Placeholder: true, Archived: away, Issues: []string{"acme/app#4"}}
		b.State.Status = status
		return &tree.Tree{Repo: "acme/app", ByID: map[fact.ID]*tree.Brief{b.ID: b}}
	}
	none := &tree.Tree{Repo: "acme/app", ByID: map[fact.ID]*tree.Brief{}}
	for name, c := range map[string]struct {
		was, now *tree.Tree
		want     []int
	}{
		"moved":            {board(fact.Blocked, false), board(fact.Done, true), []int{4}},
		"deleted":          {board(fact.Blocked, false), none, []int{4}},
		"stays":            {board(fact.Todo, false), board(fact.Blocked, false), nil},
		"deleted when old": {board(fact.Done, true), none, nil},
	} {
		c.now.Base = c.was
		if n := NeedOf(c.now, nil); !slices.Equal(n.Ended, c.want) || !slices.Equal(n.Labels, c.want) {
			t.Errorf("%s: %v, labels %v", name, n.Ended, n.Labels)
		}
	}
}

// The archive is long and rarely moves: it is asked about only where a change touches it, or a command names a brief.
func TestNeedOfTheArchive(t *testing.T) {
	brief := func(id fact.ID, pr int, st fact.Status) *tree.Brief {
		return &tree.Brief{ID: id, Archived: true, Gates: []fact.Edge{{Ref: "#" + strconv.Itoa(pr+100)}}, State: fact.State{Status: st},
			Events: []fact.Event{{Kind: fact.KDelivery, Delivery: &fact.Delivery{PR: pr}}}}
	}
	gone, open, shelved, waits := brief("y/1", 1, fact.Done), brief("y/2", 2, fact.Todo), brief("x/3", 3, fact.Done), brief("x/4", 4, fact.Todo)
	tr := &tree.Tree{Repo: "acme/app", Streams: []*tree.Stream{{Name: "x", Briefs: []*tree.Brief{waits}}}, Archived: []*tree.Stream{{Name: "y", Briefs: []*tree.Brief{gone, open}}},
		ByID: map[fact.ID]*tree.Brief{gone.ID: gone, open.ID: open, shelved.ID: shelved, waits.ID: waits}}
	touched := func(bs ...*tree.Brief) func(*tree.Brief) bool {
		return func(b *tree.Brief) bool { return slices.Contains(bs, b) }
	}
	for name, c := range map[string]struct {
		change bool
		about  func(*tree.Brief) bool
		named  []*tree.Brief
		want   []int
		issues []int
	}{
		"the board":                         {want: []int{4}, issues: []int{104}},
		"a job on main":                     {about: func(*tree.Brief) bool { return true }, want: []int{4}, issues: []int{104}},
		"a change of none":                  {change: true, about: touched(), issues: []int{104}},
		"a change of a finished one":        {change: true, about: touched(gone), want: []int{1}, issues: []int{104, 101}},
		"a change of one that was open":     {change: true, about: touched(open), want: []int{2}, issues: []int{104, 102}},
		"a change of one in done/":          {change: true, about: touched(shelved), want: []int{3}, issues: []int{104, 103}},
		"a command that names one":          {about: touched(gone), named: []*tree.Brief{gone}, want: []int{1}, issues: []int{104, 101}},
		"a command that names one in done/": {about: touched(shelved), named: []*tree.Brief{shelved}, want: []int{3}, issues: []int{104, 103}},
	} {
		at := *tr
		if c.change {
			at.Base = &tree.Tree{Repo: "acme/app"}
		}
		if n := NeedOf(&at, c.about, c.named...); !slices.Equal(n.Merges, c.want) || !slices.Equal(n.Issues, c.issues) || !slices.Equal(n.Told, c.want) && c.change {
			t.Errorf("%s: pull requests %v (heard %v), issues %v; want %v and %v", name, n.Merges, n.Told, n.Issues, c.want, c.issues)
		}
	}
}
