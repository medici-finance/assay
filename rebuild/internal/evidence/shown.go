package evidence

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Markdown renderers differ, so a cell has many readings: with or without its links, hidden elements, math markup and
// so on. A cell shows as an App run when any one of them does.

const (
	maxShown = 128 << 20 // bytes read for one cell; a cell that needs more counts as shown

	hiddenOpen = `<\s*(rp|datalist|dialog)\b[^>]*>|<\s*([a-z][a-z0-9-]*)\b[^>]*?[\s/"']hidden\b[^>]*>`
	dropped    = `(?:script|style|template|textarea|title|iframe|noembed|noframes|noscript|plaintext|xmp|math|svg)`
	breaking   = `(?:br|hr|p|div|details|summary|blockquote|pre|ul|ol|li|dl|dt|dd|table|thead|tbody|tfoot|tr|td|th|caption|h[1-6]|` +
		`section|article|aside|header|footer|nav|main|figure|figcaption|address|center|fieldset|legend|form)`
)

var (
	htmlTag        = regexp.MustCompile(`<[^>]*>`)
	styleMarkup    = regexp.MustCompile("[*_~`\\\\]")
	commentMarker  = regexp.MustCompile(`<!--|-->`)
	quotedTag      = regexp.MustCompile(`<\s*/?\s*[A-Za-z][A-Za-z0-9-]*(?:[^>"']|"[^"]*"|'[^']*')*>`)
	quotedValue    = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	glyphWord      = regexp.MustCompile(`(?i):[a-z0-9_+-]+:`)
	lineBreak      = regexp.MustCompile(`(?i)<\s*/?\s*` + breaking + `\b[^>]*>`)
	droppedElement = regexp.MustCompile(`(?is)<\s*` + dropped + `\b[^>]*>.*?(?:<\s*/\s*` + dropped + `\s*>|$)`)
	hiddenStart    = regexp.MustCompile(`(?is)` + hiddenOpen)
	hiddenElement  = regexp.MustCompile(`(?is)(?:` + hiddenOpen + `).*?(?:<\s*/[^>]*>|$)`)
	hiddenKind     = regexp.MustCompile(`(?is)<\s*(?:rp|datalist|dialog)\b[^>]*>.*?(?:<\s*/\s*(?:rp|datalist|dialog)\s*>|$)|` +
		`<\s*[a-z][a-z0-9-]*\b[^>]*\shidden\b[^>]*>.*?(?:<\s*/[^>]*>|$)`)
	elementTag = regexp.MustCompile(`(?i)<\s*(/?)\s*([a-z][a-z0-9-]*)\b[^>]*>`)
	autolink   = regexp.MustCompile(`^<([A-Za-z][A-Za-z0-9+.-]{1,31}:[^\x00-\x20<>]*|` +
		`[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*)>`)
	plainAppRun = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9._-]*\[bot\]`)
	attested    = regexp.MustCompile(`^Verification-Attestation: \S+#[0-9]+ run=\S+ ` +
		`(?:source-repo=\S+ source=\S+ tracking-source=\S+|source=\S+) brief=(\S+) model=\S+ tier=\S+$`)
	plainPath = regexp.MustCompile(`^[A-Za-z0-9./-]+$`)
)

// reader asks match about each reading of a text, until one matches or the budget is used up; both count as found.
type reader struct {
	left  int
	match func(string) bool
}

func (r *reader) spend(s string) bool {
	r.left -= len(s) + 1
	return r.left < 0
}

func withoutComments(s string) []string {
	return []string{comment.ReplaceAllString(s, ""), commentMarker.ReplaceAllString(s, "")}
}

func linkReadings(s string) []string {
	return []string{s, withoutLinks(s, false, false), withoutLinks(s, true, false)}
}

func shows(s string, match func(string) bool) bool {
	r := &reader{left: maxShown, match: match}
	quoted := quotedTag.ReplaceAllStringFunc(s, func(tag string) string {
		return quotedValue.ReplaceAllStringFunc(tag, func(v string) string { return v[:1] + v[:1] })
	})
	from := []string{s}
	if quoted != s {
		from = append(from, quoted)
	}
	have, read, linked := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, text := range from {
		for _, c := range withoutComments(text) {
			for _, l := range append(linkReadings(c), withoutLinks(c, true, true)) {
				if !linked[l] {
					linked[l], have[l] = true, true
					if r.elements(l, have, read) {
						return true
					}
				}
			}
		}
	}
	return false
}

