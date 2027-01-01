// Package secretshape is the one list of what a credential looks like. Every tool that sends
// text out of a repository asks it, so that a form learnt once is refused everywhere.
//
// It catches a paste by accident. It does not stop somebody who hides a secret on purpose.
package secretshape

import (
	"regexp"
	"strings"
)

// Shape is one form of a credential.
type Shape struct {
	Name string
	re   *regexp.Regexp
}

// The parts of an authorization header. Its name also occurs in prose ("needs authorization: ask the
// owner"), so away from the start of a value the name alone is not enough: either the header stands
// where a header stands (a line of its own, a quoted argument, after -H), or what follows it is not
// words. A value with $, < or { in it is a reference such as "token $NAME", and is none.
const (
	headerName  = `(?:http_)?(?:proxy[-_])?authorization` // a CGI environment calls it HTTP_AUTHORIZATION
	headerPlace = `(?:^[\s>*+-]*(?:[0-9]+[.)][ \t]+)?|["'\x60]|(?:^|\s)(?:-H|--header)[ =]?)`
	headerWord  = `[^\s"'\x60\\$<{\[*][^\s"'\x60\\$<{]{7,}`
	headerPairs = `(?:[a-z0-9_-]+=[^,\r\n]*,[ \t]*)*[a-z0-9_-]+=\\?["']?[^\s"'\\$<{].*` // username="...", response="..."
	headerPlain = `[a-z0-9._~+/=-]`
	headerKinds = `(?:token|digest|negotiate|ntlm|api-?key|hawk|oauth|hmac|signature|aws4-hmac-sha256)`
	// After a known scheme, a run that is not a word: a digit in the middle of it, or longer than words are.
	headerCode = `(?:` + headerPlain + `*[0-9]` + headerPlain + `{4,}|` + headerPlain + `{4,}[0-9]` + headerPlain + `*|` + headerPlain + `{20,})`
	// With no scheme a date or a file name can stand there too, so less counts: a UUID, or an unbroken run of
	// 20, also after parts that end in a dot or a hyphen.
	headerRun = `(?:[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}|(?:[a-z0-9_+=~]+[.-]+)*[a-z0-9_+=~]{20,})`
	headerEnd = `(?:[ \t\r]*(?:\\?["'\x60](?:[^$<{]|$)|$)|[ \t]+(?:#|//))` // the closing quote, the end of the line, or a comment
)

