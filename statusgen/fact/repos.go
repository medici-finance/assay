package fact

import (
	"path"
	"slices"
	"strings"
)

// ParseRepo reads one entry of a check's repos: a repository that stands beside this one, as its
// name or, when no register here lists it, as owner/name; @<full commit id> may follow. name is
// also the name of its folder. A path or an address is never an entry.
func ParseRepo(s string) (name, commit string, ok bool) {
	of, commit, at := strings.Cut(s, "@")
	owner, name, owned := strings.Cut(of, "/")
	if !owned {
		owner, name = "", of
	}
	ok = (!owned || word(owner, "")) && word(name, "_.")
	if at {
		ok = ok && (len(commit) == 40 || len(commit) == 64) && strings.Trim(commit, "0123456789abcdef") == ""
	}
	return name, commit, ok
}

// RepoSlug is the owner/name an entry of repos gives, "" when it gives only a name.
func RepoSlug(s string) string {
	of, _, _ := strings.Cut(s, "@")
	if _, _, ok := ParseRepo(s); !ok || !strings.Contains(of, "/") {
		return ""
	}
	return of
}

// Reads reports whether c declares that it reads repo, an owner/name, beside its own repository.
func (c Check) Reads(repo string) bool {
	return slices.ContainsFunc(c.Repos, func(entry string) bool {
		name, _, _ := ParseRepo(entry)
		slug := RepoSlug(entry)
		return strings.EqualFold(name, path.Base(repo)) && (slug == "" || strings.EqualFold(slug, repo))
	})
}

func word(s, more string) bool {
	return s != "" && !strings.ContainsAny(s[:1], ".-_") &&
		strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-"+more) == ""
}
