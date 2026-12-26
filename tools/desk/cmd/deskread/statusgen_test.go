package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func (f *recForge) ListOpenIssues(repo deskkit.ForgeRepo) ([]deskkit.IssueSummary, error) {
	f.rec(recCall{Op: "ListOpenIssues", Repo: repo.Slug()})
	return []deskkit.IssueSummary{{Number: 7, Title: "open one", CreatedAt: "2026-09-03T00:00:00Z"}}, nil
}

// TestStatusgenAsksInWordsThisToolKnows puts every read of statusgen/forge through this tool's own
// parser and reads, with every switch of Need on. A stub in statusgen answers whatever it is asked;
// only this shows that the kinds, flags and states exist and that the answers are understood.
func TestStatusgenAsksInWordsThisToolKnows(t *testing.T) {
	stubRec(t)
	need := forge.Need{Repo: "example-org/alpha", Issues: []int{7, 17}, PRs: []int{9, 10}, Cards: []string{"one"},
		Names: func(string) bool { return true }}
	switches := 0
	for f := reflect.ValueOf(&need).Elem(); switches < f.NumField(); switches++ {
		if s := f.Field(switches); s.Kind() == reflect.Bool {
			s.SetBool(true)
		}
	}
	need.Workflow = false // the test runs outside a job, where the token is refused
	asked := map[string]bool{}
	records := false // an older read verb refuses them, and then every kind is asked for by itself
	need.Run = func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name == "deskgit" {
			return []byte(`{"schema":1,"kind":"heads","repo":"example-org/alpha","complete":true,"heads":[]}`), nil
		}
		if strings.HasSuffix(args[0], "-record") && !records {
			return nil, errors.New("refused")
		}
		asked[args[0]] = true
		out, code, errs := rawOut(args...)
		if name != "deskread" || code != deskkit.ExitOK {
			t.Errorf("%s %s: exit %d: %s", name, strings.Join(args, " "), code, errs)
		}
		return []byte(out), nil
	}
	apart := forge.Load(context.Background(), need)
	records = true
	got := forge.Load(context.Background(), need)
	if apart.Used, got.Used = "", ""; !reflect.DeepEqual(got, apart) {
		t.Errorf("read together %+v\nand apart %+v", got, apart)
	}
	readsWhoMadeCommits(t, forge.Need{Repo: ciRepo, Run: need.Run})
	// The recording forge says of its own answers that they are cut short; nothing else may be missing.
	short := regexp.MustCompile("than one read returns|did not return every|edit history of the text is not known")
	for area, why := range got.Missing {
		if !short.MatchString(why) {
			t.Errorf("%s: %s", area, why)
		}
	}
	for kind := range asked {
		if kind != "change-files" && !ciTransportKinds[kind] {
			t.Errorf("statusgen asks for %s and a CI job may not read it", kind)
		}
	}
	for kind := range ciTransportKinds {
		if !asked[kind] {
			t.Errorf("%s is served in CI and statusgen did not ask for it: it is not needed, or this test does not reach it", kind)
		}
	}
}

// readsWhoMadeCommits asks for a commit that a squash merge wrote, and must get the commit inside it
// too. Only the GitHub backend tells who made a commit, so these reads need one and not the recorder.
func readsWhoMadeCommits(t *testing.T, need forge.Need) {
	t.Helper()
	squash, part := fullSHA(107), fullSHA(1) // pull gives number 7 this merge commit
	repo := "/repos/" + ciRepo
	made := `"author":` + someApp + `,"committer":` + webFlow + `,` + signed
	in, err := json.Marshal([]obj{pull(7, true, ciRepo)})
	if err != nil {
		t.Fatal(err)
	}
	answers := map[string]string{
		repo + "/commits/" + squash:            `{"sha":"` + squash + `",` + made + `}`,
		repo + "/commits/" + squash + "/pulls": string(in),
		repo + "/pulls/7":                      `{"number":7,"commits":1}`,
		repo + "/pulls/7/commits":              `[{"sha":"` + part + `",` + made + `}]`,
		repo + "/commits/" + part:              `{"sha":"` + part + `",` + made + `}`,
		repo + "/commits/" + part + "/pulls":   `[]`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if answers[r.URL.Path] == "" {
			refuse(w, http.StatusNotFound, "Not Found")
			return
		}
		_, _ = io.WriteString(w, answers[r.URL.Path])
	}))
	defer srv.Close()
	defer stubForges(t, map[string]deskkit.Forge{ciRepo: &deskkit.GitHubForge{Token: "t", BaseURL: srv.URL}}, nil)()
	need.Commits = []string{squash}
	got := forge.Load(context.Background(), need)
	for area, why := range got.Missing {
		if why != "it was not asked for" {
			t.Errorf("%s: %s", area, why)
		}
	}
	c, inner := got.Commits[squash], got.Commits[part]
	if c == nil || inner == nil {
		t.Fatalf("not both commits were read: %v", got.Commits)
	}
	parts, read := c.Parts.All()
	if !c.Verified || c.Author.UID != 8 || !read || len(parts) != 1 || parts[0].SHA != part {
		t.Errorf("the squash merge reads as %+v", c)
	}
}
