package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	dispatcherRole = "desk"
	reviewerRole   = "reviewer"
	verifierRole   = "verifier"
	workerRole     = "worker"
)

const (
	claimBinary    = "deskclaim-ref"
	decisionBinary = "deskdecision"
	claimScript    = "tools/dispatch-claim.sh"
	decisionScript = "tools/decision-issue.sh"
	statusgen      = "statusgen"
)

const roleSecretPrefix = "ASSAY_ROLE_SECRET_"

func isRoleSecret(pair string) bool {
	return strings.HasPrefix(strings.ToUpper(pair), roleSecretPrefix)
}

// installed finds a helper where only root can have put it.
func installed(name string) (string, error) {
	path := name
	switch {
	case name == "git":
		path = "/usr/bin/git"
	case !filepath.IsAbs(name):
		if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
			return "", errors.New("invalid tool name")
		}
		path = filepath.Join(kit.DefaultDeskToolsBin, name)
	}
	return path, kit.TrustedExecutable(path)
}

// call runs a helper. It never sees a role secret, nor anything in the environment that could make it run other code.
func call(dir string, env []string, name string, args ...string) kit.ToolRun {
	path, err := installed(name)
	if err != nil {
		err = kit.Unverifiable("cannot verify dispatch helper "+name, err)
		return kit.ToolRun{Name: name, Args: args, Err: err, Stderr: err.Error(), ExitCode: kit.ExitUnverifiable}
	}
	if env == nil {
		env = os.Environ()
	}
	return kit.Run(kit.ToolCall{Name: path, Args: args, Dir: dir,
		Env: kit.ChildEnv(slices.DeleteFunc(slices.Clone(env), isRoleSecret))})
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return cmp.Or(strings.TrimSpace(s), "(no output)")
}

// slugOf reads owner/name off the end of a remote's address, "" if it has no such end.
func slugOf(address string) string {
	s := strings.TrimSuffix(strings.TrimSpace(address), ".git")
	scheme := strings.Index(s, "://")
	colon := strings.Index(s, ":")
	switch {
	case scheme >= 0:
		s = s[scheme+3:]
		s = strings.Trim(s[strings.Index(s, "@")+1:], "/")
	case colon >= 0 && strings.Contains(s[:colon], "@"):
		s = s[colon+1:]
	default:
		s = strings.Trim(s, "/")
	}
	parts := strings.Split(s, "/")
	if len(parts) < 2 {
		return ""
	}
	return strings.Join(parts[len(parts)-2:], "/")
}

func originOf(root string) string {
	r := call(root, nil, "git", "remote", "get-url", "origin")
	if r.Failed() {
		return ""
	}
	return r.Stdout
}

// openForge opens a repository under a role's own credential.
func openForge(slug, role string) (forge.Forge, forge.Repo, error) {
	repo, err := splitSlug(slug)
	if err != nil {
		return nil, repo, err
	}
	f, _, err := forge.Open(repo, role)
	return f, repo, err
}

func splitSlug(slug string) (forge.Repo, error) {
	owner, name, _ := strings.Cut(slug, "/")
	if owner == "" || name == "" {
		return forge.Repo{}, fmt.Errorf("repo %q does not split into owner/name", slug)
	}
	return forge.RepoOf(slug), nil
}

// targetForge says which kind of forge serves a repository, by its slug and the checkout's origin.
func targetForge(slug, root string) (forge.Resolution, error) {
	owner, name, _ := strings.Cut(slug, "/")
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(name) == "" {
		return forge.Resolution{}, unsure(stepClaim, nil, "%q does not parse to an owner/name, so the forge serving it cannot be resolved.", slug)
	}
	return forge.KindForRemote(forge.RepoOf(slug), originOf(root))
}

// stampRole applies the stamps of a kit's agents: a review is dispatched by the reviewer desk, all else by the desk.
func stampRole(o *options) string {
	if o.review() {
		return reviewerRole
	}
	return dispatcherRole
}

// claimRole takes the claim. A verifier desk claims its own work.
func claimRole(o *options) string {
	if o.verifier() {
		if role, _, err := cred.SessionRole(tool); err == nil && role == verifierRole {
			return role
		}
	}
	return stampRole(o)
}

// claimAuth is the credential the claim tool gets: a token file for the binary, an environment for a script. The script
// environment is kept for the decision step too.
type claimAuth struct {
	env, args []string
	source    string

	scriptEnv    []string
	scriptSource string
}

func tokenFile(path string) string {
	if strings.TrimSpace(path) == "" {
		return "the minter named no token path"
	}
	return "token file " + path
}

