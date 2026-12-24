package preflight

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// coldMint asks a fresh process with a bare environment for the role's credential.
func (e *envelope) coldMint() Check {
	if e.gitlab {
		return e.minted(cred.GitLabColdCustody(e.role))
	}
	return e.minted(e.mintGitHub(e.role))
}

// minted judges the token file that a mint named.
func (e *envelope) minted(path string, err error) Check {
	c := Check{Name: ColdMint, State: Failed, Refs: "#794 #567"}
	good := "cold mint ok ("
	c.Remediation = "put the desk-tools bin dir on PATH and point " + kit.EnvConfigHome +
		" at the directory holding <role>-app.pem and apps.env, then re-run preflight"
	if e.gitlab {
		c.Refs = "#655 #794"
		good = "gitlab cold custody ok, rotate-on-mint ready ("
		c.Remediation = "provision the role's GitLab PAT 0600 as gitlab-" + e.role +
			".token on the App-credential search path (set " + kit.EnvConfigHome + " to that directory), and " +
			"set GITLAB_API_BASE to your REST v4 base (self-hosted: https://gitlab.example.com/api/v4; " +
			"gitlab.com SaaS: https://gitlab.com/api/v4) — the GitLab custody path needs no GitHub App private key"
	}
	switch {
	case err != nil:
		c.Detail = kit.OneLine(err.Error())
		says := func(s string) bool { return strings.Contains(err.Error(), s) }
		if e.gitlab && (says("could not stat") || says("could not read")) || !e.gitlab && kit.IsUnverifiable(err) && says("could not run") {
			c.State = Unknown
		}
		return c
	case strings.TrimSpace(path) == "" && e.gitlab:
		return Check{ColdMint, Unknown, "the GitLab custody check reported success but named no token file",
			"run `desktoken --forge gitlab " + e.role + "` by hand and read its stdout — it must print the token file PATH", c.Refs, ""}
	case strings.TrimSpace(path) == "":
		return Check{ColdMint, Unknown, "the mint reported success but named no token file",
			"re-run `desktoken " + e.role + "` by hand and read its stdout — it must print the token cache PATH", "#794", ""}
	}
	e.tokenPath = path
	return Check{Name: ColdMint, State: Clean, Detail: good + path + ")", Refs: c.Refs}
}

var mintEnv = []string{"HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "PATH", kit.EnvConfigHome, "TMPDIR",
	"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR"}

