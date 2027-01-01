package tree

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
)

// rosterFile names who is trusted. It lives outside the repository on purpose: a change to the
// repository must not be able to change who may approve it.
const rosterFile = fact.RosterFile

// askedIn tells the runner of a check, if this is the home of one, that a roster was missed.
func askedIn(home string) {
	if f, err := os.OpenFile(filepath.Join(home, fact.RosterAsked), os.O_WRONLY|os.O_APPEND, 0); err == nil {
		_, _ = f.WriteString("yes\n")
		_ = f.Close()
	}
}

// readConfig reads the roster. In CI it comes from the environment; anywhere else only from the
// file, so that a stray export cannot widen trust. One bad entry empties all of it.
func readConfig(env []string) (conf *Config, problems []string) {
	vals, file, copied := map[string]string{}, "", false
	defer func() {
		b, _ := json.Marshal([]any{vals, conf.Unread, conf.Bad, problems})
		conf.digest = digest(string(b))
	}()
	take := func(env []string) {
		for _, kv := range env {
			if k, v, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "ASSAY_") && strings.TrimSpace(v) != "" {
				vals[k] = strings.TrimSpace(v)
			}
		}
	}
	switch {
	case env != nil:
		take(env)
	case strings.EqualFold(os.Getenv("GITHUB_ACTIONS"), "true"):
		for _, k := range trust.KnownRosterKeys() { // a job has variables of its own that also start with ASSAY_
			if v := strings.TrimSpace(os.Getenv(k)); v != "" {
				vals[k] = v
			}
		}
	default:
		home, err := os.UserHomeDir()
		if err != nil {
			return &Config{Unread: true}, []string{err.Error()}
		}
		p := filepath.Join(home, rosterFile)
		err = errors.Join(ownFile(filepath.Dir(p)), ownFile(p))
		if errors.Is(err, fs.ErrNotExist) {
			if !testing.Testing() { // the tests of statusgen look for a roster that is not there as well
				askedIn(home)
			}
			return &Config{Unread: true}, []string{"there is no roster at ~/" + rosterFile}
		}
		var raw []byte
		if err == nil {
			raw, err = os.ReadFile(p)
		}
		if err != nil { // the log of a runner need not say where its home is
			return &Config{Unread: true}, []string{strings.ReplaceAll(err.Error(), home+string(filepath.Separator), "~/")}
		}
		vals, file, copied = trust.ParseDotenv(string(raw)), p, strings.HasPrefix(string(raw), copyHead)
	}
	c, bad := parseConfig(vals)
	c.file = file
	if copied || trust.EchoRunsInCI(os.Getenv) { // the log of a runner is often public, and an entry names a person
		mask(bad)
		mask(c.Notes)
	}
	if bad != nil {
		return &Config{Bad: true, RiskPaths: c.RiskPaths, RiskWords: c.RiskWords}, bad // they can only add risk
	}
	return c, nil
}

// Digest tells two reads of the roster apart: another one admits other people.
func (c *Config) Digest() string { return c.digest }

func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// RosterProblems is what is wrong with the roster, when it is Bad.
func (t *Tree) RosterProblems() (out []string) {
	for _, g := range t.Gaps {
		if g.Path == rosterFile {
			out = append(out, g.Why)
		}
	}
	return out
}

func mask(l []string) {
	for i := range l {
		l[i] = trust.MaskQuotedSpans(l[i])
	}
}

// ReposKey lists the repositories the desk works with, this one and every neighbour that a check
// reads: owner/name, then :ci or :no-ci, then :public, :private or :internal. State the visibility
// of each. One without counts as private, so records of a public repository will not name it; a
// repository that does not state its own counts as public.
const ReposKey = "ASSAY_ALLOWED_REPOS"

