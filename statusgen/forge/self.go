package forge

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Self asks the forge which account a token acts as. The token goes to github.com or to the GitLab
// the caller's environment names, and only if the repository's remote is there. It never comes from
// a login that a forge tool stored: that login is the operator's, whoever runs this.
func Self(ctx context.Context, web http.RoundTripper, remote string, env func(string) string) (fact.Actor, error) {
	var none fact.Actor
	host := hostOf(remote)
	if host == "github.com" {
		token := cmp.Or(env("GH_TOKEN"), env("GITHUB_TOKEN"))
		var got struct {
			Data struct {
				Viewer struct {
					Login      string
					DatabaseID int64
				}
			}
			Errors []struct{ Message string }
		}
		err := ask(ctx, web, "POST", "https://api.github.com/graphql", `{"query":"query{viewer{login databaseId}}"}`, "Authorization", "Bearer ", token, &got)
		if err == nil && len(got.Errors) > 0 {
			err = errors.New(got.Errors[0].Message)
		}
		if err != nil {
			return none, err
		}
		return self(got.Data.Viewer.Login, got.Data.Viewer.DatabaseID, false)
	}
	base := strings.TrimRight(cmp.Or(env("GITLAB_API_BASE"), "https://gitlab.com/api/v4"), "/")
	if u, err := url.Parse(base); err != nil || u.Scheme != "https" || host == "" || !strings.EqualFold(u.Hostname(), host) {
		return none, fmt.Errorf("the origin remote is at %q, which is no forge this can ask", host)
	}
	var got struct {
		Username string
		ID       int64
		Bot      bool
	}
	if err := ask(ctx, web, "GET", base+"/user", "", "PRIVATE-TOKEN", "", env("GITLAB_TOKEN"), &got); err != nil {
		return none, err
	}
	return self(got.Username, got.ID, got.Bot)
}

func self(login string, id int64, bot bool) (fact.Actor, error) {
	if login == "" || id <= 0 {
		return fact.Actor{}, errors.New("the forge named no account")
	}
	a := fact.Actor{Login: login, UID: id, Kind: "human"}
	if bot || strings.HasSuffix(login, "[bot]") {
		a.Kind = "app"
	}
	return a, nil
}

func ask(ctx context.Context, web http.RoundTripper, method, at, body, header, prefix, token string, into any) error {
	if token == "" {
		return errors.New("no forge token was given")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, at, bytes.NewBufferString(body))
	if err != nil {
		return err
	}
	req.Header.Set(header, prefix+token)
	req.Header.Set("Content-Type", "application/json")
	c := http.Client{Transport: web, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	raw, err := readCapped(res.Body, 1<<20)
	if err = errors.Join(err, res.Body.Close()); err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the forge answered %s", res.Status)
	}
	return json.Unmarshal(raw, into)
}

// readCapped reads an answer whole or refuses it: one cut off at the limit could still read as a complete one.
func readCapped(body io.Reader, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("the forge's answer is larger than %d bytes", limit)
	}
	return raw, err
}

// hostOf reads both forms of a remote, a URL and host:path, either with a login before the host.
func hostOf(remote string) string {
	remote = strings.TrimSpace(remote)
	if u, err := url.Parse(remote); err == nil && u.Scheme != "" && u.Host != "" {
		return strings.ToLower(u.Hostname())
	}
	host, _, ok := strings.Cut(remote, ":")
	if !ok || strings.Contains(host, "/") {
		return ""
	}
	return strings.ToLower(host[strings.LastIndexByte(host, '@')+1:])
}
