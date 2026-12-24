package board

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/ownfile"
)

// The roster names who is trusted. This is statusgen's reading of it: its key set, refusals and
// echo differ from the desk tools', so the two parsers are separate on purpose.
const (
	envBless      = "ASSAY_BLESS_LOGIN"
	envTrusted    = "ASSAY_TRUSTED_LOGINS"
	envAsserted   = "ASSAY_ASSERTED_HUMANS"
	envBots       = "ASSAY_TRUSTED_BOT_SLUGS"
	envRepos      = "ASSAY_ALLOWED_REPOS"
	envHumans     = "ASSAY_HUMAN_LOGIN_MAP"
	envFormer     = "ASSAY_FORMER_HUMAN_LOGIN_MAP"
	envRiskExtra  = "ASSAY_RISK_PATH_TRIGGERS_EXTRA"
	envSchema     = "ASSAY_ROSTER_SCHEMA"
	envHome       = "ASSAY_HOME_REPO"
	envScan       = "ASSAY_SCAN_REPOS"
	envAuthors    = "ASSAY_AUTHORIZED_AUTHORS"
	envStreamCap  = "ASSAY_STREAM_CAP"
	envStampAuths = "ASSAY_CRITICAL_STAMP_AUTHORITIES"
	envDisplay    = "ASSAY_GITLAB_DISPLAY_NAMES"
)

var (
	// rosterReadKeys are the ones taken from the environment in CI.
	rosterReadKeys = []string{envBless, envTrusted, envBots, envRepos, envHumans, envFormer, envRiskExtra, "ASSAY_REPO_ALIASES",
		envSchema, envHome, envScan, envAuthors, envStreamCap, envDisplay, envStampAuths, envAsserted}
	// rosterKnownKeys are legal in the file but read by other tools.
	rosterKnownKeys = append(strings.Fields(`ASSAY_USAGE_DIR ASSAY_ALLOW_CLUSTER ASSAY_AUTOAPPROVE_AREAS ASSAY_AUTOAPPROVE_DAILY_CAP
		ASSAY_AUTOAPPROVE_EJECT_LINE ASSAY_AUTOAPPROVE_FPY_FLOOR ASSAY_AUTOAPPROVE_SIGNOFF_THREAD ASSAY_CHANNEL_DRIFT_TARGET
		ASSAY_CLAIM_DIR ASSAY_CLAIM_SINGLE_HOST ASSAY_CLAIM_STORE ASSAY_CONTRIBUTOR_LEDGER ASSAY_DETERMINISTIC_GATE_PATTERNS
		ASSAY_GITLAB_ROLE_EMAILS ASSAY_GITLAB_SESSION_EMAILS ASSAY_OS_USER_LOGIN_MAP ASSAY_OUTBOUND_CALLOUT
		ASSAY_OUTBOUND_CALLOUT_REQUIRED ASSAY_OUTBOUND_CALLOUT_TIMEOUT ASSAY_RELEASE_REPO ASSAY_REPO_FORGES ASSAY_REVIEWER_VENDOR
		ASSAY_RISK_CALLOUT ASSAY_RUN_CREDENTIALS ASSAY_STAMP_TRUSTED_LOGINS ASSAY_SWEEP_WITHHELD_STREAMS
		ASSAY_VERIFIER_PREMERGE_REPOS ASSAY_VERIFIER_VENDOR ASSAY_WITHHELD_IDENTIFIERS ASSAY_WRITEGUARD_CALLOUT`), rosterReadKeys...)
	stampAuthorityRe = regexp.MustCompile(`^[0-9A-Za-z_.:-]+$`)
)

// BotIdentity is one trusted App. ForgeRaw keeps a forge name this build does not know.
type BotIdentity struct {
	Forge, ForgeRaw string
	Inferred        bool
	Slug            string
	ID              int64
}

func (b BotIdentity) acceptedLogins() []string {
	switch b.Forge {
	case "github":
		return []string{b.Slug + "[bot]", "app/" + b.Slug}
	case "gitlab":
		return []string{b.Slug}
	}
	return nil
}