func parseConfig(vals map[string]string) (*Config, []string) {
	c := &Config{Humans: map[string]fact.Actor{}, Former: map[string]fact.Actor{}, Authors: map[string]fact.Actor{},
		Bots: map[string]fact.Actor{}, Repos: map[string]string{}, Opts: map[string]string{}}
	c.RiskPaths, c.RiskWords = riskPathsOf(vals)
	var bad []string
	no := func(key, entry, why string) { bad = append(bad, fmt.Sprintf("%s: %q %s", key, entry, why)) }
	known := map[string]bool{}
	for _, k := range trust.KnownRosterKeys() {
		known[k] = true
	}
	for k, v := range vals {
		if c.Opts[k] = v; strings.HasPrefix(k, "ASSAY_") && !known[k] {
			no(k, v, "is under a key this version does not know")
		}
	}
	if v := vals["ASSAY_ROSTER_SCHEMA"]; v != "" && v != "1" {
		no("ASSAY_ROSTER_SCHEMA", v, "is not a schema this version reads")
	}

	apps, slugs := map[string]bool{}, map[string]bool{}
	for _, e := range trust.SplitList(vals["ASSAY_TRUSTED_BOT_SLUGS"]) {
		role, spec, named := strings.Cut(e, "=")
		if !named {
			role, spec = "", e
		}
		b, ok := trust.ParseBot(spec, trust.ObserveUnknownForge)
		if !ok {
			no("ASSAY_TRUSTED_BOT_SLUGS", e, "is not [role=][forge:]slug[:id]")
			continue
		}
		if b.Forge != "github" && b.Forge != "gitlab" { // its number would be somebody else's here
			c.Notes = append(c.Notes, fmt.Sprintf("ASSAY_TRUSTED_BOT_SLUGS: %q is on the forge %q, which this version does not read, so no account counts as it", e, b.Forge))
			continue
		}
		slugs[b.Slug] = true
		for _, l := range trust.AcceptedLogins(b.Forge, b.Slug) {
			apps[l] = true
			c.Trusted = append(c.Trusted, fact.Actor{Login: l, UID: b.ID, Kind: "app"})
		}
		if role = strings.ToLower(strings.TrimSpace(role)); role == "" {
			role = b.Slug
		}
		login := b.Slug
		if b.Forge == "github" {
			login += "[bot]"
		}
		c.forges = append(c.forges, b.Forge)
		c.Bots[role] = fact.Actor{Login: login, UID: b.ID, Kind: "app"}
	}

	c.roleEmails(vals[roleEmailsKey])

	assert, abad := trust.ParseHumanAssertions(vals[trust.HumanAssertionsKey], apps)
	bad = append(bad, abad...)
	uses := map[string][]string{}
	uid := map[string]int64{} // of every login that some key gives one
	pin := map[string]int64{} // by the keys that say who is trusted, which is what a person who decides needs
	// person admits one human login; a name that looks like a bot needs an explicit assertion.
	person := func(key, entry string, needID bool) (fact.Actor, bool) {
		login, id, ok := trust.SplitIdentity(entry)
		switch {
		case !ok:
			no(key, entry, "is not login[:id]")
		case needID && id == 0:
			no(key, entry, "needs the numeric id: a deleted login can be registered again by someone else")
		case apps[login]:
			no(key, entry, "is also a trusted app")
		case trust.LooksLikeBot(login) && !assert.Waives(login, id):
			no(key, entry, "looks like an app or a shared agent account")
		case id != 0 && uid[login] != 0 && uid[login] != id:
			no(key, entry, "has another id than the same login elsewhere in the roster: only one of them is that account")
		default:
			if trust.LooksLikeBot(login) {
				uses[login] = append(uses[login], key)
			}
			if id != 0 {
				uid[login] = id
				if key != "ASSAY_AUTHORIZED_AUTHORS" {
					pin[login] = id
				}
			}
			return fact.Actor{Login: login, UID: id, Kind: "human"}, true
		}
		return fact.Actor{}, false
	}
	for _, e := range trust.SplitList(vals["ASSAY_TRUSTED_LOGINS"]) {
		if a, ok := person("ASSAY_TRUSTED_LOGINS", e, false); ok {
			c.Trusted = append(c.Trusted, a)
		}
	}
	if v := vals["ASSAY_BLESS_LOGIN"]; v != "" { // one identity, never a list
		if a, ok := person("ASSAY_BLESS_LOGIN", v, true); ok && slugs[a.Login] {
			no("ASSAY_BLESS_LOGIN", v, "is also a trusted app, and only a person may admit outside work")
		} else if ok {
			c.Bless = a
			c.Trusted = append(c.Trusted, a)
		}
	}
	bad = append(bad, trust.UnusedProblems(assert, uses, "ASSAY_TRUSTED_LOGINS", "ASSAY_BLESS_LOGIN")...)
	for _, e := range trust.SplitList(vals["ASSAY_AUTHORIZED_AUTHORS"]) {
		if a, ok := person("ASSAY_AUTHORIZED_AUTHORS", e, true); ok {
			c.Authors[a.Login] = a
		}
	}
	for _, m := range []struct {
		key string
		to  map[string]fact.Actor
		ids map[string]int64
	}{{"ASSAY_HUMAN_LOGIN_MAP", c.Humans, pin}, {"ASSAY_FORMER_HUMAN_LOGIN_MAP", c.Former, uid}} {
		key := m.key
		for _, e := range trust.SplitNameLoginList(vals[key]) {
			name, login, ok := strings.Cut(e, ":")
			name, login = strings.ToLower(strings.TrimSpace(name)), strings.ToLower(strings.TrimSpace(login))
			switch {
			case !ok || name == "" || login == "":
				no(key, e, "is not name:login")
			case trust.LooksLikeBot(login):
				no(key, e, "maps a person to an app or a shared agent account")
			case trust.NameHasWhitespace(name): // can never match a name in a record
				c.Notes = append(c.Notes, trust.SpacedNameNotice(key, e))
			default:
				m.to[name] = fact.Actor{Login: login, UID: m.ids[login], Kind: "human"}
			}
		}
	}

	const nobody = "%s: %q has no account id, so nothing that this account does counts; state it as %s"
	for _, role := range slices.Sorted(maps.Keys(c.Bots)) {
		if b := c.Bots[role]; b.UID == 0 {
			c.Notes = append(c.Notes, fmt.Sprintf(nobody, "ASSAY_TRUSTED_BOT_SLUGS", role, "role=slug:id"))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.Humans)) {
		if h := c.Humans[name]; h.UID == 0 {
			c.Notes = append(c.Notes, fmt.Sprintf(nobody, "ASSAY_HUMAN_LOGIN_MAP", name, "login:id in ASSAY_TRUSTED_LOGINS or ASSAY_BLESS_LOGIN"))
		}
	}

	for _, e := range trust.SplitList(vals[ReposKey]) {
		slug, policy, _ := strings.Cut(e, ":")
		slug = strings.TrimSpace(slug)
		if !repoSlug(slug) || strings.HasSuffix(slug, "/*") && policy != "" {
			no(ReposKey, e, "is not owner/name[:policy] or owner/*")
			continue
		}
		c.Repos[slug] = "unknown"
		for _, p := range strings.Split(policy, ":") {
			switch p = strings.ToLower(strings.TrimSpace(p)); p {
			case "", "ci", "no-ci":
			case "public", "private", "internal":
				c.Repos[slug] = p
			default:
				no(ReposKey, e, "has an unknown policy")
			}
		}
	}
	for _, e := range trust.SplitList(vals["ASSAY_SCAN_REPOS"]) {
		if !repoSlug(e) || strings.Contains(e, "*") {
			no("ASSAY_SCAN_REPOS", e, "is not owner/name")
		}
	}
	strong, void := trust.StrongModels(vals[trust.StrongModelsKey])
	c.Strong, c.Notes = strong, append(c.Notes, void...) // a name that does not read takes nobody's trust away
	if c.HomeRepo = vals["ASSAY_HOME_REPO"]; c.HomeRepo != "" && !repoSlug(c.HomeRepo) {
		no("ASSAY_HOME_REPO", c.HomeRepo, "is not owner/name")
	}
	if v := vals["ASSAY_STREAM_CAP"]; v != "" {
		if c.StreamCap = atoi(v); c.StreamCap < 1 {
			no("ASSAY_STREAM_CAP", v, "is not a positive number")
		}
	}
	return c, bad
}

