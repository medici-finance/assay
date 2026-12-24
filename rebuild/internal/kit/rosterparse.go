package kit

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type problemFunc func(format string, a ...any)

// parser builds a Config. bad refuses the whole roster; an input's own problem function only disables that input.
type parser struct {
	vals map[string]string
	cfg  Config
}

func (p *parser) bad(format string, a ...any) {
	p.cfg.Problems = append(p.cfg.Problems, fmt.Sprintf(format, a...))
}

// input returns a problem function that keeps the first complaint about one component input.
func (p *parser) input(name string) problemFunc {
	return func(format string, a ...any) {
		if _, dup := p.cfg.Invalid[name]; !dup {
			p.cfg.Invalid[name] = fmt.Sprintf(format, a...)
		}
	}
}

func isSlug(s string) bool {
	return strings.Count(s, "/") == 1 && !strings.HasPrefix(s, "/") && !strings.HasSuffix(s, "/")
}

// SplitRepo splits owner/name; both are empty unless the slug has exactly those two parts.
func SplitRepo(repo string) (owner, name string) {
	if !isSlug(repo) {
		return "", ""
	}
	owner, name, _ = strings.Cut(repo, "/")
	return owner, name
}

func parseConfig(class ToolClass, source string, vals map[string]string) Config {
	p := &parser{vals: vals, cfg: Config{Class: class, Source: source, UsageDir: vals[EnvUsageDir], Humans: map[string]int64{},
		StampLogins: map[string]int64{}, Bots: map[string]int64{}, BotIdents: map[string]BotIdentity{}, RoleBots: map[string]string{},
		Logins: map[string]bool{}, AssertedHumans: map[string]int64{}, AssertionUses: map[string][]string{},
		Repos: map[string]RepoPolicy{}, HumanLogins: map[string]string{}, Invalid: map[string]string{}}}
	cfg := &p.cfg
	for _, k := range SortedKeys(vals) {
		if slices.Contains(knownRosterKeys, k) {
			continue
		}
		if !strings.HasPrefix(k, "ASSAY_") {
			cfg.UnknownKeys = append(cfg.UnknownKeys, k)
			continue
		}
		cfg.Notices = append(cfg.Notices, fmt.Sprintf("%s: unknown key in the ASSAY_ namespace — NOT applied, so whatever it was "+
			"meant to configure keeps its unset behaviour. It does not refuse the rest of the roster. "+
			"If it is a misspelt key, fix the name (recognised keys include %s and the optional %s); if a newer release added it, "+
			"this binary is older than the roster", k, strings.Join([]string{EnvBlessLogin, EnvTrustedLogins, EnvTrustedBotSlugs,
			EnvAllowedRepos, EnvHumanLoginMap, EnvRiskPathTriggersExtra, EnvRiskCallout, EnvRepoAliases, EnvRepoForges,
			EnvReleaseRepo, EnvWriteguardCallout, EnvContributorLedger}, ", "), EnvRosterSchema))
	}
	slices.Sort(cfg.Notices)
	if v := vals[EnvRosterSchema]; v != "" && v != "1" {
		p.bad("%s=%q is not a schema version this build understands (it speaks %q). Refusing: a "+
			"file written for a different format cannot be safely half-applied", EnvRosterSchema, v, "1")
	}
	p.bots()
	p.assertions()
	p.humans()
	p.stampers()
	p.bless()
	p.unusedAssertions()
	p.repos()
	p.scanRepos()
	p.humanLogins()
	p.osUsers()
	cfg.RiskExtra = SplitList(vals[EnvRiskPathTriggersExtra])
	slices.Sort(cfg.RiskExtra)
	const refusing = " Refusing, exactly as if it were unset"
	p.absolutePath(EnvRiskCallout, &cfg.RiskCallout, p.input("risk-callout"), "executable", "callout",
		"directory the desk tool happened to be spawned in — caller-influenced input choosing this gate's own policy source."+refusing)
	p.aliases()
	p.forges()
	p.runCredentials()
	p.premergeRepos()
	for _, k := range []string{EnvAutoApproveAreas, EnvAutoApproveEjectLine, EnvAutoApproveFPYFloor, EnvAutoApproveDailyCap,
		EnvAutoApproveSignOff} {
		if v, ok := vals[k]; ok {
			if cfg.AutoLaneRaw == nil {
				cfg.AutoLaneRaw = map[string]string{}
			}
			cfg.AutoLaneRaw[k] = v
		}
	}
	p.releaseRepo()
	p.absolutePath(EnvWriteguardCallout, &cfg.WriteguardCallout, p.input("writeguard-callout"), "executable", "callout",
		"directory the guard happened to be spawned in — caller-influenced input choosing the guard's own policy source."+refusing)
	p.outbound()
	p.absolutePath(EnvContributorLedger, &cfg.ContributorLedgerPath, p.bad, "ledger file", "ledger",
		"directory the reading tool happened to be spawned in — caller-influenced input "+
			"choosing a trust-boundary's own data source."+refusing)
	cfg.WithheldIdentifiers = splitCommas(vals[EnvWithheldIdentifiers])
	cfg.GitLabSessionEmails = splitCommas(vals[EnvGitLabSessionEmails])
	p.gitLabRoleEmails()
	if raw := vals[EnvHomeRepo]; raw != "" && !isSlug(raw) {
		p.input("home-repo")("%s: %q is not an owner/name repo slug", EnvHomeRepo, raw)
	} else {
		cfg.HomeRepo = raw
	}
	if len(cfg.Problems) > 0 {
		return Config{Class: class, Source: source, Problems: cfg.Problems, Dropped: droppedKeys(vals, cfg.Problems),
			Notices: cfg.Notices}
	}
	return *cfg
}

