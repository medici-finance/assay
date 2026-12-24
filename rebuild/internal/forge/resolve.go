package forge

import (
	"fmt"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// RepoOf splits owner/name at the first slash.
func RepoOf(slug string) Repo {
	owner, name, _ := strings.Cut(strings.TrimSpace(slug), "/")
	return Repo{Owner: owner, Name: name}
}

// RoleCredential is a role's token for the forge that serves a checkout.
type RoleCredential struct {
	Resolution  Resolution
	Token, Path string
	verb        string
}

func ResolveRoleCredential(role string, repo Repo, origin string) (RoleCredential, error) {
	res, err := credentialForge(repo, origin)
	c := RoleCredential{Resolution: res}
	switch {
	case err != nil:
	case res.Kind == KindGitLab:
		c.Token, c.Path, err = cred.GitLabRoleToken(role)
	case res.Kind == KindGitHub:
		c.Token, c.Path, err = cred.RoleToken(role, repo.Slug())
	default:
		err = unknown("no role credential custody known for forge %q serving %s (%s)", res.Kind, repo.Slug(), res.Source)
	}
	return c, err
}

// AppToken gives a role's GitHub token after checking that every remote it is
// for is one the token authenticates to.
func AppToken(role, slug string, remotes ...string) (token, path string, err error) {
	if len(remotes) == 0 {
		remotes = []string{""}
	}
	for _, r := range remotes {
		if err := requireAppRemote(slug, r); err != nil {
			return "", "", err
		}
	}
	return cred.RoleToken(role, slug)
}

// AppTokenForDestinations is AppToken for a connection, whose every target must be known and encrypted.
func AppTokenForDestinations(role, slug string, destinations []string) (token, path string, err error) {
	if len(destinations) == 0 {
		return "", "", kit.Refusedf("refused: no transport destination was resolved for %s — no GitHub App token is minted for a "+
			"connection whose target is unknown", slug)
	}
	for i, d := range destinations {
		d = strings.TrimSpace(d)
		switch {
		case d == "":
			return "", "", kit.Refusedf("refused: transport destination %d of %d for %s is empty — no GitHub App token is minted for a "+
				"connection whose target is unknown", i+1, len(destinations), slug)
		case strings.HasPrefix(strings.ToLower(d), "http://"):
			return "", "", kit.Refusedf("refused: transport destination %d of %d for %s is cleartext http:// — the GitHub App token is "+
				"offered only over an authenticated channel to %s (use https://)", i+1, len(destinations), slug, appHost)
		}
		if err := requireAppRemote(slug, d); err != nil {
			return "", "", err
		}
	}
	return cred.RoleToken(role, slug)
}

// TokenIdentity reads which account a GitHub token acts as.
func TokenIdentity(repo Repo, origin, token string) (Account, error) {
	if strings.TrimSpace(token) == "" {
		return Account{}, unknown("refusing to probe an empty token's identity — there is no " +
			"account to read, and the probe never falls back to an ambient gh-CLI login")
	}
	if err := requireAppRemote(repo.Slug(), origin); err != nil {
		return Account{}, err
	}
	return (&GitHub{Token: token}).viewer()
}

// ActsAsRole reports whether an account is the one the roster gives a role, and whether the roster gives one.
func ActsAsRole(a Account, role string) (match, bound bool) {
	ident, ok := kit.EffectiveConfig().RoleBotIdentity(role)
	if !ok {
		return false, false
	}
	got := strings.TrimSpace(a.Login)
	for _, l := range ident.AcceptedLogins() {
		if got != "" && strings.EqualFold(got, l) {
			return ident.ID == 0 || a.ID == ident.ID, true
		}
	}
	return false, true
}

// Open resolves a repository's forge and opens it with a role's own credential.
// Every write it makes passes the outbound check first.
func Open(repo Repo, role string, watch ...Observer) (Forge, Resolution, error) {
	var o Observer
	if len(watch) > 0 {
		o = watch[0]
	}
	res, err := KindFor(repo)
	if err == nil {
		err = kit.AssertEntryForgeAgrees(role, res.Kind)
	}
	if err != nil {
		return nil, Resolution{}, err
	}
	return res.open(role, o)
}

func (res Resolution) open(role string, o Observer) (Forge, Resolution, error) {
	if res.Kind != KindGitHub && res.Kind != KindGitLab {
		return nil, Resolution{}, unknown("forge resolution for %s returned an unrecognised kind %q", res.Repo.Slug(), res.Kind)
	}
	token, err := custody(res.Kind, role, res.Repo)
	if err != nil {
		return nil, Resolution{}, err
	}
	if res.Kind == KindGitLab {
		base := strings.Trim(os.Getenv("GITLAB_API_BASE"), " \t\r\n")
		return Checked(&GitLab{Token: token, Base: base, Observer: o}, role), res, nil
	}
	return Checked(&GitHub{Token: token, Observer: o}, role), res, nil
}

// custody reads the credential for a forge of a known kind only.
func custody(kind Kind, role string, repo Repo) (token string, err error) {
	switch kind {
	case KindGitHub:
		return appCustody(role, repo)
	case KindGitLab:
		token, _, err = cred.GitLabRoleToken(role)
		return token, err
	}
	return "", unknown("no custody path known for forge %q", kind)
}

// Minter, when set, obtains the GitHub tokens Open uses in place of the role's own mint.
var Minter func(role string, repo Repo) (string, error)

// MintRoleTokens makes Open take the token that is kept for the role and the repository's owner.
func MintRoleTokens() {
	Minter = func(role string, repo Repo) (string, error) {
		token, _, err := cred.RoleToken(role, repo.Slug())
		return token, err
	}
}

func appCustody(role string, repo Repo) (string, error) {
	slug := repo.Slug()
	if strings.TrimSpace(role) == "" {
		return "", kit.Refused("no App role named for the GitHub custody lookup — a token cannot be " +
			"obtained for an identity this process cannot name")
	}
	if Minter != nil {
		token, err := Minter(role, repo)
		if err != nil {
			return "", kit.Refusedf("the installed GitHub custody minter refused for role %s on %s: %s", role, slug, err)
		}
		if strings.TrimSpace(token) == "" {
			return "", kit.Refusedf("the installed GitHub custody minter returned an empty token for role %s on %s", role, slug)
		}
		return token, nil
	}
	token, path, err := cred.RoleToken(role, slug)
	if err != nil {
		return "", kit.Refusedf("cannot obtain the %s GitHub App installation token for %s: %s — provision it "+
			"(docs/github-apps-setup.md) or repair the mint path; ForgeFor never falls back to an "+
			"ambient gh-CLI identity", role, slug, err)
	}
	_, err = cred.CheckCustody(path, false)
	return token, err
}

// OpenForCI reads the job's own repository with the workflow's token.
func OpenForCI(repo Repo, jobRepo, token string) (Forge, Resolution, error) {
	slug := repo.Slug()
	refuse := func(format string, args ...any) (Forge, Resolution, error) {
		return nil, Resolution{}, kit.Refusedf(format, args...)
	}
	switch {
	case !strings.HasPrefix(token, "ghs_"):
		return refuse("the CI workflow token is not an app installation token " +
			"(a personal, OAuth or user-to-server token is never accepted)")
	case !kit.ValidRepoSlug(jobRepo) || !kit.ValidRepoSlug(slug):
		return refuse("the CI workflow-token transport needs the job repository and the requested repository each as one "+
			"owner/name (one slash, both parts non-empty, [A-Za-z0-9._-], no dot-segment); got %q and %q", jobRepo, slug)
	case !strings.EqualFold(slug, jobRepo):
		return refuse("the CI workflow-token transport reads only the job's own repository (%q); %q is another repository", jobRepo, slug)
	}
	res, err := KindFor(repo)
	if err != nil {
		return nil, Resolution{}, err
	}
	if res.Kind != KindGitHub {
		return refuse("the CI workflow-token transport serves GitHub only; %s resolves to %s", slug, res.Kind)
	}
	return readOnly{Checked(&GitHub{Token: token, Only: jobRepo}, "ci-workflow-token")}, res, nil
}

// ReadyFlip takes a change out of draft by the id read with it.
func ReadyFlip(res Resolution, f Forge, pr *PullRequest) error {
	switch {
	case f == nil:
		return unknown("refusing to flip a change ready with no resolved forge backend")
	case pr == nil:
		return unknown("could-not-check: the %s backend was asked to perform MarkReadyForReview without a change to "+
			"perform it on — the opaque id is read from the change, never composed", res.Kind)
	case strings.TrimSpace(pr.NodeID) == "":
		return unknown("could-not-check: the resolved %s backend serves no opaque change id for %s#%d, so the "+
			"MarkReadyForReview operation cannot be performed against it. The id is READ from the change "+
			"(GetPullRequest), never composed locally, so there is nothing to fall back to — and nothing "+
			"was written.", res.Kind, res.Repo.Slug(), pr.Number)
	}
	return f.MarkReadyForReview(pr.NodeID)
}

// VerbCredential reads the credential a command acts with, naming the command in what fails.
func VerbCredential(verb, role, slug string) (RoleCredential, error) {
	slug = strings.TrimSpace(slug)
	override, err := cred.WriteVerbOverride(verb, role)
	if err != nil {
		return RoleCredential{}, err
	}
	c, err := ResolveRoleCredential(role, RepoOf(slug), "")
	if override != "" {
		_ = kit.Log(kit.Entry{Tool: "desktoken", Verb: "mint", ArgsDigest: kit.ArgsDigest([]string{role, "--repo", slug}),
			Result: kit.ResultForError(err), Detail: override})
	}
	if err != nil {
		return RoleCredential{}, &kit.DeskError{Code: kit.ExitCodeOf(err), Msg: verb + ": read the " + role + " role credential for " + slug, Err: err}
	}
	if strings.TrimSpace(c.Token) == "" {
		return RoleCredential{}, kit.Unverifiable(verb+": the "+role+" role credential for "+slug+" is empty", nil)
	}
	c.verb = verb
	return c, nil
}

// OpenAs opens a repository's forge for a command that acts as role.
func OpenAs(verb, role, slug string) (Forge, Resolution, error) {
	c, err := VerbCredential(verb, role, slug)
	if err != nil {
		return nil, Resolution{}, err
	}
	return c.Open(role, slug)
}

// Open opens a repository's forge with this credential.
func (c RoleCredential) Open(role, slug string) (Forge, Resolution, error) {
	Minter = func(string, Repo) (string, error) { return c.Token, c.refuseEmpty(role) }
	return Open(RepoOf(slug), role)
}

// refuseEmpty keeps an absent token from ending up as a request under whatever login the machine has.
func (c RoleCredential) refuseEmpty(role string) error {
	if strings.TrimSpace(c.Token) != "" {
		return nil
	}
	whose, login := "App", "gh"
	switch c.verb {
	case "deskevidence":
		whose, login = "verifier", "forge"
	case "deskreply":
		whose, login = role, "forge"
	}
	more := map[string]string{"deskpr": " (the retired --as-app=false path)", "deskdisposition": " for an authenticated read"}[c.verb]
	return fmt.Errorf("refusing to reach the forge with no minted %s token — %s never falls back to an ambient %s identity/keyring%s",
		whose, c.verb, login, more)
}
