package deskkit

// decisionreply.go — the "How to reply" text of a decision issue.
//
// A ruling posted from the cutover on must carry a `Ruling-Subject:` line, so the issue
// prints the whole reply a driver can paste. The line is derived from the same declared
// identity, explicit version and typed card the ruling gates judge; where no line could be
// accepted the text says why and offers none. The gates themselves are unchanged.

import (
	"fmt"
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