// absolutePath reads a key that names one file by absolute path.
func (p *parser) absolutePath(env string, dst *string, bad problemFunc, noun, what, against string) {
	raw := p.vals[env]
	switch {
	case raw == "":
	case strings.ContainsAny(raw, ",;\t\n\r"):
		bad("%s=%q contains a separator. It names ONE %s, never a list", env, raw, noun)
	case !filepath.IsAbs(raw):
		bad("%s=%q is not an absolute path. A relative %s path resolves against the "+against, env, raw, what)
	default:
		*dst = raw
	}
}

func (p *parser) bots() {
	for _, entry := range SplitList(p.vals[EnvTrustedBotSlugs]) {
		role := ""
		if r, rest, found := strings.Cut(entry, "="); found {
			role, entry = lower(r), rest
		}
		b := BotIdentity{Forge: ForgeGitHub, ForgeInferred: true}
		name := entry
		if head, rest, found := strings.Cut(entry, ":"); found && in(ForgeKind(lower(head)), ForgeGitHub, ForgeGitLab) {
			b.Forge, b.ForgeInferred, name = ForgeKind(lower(head)), false, rest
		}
		var ok bool
		if b.Slug, b.ID, ok = splitIdentity(name); !ok {
			p.bad("%s: cannot parse entry %q — expected [role=]<forge>:slug-or-login[:id] "+
				"(forge is github or gitlab; an entry with no forge is read as github). The id, "+
				"when present, must be a positive number", EnvTrustedBotSlugs, entry)
			continue
		}
		p.cfg.BotIdents[b.Slug] = b
		for _, login := range b.AcceptedLogins() {
			p.cfg.Logins[login] = true
		}
		if b.Forge == ForgeGitHub {
			p.cfg.Bots[b.Slug] = b.ID
		}
		if role != "" {
			p.cfg.RoleBots[role] = b.Slug
		}
	}
}

// splitIdentity parses login[:id]; id is 0 when absent and must be positive when present.
func splitIdentity(entry string) (login string, id int64, ok bool) {
	l, rest, _ := strings.Cut(entry, ":")
	l, rest = lower(strings.TrimPrefix(strings.TrimSpace(l), "@")), strings.TrimSpace(rest)
	if l == "" || rest == "" {
		return l, 0, l != ""
	}
	n, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return l, n, true
}

// isForgeBot is how a forge itself renders an App; LooksLikeBot adds the names people give bots.
func isForgeBot(login string) bool {
	return strings.HasSuffix(login, "[bot]") || strings.HasPrefix(login, "app/")
}

func botName(login string) bool {
	return !isForgeBot(login) && (strings.HasSuffix(login, "-app") || strings.HasSuffix(login, "-bot"))
}

func LooksLikeBot(login string) bool { l := lower(login); return isForgeBot(l) || botName(l) }

