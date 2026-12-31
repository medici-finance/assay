package main

// transport.go — role worktrees' shared App TRANSPORT (#861, #1994).
//
// THE FAULT. A linked worktree reads its remote from the SHARED .git/config. When that config
// carries an SSH `remote.origin.url` (or an operator's deliberate `remote.origin.pushurl`
// sentinel that points nowhere), every worktree cut from it inherits both: its push goes
// nowhere — or, worse, out over SSH under whatever key the machine's agent holds, a human's —
// and its fetch authenticates with the operator's SSH key. The refusal in
// deskkit/pushtransport.go stops a bot session from pushing over that; this file is the other
// half: `deskwt add --role` and `role-init` give role worktrees their own App-only
// transport, so there is nothing to refuse.
//
// WHAT IS WRITTEN, all at WORKTREE scope (extensions.worktreeConfig — the shared checkout's
// config is never touched):
//
//   - remote.origin.pushurl = ""  then  https://<host>:443/<owner>/<name>.git
//   - remote.origin.url     = ""  then  the same URL
//   - the role App's credential helper, host-scoped (wireRoleCredential, role-init's writer —
//     the deskkit.AppTokenHelper shape once that lands, so the preflight's credential-chain
//     check and this writer cannot drift apart).
//
// WHY THE EMPTY ENTRY. Both keys are MULTI-VALUED, and a worktree-scoped value is APPENDED to
// the shared ones rather than replacing them: fetch keeps using the FIRST url (the shared SSH
// one), and a push fans out to EVERY pushurl (the shared sentinel as well). git (2.46+) reads
// an empty value as "reset the list built so far", so an empty entry at worktree scope — the
// last scope git reads — clears the shared values and leaves exactly the one https URL. An
// older git keeps the empty value as a URL of its own; the read-back below catches that and
// refuses, rather than trusting that the reset took.
//
// WHY `:443`. A machine that prefers SSH commonly rewrites `https://<host>/` to SSH with a
// global `url.<ssh>.insteadOf`. The explicit default port leaves the URL git connects to
// unchanged, but it no longer starts with `https://<host>/`, so that rewrite does not catch it.
// The credential helper still matches: git normalises the default port away before matching
// `credential.https://<host>`.
//
// FAIL CLOSED. What git ITSELF resolves is read back afterwards (`git remote get-url [--push]
// --all origin`, insteadOf applied): exactly the one https URL for fetch and for push, or the
// operation is REFUSED (`add` rolls back; `role-init` retains a reusable worktree).
// Inherited transport is the fault: writing config does not prove the transport is right.
// Any failure after the URL writes — the read-back refusal, or a credential that cannot be
// resolved — restores the worktree-scoped URL lists this call replaced, and the inherited
// helper chain is cleared before the first URL write and stays cleared, so a retained
// worktree never pairs the App URL with an ambient credential.

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// transportHostRe bounds a host this file will write into a URL and hand to `ssh -G`: a DNS
// name, no userinfo, no port, no leading dash (so it can never read as an option).
var transportHostRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)

// sshConfigHostname resolves an SSH host ALIAS to the host it connects to, by asking ssh
// itself (`ssh -G`, which prints the evaluated client config and exits — it opens no
// connection). A checkout whose origin is `git@<alias>:owner/name` names a Host block, not a
// host an https URL can reach; the `hostname` line is the real one. Package var ONLY as a test
// seam, so a fixture never depends on the machine's ~/.ssh/config.
var sshConfigHostname = func(alias string) (string, error) {
	out, err := execCommand("ssh", "-G", "--", alias).Output()
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), " "); ok && strings.EqualFold(k, "hostname") {
			return strings.TrimSpace(v), nil
		}
	}
	return "", fmt.Errorf("`ssh -G %s` printed no hostname line", alias)
}

