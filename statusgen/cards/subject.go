package cards

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

const blockOpen = "<!-- assay-card: "

// Block is the line for machines in the text of an issue, "" when it has none.
func Block(body string) string {
	_, rest, ok := strings.Cut(body, blockOpen)
	line, _, end := strings.Cut(rest, " -->")
	if !ok || !end {
		return ""
	}
	return blockOpen + line + " -->"
}

// Subject is the line with which a ruling names the brief, its revision and the card it was read on.
// Whoever asks for a ruling prints it, so that nobody has to type it.
func Subject(t *tree.Tree, b *tree.Brief, body string) string {
	name := string(b.ID)
	if t.Reg.Self != "" && t.Reg.Cell != "" {
		name = t.Reg.Cell + ":" + t.Reg.Self + ":" + b.ID.Stream() + ":b-" + b.ID.Num()
	}
	card := "none"
	if block := Block(body); block != "" {
		card = workref.CardDigest(block)
	}
	return workref.RulingSubjectPrefix + " " + name + "@" + strconv.Itoa(cmp.Or(b.Revision, 1)) + " card=" + card
}
