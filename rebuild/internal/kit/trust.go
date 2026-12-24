package kit

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// BotIdentity is one App or service account of the roster.
type BotIdentity struct {
	Forge         ForgeKind
	ForgeInferred bool // the entry named no forge, so github was assumed
	Slug          string
	ID            int64
}

// AcceptedLogins are the forms in which the forge renders this account, the usual one first.
func (b BotIdentity) AcceptedLogins() []string {
	if b.Forge == ForgeGitLab {
		return []string{b.Slug}
	}
	return []string{b.Slug + "[bot]", "app/" + b.Slug}
}

func (b BotIdentity) PrimaryLogin() string { return b.AcceptedLogins()[0] }

var gitlabServiceAccount = regexp.MustCompile(`^service_account_group_[0-9]+_[0-9a-z]+@noreply\.[a-z0-9.-]+$`)

// CommitEmail is the address this account commits under, or "" when the roster cannot derive it.
func (b BotIdentity) CommitEmail() string {
	if b.Forge == ForgeGitLab || b.ID == 0 {
		return ""
	}
	return fmt.Sprintf("%d+%s[bot]@users.noreply.github.com", b.ID, b.Slug)
}

func (b BotIdentity) AcceptsCommitEmail(email string) bool {
	if b.Forge == ForgeGitLab {
		return gitlabServiceAccount.MatchString(lower(email))
	}
	return b.ID != 0 && strings.EqualFold(strings.TrimSpace(email), b.CommitEmail())
}

func (c Config) RoleBotIdentity(role string) (BotIdentity, bool) {
	b, ok := c.BotIdents[c.RoleBots[lower(role)]]
	return b, ok
}

// BoundRoles are the desk roles the roster binds to an account.
func (c Config) BoundRoles() []string {
	if !c.Configured() {
		return nil
	}
	return SortedKeys(c.RoleBots)
}

func IsAllowedRepo(repo string) bool {
	c := EffectiveConfig()
	if _, ok := c.Repos[repo]; ok {
		return true
	}
	owner, _ := SplitRepo(repo)
	return owner != "" && in(owner, c.RepoPatterns...)
}

// CIRequired defaults to true for a repo the roster does not list by name.
func CIRequired(repo string) bool {
	p, ok := EffectiveConfig().Repos[repo]
	return !ok || p.CIRequired
}

func RepoVisibility(repo string) Visibility { return EffectiveConfig().Repos[repo].Visibility }

// VisibilityRiskClassed: everything but a repo stated to be private needs the stricter review.
func VisibilityRiskClassed(repo string) bool { return RepoVisibility(repo) != VisibilityPrivate }

func AllowedRepos() []string { return SortedKeys(EffectiveConfig().Repos) }

// AllowedRepoScope is AllowedRepos plus the owner/* patterns.
func AllowedRepoScope() []string {
	out := AllowedRepos()
	for _, p := range EffectiveConfig().RepoPatterns {
		out = append(out, p+"/*")
	}
	return out
}

func ScanRepos() []string { return EffectiveConfig().ScanRepos }

// VisibilityDrift compares the roster's visibilities with what the forge answered.
func VisibilityDrift(observed map[string]string) []string {
	var out []string
	policies := EffectiveConfig().Repos
	for _, repo := range SortedKeys(policies) {
		want := policies[repo].Visibility
		raw, seen := observed[repo]
		switch got := ParseVisibility(raw); {
		case !seen:
			out = append(out, fmt.Sprintf("%s: NOT OBSERVED — configured %q could not be checked "+
				"(an unchecked repo is drift, never a pass)", repo, want))
		case want == VisibilityUnknown:
			out = append(out, fmt.Sprintf("%s: configured visibility is UNSET (fails closed, so every PR "+
				"is risk-classed); the API says %q — state it in ASSAY_ALLOWED_REPOS", repo, raw))
		case got == VisibilityUnknown:
			out = append(out, fmt.Sprintf("%s: API returned unrecognised visibility %q (configured %q) — "+
				"only \"public\"/\"private\"/\"internal\" are understood", repo, raw, want))
		case got != want:
			out = append(out, fmt.Sprintf("%s: DRIFT — configured %q, API says %q", repo, want, got))
		}
	}
	for _, repo := range SortedKeys(observed) {
		if _, ok := policies[repo]; !ok {
			out = append(out, fmt.Sprintf("%s: observed but NOT in the allowed repo set — "+
				"the caller and the configured set disagree", repo))
		}
	}
	return out
}

