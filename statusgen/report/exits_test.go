package report

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// column is what stands in the first column of the table below a heading of the document.
func column(t *testing.T, doc, heading string) (out []string) {
	t.Helper()
	_, part, ok := strings.Cut(doc, "\n## "+heading+"\n")
	part, _, _ = strings.Cut(part, "\n## ")
	for _, m := range regexp.MustCompile("(?m)^\\| `([^`]+)`").FindAllStringSubmatch(part, -1) {
		out = append(out, m[1])
	}
	if !ok || out == nil {
		t.Fatalf("the document has no table %q", heading)
	}
	return out
}

// scanloop has a test of the same name for its own record, and deskcore runs both by it.
func TestIntakeExitSchema_MatchesDoc(t *testing.T) {
	raw, err := os.ReadFile("../../spec/intake-exit-v1.md")
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for i, r := 0, reflect.TypeOf(IntakeExit{}); i < r.NumField(); i++ {
		keys = append(keys, r.Field(i).Tag.Get("json")) // an omitempty would show here
	}
	if want := column(t, string(raw), "Fields"); !slices.Equal(keys, want) {
		t.Errorf("the record has the keys %q, the document %q", keys, want)
	}
	roles, want := tree.Triagers(), column(t, string(raw), "Closed role set")
	slices.Sort(roles)
	slices.Sort(want)
	if !slices.Equal(roles, want) {
		t.Errorf("the roles are %q, in the document %q", roles, want)
	}
}

func TestIntakeExits(t *testing.T) {
	type m = map[string]any
	const none = ""
	entry := func(id, status string, more ...m) Entry {
		e := Entry{ID: id, Date: "2026-08-24", Status: status, Title: "SECRET", Fields: m{"triaged": "2026-08-25", "triaged-by": "intake-desk", "triager-tier": "any"}}
		for _, f := range more {
			for k, v := range f {
				e.Fields[k] = v
			}
		}
		return e
	}
	stamped, unstamped, unmapped := IntakeExitCount{Stamped: 1}, IntakeExitCount{Unstamped: 1}, IntakeExitCount{Unmapped: 1}
	for name, c := range map[string]struct {
		e                      Entry
		n                      IntakeExitCount
		exit, detail, artifact string
	}{
		"a stream":            {entry("I-a", "scoped", m{"scoped-to": "desk-tools"}), stamped, "placeholder", none, "desk-tools"},
		"a brief":             {entry("I-a", "scoped", m{"scoped-to": "desk-tools/33"}), stamped, "placeholder", none, "desk-tools/33"},
		"an issue":            {entry("I-a", "scoped", m{"scoped-to": "issue #42"}), stamped, "bug", none, "#42"},
		"a finding":           {entry("I-a", "scoped", m{"scoped-to": "F-desk-emits"}), stamped, "finding", none, "F-desk-emits"},
		"a question":          {entry("I-a", "decision-needed", m{"decision-issue": 77}), stamped, "needs-decision", none, "#77"},
		"watched":             {entry("I-a", "watching"), stamped, "rejected-watching", "watching", none},
		"rejected":            {entry("I-a", "rejected", m{"why": "SECRET"}), stamped, "rejected-watching", "rejected", none},
		"adopted, old word":   {entry("I-a", "adopted", m{"scoped-to": "desk-tools"}), stamped, "placeholder", none, "desk-tools"},
		"a brief, inline":     {entry("I-a", "scoped → desk-tools/07"), stamped, "placeholder", none, "desk-tools/07"},
		"a question, inline":  {entry("I-a", "decision-needed → issue #9"), stamped, "needs-decision", none, "#9"},
		"rejected, inline":    {entry("I-a", "rejected — SECRET"), stamped, "rejected-watching", "rejected", none},
		"the retired role":    {entry("I-a", "watching", m{"triaged-by": "pr-review-desk"}), stamped, "rejected-watching", "watching", none},
		"no question":         {e: entry("I-a", "decision-needed"), n: unmapped},
		"an unknown word":     {e: entry("I-a", "parked"), n: unmapped},
		"prose for a target":  {e: entry("I-a", "scoped", m{"scoped-to": "the console work"}), n: unmapped},
		"a path for a target": {e: entry("I-a", "scoped", m{"scoped-to": "a/b/c"}), n: unmapped},
		"no target":           {e: entry("I-a", "scoped"), n: unmapped},
		"a login for an id":   {e: entry("alice-dev", "watching"), n: unmapped},
		"no id":               {e: entry("I-", "watching"), n: unmapped},
		"prose for an id":     {e: entry("I-has space", "watching"), n: unmapped},
		"no date":             {e: entry("I-a", "watching", m{"triaged": nil}), n: unstamped},
		"a date in words":     {e: entry("I-a", "watching", m{"triaged": "last tuesday"}), n: unstamped},
		"a login for a role":  {e: entry("I-a", "watching", m{"triaged-by": "alice-dev"}), n: unstamped},
		"a model for a tier":  {e: entry("I-a", "watching", m{"triager-tier": "oak-7"}), n: unstamped},
		"not triaged":         {e: entry("I-a", "new")},
	} {
		x := &Export{Repo: "acme/widgets", Intake: []Entry{c.e}}
		got, n, why := x.IntakeExits()
		if n != c.n || len(got) != n.Stamped || why != "" {
			t.Errorf("%s: %+v, %d records, %q", name, n, len(got), why)
			continue
		}
		if len(got) == 0 {
			continue
		}
		want := IntakeExit{Schema: "intake-exit-v1", Source: "intake", Item: "I-a", Repo: "acme/widgets", Exit: c.exit, Detail: c.detail, Artifact: c.artifact,
			DecidedBy: "judgment", TriagerRole: c.e.field("triaged-by"), TriagerTier: "any", Opened: "2026-08-24T00:00:00Z", Triaged: "2026-08-25T00:00:00Z"}
		if got[0] != want {
			t.Errorf("%s: %+v", name, got[0])
		}
		if raw, _ := json.Marshal(got); strings.Contains(string(raw), "SECRET") {
			t.Errorf("%s: the text got out: %s", name, raw)
		}
	}

	late := entry("I-a", "watching", m{"triaged": "2026-08-23T10:30:00+02:00"})
	for repo, want := range map[string]string{"acme/widgets": "acme/widgets", "acme/deep/widgets": "", "": ""} {
		got, _, _ := (&Export{Repo: repo, Intake: []Entry{late}}).IntakeExits()
		if len(got) != 1 || got[0].Repo != want || got[0].Opened != "" || got[0].Triaged != "2026-08-23T08:30:00Z" {
			t.Errorf("%q: %+v", repo, got)
		}
	}
	if got, _, _ := (&Export{Repo: "acme/widgets", assumed: true, Intake: []Entry{late}}).IntakeExits(); len(got) != 1 || got[0].Repo != "" {
		t.Errorf("a repository that is only assumed got out: %+v", got)
	}
	x := &Export{Intake: []Entry{late}, Unread: map[string]string{partIntake: "no such file"}}
	if got, n, why := x.IntakeExits(); got != nil || n != (IntakeExitCount{}) || why != "no such file" {
		t.Errorf("a register that was not read: %+v, %+v, %q", got, n, why)
	}
}
