package deskkit

// decisionreply.go — the "How to reply" text of a decision issue.
//
// A ruling posted from the cutover on must carry a `Ruling-Subject:` line, so the issue
// prints the whole reply a driver can paste. The line is derived from the same declared
// identity, explicit version and typed card the ruling gates judge; where no line could be
// accepted the text says why and offers none. The gates themselves are unchanged.

import (
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/statusgen/workref"
	"gopkg.in/yaml.v3"
)

// decisionReplyHelp renders the reply instructions for one brief. core is the decision core
// the issue will carry, the only part of a composed body that can hold a typed card. The
// reply names the brief by its board id, stream/NN, the spelling statusgen's gate looks for
// in the comment. on names what of the issue the printed line was checked against. problem is
// non-empty when no subject line can be printed.
func decisionReplyHelp(fm []string, briefID, core, on string) (help, problem string) {
	cannot := func(problem, then string) (string, string) {
		return "How to reply: this item cannot take a ruling yet — " + problem + ". A ruling is accepted only\n" +
			"with a `" + workref.RulingSubjectPrefix + "` line naming the brief and its version." + then, problem
	}
	ref, err := workref.Parse(briefID, workref.TypedBrief)
	if err != nil {
		return cannot("the brief's `brief:` value is not a brief reference", "")
	}
	var parts []string
	for _, p := range []string{ref.Cell, ref.Repo, ref.Stream, "b-" + ref.Number} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	subject := strings.Join(parts, ":")
	boardID := ref.Stream + "/" + ref.Number
	card := readRulingCard(strings.ReplaceAll(core, "\r\n", "\n"))
	refused := decisionCardRefused(core, card)
	version := decisionRulingVersion(fm)
	if version == 0 {
		then := ""
		if !card.Present && !refused {
			then = " Once the\nbrief declares it, reply from your own account with two lines: `" + boardID + ": <option>`, then\n" +
				"`" + workref.RulingSubjectPrefix + " " + subject + "@<version> card=none`."
		}
		return cannot("the brief declares no `version:`", then)
	}
	digest := "none"
	if card.Err != nil {
		return cannot("the typed card on this issue cannot be read", "")
	}
	if refused {
		return cannot("the typed card on this issue is not one both ruling gates accept", "")
	}
	if card.Present {
		named, err := workref.Parse(card.Brief, workref.TypedBrief)
		if err != nil || card.Version != version || !decisionSameBrief(ref.Identity, named.Identity) {
			return cannot("the typed card on this issue does not name this brief and version", "")
		}
		digest = workref.CardDigest(card.Block)
	}
	return "How to reply: comment from your own account, copying this block and replacing `<option>` with\n" +
		"your choice:\n\n" +
		"```text\n" +
		boardID + ": <option>\n" +
		fmt.Sprintf("%s %s@%d card=%s\n", workref.RulingSubjectPrefix, subject, version, digest) +
		"```\n\n" +
		"The first line names the board id of this item. The second names what you are ruling on; a reply\n" +
		"without it is refused, so keep it exactly, on its own line, once. It matches the brief at version\n" +
		fmt.Sprintf("%d and %s: a newer `version:` or a changed typed card needs a new line.\n", version, on) +
		"The comment is the decision record, so post a new one instead of editing it. A bare option number\n" +
		"or a one-word \"approved\" is not accepted as a ruling when the item later moves on the board. The\n" +
		"desk can close this decision issue with your reply and the continuing tracker.", ""
}

