package adapters_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"testing"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/forgeread/adapters"
	ghadapter "github.com/medici-finance/assay/forgeread/adapters/github"
	gladapter "github.com/medici-finance/assay/forgeread/adapters/gitlab"
)

type observed struct {
	Pages   []json.RawMessage `json:"pages"`
	Status  int               `json:"status"`
	Endless bool              `json:"endless"`
}

// fixtureAccess serves the shared fake-provider observations (testdata/parity) and records every
// request. The pages of a repository are one list, and its first answer is cut off where its first page
// ends, with the word that more follows.
type fixtureAccess struct {
	repos    map[string]observed
	requests []string
	cut      map[string]bool
}

func (f *fixtureAccess) GetPage(_ context.Context, repo, rel string, q url.Values) (adapters.Page, error) {
	f.requests = append(f.requests, repo+"/"+rel+"?"+q.Encode())
	o, ok := f.repos[repo]
	if !ok {
		return adapters.Page{}, fmt.Errorf("404 %s", repo)
	}
	if o.Status != 0 {
		return adapters.Page{}, fmt.Errorf("provider answered HTTP %d", o.Status)
	}
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 || per < 1 {
		return adapters.Page{}, fmt.Errorf("unexpected page %d of %d", page, per)
	}
	if o.Endless {
		rows := []any{}
		for n := (page - 1) * per; n < page*per; n++ {
			rows = append(rows, map[string]int{"number": 1_000_000 - n, "iid": 1_000_000 - n})
		}
		body, err := json.Marshal(rows)
		return adapters.Page{Body: body, More: true}, err
	}
	var all []json.RawMessage
	first := 0
	for i, raw := range o.Pages {
		var rows []json.RawMessage
		if err := json.Unmarshal(raw, &rows); err != nil {
			return adapters.Page{}, err
		}
		if all = append(all, rows...); i == 0 {
			first = len(all)
		}
	}
	from, to := min((page-1)*per, len(all)), min(page*per, len(all))
	if !f.cut[repo] {
		to = min(to, first)
	}
	if f.cut == nil {
		f.cut = map[string]bool{}
	}
	f.cut[repo] = true
	body, err := json.Marshal(append([]json.RawMessage{}, all[from:to]...))
	return adapters.Page{Body: body, More: to < len(all)}, err
}

func loadFixtures(t *testing.T) (map[string]map[string]observed, map[string]struct {
	Issues      map[string][]forgeread.Issue `json:"issues"`
	Unavailable map[string]string            `json:"unavailable"`
}, []string) {
	t.Helper()
	raw, err := os.ReadFile("../testdata/parity/observations.json")
	if err != nil {
		t.Fatal(err)
	}
	var obs map[string]map[string]observed
	if err := json.Unmarshal(raw, &obs); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile("../testdata/parity/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var exp struct {
		Repos []string `json:"repos"`
		GH    struct {
			Issues      map[string][]forgeread.Issue `json:"issues"`
			Unavailable map[string]string            `json:"unavailable"`
		} `json:"github"`
		GL struct {
			Issues      map[string][]forgeread.Issue `json:"issues"`
			Unavailable map[string]string            `json:"unavailable"`
		} `json:"gitlab"`
	}
	if err := json.Unmarshal(raw, &exp); err != nil {
		t.Fatal(err)
	}
	type E = struct {
		Issues      map[string][]forgeread.Issue `json:"issues"`
		Unavailable map[string]string            `json:"unavailable"`
	}
	return obs, map[string]E{"github": exp.GH, "gitlab": exp.GL}, exp.Repos
}

