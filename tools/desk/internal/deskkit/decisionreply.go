package deskkit

// decisionreply.go — the "How to reply" text of a decision issue.
//
// A ruling posted from the cutover on must carry a `Ruling-Subject:` line, so the issue
// prints the whole reply a driver can paste. The line is derived from the same declared
// identity, explicit version and typed card the ruling gates judge; where no line could be
// accepted the text says why and offers none. The gates themselves are unchanged.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/statusgen/workref"
	"gopkg.in/yaml.v3"
)

// decisionReplyHelp renders the reply instructions for one brief. core is the decision core
// the issue will carry, the only part of a composed body that can hold a typed card. The
// reply names the brief by its board id, stream/NN, the spelling statusgen's gate looks for
// in the comment. problem is non-empty when no subject line can be printed.
func decisionReplyHelp(fm []string, briefID, core string) (help, problem string) {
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
		fmt.Sprintf("%d and this issue as filed: a newer `version:` or a changed typed card needs a new line.\n", version) +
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
	case decisionPrintsSubject(body):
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

// decisionPrintsSubject reports whether the rendered body holds exactly one well-formed line.
// The issue prints it inside a fenced block, so only HTML comments are cut.
func decisionPrintsSubject(body string) bool {
	line, err := workref.ParseRulingSubject(decisionCommentRe.ReplaceAllStringFunc(
		strings.ReplaceAll(body, "\r", ""), func(c string) string { return strings.Repeat("\n", strings.Count(c, "\n")) }))
	return err == nil && line != nil
}

// decisionOlderIssueReply is the reply for an open decision issue filed before its body
// printed one, or "" when none is owed. It is derived from the brief as it reads now, by the
// composer a new filing uses, and says so: it is not text the issue carries.
func decisionOlderIssueReply(fm []string, briefID string, item *Issue) string {
	if !strings.EqualFold(item.State, "open") || decisionPrintsSubject(item.Body) {
		return ""
	}
	for _, m := range rulingGateMarkerRe.FindAllStringSubmatch(item.Body, -1) {
		if normalizeDecisionBriefID(m[1]) == normalizeDecisionBriefID(briefID) {
			help, _ := decisionReplyHelp(fm, briefID, item.Body)
			return fmt.Sprintf("NOTICE: issue #%d prints no usable %s line. The reply below is derived from the brief as it reads now, not copied from the issue; give it to the person answering:\n%s",
				item.Number, workref.RulingSubjectPrefix, help)
		}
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