// DecisionReplyShape is how a person answers a decision-gate issue already on the forge, or ""
// when the body carries no such marker and a plain reply is enough. A decision record (DR-) is
// ruled by naming the record, so it is not one. The text points at the issue's own
// `Ruling-Subject:` line and never repeats or guesses it: an issue filed before the line was
// printed says where to get it. briefFile is the brief's file as it reads now
// (ReadDecisionBrief), "" when it could not be read: the gate judges the brief's current
// version, so a printed line is offered only when that version is known to be the same.
// assay-inbox.sh mirrors the rule and the wording.
func DecisionReplyShape(body, briefFile string) string {
	brief := decisionGateBrief(body)
	if brief == "" {
		return ""
	}
	why := "this issue prints no usable " + workref.RulingSubjectPrefix + " line, and a reply without one is refused. "
	printed, ok := decisionPrintedVersion(body, brief)
	now := decisionBriefVersion(briefFile, brief)
	switch {
	case ok && now == "":
		why = "do not use the reply this issue prints yet: its " + workref.RulingSubjectPrefix + " line names version " + printed +
			" of the brief, and the version the brief has now could not be confirmed. "
	case ok && now != printed:
		why = "do not use the reply this issue prints: its " + workref.RulingSubjectPrefix + " line names version " + printed +
			" of the brief, which is now at version " + now + ", so a reply with that line is refused. "
	case ok:
		return `a bare letter is not accepted on this issue: comment with both lines of its "How to reply" block, ` +
			"replacing only <option> with the option as the issue numbers it and keeping the " + workref.RulingSubjectPrefix +
			" line exactly, on its own line."
	}
	return why + "Ask the desk for the two-line reply for brief " + decClean(brief) +
		"; the desk prints it with: deskdecision ensure <brief-file> --at spec --dry-run"
}

// decisionCommentRe is one HTML comment, closed or running to the end of the body.
var decisionCommentRe = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)`)

var (
	decisionSubjectRe   = regexp.MustCompile(`^Ruling-Subject: ([A-Za-z0-9._:/-]+)@([0-9]+) card=(?:none|sha256:[0-9a-f]{64})$`)
	decisionBoardLineRe = regexp.MustCompile(`^([A-Za-z0-9._-]+/[A-Za-z0-9._-]+): <option>$`)
	decisionNotLetterRe = regexp.MustCompile(`[^A-Za-z]+`)
	decisionInvisibleRe = regexp.MustCompile(`[\p{Cf}\p{M}]`)
	decisionEntityRe    = regexp.MustCompile(`&#?[A-Za-z0-9]+;`)
	decisionLetterRe    = regexp.MustCompile(`[\p{L}\p{Nl}\x{24B6}-\x{24E9}\x{1F110}-\x{1F189}]`)
	decisionTagRe       = regexp.MustCompile(`<[^<>]*>`)
	decisionLookalikeRe = regexp.MustCompile(`^[^\p{L}\p{N}]*[Rré][Uué][LlIi1é][LlIi1é][Nné][Ggé][^\p{L}\p{N}]*[Ssé][Uué][Bbé][Jjé][Eeé][Ccé][Tté](?:[^\p{L}]|$)`)
	decisionLinkThenRe  = regexp.MustCompile(`[\])][^\p{L}\p{N}]*[Ssé][Uué][Bbé][Jjé][Eeé][Ccé][Tté][^\p{L}\p{N}]*:`)
	decisionEmojiNameRe = regexp.MustCompile(`:[a-z0-9_+-]+:`)
	decisionInlineRe    = regexp.MustCompile(`\]\((?:[^()"]|"[^"]*"|\([^()]*\))*\)|\]\[[^\[\]]*\]|[\[\]!*_~` + "`" + `\\]`)
	decisionPlainOpenRe = regexp.MustCompile("^```(?:|text|txt|console|sh|bash|shell|go|json|yaml|yml|diff|markdown|md)$")
	decisionAnyFenceRe  = regexp.MustCompile("```|~~~")
	decisionInFenceRe   = regexp.MustCompile("<!--|^ {0,3}```")
	decisionCommentAtRe = regexp.MustCompile(`^ {0,3}<!--`)
	decisionCommentNoRe = regexp.MustCompile(`^ {0,3}<!---?>`)
	decisionCommentToRe = regexp.MustCompile(`-->[ \t]*$`)
	decisionOneLineRe   = regexp.MustCompile(`^[^>]*-->[ \t]*$`)
	decisionCodeSpanRe  = regexp.MustCompile("`[^`]*`")
	decisionCodeDoubtRe = regexp.MustCompile("\\\\`|``")
	decisionFormulaRe   = regexp.MustCompile("\\$\\$|\\$`|`\\$|\\$.*%|%.*\\$")
	decisionBackslashRe = regexp.MustCompile(`\\[A-Za-z]`)
	decisionAutolinkRe  = regexp.MustCompile(`<https?://[!-;=?-_a-~]*>`)
	decisionDefOpenRe   = regexp.MustCompile(`(?m)^[ \t]*(?:(?:>|[-*+]|[0-9]{1,9}[.)])[ \t]*)*\[`)
	decisionBlankRe     = regexp.MustCompile(`\n[ \t]*\n`)
	decisionLoneTagRe   = regexp.MustCompile(`^[ \t>*+.)0-9-]*<[^<>]*>[ \t]*$`)
	decisionBracketedRe = regexp.MustCompile(`</?([A-Za-z][A-Za-z0-9_]*)[ !#-&(-;@-_a-~]*>`)
	decisionElementRe   = regexp.MustCompile(`(?i)^(?:` + decisionElementNames + `)$`)
	decisionMarkupRe    = regexp.MustCompile(`<[A-Za-z/!?]`)
	decisionBriefNumRe  = regexp.MustCompile(`/b-([^/]+)$`)
	// A heading, or a lettered or numbered line: what a reader could take for an option.
	decisionOptionishRe = regexp.MustCompile(`(?m)^[ \t]*(?:#{1,6}[ \t]|(?:[-*][ \t]*)?(?:\*\*)?(?:[A-Za-z]|[0-9]+)[.)][ \t])`)
)

