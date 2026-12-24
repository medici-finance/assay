package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

// A decision that anybody trusted calls one-way, or gives a risk class, is never settled by a default.
// The words are looked for in every shape a forge shows as those words.

var entities = map[string]string{
	"colon": ":", "lowbar": "_", "ast": "*", "nbsp": " ", "amp": "&", "lt": "<", "gt": ">",
	"quot": `"`, "apos": "'", "ndash": "–", "mdash": "—", "hyphen": "‐",
	"dash": "‐", "shy": "", "num": "#", "bsol": `\`, "grave": "`", "vert": "|", "verbar": "|",
}

func codePoint(digits string, base int) string {
	n, _ := strconv.ParseInt(digits, base, 64)
	if n <= 0 || n > unicode.MaxRune || n >= 0xD800 && n <= 0xDFFF {
		return ""
	}
	return string(rune(n))
}

var decoders = []struct {
	form  *regexp.Regexp
	value func(name string) string
}{
	{regexp.MustCompile(`&#([0-9]{1,7});`), func(s string) string { return codePoint(s, 10) }},
	{regexp.MustCompile(`&#[xX]([0-9A-Fa-f]{1,6});`), func(s string) string { return codePoint(s, 16) }},
	{regexp.MustCompile(`&([A-Za-z]{2,8});`), func(s string) string {
		if v, ok := entities[s]; ok {
			return v
		}
		return "&" + s + ";"
	}},
}

func decodeEntities(s string) string {
	for range 2 { // an entity may spell another one
		for _, d := range decoders {
			s = d.form.ReplaceAllStringFunc(s, func(m string) string { return d.value(d.form.FindStringSubmatch(m)[1]) })
		}
	}
	return s
}

func isMark(r rune) bool { return strings.ContainsRune("*~`\\", r) || unicode.Is(unicode.Cf, r) }

// fold gives look-alikes of a colon, a dash and a space their plain form, and drops a rune with -1.
func fold(r rune) rune {
	switch {
	case r == '\r' || isMark(r):
		return -1
	case r >= 0xFF01 && r <= 0xFF5E:
		return r - 0xFEE0
	case strings.ContainsRune("\u02D0\u2236\uA789\uFE13\uFE55", r):
		return ':'
	case r >= 0x2010 && r <= 0x2015 || strings.ContainsRune("\u2212\uFE58\uFE63", r):
		return '-'
	case r >= 0x2000 && r <= 0x200A || strings.ContainsRune("\u0085\u00A0\u1680\u2028\u2029\u202F\u205F\u3000", r):
		return ' '
	}
	return r
}

func spaceMarks(r rune) rune {
	if isMark(r) {
		return ' '
	}
	return fold(r)
}

var (
	plainRisk = regexp.MustCompile(`(?i)(?:^|[^[:alnum:]])_*class_*[ \t]*:|\b(?:one[-‐‑]way|irreversible)\b`)
	riskLine  = regexp.MustCompile(`(?im)(?:^|[^A-Za-z0-9])_*class_*[ \t]*:|(?:^|\|)[ \t]*_*class_*[ \t]*\||` +
		`(?:^|[^A-Za-z0-9])(?:one(?:[ \t]+|[ \t]*-[ \t]*)way|irreversible)(?:$|[^A-Za-z0-9])`)
	comments = regexp.MustCompile(`<!--[\s\S]*?-->`)
	unclosed = regexp.MustCompile(`<!--[\s\S]*$`) // looked for once the closed ones are gone
	tags     = regexp.MustCompile(`<[^<>\n]*>`)
)

func declaresRisk(text string) bool {
	if plainRisk.MatchString(text) || plainRisk.MatchString(ruling.Plain(text)) {
		return true
	}
	decoded := decodeEntities(text)
	for _, view := range []string{strings.Map(fold, decoded), strings.Map(spaceMarks, decoded), strings.Map(spaceMarks, text)} {
		text := view
		for _, hidden := range []*regexp.Regexp{comments, unclosed, tags} {
			text = hidden.ReplaceAllString(text, "")
		}
		if riskLine.MatchString(view) || riskLine.MatchString(text) {
			return true
		}
	}
	return false
}
