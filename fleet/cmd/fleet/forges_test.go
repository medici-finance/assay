package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

func TestReviewerIsSomebodyElse(t *testing.T) {
	base := map[string]string{"FORGE_TOKEN": "l", "REVIEWER": "rev-app:8", "REVIEWER_FORGE_TOKEN": "r"}
	for name, c := range map[string]struct {
		set  map[string]string
		fail string
	}{
		"both":                 {nil, ""},
		"none":                 {map[string]string{"REVIEWER": ""}, ""},
		"no credential":        {map[string]string{"REVIEWER_FORGE_TOKEN": ""}, "REVIEWER"},
		"the lander's token":   {map[string]string{"REVIEWER_FORGE_TOKEN": "l"}, "same token"},
		"the lander's App":     {map[string]string{"FORGE_TOKEN": "", "FORGE_APP_ID": "1", "REVIEWER_FORGE_TOKEN": "", "REVIEWER_FORGE_APP_ID": "1"}, "same App"},
		"no account number":    {map[string]string{"REVIEWER": "rev-app"}, "REVIEWER must be"},
		"principal is missing": {map[string]string{"P": ""}, "FLEET_ON_BEHALF_OF"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, k := range []string{"FORGE_APP_ID", "REVIEWER_FORGE_APP_ID"} {
				t.Setenv(k, "")
			}
			for _, m := range []map[string]string{base, c.set} {
				for k, v := range m {
					t.Setenv(k, v)
				}
			}
			principal := "kim"
			if _, ok := c.set["P"]; ok {
				principal = ""
			}
			r, err := reviewer(forge.Site{Kind: forge.GitHub, API: "http://f.invalid", Git: "http://f.invalid", Repo: "o/r"}, principal)
			if c.fail == "" {
				if err != nil || name == "none" != (r == nil) || r != nil && r.Login != "rev-app[bot]" {
					t.Error(r, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), c.fail) {
				t.Errorf("got %v, want %q", err, c.fail)
			}
		})
	}
}

// Which code host it is decides about addresses, names and links.
func TestSite(t *testing.T) {
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, []byte("no certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	const lab = "https://lab.example.com"
	for name, c := range map[string]struct {
		set          map[string]string
		repo         string
		origin, page string
		api, fail    string
	}{
		"nothing said":           {nil, "o/r", "https://github.com/o/r.git", "https://github.com/o/r/pull/", "https://api.github.com", ""},
		"GitHub of a company":    {map[string]string{"FORGE": "github", "FORGE_URL": "https://gh.example.com/api/v3/", "FORGE_GIT_URL": "https://gh.example.com/"}, "o/r", "https://gh.example.com/o/r.git", "https://gh.example.com/o/r/pull/", "https://gh.example.com/api/v3", ""},
		"GitLab":                 {map[string]string{"FORGE": "gitlab", "FORGE_URL": lab + "/"}, "g/p", lab + "/g/p.git", lab + "/g/p/-/merge_requests/", lab, ""},
		"GitLab, deeper":         {map[string]string{"FORGE": "gitlab", "FORGE_URL": lab + "/git", "FORGE_CA_FILE": "/nowhere"}, "g/s.b/p-1", lab + "/git/g/s.b/p-1.git", lab + "/git/g/s.b/p-1/-/merge_requests/", lab + "/git", ""},
		"GitLab without address": {map[string]string{"FORGE": "gitlab"}, "g/p", "", "", "", "needs FORGE_URL"},
		"GitLab at GitHub":       {map[string]string{"FORGE": "gitlab", "FORGE_URL": "https://api.github.com"}, "g/p", "", "", "", "FORGE_URL is https://api.github.com"},
		"half changed":           {map[string]string{"FORGE": "gitlab", "FORGE_URL": lab, "FORGE_GIT_URL": "https://github.com"}, "g/p", "", "", "", "FORGE_GIT_URL is https://github.com"},
		"no group":               {map[string]string{"FORGE": "gitlab", "FORGE_URL": lab}, "p", "", "", "", "FLEET_REPO"},
		"a way out":              {map[string]string{"FORGE": "gitlab", "FORGE_URL": lab}, "g/../p", "", "", "", "FLEET_REPO"},
		"no certificate":         {map[string]string{"FORGE": "gitlab", "FORGE_URL": lab, "FORGE_CA_FILE": ca}, "g/p", "", "", "", "FORGE_CA"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, k := range []string{"FORGE", "FORGE_URL", "FORGE_GIT_URL", "FORGE_CA_FILE"} {
				t.Setenv(k, c.set[k])
			}
			s, err := site(c.repo)
			if c.fail != "" {
				if err == nil || !strings.Contains(err.Error(), c.fail) {
					t.Errorf("got %v, want %q", err, c.fail)
				}
				return
			}
			if err != nil || s.API != c.api || s.Origin() != c.origin || s.Page() != c.page || s.CA != "" {
				t.Errorf("%+v %s %s %v", s, s.Origin(), s.Page(), err)
			}
		})
	}
}