// decisionVisible is body without its HTML comments; their line breaks stay, so line numbers do.
func decisionVisible(body string) string {
	return decisionCommentRe.ReplaceAllStringFunc(strings.ReplaceAll(body, "\r", ""),
		func(c string) string { return strings.Repeat("\n", strings.Count(c, "\n")) })
}

// decisionSubjectish is a loose match for a subject line, as written and with emoji names,
// links and emphasis taken out; a link that ends just before "subject" counts too.
// assay-inbox.sh's subjectish is the same rule.
func decisionSubjectish(line string) bool {
	const prefix = "rulingsubject"
	letters := func(s string) string { return strings.ToLower(decisionNotLetterRe.ReplaceAllString(s, "")) }
	loose := func(line string) bool {
		cut := decisionTagRe.ReplaceAllString(line, "")
		return strings.HasPrefix(letters(cut), prefix) || decisionLookalikeRe.MatchString(cut) ||
			(strings.Contains(line, "<") && strings.Contains(letters(line), prefix))
	}
	line = decisionEntityRe.ReplaceAllString(decisionInvisibleRe.ReplaceAllString(line, ""), "é")
	line = decisionLetterRe.ReplaceAllStringFunc(line, func(l string) string {
		if len(l) > 1 {
			return "é"
		}
		return l
	})
	return loose(line) || decisionLinkThenRe.MatchString(line) ||
		loose(decisionInlineRe.ReplaceAllString(decisionEmojiNameRe.ReplaceAllString(line, ""), ""))
}

// decisionElementNames lists the current and obsolete HTML element names, with svg and math.
// assay-inbox.sh's elementnames is the same string.
const decisionElementNames = "a|abbr|acronym|address|annotation|applet|area|article|aside|audio|b|base|basefont|bdi|bdo|bgsound|big|blink|blockquote|body|br|button|canvas|caption|center|cite|code|col|colgroup|command|comment|content|data|datalist|dd|del|details|dfn|dialog|dir|div|dl|dt|element|em|embed|fencedframe|fieldset|figcaption|figure|font|footer|form|frame|frameset|geolocation|h1|h2|h3|h4|h5|h6|head|header|hgroup|hr|html|i|iframe|ilayer|image|img|input|ins|isindex|kbd|keygen|label|layer|legend|li|link|listing|main|map|mark|marquee|math|menu|menuitem|meta|meter|multicol|nav|nextid|nobr|noembed|noframes|nolayer|noscript|object|ol|optgroup|option|output|p|param|permission|picture|plaintext|portal|pre|progress|q|rb|rbc|rp|rt|rtc|ruby|s|samp|script|search|section|select|selectedcontent|server|shadow|slot|small|source|spacer|span|strike|strong|style|sub|summary|sup|svg|table|tbody|td|template|textarea|tfoot|th|thead|time|title|tr|track|tt|u|ul|var|video|wbr|xml|xmp"