// Config is the parsed roster; with any problem it grants nothing.
type Config struct {
	Class, Source                    string
	BlessLogin                       string
	BlessID                          int64
	Humans, Bots, Authors            map[string]int64
	BotIdents                        map[string]BotIdentity
	RoleBots                         map[string]string
	Logins                           map[string]bool
	Repos, HumanLogins, FormerHumans map[string]string
	DisplayNames                     map[string]string
	RiskExtra, ScanRepos             []string
	HomeRepo                         string
	StreamCap                        int
	StampAuthorities                 []string
	StampAuthoritiesSet              bool
	Asserted                         map[string]int64
	assertionUses                    map[string][]string
	UnknownKeys, Dropped             []string
	Notices, Problems                []string
}

func (c *Config) Configured() bool {
	return len(c.Problems) == 0 && c.BlessLogin != "" && len(c.Logins) > 0
}

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// humanLogin resolves a neutral name to its login.
func (c *Config) humanLogin(name string) (string, bool) {
	login, ok := c.HumanLogins[lower(name)]
	return login, ok
}

// confirmedHumanEver covers people who have left, whose old records still stand.
func (c *Config) confirmedHumanEver(name string) bool {
	_, now := c.humanLogin(name)
	_, former := c.FormerHumans[lower(name)]
	return now || former
}

func truthy(v string) bool { v = lower(v); return v == "true" || v == "1" }

func inCI() bool { return lower(os.Getenv("GITHUB_ACTIONS")) == "true" }

// echoMasked is broader than inCI: any CI log may be public.
func echoMasked() bool { return truthy(os.Getenv("CI")) || inCI() }

func rosterPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config/assay/roster.env")
}

// LoadConfig reads the roster: from the environment for a CI-class run, otherwise only from the owner's file.
func LoadConfig(ciClass bool) *Config {
	if ciClass {
		vals := map[string]string{}
		for _, k := range rosterReadKeys {
			if v := strings.TrimSpace(os.Getenv(k)); v != "" {
				vals[k] = v
			}
		}
		return parseConfig("ci", "environment (repository/organization Actions variables)", vals)
	}
	path := rosterPath()
	data, err := readRosterFile(path)
	if os.IsNotExist(err) {
		return &Config{Class: "write", Source: "config file " + path + " (absent)", Problems: []string{fmt.Sprintf(
			"no roster configured: %s does not exist. Write-class tools read the roster ONLY from this file — the environment is deliberately not consulted, so exporting %s has no effect. Create it with 0600 permissions.", path, envTrusted)}}
	}
	if err != nil {
		return &Config{Class: "write", Source: "config file " + path + " (unusable)", Problems: []string{fmt.Sprintf(
			"refusing to load the roster from %s: %v", path, err)}}
	}
	return parseConfig("write", "config file "+path, rosterValues(data))
}

func readRosterFile(path string) ([]byte, error) {
	for _, p := range []string{filepath.Dir(path), path} {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if p != path && !fi.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", p)
		}
		if err := ownfile.CheckRoster(p, fi, "read a roster"); err != nil {
			return nil, err
		}
	}
	return os.ReadFile(path)
}

func rosterValues(data []byte) map[string]string {
	vals := map[string]string{}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if val = strings.TrimSpace(strings.Trim(strings.TrimSpace(val), `"'`)); ok && val != "" && !strings.HasPrefix(line, "#") {
			vals[strings.TrimSpace(key)] = val
		}
	}
	return vals
}

func splitList(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(",; \t\n\r", r) })
}

// splitNameLogins splits name:login entries, keeping "ada lovelace:login" whole so it can be reported.
func splitNameLogins(raw string) (out []string) {
	for _, seg := range strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(",;\n\r", r) }) {
		var pending []string
		for _, w := range strings.FieldsFunc(seg, func(r rune) bool { return r == ' ' || r == '\t' }) {
			if w = strings.TrimSpace(w); w == "" {
				continue
			}
			switch strings.Index(w, ":") {
			case -1:
				pending = append(pending, w)
				continue
			case 0:
				out = append(append(out, pending...), w)
			default:
				out = append(out, strings.Join(append(pending, w), " "))
			}
			pending = nil
		}
		out = append(out, pending...)
	}
	return out
}

