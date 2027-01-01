package deskkit

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

func TestWhereAListEnds(t *testing.T) {
	for name, c := range map[string]struct {
		next, total string // "-" is no header
		before      int64
		n           int
		last, bad   bool
	}{
		"another page":                {next: "2", total: "130", n: 100},
		"the end is said":             {next: "", total: "100", n: 100, last: true},
		"the end is said, no total":   {next: "", total: "-", n: 100, last: true},
		"a short page and no word":    {next: "-", total: "-", n: 3, last: true},
		"a full page and no word":     {next: "-", total: "-", n: 100, bad: true},
		"the total says more":         {next: "", total: "130", n: 100, bad: true},
		"a short page, a total above": {next: "-", total: "4", n: 3, bad: true},
		"the total of all pages":      {next: "", total: "130", before: 100, n: 30, last: true},
		"nothing":                     {next: "", total: "0", last: true},
	} {
		h := http.Header{}
		r := &gitlab.Response{Response: &http.Response{Header: h}}
		if c.next != "-" {
			h.Set("X-Next-Page", c.next)
			r.NextPage, _ = strconv.ParseInt(c.next, 10, 64)
		}
		r.TotalItems, _ = strconv.ParseInt(c.total, 10, 64)
		last, err := (&listRead{got: c.before}).ends(r, c.n, 100)
		if last != c.last || (err != nil) != c.bad || err != nil && ExitCodeOf(err) != ExitUnverifiable {
			t.Errorf("%s: %v, %v", name, last, err)
		}
	}
	if _, err := new(listRead).ends(nil, 0, 100); err == nil {
		t.Error("a page without headers")
	}
}

// Every list that a decision rests on asks that question: none gives a cut-short one for the whole.
func TestListsAreReadToTheirEnd(t *testing.T) {
	sha := strings.Repeat("a", 40)
	entry := map[string]any{"id": 7, "iid": 1, "name": "x", "notes": []any{}, "new_path": "f", "state": "opened", "action": "add", "label": map[string]any{"name": "x"}}
	full := make([]any, 100)
	for i := range full {
		one := maps.Clone(entry)
		one["iid"] = i + 1
		full[i] = one
	}
	commit := map[string]any{"id": sha}
	commits := make([]any, 100)
	for i := range commits {
		commits[i] = commit
	}
	number := map[string]any{"id": 5}
	repo := ForgeRepo{Owner: "example-org", Name: "alpha"}
	for name, ask := range map[string]func(f *GitLabForge) (whole bool, err error){
		"commits of a change": func(f *GitLabForge) (bool, error) {
			c, err := f.ListChangeCommits(repo, 3)
			return c != nil && c.Complete, err
		},
		"files":  func(f *GitLabForge) (bool, error) { _, err := f.ListChangedFiles(repo, 3); return err == nil, nil },
		"labels": func(f *GitLabForge) (bool, error) { _, err := f.ListLabels(repo); return err == nil, nil },
		"changes": func(f *GitLabForge) (bool, error) {
			l, err := f.ListChanges(repo, ChangeStates{Merged: true})
			return l != nil && !l.Incomplete, err
		},
		"merge hold": func(f *GitLabForge) (bool, error) { _, err := f.ReadMergeHold(repo, 3); return err == nil, nil },
		"label events": func(f *GitLabForge) (bool, error) {
			_, whole, err := f.labelEventsWalk(repo, 3, true, false)
			return whole, err
		},
		"changes behind a commit": func(f *GitLabForge) (bool, error) {
			got, err := f.ListCommitChanges(repo, sha)
			return err == nil && len(got) == 100, nil
		},
		"open issues": func(f *GitLabForge) (bool, error) { _, err := f.ListOpenIssues(repo); return err == nil, nil },
		"threads": func(f *GitLabForge) (bool, error) {
			l, err := f.listReviewThreads(repo, 3)
			return l.Complete, err
		},
	} {
		for total, want := range map[string]bool{"": false, "130": false, "100": true} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if total != "" { // otherwise neither a next page nor a total is said
					w.Header().Set("X-Next-Page", "")
					w.Header().Set("X-Total", total)
				}
				answer := any(full)
				switch {
				case r.URL.Query().Get("per_page") == "":
					answer = number
				case strings.HasSuffix(r.URL.Path, "/commits"), strings.HasSuffix(r.URL.Path, "/discussions"):
					answer = commits
				}
				_ = json.NewEncoder(w).Encode(answer)
			}))
			whole, err := ask(&GitLabForge{Token: "t", BaseURL: srv.URL})
			srv.Close()
			if err != nil || whole != want {
				t.Errorf("%s, total %q: whole %v, %v", name, total, whole, err)
			}
		}
	}
}

func TestAFullPageIsNotTheEndOnGitHub(t *testing.T) {
	link := http.Header{"Link": {`<https://example.invalid/?page=2>; rel="next"`}}
	for _, c := range []struct {
		h    http.Header
		n    int
		more bool
	}{{nil, 3, false}, {nil, 100, true}, {link, 3, true}, {link, 100, true}} {
		if got := goesOn(c.h, c.n, 100); got != c.more {
			t.Errorf("%v with %d: %v", c.h, c.n, got)
		}
	}
}

