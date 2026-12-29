package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitlabtest"
)

// gitlabLacks are the fields that a read of GitLab leaves out, and why; a kind before the name says
// that another kind gives it. Every other field of every kind must come with a value where the project
// has one: whoever reads the envelope takes a missing field for "not known", and then nothing that
// rests on it can go on.
var gitlabLacks = map[string]string{
	"comments.url":                   "a note comes without an address",
	"labelEvents.events.via":         "GitLab does not say whether a program acted for a person",
	"issueStates.events.via":         "GitLab does not say whether a program acted for a person",
	"issueStates.events.reason":      "GitLab closes an issue without a reason",
	"commits.verified":               "GitLab says it elsewhere, and nothing reads that",
	"changeCommits.commits.verified": "GitLab says it elsewhere, and nothing reads that",
	"issues: issues.authorType":      "on no forge; issue-list says it",
	"issues: issues.closedAt":        "an open issue has none",
	"issue-record: trust.events":     "on no forge; trust gives them",
	"issue-record: trust.complete":   "on no forge; trust says it",
	"change-record: trust.events":    "on no forge; change-trust gives them",
	"change-record: trust.complete":  "on no forge; change-trust says it",
}

// fullGitLab has a value for everything that GitLab can say.
func fullGitLab(t *testing.T) *gitlabtest.Server {
	s := gitlabtest.New(t, ciRepo)
	at := func(h int) time.Time { return time.Date(2030, 1, 2, h, 0, 0, 123_000_000, time.UTC) }
	head, merge := strings.Repeat("a", 40), strings.Repeat("b", 40)
	s.Tokens["glpat-placeholder"] = 1
	s.Users = []gitlabtest.User{{ID: 1, Username: "service", Bot: true}, {ID: 2, Username: "ada", Email: "ada@example.test"}}
	s.Issues[7] = &gitlabtest.Issue{IID: 7, Author: 2, Title: "one", Body: "text", State: "closed", Labels: []string{"go"}, Created: at(1), Updated: at(9), Closed: at(8), ClosedBy: 2,
		Notes:  []gitlabtest.Note{{ID: 70, Author: 1, Body: "said", Created: at(2), Updated: at(3), Internal: true}, {ID: 71, Author: 2, Body: "changed the description", Created: at(4), Updated: at(4), System: true}},
		States: []gitlabtest.Event{{User: 2, What: "closed", Created: at(8)}}, ClosingChanges: []int{9},
		Marks: []gitlabtest.Event{{User: 2, What: "add", Label: "go", Created: at(2)}, {User: 2, What: "remove", Label: "go", Created: at(3)}}}
	open := *s.Issues[7]
	open.IID, open.State = 8, "opened"
	s.Issues[8] = &open
	s.Changes[9] = &gitlabtest.Change{Issue: *s.Issues[7], Source: "feat", Target: "main", SHA: head, Base: strings.Repeat("c", 40), Draft: true,
		Merged: at(8), MergedBy: 2, Merge: merge, Approved: []gitlabtest.Approval{{By: 1, At: at(2)}}, Commits: []string{head}, HeadSince: at(1), Files: []gitlabtest.File{{Old: "a", New: "b", Diff: "@@ -1 +1 @@\n-x\n+y\n"}, {Old: "big", New: "big", TooLarge: true}}}
	s.Changes[9].IID, s.Changes[9].State = 9, "merged"
	s.ResetOnPush = true
	for _, sha := range []string{head, merge} {
		s.Commits[sha] = gitlabtest.Commit{SHA: sha, AuthorEmail: "ada@example.test", CommitterEmail: "ada@example.test"}
	}
	return s
}