func (p *parser) assertions() {
	bots := map[string]bool{}
	for l := range p.cfg.Logins {
		bots[l] = true
	}
	bad := func(format string, a ...any) { p.bad(EnvAssertedHumans+": "+format, a...) }
	owner := map[int64]string{}
	for _, entry := range SplitList(p.vals[EnvAssertedHumans]) {
		login, id, ok := splitIdentity(entry)
		_, dup := p.cfg.AssertedHumans[login]
		switch {
		case !ok || id == 0:
			bad("entry %q is not a pinned login:id pair — an assertion needs both the login and "+
				"its positive numeric forge id; a bare login is never accepted", entry)
		case isForgeBot(login):
			bad("entry %q names a forge-structural bot rendering (a [bot] suffix or an app/ prefix). "+
				"The forge itself renders that account as an App; no assertion waives it", entry)
		case !botName(login):
			bad("entry %q asserts nothing — the login does not end in -bot or -app, so the name "+
				"check never refused it. Strike the entry", entry)
		case bots[login]:
			bad("entry %q names a login the roster registers as an App/bot account. An assertion "+
				"never turns a configured bot into a human", entry)
		case dup:
			bad("login %q is asserted more than once — one pinned id per login", login)
		case owner[id] != "":
			bad("id \"%d\" is asserted for both %q and %q — one forge id is one account", id, owner[id], login)
		default:
			p.cfg.AssertedHumans[login], owner[id] = id, login
		}
	}
}

// admitBotName reports whether a login may stand as human despite its name, and records who relied on that.
func (p *parser) admitBotName(login string, id int64, env string) bool {
	if !LooksLikeBot(login) {
		return true
	}
	if want, ok := p.cfg.AssertedHumans[login]; !ok || id != want {
		return false
	}
	p.cfg.AssertionUses[login] = append(p.cfg.AssertionUses[login], env)
	return true
}

func assertionHint(login string) string {
	if !botName(login) {
		return ""
	}
	return fmt.Sprintf(" (no pinned %s entry for that exact login:id; a human whose username ends "+
		"in -bot or -app loads only through one, on a login:id entry carrying the same id)", EnvAssertedHumans)
}

func (p *parser) unusedAssertions() {
	for _, l := range SortedKeys(p.cfg.AssertedHumans) {
		if len(p.cfg.AssertionUses[l]) == 0 {
			p.bad("%s: %q is asserted but no %s or %s entry carries that pinned login:id pair. An unused assertion is refused",
				EnvAssertedHumans, l, EnvTrustedLogins, EnvBlessLogin)
		}
	}
}

func (p *parser) humans() {
	for _, entry := range SplitList(p.vals[EnvTrustedLogins]) {
		login, id, ok := splitIdentity(entry)
		switch {
		case !ok:
			p.bad("%s: cannot parse entry %q — expected login[:id] with a positive numeric id", EnvTrustedLogins, entry)
		case !p.admitBotName(login, id, EnvTrustedLogins):
			p.bad("%s lists %q, which renders as a bot/App account. App identities belong in %s "+
				"(where their rendered forms are derived), not in the human roster%s",
				EnvTrustedLogins, login, EnvTrustedBotSlugs, assertionHint(login))
		default:
			p.cfg.Humans[login], p.cfg.Logins[login] = id, true
		}
	}
}

func (p *parser) stampers() {
	for _, entry := range SplitList(p.vals[EnvStampTrustedLogins]) {
		login, id, ok := splitIdentity(entry)
		_, trusted := p.cfg.Humans[login]
		switch {
		case !ok:
			p.bad("%s: cannot parse entry %q — expected login[:id] with a positive numeric id, "+
				"the same grammar as %s", EnvStampTrustedLogins, entry, EnvTrustedLogins)
		case LooksLikeBot(login):
			p.bad("%s lists %q, which renders as a bot/App account. An App identity's stamp "+
				"authority comes from a dispatcher role= binding in %s, never from this key",
				EnvStampTrustedLogins, login, EnvTrustedBotSlugs)
		case !trusted:
			p.bad("%s lists %q, which %s does not carry — the allowance widens stamp authority "+
				"for an ALREADY-trusted login and never creates trust. Add the login to %s first, "+
				"or strike it here", EnvStampTrustedLogins, login, EnvTrustedLogins, EnvTrustedLogins)
		default:
			p.cfg.StampLogins[login] = id
		}
	}
}

