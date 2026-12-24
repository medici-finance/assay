package scan

import (
	"regexp"
	"slices"
	"strings"
)

// run is one long base64-looking stretch and what surrounds it.
type run struct {
	raw       string
	lo, hi    int
	text      string // raw[lo:hi]
	checksums []span
	prev      previousLine
}

// benignShape is a kind of long run that is no secret. The docs together are part of the refusal message.
type benignShape struct {
	doc    string
	admits func(run) bool
}

func byText(f func(string) bool) func(run) bool { return func(r run) bool { return f(r.text) } }

var benignShapes = []benignShape{
	{"a git SHA (exactly 40 or 64 lowercase hex)", byText(isGitSHA)},
	{"a slash-separated path, absolute or repo-relative, built from word-shaped segments", byText(isPathLike)},
	{"a bare word-shaped CamelCase identifier (a 2-4 letter acronym, optionally plural " +
		"like PRs, a V plus 1-2 digits like V1, the numeronyms K8s, I18n, L10n, A11y and " +
		"the term OAuth count as words)", byText(isIdentifierLike)},
	{"a key=VALUE assignment whose key is short or word-shaped and whose value is a git SHA, path or identifier", byText(isAssignment)},
	{"an all-'=' banner separator", byText(func(s string) bool { return strings.Trim(s, "=") == "" })},
	{"a slash-list of short issue numbers", byText(func(s string) bool { return isSlashList(s, 1, 6, isDigit) })},
	{"a slash-list of short ALL-CAPS enum words", byText(func(s string) bool { return isSlashList(s, 2, 20, isUpper) })},
	{"a word-shaped path behind one leading '+' quantifier or diff marker", byText(func(s string) bool {
		rest, ok := strings.CutPrefix(s, "+")
		return ok && isPathLike(rest)
	})},
	{"a Go subtest name (TestX/sub) whose head is an exempt identifier and whose subtest path is words of at most 16 chars", byText(isGoSubtest)},
	{"an all-'+' diffstat bar", byText(func(s string) bool { return strings.Trim(s, "+") == "" })},
	{"a git SHA behind an ALL-CAPS env-var key ending in SHA, SHA1, SHA256, DIGEST, " +
		"CHECKSUM or COMMIT (optionally then HEX), never a credential-named variable", isDigestKeyAssign},
	{"a per-architecture pin line TOOL_SHA256_ARCH= then exactly 64 lowercase hex, ARCH " +
		"one of AMD64, ARM64, X86_64 or AARCH64, behind at most ARG or ENV and with nothing " +
		"else on the line, never a credential-named TOOL", isArchDigestPin},
	{"a release checksum and adjacent asset URL that match one independently published record shipped with the scanner", isPublishedRelease},
	{"an ALL-CAPS env-var key of up to 16 letters in front of a value exempt on its own, " +
		"unless the name carries a credential stem such as TOKEN, SECRET, KEY or PASS, or a digest stem", isCapsKeyAssign},
	{"a word-shaped key, =, and a value of 1 to 24 lowercase letters (a lowercase Go identifier), " +
		"optionally then one .Ident, standing alone, never behind a credential-named key", isLowerIdentAssign},
	{"a doc-path segment of exactly 32 lowercase hex beside a doc extension or a word-shaped segment", isDocPathHex},
	{"a 32-hex run behind a recognised Kubernetes object-kind prefix and hyphen (pvc-UID and the like)", isK8sUID},
	{"a PGP key fingerprint (40 uppercase hex after a pgp: or fp: field, or on a line " +
		"that names it with fingerprint, fpr, pgp or gpg)", isPGPFingerprint},
	{"a Go GODEBUG settings list (DefaultGODEBUG= or GODEBUG= then lowercase name=DIGITS items)", isGoDebugList},
	{"the complete kubectl wait argument that waits for the CloudNativePG ContinuousArchiving condition, standing alone", isCNPGWait},
	{"a go.sum h1: digest (exactly 43 base64 and one pad behind the h1: marker)", isChecksum},
	{"an SRI integrity digest of the exact length its algorithm fixes (sha256, sha384, sha512)", isChecksum},
	{"the envelope payloads, public recipient identifiers and armored ciphertext of a complete encrypted sops " +
		"document, and only when the whole surface is one", isChecksum},
}