// roleCredUser is the username the role's credential helper answers with: a GitHub App
// installation token authenticates as `x-access-token`, a GitLab token as `oauth2` — read from
// the same roster entry the commit identity was, exactly as role-init reads it.
func roleCredUser(role string) string {
	if ident, bound := deskkit.EffectiveConfig().RoleBotIdentity(role); bound && ident.Forge == deskkit.ForgeGitLab {
		return "oauth2"
	}
	return "x-access-token"
}

// roleCredUsers are the only usernames roleCredUser returns.
var roleCredUsers = []string{"x-access-token", "oauth2"}

// roleTransportURL is the one https URL wireRoleTransport writes, after an empty reset entry,
// into both origin URL lists.
func roleTransportURL(host, repo string) string { return "https://" + host + ":443/" + repo + ".git" }

// roleHelperKey is the host-scoped key wireRoleCredential writes the App helper under.
func roleHelperKey(host string) string { return "credential.https://" + host + ".helper" }

// originURLs is what git ITSELF resolves for origin in dir — every fetch url (push=false) or
// every push url (push=true), url.<base>.insteadOf / pushInsteadOf applied.
func originURLs(dir string, push bool) ([]string, error) {
	args := []string{"remote", "get-url", "--all", "origin"}
	if push {
		args = []string{"remote", "get-url", "--push", "--all", "origin"}
	}
	out, err := runGit(dir, args...)
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			urls = append(urls, l)
		}
	}
	return urls, nil
}

// transportHost answers which https host reaches the repository origin's fetch url names.
// networked is false for git's local transport (a path, or file://), which carries no key and
// consults no credential helper, so there is no transport to replace.
func transportHost(raw string) (host string, networked bool, err error) {
	s := strings.TrimSpace(raw)
	lower := strings.ToLower(s)
	switch {
	case strings.HasPrefix(lower, "file://"):
		return "", false, nil
	case strings.Contains(s, "://"):
		// A scheme URL: https/http/git/ssh. HostOfRemote drops userinfo and port.
	case !deskkit.IsSSHTransport(s):
		return "", false, nil // a bare path (or a Windows drive path): local transport
	}
	// The existing helper is scoped to the default HTTPS service. Reject other
	// services before provisioning changes either remote URL list or resolves credentials.
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		u, perr := url.Parse(s)
		if perr != nil {
			return "", true, fmt.Errorf("cannot parse the HTTP(S) origin %s", deskkit.RedactRemoteURL(s))
		}
		if strings.HasSuffix(u.Host, ":") {
			return "", true, fmt.Errorf("an empty HTTP(S) service port is unsupported; origin left unchanged")
		}
		if port := u.Port(); port != "" && (strings.EqualFold(u.Scheme, "http") || port != "443") {
			return "", true, fmt.Errorf("explicit %s service port %q is unsupported; origin left unchanged", strings.ToUpper(u.Scheme), port)
		}
	}
	h, herr := deskkit.HostOfRemote(s)
	if herr != nil || h == "" {
		return "", true, fmt.Errorf("the origin URL %s names no host", deskkit.RedactRemoteURL(s))
	}
	if deskkit.IsSSHTransport(s) && !deskkit.IsWellKnownForgeHost(h) {
		// An SSH host is often an ALIAS (a ~/.ssh/config Host block carrying the key), which
		// no https URL can reach. Resolve it the way ssh would.
		if !transportHostRe.MatchString(h) {
			return "", true, fmt.Errorf("the SSH host %q in the origin URL is not a plain host name", h)
		}
		real, serr := sshConfigHostname(h)
		if serr != nil {
			return "", true, fmt.Errorf("cannot resolve the SSH host alias %q to a host (`ssh -G %s`: %v)", h, h, serr)
		}
		h = strings.ToLower(strings.TrimSpace(real))
	}
	if !transportHostRe.MatchString(h) || !strings.Contains(h, ".") {
		return "", true, fmt.Errorf("the origin host resolves to %q, which is not a qualified host name an https "+
			"URL can reach (an SSH alias with no HostName, or a local name)", h)
	}
	return h, true, nil
}