// RosterUnconfiguredError explains why nothing is trusted, or is nil when the roster is usable.
func RosterUnconfiguredError() error {
	c := EffectiveConfig()
	if c.Configured() {
		return nil
	}
	detail := or(problemText(c.Problems, "\n  - "), fmt.Sprintf("%s and %s are unset", EnvBlessLogin, EnvTrustedLogins))
	return fmt.Errorf("the trust roster is NOT CONFIGURED, so nothing is trusted and nothing can be "+
		"blessed (fail closed):\n  - %s\nSource consulted: %s (class %s).\n"+
		"CI: set the repository or organization Actions variables %s / %s / %s.\n"+
		"Locally: write them to %s, mode 0600 — write-class tools do NOT read the environment.",
		detail, c.Source, c.Class, EnvBlessLogin, EnvTrustedLogins, EnvTrustedBotSlugs, ConfigHomePath())
}

// BoardScopeError refuses a sweep over no repositories: an empty sweep is not an empty board.
func BoardScopeError() error {
	c := EffectiveConfig()
	if err := RosterUnconfiguredError(); err != nil || len(c.Repos) > 0 {
		return err
	}
	return Unverifiable(fmt.Sprintf(
		"COULD-NOT-CHECK: the allowed-repo set is EMPTY, so this read swept ZERO repos and knows nothing (#489).\n"+
			"  An empty sweep is not an empty board: reporting it as one turns \"I read nothing\" "+
			"into \"there is nothing\", and a tombstone rule built on that difference then "+
			"announces every remembered PR as merged.\n"+
			"  The rest of the roster IS loaded (bless/trusted-logins are set), which is why "+
			"nothing else complained — %s answers a question about TRUST, not about SCOPE.\n"+
			"Source consulted: %s (class %s).\n"+
			"CI: set the repository or organization Actions variable %s.\n"+
			"Locally: add it to %s, mode 0600 — write-class tools do NOT read the environment.\n"+
			"Format: owner/name[:ci|:no-ci][:public|:private|:internal], or owner/* to admit every repo "+
			"under owner (IsAllowedRepo only — see allowedRepos's doc comment), comma-separated.",
		EnvBlessLogin, c.Source, c.Class, EnvAllowedRepos, ConfigHomePath()), nil)
}

// ScanScopeError is BoardScopeError for the issue lane's own repo list.
func ScanScopeError() error {
	c := EffectiveConfig()
	if err := RosterUnconfiguredError(); err != nil || len(c.ScanRepos) > 0 {
		return err
	}
	return Unverifiable(fmt.Sprintf(
		"COULD-NOT-CHECK: the intake SCAN scope is EMPTY, so the issue lane swept ZERO repos "+
			"and knows nothing (#777, #489 doctrine).\n"+
			"  An empty sweep is not an empty board: reporting it as \"(no open issues across owned "+
			"repos)\" turns \"I read nothing\" into \"there is nothing\", so a front door owning 200+ "+
			"open issues reads as clean-and-empty at exit 0.\n"+
			"  The rest of the roster IS loaded (trust and %s are set), which is why nothing else "+
			"complained — %s is a DISTINCT key from the write boundary, and only it feeds the issue "+
			"lane's read surface (statusgen's --scan-issues reads the identical key).\n"+
			"Source consulted: %s (class %s).\n"+
			"CI: set the repository or organization Actions variable %s.\n"+
			"Locally: add it to %s, mode 0600 — write-class tools do NOT read the environment.\n"+
			"Format: comma-separated owner/name repo slugs.",
		EnvAllowedRepos, EnvScanRepos, c.Source, c.Class, EnvScanRepos, ConfigHomePath()), nil)
}

