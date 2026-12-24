package ruling

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
)

// Subject opens the line of a reply that names what it rules on.
const Subject = "Ruling-Subject:"

// ReplyHelp tells a reader how to rule on a brief. When nobody can yet, problem says why.
func ReplyHelp(fm Front, briefID, core, on string) (help, problem string) {
	cannot := func(problem, then string) (string, string) {
		return "How to reply: this item cannot take a ruling yet — " + problem + ". A ruling is accepted only\n" +
			"with a `" + Subject + "` line naming the brief and its version." + then, problem
	}
	ref, ok := ParseRef(briefID)
	if !ok {
		return cannot("the brief's `brief:` value is not a brief reference", "")
	}
	subject, boardID := ref.subject(), ref.Stream+"/"+ref.Number
	c := readCard(strings.ReplaceAll(core, "\r\n", "\n"))
	refused := refusedCard(core, c)
	version := fm.Version()
	if version == 0 {
		then := ""
		if !c.present && !refused {
			then = " Once the\nbrief declares it, reply from your own account with two lines: `" + boardID + ": <option>`, then\n" +
				"`" + Subject + " " + subject + "@<version> card=none`."
		}
		return cannot("the brief declares no `version:`", then)
	}
	if c.present && c.broken {
		return cannot("the typed card on this issue cannot be read", "")
	}
	if refused {
		return cannot("the typed card on this issue is not one both ruling gates accept", "")
	}
	digest := "none"
	if c.present {
		named, ok := ParseRef(c.Brief)
		if !ok || uint64(c.Version) != version || !ref.same(named) {
			return cannot("the typed card on this issue does not name this brief and version", "")
		}
		digest = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(c.block)))
	}
	return "How to reply: comment from your own account, copying this block and replacing `<option>` with\n" +
		"your choice:\n\n" +
		"```text\n" +
		boardID + ": <option>\n" +
		fmt.Sprintf("%s %s@%d card=%s\n", Subject, subject, version, digest) +
		"```\n\n" +
		"The first line names the board id of this item. The second names what you are ruling on; a reply\n" +
		"without it is refused, so keep it exactly, on its own line, once. It matches the brief at version\n" +
		fmt.Sprintf("%d and %s: a newer `version:` or a changed typed card needs a new line.\n", version, on) +
		"The comment is the decision record, so post a new one instead of editing it. A bare option number\n" +
		"or a one-word \"approved\" is not accepted as a ruling when the item later moves on the board. The\n" +
		"desk can close this decision issue with your reply and the continuing tracker.", ""
}

var gateMarker = regexp.MustCompile(`<!--\s*decision-gate:\s*(\S+?)\s*-->`)

// OlderReply is the notice for an open issue that prints no usable reply for the brief as it
// reads now, with a fresh reply when the issue still shows the brief's decision. "" is no notice.
func OlderReply(fm Front, briefID, core string, number int, state, body string) string {
	if !strings.EqualFold(state, "open") {
		return ""
	}
	marked := ""
	for _, m := range gateMarker.FindAllStringSubmatch(body, -1) {
		if NormalID(m[1]) == NormalID(briefID) {
			marked = m[1]
			break
		}
	}
	if marked == "" {
		return ""
	}
	notice := fmt.Sprintf("NOTICE: issue #%d prints no usable %s line. ", number, Subject)
	if printed, ok := PrintedVersion(body, marked); ok {
		now := fmt.Sprint(fm.Version())
		if printed == now {
			return ""
		}
		if now = "version " + now; now == "version 0" {
			now = "none"
		}
		notice = fmt.Sprintf("NOTICE: issue #%d prints a %s line for version %s of the brief, which now declares %s. ", number, Subject, printed, now)
	}
	if !carries(body, core) {
		return notice + "No reply is offered: the decision text on the issue differs from the brief as it reads now, " +
			"so an option on the issue may mean something else in the brief. Bring the issue's text up to date with the brief, then run this again."
	}
	help, problem := ReplyHelp(fm, briefID, body, "the decision text on this issue")
	if problem != "" {
		return notice + "No reply is offered: " + problem + ", so this item cannot take a ruling yet. Fix that, then run this again."
	}
	return notice + "The reply below is derived from the brief as it reads now, not copied from the issue; give it to the person answering:\n" + help
}

var (
	subjectLine = regexp.MustCompile(`^Ruling-Subject: ([A-Za-z0-9._:/-]+)@([0-9]+) card=(?:none|sha256:[0-9a-f]{64})$`)
	boardLine   = regexp.MustCompile(`^([A-Za-z0-9._-]+/[A-Za-z0-9._-]+): <option>$`)
	briefNumber = regexp.MustCompile(`/b-([^/]+)$`)
)

// refPath spells a brief reference as slash-separated segments ending in its number.
func refPath(ref string) string {
	return briefNumber.ReplaceAllString(strings.ReplaceAll(ref, ":", "/"), "/$1")
}

// PrintedVersion is the brief version named by the one reply block an issue shows for brief. A
// text with a second line that could pass for a subject, or that may hide one, shows none.
func PrintedVersion(body, brief string) (version string, ok bool) {
	lines := strings.Split(visible(body), "\n")
	at := -1
	for i, l := range lines {
		if subjectish(l) {
			if at >= 0 {
				return "", false
			}
			at = i
		}
	}
	if at < 2 || at+1 >= len(lines) || lines[at-2] != "```text" || lines[at+1] != "```" {
		return "", false
	}
	subject, board := subjectLine.FindStringSubmatch(lines[at]), boardLine.FindStringSubmatch(lines[at-1])
	if subject == nil || board == nil || refPath(subject[1]) != refPath(brief) ||
		!strings.HasSuffix("/"+refPath(brief), "/"+board[1]) || mayHide(body) {
		return "", false
	}
	return subject[2], true
}

var (
	anyComment = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)`)
	optionish  = regexp.MustCompile(`(?m)^[ \t]*(?:#{1,6}[ \t]|(?:[-*][ \t]*)?(?:\*\*)?(?:[A-Za-z]|[0-9]+)[.)][ \t])`)
	linkDef    = regexp.MustCompile(`(?m)^[ \t]*(?:(?:>|[-*+]|[0-9]{1,9}[.)])[ \t]*)*\[`)
	blankLine  = regexp.MustCompile(`\n[ \t]*\n`)
)

func visible(body string) string {
	return anyComment.ReplaceAllStringFunc(strings.ReplaceAll(body, "\r", ""),
		func(c string) string { return strings.Repeat("\n", strings.Count(c, "\n")) })
}

// carries reports whether an issue shows the brief's decision whole, with nothing around it that
// could be read as another option.
func carries(body, core string) bool {
	trim := func(s string) string { return "\n" + strings.Trim(strings.ReplaceAll(s, "\r", ""), "\n") + "\n" }
	holds := func(body, core string) bool {
		before, after, ok := strings.Cut(trim(body), trim(core))
		blocks := blankLine.Split(before, -1)
		return ok && strings.TrimSpace(core) != "" && !optionish.MatchString(before) && !optionish.MatchString(after) &&
			!mayHide(before) && !linkDef.MatchString(before) && !strings.Contains(blocks[len(blocks)-1], "[")
	}
	return holds(body, core) && holds(visible(body), visible(core))
}
