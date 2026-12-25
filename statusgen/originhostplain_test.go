package main

import (
	"strings"
	"testing"
)

// originHostForms maps an origin address to the host it names, or "" for an address that is
// not a plain one.
func originHostForms() map[string]string {
	const path = "example-org/one"
	at := "@" + "gitlab.example"
	return map[string]string{
		"https://gitlab.example/" + path + ".git":           "gitlab.example",
		"https://one%40two:***" + at + "/" + path:           "gitlab.example",
		"git" + at + ":" + path + ".git":                    "gitlab.example",
		"gitlab.example:" + path:                            "gitlab.example",
		"ssh://" + "git" + at + ":2222/" + path + ".git":    "gitlab.example",
		"SSH://" + "git" + at + "/" + path:                  "gitlab.example",
		"[other.example]" + at + ":" + path:                 "",
		"git" + "@" + "other.example" + at + ":" + path:     "",
		"git" + at + ":" + path + "?x":                      "",
		"ssh://" + "%5Bother.example%5D" + at + "/" + path:  "",
		"ssh://" + "other.example%2F" + at + "/" + path:     "",
		"git+ssh://" + "other.example%2F" + at + "/" + path: "",
		"ssh://" + "git" + at + "/" + path + "#x":           "",
		"https://gitlab.example?x/" + path:                  "",
		"https://gitlab.example#x/" + path:                  "",
		"/srv/one" + at + ":" + path:                        "",
		"gitlab.example":                                    "",
	}
}

// The API base a credential goes to, and the project asked for, come from a plain origin
// address only. Nothing here sends a request.
//
// regression: #9630
func TestGitLabAPIPlainOrigin(t *testing.T) {
	for _, k := range []string{"CI_API_V4_URL", "CI_PROJECT_ID", "GITLAB_TOKEN", "CI_JOB_TOKEN"} {
		t.Setenv(k, "")
	}
	t.Setenv("STATUSGEN_GITLAB_TOKEN", "fixture-token")
	for origin, host := range originHostForms() {
		stubRemoteOriginURL(t, origin, nil)
		api, err := resolveGitLabAPI(t.TempDir())
		if host == "" {
			if err == nil || api.token != "" || !strings.Contains(err.Error(), "no host could be read") {
				t.Errorf("origin %q: base %q, error %v; want no host read and no credential", origin, api.base, err)
			}
			continue
		}
		if err != nil || api.base != "https://"+host+"/api/v4" || api.project != "example-org%2Fone" {
			t.Errorf("origin %q: base %q, project %q, error %v; want host %s", origin, api.base, api.project, err, host)
		}
	}
}

// The second reader of the same address: the repository path is refused with the host.
//
// class: #9630
func TestProjectPathPlainOrigin(t *testing.T) {
	for origin, host := range originHostForms() {
		want := ""
		if host != "" {
			want = "example-org/one"
		}
		if got := remoteProjectPath(origin); got != want {
			t.Errorf("remoteProjectPath(%q) = %q, want %q", origin, got, want)
		}
	}
}