// asked is how each kind is asked for what fullGitLab holds.
var asked = map[string][]string{
	"issues": {"--repo", ciRepo}, "issue-list": {"--repo", ciRepo, "--state", "all"}, "changes": {"--repo", ciRepo, "--state", "all"}, "default-branch": {"--repo", ciRepo},
	"self": {"--repo", ciRepo}, "commit": {"--repo", ciRepo, "--sha", strings.Repeat("b", 40)}, "commit-changes": {"--repo", ciRepo, "--sha", strings.Repeat("b", 40)},
	"trust": {"--issue", ciRepo + "#7"}, "issue": {"--issue", ciRepo + "#7"}, "issue-states": {"--issue", ciRepo + "#7"}, "label-events": {"--issue", ciRepo + "#7"},
	"issue-record": {"--issue", ciRepo + "#7"}, "comments": {"--issue", ciRepo + "#7"}, "comments of a change": {"--change", ciRepo + "#9"},
	"change": {"--change", ciRepo + "#9"}, "change-commits": {"--change", ciRepo + "#9"}, "change-files": {"--change", ciRepo + "#9"}, "reviews": {"--change", ciRepo + "#9"},
	"change-trust": {"--change", ciRepo + "#9"}, "change-record": {"--change", ciRepo + "#9"},
}

// lacks walks the type that a kind answers with beside the answers it gave, and calls miss with each
// field that has no value in any of them.
func lacks(at string, typ reflect.Type, got []any, miss func(field string)) {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	switch typ.Kind() {
	case reflect.Slice:
		var all []any
		for _, v := range got {
			list, _ := v.([]any)
			all = append(all, list...)
		}
		if len(all) == 0 {
			miss(at)
			return
		}
		lacks(at, typ.Elem(), all, miss)
	case reflect.Struct:
		for i := range typ.NumField() {
			f := typ.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				continue
			} else if f.Anonymous && name == "" {
				lacks(at, f.Type, got, miss)
				continue
			}
			var all []any
			for _, v := range got {
				if m, _ := v.(map[string]any); m[name] != nil {
					all = append(all, m[name])
				}
			}
			lacks(at+"."+name, f.Type, all, miss)
		}
	default:
		if !slices.ContainsFunc(got, func(v any) bool { return !reflect.ValueOf(v).IsZero() }) {
			miss(at)
		}
	}
}

// payloads are what the kinds answer with, by the key they stand under.
func payloads() map[string]reflect.Type {
	out := map[string]reflect.Type{"commits": reflect.TypeFor[[]CommitResult]()}
	for _, typ := range []reflect.Type{reflect.TypeFor[ItemResult](), reflect.TypeFor[RepoResult]()} {
		for i := range typ.NumField() {
			name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
			out[name] = typ.Field(i).Type
		}
	}
	for _, name := range []string{"repo", "number", "failed", "incomplete"} { // the address, and what tells that something is missing
		delete(out, name)
	}
	return out
}

// TestGitLabFillsEveryField reads every kind from a GitLab that has something for each field, and
// holds the answer against the type of the envelope. A new kind, and a new field, fail here until
// GitLab's side fills them or gitlabLacks says why it cannot.
func TestGitLabFillsEveryField(t *testing.T) {
	s := fullGitLab(t)
	f := deskkit.OutboundChecked(&deskkit.GitLabForge{Token: "glpat-placeholder", BaseURL: s.API()}, "worker")
	defer stubForges(t, map[string]deskkit.Forge{ciRepo: f}, nil)()
	for kind := range readKinds {
		if asked[kind] == nil {
			t.Errorf("nothing here asks for the kind %q", kind)
		}
	}
	types, seen, excused := payloads(), map[string]bool{}, map[string]bool{}
	for kind, args := range asked {
		var out, errs strings.Builder
		word, _, _ := strings.Cut(kind, " ")
		if code := run(append([]string{word}, args...), &out, &errs); code != deskkit.ExitOK {
			t.Fatalf("%s: exit %d\n%s%s", kind, code, &out, &errs)
		}
		var env struct {
			Items, Repos []map[string]any
			Commits      []any
			Partial      []any
		}
		if err := json.Unmarshal([]byte(out.String()), &env); err != nil || len(env.Partial) > 0 {
			t.Fatalf("%s: %v\n%s", kind, err, &out)
		}
		rows := append(env.Items, env.Repos...)
		if len(env.Commits) > 0 {
			rows = []map[string]any{{"commits": env.Commits}}
		}
		for _, row := range rows {
			if row["failed"] != nil {
				t.Errorf("%s: %v", kind, row["failed"])
			}
			for key, v := range row {
				if typ := types[key]; typ != nil {
					seen[key] = true
					lacks(key, typ, []any{v}, func(field string) {
						for _, name := range []string{field, word + ": " + field} {
							if gitlabLacks[name] != "" {
								excused[name] = true
								return
							}
						}
						t.Errorf("%s answers without %s", kind, field)
					})
				}
			}
		}
	}
	for key := range types {
		if !seen[key] {
			t.Errorf("no kind answered with %q", key)
		}
	}
	for name := range gitlabLacks {
		if !excused[name] {
			t.Errorf("%s is there after all; take it out of gitlabLacks", name)
		}
	}
	if len(s.Unknown) > 0 {
		t.Errorf("the stand-in for GitLab does not know %q", s.Unknown)
	}
}