func (e *envelope) mintGitHub(role string) (string, error) {
	bin, err := exec.LookPath("desktoken")
	if err != nil {
		return "", kit.Refused("desktoken is not on PATH: " + err.Error())
	}
	args := []string{role}
	if e.repo != "" {
		args = append(args, "--repo", e.repo)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = []string{}
	for _, k := range mintEnv {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	out, err := cmd.Output()
	if ee, ok := err.(*exec.ExitError); ok {
		msg := or(kit.OneLine(string(ee.Stderr)), "desktoken "+role+" exited "+strconv.Itoa(ee.ExitCode()))
		return "", kit.Unverifiable("cold mint refused: "+msg, nil)
	} else if err != nil {
		return "", kit.Unverifiable("could not run desktoken "+role+": "+kit.OneLine(err.Error()), nil)
	}
	text := strings.TrimRight(string(out), "\n")
	return strings.TrimSpace(text[strings.LastIndexByte(text, '\n')+1:]), nil
}

// duties are the permissions every role needs at level write.
var duties = [][2]string{
	{"pull_requests", "PR comment / review (#571)"},
	{"issues", "file and comment on issues"},
	{"contents", "land commits (Evidence, status)"},
}

func (e *envelope) appScopes() Check {
	c := Check{Name: AppScopes, State: Unknown, Refs: "#571"}
	if e.gitlab {
		return Check{AppScopes, NotApplicable,
			"gitlab credential: this check reads a GitHub App installation grant, which a GitLab PAT does not " +
				"have — a PAT's scopes are set by the group owner at provisioning and are not observable offline " +
				"from a mint grant (GitLab records no per-mint permission sidecar), so the GitHub grant check does " +
				"not apply to a GitLab PAT",
			"confirm at the GitLab group's Access Tokens page (Settings → Access Tokens) that the " + e.role + " PAT " +
				"carries the scopes its duties need (api / write_repository); this is an out-of-band human check, " +
				"not something the offline preflight can verify",
			"#655, #671", ""}
	}
	if e.tokenPath == "" {
		c.Detail = "no token was minted, so no grant could be read"
		c.Remediation = "fix the " + ColdMint + " check first — scopes are read from the mint's recorded grant"
		return c
	}
	granted, err := readGrant(e.tokenPath + ".perms")
	age := grantAge(e.tokenPath + ".perms")
	if err != nil {
		c.Detail = kit.OneLine(err.Error()) + age
		c.Remediation = "re-mint FRESH with `desktoken " + e.role + " --fresh` so the grant sidecar is (re)written next to the " +
			"token cache; after any installation permission change the cached token still carries the old " +
			"grant — re-mint fresh"
		return c
	}
	if len(granted) == 0 {
		c.Detail = "the recorded grant is empty" + age
		c.Remediation = "re-mint FRESH with `desktoken " + e.role + " --fresh`; if the grant is still empty the installation grants " +
			"nothing and needs its permissions set (after any installation permission change the cached token " +
			"still carries the old grant — re-mint fresh)"
		return c
	}
	var missing []string
	for _, d := range duties {
		switch level := granted[d[0]]; strings.ToLower(strings.TrimSpace(level)) {
		case "write", "admin":
		case "":
			missing = append(missing, d[0]+"=(not granted) (want write, for "+d[1]+")")
		default:
			missing = append(missing, d[0]+"="+level+" (want write, for "+d[1]+")")
		}
	}
	if len(missing) > 0 {
		c.State, c.Detail = Failed, "granted scopes do not cover the role's duties: "+strings.Join(missing, "; ")+age
		c.Remediation = "add the missing permission to the " + e.role + " App's INSTALLATION (both installs) and accept the " +
			"permission-update prompt, THEN re-mint FRESH with `desktoken " + e.role + " --fresh` — after any " +
			"installation permission change the cached token still carries the old grant, so a plain re-mint is " +
			"a no-op; this check compares the granted scopes against the role's rostered duty set"
		return c
	}
	c.State, c.Detail = Clean, fmt.Sprintf("all %d rostered duties covered", len(duties))+age
	return c
}

func grantAge(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	d := time.Since(fi.ModTime())
	if d < time.Minute {
		return fmt.Sprintf(" (grant sidecar recorded %ds ago)", int(d.Seconds()))
	}
	return fmt.Sprintf(" (grant sidecar recorded %dm ago)", int(d.Minutes()))
}

// readGrant splits the flat object a mint writes; what is not flat is refused or misread as ever.
func readGrant(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("no recorded grant at %s: %w", path, err)
	}
	s := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
		return nil, errors.New("recorded grant is not a JSON object")
	}
	out := map[string]string{}
	body := strings.TrimSpace(s[1 : len(s)-1])
	if body == "" {
		return out, nil
	}
	bare := func(s string) string { return strings.Trim(strings.TrimSpace(s), `"`) }
	for pair := range strings.SplitSeq(body, ",") {
		k, v, ok := strings.Cut(pair, ":")
		if !ok {
			return nil, fmt.Errorf("recorded grant has a malformed entry %q", strings.TrimSpace(pair))
		}
		if bare(k) == "" {
			return nil, errors.New("recorded grant has an empty permission name")
		}
		out[bare(k)] = bare(v)
	}
	return out, nil
}

var (
	rejection = regexp.MustCompile(`(?i)(permission denied|denied to |\b403\b|\b401\b|authentication failed|not authorized|resource not accessible|protected branch|pre-receive hook declined|refusing to allow|blocked by|permission to .* denied)`)
	address   = regexp.MustCompile(
		`[A-Za-z][A-Za-z0-9+.-]*://(?:\[[0-9A-Fa-f:.]+(?:%[\w.-]+)?\]|[^\s"'<>,|;()\[\]:]|:\d)*` +
			`|(?:[\w-]+(?:\.[\w-]+)+|localhost|\[[0-9A-Fa-f:.]+(?:%[\w.-]+)?\]):\d+\b`)
)