// roleEmailsKey binds a role of the roster to the address that its account commits with, role=address:
// on GitLab the address of a service account does not carry the account's number.
const roleEmailsKey = "ASSAY_GITLAB_ROLE_EMAILS"

// roleEmails reads them. Such an address says who is meant, as every address does; anybody can type
// it. One that is bound to two accounts says nothing.
func (c *Config) roleEmails(list string) {
	twice := map[string]bool{}
	for _, e := range trust.SplitList(list) {
		role, email, _ := strings.Cut(strings.ToLower(e), "=")
		role, email = strings.TrimSpace(role), strings.TrimSpace(email)
		a := c.Bots[role]
		had, there := c.emails[email]
		switch {
		case a.UID == 0 || strings.HasSuffix(a.Login, "[bot]") || strings.Count(email, "@") != 1:
			c.Notes = append(c.Notes, fmt.Sprintf("%s: %q is not role=address of a GitLab account that the roster gives a number", roleEmailsKey, e))
		case twice[email] || there && had != a:
			twice[email] = true
			delete(c.emails, email)
			c.Notes = append(c.Notes, fmt.Sprintf("%s: %q is an address of two accounts, so it names neither", roleEmailsKey, e))
		default:
			if c.emails == nil {
				c.emails = map[string]fact.Actor{}
			}
			c.emails[email] = a
		}
	}
}