func (p *parser) bless() {
	raw := p.vals[EnvBlessLogin]
	if raw == "" {
		return
	}
	login, id, ok := splitIdentity(raw)
	_, isBot := p.cfg.Bots[login]
	switch {
	case strings.ContainsAny(raw, ",; \t\n\r"):
		p.bad("%s=%q contains a separator. It is a SINGLE identity, never a list: "+
			"blessing the first entry (or every entry) of a list would silently grant the "+
			"authority this variable exists to restrict. Refusing, exactly as if it were unset", EnvBlessLogin, raw)
	case !ok:
		p.bad("%s=%q cannot be parsed — expected login:id with a positive numeric id", EnvBlessLogin, raw)
	case id == 0:
		p.bad("%s=%q carries no numeric id. The id is MANDATORY for the blessing authority "+
			"(unlike its siblings): a deleted login can be re-registered by an attacker, and the "+
			"blessing authority is the highest-value target for that. Refusing, exactly as if it "+
			"were unset", EnvBlessLogin, raw)
	case LooksLikeBot(login) && p.cfg.AssertedHumans[login] != id:
		p.bad("%s=%q names a bot/App/shared-agent account. The blessing is the authorisation "+
			"half of the trust gate and has to be a HUMAN act — an App that could bless would "+
			"admit external text into its own queue. Refusing%s", EnvBlessLogin, raw, assertionHint(login))
	case isBot:
		p.bad("%s=%q is also listed in %s. A trusted App is a trusted AUTHOR; it must never be "+
			"the blessing authority", EnvBlessLogin, raw, EnvTrustedBotSlugs)
	default:
		p.admitBotName(login, id, EnvBlessLogin)
		p.cfg.Bless = Identity{login, id}
		p.cfg.Humans[login], p.cfg.Logins[login] = id, true
	}
}

func (p *parser) repos() {
	const env = EnvAllowedRepos
	for _, entry := range SplitList(p.vals[env]) {
		parts := strings.Split(entry, ":")
		slug := strings.TrimSpace(parts[0])
		owner, name, _ := strings.Cut(slug, "/")
		switch {
		case !isSlug(slug):
			p.bad("%s: %q is not an owner/name repo slug", env, entry)
			continue
		case name == "*" && strings.Contains(owner, "*"):
			p.bad("%s: %q — the owner half of a pattern entry may not itself contain '*'", env, entry)
			continue
		case name == "*" && len(parts) > 1:
			p.bad("%s: %q is a pattern entry (owner/*) and may not carry a ci/visibility policy — "+
				"a pattern-matched repo gets fail-closed CI/visibility defaults (CI-required, "+
				"visibility unknown) from the explicit census instead", env, entry)
			continue
		case name == "*":
			if !slices.Contains(p.cfg.RepoPatterns, owner) {
				p.cfg.RepoPatterns = append(p.cfg.RepoPatterns, owner)
			}
			continue
		}
		policy := RepoPolicy{CIRequired: true}
		unknown := false
		for _, tok := range parts[1:] {
			switch t := lower(tok); t {
			case "ci", "no-ci":
				policy.CIRequired = t == "ci"
			case "public", "private", "internal":
				policy.Visibility = ParseVisibility(t)
			case "":
			default:
				p.bad("%s: %q carries unknown policy token %q — expected ci|no-ci and public|private|internal", env, slug, tok)
				unknown = true
			}
		}
		if unknown {
			continue
		}
		p.cfg.Repos[slug] = policy
	}
	slices.Sort(p.cfg.RepoPatterns)
}

func (p *parser) scanRepos() {
	bad := p.input("scan-repos")
	repos := SplitList(p.vals[EnvScanRepos])
	for _, entry := range repos {
		if !isSlug(entry) {
			bad("%s: %q is not an owner/name repo slug", EnvScanRepos, entry)
			repos = nil
		}
	}
	p.cfg.ScanRepos = repos
}

// splitNameLogins splits like splitList but keeps "two words:login" together, so the bad name can be shown whole.
func splitNameLogins(raw string) []string {
	var out []string
	for _, segment := range strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(",;\n\r", r) }) {
		var pending []string
		for _, w := range strings.FieldsFunc(segment, func(r rune) bool { return r == ' ' || r == '\t' }) {
			switch colon := strings.Index(w, ":"); {
			case colon < 0:
				pending = append(pending, w)
				continue
			case colon > 0:
				w, pending = strings.Join(append(pending, w), " "), nil
			}
			out = append(append(out, pending...), w)
			pending = nil
		}
		out = append(out, pending...)
	}
	return out
}

