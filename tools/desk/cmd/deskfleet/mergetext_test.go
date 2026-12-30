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
		now       string
		code, set int
		fails     bool
	}{
		"GitLab's own":           {"", 200, 1, false},
		"one that has it":        {"%{title}\n\n%{description}", 200, 0, false},
		"another without it":     {"%{title}", 200, 0, true},
		"GitLab takes no change": {"", 403, 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			set := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if r.Method == "PUT" && r.URL.Path == "/projects/7" && strings.Contains(string(body), `"merge_commit_template":"Merge branch`) && strings.Contains(string(body), "%{description}") {
					set++
				}
				w.WriteHeader(c.code)
			}))
			defer srv.Close()
			p := &provisioner{e: &env{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}, gl: newGitLabClient(srv.URL, srv.Client(), "synthetic-minted")}
			p.configureMergeText("/projects/7", c.now)
			if set != c.set || (len(p.failures) > 0) != c.fails {
				t.Errorf("set %d times, failures %q", set, p.failures)
			}
		})
	}
}