func repoAlias(repo string) RepoAlias {
	m := EffectiveConfig().RepoAliases
	if a, ok := m[repo]; ok {
		return a
	}
	return m[repo[strings.LastIndex(repo, "/")+1:]]
}

func RepoShortLabel(repo string) string {
	return or(repoAlias(repo).Short, repo[strings.LastIndex(repo, "/")+1:])
}

func RepoProductGroup(repo string) string {
	owner, _, _ := strings.Cut(repo, "/")
	return or(repoAlias(repo).Product, owner)
}

func TrustedAuthor(login string) bool {
	c := EffectiveConfig()
	return c.Configured() && c.Logins[strings.ToLower(login)]
}

func (c Config) mappedHuman(login string) bool {
	for _, mapped := range c.HumanLogins {
		if mapped == login {
			return true
		}
	}
	return false
}

// TrustedPublicAuthor accepts only accounts whose identity a stranger could check: Apps and mapped humans.
func TrustedPublicAuthor(login string) bool {
	c, l := EffectiveConfig(), lower(login)
	if !c.Configured() || l == "" {
		return false
	}
	slug, app := strings.CutSuffix(l, "[bot]")
	if !app {
		slug, app = strings.CutPrefix(l, "app/")
	}
	_, known := c.Bots[slug]
	return app && known || c.mappedHuman(l)
}

func TrustedHumanAuthor(login string) bool {
	c, l := EffectiveConfig(), lower(login)
	return c.Configured() && !LooksLikeBot(l) && l != "" && (l == c.Bless.Login || c.mappedHuman(l))
}

const (
	VerifyGateLabel = "verify-gate"
	forgeActionsBot = "github-actions[bot]"
)

// VerifyGateCardCommentAdmitted lets the forge's own Actions account write on a verify-gate card only.
func VerifyGateCardCommentAdmitted(authorLogin string, labels []string) bool {
	if !EffectiveConfig().Configured() || lower(authorLogin) != forgeActionsBot {
		return false
	}
	for _, l := range labels {
		if lower(l) == VerifyGateLabel {
			return true
		}
	}
	return false
}

// pinnedID is the numeric id the roster holds for a login in the form a forge rendered it.
func (c Config) pinnedID(login string) int64 {
	l := strings.ToLower(login)
	if id, ok := c.Humans[l]; ok {
		return id
	}
	if b, ok := c.BotIdents[l]; ok && b.Forge == ForgeGitLab {
		return b.ID
	}
	if slug, ok := strings.CutSuffix(l, "[bot]"); ok {
		return c.Bots[slug]
	}
	if slug, ok := strings.CutPrefix(l, "app/"); ok {
		return c.Bots[slug]
	}
	return 0
}

// admitID: a trusted login is refused when the forge reported an id other than the pinned one, or any id at all
// when none is pinned. Without a reported id the answer is unseen.
func admitID(trusted bool, pinned, observed int64, unseen bool) bool {
	if !trusted {
		return false
	}
	if observed == 0 {
		return unseen
	}
	return pinned > 0 && observed == pinned
}

func TrustedAuthorID(login string, id int64) bool {
	return admitID(TrustedAuthor(login), EffectiveConfig().pinnedID(login), id, true)
}

// TrustedContentAuthor is for text read back from a forge: a person must also come with an id.
func TrustedContentAuthor(login string, id int64) bool {
	return admitID(TrustedAuthor(login), EffectiveConfig().pinnedID(login), id, isForgeBot(strings.ToLower(login)))
}

func IsBlessAuthority(login string) bool {
	c := EffectiveConfig()
	return c.Configured() && strings.EqualFold(login, c.Bless.Login)
}

func IsBlessAuthorityID(login string, id int64) bool {
	return admitID(IsBlessAuthority(login), EffectiveConfig().Bless.ID, id, true)
}

// IsBlessAuthorityIDStrict also refuses when the forge reported no id.
func IsBlessAuthorityIDStrict(login string, id int64) bool {
	return admitID(IsBlessAuthority(login), EffectiveConfig().Bless.ID, id, false)
}