func splitIdentity(entry string) (login string, id int64, ok bool) {
	l, rest, _ := strings.Cut(entry, ":")
	l = lower(strings.TrimPrefix(strings.TrimSpace(l), "@"))
	if rest = strings.TrimSpace(rest); rest != "" {
		n, err := strconv.ParseInt(rest, 10, 64)
		if err != nil || n <= 0 {
			return "", 0, false
		}
		id = n
	}
	return l, id, l != ""
}

func parseBot(entry string) (BotIdentity, bool) {
	b := BotIdentity{Forge: "github", ForgeRaw: "github", Inferred: true}
	head, rest, found := strings.Cut(entry, ":")
	h := lower(head)
	_, numErr := strconv.ParseInt(h, 10, 64)
	known := h == "github" || h == "gitlab"
	if found && (known || h != "" && numErr != nil && strings.Contains(rest, ":")) {
		b.Forge, b.ForgeRaw, b.Inferred, entry = h, h, false, rest
		if !known {
			b.Forge = "unknown"
		}
	}
	var ok bool
	b.Slug, b.ID, ok = splitIdentity(entry)
	return b, ok
}

func structuralBot(l string) bool {
	return strings.HasSuffix(l, "[bot]") || strings.HasPrefix(l, "app/")
}

// nameShapeBot is a login that only looks like a bot's, which a pinned assertion can overrule.
func nameShapeBot(login string) bool {
	l := lower(login)
	return !structuralBot(l) && (strings.HasSuffix(l, "-app") || strings.HasSuffix(l, "-bot"))
}

func looksLikeBot(login string) bool { return structuralBot(lower(login)) || nameShapeBot(login) }

func (c *Config) waives(login string, id int64) bool {
	want, ok := c.Asserted[login]
	return id > 0 && nameShapeBot(login) && ok && want == id
}

func refusalHint(login string) string {
	if !nameShapeBot(login) {
		return ""
	}
	return fmt.Sprintf(" (no pinned %s entry for that exact login:id; a human whose username ends in -bot or -app loads only through one, on a login:id entry carrying the same id)", envAsserted)
}

func (c *Config) bad(format string, a ...any) {
	c.Problems = append(c.Problems, fmt.Sprintf(format, a...))
}

func validSlug(s string) bool {
	return strings.Count(s, "/") == 1 && !strings.HasPrefix(s, "/") && !strings.HasSuffix(s, "/")
}