// TestWhoWroteOnGitLab: the kind of account comes from the account's own record and from nowhere else,
// and one that is not known is left out.
func TestWhoWroteOnGitLab(t *testing.T) {
	s := gitlabtest.New(t, ciRepo)
	s.Tokens["glpat-placeholder"] = 1
	s.Users = []gitlabtest.User{{ID: 1, Username: "service", Bot: true}, {ID: 2, Username: "ada"}, {ID: 3, Username: "ada[bot]"}, {ID: 4, Username: "verifier_bot", Unread: true},
		{ID: 5, Username: "old", Mute: true}, {ID: 6, Username: "ghost"}}
	posted := time.Date(2030, 1, 2, 3, 4, 5, 100_000_000, time.UTC)
	want := map[string]string{"service": "Bot", "ada": "User", "ada[bot]": "User", "verifier_bot": "", "old": "", "ghost": ""}
	for _, change := range []bool{false, true} {
		kind := map[bool]string{false: "--issue", true: "--change"}[change]
		s.Issues[7], s.Changes[7] = &gitlabtest.Issue{IID: 7, State: "opened"}, &gitlabtest.Change{Issue: gitlabtest.Issue{IID: 7, State: "opened"}}
		clear(s.Lookups)
		for range 2 {
			for _, u := range s.Users {
				s.Say(change, 7, u.ID, "text", posted)
			}
		}
		notes := s.Issues[7].Notes
		if change {
			notes = s.Changes[7].Notes
		}
		notes[1].Updated = posted.Add(time.Millisecond)
		notes[2].Internal = true
		f := deskkit.OutboundChecked(&deskkit.GitLabForge{Token: "glpat-placeholder", BaseURL: s.API()}, "worker")
		restore := stubForges(t, map[string]deskkit.Forge{ciRepo: f}, nil)
		var out, errs strings.Builder
		code := run([]string{"comments", kind, ciRepo + "#7"}, &out, &errs)
		restore()
		var env ItemEnvelope
		if err := json.Unmarshal([]byte(out.String()), &env); err != nil || code != deskkit.ExitOK || len(env.Items) != 1 || len(*env.Items[0].Comments) != 12 {
			t.Fatalf("%s: exit %d, %v\n%s%s", kind, code, err, &out, &errs)
		}
		for i, c := range *env.Items[0].Comments {
			if c.AuthorType != want[c.AuthorLogin] {
				t.Errorf("%s: %s is a %q, want %q", kind, c.AuthorLogin, c.AuthorType, want[c.AuthorLogin])
			}
			if c.Internal != (i == 2) || (c.CreatedAt != c.UpdatedAt) != (i == 1) {
				t.Errorf("%s: comment %d is %+v", kind, i, c)
			}
		}
		for id, n := range s.Lookups {
			if n != 1 {
				t.Errorf("%s: the account %d was asked for %d times", kind, id, n)
			}
		}
	}
}
