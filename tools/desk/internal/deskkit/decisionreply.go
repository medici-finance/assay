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
	version := decisionRulingVersion(fm)
	if version == 0 {
		then := ""
		if !card.Present {
			then = " Once the\nbrief declares it, reply from your own account with two lines: `" + boardID + ": <option>`, then\n" +
				"`" + workref.RulingSubjectPrefix + " " + subject + "@<version> card=none`."
		}
		return cannot("the brief declares no `version:`", then)
	}
	digest := "none"
	if card.Present {
		if card.Err != nil {
			return cannot("the typed card on this issue cannot be read", "")
		}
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
// printed says where to get it. assay-inbox.sh mirrors the wording.
func DecisionReplyShape(body string) string {
	brief := ""
	for _, m := range rulingGateMarkerRe.FindAllStringSubmatch(body, -1) {
		if !strings.HasPrefix(m[1], "DR-") {
			brief = m[1]
			break
		}
	}
	switch {
	case brief == "":
		return ""
	case decisionPrintsReply(body, brief):
		return `a bare letter is not accepted on this issue: comment with both lines of its "How to reply" block, ` +
			"replacing only <option> with the option as the issue numbers it and keeping the " + workref.RulingSubjectPrefix +
			" line exactly, on its own line."
	}
	return "this issue prints no usable " + workref.RulingSubjectPrefix + " line, and a reply without one is refused. " +
		"Ask the desk for the two-line reply for brief " + decClean(brief) +
		"; the desk prints it with: deskdecision ensure <brief-file> --at spec --dry-run"
}

// decisionCommentRe is one HTML comment, closed or running to the end of the body.
var decisionCommentRe = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)`)

var (
	decisionSubjectRe   = regexp.MustCompile(`^Ruling-Subject: ([A-Za-z0-9._:/-]+)@[0-9]+ card=(?:none|sha256:[0-9a-f]{64})$`)
	decisionBoardLineRe = regexp.MustCompile(`^([A-Za-z0-9._-]+/[A-Za-z0-9._-]+): <option>$`)
	decisionNotLetterRe = regexp.MustCompile(`[^A-Za-z]+`)
	decisionBriefNumRe  = regexp.MustCompile(`/b-([^/]+)$`)
	// A heading, or a lettered or numbered line: what a reader could take for an option.
	decisionOptionishRe = regexp.MustCompile(`(?m)^[ \t]*(?:#{1,6}[ \t]|(?:[-*][ \t]*)?(?:\*\*)?(?:[A-Za-z]|[0-9]+)[.)][ \t])`)
)

// decisionPrintsReply reports whether the issue shows one usable reply pair for brief: the
// board id line and the subject line, in the fenced block decisionReplyHelp prints, and no
// other subject line; those are counted loosely. It decides only what is offered; the ruling
// gate judges the comment. assay-inbox.sh's $gatePair is the same rule.
func decisionPrintsReply(body, brief string) bool {
	lines := strings.Split(decisionCommentRe.ReplaceAllStringFunc(strings.ReplaceAll(body, "\r", ""),
		func(c string) string { return strings.Repeat("\n", strings.Count(c, "\n")) }), "\n")
	at := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.ToLower(decisionNotLetterRe.ReplaceAllString(l, "")), "rulingsubject") {
			if at >= 0 {
				return false
			}
			at = i
		}
	}
	if at < 2 || at+1 >= len(lines) || lines[at-2] != "```text" || lines[at+1] != "```" {
		return false
	}
	subject, board := decisionSubjectRe.FindStringSubmatch(lines[at]), decisionBoardLineRe.FindStringSubmatch(lines[at-1])
	path := func(ref string) string {
		return decisionBriefNumRe.ReplaceAllString(strings.ReplaceAll(ref, ":", "/"), "/$1")
	}
	return subject != nil && board != nil && path(subject[1]) == path(brief) &&
		strings.HasSuffix("/"+path(brief), "/"+board[1])
}

