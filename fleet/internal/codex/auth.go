// Package codex reads the file auth.json, in which the Codex CLI keeps its login.
package codex

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

// The kinds of login.
const (
	ChatGPT = "chatgpt"
	Key     = "key"
)

// Login is what the fleet has to know about an auth.json. It never leaves memory.
type Login struct {
	Kind    string
	Account string   // tells one account from another; "" for a key
	Renews  string   // the refresh token, or the key: what no two entries of a pool may share
	Secrets []string // all that must not be seen
}

// Hosts are the addresses that Codex needs with a login of this kind, and all that a worker may reach with it.
func Hosts(kind string) []string {
	switch kind {
	case ChatGPT:
		return []string{"chatgpt.com:443", "auth.openai.com:443"}
	case Key:
		return []string{"api.openai.com:443"}
	}
	return nil
}

// Read takes an auth.json apart. Its errors never repeat what is in it.
func Read(text string) (Login, error) {
	var f struct {
		Mode   string `json:"auth_mode"`
		Key    string `json:"OPENAI_API_KEY"`
		Tokens *struct {
			ID      string `json:"id_token"`
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
			Account string `json:"account_id"`
			From    *struct {
				Issuer string `json:"issuer"`
			} `json:"oauth_provenance"`
		} `json:"tokens"`
		Others   json.RawMessage `json:"other_sessions"`
		Agent    json.RawMessage `json:"agent_identity"`
		Personal json.RawMessage `json:"personal_access_token"`
	}
	if len(text) > 256<<10 || json.Unmarshal([]byte(text), &f) != nil {
		return Login{}, errors.New("this is no auth.json of Codex")
	}
	some := func(r json.RawMessage) bool {
		s := string(r)
		return s != "" && s != "null" && s != "[]" && s != "{}" && s != `""`
	}
	if some(f.Others) {
		return Login{}, errors.New("this auth.json holds more than one login: make one with a fresh CODEX_HOME")
	}
	if some(f.Agent) || some(f.Personal) {
		return Login{}, errors.New("only a ChatGPT login or an API key can be in the pool")
	}
	if f.Tokens == nil {
		if len(f.Key) < 8 || f.Mode != "" && f.Mode != "apikey" {
			return Login{}, errors.New("this auth.json holds neither a ChatGPT login nor an API key")
		}
		return Login{Kind: Key, Renews: f.Key, Secrets: []string{f.Key}}, nil
	}
	t := f.Tokens
	if f.Mode != "chatgpt" && (f.Mode != "" || f.Key != "") {
		return Login{}, errors.New("this auth.json holds two kinds of login")
	}
	if len(t.Access) < 8 || len(t.Refresh) < 8 {
		return Login{}, errors.New("this ChatGPT login has no access token or no refresh token")
	}
	// Codex asks whoever is named here for a new token.
	if t.From != nil && t.From.Issuer != "" {
		if u, err := url.Parse(t.From.Issuer); err != nil || u.Scheme != "https" || u.Host != "auth.openai.com" {
			return Login{}, errors.New("this login was not made by auth.openai.com")
		}
	}
	var c struct {
		Auth struct {
			User    string `json:"chatgpt_user_id"`
			Old     string `json:"user_id"`
			Account string `json:"chatgpt_account_id"`
		} `json:"https://api.openai.com/auth"`
	}
	if parts := strings.Split(t.ID, "."); len(parts) == 3 {
		if b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "=")); err == nil {
			_ = json.Unmarshal(b, &c)
		}
	}
	user, account := c.Auth.User, t.Account
	if user == "" {
		user = c.Auth.Old
	}
	if account == "" {
		account = c.Auth.Account
	}
	if user == "" || account == "" {
		return Login{}, errors.New("this ChatGPT login does not say whose it is")
	}
	l := Login{Kind: ChatGPT, Account: account + "\n" + user, Renews: t.Refresh, Secrets: []string{t.Refresh, t.Access}}
	for _, v := range []string{t.ID, f.Key} { // a login in the browser may leave a key there too
		if v != "" {
			l.Secrets = append(l.Secrets, v)
		}
	}
	return l, nil
}
