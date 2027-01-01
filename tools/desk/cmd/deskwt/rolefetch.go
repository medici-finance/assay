package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Refresh the requested role before the first fetch. Git fetch uses the first
// origin URL; additional URLs do not change the selected fetch destination.
func fetchRoleBase(dir, role, repo, username string) error {
	origins, err := originURLs(dir, false)
	if err != nil {
		return err
	}
	if len(origins) == 0 {
		return deskkit.Unverifiable("origin has no fetch URL", nil)
	}
	origin := origins[0]
	host, networked, err := transportHost(origin)
	if err != nil {
		return deskkit.Refused("refused: cannot resolve role-init fetch transport: " + err.Error())
	}
	if !networked {
		_, err = runGit(dir, "fetch", "--no-tags", "origin", "main")
		return err
	}
	if deskkit.IsSSHTransport(origin) {
		// Same alias resolution and App endpoint as the worktree provisioning step.
		origin = "https://" + host + ":443/" + repo + ".git"
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return deskkit.Refused("refused: role-init requires HTTPS or an SSH origin that resolves to an App HTTPS endpoint; set origin with git remote set-url origin https://<host>/<owner>/<repo>.git and re-run")
	}
	transport, err := roleFetchTransport(dir, origin)
	if err != nil {
		return err
	}
	path, err := roleCredentialPath(role, repo, origin)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "'\r\n") {
		return deskkit.Refused("refused: role-init requires an absolute credential file path without quotes or newlines")
	}
	return fetchRoleHTTPS(dir, role, origin, username, path, transport)
}

var fetchSettings = deskkit.FetchTransport

// Read policy before custody. The configuration snapshot is used solely to
// reject overrides and clear request headers. It is never replayed to Git.
type roleTransport struct {
	git, ca, proxy string
	reset          []string
}

func roleFetchTransport(dir, origin string) (roleTransport, error) {
	var tr roleTransport
	var err error
	tr.git, err = deskkit.SystemGit()
	if err != nil {
		return tr, deskkit.Unverifiable("cannot resolve git for role fetch", err)
	}
	tr.ca, tr.proxy, err = fetchSettings()
	if err != nil {
		return tr, err
	}
	for _, kv := range os.Environ() {
		key, v, _ := strings.Cut(kv, "=")
		key = strings.ToUpper(key)
		if v == "" {
			continue
		}
		switch key {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "GIT_PROXY_COMMAND", "CURL_CA_BUNDLE", "SSL_CERT_FILE", "SSL_CERT_DIR":
			return tr, deskkit.Refused("role fetch requires operator-managed proxy and TLS settings")
		}
		if strings.HasPrefix(key, "GIT_SSL_") || strings.HasPrefix(key, "GIT_PROXY_SSL_") {
			return tr, deskkit.Refused("role fetch refuses inherited TLS settings")
		}
	}
	config, err := runGit(dir, "config", "--null", "--list", "--includes")
	if err != nil {
		return tr, err
	}
	for _, record := range strings.Split(config, "\x00") {
		key, _, _ := strings.Cut(record, "\n")
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "remote.") && strings.HasSuffix(lower, ".proxy") {
			return tr, deskkit.Refused("role fetch refuses remote proxy settings")
		}
		if !strings.HasPrefix(lower, "http.") {
			continue
		}
		suffix := lower[strings.LastIndex(lower, ".")+1:]
		switch suffix {
		case "extraheader", "cookiefile":
			tr.reset = append(tr.reset, "-c", key+"=")
		case "savecookies", "followredirects":
			tr.reset = append(tr.reset, "-c", key+"=false")
		default:
			if !strings.HasPrefix(suffix, "ssl") && !strings.HasPrefix(suffix, "proxy") && suffix != "pinnedpubkey" && suffix != "curloptresolve" {
				continue
			}
			// Only relevant scoped options affect this fetch. Never expand a path
			// before checking whether this endpoint actually uses it.
			args := []string{"config", "--includes", "--get-urlmatch", "http." + suffix, origin}
			r := deskkit.Run(deskkit.ToolCall{Name: tr.git, Args: args, Dir: dir, Start: execCommand})
			if r.ExitCode == 1 {
				continue
			}
			if !r.Failed() && suffix == "sslverify" && strings.EqualFold(strings.TrimSpace(r.Stdout), "true") {
				continue
			}
			return tr, deskkit.Refused("role fetch requires operator-managed proxy and TLS settings")
		}
	}
	return tr, nil
}

func fetchRoleHTTPS(dir, role, origin, username, path string, tr roleTransport) error {
	u, _ := url.Parse(origin)
	home, err := os.MkdirTemp("", "deskwt-fetch-*")
	if err != nil {
		return deskkit.Unverifiable("cannot isolate role fetch home", err)
	}
	defer os.RemoveAll(home)
	env := []string{"PATH=" + deskkit.SystemPath, "HOME=" + home, "USERPROFILE=" + home, "XDG_CONFIG_HOME=" + home, "NETRC=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS="}
	if tr.ca != "" {
		env = append(env, "GIT_SSL_CAINFO="+tr.ca)
	}
	if tr.proxy != "" {
		env = append(env, "HTTPS_PROXY="+tr.proxy)
	}
	args := []string{"-c", "credential.helper=", "-c", "credential.https://" + u.Host + ".helper=" + deskkit.AppTokenHelper(username, path),
		"-c", "credential.username=" + username, "-c", "http.extraHeader=", "-c", "http.cookieFile=", "-c", "http.saveCookies=false", "-c", "http.followRedirects=false"}
	args = append(args, tr.reset...)
	args = append(args, "-c", "http."+origin+".sslVerify=true")
	// Every extra header was cleared above, because one can carry another identity. A gateway's
	// header does not, and the forge cannot be reached without it. Its value stays off argv.
	for i, h := range gitcore.GatewayHeaders(u) {
		name := "DESKWT_GATEWAY_HEADER_" + strconv.Itoa(i)
		env = append(env, name+"="+h.Line())
		args = append(args, "--config-env=http."+origin+".extraHeader="+name)
	}
	// Prove the explicit endpoint is not rewritten to a different transport/host.
	resolved := deskkit.Run(deskkit.ToolCall{Name: tr.git, Args: append(append([]string{}, args...), "ls-remote", "--get-url", origin), Dir: dir, Env: env, Start: execCommand})
	if resolved.Failed() {
		return resolved.Fail(deskkit.ExitUnverifiable, "resolve role fetch endpoint")
	}
	if strings.TrimSpace(resolved.Stdout) != origin {
		return deskkit.Refused("refused: role fetch HTTPS endpoint is rewritten; correct url.*.insteadOf configuration and re-run")
	}
	args = append(args, "fetch", "--no-tags", "--no-recurse-submodules", origin, "+refs/heads/main:refs/remotes/origin/main")
	r := deskkit.Run(deskkit.ToolCall{Name: tr.git, Args: args, Dir: dir, Env: env, Start: execCommand})
	if r.Failed() {
		return r.Fail(deskkit.ExitUnverifiable, "role-init fetch as %s", role)
	}
	return nil
}
