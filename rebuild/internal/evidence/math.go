package evidence

import (
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The readings of a text with $math$ in it: a renderer drops the delimiters and shows a command as a glyph or nothing.

var (
	mathDelimiter = regexp.MustCompile(`\$+`)
	mathSpan      = regexp.MustCompile(`\$+[^$\n]+\$+`)
	mathMarkup    = regexp.MustCompile("\\\\(?:[A-Za-z]+|.)|[{}`^_]")
	shortCode     = regexp.MustCompile("(`+)[^`]+?(`+)")
	c1Reference   = regexp.MustCompile(`&#(?:[xX]0*[89][0-9a-fA-F]|0*(?:12[89]|1[3-5][0-9]));`)

	glyphs = map[string]string{
		`\lbrack`: "[", `\rbrack`: "]", `\lbrace`: "{", `\rbrace`: "}", `\{`: "{", `\}`: "}", `\_`: "_", `\$`: "$",
		`\#`: "#", `\&`: "&", `\%`: "%", `\vert`: "|", `\lvert`: "|", `\rvert`: "|", `\|`: "|",
	}
)

// unescape resolves character references. HTML maps those of the C1 block to other characters, some renderers do not.
func unescape(s string) []string {
	kept := c1Reference.ReplaceAllStringFunc(s, func(ref string) string {
		digits, base := strings.TrimSuffix(ref[2:], ";"), 10
		if digits[0] == 'x' || digits[0] == 'X' {
			digits, base = digits[1:], 16
		}
		v, _ := strconv.ParseUint(digits, base, 32)
		return string(rune(v))
	})
	if kept == s {
		return []string{html.UnescapeString(s)}
	}
	return []string{html.UnescapeString(s), html.UnescapeString(kept)}
}

func (r *reader) math(s string) bool {
	seen := map[string]bool{}
	add := func(t string) bool {
		if seen[t] {
			return false
		}
		seen[t] = true
		return r.spend(t) || r.visit(t)
	}
	escaped := func(t string) bool { return slices.ContainsFunc(unescape(t), add) }
	short, full := delimiters(s, shortCode.FindAllStringIndex(s, -1)), delimiters(s, codeSpans(s))
	if delimited(s, short, escaped) || !slices.EqualFunc(full, short, slices.Equal[[]int]) && delimited(s, full, escaped) {
		return true
	}
	return slices.ContainsFunc(unescape(s), func(t string) bool { return undelimited(t, add) })
}

// delimiters finds the runs of $ that are not escaped and not in code.
func delimiters(s string, code [][]int) (out [][]int) {
	for _, m := range mathDelimiter.FindAllStringIndex(s, -1) {
		before := s[:m[0]]
		if (len(before)-len(strings.TrimRight(before, `\`)))%2 == 1 {
			m[0]++
		}
		if m[0] < m[1] && !slices.ContainsFunc(code, func(c []int) bool { return c[0] <= m[0] && m[0] < c[1] }) {
			out = append(out, m)
		}
	}
	return out
}

// tails are the ends of a formula from each blank and each command on.
func tails(body string) []string {
	out := []string{body}
	for i, r := range body {
		if unicode.IsSpace(r) {
			out = append(out, body[i+utf8.RuneLen(r):])
		}
	}
	for _, m := range mathMarkup.FindAllStringIndex(body, -1) {
		out = append(out, body[m[1]:])
	}
	return out
}

func delimited(s string, at [][]int, add func(string) bool) bool {
	if add(s) {
		return true
	}
	if len(at) < 2 {
		return false
	}
	lead, all := s[:at[0][0]], ""
	for i, d := range at {
		if add(lead + s[d[1]:]) {
			return true
		}
		if i+1 < len(at) {
			all += s[d[1]:at[i+1][0]]
		}
	}
	formula := func(text, after string) bool {
		return formulas(text, func(m string) bool { return add(lead + m + after) })
	}
	if formula(all, s[at[len(at)-1][1]:]) {
		return true
	}
	for i, d := range at[:len(at)-1] {
		next := at[i+1]
		if slices.ContainsFunc(tails(s[d[1]:next[0]]), func(t string) bool { return formula(t, s[next[1]:]) }) {
			return true
		}
	}
	return false
}

// undelimited drops the markup of each $…$ span instead of reading it.
func undelimited(s string, add func(string) bool) bool {
	spans := mathSpan.FindAllStringIndex(s, -1)
	if spans == nil {
		return false
	}
	before, last := "", 0
	for _, sp := range spans {
		before += s[last:sp[0]]
		last = sp[1]
		for _, t := range tails(strings.Trim(s[sp[0]:sp[1]], "$")) {
			if add(before + mathMarkup.ReplaceAllString(t, "") + s[last:]) {
				return true
			}
		}
	}
	return add(before + s[last:])
}

// token is one piece of math markup; an unknown command may show as anything, with or without its argument.
type token struct {
	at, end, argEnd int
	glyph           string
	unknown         bool
}

// formulas reads a formula as text. One with a command it does not know counts as found.
func formulas(s string, add func(string) bool) bool {
	for _, collapse := range []bool{false, true} {
		text, show := s, add
		if collapse {
			text = html.UnescapeString(s)
			show = func(t string) bool { return add(strings.Join(strings.FieldsFunc(t, unicode.IsSpace), "")) }
		}
		tokens := tokensOf(text, true)
		if slices.ContainsFunc(tokens, func(t token) bool { return t.unknown }) || show(formulaText(text, tokens, bracket{}, bracket{})) {
			return true
		}
		if plain := tokensOf(text, false); !slices.Equal(plain, tokens) && bracketed(text, plain, show) {
			return true
		}
	}
	return false
}

// bracket says which token, counted from 1, is read as a bracket, and whether that takes its argument along.
type bracket struct {
	token   int
	withArg bool
}

// bracketed reads any one unknown command as an opening and any later one as a closing bracket.
func bracketed(s string, tokens []token, add func(string) bool) bool {
	choices := []bracket{{}}
	for i, t := range tokens {
		if t.unknown {
			choices = append(choices, bracket{i + 1, false})
			if t.argEnd > t.end {
				choices = append(choices, bracket{i + 1, true})
			}
		}
	}
	for _, open := range choices {
		for _, closing := range choices {
			if closing.token != 0 && closing.token <= open.token {
				continue
			}
			if add(formulaText(s, tokens, open, closing)) {
				return true
			}
		}
	}
	return false
}

func formulaText(s string, tokens []token, open, closing bracket) string {
	var b strings.Builder
	last := 0
	for i, t := range tokens {
		if t.at < last {
			continue
		}
		b.WriteString(s[last:t.at])
		last = t.end
		glyph := t.glyph
		for _, as := range []struct {
			bracket
			glyph string
		}{{open, "["}, {closing, "]"}} {
			if as.token == i+1 {
				if glyph = as.glyph; as.withArg {
					last = t.argEnd
				}
			}
		}
		b.WriteString(glyph)
	}
	return b.String() + s[last:]
}

func tokensOf(s string, codes bool) (out []token) {
	last := 0
	for _, m := range mathMarkup.FindAllStringIndex(s, -1) {
		if m[0] < last {
			continue
		}
		word, t := s[m[0]:m[1]], token{at: m[0], end: m[1], argEnd: m[1]}
		glyph, known := glyphs[word]
		if !known && codes {
			var end int
			if glyph, end, known = charCode(s, m[1], word); known {
				t.end, t.argEnd = end, end
			}
		}
		if t.glyph = glyph; !known && word[0] == '\\' {
			t.unknown, t.argEnd = true, argEnd(s, m[1])
		}
		out = append(out, t)
		last = t.end
	}
	return out
}

func pastSpace(s string, i int) int {
	for i < len(s) && strings.IndexByte(" \t\r\n", s[i]) >= 0 {
		i++
	}
	return i
}

// pastOptions skips [optional] arguments; ok is false when one never ends or nothing follows.
func pastOptions(s string, i int) (at int, ok bool) {
	at = pastSpace(s, i)
	for at < len(s) && s[at] == '[' {
		k := strings.IndexByte(s[at:], ']')
		if k < 0 {
			return i, false
		}
		at = pastSpace(s, at+k+1)
	}
	return at, at < len(s)
}

func groupEnd(s string, i int) int {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return j + 1
			}
		}
	}
	return len(s)
}

func argEnd(s string, i int) int {
	j, ok := pastOptions(s, i)
	if !ok {
		return i
	}
	if s[j] == '{' {
		return groupEnd(s, j)
	}
	if end, _, ok := texNumber(s, j); ok {
		return end
	}
	return i
}

// texNumber reads "hex, 'octal, decimal, or `c for the code of a character.
func texNumber(s string, i int) (end int, v int64, ok bool) {
	if i >= len(s) {
		return i, 0, false
	}
	from, base, digits := i+1, 16, "0123456789ABCDEF"
	switch c := s[i]; {
	case c == '"':
	case c == '\'':
		base, digits = 8, "01234567"
	case c >= '0' && c <= '9':
		from, base, digits = i, 10, "0123456789"
	case c == '`':
		if from < len(s) && s[from] == '\\' {
			from++
		}
		if from >= len(s) {
			return i, 0, false
		}
		r, size := utf8.DecodeRuneInString(s[from:])
		return from + size, int64(r), true
	default:
		return i, 0, false
	}
	n := len(s[from:]) - len(strings.TrimLeft(s[from:], digits))
	if n == 0 || n > 8 {
		return i, 0, false
	}
	v, err := strconv.ParseInt(s[from:from+n], base, 64)
	return from + n, v, err == nil
}

func charCode(s string, i int, word string) (glyph string, end int, ok bool) {
	var v int64
	switch word {
	case `\unicode`:
		j, ok := pastOptions(s, i)
		if !ok || s[j] != '{' {
			return "", 0, false
		}
		if end = groupEnd(s, j); s[end-1] != '}' {
			return "", 0, false
		}
		code, base := strings.ToLower(strings.TrimSpace(s[j+1:end-1])), 10
		for _, prefix := range []string{"x", "0x"} {
			if digits, hex := strings.CutPrefix(code, prefix); hex {
				code, base = digits, 16
				break
			}
		}
		n, err := strconv.ParseInt(code, base, 64)
		if err != nil || len(code) > 8 {
			return "", 0, false
		}
		v = n
	case `\char`, `\mathchar`:
		if end, v, ok = texNumber(s, pastSpace(s, i)); !ok {
			return "", 0, false
		}
		if word == `\mathchar` {
			v &= 0xff
		}
	}
	if v <= 0 || v > utf8.MaxRune || !utf8.ValidRune(rune(v)) {
		return "", 0, false
	}
	return string(rune(v)), end, true
}