// elements reads a text without the HTML elements that a renderer may hide, and from each line break on.
func (r *reader) elements(s string, have, read map[string]bool) bool {
	texts := []string{s}
	keep := func(t string) bool {
		if have[t] {
			return false
		}
		have[t] = true
		texts = append(texts, t)
		return r.spend(t)
	}
	for _, t := range []string{s, droppedElement.ReplaceAllString(s, "")} {
		if keep(t) || keep(hiddenKind.ReplaceAllString(t, "")) {
			return true
		}
		for _, hidden := range [][][]int{hiddenElement.FindAllStringIndex(t, -1), hiddenSpans(t)} {
			for k := range hidden {
				if keep(without(t, hidden[:k+1])) {
					return true
				}
			}
		}
	}
	for _, t := range texts[:len(texts):len(texts)] {
		for _, m := range lineBreak.FindAllStringIndex(t, -1) {
			if keep(t[m[1]:]) {
				return true
			}
		}
	}
	for _, t := range texts {
		if t = htmlTag.ReplaceAllString(t, ""); !read[t] {
			read[t] = true
			if r.math(t) {
				return true
			}
		}
	}
	return false
}

// visit asks about a text whose markup is all resolved, also without what stands before its first word.
func (r *reader) visit(s string) bool {
	t := strings.TrimSpace(styleMarkup.ReplaceAllString(s, ""))
	if r.spend(t) || r.match(t) {
		return true
	}
	visible := strings.Map(func(c rune) rune {
		if rendersBlank(c) {
			return -1
		}
		return c
	}, t)
	first := fromFirstWord(visible, false)
	if first != t && r.match(first) {
		return true
	}
	shown := fromFirstWord(visible, true)
	return shown != first && shown != t && r.match(shown)
}

func without(s string, spans [][]int) string {
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(s[last:sp[0]])
		last = sp[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// hiddenSpans matches each hidden element with its own closing tag.
func hiddenSpans(s string) (out [][]int) {
	for at := 0; ; {
		m := hiddenStart.FindStringSubmatchIndex(s[at:])
		if m == nil {
			return out
		}
		name := m[2:4]
		if m[2] < 0 {
			name = m[4:6]
		}
		element := s[at+name[0] : at+name[1]]
		start, end := at+m[0], len(s)
		for pos, depth := at+m[1], 1; depth > 0; {
			t := elementTag.FindStringSubmatchIndex(s[pos:])
			if t == nil {
				break
			}
			if strings.EqualFold(s[pos+t[4]:pos+t[5]], element) {
				if t[3] > t[2] {
					depth--
				} else {
					depth++
				}
			}
			if pos += t[1]; depth == 0 {
				end = pos
			}
		}
		out = append(out, []int{start, end})
		at = end
	}
}

// fromFirstWord skips leading words without an ASCII letter or digit; an emoji's :name: is no such word when shown.
func fromFirstWord(t string, emoji bool) string {
	t = strings.TrimSpace(t)
	for {
		end := strings.IndexFunc(t, unicode.IsSpace)
		if end <= 0 {
			return t
		}
		word := t[:end]
		if emoji {
			word = glyphWord.ReplaceAllString(word, "\u25a1")
		}
		if strings.ContainsFunc(word, func(r rune) bool { return r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)) }) {
			return t
		}
		t = strings.TrimSpace(t[end:])
	}
}

func rendersBlank(r rune) bool {
	if unicode.IsSpace(r) {
		return false
	}
	return r == '\u2800' || unicode.In(r, unicode.Mn, unicode.Me, unicode.Other_Default_Ignorable_Code_Point) ||
		!unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z)
}

