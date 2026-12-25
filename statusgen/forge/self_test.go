package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

type web func(*http.Request) (int, string)

func (w web) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := w(r)
	if code == 0 {
		return nil, errors.New("no network")
	}
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Header: http.Header{"Location": {"https://elsewhere.example/"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestSelf(t *testing.T) {
	const gh, lab = "https://github.com/o/r.git", "git@gitlab.com:o/r.git"
	bot := `{"data":{"viewer":{"login":"verify-app[bot]","databaseId":7}}}`
	for _, c := range []struct {
		name, remote string
		env          map[string]string
		code         int
		body         string
		want         fact.Actor
		asked        string // host, and the header that carries the token
	}{
		{"an app", gh, map[string]string{"GH_TOKEN": "a", "GITHUB_ACTOR": "eve"}, 200, bot, fact.Actor{Login: "verify-app[bot]", UID: 7, Kind: "app"}, "api.github.com Bearer a"},
		{"a person over ssh", "ssh://git@github.com/o/r", map[string]string{"GITHUB_TOKEN": "b"}, 200, `{"data":{"viewer":{"login":"ann","databaseId":5}}}`, fact.Actor{Login: "ann", UID: 5, Kind: "human"}, "api.github.com Bearer b"},
		{"a service account", "https://gitlab.example/o/r.git", map[string]string{"GITLAB_TOKEN": "c", "GITLAB_API_BASE": "https://gitlab.example/api/v4/"}, 200, `{"username":"sa","id":9,"bot":true}`, fact.Actor{Login: "sa", UID: 9, Kind: "app"}, "gitlab.example c"},
		{"a remote in the form host:path", lab, map[string]string{"GITLAB_TOKEN": "c"}, 200, `{"username":"ann","id":5}`, fact.Actor{Login: "ann", UID: 5, Kind: "human"}, "gitlab.com c"},
		{"a name in the environment is no identity", gh, map[string]string{"GITHUB_ACTOR": "eve"}, 200, bot, fact.Actor{}, ""},
		{"a remote on another host gets no token", "https://gitlab.example/o/r.git", map[string]string{"GITLAB_TOKEN": "c", "GH_TOKEN": "a"}, 200, `{"username":"sa","id":9}`, fact.Actor{}, ""},
		{"no plain http", lab, map[string]string{"GITLAB_TOKEN": "c", "GITLAB_API_BASE": "http://gitlab.com/api/v4"}, 200, `{"username":"sa","id":9}`, fact.Actor{}, ""},
		{"a local remote", "/srv/r.git", map[string]string{"GH_TOKEN": "a"}, 200, bot, fact.Actor{}, ""},
		{"an answer too long to read whole", gh, map[string]string{"GH_TOKEN": "a"}, 200, bot + strings.Repeat(" ", 1<<20), fact.Actor{}, "api.github.com Bearer a"},
		{"refused", gh, map[string]string{"GH_TOKEN": "a"}, 401, bot, fact.Actor{}, "api.github.com Bearer a"},
		{"redirected", gh, map[string]string{"GH_TOKEN": "a"}, 302, bot, fact.Actor{}, "api.github.com Bearer a"},
		{"offline", gh, map[string]string{"GH_TOKEN": "a"}, 0, "", fact.Actor{}, "api.github.com Bearer a"},
		{"an error beside an answer", gh, map[string]string{"GH_TOKEN": "a"}, 200, `{"data":{"viewer":{"login":"x","databaseId":1}},"errors":[{"message":"no"}]}`, fact.Actor{}, "api.github.com Bearer a"},
		{"no id", gh, map[string]string{"GH_TOKEN": "a"}, 200, `{"data":{"viewer":{"login":"x"}}}`, fact.Actor{}, "api.github.com Bearer a"},
	} {
		asked := ""
		got, err := Self(context.Background(), web(func(r *http.Request) (int, string) {
			asked += r.URL.Host + " " + r.Header.Get("Authorization") + r.Header.Get("PRIVATE-TOKEN")
			return c.code, c.body
		}), c.remote, func(k string) string { return c.env[k] })
		if got != c.want || (err == nil) != (c.want != fact.Actor{}) || asked != c.asked {
			t.Errorf("%s: %+v %v, asked %q", c.name, got, err, asked)
		}
	}
}