func benignText() string {
	var docs []string
	for _, b := range benignShapes {
		docs = append(docs, b.doc)
	}
	return "only these shapes are exempt: " + strings.Join(docs, "; ") + " (pass --explain to see the refusing rule and line)"
}

func isChecksum(r run) bool {
	return slices.ContainsFunc(r.checksums, func(s span) bool { return r.lo >= s.lo && r.hi <= s.hi })
}

func isDigit(c byte) bool    { return c >= '0' && c <= '9' }
func isLower(c byte) bool    { return c >= 'a' && c <= 'z' }
func isUpper(c byte) bool    { return c >= 'A' && c <= 'Z' }
func isHex(c byte) bool      { return isDigit(c) || c >= 'a' && c <= 'f' }
func isAlnum(c byte) bool    { return isDigit(c) || isLower(c) || isUpper(c) }
func isNameByte(c byte) bool { return isAlnum(c) || c == '_' }

func all(s string, class func(byte) bool) bool {
	for i := range len(s) {
		if !class(s[i]) {
			return false
		}
	}
	return true
}

// spanOf returns the end of the stretch of class bytes that starts at i.
func spanOf(s string, i int, class func(byte) bool) int {
	for i < len(s) && class(s[i]) {
		i++
	}
	return i
}

func startOf(s string, i int, class func(byte) bool) int {
	for i > 0 && class(s[i-1]) {
		i--
	}
	return i
}

func isHexLen(s string, lengths ...int) bool {
	return slices.Contains(lengths, len(s)) && all(s, isHex)
}

func isGitSHA(s string) bool { return isHexLen(s, 40, 64) }

func isSlashList(s string, minLen, maxLen int, class func(byte) bool) bool {
	groups := 0
	for seg := range strings.SplitSeq(s, "/") {
		if seg == "" {
			continue
		}
		if len(seg) < minLen || len(seg) > maxLen || !all(seg, class) {
			return false
		}
		groups++
	}
	return groups > 0 && strings.Contains(s, "/")
}

const (
	maxDigitRun = 12
	maxAcronym  = 4
)

// isPathLike allows a few segments that are not words, as long as the words outnumber them.
func isPathLike(s string) bool {
	if !strings.Contains(s, "/") || strings.ContainsAny(s, "+=") {
		return false
	}
	opaqueLen, words, opaque, hashes := 0, 0, 0, 0
	segs := strings.Split(s, "/")
	for i, seg := range segs {
		switch {
		case seg == "" || isGitSHA(seg):
		case isHexLen(seg, 32) && i < len(segs)-1:
			hashes++
		case looksLikeWords(seg):
			words++
		default:
			if opaqueLen += len(seg); opaqueLen >= 32 {
				return false
			}
			if len(seg) > maxDigitRun || !all(seg, isDigit) {
				opaque++
			}
		}
	}
	return (hashes == 0 || words > 0) && (opaque == 0 || words > opaque)
}

func isIdentifierLike(s string) bool {
	if len(s) > 100 {
		return false
	}
	words, camel, ok := splitWords(s, true)
	return ok && words >= 2 && camel
}

func looksLikeWords(s string) bool {
	if len(s) > 48 {
		return false
	}
	words, _, ok := splitWords(s, false)
	return ok && words > 0
}

func exemptValue(s string) bool { return isGitSHA(s) || isPathLike(s) || isIdentifierLike(s) }

func isAssignment(s string) bool {
	key, val, _ := strings.Cut(s, "=")
	return key != "" && val != "" && (len(key) <= 2 || looksLikeWords(key)) && !strings.ContainsAny(val, "+=") && exemptValue(val)
}