// A forge that always names one more page: a reader that stops at its bound has not read the list.
func TestAReaderStopsAtItsBound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Has("per_page") {
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
			w.Header().Set("Link", `<https://example.invalid/?page=2>; rel="next"`)
		}
		_, _ = w.Write([]byte(`[{"id":7,"name":"x","filename":"f","new_path":"f","number":3,"iid":3}]`))
	}))
	defer srv.Close()
	repo, sha := ForgeRepo{Owner: "example-org", Name: "alpha"}, strings.Repeat("a", 40)
	for name, f := range map[string]Forge{"GitLab": &GitLabForge{Token: "t", BaseURL: srv.URL}, "GitHub": &GitHubForge{Token: "t", BaseURL: srv.URL}} {
		if got, err := f.ListLabels(repo); ExitCodeOf(err) != ExitUnverifiable {
			t.Errorf("labels on %s: %d of them, %v", name, len(got), err)
		}
		if got, err := f.ListChangedFiles(repo, 3); ExitCodeOf(err) != ExitUnverifiable {
			t.Errorf("files on %s: %d of them, %v", name, len(got), err)
		}
		if got, err := f.ListCommitChanges(repo, sha); ExitCodeOf(err) != ExitUnverifiable {
			t.Errorf("changes behind a commit on %s: %d of them, %v", name, len(got), err)
		}
		if got, err := f.OpenChangeForBranch(repo, "b"); ExitCodeOf(err) != ExitUnverifiable {
			t.Errorf("the only open change of a branch on %s: %+v, %v", name, got, err)
		}
	}
}

// The gate that is approved must be the only one of its name, and that is not known from half a list.
func TestAGateIsNotPickedFromHalfAList(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "alpha"}
	for _, shape := range []GateShape{GateShapeManualJob, GateShapeEnvironment} {
		for next, approved := range map[string]bool{"": true, "2": false} {
			posts := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPost {
					posts++
					_, _ = w.Write([]byte(`{}`))
					return
				}
				w.Header().Set("X-Next-Page", next)
				_, _ = w.Write([]byte(`[{"id":7,"name":"deploy","status":"manual","environment":{"name":"deploy"},"deployable":{"pipeline":{"id":501}}}]`))
			}))
			err := (&GitLabForge{Token: "t", BaseURL: srv.URL}).ApproveGate(repo, RunRef{ID: "501"}, ApproveGateInput{Gate: "deploy", Shape: shape})
			srv.Close()
			if (err == nil) != approved || (posts == 1) != approved {
				t.Errorf("%s, next page %q: %d writes, %v", shape, next, posts, err)
			}
		}
	}
}

func TestASearchSaysWhatItLeftOut(t *testing.T) {
	for answer, cut := range map[string]bool{
		`{"total_count":1,"items":[{"number":3}]}`:                           false,
		`{"total_count":2,"items":[{"number":3}]}`:                           true,
		`{"total_count":1,"incomplete_results":true,"items":[{"number":3}]}`: true,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(answer)) }))
		got, err := (&GitHubForge{Token: "t", BaseURL: srv.URL}).SearchOpenChanges("example-org")
		srv.Close()
		if err != nil || got.TruncatedAtCap != cut {
			t.Errorf("%s: %+v, %v", answer, got, err)
		}
	}
}

// A change that is updated during the read moves to the first page, which was read before. What shows
// it is another change that comes twice.
func TestAChangeThatMovesDuringTheRead(t *testing.T) {
	twice := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		first, n := 1, 100
		w.Header().Set("X-Next-Page", "2")
		if r.URL.Query().Get("page") == "2" {
			first, n = 101, 3
			w.Header().Set("X-Next-Page", "")
			if twice {
				first = 100
			}
		}
		list := make([]map[string]any, n)
		for i := range list {
			// The one that comes twice is closed, and the reader did not ask for closed ones.
			list[i] = map[string]any{"iid": first + i, "state": map[bool]string{true: "closed", false: "merged"}[first+i == 100]}
		}
		_ = json.NewEncoder(w).Encode(list)
	}))
	defer srv.Close()
	f, repo := &GitLabForge{Token: "t", BaseURL: srv.URL}, ForgeRepo{Owner: "example-org", Name: "alpha"}
	for _, twice = range []bool{false, true} {
		l, err := f.ListChanges(repo, OpenAndMerged())
		if err != nil || l.Incomplete != twice || len(l.Changes) != map[bool]int{false: 102, true: 101}[twice] {
			t.Errorf("twice %v: %+v, %v", twice, l, err)
		}
		if _, err := f.ListChanges(repo, ChangeStates{Merged: true, HeadRef: "feat/x"}); (err != nil) != twice {
			t.Errorf("one branch, twice %v: %v", twice, err)
		}
	}
}
