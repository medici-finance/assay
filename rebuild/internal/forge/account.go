package forge

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNoAccount means the forge knows no such account, or does not show it to this token.
var ErrNoAccount = errors.New("forge account not found")

// AccountOf looks a login up on the forge behind f.
func AccountOf(f Forge, login string) (*Account, error) {
	var target, accept string
	header := http.Header{}
	client := HTTPClient()
	limit := int64(MaxBody)
	gl, onGitLab := backendOf(f).(*GitLab)
	if onGitLab {
		target = strings.TrimRight(cmp.Or(gl.Base, GitLabAPI), "/") + "/api/v4/users?username=" + url.QueryEscape(login)
		accept, limit = "application/json", 1<<20
		header.Set("PRIVATE-TOKEN", gl.Token)
		client.Timeout = 15 * time.Second
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	} else {
		gh := backendOf(f).(*GitHub)
		target, accept = strings.TrimRight(gh.base(), "/")+"/users/"+url.PathEscape(login), "application/vnd.github+json"
		header.Set("Authorization", "token "+gh.Token)
		header.Set("X-GitHub-Api-Version", "2022-11-28")
		client.Transport = gh.transport()
	}
	header.Set("Accept", accept)
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header = header
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if !onGitLab && resp.StatusCode == http.StatusNotFound {
		return nil, ErrNoAccount
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("GET %s returned HTTP %d", target, resp.StatusCode)
	}
	body, err := readCapped(resp.Body, "GET "+target, limit)
	if err != nil {
		return nil, err
	}
	if !onGitLab {
		var u struct {
			ID    int64  `json:"id"`
			Login string `json:"login"`
		}
		if err := json.Unmarshal(body, &u); err != nil {
			return nil, fmt.Errorf("cannot parse GitHub account response for %q: %w", login, err)
		}
		if u.Login == "" {
			return nil, fmt.Errorf("GitHub account response for %q carries no .login field", login)
		}
		return &Account{Login: u.Login, ID: u.ID}, nil
	}
	return gitLabAccount(body, login)
}

func gitLabAccount(body []byte, login string) (*Account, error) {
	type gitlabUserWire struct { // its name shows in error messages
		ID       int64  `json:"id"`
		Username string `json:"username"`
		State    string `json:"state"`
	}
	var users []gitlabUserWire
	if err := json.Unmarshal(body, &users); err != nil {
		return nil, fmt.Errorf("cannot parse GitLab users response for %q: %w", login,
			errors.New(strings.ReplaceAll(err.Error(), "forge.gitlabUserWire", "deskkit.gitlabUserWire")))
	}
	if len(users) == 0 {
		return nil, ErrNoAccount
	}
	u := users[0]
	for _, other := range users {
		if strings.EqualFold(other.Username, login) {
			u = other
			break
		}
	}
	if u.Username == "" {
		return nil, fmt.Errorf("GitLab users response for %q carries no .username field", login)
	}
	return &Account{Login: u.Username, ID: u.ID, State: u.State}, nil
}

// IsGitLab tells the forge behind f.
func IsGitLab(f Forge) bool { _, ok := backendOf(f).(*GitLab); return ok }