func isGoSubtest(s string) bool {
	head, tail, ok := strings.Cut(s, "/")
	if !ok || len(tail) > 16 || !isIdentifierLike(head) || !slices.ContainsFunc([]string{"Test", "Benchmark", "Fuzz", "Example"},
		func(p string) bool {
			rest, ok := strings.CutPrefix(head, p)
			return ok && rest != "" && !isLower(rest[0])
		}) {
		return false
	}
	opaque := 0
	for seg := range strings.SplitSeq(tail, "/") {
		if looksLikeWords(seg) {
			continue
		}
		if seg == "" || !all(seg, func(c byte) bool { return isLower(c) || isDigit(c) }) {
			return false
		}
		opaque += len(seg)
	}
	return opaque <= maxAcronym
}

var (
	digestKeys      = []string{"SHA", "SHA1", "SHA256", "DIGEST", "CHECKSUM", "COMMIT"}
	credentialStems = []string{"SECRET", "TOKEN", "PASS", "PWD", "KEY", "AUTH", "CRED", "PRIV", "SESSION",
		"COOKIE", "SIGN", "HMAC", "SALT", "API", "CERT", "BEARER", "JWT", "SEED"}
)

func namesCredential(name string) bool {
	up := strings.ToUpper(name)
	return slices.ContainsFunc(credentialStems, func(stem string) bool { return strings.Contains(up, stem) })
}

// variable splits an assignment and extends its key back over the bytes the run could not hold, such as "_".
func (r run) variable() (name, key, val string, ok bool) {
	key, val, ok = strings.Cut(r.text, "=")
	return r.raw[startOf(r.raw, r.lo, isNameByte):r.lo] + key, key, val, ok && key != ""
}

func isDigestKeyAssign(r run) bool {
	name, _, val, ok := r.variable()
	if !ok || !isGitSHA(val) || namesCredential(name) {
		return false
	}
	if rest, hex := strings.CutSuffix(name, "_HEX"); hex {
		name = rest
	}
	return slices.Contains(digestKeys, name[strings.LastIndexByte(name, '_')+1:])
}

var reArchPin = regexp.MustCompile(
	`^[ \t]*(?:(?:ARG|ENV)[ \t]+)?([A-Z][A-Z0-9]*(?:_[A-Z][A-Z0-9]*)*)_SHA256_(AMD64|ARM64|X86_64|AARCH64)=[0-9a-f]{64}[ \t\r]*$`)

func isArchDigestPin(r run) bool {
	if _, val, ok := strings.Cut(r.text, "="); !ok || !isHexLen(val, 64) {
		return false
	}
	m := reArchPin.FindStringSubmatch(lineAround(r.raw, r.lo, r.hi))
	return m != nil && !namesCredential(m[1])
}

func isCapsKeyAssign(r run) bool {
	name, key, val, ok := r.variable()
	return ok && len(key) <= 16 && all(key, isUpper) && exemptValue(val) && !namesCredential(name) &&
		!slices.ContainsFunc(strings.Split(name, "_"), func(seg string) bool { return seg == "HEX" || slices.Contains(digestKeys, seg) })
}

func isLowerIdentAssign(r run) bool {
	raw, lo := r.raw, r.lo
	if raw[lo] == '+' && (lo == 0 || raw[lo-1] == '\n') {
		lo++
	} else if lo > 0 && strings.IndexByte(" \t\n\r`'\"([{,;-", raw[lo-1]) < 0 {
		return false
	}
	key, val, ok := strings.Cut(raw[lo:r.hi], "=")
	word := startOf(raw, lo, func(c byte) bool { return strings.IndexByte(" \t\n\r", c) < 0 })
	full := strings.Map(func(c rune) rune {
		if c < 128 && isAlnum(byte(c)) {
			return c
		}
		return -1
	}, raw[word:lo]) + key
	if !ok || lo-word > 256 || !looksLikeWords(key) || namesCredential(full) || val == "" || len(val) > 24 || !all(val, isLower) {
		return false
	}
	end := r.hi
	if end+1 < len(raw) && raw[end] == '.' && isNameByte(raw[end+1]) && !isDigit(raw[end+1]) {
		end = spanOf(raw, end+1, isNameByte)
	}
	ends := func(i int) bool { return i >= len(raw) || strings.IndexByte(" \t\n\r`'\")]},;:", raw[i]) >= 0 }
	return ends(end) || raw[end] == '.' && ends(end+1)
}

