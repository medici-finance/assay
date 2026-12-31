package deskkit

// personaldata.go — the generic PERSONAL-DATA pass of the outbound-write check (outbound.go).
//
// Two shapes, both GENERIC: an e-mail address and a telephone number. Nothing here names a
// deployment, a person or a domain a deployment uses; the only compiled values are the forge
// no-reply domains and the reserved documentation names (RFC 2606 / RFC 6761), which are
// public by definition. A deployment that needs to allow more says so through its own
// configuration layer, never through this list.
//
// THE SPLIT BETWEEN REFUSE AND NOTICE follows the same three-state rule selfcontain.go does.
//
//   - pii.email REFUSES: an address outside the allow-list is unambiguous. The user@host of
//     a git remote is not an address, but only when it looks like one (looksLikeGitRemote).
//   - pii.phone REFUSES: a `+` followed by 8-15 digits (optional space, dot, hyphen and
//     parenthesis separators) is the international (E.164) shape, and nothing else in a desk
//     body is spelled that way. The same with a parenthesised area code, `+1 (415) ...`, has
//     two separators in one gap and is matched by its own pattern.
//   - pii.phone-ambiguous NOTICES: a separator-grouped 10-11 digit run with no `+` is also
//     what an order number, a build id or a formatted count looks like. Refusing it would
//     strand legitimate work on a false positive, so it is reported, never blocked.

import (
	"regexp"
	"strings"
)