func authorizeClaim(o *options, repo string, kind forge.Kind, script bool) (claimAuth, error) {
	role := claimRole(o)
	if strings.TrimSpace(string(kind)) == "" {
		target, err := targetForge(repo, o.root)
		if err != nil {
			return claimAuth{}, err
		}
		kind = target.Kind
	}
	if token := strings.TrimSpace(os.Getenv("GH_TOKEN")); token != "" {
		source, err := inheritedToken(o, role, repo, kind, token)
		if err != nil {
			return claimAuth{}, err
		}
		if source != "" {
			return claimAuth{source: source, scriptSource: source}, nil
		}
		_ = os.Unsetenv("GH_TOKEN")
	}
	owner, _, _ := strings.Cut(repo, "/")
	var auth claimAuth
	var path, what string
	if kind == forge.KindGitLab {
		token, file, err := cred.GitLabRoleToken(role)
		if err != nil {
			return claimAuth{}, kit.RefusedWithCause(fmt.Sprintf("step %s: the %s GitLab role PAT for %s could not be read (%s) — so "+
				"the identity the claim would be taken under cannot be established. NO claim was attempted: the claim tool is never "+
				"run on the ambient credential. Provision the role's GitLab PAT custody file, or export "+
				"the role's own GitLab PAT as GH_TOKEN to override deliberately.", stepClaim, role, owner, err), err)
		}
		path, what = file, "GitLab role PAT"
		auth.scriptEnv = append(os.Environ(), "GH_TOKEN="+token, "GITLAB_TOKEN="+token)
		auth.scriptSource = fmt.Sprintf("the %s GitLab role PAT (GH_TOKEN/GITLAB_TOKEN in the child environment, %s)", role, tokenFile(path))
	} else {
		token, file, err := forge.AppToken(role, repo)
		if err != nil {
			return claimAuth{}, unsure(stepClaim, err, "the %s App installation token for %s could not be minted or read (%s): %v — so the "+
				"identity the claim would be taken under cannot be established. NO claim was attempted: the "+
				"claim tool is never run on the ambient `gh` credential (nothing at all in a sandboxed desk "+
				"window, or a human login with no write on the target — the two ways this step failed before "+
				"it minted its own token). Export the role App's own token as GH_TOKEN to override the mint deliberately.",
				role, owner, tokenFile(file), err)
		}
		path, what = file, "App token"
		auth.scriptEnv = append(os.Environ(), "GH_TOKEN="+token)
		auth.scriptSource = fmt.Sprintf("the %s App token (GH_TOKEN in the child environment, %s)", role, tokenFile(path))
	}
	if script {
		auth.env, auth.source = auth.scriptEnv, auth.scriptSource
		return auth, nil
	}
	if strings.TrimSpace(path) == "" {
		if kind == forge.KindGitLab {
			return claimAuth{}, unsure(stepClaim, nil, "the %s GitLab role PAT for %s was read but named no custody file, so it cannot be "+
				"handed to %s as --token-file. NO claim was attempted.", role, owner, claimBinary)
		}
		return claimAuth{}, unsure(stepClaim, nil, "the %s App installation token for %s was minted but the minter named no token file, "+
			"so it cannot be handed to %s as --token-file. NO claim was attempted.", role, owner, claimBinary)
	}
	auth.args = []string{"--token-file", path}
	auth.source = fmt.Sprintf("the %s %s (--token-file, %s)", role, what, tokenFile(path))
	return auth, nil
}

// inheritedToken accepts an exported token only when it is the role's own, and says so; "" means that it is not.
func inheritedToken(o *options, role, repo string, kind forge.Kind, token string) (source string, err error) {
	ignored := func(why string) (string, error) {
		note("NOTICE — step %s: the GH_TOKEN inherited by this process %s. It is "+
			"NOT treated as an operator override and is IGNORED; the %s role token is minted instead (issue 1631: a "+
			"launcher can export an ambient human login there). Export the %s App's own token to override the mint.",
			stepClaim, why, role, role)
		return "", nil
	}
	if kind == forge.KindGitLab {
		own, path, err := cred.GitLabRoleToken(role)
		if err != nil {
			return "", kit.RefusedWithCause(fmt.Sprintf("step %s: a GH_TOKEN is exported in this environment, but on a GitLab repo it is "+
				"honoured only when it IS the %s role's GitLab PAT, and that custody could not be read to compare against (%v). "+
				"The export was NOT used, and NO claim was attempted. Provision the role's GitLab PAT custody "+
				"file, or unset GH_TOKEN.", stepClaim, role, err), err)
		}
		if strings.TrimSpace(own) == token {
			return fmt.Sprintf("the GH_TOKEN exported in this environment (verified: it is the %s GitLab role PAT, %s)", role, tokenFile(path)), nil
		}
		return ignored("is not the " + role + " GitLab role PAT (" + tokenFile(path) + ")")
	}
	want := kit.RoleAppLoginOrEmpty(role)
	owner, name, _ := strings.Cut(repo, "/")
	who, err := forge.TokenIdentity(forge.Repo{Owner: owner, Name: name}, originOf(o.root), token)
	if err != nil {
		return "", unsure(stepClaim, err, "a GH_TOKEN is exported in this environment, but the account it acts as could not be read "+
			"(%v). It is honoured only when it is the %s App's own token (%s), so it was NOT used, and NO claim "+
			"was attempted — the claim is never taken under a credential whose identity cannot be established. "+
			"Unset GH_TOKEN to let this verb mint the %s App token itself.", err, role, want, role)
	}
	login := kit.StripControl(who.Login)
	match, bound := forge.ActsAsRole(who, role)
	if !bound {
		return "", refuse(stepClaim, "a GH_TOKEN is exported in this environment (it acts as %s), but the roster binds no App "+
			"identity to the %s role, so whether it is that role's App cannot be checked. It was NOT used, and "+
			"NO claim was attempted. Bind the role in %s, or unset GH_TOKEN.", login, role, kit.EnvTrustedBotSlugs)
	}
	if match {
		return fmt.Sprintf("the GH_TOKEN exported in this environment (verified: it acts as %s, the %s App)", login, role), nil
	}
	return ignored(fmt.Sprintf("acts as %s, not the %s App (%s)", login, role, want))
}