func (p *parser) humanLogins() {
	const env = EnvHumanLoginMap
	for _, entry := range splitNameLogins(p.vals[env]) {
		name, login, _ := strings.Cut(entry, ":")
		login = lower(login)
		switch {
		case lower(name) == "" || login == "":
			p.bad("%s: cannot parse entry %q — expected name:login", env, entry)
		case LooksLikeBot(login):
			p.bad("%s: entry %q maps to a bot/App/shared-agent login %q. The human-login map "+
				"exists to establish that a HUMAN acted — it clears the verifier floor, the "+
				"register human-authorisation check and --corroborate — so a bot/App value would "+
				"let `human:<name>` resolve to the shared-agent identity the token exists to "+
				"exclude. Refusing", env, entry, login)
		case strings.Join(strings.Fields(name), "") != name:
			p.cfg.Notices = append(p.cfg.Notices, env+": entry "+strconv.Quote(entry)+" is NOT applied — its name half contains a "+
				"space. The name is the neutral form stamped into an `On-behalf-of: human:<name>` trailer, which "+
				"cannot carry a space, so this one entry gives that human NO mapping: a write that needs "+
				"the neutral name refuses, and the ruling-impersonation guard does not recognise that name. "+
				"It does not refuse the rest of the roster. Write the name without spaces, e.g. `ada-lovelace:<login>`")
		default:
			p.cfg.HumanLogins[lower(name)] = login
		}
	}
}

func (p *parser) osUsers() {
	const env = EnvOSUserLoginMap
	bad := p.input("os-user-login-map")
	users := map[string]string{}
	for _, entry := range SplitList(p.vals[env]) {
		user, login, _ := strings.Cut(entry, ":")
		user, login = lower(user), lower(login)
		_, human := p.cfg.Humans[login]
		_, bot := p.cfg.Bots[login]
		switch {
		case user == "" || login == "":
			bad("%s: cannot parse entry %q — expected osuser:login", env, entry)
		case users[user] != "":
			bad("%s: OS account %q is mapped more than once — an ambiguous attribution must not resolve by parse order", env, user)
		case !human || bot:
			bad("%s: entry %q maps to %q, which is not a trusted-human login in this "+
				"roster (%s) or is a configured App slug (%s). The override audit row names the "+
				"accountable HUMAN roster identity — an off-roster value printed unmarked would read "+
				"as resolved when nothing resolved it. Refusing the entry",
				env, entry, login, EnvTrustedLogins, EnvTrustedBotSlugs)
		default:
			users[user] = login
		}
	}
	p.cfg.OSUserLogins = unlessInvalid(p, "os-user-login-map", users)
}

func unlessInvalid[V any](p *parser, input string, m map[string]V) map[string]V {
	if _, invalid := p.cfg.Invalid[input]; invalid {
		return map[string]V{}
	}
	return m
}

func (p *parser) aliases() {
	const env = EnvRepoAliases
	bad := p.input("repo-aliases")
	aliases := map[string]RepoAlias{}
	for _, entry := range SplitList(p.vals[env]) {
		key, spec, _ := strings.Cut(entry, "=")
		short, product, hasColon := strings.Cut(spec, ":")
		_, dup := aliases[key]
		switch {
		case key == "" || !strings.Contains(entry, "="):
			bad("%s: cannot parse entry %q — expected repo=short:product (repo is a full owner/name slug or a bare basename)", env, entry)
		case !hasColon:
			bad("%s: entry %q has no ':' separating short label from product — expected "+
				"repo=short:product; write repo=short: or repo=:product to keep one facet generic", env, entry)
		case short == "" && product == "":
			bad("%s: entry %q sets neither a short label nor a product — it configures nothing. "+
				"Drop it, or fill in a facet (an empty facet keeps the generic default)", env, entry)
		case dup:
			bad("%s: repo %q is aliased more than once — one alias per repo", env, key)
		default:
			aliases[key] = RepoAlias{short, product}
		}
	}
	p.cfg.RepoAliases = unlessInvalid(p, "repo-aliases", aliases)
}

