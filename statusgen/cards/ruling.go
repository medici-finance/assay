package cards

import (
	"strings"

	"github.com/medici-finance/assay/statusgen/tree"
)

// Weigh stands beside a ruling wherever its text is shown, for no program judges what its words say.
const Weigh = "read whether this carries a condition"

// Ruling is a comment that a brief, or its design record, links to as what a person decided.
type Ruling struct {
	Of, Link string
	By, Text string
	Read     bool
}

// Rulings are those that the brief rests on.
func Rulings(t *tree.Tree, b *tree.Brief) (out []Ruling) {
	add := func(of, link string) {
		repo, number, comment, ok := tree.CommentRef(link)
		if !ok || len(out) > 0 && out[0].Link == link {
			return
		}
		r := Ruling{Of: of, Link: link}
		if t.Forge != nil && strings.EqualFold(repo, t.Repo) {
			var said []tree.Comment
			if i := t.Forge.Issues[number]; i != nil {
				said, _ = i.Comments.All() // one that is not here is not Read
			} else if p := t.Forge.PRs[number]; p != nil {
				said, _ = p.Comments.All() // the same
			}
			for _, c := range said {
				if c.ID == comment {
					r.By, r.Text, r.Read = who(c.Author), c.Body, true
				}
			}
		}
		out = append(out, r)
	}
	add(string(b.ID), b.Ruling)
	for _, d := range t.Reg.Decisions {
		if link, _ := d.Fields["ruling"].(string); b.Design != "" && d.ID == b.Design {
			add(d.ID, link)
		}
	}
	return out
}

// rulingLines point to each ruling in the open part of the card; rulingTexts are what they say.
func (p *page) rulingLines() string {
	var out string
	for _, r := range p.rulings {
		out += "- [What was decided](" + r.Link + ") on " + tree.Plain(r.Of) + ": " + Weigh + ".\n"
	}
	for _, l := range p.gate.Later {
		out += "- " + tree.Plain(l) + " — read whether it takes that back.\n"
	}
	return part("The rulings it rests on", strings.TrimSpace(out))
}

func (p *page) rulingTexts() string {
	var out string
	for _, r := range p.rulings {
		text := "Its text was not read when this card was made."
		if r.Read {
			text = tree.Plain(r.By) + " wrote:\n\n" + words(r.Text)
		}
		out += "**" + tree.Plain(r.Of) + "** — " + text + "\n\n"
	}
	return fold("The rulings in full", out)
}