// withoutLinks shows a link as its text, an image as its alternative text or nothing. shortcuts also takes [text] alone.
func withoutLinks(s string, keepAlt, shortcuts bool) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		switch image := c == '!' && i+1 < len(s) && s[i+1] == '['; {
		case c == '\\' && i+1 < len(s):
			b.WriteString(s[i : i+2])
			i += 2
			continue
		case c == '`':
			if end := codeEnd(s, i); end > i {
				b.WriteString(s[i:end])
				i = end
				continue
			}
		case c == '<':
			if m := autolink.FindStringSubmatchIndex(s[i:]); m != nil {
				b.WriteString(s[i+m[2] : i+m[3]])
				i += m[1]
				continue
			}
		case c == '[' || image:
			open := i
			if image {
				open++
			}
			closing := bracketEnd(s, open)
			end := linkEnd(s, closing)
			if end < 0 && shortcuts && closing > open {
				end = closing + 1
			}
			if end >= 0 {
				if !image || keepAlt {
					b.WriteString(withoutLinks(s[open+1:closing], keepAlt, shortcuts))
				}
				i = end
				continue
			}
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func ticks(s string) int { return len(s) - len(strings.TrimLeft(s, "`")) }

// codeEnd is the end of the code span that opens at i, or i when none does.
func codeEnd(s string, i int) int {
	n := ticks(s[i:])
	for j := i + n; ; {
		k := strings.IndexByte(s[j:], '`')
		if k < 0 {
			return i
		}
		j += k
		m := ticks(s[j:])
		if j += m; m == n {
			return j
		}
	}
}

func codeSpans(s string) (out [][]int) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '`':
			if end := codeEnd(s, i); end > i {
				out = append(out, []int{i, end})
				i = end - 1
			} else {
				i += ticks(s[i:]) - 1
			}
		}
	}
	return out
}

// bracketEnd is the place of the bracket that closes the one at open, or -1.
func bracketEnd(s string, open int) int {
	depth := 0
	for j := open; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '`':
			if e := codeEnd(s, j); e > j {
				j = e - 1
			}
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return -1
}

// linkEnd is the end of the (destination) or [reference] behind a link's text, or -1.
func linkEnd(s string, closing int) int {
	if closing < 0 || closing+1 >= len(s) {
		return -1
	}
	switch s[closing+1] {
	case '(':
		return destinationEnd(s, closing+2)
	case '[':
		if j := closing + 2 + upTo(s[closing+2:], "[]"); j < len(s) && s[j] == ']' {
			return j + 1
		}
	}
	return -1
}

// upTo is the place of the first unescaped byte of set, or a place past the end.
func upTo(s, set string) int {
	j := 0
	for ; j < len(s) && strings.IndexByte(set, s[j]) < 0; j++ {
		if s[j] == '\\' {
			j++
		}
	}
	return j
}

func destinationEnd(s string, j int) int {
	blanks := func() {
		for j < len(s) && isBlank(s[j]) {
			j++
		}
	}
	quoted := func(end string) bool {
		j++
		j += upTo(s[min(j, len(s)):], end) + 1
		return j <= len(s)
	}
	blanks()
	if j < len(s) && s[j] == '<' {
		if !quoted(">") {
			return -1
		}
	} else {
		for depth := 0; j < len(s) && !isBlank(s[j]); j++ {
			if s[j] == '\\' {
				j++
			} else if s[j] == '(' {
				depth++
			} else if s[j] == ')' {
				if depth == 0 {
					break
				}
				depth--
			}
		}
	}
	blanks()
	if j < len(s) && strings.IndexByte(`"'(`, s[j]) >= 0 {
		if !quoted(strings.Replace(s[j:j+1], "(", ")", 1)) {
			return -1
		}
		blanks()
	}
	if j < len(s) && s[j] == ')' {
		return j + 1
	}
	return -1
}

// shownMarkup names what makes a cell read otherwise than written.
func shownMarkup(s string) string {
	if i := strings.IndexAny(s, "<>&*_~`\\"); i >= 0 {
		return fmt.Sprintf("the markup character `%c`", s[i])
	}
	for _, r := range s {
		if r > unicode.MaxASCII || r == '\t' {
			return fmt.Sprintf("the character U+%04X", r)
		}
	}
	if plainAppRun.MatchString(s) {
		return "a login ending `[bot]` followed by something other than a space or `(`"
	}
	if i := strings.IndexAny(s, "[]!"); i >= 0 {
		return fmt.Sprintf("the markup character `%c`", s[i])
	}
	return "markup"
}

// Characters that can pass for the brackets of [bot], and those that can stand before one.