func (p *parser) forges() {
	const env = EnvRepoForges
	bad := p.input("repo-forges")
	forges := map[string]string{}
	for _, entry := range SplitList(p.vals[env]) {
		key, val, _ := strings.Cut(entry, "=")
		key, val = lower(key), lower(val)
		switch {
		case key == "" || val == "":
			bad("%s: cannot parse entry %q — expected owner/name=github or owner/name=gitlab", env, entry)
		case !isSlug(key):
			bad("%s: entry %q's repo %q is not a full owner/name slug — unlike %s, a bare basename is "+
				"NOT accepted here: this key chooses a WRITE identity, and collapsing two orgs' "+
				"same-named repos onto one forge is exactly the silent widening it must refuse", env, entry, key, EnvRepoAliases)
		case !in(ForgeKind(val), ForgeGitHub, ForgeGitLab):
			bad("%s: entry %q names forge %q, which is neither %q nor %q", env, entry, val, ForgeGitHub, ForgeGitLab)
		case forges[key] != "":
			bad("%s: repo %q is bound to a forge more than once", env, entry)
		default:
			forges[key] = val
		}
	}
	p.cfg.RepoForges = unlessInvalid(p, "repo-forges", forges)
}

// ReleaseRunnerRole is the only desk role that may start a run.
const ReleaseRunnerRole = "release-runner"

// GateShape is how a repository's release gate is approved.
type GateShape string

const (
	GateShapeEnvironment GateShape = "environment"
	GateShapeManualJob   GateShape = "manual-job"
)

// RunCredential says who may start a run on a repo: a named human, or a role with its own credential.
type RunCredential struct {
	Repo, Human, Role string
	GateShape         GateShape
}

var runBindingName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func (p *parser) runCredentials() {
	const env = EnvRunCredentials
	before := len(p.cfg.Problems)
	out := map[string]RunCredential{}
	for _, entry := range SplitList(p.vals[env]) {
		key, val, _ := strings.Cut(entry, "=")
		key = lower(key)
		role, shape, hasShape := strings.Cut(val, "+")
		cred := RunCredential{Repo: key, Role: ReleaseRunnerRole, GateShape: GateShape(shape)}
		if len(val) >= 6 && strings.EqualFold(val[:6], "human:") {
			cred = RunCredential{Repo: key, Human: val[6:]}
		}
		_, dup := out[key]
		switch {
		case key == "" || val == "":
			p.bad("%s: cannot parse entry %q — expected owner/name=human:<name> or "+
				"owner/name=%s[+environment|+manual-job]", env, entry, ReleaseRunnerRole)
		case !isSlug(key) || strings.Contains(key, "*"):
			p.bad("%s: entry %q's repo %q is not a full owner/name slug — this key chooses who may start a "+
				"release, so a basename or pattern that could cover more than one repo is refused", env, entry, key)
		case dup:
			p.bad("%s: repo %q is bound more than once", env, key)
		case cred.Role == "" && !runBindingName.MatchString(cred.Human):
			p.bad("%s: entry %q names no human — expected human:<name> with a plain name", env, entry)
		case cred.Role != "" && lower(role) != ReleaseRunnerRole:
			p.bad("%s: entry %q binds %q, which is neither human:<name> nor the %s role — no other "+
				"role may start a run", env, entry, role, ReleaseRunnerRole)
		case cred.Role != "" && hasShape && !in(cred.GateShape, GateShapeEnvironment, GateShapeManualJob):
			p.bad("%s: entry %q declares gate shape %q — the shapes are %q and %q", env, entry, shape,
				GateShapeEnvironment, GateShapeManualJob)
		default:
			out[key] = cred
		}
	}
	if len(p.cfg.Problems) == before {
		p.cfg.RunCredentials = out
	}
}

func (p *parser) premergeRepos() {
	const env = EnvVerifierPremergeRepos
	p.cfg.PremergeRepos = map[string]bool{}
	for _, entry := range SplitList(p.vals[env]) {
		key := lower(entry)
		switch {
		case !isSlug(key) || strings.ContainsAny(key, "*?[]"):
			p.bad("%s: entry %q is not a full owner/name slug — this key decides which repository may run "+
				"unmerged code with the verifier's credential, so a basename or pattern is refused", env, entry)
		case p.cfg.PremergeRepos[key]:
			p.bad("%s: repository %q is listed more than once", env, entry)
		}
		p.cfg.PremergeRepos[key] = true
	}
}