func lineAround(raw string, lo, hi int) string {
	rest, _, _ := strings.Cut(raw[hi:], "\n")
	return raw[strings.LastIndexByte(raw[:lo], '\n')+1:hi] + rest
}

var reDocExtension = regexp.MustCompile(`^\.(md|txt|json|yaml|yml)([^A-Za-z0-9]|$)`)

func isDocPathHex(r run) bool {
	path := func(c byte) bool { return isNameByte(c) || c == '.' || c == '-' || c == '/' }
	return isHexLen(r.text, 32) && reDocExtension.MatchString(r.raw[r.hi:]) &&
		strings.Contains(r.raw[startOf(r.raw, r.lo, path):spanOf(r.raw, r.hi, path)], "/")
}

var (
	reK8sName  = regexp.MustCompile(`([a-z][a-z0-9]*)-$`)
	k8sUIDKind = set("pvc", "pv", "pod", "rs", "rc", "ds", "sts", "job", "cm", "svc")
)

func isK8sUID(r run) bool {
	if !isHexLen(r.text, 32) {
		return false
	}
	m := reK8sName.FindStringSubmatch(r.raw[:r.lo])
	return m != nil && k8sUIDKind[m[1]]
}

var (
	rePGPField  = regexp.MustCompile(`(?is)(?:^|[\s"'{,\[-])(?:pgp|fp)"?\s*:[\s>|"'\[\],-]*(?:[0-9A-F]{40}[\s,"']+)*$`)
	rePGPLine   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:fingerprint|fpr|pgp|gpg)`)
	rePGPAssign = regexp.MustCompile(`^(?i:fingerprint|fpr|pgp|gpg)=[0-9A-F]{40}$`)
)

func isPGPFingerprint(r run) bool {
	if rePGPAssign.MatchString(r.text) {
		return true
	}
	return len(r.text) == 40 && all(r.text, func(c byte) bool { return isDigit(c) || c >= 'A' && c <= 'F' }) &&
		(rePGPField.MatchString(r.raw[:r.lo]) || rePGPLine.MatchString(lineAround(r.raw, r.lo, r.hi)))
}

func isGoDebugList(r run) bool {
	end := spanOf(r.raw, r.lo, func(c byte) bool { return isNameByte(c) || strings.IndexByte("+/=,", c) >= 0 })
	head, list, ok := strings.Cut(r.raw[r.lo:end], "=")
	if !ok || !slices.Contains([]string{"DefaultGODEBUG", "GODEBUG"}, head) || startOf(r.raw, r.lo, isNameByte) != r.lo {
		return false
	}
	for item := range strings.SplitSeq(strings.TrimSuffix(list, ","), ",") {
		name, value, _ := strings.Cut(item, "=")
		digits := len(name) - len(strings.Map(func(c rune) rune {
			if c < 128 && isDigit(byte(c)) {
				return -1
			}
			return c
		}, name))
		if name == "" || len(name) > 28 || !isLower(name[0]) || !all(name, func(c byte) bool { return isLower(c) || isDigit(c) }) ||
			digits > 6 || all(name, isHex) || value == "" || len(value) > 4 || !all(value, isDigit) {
			return false
		}
	}
	return true
}

func isCNPGWait(r run) bool {
	stands := func(i int) bool { return i < 0 || i >= len(r.raw) || strings.IndexByte(" \t\r\n\"'`", r.raw[i]) >= 0 }
	return r.text == "for=condition="+"ContinuousArchiving" && r.lo >= 2 && r.raw[r.lo-2:r.lo] == "--" && stands(r.lo-3) && stands(r.hi)
}

// publishedReleases are upstream checksums a manifest may name next to the URL they belong to.
var publishedReleases = []struct{ binding, url, sha256 string }{
	{"CERT_MANAGER", "https://github.com/cert-manager/cert-manager/releases/download/v1.21.3/cert-manager.yaml",
		"c04a51295adda2b1a775146751f973e787190778c7f35180861d9678876e5c74"},
}

