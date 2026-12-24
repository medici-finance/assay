package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/preflight"
)

var hostName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)

// urlKeys are the lists that decide where a worktree fetches from and pushes to.
var urlKeys = []string{"remote.origin.pushurl", "remote.origin.url"}

func helperKey(host string) string { return "credential.https://" + host + ".helper" }

func httpsURL(host, slug string) string { return "https://" + host + ":443/" + slug + ".git" }

// helperUsers are the names that a forge takes a role's token under.
var helperUsers = []string{"x-access-token", "oauth2"}

func helperUser(role string) string {
	if b, bound := kit.EffectiveConfig().RoleBotIdentity(role); bound && b.Forge == kit.ForgeGitLab {
		return helperUsers[1]
	}
	return helperUsers[0]
}

// originURLs lists where git would fetch from, or push to, after its own rewrites.
func originURLs(dir string, push bool) ([]string, error) {
	args := []string{"remote", "get-url", "--all", "origin"}
	if push {
		args = slices.Insert(args, 2, "--push")
	}
	out, err := gitIn(dir, args...)
	if err != nil {
		return nil, err
	}
	var urls []string
	for line := range strings.SplitSeq(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			urls = append(urls, line)
		}
	}
	return urls, nil
}

// hostOf names the host that serves an origin over https. It is "" for one on this machine.
func hostOf(origin string) (string, error) {
	origin = strings.TrimSpace(origin)
	lower := strings.ToLower(origin)
	ssh := forge.SSHTransport(origin)
	if strings.HasPrefix(lower, "file://") || !strings.Contains(origin, "://") && !ssh {
		return "", nil
	}
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		u, err := url.Parse(origin)
		if err != nil {
			return "", errors.New("cannot parse the HTTP(S) origin " + forge.RedactURL(origin))
		}
		if strings.HasSuffix(u.Host, ":") {
			return "", errors.New("an empty HTTP(S) service port is unsupported; origin left unchanged")
		}
		if port := u.Port(); port != "" && (strings.EqualFold(u.Scheme, "http") || port != "443") {
			return "", fmt.Errorf("explicit %s service port %q is unsupported; origin left unchanged", strings.ToUpper(u.Scheme), port)
		}
	}
	host, err := forge.HostOfRemote(origin)
	if err != nil || host == "" {
		return "", errors.New("the origin URL " + forge.RedactURL(origin) + " names no host")
	}
	if ssh && !forge.KnownHost(host) {
		if !hostName.MatchString(host) {
			return "", fmt.Errorf("the SSH host %q in the origin URL is not a plain host name", host)
		}
		real, err := sshHost(host)
		if err != nil {
			return "", fmt.Errorf("cannot resolve the SSH host alias %q to a host (`ssh -G %s`: %v)", host, host, err)
		}
		host = strings.ToLower(real)
	}
	if !hostName.MatchString(host) || !strings.Contains(host, ".") {
		return "", fmt.Errorf("the origin host resolves to %q, which is not a qualified host name an https "+
			"URL can reach (an SSH alias with no HostName, or a local name)", host)
	}
	return host, nil
}

// sshHost asks ssh what an alias stands for. It connects to nothing.
func sshHost(alias string) (string, error) {
	out, err := exec.Command("ssh", "-G", "--", alias).Output()
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), " "); ok && strings.EqualFold(key, "hostname") {
			return strings.TrimSpace(value), nil
		}
	}
	return "", fmt.Errorf("`ssh -G %s` printed no hostname line", alias)
}

