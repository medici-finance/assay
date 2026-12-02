package main

// show_risk.go — the risk-declaration veto used by screenDecision.
//
// A packet may declare that a step is hard to undo: a `class:` field, a table row headed
// `class`, or the words "one-way" and "irreversible". Any such declaration is a veto: the
// desk-proceeds screens (no fork, reversible default) must never fire over it. A veto is
// only ever too wide, never too narrow, so the text is normalised before it is matched and
// the same spellings fall to the same answer however the author wrote them.
//
// The jq screen in plugins/assay/scripts/assay-inbox.sh (def riskdeclared) implements the
// SAME normalisation and the SAME three patterns; TestShowRiskVetoParity runs one case
// table through both. Change them together.

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// riskEntities is the named-entity set both implementations decode. Numeric references
// (decimal and hex) are decoded in full. Two passes undo one level of `&amp;` wrapping.
var riskEntities = map[string]string{
	"colon": ":", "lowbar": "_", "ast": "*", "nbsp": " ", "amp": "&", "lt": "<", "gt": ">",
	"quot": `"`, "apos": "'", "ndash": "–", "mdash": "—", "hyphen": "‐",
	"dash": "‐", "shy": "", "num": "#", "bsol": `\`, "grave": "`", "vert": "|", "verbar": "|",
}

var (
	riskEntityDec   = regexp.MustCompile(`&#([0-9]{1,7});`)
	riskEntityHex   = regexp.MustCompile(`&#[xX]([0-9A-Fa-f]{1,6});`)
	riskEntityNamed = regexp.MustCompile(`&([A-Za-z]{2,8});`)
	riskComment     = regexp.MustCompile(`<!--[\s\S]*?-->`)
	riskOpenComment = regexp.MustCompile(`<!--[\s\S]*$`)
	riskTag         = regexp.MustCompile(`<[^<>\n]*>`)
	riskField       = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])_*class_*[ \t]*:`)
	riskTable       = regexp.MustCompile(`(?i)(?:^|\|)[ \t]*_*class_*[ \t]*\|`)
	riskOneWay      = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])(?:one(?:[ \t]+|[ \t]*-[ \t]*)way|irreversible)(?:$|[^A-Za-z0-9])`)
)

func riskDecodeEntities(s string) string {
	rune1 := func(n int64) string {
		if n <= 0 || n > unicode.MaxRune || (n >= 0xD800 && n <= 0xDFFF) {
			return ""
		}
		return string(rune(n))
	}
	for pass := 0; pass < 2; pass++ {
		s = riskEntityDec.ReplaceAllStringFunc(s, func(m string) string {
			n, _ := strconv.ParseInt(riskEntityDec.FindStringSubmatch(m)[1], 10, 64)
			return rune1(n)
		})
		s = riskEntityHex.ReplaceAllStringFunc(s, func(m string) string {
			n, _ := strconv.ParseInt(riskEntityHex.FindStringSubmatch(m)[1], 16, 64)
			return rune1(n)
		})
		s = riskEntityNamed.ReplaceAllStringFunc(s, func(m string) string {
			if v, ok := riskEntities[m[1:len(m)-1]]; ok {
				return v
			}
			return m
		})
	}
	return s
}

// riskFold maps one rune onto the ASCII it imitates, or drops it (ok=false).
func riskFold(r rune) (rune, bool) {
	switch {
	case r == '\r' || r == '*' || r == '~' || r == '`' || r == '\\':
		return 0, false // carriage returns, emphasis and code markers, escapes
	case unicode.Is(unicode.Cf, r):
		return 0, false // zero-width, soft hyphen, bidi controls, BOM
	case r >= 0xFF01 && r <= 0xFF5E:
		return r - 0xFEE0, true // fullwidth ASCII, including the fullwidth colon
	case r == 0x02D0 || r == 0x2236 || r == 0xA789 || r == 0xFE13 || r == 0xFE55:
		return ':', true
	case r >= 0x2010 && r <= 0x2015 || r == 0x2212 || r == 0xFE58 || r == 0xFE63:
		return '-', true
	case r == 0x85 || r == 0xA0 || r == 0x1680 || r >= 0x2000 && r <= 0x200A || r == 0x2028 || r == 0x2029 || r == 0x202F || r == 0x205F || r == 0x3000:
		return ' ', true
	}
	return r, true
}

func riskNormalise(s string) string {
	s = riskDecodeEntities(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if f, ok := riskFold(r); ok {
			b.WriteRune(f)
		}
	}
	return b.String()
}

// riskDeclared reports whether text declares, in any spelling the grammar knows, that a
// step is one-way or classed. It reads the text twice: as written (an HTML comment's
// content counts, because a veto must not hide in markup) and with comments and tags cut
// out, so `cla<!-- x -->ss:` and `<b>class</b>:` read as the word they spell.
func riskDeclared(text string) bool {
	t := riskNormalise(text)
	cut := riskTag.ReplaceAllString(riskOpenComment.ReplaceAllString(riskComment.ReplaceAllString(t, ""), ""), "")
	for _, view := range []string{t, cut} {
		for _, line := range strings.Split(view, "\n") {
			if riskField.MatchString(line) || riskTable.MatchString(line) || riskOneWay.MatchString(line) {
				return true
			}
		}
	}
	return false
}
