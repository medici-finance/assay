package gitcore

import "regexp"

var scpAuthority = regexp.MustCompile(`^(?:[A-Za-z0-9._-]+@)?([A-Za-z0-9._-]+)$`)

// SCPHost returns the host in authority, the `[user@]host` part of an scp-style
// remote address. The user and the host may hold only ASCII letters, digits,
// dot, underscore and hyphen: git gives other characters (square brackets, for
// example) a meaning of their own when it picks the host to connect to, so ok
// is false for them and the caller must not name a host.
func SCPHost(authority string) (host string, ok bool) {
	m := scpAuthority.FindStringSubmatch(authority)
	if m == nil {
		return "", false
	}
	return m[1], true
}