func parseConfig(class, source string, vals map[string]string) *Config {
	c := &Config{Class: class, Source: source, Humans: map[string]int64{}, Bots: map[string]int64{}, Authors: map[string]int64{},
		BotIdents: map[string]BotIdentity{}, RoleBots: map[string]string{}, Logins: map[string]bool{}, Repos: map[string]string{},
		HumanLogins: map[string]string{}, FormerHumans: map[string]string{}, DisplayNames: map[string]string{},
		Asserted: map[string]int64{}, assertionUses: map[string][]string{}}
	for k := range vals {
		if slices.Contains(rosterKnownKeys, k) {
			continue
		}
		if strings.HasPrefix(k, "ASSAY_") {
			c.bad("%s: unknown key in the ASSAY_ namespace. It is not applied, so whatever it was meant to configure is EMPTY — and an empty control surface that reports itself configured is the failure this refusal exists to prevent", k)
			continue
		}
		c.UnknownKeys = append(c.UnknownKeys, k)
	}
	slices.Sort(c.UnknownKeys)
	if v := strings.TrimSpace(vals[envSchema]); v != "" && v != "1" {
		c.bad("%s=%q is not a schema version this build understands (it speaks %q). Refusing: a file written for a different format cannot be safely half-applied", envSchema, v, "1")
	}
	c.parseBots(vals[envBots])
	c.parseAssertions(vals[envAsserted])
	for _, entry := range splitList(vals[envTrusted]) {
		login, id, ok := splitIdentity(entry)
		if !ok {
			c.bad("%s: cannot parse entry %q — expected login[:id] with a positive numeric id", envTrusted, entry)
			continue
		}
		if looksLikeBot(login) {
			if !c.waives(login, id) {
				c.bad("%s lists %q, which renders as a bot/App account. App identities belong in %s%s", envTrusted, login, envBots, refusalHint(login))
				continue
			}
			c.assertionUses[login] = append(c.assertionUses[login], envTrusted)
		}
		c.Humans[login], c.Logins[login] = id, true
	}
	c.parseBless(strings.TrimSpace(vals[envBless]))
	for _, l := range slices.Sorted(maps.Keys(c.Asserted)) {
		if len(c.assertionUses[l]) == 0 {
			c.bad("%s: %q is asserted but no %s entry carries that pinned login:id pair. An unused assertion is refused", envAsserted, l, envTrusted+" or "+envBless)
		}
	}
	c.parseRepos(vals[envRepos])
	c.parseNameMap(envHumans, vals[envHumans], c.HumanLogins, "%s: entry %q maps to a bot/App/shared-agent login %q. The human-login map exists to establish that a HUMAN acted — it clears the verifier floor, the register human-authorisation check and --corroborate — so a bot/App value would let `human:<name>` resolve to the shared-agent identity the token exists to exclude. Refusing")
	c.parseNameMap(envFormer, vals[envFormer], c.FormerHumans, "%s: entry %q maps to a bot/App/shared-agent login %q. The former-humans map clears the verifier floor for a departed human, so a bot/App value would let `human:<name>` resolve to the shared-agent identity the token exists to exclude. Refusing")
	c.RiskExtra = splitList(vals[envRiskExtra])
	slices.Sort(c.RiskExtra)
	if home := strings.TrimSpace(vals[envHome]); home != "" && !validSlug(home) {
		c.bad("%s: %q is not an owner/name repo slug", envHome, home)
	} else {
		c.HomeRepo = home
	}
	for _, entry := range splitList(vals[envScan]) {
		if !validSlug(entry) {
			c.bad("%s: %q is not an owner/name repo slug", envScan, entry)
			continue
		}
		c.ScanRepos = append(c.ScanRepos, entry)
	}
	for _, entry := range splitList(vals[envAuthors]) {
		login, id, ok := splitIdentity(entry)
		switch {
		case !ok:
			c.bad("%s: cannot parse entry %q — expected login:id with a positive numeric id", envAuthors, entry)
		case looksLikeBot(login):
			c.bad("%s lists %q, which renders as a bot/App account. Desk App identities are trusted for boarding through %s, never through the human authorized-author set", envAuthors, login, envBots)
		case id == 0:
			c.bad("%s=%q carries no numeric id. The id is MANDATORY for an authorized author: this set decides who reaches the dispatch board unattended, and a deleted login can be re-registered by an attacker. Refusing the entry", envAuthors, entry)
		default:
			c.Authors[login] = id
		}
	}
	if raw := strings.TrimSpace(vals[envStampAuths]); raw != "" {
		c.StampAuthoritiesSet = true
		for _, a := range splitList(raw) {
			if !stampAuthorityRe.MatchString(a) {
				c.bad("%s: %q is not a stamp authority identifier ([0-9A-Za-z_.:-]+, the capture class of critical-security(<authority>))", envStampAuths, a)
				continue
			}
			c.StampAuthorities = append(c.StampAuthorities, a)
		}
		slices.Sort(c.StampAuthorities)
	}
	if raw := strings.TrimSpace(vals[envStreamCap]); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			c.bad("%s=%q is not a positive integer — it caps the number of active streams in a root, so a non-positive or non-numeric value is refused rather than silently disabling the cap", envStreamCap, raw)
		} else {
			c.StreamCap = n
		}
	}
	for _, entry := range strings.FieldsFunc(vals[envDisplay], func(r rune) bool { return strings.ContainsRune(";\n\r", r) }) {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		user, display, found := strings.Cut(entry, "=")
		if user, display = lower(user), strings.TrimSpace(display); !found || user == "" || display == "" {
			c.bad("%s: cannot parse entry %q — expected <username>=<display name> (entries separated by `;` or newline; the display name may contain spaces)", envDisplay, entry)
			continue
		}
		c.DisplayNames[user] = display
	}
	if len(c.Problems) > 0 {
		return &Config{Class: class, Source: source, Problems: c.Problems, Notices: c.Notices, Dropped: droppedKeys(vals, c.Problems)}
	}
	return c
}