const listTimeout = 45 * time.Second

// writeTransport lists the landing repository as the role. It writes nothing.
func (e *envelope) writeTransport() Check {
	c := Check{Name: WriteTransport, Refs: "#823"}
	inconclusive := func(detail string) Check {
		c.State, c.Detail = Unknown, "probe inconclusive: "+kit.OneLine(detail)
		c.Remediation = "ensure the landing repo is named (a " + e.remote + " remote naming owner/name, or an explicit repo), " +
			"its forge is listed in ASSAY_REPO_FORGES, and the role's credential can be minted"
		return c
	}
	if e.repo == "" {
		return inconclusive("no landing repo resolved (no owner/name slug from the remote or the request)")
	}
	origin := ""
	if r, err := git.Open(e.dir); err == nil {
		origin, _ = r.AnyRemoteURL(e.remote)
	}
	remote, _, err := forge.GitRemote(e.repo, e.role, origin)
	if err != nil {
		return inconclusive("no git endpoint for " + e.repo + " as " + e.role + ": " + err.Error())
	}
	type listed struct {
		refs []*plumbing.Reference
		err  error
	}
	done := make(chan listed, 1)
	go func() {
		refs, err := remote.Refs()
		done <- listed{refs, err}
	}()
	select {
	case got := <-done:
		if got.err == nil {
			c.State, c.Detail = Clean, "landing transport reachable for "+e.repo+" ("+listedDetail(got.refs)+")"
			return c
		}
		text := kit.OneLine(got.err.Error())
		if !errors.Is(got.err, transport.ErrAuthenticationRequired) && !errors.Is(got.err, transport.ErrAuthorizationFailed) &&
			!rejection.MatchString(address.ReplaceAllString(text, " ")) {
			return inconclusive(text)
		}
		c.State, c.Detail = Failed, "landing transport REJECTED for "+e.repo+": "+text
		c.Remediation = "STOP — do not retry under another identity. Obtain the access for THIS identity " +
			"(or run in a permission mode that admits the desk's landing verbs) and re-run preflight"
		return c
	case <-time.After(listTimeout):
		return inconclusive("List of " + forge.RedactUserinfo(remote.URL) + " did not answer within " + listTimeout.String())
	}
}

func listedDetail(refs []*plumbing.Reference) string {
	head, branch := "", ""
	for _, r := range refs {
		if r.Name() == plumbing.HEAD && r.Type() == plumbing.SymbolicReference {
			head = r.Target().String()
		}
		if branch == "" && r.Name().IsBranch() {
			branch = r.Name().String()
		}
	}
	d := fmt.Sprintf("authenticated List answered: %d refs", len(refs))
	if head = or(head, branch); head != "" {
		d += ", " + head
	}
	return kit.OneLine(d)
}

var noreply = regexp.MustCompile(`^(\d+)\+(.+)@users\.noreply\.github\.com$`)

