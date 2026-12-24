package fact

import "strings"

// ParseRepo reads one entry of a check's repos: the name of a repository that stands beside this
// one, or <name>@<full commit id>. A path or an address is never a name.
func ParseRepo(s string) (name, commit string, ok bool) {
	name, commit, at := strings.Cut(s, "@")
	ok = name != "" && !strings.ContainsAny(name[:1], ".-_") &&
		strings.Trim(name, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.") == ""
	if at {
		ok = ok && (len(commit) == 40 || len(commit) == 64) && strings.Trim(commit, "0123456789abcdef") == ""
	}
	return name, commit, ok
}