// decisionCarriesCore reports whether the issue holds the brief's decision text as it reads
// now, whole, and nothing around it that could be read as another option.
func decisionCarriesCore(body, core string) bool {
	trim := func(s string) string { return "\n" + strings.Trim(strings.ReplaceAll(s, "\r", ""), "\n") + "\n" }
	before, after, ok := strings.Cut(trim(body), trim(core))
	return ok && !decisionOptionishRe.MatchString(before) && !decisionOptionishRe.MatchString(after)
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
		if decisionPrintsReply(item.Body, m[1]) {
			return ""
		}
		notice := fmt.Sprintf("NOTICE: issue #%d prints no usable %s line. ", item.Number, workref.RulingSubjectPrefix)
		if !decisionCarriesCore(item.Body, core) {
			return notice + "No reply is offered: the decision text on the issue differs from the brief as it reads now, " +
				"so an option on the issue may mean something else in the brief. Bring the issue's text up to date with the brief, then run this again."
		}
		help, _ := decisionReplyHelp(fm, briefID, item.Body, "the decision text on this issue")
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

// decisionAuthorTextProblem refuses a reply line in author text: the brief id, the title and
// the decision text must carry no `Ruling-Subject:` line, and the id and title no raw HTML.
// It returns the refusal, or "" when the text is fine.
func decisionAuthorTextProblem(briefID, title, core string) string {
	for _, p := range []struct{ name, text string }{
		{"`brief:` id", briefID}, {"title", title}, {"decision text", core},
	} {
		if decisionHasReplyLine(p.text) {
			return "the brief's " + p.name + " carries a `" + workref.RulingSubjectPrefix + "` line — remove it; the tool prints the reply line itself"
		}
	}
	for _, p := range []struct{ name, text string }{{"`brief:` id", briefID}, {"title", title}} {
		if decisionHasRawHTML(p.text) {
			return "the brief's " + p.name + " carries raw HTML — remove it, or put a literal `<...>` in a code span"
		}
	}
	return ""
}

var (
	decisionTagRe = regexp.MustCompile(`(?s)<!--.*?-->|<[A-Za-z/!?][^>]*>`)
	// decisionMarkup drops the inline Markdown characters that do not show when rendered.
	decisionMarkup = strings.NewReplacer("*", "", "_", "", "`", "", "~", "", `\`, "", "[", "", "]", " ")
)

// decisionHasReplyLine reports whether the ruling reader finds a subject line in text: any
// line it reads as one, well formed or not, or a complete one anywhere in the text, as
// written or with its markup removed. A bare mention of the prefix in a sentence is not one.
func decisionHasReplyLine(text string) bool {
	reads := func(s string) bool {
		line, err := workref.ParseRulingSubject(s)
		return line != nil || err != nil
	}
	if reads(text) {
		return true
	}
	for _, s := range []string{text, decisionTagRe.ReplaceAllString(text, "")} {
		s = decisionMarkup.Replace(html.UnescapeString(s))
		if reads(s) {
			return true
		}
		for {
			i := strings.Index(s, workref.RulingSubjectPrefix)
			if i < 0 {
				break
			}
			s = s[i:]
			if f := strings.Fields(s); len(f) >= 3 {
				card := f[2]
				if end := strings.IndexFunc(card, func(r rune) bool {
					return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789=:", r)
				}); end >= 0 {
					card = card[:end]
				}
				if line, _ := workref.ParseRulingSubject(f[0] + " " + f[1] + " " + card); line != nil {
					return true
				}
			}
			s = s[len(workref.RulingSubjectPrefix):]
		}
	}
	return false
}

// decisionHasRawHTML reports an HTML tag, comment or declaration opener in one line of
// Markdown, outside code spans and backslash escapes. A code span closes at the next backtick
// run of the same length; an unclosed run is literal.
func decisionHasRawHTML(s string) bool {
	run := func(i int) int {
		n := 0
		for i+n < len(s) && s[i+n] == '`' {
			n++
		}
		return n
	}
	for i := 0; i < len(s); {
		switch {
		case s[i] == '\\':
			i += 2
		case s[i] == '`':
			n := run(i)
			i += n
			for j := i; j < len(s); {
				m := run(j)
				if m == n {
					i = j + m
					break
				}
				j += max(m, 1)
			}
		case decisionTagOpenRe.MatchString(s[i:]):
			return true
		default:
			i++
		}
	}
	return false
}

var decisionTagOpenRe = regexp.MustCompile(`^<[A-Za-z/!?]`)
