package board

import (
	"regexp"
	"strings"
)

// What counts as a person's approval in a comment. A refusal, a condition or a request for approval in it voids it.

var (
	approvalRe  = regexp.MustCompile(`(?i)\b(approve[ds]?|sign[- ]?off|lgtm|looks\s+good\s+to\s+me|ship\s+it)\b`)
	thumbsUpRe  = regexp.MustCompile(`^\s*\+1[\s.!👍]*$`)
	unlessRe    = regexp.MustCompile(`(?i)\bif\s+not[,:;]?\s+(then[,:]?\s+)?lgtm\b`) // "if not, lgtm" does approve
	notApproved = regexp.MustCompile(`(?i)\b(` + strings.Join([]string{
		`do\s*n['’]?t\s+approve`, `not\s+(\w+\s+){0,3}approv(ed?|al)`, `needs?\s+sign[- ]?off\s+from`, `pending\s+approval`,
		`awaiting\s+approval`, `requires?\s+approval`, `without\s+approval`, `cannot?\s+(\w+\s+){0,2}approv\w*`, `unable\s+to\s+approve`,
		`nack,?\s+approve`, `never\s+approve`, `decline\s+(to\s+)?approve`, `refuse\s+(to\s+)?approve`, `do(es)?\s*n['’]?t\s+(look|ship)`,
		`do\s+not\s+(look\s+good|ship)`, `not\s+look(ing)?\s+good`,
	}, "|") + `)\b`)
	notLGTM = regexp.MustCompile(`(?i)(` + strings.Join([]string{
		`\b(?:cannot|can\s+not|can['’]t|could\s*n['’]?t|could\s+not|will\s+not|wo\s*n['’]t|do(?:es|id)?\s+not|do(?:es|id)?\s*n['’]t|` +
			`unable\s+to|refuse[sd]?(?:\s+to)?|declin(?:e[sd]?|ing)(?:\s+to)?|never)\s+(?:\w+\s+){0,2}(?:lgtm|ship\s+it)\b`,
		`\bnot\s+(?:yet\s+|really\s+|quite\s+|entirely\s+|an?\s+|the\s+)?(?:lgtm|ship\s+it)\b`,
		`\bnack\b`,
		`\b(?:non|un|anti)-?lgtm\b`,
		`\bno\s+lgtm\b`,
		`\b(?:is|are)\s+(?:this|it|that|these|those)\s+(?:\w+\s+){0,2}lgtm\b`,
		`\b(?:can|could|would|will)\s+(?:someone|somebody|anyone|any\s?one|you|we|u|i)\s+(?:please\s+)?(?:\w+\s+){0,2}lgtm\b`,
		`\bplease\s+lgtm\b`,
		`\b(?:pending|awaiting|needs?|requires?|waiting\s+(?:for|on))\s+(?:an?\s+|the\s+)?(?:\w+\s+){0,2}lgtm\b`,
		`\bwithout\s+(?:\w+\s+){0,2}lgtm\b`,
		`\blgtm\s*\?`,
		`\b(?:the|a|an|this|that)\s+["'“‘]?ship\s+it\b`,
	}, "|") + `)`)
)

const approvalPhrases = `
# A comment from the named human corroborates when it is any of:
#   - an APPROVED review (strongest signal — no wording needed)
#   - "lgtm"
#   - "looks good to me" (a bare "looks good" is NOT enough — say lgtm)
#   - "approve" / "approved" / "approves"
#   - "sign-off" / "signoff" / "sign off"
#   - "ship it"
#   - a comment whose entire body is "+1"
# (a negation or conditional in the same comment voids it — a refusal
#  such as "not lgtm" / "cannot lgtm" / "nack" / "non-lgtm", or a REQUEST
#  for approval such as "is this lgtm?" / "please lgtm", is not a sign-off)
`

func approves(comment string) bool {
	if notApproved.MatchString(comment) || notLGTM.MatchString(unlessRe.ReplaceAllString(comment, " ")) {
		return false
	}
	return thumbsUpRe.MatchString(comment) || approvalRe.MatchString(comment)
}
