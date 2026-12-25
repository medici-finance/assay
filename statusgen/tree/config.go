package tree

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
)

// rosterFile names who is trusted. It lives outside the repository on purpose: a change to the
// repository must not be able to change who may approve it.
const rosterFile = ".config/assay/roster.env"

// readConfig reads the roster. In CI it comes from the environment; anywhere else only from the
// file, so that a stray export cannot widen trust. One bad entry empties all of it.
func readConfig(env []string) (*Config, []string) {
	vals := map[string]string{}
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
			return &Config{}, []string{err.Error()}
		}
		p := filepath.Join(home, rosterFile)
		err = errors.Join(ownFile(filepath.Dir(p)), ownFile(p))
		if errors.Is(err, fs.ErrNotExist) {
			return &Config{}, []string{"there is no roster at ~/" + rosterFile}
		}
		var raw []byte
		if err == nil {
			raw, err = os.ReadFile(p)
		}
		if err != nil { // the log of a runner need not say where its home is
			return &Config{}, []string{strings.ReplaceAll(err.Error(), home+string(filepath.Separator), "~/")}
		}
		vals = trust.ParseDotenv(string(raw))
	}
	c, bad := parseConfig(vals)
	if trust.EchoRunsInCI(os.Getenv) { // the log of a runner is often public, and an entry names a person
		mask(bad)
		mask(c.Notes)
	}
	if bad != nil {
		return &Config{Bad: true}, bad
	}
	return c, nil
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
		c.Bots[role] = fact.Actor{Login: login, UID: b.ID, Kind: "app"}
	}

	assert, abad := trust.ParseHumanAssertions(vals[trust.HumanAssertionsKey], apps)
	bad = append(bad, abad...)
	uses := map[string][]string{}
	uid := map[string]int64{}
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
		default:
			if trust.LooksLikeBot(login) {
				uses[login] = append(uses[login], key)
			}
			if id != 0 {
				uid[strings.ToLower(login)] = id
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
	for key, to := range map[string]map[string]fact.Actor{"ASSAY_HUMAN_LOGIN_MAP": c.Humans, "ASSAY_FORMER_HUMAN_LOGIN_MAP": c.Former} {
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
				to[name] = fact.Actor{Login: login, UID: uid[login], Kind: "human"}
			}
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

func repoSlug(s string) bool {
	owner, name, _ := strings.Cut(s, "/")
	return owner != "" && name != "" && !strings.Contains(name, "/") && !strings.Contains(owner, "*")
}

// ReadConfig reads who is trusted without reading a repository, with the entries that do not read.
func ReadConfig(env []string) (*Config, []string) { return readConfig(env) }