func opens(r rune) bool {
	return r == '[' || r == '<' || r > unicode.MaxASCII && unicode.In(r, unicode.Ps, unicode.Pi)
}

func closes(r rune) bool {
	return r == ']' || r == '>' || r > unicode.MaxASCII && unicode.In(r, unicode.Pe, unicode.Pf)
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func ofLogin(r rune) bool {
	return r <= unicode.MaxASCII && (isWord(r) || strings.ContainsRune("._-[]", r))
}

func beforeTag(r rune) bool { return !opens(r) && !closes(r) && (ofLogin(r) || r > unicode.MaxASCII) }

// identity is the part of a cell that a reader takes as its login; a bracketed part may hold a blank.
func identity(s string) string {
	first := s
	if i := strings.IndexAny(s, " ("); i >= 0 {
		first = s[:i]
	}
	open, before := false, rune(-1)
	for i, r := range s {
		switch {
		case open && closes(r):
			open = false
		case open && (r == '(' || opens(r)):
			return first
		case !open && beforeTag(before) && opens(r):
			open = true
		case !open && (r == ' ' || r == '('):
			return s[:i]
		}
		before = r
	}
	if open {
		return first
	}
	return s
}

func onlyCJK(s string) bool {
	seen := false
	for _, r := range s {
		if !isWord(r) {
			continue
		}
		if !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
			unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) {
			return false
		}
		seen = true
	}
	return seen
}

// looksTagged reports a login with a bracketed tag that can pass for [bot]: three letters, or as wide with odd ones.
func looksTagged(s string) bool {
	login := identity(s)
	open, words, glyphs, before := false, 0, 0, rune(-1)
	three, wide, foreign := false, false, false
	for _, r := range login {
		foreign = foreign || !ofLogin(r)
		switch {
		case !open && beforeTag(before) && opens(r):
			open, words, glyphs = true, 0, 0
		case open && closes(r):
			three, wide, open = three || words == 3, wide || glyphs >= 3, false
		case open && isWord(r):
			words++
			glyphs++
		case open && unicode.IsSymbol(r):
			glyphs++
		}
		before = r
	}
	return (three || wide && foreign) && !onlyCJK(login)
}

func showsApp(cell string) bool {
	return shows(cell, func(t string) bool { return isApp(t) || looksTagged(t) })
}

// showsAppBesidesCode ignores code spans that stand alone between blanks.
func showsAppBesidesCode(cell string) bool {
	if !showsApp(cell) {
		return false
	}
	if !utf8.ValidString(cell) {
		return true
	}
	var alone [][]int
	for _, sp := range codeSpans(cell) {
		before, after := cell[:sp[0]], cell[sp[1]:]
		last, _ := utf8.DecodeLastRuneInString(before)
		next, _ := utf8.DecodeRuneInString(after)
		touches := before != "" && !unicode.IsSpace(last) || after != "" && !unicode.IsSpace(next)
		math := strings.HasPrefix(strings.TrimLeft(strings.Trim(cell[sp[0]:sp[1]], "`"), " \t"), "$")
		if !touches && !math {
			alone = append(alone, sp)
		}
	}
	rest := without(cell, alone)
	plain := func(r rune) bool {
		return r < utf8.RuneSelf && (isWord(r) || strings.ContainsRune(" \t.,:;'\"-_/=+@#%?", r))
	}
	return strings.ContainsFunc(rest, func(r rune) bool { return !plain(r) }) || showsApp(rest)
}

// showsAttribution reports a line that shows an App login or a principal anywhere. The attestation line of the landing
// itself names a brief, whose path may hold either.
func showsAttribution(line string) bool {
	if m := attested.FindStringSubmatchIndex(line); m != nil && plainPath.MatchString(line[m[2]:m[3]]) {
		line = line[:m[2]] + "brief.md" + line[m[3]:]
	}
	return shows(line, func(t string) bool {
		if l := strings.ToLower(t); strings.Contains(l, "[bot]") || strings.Contains(l, marker) {
			return true
		}
		for i := range len(t) {
			if (i == 0 || strings.IndexByte(" \t(", t[i-1]) >= 0) && looksTagged(t[i:]) {
				return true
			}
		}
		return false
	})
}