func BlessAuthorityLogin() string {
	if c := EffectiveConfig(); c.Configured() {
		return c.Bless.Login
	}
	return ""
}

func TrustedLogins() []string { return SortedKeys(EffectiveConfig().Logins) }

// ContentEvent is a comment or review on an item.
type ContentEvent struct {
	Author    string
	AuthorID  int64
	CreatedAt time.Time
	EditedAt  time.Time
	ForgeBot  bool `json:",omitempty"` // the forge itself says the author is a bot
}

// Blessed reports whether the blessing authority spoke after the last untrusted change to the item.
func Blessed(bodyEditedAt time.Time, events []ContentEvent) bool {
	c := EffectiveConfig()
	if !c.Configured() {
		return false
	}
	var at, untrusted time.Time
	for _, e := range events {
		// The forge calling an asserted "human" a bot overrules the roster's assertion.
		_, asserted := c.AssertedHumans[lower(e.Author)]
		overruled := asserted && e.ForgeBot
		if !overruled && IsBlessAuthorityIDStrict(e.Author, e.AuthorID) && e.CreatedAt.After(at) {
			at = e.CreatedAt
		}
		if overruled || !TrustedContentAuthor(e.Author, e.AuthorID) {
			untrusted = latest(untrusted, e.CreatedAt, e.EditedAt)
		}
	}
	return !at.IsZero() && bodyEditedAt.Before(at) && untrusted.Before(at)
}

func latest(ts ...time.Time) time.Time {
	var out time.Time
	for _, t := range ts {
		if t.After(out) {
			out = t
		}
	}
	return out
}

func ItemTrustedEvents(authorLogin string, bodyEditedAt time.Time, events []ContentEvent) bool {
	return TrustedAuthor(authorLogin) || Blessed(bodyEditedAt, events)
}

// RoleAppLogin is the login of the account bound to a desk role.
func RoleAppLogin(role string) (login string, ok bool) {
	c := EffectiveConfig()
	b, bound := c.RoleBotIdentity(role)
	if !c.Configured() || !bound {
		return "", false
	}
	return b.PrimaryLogin(), true
}

func RoleAppLoginOrEmpty(role string) string {
	if login, ok := RoleAppLogin(role); ok {
		return login
	}
	return "(unbound role " + strings.ToLower(role) + ")"
}

func RoleBound(role string) bool {
	_, ok := RoleAppLogin(role)
	return ok
}

func RequireRole(role string) error {
	if RoleBound(role) {
		return nil
	}
	r := strings.ToLower(role)
	return fmt.Errorf("the desk role %q is NOT BOUND to any App: %s carries no %s= prefix "+
		"(or the roster is unconfigured), so this tool cannot tell which App's action counts. "+
		"Refusing rather than comparing against an empty identity — an empty identity MATCHES a "+
		"deleted GitHub author. Source consulted: %s.", r, EnvTrustedBotSlugs, r, EffectiveConfig().Source)
}

// RoleBotCommitIdentity is the git identity of a role bound to a GitHub App with a known id.
func RoleBotCommitIdentity(role string) (name, email string, ok bool) {
	c := EffectiveConfig()
	b, _ := c.RoleBotIdentity(role)
	if !c.Configured() || b.CommitEmail() == "" {
		return "", "", false
	}
	return b.PrimaryLogin(), b.CommitEmail(), true
}