// ActorOf is the account that a commit by this author names.
func (c *Config) ActorOf(email, name string) fact.Actor {
	a := actorOf(email, name)
	if c != nil && a.UID == 0 {
		if known, ok := c.emails[strings.ToLower(strings.TrimSpace(email))]; ok {
			return known
		}
	}
	return a
}

// OnGitLab: the roster has this account there.
func (c *Config) OnGitLab(a fact.Actor) bool {
	if c == nil || a == (fact.Actor{}) {
		return false
	}
	for _, b := range c.Bots {
		if !strings.HasSuffix(b.Login, "[bot]") && b.Same(a) == fact.Pass {
			return true
		}
	}
	return false
}

// names gives the commits the accounts that the roster knows by their address.
func (c *Config) names(cs []*Commit) {
	for _, k := range cs {
		if k.Author.UID == 0 {
			if a, ok := c.emails[k.Email]; ok {
				k.Author = a
			}
		}
	}
}

func repoSlug(s string) bool {
	owner, name, _ := strings.Cut(s, "/")
	return owner != "" && name != "" && !strings.Contains(name, "/") && !strings.Contains(owner, "*")
}

// ReadConfig reads who is trusted without reading a repository, with the entries that do not read.
func ReadConfig(env []string) (*Config, []string) { return readConfig(env) }

// Person is the short name of somebody of the roster, found by it or by the login. As the person a run was
// made for, the name is a note and gives nobody any authority.
func (c *Config) Person(name string) (string, bool) {
	if c == nil || c.Bad {
		return "", false
	}
	for _, short := range slices.Sorted(maps.Keys(c.Humans)) {
		for _, known := range []string{short, c.Humans[short].Login} {
			if known != "" && strings.EqualFold(known, strings.TrimSpace(name)) {
				return short, true
			}
		}
	}
	return "", false
}

// Lists: the roster names this account now, as a person, an author or an app. One that it keeps as a former
// one is not among them.
func (c *Config) Lists(a fact.Actor) bool {
	if c == nil || c.Bad {
		return false
	}
	is := func(b fact.Actor) bool { return a.Same(b) == fact.Pass }
	return slices.ContainsFunc(c.Trusted, is) || slices.ContainsFunc(slices.Collect(maps.Values(c.Humans)), is) ||
		slices.ContainsFunc(slices.Collect(maps.Values(c.Authors)), is)
}

// Owner is the short name of the bless login, for whom an app works when it is told nothing else.
func (c *Config) Owner() string {
	if c == nil || c.Bad || c.Bless.UID == 0 {
		return ""
	}
	for _, short := range slices.Sorted(maps.Keys(c.Humans)) {
		if c.Humans[short].UID == c.Bless.UID {
			return short
		}
	}
	return ""
}