// transportRefusal is the ONE refusal shape for a role worktree whose App transport could not
// be established: named, exit 5. The caller owns rollback and its reporting.
func transportRefusal(target, role, why string) error {
	return deskkit.Refused(fmt.Sprintf(
		"refused: could not give the %s role worktree %s an App-only transport — %s. A role worktree left on "+
			"the transport it inherits from the shared checkout fetches with, and may push under, whatever SSH "+
			"key or ambient credential this machine holds rather than the %s App, so provisioning stopped. "+
			"Fix the origin remote of the checkout this was cut from (or its "+
			"~/.ssh/config Host block), then re-run.",
		role, target, why, role))
}

// wireRoleTransport gives a new or reused role worktree its own App-only transport (see the
// file header), then proves it by reading back what git itself resolves. It returns a one-line
// detail for the audit line and stderr; errors stop provisioning before preflight. A reused
// worktree must be preserved because it may contain existing work.
func wireRoleTransport(target, role, repo string) (detail string, err error) {
	fetch, err := originURLs(target, false)
	if err != nil {
		return "", deskkit.Unverifiable("cannot read the origin fetch URL at "+target+" to wire the App transport", err)
	}
	if len(fetch) == 0 {
		return "", deskkit.Unverifiable("origin has no URL at "+target+", so no App transport can be wired", nil)
	}
	host, networked, herr := transportHost(fetch[0])
	if herr != nil {
		return "", transportRefusal(target, role, herr.Error())
	}

	if !networked {
		// git's local transport carries no key and consults no helper — nothing to replace.
		// The PUSH list is judged on its own, though: a local fetch url does not make an SSH
		// pushurl safe.
		push, perr := originURLs(target, true)
		if perr != nil {
			return "", deskkit.Unverifiable("cannot read the origin push URL at "+target, perr)
		}
		for _, u := range push {
			if deskkit.IsSSHTransport(u) {
				return "", transportRefusal(target, role, "origin fetches over git's local transport but pushes to "+
					deskkit.RedactRemoteURL(u)+" over SSH, and there is no https host to replace it with")
			}
		}
		if rerr := dropInheritedCredentials(target, ""); rerr != nil {
			return "", rerr
		}
		if werr := wireRoleCredential(target, role, repo, roleCredUser(role)); werr != nil {
			return "", werr
		}
		return "transport: local origin (no network transport to wire)", nil
	}

	// PARTIAL-WRITE SAFETY. From here on the URL lists are rewritten BEFORE the credential
	// helper is wired, so a later failure (a write error, a read-back refusal, a credential
	// that cannot be resolved) must not leave the worktree pointing at the App URL with the
	// inherited helper chain still answering for it. Two independent layers:
	//   1. the inherited unscoped helper chain, and every credential.* key a copied
	//      config.worktree brought under another spelling, is cleared at worktree scope FIRST,
	//      before the App URL exists, and is NOT restored on failure — whatever happens below,
	//      no ambient credential answers inside this worktree;
	//   2. the worktree-scoped URL lists are snapshotted now and restored on any failure, so a
	//      retained worktree goes back to the push destination it had before this call.
	saved := map[string][]string{}
	for _, key := range transportURLKeys {
		vals, serr := worktreeValues(target, key)
		if serr != nil {
			return "", deskkit.Unverifiable("cannot read the worktree-scoped "+key+" list at "+target, serr)
		}
		saved[key] = vals
	}
	if rerr := dropInheritedCredentials(target, roleHelperKey(host)); rerr != nil {
		return "", rerr
	}
	if _, rerr := runGit(target, "config", "--worktree", "--replace-all", "credential.helper", ""); rerr != nil {
		return "", deskkit.Unverifiable("cannot reset the worktree-scoped credential helper chain at "+target, rerr)
	}
	provisioned := false
	defer func() {
		if provisioned {
			return
		}
		if rerr := restoreWorktreeValues(target, saved); rerr != nil {
			err = fmt.Errorf("%w; restoring the worktree-scoped origin URLs also failed: %v", err, rerr)
		}
	}()

	httpsURL := roleTransportURL(host, repo)
	for _, key := range transportURLKeys {
		if _, werr := runGit(target, "config", "--worktree", "--replace-all", key, ""); werr != nil {
			return "", deskkit.Unverifiable("cannot reset the worktree-scoped "+key+" list at "+target, werr)
		}
		if _, werr := runGit(target, "config", "--worktree", "--add", key, httpsURL); werr != nil {
			return "", deskkit.Unverifiable("cannot set the worktree-scoped "+key+" at "+target, werr)
		}
	}

	// Read back what git ITSELF now resolves. Exactly one URL, the https one, for each
	// direction — anything else (an older git that kept the empty entry, an insteadOf or
	// pushInsteadOf that rewrote the new URL) is the inherited transport still in play.
	for _, push := range []bool{true, false} {
		dir, key := "fetch", "remote.origin.url"
		if push {
			dir, key = "push", "remote.origin.pushurl"
		}
		got, rerr := originURLs(target, push)
		if rerr != nil {
			return "", deskkit.Unverifiable("cannot read back the origin "+dir+" URL at "+target, rerr)
		}
		if len(got) != 1 || got[0] != httpsURL {
			shown := make([]string, len(got))
			for i, u := range got {
				shown[i] = deskkit.RedactRemoteURL(u)
			}
			return "", transportRefusal(target, role, fmt.Sprintf(
				"after writing a worktree-scoped %s list reset plus %s, git still resolves the %s URL(s) of "+
					"origin to [%s] rather than exactly that one URL (an empty entry resets the list only on "+
					"git 2.46 or later; a url.*.insteadOf / pushInsteadOf rule can also rewrite it)",
				key, httpsURL, dir, strings.Join(shown, ", ")))
		}
	}

	if werr := wireRoleCredential(target, role, repo, roleCredUser(role)); werr != nil {
		return "", werr
	}
	fmt.Fprintln(os.Stderr, "deskwt: worktree-scoped App transport for origin: fetch and push "+httpsURL)
	provisioned = true
	return "transport " + httpsURL + " (fetch+push, worktree-scoped)", nil
}