func (e *envelope) commitIdentity() Check {
	const envSlugs, envEmails = kit.EnvTrustedBotSlugs, kit.EnvGitLabSessionEmails
	c := Check{Name: CommitIdentity, State: Unknown, Refs: "#638"}
	b, bound := kit.EffectiveConfig().RoleBotIdentity(e.role)
	if !bound {
		c.Detail = "the roster binds no App to role " + e.role
		c.Remediation = "add " + e.role + "=<forge>:<slug-or-login>[:<id>] to " + envSlugs + " in " + kit.ConfigHomePath()
		return c
	}
	want := b.CommitEmail()
	set := "git -C " + e.dir + " config user.email " + want
	switch {
	case want != "":
		c.Remediation = set
	case b.Forge == kit.ForgeGitLab:
		c.Remediation = "commit as the session / implementer identity — set this worktree's user.email to a GitLab " +
			"user address listed in " + envEmails + " — OR, to commit AS the service account, " +
			"set it to the " + b.Slug + " GitLab service-account noreply address " +
			"(service_account_group_<group-id>_<suffix>@noreply.<host>) provisioned for it"
	default:
		c.Remediation = "pin the bot USER id in " + envSlugs + " for " + b.Slug +
			", then set this worktree's user.email to the resulting noreply address"
	}
	fail := func(detail string) Check { c.State, c.Detail = Failed, detail; return c }
	clean := func(detail string) Check { c.State, c.Detail, c.Remediation = Clean, detail, ""; return c }

	email := strings.TrimSpace(os.Getenv("GIT_AUTHOR_EMAIL"))
	if email == "" {
		out, err := gitOut(e.dir, "config", "--get", "user.email")
		if err != nil {
			c.Detail = kit.OneLine("no commit author email: git config user.email is unset in " + e.dir)
			return c
		}
		email = strings.TrimSpace(out)
	}
	if email == "" {
		return fail("no commit author email is configured")
	}
	m := noreply.FindStringSubmatch(email)
	if b.Forge == kit.ForgeGitLab {
		switch {
		case kit.GitLabSessionEmailAllowed(email):
			return clean("commit email " + email + " is an explicitly trusted GitLab session / " +
				"implementer address (" + envEmails + "); the role service account (" + b.Slug +
				") is the API-write identity, not the commit author")
		case b.AcceptsCommitEmail(email):
			return clean("commit email is the GitLab service-account noreply form (" + email +
				"); the group id and per-account suffix are not derivable from the roster, so the shape is the " +
				"tightest available check")
		case m != nil:
			return fail("commit email " + email + " is the GitHub noreply form, but role's identity is a GitLab service " +
				"account — a GitHub-shaped address for a GitLab entry lands the commit under no GitLab identity")
		}
		return fail("commit email " + email + " is neither an explicitly trusted GitLab session / implementer address " +
			"(" + envEmails + ") nor the role service-account noreply form " +
			"(service_account_group_<group-id>_<suffix>@noreply.<host>)")
	}
	switch {
	case want == "":
		c.Detail = "the roster pins no BOT USER id for " + b.Slug
		c.Remediation = "pin it: " + envSlugs + " entry " + e.role + "=github:" + b.Slug +
			":<bot-user-id> (the bot USER id, from `gh api /users/" + b.Slug + "[bot]`)"
		return c
	case strings.EqualFold(email, want):
		return clean("commit email carries the bot USER id (" + want + ")")
	case m == nil:
		return fail("commit email " + email + " is not the App noreply form")
	}
	if id, err := kit.AppID(e.role); err == nil && strings.TrimSpace(id) == m[1] {
		return fail("commit email prefix " + m[1] + " is the APP id, not the bot USER id — commits land account-UNLINKED (author.login=null)")
	}
	if !strings.EqualFold(m[2], b.Slug+"[bot]") {
		return fail("commit email names " + m[2] + ", but role " + e.role + " is bound to " + b.Slug + "[bot]")
	}
	return fail("commit email prefix " + m[1] + " is neither the bot USER id (" + strconv.FormatInt(b.ID, 10) + ") nor a recognised id")
}

func gitOut(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output()
	return string(out), err
}

const ambientTimeout = 15 * time.Second

func runGh(bin string, args ...string) (out string, timedOut bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), ambientTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = time.Second
	raw, err := cmd.Output()
	return strings.TrimSpace(string(raw)), ctx.Err() != nil, err
}

var (
	errNoIdentity = errors.New("no usable ambient human identity")
	errStored     = errors.New("a stored gh credential is still reachable")
)