// wire makes a worktree fetch and push as the role's App alone, and says what it wrote. Unless it succeeds, the URLs are as
// they were.
func wire(rt, role, slug string) (detail string, err error) {
	refuse := func(why string) (string, error) {
		return "", kit.Refused("refused: could not give the " + role + " role worktree " + rt + " an App-only transport — " + why +
			". A role worktree left on the transport it inherits from the shared checkout fetches with, and may push under, whatever SSH " +
			"key or ambient credential this machine holds rather than the " + role + " App, so provisioning stopped. " +
			"Fix the origin remote of the checkout this was cut from (or its ~/.ssh/config Host block), then re-run.")
	}
	unknown := func(err error, format string, args ...any) (string, error) {
		return "", kit.Unverifiable(fmt.Sprintf(format, args...), err)
	}
	fetch, err := originURLs(rt, false)
	if err != nil {
		return unknown(err, "cannot read the origin fetch URL at %s to wire the App transport", rt)
	}
	if len(fetch) == 0 {
		return unknown(nil, "origin has no URL at %s, so no App transport can be wired", rt)
	}
	host, err := hostOf(fetch[0])
	if err != nil {
		return refuse(err.Error())
	}
	if host == "" {
		push, err := originURLs(rt, true)
		if err != nil {
			return unknown(err, "cannot read the origin push URL at %s", rt)
		}
		if i := slices.IndexFunc(push, forge.SSHTransport); i >= 0 {
			return refuse("origin fetches over git's local transport but pushes to " + forge.RedactURL(push[i]) +
				" over SSH, and there is no https host to replace it with")
		}
		return "transport: local origin (no network transport to wire)", wireHelper(rt, role, slug)
	}

	saved := map[string][]string{}
	for _, key := range urlKeys {
		if saved[key], err = ownValues(rt, key); err != nil {
			return unknown(err, "cannot read the worktree-scoped %s list at %s", key, rt)
		}
	}
	if err := resetHelpers(rt); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			if failed := restoreValues(rt, saved); failed != nil {
				err = fmt.Errorf("%w; restoring the worktree-scoped origin URLs also failed: %v", err, failed)
			}
		}
	}()
	want := httpsURL(host, slug)
	for _, key := range urlKeys {
		if _, err := gitIn(rt, "config", "--worktree", "--replace-all", key, ""); err != nil {
			return unknown(err, "cannot reset the worktree-scoped %s list at %s", key, rt)
		}
		if _, err := gitIn(rt, "config", "--worktree", "--add", key, want); err != nil {
			return unknown(err, "cannot set the worktree-scoped %s at %s", key, rt)
		}
	}
	for i, way := range []string{"push", "fetch"} {
		got, err := originURLs(rt, i == 0)
		if err != nil {
			return unknown(err, "cannot read back the origin %s URL at %s", way, rt)
		}
		if !slices.Equal(got, []string{want}) {
			for i, u := range got {
				got[i] = forge.RedactURL(u)
			}
			return refuse(fmt.Sprintf("after writing a worktree-scoped %s list reset plus %s, git still resolves the %s URL(s) of origin to [%s] "+
				"rather than exactly that one URL (an empty entry resets the list only on git 2.46 or later; a url.*.insteadOf / pushInsteadOf "+
				"rule can also rewrite it)", urlKeys[i], want, way, strings.Join(got, ", ")))
		}
	}
	if err := wireHelper(rt, role, slug); err != nil {
		return "", err
	}
	say("worktree-scoped App transport for origin: fetch and push %s", want)
	return "transport " + want + " (fetch+push, worktree-scoped)", nil
}

// ownValues lists what a worktree's own configuration holds for a key.
func ownValues(rt, key string) ([]string, error) {
	out, err := gitIn(rt, "config", "--worktree", "-z", "--get-all", key)
	if exitedWith(err, 1) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	values := strings.Split(out, "\x00")
	return values[:len(values)-1], nil
}

func restoreValues(rt string, saved map[string][]string) error {
	for _, key := range urlKeys {
		if _, err := gitIn(rt, "config", "--worktree", "--unset-all", key); err != nil && !exitedWith(err, nothingToUnset) {
			return err
		}
		for _, value := range saved[key] {
			if _, err := gitIn(rt, "config", "--worktree", "--add", key, value); err != nil {
				return err
			}
		}
		got, err := ownValues(rt, key)
		if err != nil {
			return err
		}
		if !slices.Equal(got, saved[key]) {
			return fmt.Errorf("the worktree-scoped %s list reads back as %d entries, not the %d saved", key, len(got), len(saved[key]))
		}
	}
	return nil
}

func resetHelpers(rt string) error {
	if _, err := gitIn(rt, "config", "--worktree", "--replace-all", "credential.helper", ""); err != nil {
		return kit.Unverifiable("cannot reset the worktree-scoped credential helper chain at "+rt, err)
	}
	return nil
}

// wireHelper makes git present the role's token, and no other credential, to the host of origin.
func wireHelper(rt, role, slug string) error {
	origin, err := gitIn(rt, "remote", "get-url", "origin")
	if err != nil {
		return kit.Unverifiable("cannot read the origin remote URL at "+rt+" to scope the credential helper", err)
	}
	origin = strings.TrimSpace(origin)
	host, err := forge.HostOfRemote(origin)
	if err != nil || strings.TrimSpace(host) == "" {
		if err := resetHelpers(rt); err != nil {
			return err
		}
		say("origin at %s has no https host (local transport) — no role credential helper wired", rt)
		return nil
	}
	path, err := tokenPath(role, slug, origin)
	if err != nil {
		return err
	}
	if strings.TrimSpace(path) == "" {
		return kit.Unverifiable("the credential resolver returned no token path for the "+role+" role on "+slug, nil)
	}
	if strings.ContainsAny(path, "'\n") {
		return kit.Refused("refused: token path " + path + " cannot be quoted into a credential helper")
	}
	if err := resetHelpers(rt); err != nil {
		return err
	}
	key := helperKey(host)
	if _, err := gitIn(rt, "config", "--worktree", "--replace-all", key, preflight.TokenHelper(helperUser(role), path)); err != nil {
		return kit.Unverifiable("cannot set the host-scoped credential helper ("+key+") at "+rt, err)
	}
	say("host-scoped credential helper set for the %s App (https://%s, token file %s)", role, host, path)
	return nil
}

