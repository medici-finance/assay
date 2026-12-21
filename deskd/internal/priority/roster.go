package priority

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

var loginRE = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")
var errInvalidRoster = errors.New("cell roster missing, ambiguous or unsafe")

func (r Roster) Human(login string) bool {
	login = strings.ToLower(login)
	return loginRE.MatchString(login) && len(login) <= 39 && slices.Contains(r.Trusted, login)
}
func (r Roster) Verified(name string, id int64) bool {
	name = strings.ToLower(name)
	return id > 0 && r.Human(name) && (r.ids[name] == 0 || r.ids[name] == id)
}
func LocalRoster(ctx context.Context) (Roster, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Roster{}, err
	}
	return ReadRoster(filepath.Join(home, ".config", "assay", "roster.env"))
}

// ReadRoster never sources shell code or merges identities from the launcher's environment.
// Keep a strict subset of deskcore/trust here. The standalone deskd module
// builds without a sibling deskcore checkout. ParseDotenv ignores empty
// assignments and SplitIdentity accepts a trailing colon as unpinned. For
// browser sign-in a cleared list must revoke trust and a broken pin must
// fail closed. TestRosterAccountPins covers these deliberate differences.
func ReadRoster(path string) (Roster, error) {
	for _, p := range []string{path, filepath.Dir(path)} {
		st, e := os.Stat(p)
		if e != nil || runtime.GOOS != "windows" && st.Mode().Perm()&0022 != 0 || p == path && (!st.Mode().IsRegular() || st.Size() > 1<<20) {
			return Roster{}, errInvalidRoster
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Roster{}, errInvalidRoster
	}
	vals := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		key, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if !ok {
			continue
		}
		k := strings.TrimSpace(key)
		switch k {
		case "ASSAY_BLESS_LOGIN", "ASSAY_TRUSTED_LOGINS", "ASSAY_TRUSTED_BOT_SLUGS":
			value, err := rosterValue(v)
			if err != nil {
				return Roster{}, err
			}
			vals[k] = strings.ToLower(value)
		}
	}
	split := func(key string) []string {
		return strings.FieldsFunc(vals[key], func(c rune) bool { return strings.ContainsRune(",; \t\r\n", c) })
	}
	var r Roster
	clean := func(v string) string {
		l, _, _ := strings.Cut(v, ":")
		l = strings.TrimPrefix(l, "@")
		if !loginRE.MatchString(l) || len(l) > 39 {
			return ""
		}
		return l
	}
	rat := split("ASSAY_BLESS_LOGIN")
	if len(rat) != 1 || clean(rat[0]) == "" {
		return Roster{}, errInvalidRoster
	}
	r.Ratifier = clean(rat[0])
	r.ids = make(map[string]int64)
	for _, entry := range append(rat, split("ASSAY_TRUSTED_LOGINS")...) {
		l := clean(entry)
		if l == "" {
			continue
		}
		if _, suffix, ok := strings.Cut(entry, ":"); ok {
			id, e := strconv.ParseInt(suffix, 10, 64)
			if e != nil || id <= 0 || r.ids[l] != 0 && r.ids[l] != id {
				return Roster{}, errInvalidRoster
			}
			r.ids[l] = id
		}
	}
	r.Trusted = []string{r.Ratifier}
	for _, entry := range split("ASSAY_TRUSTED_LOGINS") {
		if l := clean(entry); l != "" && !slices.Contains(r.Trusted, l) {
			r.Trusted = append(r.Trusted, l)
		}
	}
	for _, entry := range split("ASSAY_TRUSTED_BOT_SLUGS") {
		if _, rest, ok := strings.Cut(entry, "="); ok {
			entry = rest
		}
		entry = strings.TrimPrefix(entry, "github:")
		if strings.HasPrefix(entry, "gitlab:") || strings.Count(entry, ":") > 1 {
			continue
		}
		slug, _, _ := strings.Cut(entry, ":")
		if loginRE.MatchString(slug) {
			r.Apps = append(r.Apps, slug)
			r.Trusted = append(r.Trusted, slug+"[bot]", "app/"+slug)
		}
	}
	return r, nil
}

// rosterValue accepts a single list, optionally quoted as a whole, and a
// trailing comment. No roster identity can contain a literal hash or quote.
func rosterValue(raw string) (string, error) {
	value, _, comment := strings.Cut(raw, "#")
	if comment && value != "" && !strings.HasSuffix(value, " ") && !strings.HasSuffix(value, "\t") {
		return "", errInvalidRoster
	}
	value = strings.TrimSpace(value)
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	if strings.ContainsAny(value, "\"'") {
		return "", errInvalidRoster
	}
	return value, nil
}
