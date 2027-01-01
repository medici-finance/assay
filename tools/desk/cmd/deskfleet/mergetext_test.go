package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The board job reads what a merge delivered from the merge commit, so the description must be in it.
func TestConfigureMergeText(t *testing.T) {
	for name, c := range map[string]struct {
		now       string // as GitLab's answer has it; empty: not there
		code, set int
		fails     bool
	}{
		"GitLab's own":           {`null`, 200, 1, false},
		"an empty one":           {`""`, 200, 1, false},
		"one that has all":       {`"Merge branch '%{source_branch}' into '%{target_branch}'\n\n%{title}\n\n%{description}\n\nSee merge request %{reference}"`, 200, 0, false},
		"one with its own start": {`"%{title}\n\n%{description}\n\nSee merge request %{reference}"`, 200, 0, true},
		"one that ends with it":  {`"%{title}\n\n%{description}"`, 200, 0, true},
		"another without it":     {`"%{title}"`, 200, 0, true},
		"GitLab takes no change": {`null`, 403, 1, true},
		"an answer cut short":    {`"%{title} and mo`, 200, 0, true},
		"an answer without it":   {``, 200, 0, true},
		"one that is no text":    {`7`, 200, 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			set := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				switch {
				case r.URL.Path != "/projects/7":
					w.WriteHeader(404)
				case r.Method == "GET":
					settings := `{"only_allow_merge_if_pipeline_succeeds":true,"only_allow_merge_if_all_discussions_are_resolved":true`
					if c.now != "" {
						settings += `,"merge_commit_template":` + c.now
					}
					_, _ = io.WriteString(w, settings+"}")
				case strings.Contains(string(body), `"merge_commit_template":"Merge branch`) && strings.Contains(string(body), "%{description}"):
					set++
					w.WriteHeader(c.code)
				}
			}))
			defer srv.Close()
			p := &provisioner{e: &env{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}, gl: newGitLabClient(srv.URL, srv.Client(), "synthetic-minted")}
			p.configureMergeChecks("/projects/7")
			if set != c.set || (len(p.failures) > 0) != c.fails {
				t.Errorf("set %d times, failures %q", set, p.failures)
			}
		})
	}
}