// decisionMayHide checks the raw body lines before a reply is offered; in doubt it answers
// true and no reply is offered. Fences and comments are followed line by line, and only their
// plain forms pass. Within a line, a bracketed placeholder (`<words>`) that names no markup
// element is skipped. assay-inbox.sh's mayhide is the same rule.
func decisionMayHide(raw []string) bool {
	var lines []string
	doubt, dollar, backslash, fence, comment := false, false, false, false, false
	for _, l := range raw {
		l = strings.TrimSuffix(l, "\r")
		switch {
		case strings.Contains(l, "\r"):
			return true
		case fence && l == "```":
			fence = false
		case fence:
			if decisionInFenceRe.MatchString(l) {
				return true
			}
		case comment:
			comment = !strings.Contains(l, "-->")
			if !comment && !decisionCommentToRe.MatchString(l) {
				return true
			}
		case decisionPlainOpenRe.MatchString(l):
			fence = true
		case decisionAnyFenceRe.MatchString(l):
			return true
		case decisionCommentAtRe.MatchString(l) && !decisionCommentNoRe.MatchString(l):
			comment = !strings.Contains(l, "-->")
			if !comment && !decisionOneLineRe.MatchString(l) {
				return true
			}
		case strings.Contains(l, "<!--"):
			return true
		default:
			doubt = doubt || strings.Count(l, "`")%2 == 1 || decisionCodeDoubtRe.MatchString(l)
			lines = append(lines, l)
		}
	}
	for _, l := range lines {
		if !doubt {
			l = decisionCodeSpanRe.ReplaceAllString(l, "`")
		}
		dollar = dollar || strings.Contains(l, "$")
		backslash = backslash || decisionBackslashRe.MatchString(l)
		if decisionFormulaRe.MatchString(l) {
			return true
		}
		l = decisionAutolinkRe.ReplaceAllString(l, "")
		if !decisionLoneTagRe.MatchString(l) {
			l = decisionBracketedRe.ReplaceAllStringFunc(l, func(t string) string {
				if decisionElementRe.MatchString(decisionBracketedRe.FindStringSubmatch(t)[1]) {
					return t
				}
				return ""
			})
		}
		if decisionMarkupRe.MatchString(l) {
			return true
		}
	}
	return comment || (dollar && backslash)
}

// decisionGateBrief is the brief the issue's decision-gate marker names, or "". A decision
// record (DR-) is not a brief.
func decisionGateBrief(body string) string {
	for _, m := range rulingGateMarkerRe.FindAllStringSubmatch(body, -1) {
		if !strings.HasPrefix(m[1], "DR-") {
			return m[1]
		}
	}
	return ""
}

// decisionPrintedVersion reports whether the issue shows one usable reply pair for brief: the
// board id line and the subject line, in the fenced block decisionReplyHelp prints, in
// a body decisionMayHide clears, and no other subject line; those are counted loosely. It
// decides only what is offered; the ruling gate judges the comment. assay-inbox.sh's
// $gatePair is the same rule.
func decisionPrintedVersion(body, brief string) (version string, ok bool) {
	lines := strings.Split(decisionVisible(body), "\n")
	at := -1
	for i, l := range lines {
		if decisionSubjectish(l) {
			if at >= 0 {
				return "", false
			}
			at = i
		}
	}
	if at < 2 || at+1 >= len(lines) || lines[at-2] != "```text" || lines[at+1] != "```" {
		return "", false
	}
	subject, board := decisionSubjectRe.FindStringSubmatch(lines[at]), decisionBoardLineRe.FindStringSubmatch(lines[at-1])
	if subject == nil || board == nil || decisionRefPath(subject[1]) != decisionRefPath(brief) ||
		!strings.HasSuffix("/"+decisionRefPath(brief), "/"+board[1]) || decisionMayHide(strings.Split(body, "\n")) {
		return "", false
	}
	return subject[2], true
}

// decisionRefPath spells a brief reference as slash-separated segments ending in its number.
func decisionRefPath(ref string) string {
	return decisionBriefNumRe.ReplaceAllString(strings.ReplaceAll(ref, ":", "/"), "/$1")
}

// decisionCarriesCore reports whether the issue shows the brief's decision text as it reads
// now, whole, and nothing around it that could be read as another option.
func decisionCarriesCore(body, core string) bool {
	trim := func(s string) string { return "\n" + strings.Trim(strings.ReplaceAll(s, "\r", ""), "\n") + "\n" }
	holds := func(body, core string) bool {
		before, after, ok := strings.Cut(trim(body), trim(core))
		blocks := decisionBlankRe.Split(before, -1)
		return ok && strings.TrimSpace(core) != "" &&
			!decisionOptionishRe.MatchString(before) && !decisionOptionishRe.MatchString(after) &&
			!decisionMayHide(strings.Split(before, "\n")) && !decisionDefOpenRe.MatchString(before) &&
			!strings.Contains(blocks[len(blocks)-1], "[")
	}
	return holds(body, core) && holds(decisionVisible(body), decisionVisible(core))
}