func (c *Config) parseBots(raw string) {
	for _, entry := range splitList(raw) {
		role, rest, found := strings.Cut(entry, "=")
		if found {
			entry = rest
		}
		b, ok := parseBot(entry)
		if !ok {
			c.bad("%s: cannot parse entry %q — expected [role=]<forge>:slug-or-login[:id] (forge is github or gitlab; an entry with no forge is read as github). The id, when present, must be a positive number", envBots, entry)
			continue
		}
		c.BotIdents[b.Slug] = b
		for _, login := range b.acceptedLogins() {
			c.Logins[login] = true
		}
		if b.Forge == "github" {
			c.Bots[b.Slug] = b.ID
		}
		if role = lower(role); found && role != "" {
			c.RoleBots[role] = b.Slug
		}
	}
}

// parseAssertions reads the pinned humans whose login ends in -bot or -app. Only bots are in Logins yet.
func (c *Config) parseAssertions(raw string) {
	byID := map[int64]string{}
	for _, entry := range splitList(raw) {
		login, id, ok := splitIdentity(entry)
		_, dup := c.Asserted[login]
		msg := ""
		switch {
		case !ok || id <= 0:
			msg = "entry %q is not a pinned login:id pair — an assertion needs both the login and its positive numeric forge id; a bare login is never accepted"
		case structuralBot(login):
			msg = "entry %q names a forge-structural bot rendering (a [bot] suffix or an app/ prefix). The forge itself renders that account as an App; no assertion waives it"
		case !nameShapeBot(login):
			msg = "entry %q asserts nothing — the login does not end in -bot or -app, so the name check never refused it. Strike the entry"
		case c.Logins[login]:
			msg = "entry %q names a login the roster registers as an App/bot account. An assertion never turns a configured bot into a human"
		case dup:
			msg, entry = "login %q is asserted more than once — one pinned id per login", login
		case byID[id] != "":
			c.bad(envAsserted+": "+`id "%d" is asserted for both %q and %q — one forge id is one account`, id, byID[id], login)
			continue
		default:
			c.Asserted[login], byID[id] = id, login
			continue
		}
		c.bad(envAsserted+": "+msg, entry)
	}
}

func (c *Config) parseBless(raw string) {
	login, id, ok := splitIdentity(raw)
	_, isBot := c.Bots[login]
	switch {
	case raw == "":
	case strings.ContainsAny(raw, ",; \t\n\r"):
		c.bad("%s=%q contains a separator. It is a SINGLE identity, never a list: blessing the first entry (or every entry) of a list would silently grant the authority this variable exists to restrict. Refusing, exactly as if it were unset", envBless, raw)
	case !ok:
		c.bad("%s=%q cannot be parsed — expected login:id with a positive numeric id", envBless, raw)
	case id == 0:
		c.bad("%s=%q carries no numeric id. The id is MANDATORY for the blessing authority (unlike its siblings): a deleted login can be re-registered by an attacker, and the blessing authority is the highest-value target for that. Refusing, exactly as if it were unset", envBless, raw)
	case looksLikeBot(login) && !c.waives(login, id):
		c.bad("%s=%q names a bot/App/shared-agent account. The blessing is the authorisation half of the trust gate and has to be a HUMAN act — an App that could bless would admit external text into its own queue. Refusing%s", envBless, raw, refusalHint(login))
	case isBot:
		c.bad("%s=%q is also listed in %s. A trusted App is a trusted AUTHOR; it must never be the blessing authority", envBless, raw, envBots)
	default:
		if looksLikeBot(login) {
			c.assertionUses[login] = append(c.assertionUses[login], envBless)
		}
		c.BlessLogin, c.BlessID = login, id
		c.Humans[login], c.Logins[login] = id, true
	}
}