var (
	// reEmail matches an e-mail address. The local part admits `[` and `]` so a forge
	// bot's no-reply address (`<id>+<slug>[bot]@users.noreply.github.com`) is matched
	// WHOLE and passes through the allow-list below, rather than escaping the pattern by
	// accident of its brackets.
	reEmail = regexp.MustCompile(`[A-Za-z0-9._%+\[\]-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	// rePhoneE164 matches the international shape: `+`, a digit, then digits and single
	// separators, ending on a digit. The digit count is checked separately (8-15).
	rePhoneE164 = regexp.MustCompile(`\+[0-9](?:[ .()-]?[0-9]){5,20}`)
	// rePhoneArea matches a country code, then an area code in BALANCED parentheses, then
	// 4-10 more digits, with up to two separators in a gap. What follows the number never
	// clears it: a date or an extension after it is still a number that was published.
	rePhoneArea = regexp.MustCompile(`\+[0-9]{1,3}[ .-]{0,2}\( ?[0-9]{1,5} ?\)[ .-]{0,2}[0-9](?:[ .-]{0,2}[0-9]){3,9}`)
	// rePhoneGrouped matches a separator-grouped 10-11 digit run: an optional leading `1`
	// group, then 3-3-4 with separators.
	rePhoneGrouped = regexp.MustCompile(`(?:1[-. ])?\(?[0-9]{3}\)?[-. ][0-9]{3}[-. ][0-9]{4}`)
)

// emailAllowedDomains are the compiled no-reply and documentation domains. A domain is
// allowed when it EQUALS an entry or is a subdomain of one.
var emailAllowedDomains = []string{
	"users.noreply.github.com",
	"noreply.gitlab.com",
	"example.com",
	"example.org",
	"example.net",
}

// emailAllowedTLDs are the reserved top-level names (RFC 2606 / RFC 6761).
var emailAllowedTLDs = []string{"example", "invalid", "test"}

// emailAllowedExact are single addresses allowed verbatim.
var emailAllowedExact = []string{"noreply" + "@" + "github.com"}

// emailAllowed reports whether addr is on the compiled allow-list or is the no-reply
// address of one of the roster's own bot identities.
func emailAllowed(addr string) bool {
	if defaultEmailAllowed(addr) {
		return true
	}
	for _, b := range EffectiveConfig().BotIdents {
		if b.CommitEmailSpec().Accepts(strings.ToLower(addr)) {
			return true
		}
	}
	return false
}

func defaultEmailAllowed(addr string) bool {
	a := strings.ToLower(addr)
	for _, e := range emailAllowedExact {
		if a == e {
			return true
		}
	}
	at := strings.LastIndexByte(a, '@')
	if at < 0 {
		return false
	}
	domain := a[at+1:]
	for _, d := range emailAllowedDomains {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}
	if dot := strings.LastIndexByte(domain, '.'); dot >= 0 {
		tld := domain[dot+1:]
		for _, t := range emailAllowedTLDs {
			if tld == t {
				return true
			}
		}
	}
	return false
}

// piiFinding is one personal-data match: its rule id, the 1-based line and the span.
type piiFinding struct {
	rule string
	line int
	span string
}

// personalDataScan returns every personal-data finding in s, refusals and notices alike,
// in text order per rule. It is pure: no I/O beyond the roster accessor emailAllowed reads.
func personalDataScan(s string) []piiFinding {
	return scanPersonalData(s, emailAllowed)
}

func scanPersonalData(s string, allowEmail func(string) bool) []piiFinding {
	var out []piiFinding
	for _, loc := range reEmail.FindAllStringIndex(s, -1) {
		span := s[loc[0]:loc[1]]
		if allowEmail(span) || isGitRemoteUserinfo(s, loc[0], loc[1]) {
			continue
		}
		out = append(out, piiFinding{rule: RulePIIEmail, line: lineOf(s, loc[0]), span: span})
	}
	var e164 [][]int
	for _, loc := range rePhoneE164.FindAllStringIndex(s, -1) {
		// A `+` glued to a word or number ("1+2", a semver build suffix) is arithmetic or
		// metadata, not a dialling prefix.
		if loc[0] > 0 && isAlnumByte(s[loc[0]-1]) {
			continue
		}
		// A digit straight after the match means the run is longer than the pattern took;
		// such a run is not a telephone number either.
		if loc[1] < len(s) && isAlnumByte(s[loc[1]]) {
			continue
		}
		span := s[loc[0]:loc[1]]
		if n := countDigits(span); n < 8 || n > 15 {
			continue
		}
		e164 = append(e164, loc)
		out = append(out, piiFinding{rule: RulePIIPhone, line: lineOf(s, loc[0]), span: span})
	}
	for _, loc := range rePhoneArea.FindAllStringIndex(s, -1) {
		if loc[0] > 0 && isAlnumByte(s[loc[0]-1]) || insideAny(loc, e164) {
			continue
		}
		span := s[loc[0]:loc[1]]
		if countDigits(span) < 8 {
			continue
		}
		e164 = append(e164, loc)
		out = append(out, piiFinding{rule: RulePIIPhone, line: lineOf(s, loc[0]), span: span})
	}
	for _, loc := range rePhoneGrouped.FindAllStringIndex(s, -1) {
		if loc[0] > 0 && (isAlnumByte(s[loc[0]-1]) || s[loc[0]-1] == '+') {
			continue
		}
		if loc[1] < len(s) && isAlnumByte(s[loc[1]]) {
			continue
		}
		if insideAny(loc, e164) {
			continue
		}
		out = append(out, piiFinding{rule: RulePIIPhoneAmbiguous, line: lineOf(s, loc[0]), span: s[loc[0]:loc[1]]})
	}
	return out
}

// isGitRemoteUserinfo reports whether the address-shaped span s[start:end] is the user@host
// half of a git remote rather than an e-mail address: the scp form `user@host:path`, or
// the userinfo of a URL (`scheme://user@host/...`). Both are transport syntax that every
// clone instruction carries, and neither addresses a person. The position alone is not
// enough, because an address can stand in it (`user@host:hello`, `https://user@host`): what
// follows must also look like a repository (looksLikeGitRemote).
func isGitRemoteUserinfo(s string, start, end int) bool {
	tokStart := start
	for tokStart > 0 && !piiDelimByte(s[tokStart-1]) {
		tokStart--
	}
	prefix := s[tokStart:start]
	at := start + strings.LastIndexByte(s[start:end], '@')
	user, host := s[start:at], s[at+1:end]
	scheme := strings.Index(prefix, "://")
	if scheme < 0 {
		if end+1 < len(s) && s[end] == ':' {
			c := s[end+1]
			// A `/` or `@` before the user puts the span inside some other text's path.
			return (c == '/' || c == '~' || c == '_' || c == '.' || c == '-' || isAlnumByte(c)) &&
				(isCloneUser(user) || !strings.ContainsAny(prefix, "/@")) &&
				looksLikeGitRemote(user, host, remotePath(s[end+1:]))
		}
		return false
	}
	if !reGitScheme.MatchString(prefix[:scheme]) {
		return false
	}
	// Only the URL authority can contain transport userinfo. A URL elsewhere
	// in this token must not exempt an address in its path, query or fragment.
	authorityStart := tokStart + scheme + 3
	authorityEnd := authorityStart
	for authorityEnd < len(s) && !piiDelimByte(s[authorityEnd]) && !strings.ContainsRune("/?#", rune(s[authorityEnd])) {
		authorityEnd++
	}
	if start < authorityStart || end > authorityEnd {
		return false
	}
	authority := s[authorityStart:authorityEnd]
	// Multiple unescaped at-signs are ambiguous, never a userinfo allowance.
	return strings.Count(authority, "@") == 1 && authorityStart+strings.IndexByte(authority, '@') == at &&
		looksLikeGitRemote(user, host, remotePath(s[authorityEnd:]))
}

var (
	// reGitScheme matches a prefix that ends in a URL scheme git clones over. `url.` before
	// it is the section name of git's rewrite rule, `url.<base>.insteadOf`.
	reGitScheme = regexp.MustCompile(`(?i)(?:^|[^a-z0-9+.-])(?:url\.)?(?:ssh|git|https?|git\+ssh|ssh\+git|git\+https?)$`)
	// reRepoName matches a path that names a repository outright: a segment ending `.git`
	// (a sentence's full stop may follow), or Azure DevOps' `/_git/<name>`.
	reRepoName = regexp.MustCompile(`(?i)[a-z0-9_}>-]\.git\.?(?:[^a-z0-9_.-]|$)|/_git/[a-z0-9_]`)
	// reHostStart matches text that starts with a host as reEmail spells one. After an `@`
	// in a path it is a second address; anything else there is a pinned ref.
	reHostStart = regexp.MustCompile(`(?i)^[a-z0-9.-]+\.[a-z]{2,}`)
)

// cloneUsers are the account names forges give to git transport. None is a person's.
var cloneUsers = map[string]bool{
	"git": true, "oauth2": true, "x-access-token": true, "x-token-auth": true, "gitlab-ci-token": true,
}

// isCloneUser reports whether user is one of cloneUsers, also when git's rewrite rule
// (`url.git@host:.insteadOf`) puts its section name in front.
func isCloneUser(user string) bool {
	return cloneUsers[strings.TrimPrefix(strings.ToLower(user), "url.")]
}

// looksLikeGitRemote decides, for a user@host in remote position, whether it is a remote.
// A path may end in `@<ref>`, the tag or branch a package manager pins; a second address
// there is not a ref (reHostStart). With the ref removed, one of these must be true:
//   - the user is an account name of git transport (cloneUsers), and there is a path or the
//     host is a public forge's (`ssh://git@<forge>/`, the prefix a rewrite rule names);
//   - the path names a repository (reRepoName);
//   - the host is a public forge's and the path has an owner and a repository.
//
// Anything else is an address with text after it, and is refused as one. The cost is a
// remote with a personal user, a private host and no `.git`: write it with `.git`.
func looksLikeGitRemote(user, host, path string) bool {
	path, ref, pinned := strings.Cut(path, "@")
	if pinned && (ref == "" || strings.Contains(ref, "@") || reHostStart.MatchString(ref)) {
		return false
	}
	segments := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	forge := forgeSSHHosts[strings.ToLower(host)]
	if isCloneUser(user) {
		return len(segments) > 0 || forge
	}
	return len(segments) > 0 && reRepoName.MatchString(path) || forge && len(segments) >= 2
}

// remotePath returns the path at the start of rest. `<`, `>`, `{` and `}` stay in it, so a
// placeholder (`<owner>/<repo>.git`) is still a path; a query or a fragment is not.
func remotePath(rest string) string {
	if i := strings.IndexAny(rest, " \t\r\n\"'`,;()\\?#|"); i >= 0 {
		return rest[:i]
	}
	return rest
}

func piiDelimByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '"' || c == '\'' || c == '(' || c == '<' || c == '`' || c == ',' || c == ';' || c == ')' || c == '>' || c == ']' || c == '}'
}

func countDigits(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			n++
		}
	}
	return n
}

func insideAny(loc []int, spans [][]int) bool {
	for _, sp := range spans {
		if loc[0] < sp[1] && sp[0] < loc[1] {
			return true
		}
	}
	return false
}