func (p *parser) releaseRepo() {
	const env = EnvReleaseRepo
	bad := p.input("release-repo")
	switch raw := p.vals[env]; {
	case raw == "":
	case strings.ContainsAny(raw, ",; \t\n\r"):
		bad("%s=%q contains a separator. It names ONE repo, never a list — cutting a release "+
			"in whichever entry happened to parse first is not a decision anyone made. "+
			"Refusing, exactly as if it were unset", env, raw)
	case !isSlug(raw):
		bad("%s: %q is not an owner/name repo slug", env, raw)
	case strings.Contains(raw, "*"):
		bad("%s=%q is a pattern. A release is cut in ONE repo; a pattern names a set, and "+
			"there is no rule here for choosing a member of it", env, raw)
	default:
		p.cfg.ReleaseRepo = raw
	}
}

// OutboundRequiredPublic is the one accepted value of the "callout required" keys.
const OutboundRequiredPublic = "public"

func (p *parser) outbound() {
	bad := func(format string, a ...any) {
		if p.cfg.OutboundCalloutProblem == "" {
			p.cfg.OutboundCalloutProblem = fmt.Sprintf(format, a...)
		}
	}
	p.absolutePath(EnvOutboundCallout, &p.cfg.OutboundCallout, bad, "executable", "callout",
		"directory the tool happened to be spawned in — caller-influenced input choosing the gate's own policy source")
	if raw := p.vals[EnvOutboundCalloutRequired]; raw != "" {
		p.cfg.OutboundCalloutRequired = true
		if !strings.EqualFold(raw, OutboundRequiredPublic) {
			p.cfg.OutboundCalloutRequiredInvalid = true
			bad("%s=%q is not %q. Set it to %q or unset it", EnvOutboundCalloutRequired, raw, OutboundRequiredPublic, OutboundRequiredPublic)
		}
	}
	if raw := p.vals[EnvOutboundCalloutTimeout]; raw != "" {
		d, err := time.ParseDuration(raw)
		switch {
		case err != nil:
			bad("%s=%q is not a Go duration (for example 5s or 30s)", EnvOutboundCalloutTimeout, raw)
		case d < time.Second || d > time.Minute:
			bad("%s=%q is outside %s-%s", EnvOutboundCalloutTimeout, raw, time.Second, time.Minute)
		default:
			p.cfg.OutboundCalloutTimeout = d
		}
	}
}

func (p *parser) gitLabRoleEmails() {
	const env = EnvGitLabRoleEmails
	out := map[string]string{}
	owner := map[string]BotIdentity{}
	ownerRole := map[string]string{}
	fail := func(format string, a ...any) {
		p.cfg.GitLabRoleEmailsProblem = fmt.Sprintf(format, append([]any{env}, a...)...)
	}
	for entry := range strings.SplitSeq(p.vals[env], ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		role, email, _ := strings.Cut(entry, "=")
		role, email = lower(role), lower(email)
		local, host, _ := strings.Cut(email, "@")
		ident, bound := p.cfg.RoleBotIdentity(role)
		_, dup := out[role]
		other, shared := owner[email]
		switch {
		case role == "" || email == "":
			fail("%s: cannot parse entry %q — expected role=email", entry)
		case local == "" || host == "" || strings.Contains(host, "@") || strings.ContainsAny(email, " \t"):
			fail("%s: entry %q: %q is not an email address", entry, email)
		case !bound || ident.Forge != ForgeGitLab:
			fail("%s: entry %q: role %q is not bound to a GitLab identity in %s", entry, role, EnvTrustedBotSlugs)
		case !gitlabServiceAccount.MatchString(email) && !slices.Contains(p.cfg.GitLabSessionEmails, email):
			fail("%s: entry %q: %q is neither the GitLab service-account noreply form "+
				"(service_account_group_<group-id>_<suffix>@noreply.<host>) nor listed in %s, so the "+
				"commit-identity preflight would refuse a worktree stamped with it", entry, email, EnvGitLabSessionEmails)
		case dup:
			fail("%s: role %q is bound more than once", role)
		case shared && (other.Slug != ident.Slug || other.ID != ident.ID):
			fail("%s: %q is bound to both role %q and role %q — one address on two roles "+
				"commits both roles' work under one account", email, ownerRole[email], role)
		default:
			out[role], owner[email], ownerRole[email] = email, ident, role
			continue
		}
		return
	}
	p.cfg.GitLabRoleEmails = out
}
