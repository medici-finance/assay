package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func originURL() (string, error) {
	top, err := kit.Toplevel(".")
	if err != nil {
		return "", err
	}
	r, err := git.Open(top)
	if err != nil {
		return "", err
	}
	return forge.SlugURL(r, "origin", true)
}

// openLease reaches the claims of repo on the forge that this checkout's origin is on, with the caller's own token.
func openLease(repo, tokenFile string, origin func() (string, error)) (claimref.Store, error) {
	owner, name, _ := strings.Cut(repo, "/")
	if owner == "" || name == "" {
		return nil, fmt.Errorf("repo %q is not an owner/name slug", repo)
	}
	raw, err := origin()
	if err != nil {
		return nil, fmt.Errorf("cannot determine claim forge host from origin: %w", err)
	}
	host, err := forge.HostOfRemote(raw)
	if err != nil || !forge.BareHost(host) {
		return nil, errors.New("claim origin has no valid ASCII forge hostname")
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return nil, errors.New("claim origin URL is malformed")
		}
		if u.Scheme == "https" && u.Port() != "" && u.Port() != "443" {
			return nil, errors.New("claim store requires the default HTTPS port")
		}
	}
	if forge.SSHTransport(raw) {
		if host, err = sshHost(host); err != nil {
			return nil, err
		}
	}
	kind, host, err := forge.KindFromHost(repo, host)
	if err != nil {
		return nil, err
	}
	token, err := readToken(strings.TrimSpace(tokenFile))
	if err != nil {
		return nil, err
	}
	r := git.Remote{URL: "https://" + host + "/" + owner + "/" + name + ".git", User: "x-access-token", Token: token}
	if kind == forge.KindGitLab {
		r.User = "oauth2"
	}
	return &claimref.Lease{Remote: r, Host: host, Trace: trace}, nil
}

func readToken(path string) (string, error) {
	if path == "" {
		for _, env := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GITLAB_TOKEN"} {
			if v := strings.TrimSpace(os.Getenv(env)); v != "" {
				return v, nil
			}
		}
		return "", errors.New("no forge token: pass --token-file <0600 file> or set GH_TOKEN/GITHUB_TOKEN/GITLAB_TOKEN")
	}
	fi, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("cannot stat --token-file %s: %w", path, err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("--token-file %s is not a regular file (mode %s)", path, fi.Mode())
	}
	if perm := fi.Mode().Perm(); runtime.GOOS != "windows" && perm&0o077 != 0 {
		return "", fmt.Errorf("--token-file %s is group/world accessible (mode %s); it must be 0600", path, perm)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("cannot read --token-file %s: %w", path, err)
	}
	token := strings.TrimSpace(string(b))
	if token == "" {
		return "", fmt.Errorf("--token-file %s is empty", path)
	}
	return token, nil
}

// sshHost resolves a Host alias of ssh_config. A name with a dot is a real host already.
func sshHost(host string) (string, error) {
	h := strings.TrimSpace(host)
	if h == "" || strings.ContainsAny(h, ".:") {
		return h, nil
	}
	if strings.HasPrefix(h, "-") {
		return "", fmt.Errorf("origin host %q looks like an SSH config Host alias, but it starts with %q, which is never a "+
			"legitimate Host name and is refused outright rather than risked as an argument to `ssh -G` "+
			"(an alias shaped like an ssh flag, e.g. -oProxyCommand=..., is an argv-injection attempt, not "+
			"a real Host block). Point origin at the real forge host directly.", h, "-")
	}
	resolved, err := askSSH(h)
	if err != nil {
		return "", fmt.Errorf("origin host %q looks like an SSH config Host alias (no dot, so it cannot be a DNS name), but "+
			"it could not be resolved to a real hostname: tried `ssh -G -- %s` and got: %s. Add a Host "+
			"block for %s in ~/.ssh/config with a HostName, or point origin at the real forge host "+
			"directly.", h, h, err.Error(), h)
	}
	if !forge.BareHost(resolved) {
		return "", errors.New("SSH alias did not resolve to a bare forge hostname")
	}
	return forge.NormalizeHost(resolved)
}

func askSSH(alias string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ssh", "-G", "--", alias).Output()
	if err != nil {
		return "", fmt.Errorf("ssh -G -- %s: %w", alias, err)
	}
	for line := range strings.Lines(string(out)) {
		if h, ok := strings.CutPrefix(strings.Trim(line, " \t\r\n"), "hostname "); ok {
			if h = strings.Trim(h, " \t\r\n"); h != "" {
				return h, nil
			}
		}
	}
	return "", fmt.Errorf("ssh -G -- %s printed no hostname line", alias)
}

func trace(r git.PushReceipt) {
	if !kit.TraceEnabled() {
		return
	}
	ref := kit.Scrub(r.Ref)
	if len(ref) > 256 {
		ref = ref[:256] + "..."
	}
	fmt.Fprintln(os.Stderr, kit.Scrub(fmt.Sprintf("deskclaim-ref trace: ref=%q old=%s new=%s advertised=%s pack_sha256=%s "+
		"pack_bytes=%d pack_objects=%d caps=%q phase=%s verdict=%s http_status=%d request_id=%q", ref, r.Old, r.New, r.Advertised,
		r.PackSHA256, r.PackBytes, r.PackObjects, r.Capabilities, r.Phase, r.Verdict, r.HTTPStatus, r.RequestID)))
}