// pushGate refuses an inherited push URL that would push as whoever holds this machine's ssh key.
func pushGate(dir string) error {
	return forge.PushGate{Tool: tool, Verb: "add", Dir: dir, Notices: os.Stderr,
		Config:   func() (string, error) { return gitIn(dir, "config", "--list", "-z") },
		PushURLs: func() (string, error) { return gitIn(dir, "remote", "get-url", "--push", "--all", "origin") },
	}.Check()
}

func tokenPath(role, slug, origin string) (string, error) {
	c, err := forge.ResolveRoleCredential(role, forge.RepoOf(slug), origin)
	if err != nil {
		return "", err
	}
	return c.Path, nil
}

// fetchMain fetches origin/main with the role's token, never with a credential of this machine.
func fetchMain(dir, role, slug string) error {
	origins, err := originURLs(dir, false)
	if err != nil {
		return err
	}
	if len(origins) == 0 {
		return kit.Unverifiable("origin has no fetch URL", nil)
	}
	origin := origins[0]
	host, err := hostOf(origin)
	if err != nil {
		return kit.Refused("refused: cannot resolve role-init fetch transport: " + err.Error())
	}
	if host == "" {
		_, err = gitIn(dir, "fetch", "--no-tags", "origin", "main")
		return err
	}
	if forge.SSHTransport(origin) {
		origin = httpsURL(host, slug)
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return kit.Refused("refused: role-init requires HTTPS or an SSH origin that resolves to an App HTTPS endpoint; set origin with " +
			"git remote set-url origin https://<host>/<owner>/<repo>.git and re-run")
	}
	path, err := tokenPath(role, slug, origin)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "'\r\n") {
		return kit.Refused("refused: role-init requires an absolute credential file path without quotes or newlines")
	}

	// The fetch runs without this machine's own git configuration, but with what the checkout sees of it, less any credential.
	config, err := gitIn(dir, "config", "--null", "--list", "--includes")
	if err != nil {
		return err
	}
	var carried [][2]string
	add := func(key, value string) { carried = append(carried, [2]string{key, value}) }
	user := helperUser(role)
	args := []string{"-c", "credential.helper=", "-c", helperKey(u.Host) + "=" + preflight.TokenHelper(user, path),
		"-c", "credential.username=" + user, "-c", "http.extraHeader=", "-c", "http.cookieFile=", "-c", "http.saveCookies=false",
		"-c", "http.followRedirects=false"}
	for record := range strings.SplitSeq(config, "\x00") {
		key, value, set := strings.Cut(record, "\n")
		lower := strings.ToLower(key)
		if record == "" || lower == "include.path" || strings.HasPrefix(lower, "includeif.") && strings.HasSuffix(lower, ".path") {
			continue
		}
		if !set {
			value = "true"
		}
		add(key, value)
		if strings.HasPrefix(lower, "http.") {
			switch lower[strings.LastIndex(lower, ".")+1:] {
			case "extraheader", "cookiefile":
				args = append(args, "-c", key+"=")
			case "savecookies", "followredirects":
				args = append(args, "-c", key+"=false")
			}
		}
	}
	for _, option := range []string{"sslcert", "sslkey", "sslcapath", "sslcainfo", "pinnedpubkey"} {
		r := kit.Run(kit.ToolCall{Name: "git", Dir: dir,
			Args: []string{"config", "--null", "--path", "--includes", "--get-urlmatch", "http." + option, origin}})
		if r.ExitCode == 1 {
			continue
		}
		if r.Failed() {
			return r.Fail(kit.ExitUnverifiable, "resolve role fetch TLS paths")
		}
		add("http."+origin+"."+option, strings.TrimSuffix(r.Stdout, "\x00"))
	}
	home, err := os.MkdirTemp("", "deskwt-fetch-*")
	if err != nil {
		return kit.Unverifiable("cannot isolate role fetch home", err)
	}
	defer os.RemoveAll(home)
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		key, _, _ := strings.Cut(strings.ToUpper(kv), "=")
		return slices.Contains([]string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "NETRC"}, key) || strings.HasPrefix(key, "GIT_CONFIG")
	})
	env = append(env, "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+home, "NETRC="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "GIT_CONFIG_COUNT="+strconv.Itoa(len(carried)))
	for i, kv := range carried {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	run := func(rest ...string) kit.ToolRun {
		return kit.Run(kit.ToolCall{Name: "git", Args: append(slices.Clone(args), rest...), Dir: dir, Env: env})
	}
	where := run("ls-remote", "--get-url", origin)
	if where.Failed() {
		return where.Fail(kit.ExitUnverifiable, "resolve role fetch endpoint")
	}
	if strings.TrimSpace(where.Stdout) != origin {
		return kit.Refused("refused: role fetch HTTPS endpoint is rewritten; correct url.*.insteadOf configuration and re-run")
	}
	if r := run("fetch", "--no-tags", "--no-recurse-submodules", origin, "+refs/heads/main:refs/remotes/origin/main"); r.Failed() {
		return r.Fail(kit.ExitUnverifiable, "role-init fetch as %s", role)
	}
	return nil
}