func isPublishedRelease(r run) bool {
	digest, ok := strings.CutPrefix(r.text, "SHA=")
	if !ok || len(digest) != 64 || r.hi < len(r.raw) && r.raw[r.hi] != '\n' {
		return false
	}
	line := strings.LastIndexByte(r.raw[:r.lo], '\n') + 1
	above := ""
	if r.prev != nil {
		above = r.prev(r.raw, r.lo)
	} else if line > 0 {
		above = r.raw[strings.LastIndexByte(r.raw[:line-1], '\n')+1 : line-1]
	}
	for _, p := range publishedReleases {
		if r.raw[line:r.lo] == p.binding+"_" && above == p.binding+"_URL="+p.url {
			return digest == p.sha256
		}
	}
	return false
}

func namesPublishedRelease(text string) bool {
	for _, p := range publishedReleases {
		if strings.Contains(text, p.binding+"_SHA="+p.sha256) {
			return true
		}
	}
	return false
}

var twoLetterWords = set(strings.Fields("Am An As At Be By Do Go He If In Is It Me My No Of On Or So To Up Us Vs We Id Ok")...)

// splitWords reports whether s is nothing but words and short numbers. With acronyms, one short all-caps unit such as
// PR, PRs or V1 may stand between words, and one more may end the name.
func splitWords(s string, acronyms bool) (words int, camel, ok bool) {
	used, versioned := 0, false
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case isLower(c):
			j := spanOf(s, i, isLower)
			if j-i < 3 {
				return 0, false, false
			}
			i, words = j, words+1
		case isDigit(c):
			j := spanOf(s, i, isDigit)
			if j-i > maxDigitRun {
				return 0, false, false
			}
			i = j
		case isUpper(c):
			if n := fixedTerm(s, i); acronyms && n > 0 {
				i, words, camel = i+n, words+1, true
				continue
			}
			j := spanOf(s, i+1, isLower)
			switch {
			case j-i >= 3 || j-i == 2 && twoLetterWords[s[i:j]]:
				i, camel = j, true
			case j-i == 1 && (c == 'A' || c == 'I') && startsLongWord(s, j):
				i = j
			default:
				end := 0
				if j-i == 1 && acronyms && words > 0 && isLower(s[i-1]) {
					end = acronymEnd(s, i, used, versioned)
				}
				if end == 0 {
					return 0, false, false
				}
				versioned = versioned || isDigit(s[end-1])
				i, camel, used = end, true, used+1
			}
			words++
		default:
			return 0, false, false
		}
	}
	return words, camel, true
}

func startsLongWord(s string, k int) bool {
	return k+2 < len(s) && isUpper(s[k]) && isLower(s[k+1]) && isLower(s[k+2])
}

func startsWord(s string, k int) bool {
	return startsLongWord(s, k) ||
		k+1 < len(s) && isUpper(s[k]) && isLower(s[k+1]) && (k+2 >= len(s) || !isLower(s[k+2])) && twoLetterWords[s[k:k+2]]
}

// acronymEnd is where the acronym at i ends, or 0 when it is none that may stand here.
func acronymEnd(s string, i, used int, versioned bool) int {
	k := i + 1
	for k < len(s) && isUpper(s[k]) && !startsWord(s, k) {
		k++
	}
	if k-i == 1 {
		d := spanOf(s, k, isDigit)
		if s[i] == 'V' && d > k && d-k <= 2 && used == 0 && (d == len(s) || startsWord(s, d)) {
			return d
		}
		return 0
	}
	if k-i > maxAcronym {
		return 0
	}
	if k < len(s) && s[k] == 's' && (k+1 == len(s) || startsWord(s, k+1)) {
		k++
	}
	if k == len(s) && !versioned || used == 0 && startsWord(s, k) {
		return k
	}
	return 0
}

func fixedTerm(s string, i int) int {
	for _, w := range []string{"K8s", "I18n", "L10n", "A11y", "OAuth"} {
		if e := i + len(w); strings.HasPrefix(s[i:], w) && (e == len(s) || isUpper(s[e])) {
			return len(w)
		}
	}
	return 0
}