// ambientLogin asks gh who it would act as.
func ambientLogin() (string, error) {
	const loggedOut = "gh is not logged in"
	bin, err := exec.LookPath("gh")
	if err != nil {
		return "", fmt.Errorf("gh is not on PATH: %v", err)
	}
	login, late, err := runGh(bin, "api", "user", "-q", ".login")
	if err == nil {
		return login, nil
	}
	if late {
		return "", fmt.Errorf("gh api user did not answer within %s", ambientTimeout)
	}
	ee, ok := err.(*exec.ExitError)
	if !ok {
		return "", fmt.Errorf("could not run gh api user: %v", kit.OneLine(err.Error()))
	}
	stderr := kit.OneLine(string(ee.Stderr))
	says := func(s string) bool { return strings.Contains(strings.ToLower(stderr), s) }
	switch {
	case says("rate limit"):
	case says("(http 401)"):
		return "", fmt.Errorf("%w: the ambient credential authenticates as no one: HTTP 401 on /user", errNoIdentity)
	case says("(http 403)"):
		return "", fmt.Errorf("%w: the ambient credential is not a user: HTTP 403 on /user, an App/integration token", errNoIdentity)
	case ee.ExitCode() == 4 || says("gh auth login"): // gh's "authentication required"
		token, late, err := runGh(bin, "auth", "token")
		_, refused := err.(*exec.ExitError)
		switch {
		case late:
			return "", fmt.Errorf("gh reports not logged in, and gh auth token did not answer within %s, so a stored "+
				"credential could not be ruled out", ambientTimeout)
		case err != nil && !refused:
			return "", fmt.Errorf("gh reports not logged in, and gh auth token could not run: %v", kit.OneLine(err.Error()))
		case err == nil && token != "":
			return "", fmt.Errorf("%w: gh api user reports not logged in, but gh auth token still returns a stored "+
				"credential (an OS-keyring login read past an empty config dir, say) that a wrapper resolving gh auth "+
				"token into GH_TOKEN hands back to the next gh", errStored)
		}
		return "", fmt.Errorf("%w: %s", errNoIdentity, loggedOut)
	}
	return "", fmt.Errorf("gh api user failed: %s", stderr)
}

const clearAmbient = "clear the ambient gh credential for desk shells — unset GITHUB_TOKEN/GH_ENTERPRISE_TOKEN " +
	"and export GH_TOKEN as the role's minted App token (the cache file `desktoken <role>` prints), which outranks " +
	"every stored gh login; an empty GH_CONFIG_DIR alone is not enough, because `gh auth token` still returns an " +
	"OS-keyring login from an empty config dir, and a verb shim whose gh wrapper hands that to gh as GH_TOKEN brings the human back. " +
	"Never log a human in, or switch the operator's own gh account, to clear this"