// RoleGitLabCommitIdentity is the git identity of a role bound to a GitLab account. The address cannot be
// derived, so it refuses unless the roster says which address is this role's.
func RoleGitLabCommitIdentity(role string) (name, email string, err error) {
	r, c, path := lower(role), EffectiveConfig(), ConfigHomePath()
	b, bound := c.RoleBotIdentity(r)
	refuse := func(format string, a ...any) (string, string, error) {
		return "", "", Refusedf("refused: role "+r+" is "+format, a...)
	}
	if !c.Configured() || !bound || b.Forge != ForgeGitLab {
		return refuse("not bound to a GitLab identity in a configured roster (%s in %s)", EnvTrustedBotSlugs, path)
	}
	own := func(rest string, a ...any) (string, string, error) {
		return refuse("a GitLab identity (%s)"+rest, append([]any{b.Slug}, a...)...)
	}
	if c.GitLabRoleEmailsProblem != "" {
		return own(", but %s is invalid and was not applied — %s. Refusing rather than stamping an address that may belong to "+
			"another role; fix the value in %s", EnvGitLabRoleEmails, c.GitLabRoleEmailsProblem, path)
	}
	if e, ok := c.GitLabRoleEmails[r]; ok {
		return b.Slug, e, nil
	}
	if len(c.GitLabSessionEmails) == 0 {
		return own("; its service-account commit email (service_account_group_<group-id>_<suffix>@noreply.<host>) embeds a "+
			"group id and per-account suffix the roster does not carry, so it cannot be constructed — and it "+
			"must NOT fall back to the GitHub noreply shape. Bind this role's own address in "+
			"%s (%s=<address>), or configure the trusted GitLab session / implementer "+
			"commit address in %s (the two-identity mechanism), in %s", EnvGitLabRoleEmails, r, EnvGitLabSessionEmails, path)
	}
	if n := len(c.GitLabSessionEmails); n > 1 {
		return own(" with no address of its own in %s, and %s lists %d addresses without saying which is this role's — taking "+
			"the first would stamp one account on every role. Bind it in %s (%s=<address>) in %s",
			EnvGitLabRoleEmails, EnvGitLabSessionEmails, n, EnvGitLabRoleEmails, r, path)
	}
	accounts := map[Identity]bool{}
	for _, slug := range c.RoleBots {
		if other := c.BotIdents[slug]; other.Forge == ForgeGitLab {
			accounts[Identity{other.Slug, other.ID}] = true
		}
	}
	only := c.GitLabSessionEmails[0]
	if gitlabServiceAccount.MatchString(only) && len(accounts) > 1 {
		return own(" with no address of its own in %s; the one %s entry is a service-account address, which belongs to ONE "+
			"account, and %d distinct GitLab accounts are bound to desk roles — stamping it here could commit this role's work "+
			"as another role. Bind it in %s (%s=<address>) in %s",
			EnvGitLabRoleEmails, EnvGitLabSessionEmails, len(accounts), EnvGitLabRoleEmails, r, path)
	}
	return b.Slug, only, nil
}

// RoleCommitIdentity is who commits as a role in its worktree. It never makes a GitLab address up from an account's name.
func RoleCommitIdentity(role string) (name, email string, err error) {
	role = lower(role)
	if b, bound := EffectiveConfig().RoleBotIdentity(role); bound && b.Forge == ForgeGitLab {
		return RoleGitLabCommitIdentity(role)
	}
	name, email, ok := RoleBotCommitIdentity(role)
	if !ok {
		return "", "", Refused("refused: role " + role + " has no bot commit identity in the roster — pin it with a " + EnvTrustedBotSlugs +
			" entry " + role + "=<app-slug>:<bot-user-id> (the bot USER id, from `gh api /users/<app-slug>[bot]`) in " + ConfigHomePath())
	}
	return name, email, nil
}

// RoleAccountLabel names a role's account for people, or is "".
func RoleAccountLabel(role string) string {
	b, ok := EffectiveConfig().RoleBotIdentity(role)
	if !ok || b.ID == 0 {
		return b.Slug
	}
	return fmt.Sprintf("%s %d", b.Slug, b.ID)
}

func GitLabSessionEmailAllowed(email string) bool {
	return lower(email) != "" && in(lower(email), EffectiveConfig().GitLabSessionEmails...)
}

// AssertEntryForgeAgrees refuses a role whose roster entry names another forge than the repo resolves to.
func AssertEntryForgeAgrees(role string, resolved ForgeKind) error {
	b, ok := EffectiveConfig().RoleBotIdentity(role)
	if !ok || b.ForgeInferred || b.Forge == resolved {
		return nil
	}
	r := strings.ToLower(role)
	return Refusedf("roster entry for role %q names forge %q, but the repo being acted on resolves to forge %q — "+
		"a forge-mismatched identity is REFUSED, never ignored: silently accepting it is how a "+
		"same-named account on the wrong forge becomes trusted. Fix the %s entry for %q, or the "+
		"repo's %s binding.", r, b.Forge, resolved, EnvTrustedBotSlugs, r, EnvRepoForges)
}