// decisionOlderIssueReply is the reply for an open decision issue whose body prints no usable
// one, or "" when none is owed. It is derived from the brief as it reads now, by the composer a
// new filing uses, and says so. core is that brief's decision text: where the issue shows
// different text, "1" could mean one thing there and another in the brief, so no reply is given.
func decisionOlderIssueReply(fm []string, briefID, core string, item *Issue) string {
	if !strings.EqualFold(item.State, "open") {
		return ""
	}
	for _, m := range rulingGateMarkerRe.FindAllStringSubmatch(item.Body, -1) {
		if normalizeDecisionBriefID(m[1]) != normalizeDecisionBriefID(briefID) {
			continue
		}
		notice := fmt.Sprintf("NOTICE: issue #%d prints no usable %s line. ", item.Number, workref.RulingSubjectPrefix)
		if printed, ok := decisionPrintedVersion(item.Body, m[1]); ok {
			now := fmt.Sprint(decisionRulingVersion(fm))
			if printed == now {
				return ""
			}
			notice = fmt.Sprintf("NOTICE: issue #%d prints a %s line for version %s of the brief, which now declares ",
				item.Number, workref.RulingSubjectPrefix, printed)
			if now == "0" {
				notice += "none. "
			} else {
				notice += "version " + now + ". "
			}
		}
		if !decisionCarriesCore(item.Body, core) {
			return notice + "No reply is offered: the decision text on the issue differs from the brief as it reads now, " +
				"so an option on the issue may mean something else in the brief. Bring the issue's text up to date with the brief, then run this again."
		}
		help, problem := decisionReplyHelp(fm, briefID, item.Body, "the decision text on this issue")
		if problem != "" {
			return notice + "No reply is offered: " + problem + ", so this item cannot take a ruling yet. Fix that, then run this again."
		}
		return notice + "The reply below is derived from the brief as it reads now, not copied from the issue; give it to the person answering:\n" + help
	}
	return ""
}

// decisionRulingVersion is the brief's explicit positive integer version:, else 0. It is
// never defaulted, and a quoted value is none: statusgen's decision gate reads an integer.
func decisionRulingVersion(fm []string) uint64 {
	var data struct {
		Version any `yaml:"version"`
	}
	if yaml.Unmarshal([]byte(strings.Join(fm, "\n")), &data) != nil {
		return 0
	}
	if v, ok := data.Version.(int); ok && v > 0 {
		return uint64(v)
	}
	return 0
}

// decisionSameBrief compares two references without a registry: stream and number, and the
// cell and repo wherever both sides spell them.
func decisionSameBrief(a, b workref.Identity) bool {
	same := func(x, y string) bool { return x == "" || y == "" || x == y }
	return a.Stream == b.Stream && a.Number == b.Number && same(a.Cell, b.Cell) && same(a.Repo, b.Repo)
}