// ambientIdentity checks that neither gh nor git would act as anyone but the role.
func (e *envelope) ambientIdentity() Check {
	c := Check{Name: AmbientID, State: Unknown, Refs: "#1527 #1798"}
	if e.gitlab {
		c.State = NotApplicable
		c.Detail = "gitlab credential: the ambient-identity check reads a GitHub `gh` login and matches the origin " +
			"credential helper against a minted GitHub App token, neither of which a GitLab desk uses — the " +
			"GitLab credential envelope is covered by the cold-mint custody check (PAT custody, read-only)"
		c.Remediation = "confirm out of band that the interactive git credential for this host is the operator's own, not a " +
			"service account, and that the origin credential helper reads the provisioned GitLab PAT"
		return c
	}
	cfg := kit.EffectiveConfig()
	login, err := ambientLogin()
	login = strings.ToLower(login)
	slug := strings.TrimSuffix(login, "[bot]")
	_, bot := cfg.Bots[slug]
	_, ident := cfg.BotIdents[slug]
	identity := ""
	switch {
	case errors.Is(err, errNoIdentity):
		identity = "no usable ambient human identity (" + kit.OneLine(strings.TrimPrefix(err.Error(), errNoIdentity.Error()+": ")) + ")"
	case errors.Is(err, errStored):
		c.Detail, c.Remediation = kit.OneLine(err.Error()), clearAmbient+"; then re-run preflight"
		return c
	case err != nil:
		c.Detail = "could not read the ambient gh identity: " + kit.OneLine(err.Error())
		c.Remediation = "run `gh api user` by hand in this same shell and read its answer — a not-logged-in gh and an " +
			"HTTP 401/403 already count as no ambient human identity, so what blocked the read is something " +
			"else (gh missing from PATH, a timeout, a server or rate-limit error); fix that and re-run preflight"
		return c
	case login == "":
		identity = "no ambient gh identity is set (nothing to fall through to)"
	case bot || ident || kit.LooksLikeBot(login):
		c.State = Failed
		c.Detail = "the ambient gh login is " + login + ", a bot/App slug — a tool fall-through would post " +
			"as a bot and dodge the App-token mint"
		c.Remediation = clearAmbient + "; if the bot credential is the interactive gh login rather than " +
			"a token variable, log that bot account out of gh"
		return c
	default:
		identity = "ambient gh login is a human (" + login + ", warned)"
		whose := "that human"
		if login == strings.ToLower(strings.TrimSpace(cfg.Bless.Login)) {
			whose = "that human — the blessing login, so a stray write would land under the maintainer's name"
		}
		c.Notice = "WARNING: the ambient gh login is " + login + ", a human — a tool that falls through to the " +
			"ambient credential would act as " + whose + ". Desk writes use minted App tokens and need no " +
			"ambient login: " + clearAmbient
	}
	if e.tokenPath == "" {
		c.Detail = "no App token was minted, so the credential helper cannot be matched against it"
		c.Remediation = "fix the " + ColdMint + " check first — the credential-helper match reads the minted token path"
		return c
	}
	other, err := otherCredentials(e.dir, e.remote, e.tokenPath)
	switch {
	case err != nil:
		c.Detail = "credential-helper resolution: " + kit.OneLine(err.Error())
		c.Remediation = "list the helper chain by hand (`git -C " + e.dir + " config --show-origin --get-regexp " +
			"'^credential\\.'` against every URL `git -C " + e.dir + " remote get-url --push --all " + e.remote +
			"` prints) and confirm every applicable helper is the App token helper and no netrc entry answers " +
			"for the host"
	case other != "":
		c.State = Failed
		c.Detail = "the credential helper chain (and any credential git presents ahead of it) for the " + e.remote +
			" push URL is not solely the minted App token (" + kit.OneLine(other) +
			") — the write-transport probe and a real push could disagree, the probe-green/push-red split"
		c.Remediation = "reset the helper chain for the " + e.remote + " URL with an empty credential.helper entry, then add only the " +
			"desk's App-token helper after it; remove any embedded URL credential, Authorization extraHeader or netrc " +
			"entry for it, and check every push URL the remote lists"
	default:
		c.State = Clean
		c.Detail = identity + " and every credential source git consults for the " + e.remote + " push URL is the minted App token"
	}
	return c
}

// otherCredentials says what besides the role's token git could present on a push to any URL of the remote.
func otherCredentials(dir, remote, tokenPath string) (why string, err error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("git is not on PATH")
	}
	if strings.TrimSpace(remote) == "" {
		remote = "origin"
	}
	out, err := gitOut(dir, "remote", "get-url", "--push", "--all", remote)
	if err != nil {
		return "", fmt.Errorf("no remote named %s in %s", remote, dir)
	}
	urls := slices.DeleteFunc(strings.Split(out, "\n"), func(u string) bool { return strings.TrimSpace(u) == "" })
	if len(urls) == 0 {
		return "", fmt.Errorf("the %s remote in %s lists no push URL", remote, dir)
	}
	var unknown error
	for i, u := range urls {
		prefix := ""
		if len(urls) > 1 {
			prefix = fmt.Sprintf("push URL %d of %d: ", i+1, len(urls))
		}
		p := push{dir, strings.TrimSpace(u), forge.RedactUserinfo(strings.TrimSpace(u))}
		why, err := p.otherCredential(tokenPath)
		if err != nil && unknown == nil {
			unknown = errors.New(prefix + forge.RedactUserinfo(err.Error()))
		} else if err == nil && why != "" {
			return prefix + forge.RedactUserinfo(why), nil
		}
	}
	return "", unknown
}