// TestAdaptersMatchSharedObservations runs each adapter over the shared fake-provider observations
// and compares with the recorded expectation the CLI and statusgen paths are held to as well.
// regression: #2395
func TestAdaptersMatchSharedObservations(t *testing.T) {
	obs, exp, repos := loadFixtures(t)
	for provider, read := range map[string]func(adapters.Access) func(context.Context, string) ([]forgeread.Issue, error){
		"github": func(a adapters.Access) func(context.Context, string) ([]forgeread.Issue, error) {
			return ghadapter.New(a, nil).OpenIssues
		},
		"gitlab": func(a adapters.Access) func(context.Context, string) ([]forgeread.Issue, error) {
			return gladapter.New(a, nil).OpenIssues
		},
	} {
		t.Run(provider, func(t *testing.T) {
			acc := &fixtureAccess{repos: obs[provider]}
			fetch := read(acc)
			for _, repo := range repos {
				got, err := fetch(context.Background(), repo)
				if want, ok := exp[provider].Issues[repo]; ok {
					if err != nil {
						t.Fatalf("%s: %v", repo, err)
					}
					if !reflect.DeepEqual(strip(got), strip(want)) {
						t.Errorf("%s:\n got %+v\nwant %+v", repo, got, want)
					}
					continue
				}
				class := exp[provider].Unavailable[repo]
				if err == nil {
					t.Fatalf("%s: read %d issues, want unavailable (%s)", repo, len(got), class)
				}
				if got != nil {
					t.Errorf("%s: a failed read must return NO list, got %+v", repo, got)
				}
				if (class == "truncated") != adapters.IsTruncated(err) {
					t.Errorf("%s: err = %v, truncated=%v want class %s", repo, err, adapters.IsTruncated(err), class)
				}
			}
		})
	}
}

// strip drops the Go-API-only fields so wire expectations compare.
func strip(in []forgeread.Issue) []forgeread.Issue {
	out := make([]forgeread.Issue, len(in))
	for i, is := range in {
		is.UpdatedAt = ""
		if len(is.Labels) == 0 {
			is.Labels = nil
		}
		out[i] = is
	}
	return out
}

// A full page with no word of more must not END the walk, and neither must a short page that has it (a
// page shortened under load looks the same from the other side).
// regression: #2395
func TestGitHubWalkContinuesOnEitherSignal(t *testing.T) {
	for name, l := range map[string]*movingList{
		"a full page without the word": {open: newestFirst(102), silent: true},
		"a short page with it":         {open: newestFirst(102), cutAt: 1},
	} {
		got, err := ghadapter.New(l, nil).OpenIssues(context.Background(), "o/r")
		if err != nil {
			t.Fatal(err)
		}
		if why := lost(got, newestFirst(102)); why != "" || l.asked > 3 {
			t.Fatalf("%s: got %d issues in %d requests, want 102 in at most 3: %s", name, len(got), l.asked, why)
		}
	}
}

type sequenceAccess struct {
	pages []adapters.Page
	calls int
}

func (s *sequenceAccess) GetPage(_ context.Context, _, _ string, q url.Values) (adapters.Page, error) {
	page, err := strconv.Atoi(q.Get("page"))
	if err != nil || page < 1 || page > len(s.pages) {
		return adapters.Page{}, errors.New("walked past the end")
	}
	s.calls++
	return s.pages[page-1], nil
}

func TestSkipPolicyIsInjectedNotBuiltIn(t *testing.T) {
	body := []byte(`[{"number":1,"title":"keep","user":{"login":"u","id":1}},{"number":2,"title":"drop me","user":{"login":"bot","id":2}}]`)
	skip := func(title, login string) bool { return login == "bot" }
	got, err := ghadapter.New(&sequenceAccess{pages: []adapters.Page{{Body: body}}}, skip).OpenIssues(context.Background(), "o/r")
	if err != nil || len(got) != 1 || got[0].Number != 1 {
		t.Fatalf("skip hook: %+v %v", got, err)
	}
	got, err = ghadapter.New(&sequenceAccess{pages: []adapters.Page{{Body: body}}}, nil).OpenIssues(context.Background(), "o/r")
	if err != nil || len(got) != 2 {
		t.Fatalf("no skip hook must list everything: %+v %v", got, err)
	}
}

func TestMalformedPageIsAnErrorNotAnEmptyList(t *testing.T) {
	for name, fn := range map[string]func(adapters.Access) error{
		"github": func(a adapters.Access) error {
			_, err := ghadapter.New(a, nil).OpenIssues(context.Background(), "o/r")
			return err
		},
		"gitlab": func(a adapters.Access) error {
			_, err := gladapter.New(a, nil).OpenIssues(context.Background(), "o/r")
			return err
		},
	} {
		if err := fn(&sequenceAccess{pages: []adapters.Page{{Body: []byte(`{"message":"oops"}`)}}}); err == nil {
			t.Errorf("%s: a page that is not a list came back as an empty listing", name)
		}
	}
}
