package gitcore

// gateway.go sends the header that a gateway in front of a forge asks for.
//
// The setting is Git's own, in the user's global Git configuration file:
//
//	git config --global http.https://gitlab.example.com/.extraHeader "X-Gateway-Key: <key>"
//
// Git already sends it. This file makes the desk tools' own requests to a forge send it
// too. The header goes to that https host and port only, and never replaces one a tool set.

import (
	"bytes"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	format "github.com/go-git/go-git/v5/plumbing/format/config"
)

// identityHeaders names the headers that say who is asking. A desk tool acts as its role only,
// so they are never taken from the user's configuration.
var identityHeaders = []string{"authorization", "proxy-authorization", "cookie", "private-token", "job-token", "deploy-token", "sudo"}

// GatewayHeader is one configured header and the host it is for.
type GatewayHeader struct {
	Name, Value string
	host        string // hostname:port
}

// Line is the header as Git's http.extraHeader takes it.
func (h GatewayHeader) Line() string { return h.Name + ": " + h.Value }

// GatewayHeaders returns the headers configured for u's host. It reads the configuration on
// each call.
func GatewayHeaders(u *url.URL) []GatewayHeader { return matchGateway(readGatewayHeaders(), u) }

// GatewayTransport returns a transport that sends the configured headers through base, or base
// itself when none is configured. A nil base is http.DefaultTransport, as in an http.Client.
func GatewayTransport(base http.RoundTripper) http.RoundTripper {
	if headers := readGatewayHeaders(); len(headers) > 0 {
		if base == nil {
			base = http.DefaultTransport
		}
		return &gatewayTransport{base, headers}
	}
	return base
}

type gatewayTransport struct {
	base    http.RoundTripper
	headers []GatewayHeader
}

func (t *gatewayTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if add := matchGateway(t.headers, r.URL); len(add) > 0 {
		own := r.Header
		r = r.Clone(r.Context()) // a RoundTripper must not change its request
		for _, h := range add {
			if len(own.Values(h.Name)) == 0 {
				r.Header.Add(h.Name, h.Value)
			}
		}
	}
	return t.base.RoundTrip(r)
}

func matchGateway(headers []GatewayHeader, u *url.URL) (out []GatewayHeader) {
	for _, h := range headers {
		if h.host == httpsHost(u) {
			out = append(out, h)
		}
	}
	return out
}

// httpsHost is u's hostname:port, or "" when u is not an https URL.
func httpsHost(u *url.URL) string {
	if u == nil || u.Scheme != "https" || u.Hostname() == "" {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return strings.ToLower(u.Hostname()) + ":" + port
}

// readGatewayHeaders returns every usable http.<https URL>.extraHeader of the global configuration. A URL
// with a path or a user is for part of a host, so it is left to Git. Includes are not followed.
func readGatewayHeaders() (out []GatewayHeader) {
	for _, file := range globalConfigFiles() {
		text, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		cfg := format.New()
		if format.NewDecoder(bytes.NewReader(text)).Decode(cfg) != nil {
			continue // Git reads some files that this refuses, such as one with a [branch.name] section
		}
		for _, sub := range cfg.Section("http").Subsections {
			u, err := url.Parse(sub.Name)
			if err != nil || u.User != nil || strings.Trim(u.Path, "/") != "" || httpsHost(u) == "" {
				continue
			}
			for _, line := range sub.OptionAll("extraHeader") {
				if line == "" { // Git's reset
					out = slices.DeleteFunc(out, func(h GatewayHeader) bool { return h.host == httpsHost(u) })
					continue
				}
				name, value, _ := strings.Cut(line, ":")
				name, value = strings.TrimSpace(name), strings.TrimSpace(value)
				if strings.ContainsFunc(name+value, unicode.IsControl) { // a line break would hide a second header
					continue
				}
				if name != "" && value != "" && !slices.Contains(identityHeaders, strings.ReplaceAll(strings.ToLower(name), "_", "-")) {
					out = append(out, GatewayHeader{name, value, httpsHost(u)})
				}
			}
		}
	}
	return out
}

// globalConfigFiles is where Git looks for the global configuration. The null device is how a
// verifier hides the user's Git settings from Git. Its tools still have to pass the gateway.
func globalConfigFiles() []string {
	if f := os.Getenv("GIT_CONFIG_GLOBAL"); f != "" && f != os.DevNull {
		return []string{f}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	return []string{filepath.Join(xdg, "git", "config"), filepath.Join(home, ".gitconfig")}
}
