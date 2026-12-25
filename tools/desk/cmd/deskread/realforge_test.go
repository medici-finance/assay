package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

var (
	realRepo  = flag.String("real-forge", "", "owner/name on github.com: compare shared with single reads there, with the installation token in GH_TOKEN")
	realItems = flag.String("real-items", "", "numbers to read beside the newest ones, separated by commas")
	realCount = flag.Int("real-count", 30, "how many of the newest issues and changes to read; each costs about four requests")
)

// differences names every place at which two answers differ. A value is shown only where it cannot
// be somebody's text.
func differences(at string, a, b any) (out []string) {
	switch x := a.(type) {
	case map[string]any:
		if y, ok := b.(map[string]any); ok {
			keys := maps.Clone(x)
			maps.Copy(keys, y)
			for _, k := range slices.Sorted(maps.Keys(keys)) {
				out = append(out, differences(at+"."+k, x[k], y[k])...)
			}
			return out
		}
	case []any:
		if y, ok := b.([]any); ok {
			if len(x) != len(y) {
				return []string{fmt.Sprintf("%s: %d entries and %d", at, len(x), len(y))}
			}
			for i := range x {
				out = append(out, differences(fmt.Sprintf("%s[%d]", at, i), x[i], y[i])...)
			}
			return out
		}
	}
	if fmt.Sprint(a) == fmt.Sprint(b) {
		return nil
	}
	field := at[strings.LastIndexByte(at, '.')+1:]
	if slices.Contains([]string{"body", "title", "labels"}, strings.SplitN(field, "[", 2)[0]) {
		return []string{at + ": the text differs"}
	}
	return []string{fmt.Sprintf("%s: %v and %v", at, a, b)}
}

// loose is v as plain JSON values, with every digit of its numbers.
func loose(v any) (out any) {
	raw, _ := json.Marshal(v)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	_ = dec.Decode(&out)
	return out
}

func TestDifferencesShowNoText(t *testing.T) {
	read := func(s string) any { return loose(json.RawMessage(s)) }
	a := read(`{"n":1,"c":[{"id":4000000000,"body":"secret one"},{"id":2}],"labels":["private"],"same":"x"}`)
	b := read(`{"n":1,"c":[{"id":4000000001,"body":"secret two"},{"id":2}],"labels":["other"],"same":"x","more":null}`)
	got := strings.Join(differences("", a, b), "\n")
	if want := ".c[0].body: the text differs\n.c[0].id: 4000000000 and 4000000001\n.labels[0]: the text differs"; got != want {
		t.Errorf("got\n%s", got)
	}
}

// Run it once after a change of the shared reads:
//
//	GH_TOKEN=<installation token> go test ./cmd/deskread -run TestRealForge -v -real-forge owner/name
//
// It only reads. It prints where the answers differ, and which of the odd cases it did not meet; give
// it numbers for those with -real-items.
func TestRealForge(t *testing.T) {
	if *realRepo == "" {
		t.Skip("no -real-forge")
	}
	var more []int
	for _, w := range strings.FieldsFunc(*realItems, func(r rune) bool { return r == ',' }) {
		n, err := strconv.Atoi(w)
		if err != nil {
			t.Fatal(err)
		}
		more = append(more, n)
	}
	t.Setenv(deskkit.EnvRepoForges, *realRepo+"=github")
	deskkit.SetToolClass(deskkit.ClassCI)
	t.Cleanup(func() { deskkit.SetToolClass(deskkit.ClassWrite) })
	deskkit.ReloadConfig()
	sum, wrong, unmet := compareReads(t, deskkit.GitHubAPIBase, *realRepo, os.Getenv("GH_TOKEN"), *realCount, more)
	t.Log(strings.Join(sum, "\n"))
	for _, w := range wrong {
		t.Error(w)
	}
	for _, w := range unmet {
		t.Errorf("not compared yet: %s; name an item that has one with -real-items", w)
	}
}

func TestCompareReads(t *testing.T) {
	const copilot = "a review by Copilot"
	for name, tc := range map[string]struct {
		after func(obj)
		wrong string
	}{
		"the same": {},
		"a shared answer is off": {func(a obj) {
			if data, _ := a["data"].(obj); data == nil {
				return
			} else if repo, _ := data["repository"].(obj); repo["a1"] != nil {
				repo["a1"].(obj)["title"] = "secret"
			}
		}, "title: the text differs"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newFakeHub(t)
			oddItems(h)
			h.after = tc.after
			ciSetup(t, &recSrv{Server: h.Server})
			_, wrong, unmet := compareReads(t, h.URL, ciRepo, ciTestToken, 30, []int{101, 201})
			if (tc.wrong == "") != (len(wrong) == 0) || !slices.Equal(unmet, []string{copilot}) {
				t.Errorf("wrong %q, unmet %q", wrong, unmet)
			}
			for _, w := range wrong {
				if !strings.Contains(w, tc.wrong) || strings.Contains(w, "secret") {
					t.Error(w)
				}
			}
		})
	}
}

