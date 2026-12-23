package gitcore

import (
	"regexp"
	"strings"
)

var scpAuthority = regexp.MustCompile(`^(?:[A-Za-z0-9._-]+@)?([A-Za-z0-9._-]+)$`)

// SCPHost returns the host in authority, the `[user@]host` part of an scp-style
// remote address. The user and the host may hold only ASCII letters, digits,
// dot, underscore and hyphen; ok is false for any other character, and the
// caller must not name a host.
func SCPHost(authority string) (host string, ok bool) {
	m := scpAuthority.FindStringSubmatch(authority)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// PlainSSHPath reports whether path, the text after the host of an ssh or
// scp-style remote address, is free of URL delimiters and escapes.
func PlainSSHPath(path string) bool {
	return !strings.ContainsAny(path, `?#%@[]\`)
}