// claimer runs the claim tool for one dispatch.
type claimer struct {
	o               *options
	tool, key, repo string
	script          bool
	auth            claimAuth
	released        string // what became of the claim, once it was let go
	home            string // a worktree this run made, which goes with the claim
}

func (c *claimer) run(verb, key string, args ...string) kit.ToolRun {
	return call(c.o.root, c.auth.env, c.tool, slices.Concat([]string{verb, key, "--repo", c.repo}, args, c.auth.args)...)
}

// The minutes after which a claim with no progress is stale.
const (
	claimedTTL    = 20
	dispatchedTTL = 120
)

// staleHolder reads the state and the age off a holder's row. An age it cannot read makes no claim stale.
func staleHolder(row string) (stale bool, state string, age int) {
	noted, text := false, ""
	for _, word := range strings.Fields(row) {
		noted = noted || strings.HasPrefix(word, "note=")
		if v, ok := strings.CutPrefix(word, "state="); ok && !noted && state == "" {
			state = strings.ToLower(v)
		}
		if v, ok := strings.CutPrefix(word, "age="); ok {
			text = v
		}
	}
	digits, ok := strings.CutSuffix(text, "m")
	n, err := strconv.Atoi(digits)
	if !ok || strings.Trim(digits, "0123456789") != "" || err != nil {
		return false, state, -1
	}
	return state == "dispatched" && n >= dispatchedTTL || state == "claimed" && n >= claimedTTL, state, n
}

func (c *claimer) acquire() error {
	if _, err := installedClaim(c.tool, c.script); err != nil {
		return unsure(stepClaim, err, "the claim tool %s is not available, so no durable claim can be taken. A claim this verb "+
			"cannot place is NOT permission to proceed — a machine-local lock would serialise two "+
			"dispatchers on one machine and nothing at all across two, which is the case that double-dispatches.", c.tool)
	}
	var args []string
	if c.o.ref != "" && !c.script {
		args = append(args, "--review-run", c.o.ref)
	}
	if c.o.branch != "" {
		args = append(args, "--branch", c.o.branch)
	}
	r := c.run("acquire", c.key, args...)
	if !r.Failed() {
		return nil
	}
	if kit.ExitStatusOf(r.Err) != kit.ExitRefused {
		return r.FailVerbatim(kit.ExitUnverifiable, fmt.Sprintf("step %s: the claim on %s could not be established (%s) — fail closed, "+
			"NEVER 'assume free'.", stepClaim, c.key, r.Said()))
	}
	show := c.run("show", c.key)
	holder, row, alias := firstLine(show.Stdout), "", ""
	for line := range strings.SplitSeq(show.Stdout, "\n") {
		if f := strings.Fields(strings.TrimPrefix(line, "dispatch-claim: ")); row == "" && len(f) >= 2 && f[0] == "HELD" && f[1] == c.key {
			holder, row = line, line
		}
		if alias == "" && strings.Contains(line, "ALIAS-HELD ") {
			alias = strings.TrimSpace(line)
		}
	}
	const never = "This verb never steals: breaking a live claim is a deliberate, auditable act with a stated reason, and it " +
		"belongs to a human or to the claim tool's own steal verb."
	free := strings.Contains(show.Stdout, "FREE "+c.key)
	if alias != "" && !show.Failed() && free {
		return refuse(stepClaim, "%s is already claimed by a LIVE holder under another spelling of the same PR — "+
			"do not proceed. Existing claim: %s. "+never, c.key, alias)
	}
	if show.Failed() && kit.ExitStatusOf(show.Err) == kit.ExitUnverifiable {
		return refuse(stepClaim, "the claim tool refused to acquire %s (%s) and its `show` could not read the claim set or "+
			"another spelling of the same PR (%s). A collision cannot be ruled out — unverifiable, NOT a "+
			"key error. Re-run once the forge read recovers.", c.key, r.Said(), firstLine(show.Stderr+show.Stdout))
	}
	if show.Failed() || strings.TrimSpace(show.Stdout) == "" || free {
		return refuse(stepClaim, "the claim tool refused to acquire %s (%s). No live holder was read (show: %s), so "+
			"this is a claim-acquire error, NOT a collision — fix the key or the invocation and re-run.", c.key, r.Said(), holder)
	}
	if stale, state, age := staleHolder(row); stale {
		return refuse(stepClaim, "%s is held by a STALE claim (state=%s age=%dm, past its TTL) — a dead "+
			"dispatcher's claim, NOT a live holder. It is reclaimable: the claim tool reclaims a "+
			"stale claim on its next `acquire`, so re-run; if it persists (its branch is still in "+
			"flight, a branch-as-claim the tool keeps) reclaim deliberately with `%s steal %s "+
			"--repo %s --reason <why>%s`. If you reclaim an unlaunched lease, release it in that session before rerunning "+
			"dispatch (see --help). Existing claim: %s.",
			c.key, state, age, c.tool, c.key, c.repo, credHint(c.tool, claimRole(c.o), c.repo, os.Getenv("DESK_LOOP")), holder)
	}
	return refuse(stepClaim, "%s is already claimed by a LIVE holder — do not proceed. Existing claim: %s. "+never, c.key, holder)
}