// compareReads reads the newest items, and more, in both ways.
func compareReads(t *testing.T, api, repo, token string, count int, more []int) (sum, wrong, unmet []string) {
	t.Helper()
	ci := &ciTransport{repository: repo, token: token}
	f, fr, err := ciForgeFor(repo, ci)
	if err != nil {
		t.Fatal(err)
	}
	issues, err := f.ListIssues(fr, deskkit.IssueListQuery{State: deskkit.IssueStateAll})
	if err != nil {
		t.Fatal(err)
	}
	changes, err := f.ListChanges(fr, deskkit.ChangeStates{Open: true, Merged: true, Closed: true})
	if err != nil {
		t.Fatal(err)
	}
	nums := map[string][]int{}
	for _, i := range issues.Issues {
		nums["--issue"] = append(nums["--issue"], i.Number)
	}
	for _, c := range changes.Changes {
		nums["--change"] = append(nums["--change"], c.Number)
	}
	for flag, all := range nums {
		slices.Sort(all)
		slices.Reverse(all)
		nums[flag] = all[:min(count, len(all))]
	}
	for _, n := range more {
		flag := "--issue"
		if _, err := f.GetPullRequest(fr, n); err == nil {
			flag = "--change"
		}
		nums[flag] = append(nums[flag], n)
	}

	met := map[string]bool{"a comment number above 2^31": false, "a review by Copilot": false, "a deleted account": false, "an edited comment": false, "a merge commit": false}
	read := func(kind, flag string, ns ...int) (map[int]any, map[int]string) {
		o := readOpts{target: map[string]deskkit.TargetKind{"--issue": deskkit.TargetIssue, "--change": deskkit.TargetChange}[flag], maxParallel: 4, ciT: ci}
		for _, n := range ns {
			o.items = append(o.items, issueTarget{Repo: repo, Number: n})
		}
		env := readItems(kind, o)
		got, lost := map[int]any{}, map[int]string{}
		for _, it := range env.Items {
			got[it.Number] = loose(it)
			seen(met, it)
		}
		for _, p := range env.Partial {
			lost[p.Number] = p.Reason
		}
		return got, lost
	}
	for name, r := range itemRoutes() {
		ns := slices.Compact(slices.Sorted(slices.Values(nums[r[1]])))
		shared, lost := read(r[0], r[1], ns...)
		for _, n := range ns {
			single, gone := read(r[0], r[1], n)
			if (gone[n] == "") != (lost[n] == "") {
				wrong = append(wrong, fmt.Sprintf("%s #%d: shared %q, single %q", name, n, lost[n], gone[n]))
				continue
			}
			found := differences("", shared[n], single[n])
			if r[0] == "comments" && gone[n] == "" {
				for _, d := range differences(".comments", restComments(t, api, repo, token, n), firstComments(single[n])) {
					found = append(found, d+" (REST and here)")
				}
			}
			for _, d := range found {
				wrong = append(wrong, fmt.Sprintf("%s #%d%s", name, n, d))
			}
		}
		sum = append(sum, fmt.Sprintf("%s: %d items compared, %d of them not readable in either way", name, len(ns), len(lost)))
	}
	for what, ok := range met {
		if !ok {
			unmet = append(unmet, what)
		}
	}
	slices.Sort(unmet)
	return sum, wrong, unmet
}

func seen(met map[string]bool, it ItemResult) {
	mark := func(what string, is bool) { met[what] = met[what] || is }
	deleted := func(login string) { mark("a deleted account", login == "" || login == "ghost") }
	if it.Comments != nil {
		for _, c := range *it.Comments {
			mark("a comment number above 2^31", c.DatabaseID > 1<<31)
			deleted(c.AuthorLogin)
		}
	}
	if it.Reviews != nil {
		for _, r := range *it.Reviews {
			mark("a review by Copilot", strings.Contains(strings.ToLower(r.AuthorLogin), "copilot"))
			deleted(r.AuthorLogin)
		}
	}
	if it.Trust != nil {
		for _, e := range it.Trust.Events {
			mark("an edited comment", e.EditedAt != "")
			deleted(e.AuthorLogin)
		}
	}
	mark("a merge commit", it.Change != nil && it.Change.MergeCommitSHA != "")
}

// restComments asks the other interface for the first hundred comments: a number that does not fit
// into the field that GraphQL gives it shows only there.
func restComments(t *testing.T, api, repo, token string, n int) any {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/repos/%s/issues/%d/comments?per_page=100", api, repo, n), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("#%d: HTTP %d, %v", n, res.StatusCode, err)
	}
	var in []struct {
		ID        int64
		UpdatedAt string `json:"updated_at"`
		User      *struct{ ID int64 }
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	out := []any{}
	for _, c := range in {
		one := map[string]any{"databaseId": c.ID, "updatedAt": c.UpdatedAt}
		if c.User != nil && c.User.ID != 10137 { // that one stands for every deleted account
			one["authorId"] = c.User.ID
		}
		out = append(out, one)
	}
	return loose(out)
}

func firstComments(item any) any {
	all, _ := item.(map[string]any)["comments"].([]any)
	out := []any{}
	for _, c := range all[:min(100, len(all))] {
		one := map[string]any{}
		for _, k := range []string{"databaseId", "updatedAt", "authorId"} {
			if v, ok := c.(map[string]any)[k]; ok {
				one[k] = v
			}
		}
		out = append(out, one)
	}
	return out
}