// decisionAuthorTextProblem refuses author text that carries a reply line, or anything that
// changes what a reader sees: raw HTML outside fenced code, link reference definitions, math
// commands, blocks the forge draws, and control characters. A comment that stands on its own
// lines, as the typed card does, is allowed. The id and the title must each be one line, and the
// three parts are also judged together, as they are filed. It returns the refusal, or "" when the
// text is fine.
func decisionAuthorTextProblem(briefID, title, core string) string {
	if strings.ContainsAny(briefID, "`<>") {
		return "the brief's `brief:` id carries a backtick, `<` or `>` — remove it"
	}
	for _, p := range []struct{ name, text, breaks string }{
		{"`brief:` id", briefID, ""}, {"title", "**" + title + "**", ""}, {"decision text", strings.ReplaceAll(core, "\r\n", "\n"), "\n"},
	} {
		if strings.ContainsFunc(html.UnescapeString(p.text), func(r rune) bool {
			return !strings.ContainsRune("\t"+p.breaks, r) && unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control)
		}) {
			return "the brief's " + p.name + " carries a control character, such as a carriage return inside a line, or an entity that stands for one — remove it"
		}
		if decisionHasReplyLine(p.text) {
			return "the brief's " + p.name + " carries a `" + workref.RulingSubjectPrefix + "` line — remove it; the tool prints the reply line itself. " +
				"A line that starts with the prefix counts as one, formatting, list and quote marks ignored: to mention the prefix, re-wrap the text so that it sits inside a line, or leave the prefix out"
		}
		if decisionHasDrawnBlock(p.text) {
			return "the brief's " + p.name + " carries a fenced block in a language that is not on the plain-code list, so the forge may draw it — mark the block `text`, and any block shown inside it too"
		}
		text := decisionOutsideFences(p.text)
		if decisionTagOpenRe.MatchString(text) {
			return "the brief's " + p.name + " carries raw HTML, or a `<` that could open it — remove it, or write it without the angle brackets, which always works. " +
				"A code span or a backslash does not exempt it. Outside code, `&lt;` shows a literal `<`. A fenced block exempts it only when it starts in the first column (not in a title), " +
				"with no indented, listed or quoted fenced block anywhere in the text. A comment is allowed only on its own lines, starting in the first column with `<!-- `; beside such a block it must also fit on one line"
		}
		if strings.Contains(text, "]:") { // every definition has one
			return "the brief's " + p.name + " carries a link reference definition (`[name]: ...`), or a `]:` that could be part of one — write it without the brackets, which always works. " +
				"A code span or a backslash does not exempt it; a fenced block does only when it starts in the first column (not in a title), with no indented, listed or quoted fenced block anywhere in the text"
		}
		if decisionHasMath(text) {
			return "the brief's " + p.name + " carries a math command (a `$` with a backslash and a letter anywhere in the same text, or a `$` around a code span) — describe it in words, without the `$`, which always works. " +
				"A code span does not exempt it; a fenced `text` block does only when it starts in the first column (not in a title), with no indented, listed or quoted fenced block anywhere in the text"
		}
	}
	if decisionSplitLineRe.MatchString(html.UnescapeString(briefID + "\n" + title + "\n" + core)) {
		return "the brief's id, title and decision text together carry the parts of a reply line: `" + workref.RulingSubjectPrefix + "`, then an `@<number>`, then a `card=` value, in that order, " +
			"whatever stands between them — leave out the prefix or the `card=` value; the tool prints the reply line itself"
	}
	return ""
}

var (
	// decisionMarkup drops the inline Markdown characters that do not show when rendered.
	decisionMarkup    = strings.NewReplacer("*", "", "_", "", "`", "", "~", "", `\`, "", "[", "", "]", " ")
	decisionSubjectAt = regexp.MustCompile(regexp.QuoteMeta(workref.RulingSubjectPrefix) + `\s+(\S+)\s+(card=(?:sha256:[0-9a-f]{64}|none))`)
	// decisionLineStartRe is the prefix opening a line, behind list, heading or quote marks too.
	decisionLineStartRe = regexp.MustCompile(`(?im)^[^A-Za-z\n]*ruling[^A-Za-z\n]*subject[ ]*:`)
	// decisionTagOpenRe is what could open a tag, comment or declaration. A code span or a
	// backslash does not exempt it: whether either holds is the forge's choice.
	decisionTagOpenRe   = regexp.MustCompile(`<[A-Za-z/!?]`)
	decisionFenceLineRe = regexp.MustCompile("^([ \t>*+\\-0-9.)]*)(`{3,}|~{3,})(.*)$")
	// decisionPlainFences are the block languages shown as code. Any other is refused: a forge
	// draws some (mermaid, math, geojson), and which ones is the forge's choice.
	decisionPlainFences   = regexp.MustCompile(`^(?:text|txt|plain|console|sh|bash|shell|zsh|yaml|yml|json|jsonc|jsonl|toml|ini|go|diff|patch|python|py|js|ts|javascript|typescript|sql|make|dockerfile|hcl|rust|java|html|xml|css|md|markdown|csv|regex)?(?:[ \t]|$)`)
	decisionMathCommandRe = regexp.MustCompile(`\\[A-Za-z]`)
	decisionMathSpanRe    = regexp.MustCompile("\\$`+[^`]+`+\\$")
	decisionSplitLineRe   = decisionSplitLine()
)

// decisionHasMath reports a TeX command in a text that also has a dollar sign, wherever the two
// stand, or a code span between dollar signs. It reads entities as the characters they stand for.
// It does not look for the math itself: where that starts and ends is the forge's choice.
func decisionHasMath(text string) bool {
	text = html.UnescapeString(text)
	return strings.Contains(text, "$") && decisionMathCommandRe.MatchString(text) || decisionMathSpanRe.MatchString(text)
}

