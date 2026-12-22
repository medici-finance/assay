package main

// show_risk.go — the risk-declaration veto used by screenDecision.
//
// A packet may declare that a step is hard to undo: a `class:` field, a table row headed
// `class`, or the words "one-way" and "irreversible". Any such declaration is a veto: the
// desk-proceeds screens (no fork, reversible default) must never fire over it.
//
// The veto is baseVeto OR riskDeclared. baseVeto is the screen as it stood before the
// normalised reader existed, lifted unchanged: the same anchor and option comparison, the
// same text and the same two patterns. Because it still runs on everything it read then,
// the veto is never narrower than that screen by construction, whatever the normalised
// reader does. riskDeclared only adds vetoes: it normalises the text so the same spellings
// fall to the same answer however the author wrote them, and reads every trusted comment.
//
// The jq screen in plugins/assay/scripts/assay-inbox.sh (def riskdeclared, $baseVeto) is
// built the same way; TestShowRiskVetoParity runs one case table through both, and
// TestShowRiskVetoFloor checks that both veto every case their base screens vetoed.
// Change them together.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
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
	// The two patterns the veto used before normalisation existed (baseVeto). riskDeclared
	// also reads them on every trusted comment, as written and with demd.
	riskBaseField  = regexp.MustCompile(`(?i)(?:^|[^[:alnum:]])_*class_*[ \t]*:`)
	riskBaseOneWay = regexp.MustCompile(`(?i)\b(one[-‐‑]way|irreversible)\b`)
)

// baseVeto is the risk veto exactly as screenDecision computed it before the normalised
// reader: the anchor loop (trusted App comments only, options compared with control-only
// cleaning, as the parse cleaned them then) picks raw and body, and the two base patterns
// read demd of raw, body and the issue's visible text. Where that loop stopped on an edited
// proposal, the base screen never reached a desk-proceeds answer, so that case vetoes too.
func baseVeto(iss *deskkit.Issue, cs []deskkit.Comment) bool {
	raw := iss.Body
	issueText := deskkit.VisibleDecisionText(raw)
	body := issueText
	options := deskkit.ParseDecisionOptionsControlOnly(body)
	for _, c := range cs {
		if c.Minimized || c.Author.ID == 0 || c.Author.Type != "Bot" || !deskkit.TrustedAuthorID(c.Author.Login, c.Author.ID) {
			continue
		}
		proposal := deskkit.VisibleDecisionText(c.Body)
		asked := deskkit.ParseDecisionOptionsControlOnly(proposal)
		if asked.Stated() && (!slices.Equal(asked.Letters, options.Letters) || !slices.Equal(asked.Texts, options.Texts)) {
			if c.UpdatedAt == "" || c.UpdatedAt != c.CreatedAt {
				return true
			}
			raw = iss.Body + "\n" + c.Body
			body, options = proposal, asked
		}
	}
	source := demd(raw + "\n" + body + "\n" + issueText)
	return riskBaseField.MatchString(source) || riskBaseOneWay.MatchString(source)
}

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

// riskMark reports the emphasis, code and escape marks. Dropping one can join a letter to
// the keyword, so every view that drops them is read beside one that spaces them.
func riskMark(r rune) bool { return r == '*' || r == '~' || r == '`' || r == '\\' }

// riskFold maps one rune onto the ASCII it imitates, or drops it (ok=false).
func riskFold(r rune) (rune, bool) {
	switch {
	case r == '\r' || riskMark(r):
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

// riskNormalise folds s. decode undoes entities first; space turns each mark and each
// format character into a space instead of dropping it, so neither can join a letter to
// the keyword in that view.
func riskNormalise(s string, decode, space bool) string {
	if decode {
		s = riskDecodeEntities(s)
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if space && (riskMark(r) || unicode.Is(unicode.Cf, r)) {
			b.WriteByte(' ')
		} else if f, ok := riskFold(r); ok {
			b.WriteRune(f)
		}
	}
	return b.String()
}

// riskDeclared reports whether text declares, in any spelling the grammar knows, that a
// step is one-way or classed. It reads the text twice: as written (an HTML comment's
// content counts, because a veto must not hide in markup) and with comments and tags cut
// out, so `cla<!-- x -->ss:` and `<b>class</b>:` read as the word they spell. Each of those
// is read three ways: marks dropped, marks spaced, and marks spaced with entities left as
// written, because a decoded entity or a dropped mark can glue a letter to the keyword and
// erase the boundary the patterns need. The spaced views space format characters too. The
// original two patterns are also read on the text as written and on demd of it (bold
// markers and backticks removed). The guarantee that the veto holds wherever the earlier
// veto did comes from baseVeto, not from this function. It covers the veto only: the
// already-ruled check in screenDecision runs before the veto and is scoped by its own
// anchor, which moves wherever the earlier control-only comparison moved it.
func riskDeclared(text string) bool {
	for _, t := range []string{text, demd(text)} {
		if riskBaseField.MatchString(t) || riskBaseOneWay.MatchString(t) {
			return true
		}
	}
	var views []string
	for _, t := range []string{riskNormalise(text, true, false), riskNormalise(text, true, true), riskNormalise(text, false, true)} {
		views = append(views, t, riskTag.ReplaceAllString(riskOpenComment.ReplaceAllString(riskComment.ReplaceAllString(t, ""), ""), ""))
	}
	for _, view := range views {
		for _, line := range strings.Split(view, "\n") {
			if riskField.MatchString(line) || riskTable.MatchString(line) || riskOneWay.MatchString(line) {
				return true
			}
		}
	}
	return false
}
