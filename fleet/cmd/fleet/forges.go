package main

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/control"
	"github.com/medici-finance/assay/fleet/internal/forge"
)

var (
	slugRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)          // a GitHub App
	userRE   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`) // a GitLab account
	nameRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)        // a name in the roster
	githubIs = regexp.MustCompile(`(?i)^(api\.|www\.)?github\.com$`)
)

// plainHTTP allows addresses of the forge that begin with http://. A forge on this machine needs no leave.
const plainHTTP = "FORGE_PLAIN_HTTP"

const reviewerPrefix = "REVIEWER_"

// site reads which code host the fleet works on.
func site(repo string) (forge.Site, error) {
	s := forge.Site{Kind: env("FORGE", forge.GitHub), API: os.Getenv("FORGE_URL"), Git: os.Getenv("FORGE_GIT_URL"), Repo: repo}
	switch s.Kind {
	case forge.GitHub:
		if s.API == "" {
			s.API = "https://api.github.com"
			s.Git = env("FORGE_GIT_URL", "https://github.com")
		}
	case forge.GitLab:
		if s.API == "" {
			return s, errors.New("FORGE=gitlab needs FORGE_URL, the address of the GitLab server, as in https://gitlab.example.com")
		}
		for _, kv := range [][2]string{{"FORGE_URL", s.API}, {"FORGE_GIT_URL", s.Git}} { // in this order: the second follows from the first
			k, v := kv[0], kv[1]
			if u, err := url.Parse(v); err == nil && githubIs.MatchString(u.Hostname()) { // left over from the default of the other one
				return s, fmt.Errorf("FORGE=gitlab, but %s is %s", k, v)
			}
		}
	default:
		return s, fmt.Errorf("FORGE must be github or gitlab, not %q", s.Kind)
	}
	if s.Git == "" {
		s.Git = s.API
	}
	s.API, s.Git = strings.TrimRight(s.API, "/"), strings.TrimRight(s.Git, "/")
	for _, kv := range [][2]string{{"FORGE_URL", s.API}, {"FORGE_GIT_URL", s.Git}} { // in this order: the second follows from the first
		k, v := kv[0], kv[1]
		if u, err := url.Parse(v); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return s, fmt.Errorf("%s must be an address such as https://gitlab.example.com, without a user, a question mark or a #", k)
		}
	}
	plain := env(plainHTTP, "off")
	if plain != "on" && plain != "off" {
		return s, fmt.Errorf("%s must be on or off, not %q", plainHTTP, plain)
	}
	for _, kv := range [][2]string{{"FORGE_URL", s.API}, {"FORGE_GIT_URL", s.Git}} {
		if u, err := url.Parse(kv[1]); err == nil && plain == "off" && u.Scheme == "http" && !loopback(u.Hostname()) {
			return s, fmt.Errorf("%s is %s: over http:// the fleet's key for the forge travels unencrypted. Use https://, or set %s=on if you accept that", kv[0], kv[1], plainHTTP)
		}
	}
	if err := s.CheckRepo(); err != nil {
		return s, fmt.Errorf("FLEET_REPO: %w", err)
	}
	// The key FORGE_CA of the secret is a file here. It is there only for a server whose certificate no public authority signed.
	if file := os.Getenv("FORGE_CA_FILE"); file != "" {
		switch pem, err := os.ReadFile(file); {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return s, err
		case !x509.NewCertPool().AppendCertsFromPEM(pem):
			return s, fmt.Errorf("FORGE_CA holds no certificate in PEM form")
		default:
			s.CA = file
		}
	}
	return s, nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()
}

// reviewer reads the account that approves pull requests, as it stands in the roster: "<app>:<account number>" on GitHub,
// "<user name>:<account number>" on GitLab, with a forge credential of its own under the same prefix. It is nil if it is not set, and an
// error if it is the account that lands code: an approval says that somebody else looked.
func reviewer(s forge.Site, principal string) (*control.Identity, error) {
	v := os.Getenv("REVIEWER")
	if v == "" {
		return nil, nil
	}
	name, num, _ := strings.Cut(v, ":")
	good, login, what := slugRE, name+"[bot]", "app"
	if s.Kind == forge.GitLab {
		good, login, what = userRE, name, "user name"
	}
	id, err := strconv.ParseInt(num, 10, 64)
	if !good.MatchString(name) || err != nil || id <= 0 {
		return nil, fmt.Errorf("REVIEWER must be <%s>:<account number>, as in the roster, not %q", what, v)
	}
	if !nameRE.MatchString(principal) {
		return nil, errors.New("FLEET_ON_BEHALF_OF must be the roster name (not the login) of the person the fleet works for")
	}
	for _, kv := range [][2]string{{"token", "FORGE_TOKEN"}, {"App", "FORGE_APP_ID"}} {
		what, name := kv[0], kv[1]
		if own := strings.TrimSpace(os.Getenv(reviewerPrefix + name)); own != "" && own == strings.TrimSpace(os.Getenv(name)) {
			return nil, fmt.Errorf("REVIEWER and the account that lands code have the same %s; they must be different accounts", what)
		}
	}
	tokens, err := forge.TokenFor(reviewerPrefix, s)
	if err != nil {
		return nil, err
	}
	f, err := forge.New(s, tokens)
	return &control.Identity{Login: login, Number: id, Forge: f}, err
}
