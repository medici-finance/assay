package gate

import "github.com/medici-finance/assay/statusgen/tree"

// Spoken is a comment on an issue and the person who wrote it, by forge id. Why says why it is no
// word of a person who may decide; that a comment was edited is for the reader to judge.
type Spoken struct {
	tree.Comment
	Name string
	Why  []Reason
}

// Rulings are all comments on an issue of this repository, for a decision that is not about a brief.
func (g *Gate) Rulings(issue int) (body string, all []Spoken, why []Reason) {
	body, said, why := g.thread(issue)
	for _, c := range said {
		r := Spoken{Comment: c}
		c.Edited, c.Internal = false, false
		r.Name, r.Why = g.author(&c, false)
		all = append(all, r)
	}
	return body, all, why
}