// transportURLKeys are the two multi-valued origin URL lists wireRoleTransport rewrites.
var transportURLKeys = []string{"remote.origin.pushurl", "remote.origin.url"}

// worktreeValues returns key's values at WORKTREE scope only, in order, empty entries kept
// (an empty entry is the list reset, so it is part of the state). An unset key is an empty
// list, not an error.
func worktreeValues(target, key string) ([]string, error) {
	out, err := runGit(target, "config", "--worktree", "-z", "--get-all", key)
	if err != nil {
		var de *deskkit.DeskError
		if errors.As(err, &de) && de.ExitStatus == 1 {
			return nil, nil // git config: the key is not set
		}
		return nil, err
	}
	vals := strings.Split(out, "\x00")
	return vals[:len(vals)-1], nil // -z terminates every value, so the last field is empty
}

// restoreWorktreeValues puts each key's worktree-scoped list back to the snapshot and proves
// it by reading it back. It touches worktree scope only, never the shared checkout's config.
func restoreWorktreeValues(target string, saved map[string][]string) error {
	for _, key := range transportURLKeys {
		if _, err := runGit(target, "config", "--worktree", "--unset-all", key); err != nil {
			var de *deskkit.DeskError
			if !errors.As(err, &de) || de.ExitStatus != 5 { // 5: nothing to unset
				return err
			}
		}
		for _, v := range saved[key] {
			if _, err := runGit(target, "config", "--worktree", "--add", key, v); err != nil {
				return err
			}
		}
		got, err := worktreeValues(target, key)
		if err != nil {
			return err
		}
		if !slices.Equal(got, saved[key]) {
			return fmt.Errorf("the worktree-scoped %s list reads back as %d entries, not the %d saved", key, len(got), len(saved[key]))
		}
	}
	return nil
}