func (c *Config) parseRepos(raw string) {
next:
	for _, entry := range splitList(raw) {
		parts := strings.Split(entry, ":")
		slug := strings.TrimSpace(parts[0])
		owner, name, _ := strings.Cut(slug, "/")
		switch {
		case !validSlug(slug):
			c.bad("%s: %q is not an owner/name repo slug", envRepos, entry)
			continue
		case name == "*" && strings.Contains(owner, "*"):
			c.bad("%s: %q — the owner half of a pattern entry may not itself contain '*'", envRepos, entry)
			continue
		case name == "*" && len(parts) > 1:
			c.bad("%s: %q is a pattern entry (owner/*) and may not carry a ci/visibility policy — a pattern-matched repo gets fail-closed CI/visibility defaults (CI-required, visibility unknown) from the explicit census instead", envRepos, entry)
			continue
		}
		ci, vis := "ci", "unknown"
		for _, tok := range parts[1:] {
			switch t := lower(tok); t {
			case "ci", "no-ci":
				ci = t
			case "public", "private", "internal":
				vis = t
			case "":
			default:
				// Every unknown token is reported, then the entry is dropped.
				for _, tok := range parts[1:] {
					if !slices.Contains([]string{"ci", "no-ci", "public", "private", "internal", ""}, lower(tok)) {
						c.bad("%s: %q carries unknown policy token %q — expected ci|no-ci and public|private|internal", envRepos, slug, tok)
					}
				}
				continue next
			}
		}
		c.Repos[slug] = ci + ":" + vis
	}
}

func (c *Config) parseNameMap(key, raw string, into map[string]string, botMsg string) {
	for _, entry := range splitNameLogins(raw) {
		rawName, login, found := strings.Cut(entry, ":")
		name := lower(rawName)
		login = lower(login)
		switch {
		case !found || name == "" || login == "":
			c.bad("%s: cannot parse entry %q — expected name:login", key, entry)
		case looksLikeBot(login):
			c.bad(botMsg, key, entry, login)
		case strings.Join(strings.Fields(rawName), "") != rawName:
			c.Notices = append(c.Notices, key+": entry "+strconv.Quote(entry)+` is NOT applied — its name half contains a space. `+
				"The name is the neutral form stamped into an `On-behalf-of: human:<name>` trailer, which "+
				"cannot carry a space, so this one entry gives that human NO mapping: a write that needs "+
				"the neutral name refuses, and the ruling-impersonation guard does not recognise that name. "+
				"It does not refuse the rest of the roster. Write the name without spaces, e.g. "+
				"`ada-lovelace:<login>`")
		default:
			into[name] = login
		}
	}
}

// droppedKeys says of each key in a refused roster whether it was refused itself or only discarded with the rest.
func droppedKeys(vals map[string]string, problems []string) (out []string) {
	for _, k := range slices.Sorted(maps.Keys(vals)) {
		if !strings.HasPrefix(k, "ASSAY_") {
			continue
		}
		if slices.ContainsFunc(problems, func(p string) bool {
			rest, own := strings.CutPrefix(p, k)
			return own && rest != "" && strings.IndexByte(": =", rest[0]) >= 0
		}) {
			out = append(out, k+" — refused: its own value is named in a REFUSED line")
		} else {
			out = append(out, k+" — not applied: discarded with the refused roster (its own value was not refused; "+
				"it loads once every REFUSED line is fixed)")
		}
	}
	return out
}

func identString(login string, id int64) string {
	if id == 0 {
		return login
	}
	return login + ":" + strconv.FormatInt(id, 10)
}