// ResolveRunCredential says who may start a run on repo; only the roster can answer.
func ResolveRunCredential(repo string) (RunCredential, error) {
	c := EffectiveConfig()
	if len(c.Problems) > 0 {
		return RunCredential{}, Unverifiable(fmt.Sprintf(
			"could-not-check: the roster is refused (%s), so no %s binding is in force — %s cannot be "+
				"dispatched or gate-approved until the roster is fixed", problemText(c.Problems, "; "), EnvRunCredentials, repo), nil)
	}
	cred, ok := c.RunCredentials[lower(repo)]
	if !ok {
		return RunCredential{}, Unverifiable(fmt.Sprintf(
			"could-not-check: no %s entry binds %s, so who may start a run or clear a gate on it is unconfigured. "+
				"Add %s=%s (a dedicated release-runner credential) or %s=human:<name> (dispatching stays a human "+
				"action) to the roster — never a flag or environment variable",
			EnvRunCredentials, repo, repo, ReleaseRunnerRole, repo), nil)
	}
	if cred.Human != "" {
		return cred, Refusedf("refused: %s's run credential is bound to human:%s — dispatching a run or approving a gate on %s is a "+
			"human action today, done by that human in their own identity. Nothing was minted and no ambient "+
			"credential was read. To automate it, an operator binds a dedicated %s credential in %s",
			repo, shownValue(cred.Human), repo, ReleaseRunnerRole, EnvRunCredentials)
	}
	slug := c.RoleBots[ReleaseRunnerRole]
	for _, role := range SortedKeys(c.RoleBots) {
		if slug != "" && role != ReleaseRunnerRole && c.RoleBots[role] == slug {
			return cred, Refusedf("refused: the %s role is bound to App %q, which is also the %s role's App — the release credential "+
				"must be a dedicated identity, never a desk role's App repurposed (it would carry actions:write "+
				"for every write that role makes). Fix the %s entry", ReleaseRunnerRole, shownValue(slug), role, EnvTrustedBotSlugs)
		}
	}
	return cred, nil
}

// RaisedByLabel is the provenance label for a bound desk role.
func RaisedByLabel(role string) (string, error) {
	r, err := BoundRole(role)
	if err != nil {
		return "", err
	}
	return "raised-by:" + r, nil
}

// BoundRole normalises a desk role name and refuses one the roster does not bind.
func BoundRole(role string) (string, error) {
	want, roles := lower(role), EffectiveConfig().BoundRoles()
	switch {
	case want == "":
		return "", Refused("desk role: an empty role is not a stamp — " +
			"omit the flag entirely if the provenance/addressee is genuinely unknown, so nothing " +
			"is recorded rather than a blank role")
	case len(roles) == 0:
		return "", Refused("desk role: no desk role is bound in the roster, " +
			"so there is no vocabulary to resolve from. Bind roles with the `role=` prefix on " +
			EnvTrustedBotSlugs + " (e.g. `reviewer=<slug>:<id>`); an unconfigured roster resolves nothing")
	case !in(want, roles...):
		return "", Refused("desk role: " + want + " is not a desk role bound in the roster. Bound roles: " + strings.Join(roles, ", ") +
			". The vocabulary is DERIVED from " + EnvTrustedBotSlugs + "'s `role=` prefixes — add the " +
			"binding there rather than inventing a label, or the metric/inbox groups by a role nothing emits")
	}
	return want, nil
}

// AuthorIsRoleApp reports whether login is, as the forge renders an App, one of the roster's.
func AuthorIsRoleApp(login string) bool {
	login = lower(login)
	slug, app := strings.CutSuffix(login, "[bot]")
	if !app {
		slug, app = strings.CutPrefix(login, "app/")
	}
	c := EffectiveConfig()
	_, known := c.Bots[slug]
	return app && known && c.Configured()
}