func installedClaim(tool string, script bool) (string, error) {
	if script {
		_, err := os.Stat(tool)
		return tool, err
	}
	return installed(tool)
}

// credHint is what a claim command in a message or a prompt needs to authenticate; a script takes its own login.
func credHint(tool, role, repo, loop string) string {
	if tool != claimBinary {
		return ""
	}
	role = cmp.Or(role, dispatcherRole)
	override := ""
	if reason := cred.CrossRoleReason(loop, "a deskdispatch claim command", role); reason != "" {
		override = fmt.Sprintf(" --cross-role %q", reason)
	}
	return fmt.Sprintf(` --token-file "$(desktoken --no-rotate %s --repo %s%s)"`, role, repo, override)
}

// release lets the claim go once, with the worktree this run made, and says what became of both.
func (c *claimer) release() string {
	if c.released != "" {
		return c.released
	}
	if r := c.run("release", c.key); r.Failed() {
		c.released = "NOT released (release failed: " + r.Said() + ") — release it by hand: " + c.tool + " release " + c.key + " --repo " +
			c.repo + credHint(c.tool, claimRole(c.o), c.repo, os.Getenv("DESK_LOOP"))
		return c.released
	}
	c.released = "released"
	if c.home != "" {
		if r := call(c.o.root, nil, "deskwt", "remove", c.home); r.Failed() {
			c.released += "; its worktree " + c.home + " was NOT removed (" + r.Said() + ") — remove it with " + removeCommand(c.home)
		} else {
			c.released += "; its worktree " + c.home + " was removed"
		}
		c.home = ""
	}
	return c.released
}

// settle ends a dispatch that failed after its claim: the claim goes, and the error says so.
func (c *claimer) settle(err error) error {
	if err == nil {
		return nil
	}
	note := ""
	if c.released == "" {
		note = fmt.Sprintf(" The dispatch claim %s was %s, so a re-run is not refused behind it.", c.key, c.release())
	}
	if c.home != "" {
		note += fmt.Sprintf(" The worktree %s this run created is still in place; reclaim it with %s once the claim is released. "+
			"Cleanup is needed before reusing this directory name; review passes use fresh names.", c.home, removeCommand(c.home))
	}
	if de, ok := err.(*kit.DeskError); ok && note != "" {
		with := *de
		with.Msg += note
		return &with
	}
	if note == "" {
		return err
	}
	return fmt.Errorf("%w%s", err, note)
}

func removeCommand(path string) string {
	windows := runtime.GOOS == "windows"
	if strings.ContainsAny(path, " \t\r\n'\"`$;&|()<>*?[]{}!#~") || !windows && strings.Contains(path, `\`) {
		quote := `'"'"'`
		if windows {
			quote = "''"
		}
		path = "'" + strings.ReplaceAll(path, "'", quote) + "'"
	}
	return "`deskwt remove " + path + "`"
}
