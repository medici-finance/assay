// Package codex reads the file auth.json, in which the Codex CLI keeps its login.
package codex

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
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
	Prints  []string // by which the same login is known again; they may be stored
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

// known are the names that have a meaning, in auth.json and in the claims of its tokens.
var known = []string{"auth_mode", "OPENAI_API_KEY", "tokens", "id_token", "access_token", "refresh_token", "account_id", "login_owner_id", "oauth_provenance", "issuer",
	"other_sessions", "agent_identity", "personal_access_token", "https://api.openai.com/auth", "chatgpt_user_id", "user_id", "chatgpt_account_id"}

// strict reads JSON that means the same to everybody. Go takes "Tokens" for "tokens", and the last of two; Codex does neither, so the fleet
// could check one login and store another.
func strict(b []byte, out any) error {
	bad := errors.New("not plain JSON")
	if !utf8.Valid(b) || !json.Valid(b) {
		return bad
	}
	d := json.NewDecoder(bytes.NewReader(b))
	var walk func() error
	walk = func() error {
		t, err := d.Token()
		if err != nil {
			return bad
		}
		switch t {
		case json.Delim('['):
			for d.More() {
				if err := walk(); err != nil {
					return err
				}
			}
			_, err = d.Token()
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				name, _ := k.(string)
				fold := strings.ToLower(strings.ToUpper(name))
				if err != nil || seen[fold] || slices.ContainsFunc(known, func(n string) bool { return n != name && strings.EqualFold(n, name) }) {
					return bad
				}
				seen[fold] = true
				if err := walk(); err != nil {
					return err
				}
			}
			_, err = d.Token()
		}
		return err
	}
	if err := walk(); err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

var tokenText = regexp.MustCompile(`^[A-Za-z0-9._~=+-]{24,}$`)

// token says whether s has the look of a token. No word, address, path or commit has it: what is taken for a secret is hidden everywhere.
func token(s string) bool {
	return tokenText.MatchString(s) && strings.ContainsAny(s, "0123456789") && strings.ToLower(s) != s && strings.ToUpper(s) != s
}

// Tokens are all words in a JSON text that look like tokens, for one that Read does not take: what is in it must not be seen either.
func Tokens(text string) (all []string) {
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\"\\ \t\r\n,:{}[]", r) }) {
		if token(w) {
			all = append(all, w)
		}
	}
	return all
}

type claims struct {
	Auth struct {
		User    string `json:"chatgpt_user_id"`
		Old     string `json:"user_id"`
		Account string `json:"chatgpt_account_id"`
	} `json:"https://api.openai.com/auth"`
}

// claimed is whose a token says it is. Nobody can check the signature here; OpenAI does.
func claimed(jwt string) (user, account string) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 || !token(jwt) {
		return "", ""
	}
	var c claims
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil || strict(b, &c) != nil {
		return "", ""
	}
	return cmp.Or(c.Auth.User, c.Auth.Old), c.Auth.Account
}

// fingerprint knows a token again and says nothing about it: the token is far too long to be guessed.
func fingerprint(what, v string) string {
	sum := sha256.Sum256([]byte("assay fleet " + what + "\n" + v))
	return hex.EncodeToString(sum[:16])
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
			Owner   string `json:"login_owner_id"`
			From    *struct {
				Issuer string `json:"issuer"`
			} `json:"oauth_provenance"`
		} `json:"tokens"`
		Others   json.RawMessage `json:"other_sessions"`
		Agent    json.RawMessage `json:"agent_identity"`
		Personal json.RawMessage `json:"personal_access_token"`
	}
	if len(text) > 256<<10 || strict([]byte(text), &f) != nil {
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
	if f.Key != "" && !token(f.Key) {
		return Login{}, errors.New("the API key in this auth.json does not look like one")
	}
	if f.Tokens == nil {
		if f.Key == "" || f.Mode != "" && f.Mode != "apikey" {
			return Login{}, errors.New("this auth.json holds neither a ChatGPT login nor an API key")
		}
		return Login{Kind: Key, Renews: f.Key, Secrets: []string{f.Key}, Prints: []string{fingerprint("token", f.Key)}}, nil
	}
	t := f.Tokens
	if f.Mode != "chatgpt" && (f.Mode != "" || f.Key != "") {
		return Login{}, errors.New("this auth.json holds two kinds of login")
	}
	if !token(t.Access) || !token(t.Refresh) {
		return Login{}, errors.New("this ChatGPT login has no access token or no refresh token")
	}
	// Codex asks whoever is named here for a new token.
	if t.From != nil && t.From.Issuer != "" {
		if u, err := url.Parse(t.From.Issuer); err != nil || u.Scheme != "https" || u.Host != "auth.openai.com" {
			return Login{}, errors.New("this login was not made by auth.openai.com")
		}
	}
	user, account := claimed(t.ID)
	by, of := claimed(t.Access)
	if user == "" || account == "" || of == "" {
		return Login{}, errors.New("this ChatGPT login does not say whose it is")
	}
	if of != account || t.Account != "" && t.Account != account || by != "" && by != user {
		return Login{}, errors.New("the tokens of this ChatGPT login are of different accounts")
	}
	l := Login{Kind: ChatGPT, Account: account + "\n" + user, Renews: t.Refresh, Secrets: []string{t.Refresh, t.Access, t.ID}, Prints: []string{fingerprint("token", t.Refresh)}}
	if f.Key != "" { // a login in the browser may leave a key there too
		l.Secrets = append(l.Secrets, f.Key)
		l.Prints = append(l.Prints, fingerprint("token", f.Key))
	}
	if t.Owner != "" { // stays the same from one renewal to the next
		l.Prints = append(l.Prints, fingerprint("login", account+"\n"+t.Owner))
	}
	return l, nil
}