// Shapes are the known forms. None matches a reference such as $NAME or <name>.
var Shapes = []Shape{
	{"github token", regexp.MustCompile(`\b(gh[pousr]_|github_pat_)[A-Za-z0-9_]{16,}`)},
	{"gitlab token", regexp.MustCompile(`\bgl(pat|dt|rt|cbt|ptt|ft|soat|agent|oas|imt|ffct)-[A-Za-z0-9_-]{16,}`)},
	{"npm token", regexp.MustCompile(`\bnpm_[A-Za-z0-9]{30,}`)},
	{"google key", regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{30,}`)},
	{"google client secret", regexp.MustCompile(`\bGOCSPX-[A-Za-z0-9_-]{20,}`)},
	{"aws key id", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"model or payment key", regexp.MustCompile(`\b[sr]k[-_][A-Za-z0-9_-]{20,}`)},
	{"slack token", regexp.MustCompile(`\bxox[abeoprs]-[A-Za-z0-9-]{10,}`)},
	{"private key", regexp.MustCompile(`-{5}BEGIN [A-Z ]*PRIVATE KEY`)},
	{"signed token", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]+`)},
	{"authorization header", regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{8,}`)},
	// Where a header stands. The value can be the first of a JSON list.
	{"authorization header", regexp.MustCompile(`(?im)` + headerPlace + headerName + `\\?["']?[ \t]*:[ \t]*(?:(?:\[\s*)?\\?["'\x60])?` +
		`(?:[a-z0-9-]+[ \t]+` + headerPairs + `|(?:[a-z0-9-]+[ \t]+)?` + headerWord + headerEnd + `)`)},
	// Anywhere, whatever follows the value and whatever stands before the name.
	{"authorization header", regexp.MustCompile(`(?i)` + headerName + `\\?["']?[ \t]*:[ \t]*\\?["'\x60]?(?:` +
		headerKinds + `[ \t]+(?:` + headerCode + `|` + headerPairs + `)|` + headerRun + `)`)},
	// Anywhere, with no space, or with spaces that a shell command escapes. A longer name is a reference: human-authorization:act-1.
	{"authorization header", regexp.MustCompile(`(?i)(?:^|[^a-z0-9_-])` + headerName + `:(?:\\[ \t])*(?:[a-z0-9-]+(?:\\[ \t])+)?` + headerPlain + `{8,}`)},
	{"authorization header", regexp.MustCompile(`(?i)^\s*(proxy-)?authorization\s*:|\b(private-token|job-token|x-api-key|set-cookie|cookie)\s*:\s*\S{8,}`)},
	{"login in an address", regexp.MustCompile(`(?i)://[^/\s:@]*:[^\s@$<{][^\s@]*@`)},
	// A user with no password, or an empty one, is the credential itself when it is as long as a token.
	{"login in an address", regexp.MustCompile(`(?i)://[^/\s:@$<{?#"'\x60()\[\],]{16,}:?@`)},
	{"value of a secret name", regexp.MustCompile(`(?i)[a-z0-9_-]*(token|secret|password|passwd|api[-_]?key|access[-_]?key|private[-_]?key|credentials?)[a-z0-9_-]*\s*=\s*["']?[^\s"'$<{(]{6,}`)},
}

// escaped is a line break or a tab written as an escape, as in a JSON body or a printf command. Its last
// letter would join the word after it and hide where that word starts.
var escaped = regexp.MustCompile(`\\+(?:[nrt]|(?:x|u00)0[9aAdD]|0?1[125])`)

// unescaped puts white space of the same length in the place of each escape: spaces for a tab, and
// spaces that end in a line break for the others. So an index in the result is an index in s.
func unescaped(s string) string {
	return escaped.ReplaceAllStringFunc(s, func(e string) string {
		end := "\n"
		if strings.HasSuffix(e, "t") || strings.HasSuffix(e, "9") || strings.HasSuffix(e, "11") {
			end = " "
		}
		return strings.Repeat(" ", len(e)-1) + end
	})
}

// Of names the form of a credential that s holds, or answers "". It reads s as it stands and with its
// escapes as white space; either is enough.
func Of(s string) string {
	plain := unescaped(s)
	for _, shape := range Shapes {
		if shape.re.MatchString(s) || plain != s && shape.re.MatchString(plain) {
			return shape.Name
		}
	}
	return ""
}

// Cut puts mark in the place of every credential in s, read in the two ways of Of.
func Cut(s, mark string) string {
	for _, shape := range Shapes {
		s = shape.re.ReplaceAllLiteralString(s, mark)
		plain := unescaped(s)
		if plain == s {
			continue
		}
		var b strings.Builder
		end := 0
		for _, at := range shape.re.FindAllStringIndex(plain, -1) {
			b.WriteString(s[end:at[0]] + mark)
			end = at[1]
		}
		s = b.String() + s[end:]
	}
	return s
}

var (
	hump   = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	nameRe = regexp.MustCompile(`(^|[-_ ])(token|password|passwd|passphrase|secret|api[-_ ]?key|access[-_ ]?key|private[-_ ]?key|authorization|credentials?)($|[-_ ])`)
)

// Names reports whether a field of this name holds a credential: access_token, accessToken, API-KEY.
func Names(field string) bool {
	return nameRe.MatchString(strings.ToLower(hump.ReplaceAllString(field, "${1}_${2}")))
}