func joinPairs[V any](m map[string]V, render func(string, V) string) string {
	var out []string
	for k, v := range m {
		out = append(out, render(k, v))
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

// Lines is the roster as every run reports it, values masked where a log may be public.
func (c *Config) Lines() []string {
	or := func(s, empty string) string {
		if s == "" {
			return empty
		}
		return s
	}
	eq := func(k, v string) string { return k + "=" + v }
	colon := func(k, v string) string { return k + ":" + v }
	streamCap, stamps := "(unset)", "(unset — the stamped-security arm grants nothing)"
	if c.StreamCap > 0 {
		streamCap = strconv.Itoa(c.StreamCap)
	}
	if c.StampAuthoritiesSet {
		stamps = strings.Join(c.StampAuthorities, ",")
	}
	lines := []string{fmt.Sprintf("class=%s source=%s configured=%t", c.Class, c.Source, c.Configured())}
	pairs := [][2]string{
		{envBless, or(identString(c.BlessLogin, c.BlessID), "(unset)")},
		{envTrusted, joinPairs(c.Humans, identString)},
		{envBots, joinPairs(c.Bots, identString)},
		{"role-bindings", or(joinPairs(c.RoleBots, eq), "(none bound — every role-gated identity check REFUSES)")},
		{envRepos, joinPairs(c.Repos, colon)},
		{envHumans, joinPairs(c.HumanLogins, eq)},
		{envFormer, joinPairs(c.FormerHumans, eq)},
		{envRiskExtra, strings.Join(c.RiskExtra, ",")},
		{envHome, c.HomeRepo},
		{envScan, strings.Join(c.ScanRepos, ",")},
		{envAuthors, joinPairs(c.Authors, identString)},
		{envStreamCap, streamCap},
		{envStampAuths, stamps},
		{envDisplay, joinPairs(c.DisplayNames, eq)},
	}
	if len(c.Asserted) > 0 {
		var uses []string
		for l, id := range c.Asserted {
			uses = append(uses, fmt.Sprintf("%s:%d (name check waived for %s)", l, id, strings.Join(slices.Sorted(slices.Values(c.assertionUses[l])), ",")))
		}
		slices.Sort(uses)
		pairs = append(pairs, [2]string{envAsserted, strings.Join(uses, ", ")})
	}
	masked := echoMasked()
	for _, p := range pairs {
		if masked {
			p[1] = maskValue(p[1])
		}
		lines = append(lines, eq(p[0], p[1]))
	}
	if len(c.UnknownKeys) > 0 {
		lines = append(lines, "unrecognised-keys="+strings.Join(c.UnknownKeys, ",")+" (IGNORED)")
	}
	text := func(s string) string {
		if masked {
			return maskQuoted(s)
		}
		return s
	}
	for _, p := range c.Problems {
		lines = append(lines, "REFUSED — "+text(p))
	}
	for _, d := range c.Dropped {
		lines = append(lines, "DROPPED "+d)
	}
	for _, n := range c.Notices {
		lines = append(lines, "NOTICE — "+text(n))
	}
	for i := range lines {
		lines[i] = "assay-config: " + lines[i]
	}
	return lines
}

const echoMask = "masked in CI"

var quotedSpanRe = regexp.MustCompile(`(?s)"(?:[^"\\]|\\.)*"?`)

// maskQuoted replaces every quoted value; an unterminated one swallows the rest.
func maskQuoted(s string) string { return quotedSpanRe.ReplaceAllString(s, `"`+echoMask+`"`) }

func maskValue(v string) string {
	if v == "" || v == "(unset)" {
		return v
	}
	if strings.HasSuffix(v, ")") {
		for _, sentinel := range []string{"(unset — ", "(none bound — ", "(EMPTY — "} {
			if strings.HasPrefix(v, sentinel) {
				return v
			}
		}
	}
	n := 0
	for part := range strings.SplitSeq(v, ",") {
		if strings.TrimSpace(part) != "" {
			n++
		}
	}
	return fmt.Sprintf("(%d entr(ies), %s)", n, echoMask)
}
