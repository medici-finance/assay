package ruling

import (
	"regexp"
	"strings"
)

// The checks in this file decide only whether a reply is offered. In doubt they offer none.

var (
	notLetter  = regexp.MustCompile(`[^A-Za-z]+`)
	invisible  = regexp.MustCompile(`[\p{Cf}\p{M}]`)
	entity     = regexp.MustCompile(`&#?[A-Za-z0-9]+;`)
	letter     = regexp.MustCompile(`[\p{L}\p{Nl}\x{24B6}-\x{24E9}\x{1F110}-\x{1F189}]`)
	tag        = regexp.MustCompile(`<[^<>]*>`)
	lookalike  = regexp.MustCompile(`^[^\p{L}\p{N}]*[Rré][Uué][LlIi1é][LlIi1é][Nné][Ggé][^\p{L}\p{N}]*[Ssé][Uué][Bbé][Jjé][Eeé][Ccé][Tté](?:[^\p{L}]|$)`)
	linkThen   = regexp.MustCompile(`[\])][^\p{L}\p{N}]*[Ssé][Uué][Bbé][Jjé][Eeé][Ccé][Tté][^\p{L}\p{N}]*:`)
	emojiName  = regexp.MustCompile(`:[a-z0-9_+-]+:`)
	inlineMark = regexp.MustCompile(`\]\((?:[^()"]|"[^"]*"|\([^()]*\))*\)|\]\[[^\[\]]*\]|[\[\]!*_~` + "`" + `\\]`)
)

// subjectish reports a line a reader could take for a ruling's subject line.
func subjectish(line string) bool {
	const prefix = "rulingsubject"
	letters := func(s string) string { return strings.ToLower(notLetter.ReplaceAllString(s, "")) }
	loose := func(line string) bool {
		cut := tag.ReplaceAllString(line, "")
		return strings.HasPrefix(letters(cut), prefix) || lookalike.MatchString(cut) ||
			strings.Contains(line, "<") && strings.Contains(letters(line), prefix)
	}
	line = entity.ReplaceAllString(invisible.ReplaceAllString(line, ""), "é")
	line = letter.ReplaceAllStringFunc(line, func(l string) string {
		if len(l) > 1 {
			return "é"
		}
		return l
	})
	return loose(line) || linkThen.MatchString(line) || loose(inlineMark.ReplaceAllString(emojiName.ReplaceAllString(line, ""), ""))
}

var (
	plainFence   = regexp.MustCompile("^```(?:|text|txt|console|sh|bash|shell|go|json|yaml|yml|diff|markdown|md)$")
	anyFence     = regexp.MustCompile("```|~~~")
	insideFence  = regexp.MustCompile("<!--|^ {0,3}```")
	commentAt    = regexp.MustCompile(`^ {0,3}<!--`)
	commentEmpty = regexp.MustCompile(`^ {0,3}<!---?>`)
	commentEnds  = regexp.MustCompile(`-->[ \t]*$`)
	commentWhole = regexp.MustCompile(`^[^>]*-->[ \t]*$`)
	codeSpan     = regexp.MustCompile("`[^`]*`")
	codeDoubt    = regexp.MustCompile("\\\\`|``")
	formula      = regexp.MustCompile("\\$\\$|\\$`|`\\$|\\$.*%|%.*\\$")
	backslash    = regexp.MustCompile(`\\[A-Za-z]`)
	autolink     = regexp.MustCompile(`<https?://[!-;=?-_a-~]*>`)
	loneTag      = regexp.MustCompile(`^[ \t>*+.)0-9-]*<[^<>]*>[ \t]*$`)
	bracketed    = regexp.MustCompile(`</?([A-Za-z][A-Za-z0-9_]*)[ !#-&(-;@-_a-~]*>`)
	markup       = regexp.MustCompile(`<[A-Za-z/!?]`)
	element      = regexp.MustCompile("(?i)^(?:" + elements + ")$")
)

const elements = "a|abbr|acronym|address|annotation|applet|area|article|aside|audio|b|base|basefont|bdi|bdo|bgsound|big|blink|blockquote|" +
	"body|br|button|canvas|caption|center|cite|code|col|colgroup|command|comment|content|data|datalist|dd|del|details|dfn|" +
	"dialog|dir|div|dl|dt|element|em|embed|fencedframe|fieldset|figcaption|figure|font|footer|form|frame|frameset|geolocation|" +
	"h1|h2|h3|h4|h5|h6|head|header|hgroup|hr|html|i|iframe|ilayer|image|img|input|ins|isindex|kbd|keygen|label|layer|legend|" +
	"li|link|listing|main|map|mark|marquee|math|menu|menuitem|meta|meter|multicol|nav|nextid|nobr|noembed|noframes|nolayer|" +
	"noscript|object|ol|optgroup|option|output|p|param|permission|picture|plaintext|portal|pre|progress|q|rb|rbc|rp|rt|rtc|" +
	"ruby|s|samp|script|search|section|select|selectedcontent|server|shadow|slot|small|source|spacer|span|strike|strong|style|" +
	"sub|summary|sup|svg|table|tbody|td|template|textarea|tfoot|th|thead|time|title|tr|track|tt|u|ul|var|video|wbr|xml|xmp"

// mayHide reports a text whose markdown could show a reader something other than its lines.
func mayHide(body string) bool {
	var lines []string
	doubt, dollar, slash, fence, comment := false, false, false, false, false
	for l := range strings.SplitSeq(body, "\n") {
		l = strings.TrimSuffix(l, "\r")
		switch {
		case strings.Contains(l, "\r"):
			return true
		case fence:
			if l != "```" && insideFence.MatchString(l) {
				return true
			}
			fence = l != "```"
		case comment:
			comment = !strings.Contains(l, "-->")
			if !comment && !commentEnds.MatchString(l) {
				return true
			}
		case plainFence.MatchString(l):
			fence = true
		case anyFence.MatchString(l):
			return true
		case commentAt.MatchString(l) && !commentEmpty.MatchString(l):
			comment = !strings.Contains(l, "-->")
			if !comment && !commentWhole.MatchString(l) {
				return true
			}
		case strings.Contains(l, "<!--"):
			return true
		default:
			doubt = doubt || strings.Count(l, "`")%2 == 1 || codeDoubt.MatchString(l)
			lines = append(lines, l)
		}
	}
	for _, l := range lines {
		if !doubt {
			l = codeSpan.ReplaceAllString(l, "`")
		}
		dollar = dollar || strings.Contains(l, "$")
		slash = slash || backslash.MatchString(l)
		if formula.MatchString(l) {
			return true
		}
		l = autolink.ReplaceAllString(l, "")
		if !loneTag.MatchString(l) {
			l = bracketed.ReplaceAllStringFunc(l, func(t string) string {
				if element.MatchString(bracketed.FindStringSubmatch(t)[1]) {
					return t
				}
				return ""
			})
		}
		if markup.MatchString(l) {
			return true
		}
	}
	return comment || dollar && slash
}
