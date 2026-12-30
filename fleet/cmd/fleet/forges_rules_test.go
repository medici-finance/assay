package main

import (
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// What the person reads who has named the code host wrongly, and what is taken as it is.
func TestWordsAboutAWrongSite(t *testing.T) {
	dir := t.TempDir()
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	srv.Close()
	good := filepath.Join(dir, "good.pem")
	if err := os.WriteFile(good, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	const lab, own = "https://lab.example.com", " must be an address such as https://gitlab.example.com, without a user, a question mark or a #"
	const open = ": over http:// the fleet's key for the forge travels unencrypted. Use https://, or set FORGE_PLAIN_HTTP=on if you accept that"
	for _, c := range []struct {
		kind, api, git, repo, ca string
		plain                    string
		want                     forge.Site
		fail                     string
	}{
		{kind: "", git: "https://mirror.example.com/", repo: "Own/Repo", want: forge.Site{Kind: "github", API: "https://api.github.com", Git: "https://mirror.example.com", Repo: "Own/Repo"}},
		{kind: "github", api: "http://gh", repo: "o/r", ca: good, plain: "on", want: forge.Site{Kind: "github", API: "http://gh", Git: "http://gh", Repo: "o/r", CA: good}},
		{kind: "gitlab", api: lab + "//", git: "http://inside:8080/x/", repo: "g/s/p", plain: "on", want: forge.Site{Kind: "gitlab", API: lab, Git: "http://inside:8080/x", Repo: "g/s/p"}},
		{kind: "gitlab", api: "https://notgithub.com", repo: "g/p", want: forge.Site{Kind: "gitlab", API: "https://notgithub.com", Git: "https://notgithub.com", Repo: "g/p"}},
		{kind: "gitlab", api: "https://github.com.example.com", repo: "g/p", want: forge.Site{Kind: "gitlab", API: "https://github.com.example.com", Git: "https://github.com.example.com", Repo: "g/p"}},
		{kind: "github", api: "http://127.0.0.1:81", git: "http://localhost:82", repo: "o/r", want: forge.Site{Kind: "github", API: "http://127.0.0.1:81", Git: "http://localhost:82", Repo: "o/r"}},
		{kind: "github", api: "http://[::1]:81", repo: "o/r", plain: "off", want: forge.Site{Kind: "github", API: "http://[::1]:81", Git: "http://[::1]:81", Repo: "o/r"}},
		{kind: "github", api: "HTTP://gh", repo: "o/r", fail: "FORGE_URL is HTTP://gh" + open},
		{kind: "gitlab", api: "http://localhost.example.com", repo: "g/p", plain: "off", fail: "FORGE_URL is http://localhost.example.com" + open},
		{kind: "gitlab", api: lab, git: "http://inside:8080/x/", repo: "g/p", fail: "FORGE_GIT_URL is http://inside:8080/x" + open},
		{kind: "gitlab", api: lab, repo: "g/p", plain: "yes", fail: `FORGE_PLAIN_HTTP must be on or off, not "yes"`},
		{kind: "gitlab", repo: "g/p", fail: "FORGE=gitlab needs FORGE_URL, the address of the GitLab server, as in https://gitlab.example.com"},
		{kind: "gitea", api: lab, repo: "g/p", fail: `FORGE must be github or gitlab, not "gitea"`},
		{kind: "gitlab", api: "https://WWW.GitHub.com/x", repo: "g/p", fail: "FORGE=gitlab, but FORGE_URL is https://WWW.GitHub.com/x"},
		{kind: "gitlab", api: lab, git: "https://github.com", repo: "g/p", fail: "FORGE=gitlab, but FORGE_GIT_URL is https://github.com"},
		{kind: "gitlab", api: "lab.example.com", repo: "g/p", fail: "FORGE_URL" + own},
		{kind: "gitlab", api: "ftp://lab.example.com", repo: "g/p", fail: "FORGE_URL" + own},
		{kind: "gitlab", api: "https:///x", repo: "g/p", fail: "FORGE_URL" + own},
		{kind: "gitlab", api: "https://me:pw@lab.example.com", repo: "g/p", fail: "FORGE_URL" + own},
		{kind: "gitlab", api: lab, git: lab + "?a=b", repo: "g/p", fail: "FORGE_GIT_URL" + own},
		{kind: "gitlab", api: lab, git: lab + "#a", repo: "g/p", fail: "FORGE_GIT_URL" + own},
		{kind: "gitlab", api: "https://lab\x7f", repo: "g/p", fail: "FORGE_URL" + own},
		{kind: "github", repo: "g/s/p", fail: `FLEET_REPO: "g/s/p" is not the name of a repository on github, as in owner/name`},
		{kind: "github", repo: "o/r\n", fail: `FLEET_REPO: "o/r\n" is not the name of a repository on github, as in owner/name`},
		{kind: "github", repo: "o_x/r.y_z-1", want: forge.Site{Kind: "github", API: "https://api.github.com", Git: "https://github.com", Repo: "o_x/r.y_z-1"}},
		{kind: "gitlab", api: lab, repo: "/g/p", fail: `FLEET_REPO: "/g/p" is not the name of a repository on gitlab, as in owner/name`},
		{kind: "gitlab", api: lab, repo: "g/p\n", fail: `FLEET_REPO: "g/p\n" is not the name of a repository on gitlab, as in owner/name`},
		{kind: "github", repo: "o/r", ca: dir, fail: "read " + dir + ": is a directory"},
	} {
		for k, v := range map[string]string{"FORGE": c.kind, "FORGE_URL": c.api, "FORGE_GIT_URL": c.git, "FORGE_CA_FILE": c.ca, "FORGE_PLAIN_HTTP": c.plain} {
			t.Setenv(k, v)
		}
		s, err := site(c.repo)
		if c.fail != "" && (err == nil || err.Error() != c.fail) || c.fail == "" && (err != nil || s != c.want) {
			t.Errorf("%+v:\n%+v, %v", c, s, err)
		}
	}
}

// Who approves is read as the roster has it. It works with a credential of its own, and only for a person who is named.
func TestWhoReviews(t *testing.T) {
	var as []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		as = append(as, r.Header.Get("Authorization")+r.Header.Get("Private-Token"))
		_, _ = io.WriteString(w, `[]`)
	}))
	defer srv.Close()
	const app, user = "REVIEWER must be <app>:<account number>, as in the roster", "REVIEWER must be <user name>:<account number>, as in the roster"
	const person = "FLEET_ON_BEHALF_OF must be the roster name (not the login) of the person the fleet works for"
	const same = "REVIEWER and the account that lands code have the same "
	for _, c := range []struct {
		kind, reviewer, person string
		set                    []string // name and value
		login, fail            string
	}{
		{kind: "github", reviewer: "rev-app:8", person: "kim", login: "rev-app[bot]"},
		{kind: "gitlab", reviewer: "Rev_a.b-c:8", person: "k.i_m-2", login: "Rev_a.b-c"},
		{kind: "github", reviewer: "Rev_a:8", person: "kim", fail: app},
		{kind: "github", reviewer: "rev\n:8", person: "kim", fail: app},
		{kind: "gitlab", reviewer: "a b:8", person: "kim", fail: user},
		{kind: "gitlab", reviewer: "rev\n:8", person: "kim", fail: user},
		{kind: "github", reviewer: "rev:0", person: "kim", fail: app},
		{kind: "github", reviewer: "rev:-8", person: "kim", fail: app},
		{kind: "github", reviewer: "rev:8x", person: "kim", fail: app},
		{kind: "github", reviewer: "rev:9999999999999999999", person: "kim", fail: app},
		{kind: "github", reviewer: ":8", person: "kim", fail: app},
		{kind: "github", reviewer: "rev:8", person: "Kim", fail: person},
		{kind: "github", reviewer: "rev:8", person: "kim\n", fail: person},
		{kind: "github", reviewer: "rev:8", person: "", fail: person},
		{kind: "github", reviewer: "rev:8", person: "kim", set: []string{"REVIEWER_FORGE_TOKEN", " l\n"}, fail: same + "token; they must be different accounts"},
		{kind: "github", reviewer: "rev:8", person: "kim", set: []string{"FORGE_TOKEN", "r\n"}, fail: same + "token; they must be different accounts"},
		{kind: "github", reviewer: "rev:8", person: "kim", set: []string{"FORGE_APP_ID", "1", "REVIEWER_FORGE_APP_ID", "1 "}, fail: same + "App; they must be different accounts"},
		{kind: "github", reviewer: "rev:8", person: "kim", set: []string{"REVIEWER_FORGE_TOKEN", ""},
			fail: "set REVIEWER_FORGE_TOKEN, or REVIEWER_FORGE_APP_ID, REVIEWER_FORGE_INSTALLATION_ID and REVIEWER_FORGE_APP_KEY_FILE"},
	} {
		for _, k := range []string{"FORGE_APP_ID", "REVIEWER_FORGE_APP_ID"} {
			t.Setenv(k, "")
		}
		for kv := range slices.Chunk(append([]string{"FORGE_TOKEN", "l", "REVIEWER_FORGE_TOKEN", "r", "REVIEWER", c.reviewer}, c.set...), 2) {
			t.Setenv(kv[0], kv[1])
		}
		as = nil
		r, err := reviewer(forge.Site{Kind: c.kind, API: srv.URL, Git: srv.URL, Repo: "o/r"}, c.person)
		if strings.HasSuffix(c.fail, "as in the roster") {
			c.fail += fmt.Sprintf(", not %q", c.reviewer)
		}
		if c.fail != "" {
			if err == nil || err.Error() != c.fail || r != nil {
				t.Errorf("%+v: %v, %v", c, r, err)
			}
			continue
		}
		if err != nil || r.Login != c.login || r.Number != 8 {
			t.Fatalf("%+v: %+v, %v", c, r, err)
		}
		if _, err := r.Forge.OpenPRs(t.Context(), "o/r"); err != nil || len(as) == 0 || strings.TrimPrefix(as[0], "token ") != "r" {
			t.Errorf("%s asked as %q: %v", c.login, as, err)
		}
	}
	t.Setenv("REVIEWER", "rev:8")
	t.Setenv("REVIEWER_FORGE_TOKEN", "r")
	if _, err := reviewer(forge.Site{Kind: "github", API: srv.URL, Git: srv.URL, Repo: "o/r", CA: "/nowhere"}, "kim"); err == nil || err.Error() != "open /nowhere: no such file or directory" {
		t.Error("a reviewer without a way to the forge")
	}
}
