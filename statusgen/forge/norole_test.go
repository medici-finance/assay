package forge

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// roleless answers as deskread does in a session that names no role: no request, and the reason for
// every item. why makes the reason of a repository.
func roleless(asked *[]string, why func(repo string) string) func(context.Context, string, ...string) ([]byte, error) {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		*asked = append(*asked, strings.Join(args, " "))
		var partial []string
		for i, a := range args[:len(args)-1] {
			repo, n, _ := strings.Cut(args[i+1], "#")
			switch a {
			case "--issue", "--change":
				partial = append(partial, fmt.Sprintf(`{"repo":%q,"number":%s,"reason":%q}`, repo, n, why(repo)))
			case "--sha":
				partial = append(partial, fmt.Sprintf(`{"repo":%q,"sha":%q,"reason":%q}`, args[slices.Index(args, "--repo")+1], repo, why(args[slices.Index(args, "--repo")+1])))
			}
		}
		if partial == nil {
			repo := args[slices.Index(args, "--repo")+1]
			partial = []string{fmt.Sprintf(`{"repo":%q,"reason":%q}`, repo, why(repo))}
		}
		return []byte(`{"schema":1,"repos":[],"partial":[` + strings.Join(partial, ",") + `]}`), nil
	}
}

// Without a role to read as, every read says the same and none is tried. One program that says so is enough.
func TestAReadWithoutARoleIsAskedOnce(t *testing.T) {
	none := func(repo string) string {
		return "could-not-check: " + noRole + repo + " — the read path authenticates as a minted App token: DESK_LOOP is not set"
	}
	need := Need{Repo: "acme/app", OpenAll: true, Merged: true, OpenPRs: true, Labelled: true, Issues: []int{7, 8}, PRs: []int{9}, Commits: []string{strings.Repeat("a", 40)},
		Cards: []string{"x/1"}, History: true, Others: map[string][]int{"other/place": {3}}}
	var once, each []string
	need.Run = roleless(&once, none)
	got := Load(context.Background(), need)
	// The same reason in words that nobody knows is heard from every read.
	need.Run = roleless(&each, func(repo string) string { return strings.Replace(none(repo), "cannot resolve", "can not resolve", 1) })
	want := Load(context.Background(), need)
	for area, why := range want.Missing {
		want.Missing[area] = strings.Replace(why, "can not resolve", "cannot resolve", 1)
	}
	for _, o := range want.Elsewhere {
		for area, why := range o.Missing {
			o.Missing[area] = strings.Replace(why, "can not resolve", "cannot resolve", 1)
		}
	}
	for i, why := range want.Down {
		want.Down[i] = strings.Replace(why, "can not resolve", "cannot resolve", 1)
	}
	got.Used, want.Used = "", "" // the answers here do not say what they took
	if !reflect.DeepEqual(got, want) {
		t.Errorf("asked once  %+v\nasked each %+v", got, want)
	}
	own := slices.DeleteFunc(slices.Clone(once), func(a string) bool { return strings.Contains(a, "other/place") })
	if len(own) != 1 || len(each) < 10 {
		t.Errorf("asked %d times and %d: %q", len(own), len(each), own)
	}
}

// Any other failure, and an answer that names no role for one item only, says nothing about the next read.
func TestOnlyAMissingRoleIsSettled(t *testing.T) {
	for name, why := range map[string]string{"an outage": "HTTP 502", "a token that was not made": "could-not-check: cannot mint a token", "another repository": noRole + "other/place — no"} {
		var asked []string
		Load(context.Background(), Need{Repo: "acme/app", OpenAll: true, Merged: true, Run: roleless(&asked, func(string) string { return why })})
		if len(asked) != 2 {
			t.Errorf("%s: asked %q", name, asked)
		}
	}
	n := &refusal{}
	n.heard("acme/app", []byte(`{"items":[{"number":7}],"partial":[{"repo":"acme/app","number":8,"reason":"`+noRole+`acme/app — no"}]}`))
	if n.why != "" {
		t.Errorf("one item was read, and still %q", n.why)
	}
}

// One pull request is read whole in one go, and by its kinds only where that did not work out.
func TestOnePullRequestIsReadInOneGo(t *testing.T) {
	const whole = `"change":{"state":"closed","headSha":"h9","body":"x"},"comments":[],"reviews":[],"trust":{"bodyHistoryKnown":true}`
	single := map[string]string{"change": answers["change"], "comments--change": answers["comments--change"], "reviews": answers["reviews"], "change-trust": answers["change-trust"]}
	for name, c := range map[string]struct {
		record string
		want   []string
	}{
		"it is whole":        {`{"schema":1,"items":[{"repo":"acme/app","number":9,` + whole + `}]}`, []string{"change-record"}},
		"it is not there":    {`{"schema":1,"items":[],"partial":[{"repo":"acme/app","number":9,"reason":"no such number"}]}`, []string{"change-record", "change", "comments", "reviews", "change-trust"}},
		"a kind failed":      {`{"schema":1,"items":[{"repo":"acme/app","number":9,` + whole + `,"failed":{"reviews":"HTTP 502"}}]}`, []string{"change-record", "change", "comments", "reviews", "change-trust"}},
		"an older read verb": {"", []string{"change-record", "change", "comments", "reviews", "change-trust"}},
	} {
		var asked []string
		all := map[string]string{}
		for k, v := range single {
			all[k] = v
		}
		if c.record != "" {
			all["change-record"] = c.record
		}
		f := Load(context.Background(), Need{Repo: "acme/app", PRs: []int{9}, Run: fake(&asked, all)})
		var kinds []string
		for _, a := range asked {
			kinds = append(kinds, strings.Fields(a)[1])
		}
		if !slices.Equal(kinds, c.want) || (f.PRs[9] == nil || !f.PRs[9].BodyRead) {
			t.Errorf("%s: asked %q, down %q, missing %v", name, kinds, f.Down, f.Missing)
		}
	}
	// A number that may be an issue is asked for by its kinds, which tell the two apart.
	var asked []string
	Load(context.Background(), Need{Repo: "acme/app", Issues: []int{9}, PRs: []int{9}, Run: fake(&asked, single)})
	if slices.ContainsFunc(asked, func(a string) bool { return strings.Contains(a, "-record") }) {
		t.Errorf("asked %q", asked)
	}
}
