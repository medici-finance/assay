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
	{"authorization header", regexp.MustCompile(`(?i)^\s*(proxy-)?authorization\s*:|\b(private-token|job-token|x-api-key|set-cookie|cookie)\s*:\s*\S{8,}`)},
	{"login in an address", regexp.MustCompile(`(?i)://[^/\s:@]*:[^\s@$<{][^\s@]*@`)},
	{"value of a secret name", regexp.MustCompile(`(?i)[a-z0-9_-]*(token|secret|password|passwd|api[-_]?key|access[-_]?key|private[-_]?key|credentials?)[a-z0-9_-]*\s*=\s*["']?[^\s"'$<{(]{6,}`)},
}

// Of names the form of a credential that s holds, or answers "".
func Of(s string) string {
	for _, shape := range Shapes {
		if shape.re.MatchString(s) {
			return shape.Name
		}
	}
	return ""
}

// Cut puts mark in the place of every credential in s.
func Cut(s, mark string) string {
	for _, shape := range Shapes {
		s = shape.re.ReplaceAllLiteralString(s, mark)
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