// decisionSplitLine matches the parts of a reply line in order: the prefix, a version and a card
// value. Markup may stand between their letters, in code or not, and any text between the parts,
// so mentions of all three in this order count too.
func decisionSplitLine() *regexp.Regexp {
	const gap = `(?:<.*?>|%[^\n]*\n|\\[A-Za-z]+|[^A-Za-z0-9])*?`
	spaced := func(s string) string { return strings.Join(strings.Split(s, ""), gap) }
	return regexp.MustCompile(`(?is)` + spaced("rulingsubject") + `[^A-Za-z0-9].*?@` + gap + `[0-9].*?` +
		spaced("card=") + gap + `(?:` + spaced("none") + `|` + spaced("sha256") + `)`)
}

// decisionHasDrawnBlock reports a fenced block, at any depth, in a language not known to be
// shown as code.
func decisionHasDrawnBlock(text string) bool {
	for _, l := range strings.Split(text, "\n") {
		m := decisionFenceLineRe.FindStringSubmatch(l)
		if m != nil && (m[2][0] != '`' || !strings.Contains(m[3], "`")) && !decisionPlainFences.MatchString(strings.ToLower(strings.TrimLeft(m[3], " \t"))) {
			return true
		}
	}
	return false
}

// decisionHasReplyLine reports whether the ruling reader finds a subject line in text: any
// line it reads as one, well formed or not, or a complete one anywhere in the text. The text
// is read as it shows when rendered. A mention of the prefix inside a line is not one; a
// line that starts with the prefix is, whatever follows it.
func decisionHasReplyLine(text string) bool {
	shown := strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case unicode.IsSpace(r):
			return ' '
		case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector):
			return -1
		case unicode.Is(unicode.Dash, r):
			return '-'
		}
		return r
	}, decisionMarkup.Replace(html.UnescapeString(text)))
	if line, err := workref.ParseRulingSubject(shown); line != nil || err != nil || decisionLineStartRe.MatchString(shown) {
		return true
	}
	for _, m := range decisionSubjectAt.FindAllStringSubmatch(shown, -1) {
		if line, _ := workref.ParseRulingSubject(workref.RulingSubjectPrefix + " " + m[1] + " " + m[2]); line != nil {
			return true
		}
	}
	return false
}

// decisionOutsideFences blanks every comment that stands on its own lines and every fenced code
// block, where both start in the first column. A fence behind an indent, a quote or a list mark
// can end where its container does, so where one is present only one-line comments are blanked
// and the rest is judged as prose.
func decisionOutsideFences(text string) string {
	lines := strings.Split(text, "\n")
	prose := make([]string, len(lines))
	for i, l := range lines {
		if decisionCommentLines(lines[i:]) != 1 {
			prose[i] = l
		}
	}
	fence := ""
	for i := 0; i < len(lines); i++ {
		m := decisionFenceLineRe.FindStringSubmatch(lines[i])
		switch {
		case fence != "":
			if m != nil && len(m[1]) <= 3 && strings.Trim(m[1], " ") == "" && strings.HasPrefix(m[2], fence) && strings.Trim(m[3], " \t") == "" {
				fence = ""
			}
			lines[i] = ""
		case m == nil || m[2][0] == '`' && strings.Contains(m[3], "`"):
			if n := decisionCommentLines(lines[i:]); n > 0 {
				clear(lines[i : i+n])
				i += n - 1
			}
		case m[1] != "":
			return strings.Join(prose, "\n")
		default:
			fence, lines[i] = m[2], ""
		}
	}
	return strings.Join(lines, "\n")
}

// decisionCommentLines is how many lines the comment opening lines[0] takes, or 0 when there is
// none, it never closes, or anything follows its close on the line.
func decisionCommentLines(lines []string) int {
	if !strings.HasPrefix(lines[0], "<!-- ") {
		return 0
	}
	for i, l := range lines {
		if strings.Contains(l, "--!>") {
			return 0
		}
		if _, after, ok := strings.Cut(l, "-->"); ok {
			if strings.Trim(after, " \t") != "" {
				return 0
			}
			return i + 1
		}
	}
	return 0
}
