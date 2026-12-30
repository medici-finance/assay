package deskkit

// holduntil.go — the hold-until condition (#8391): a change states, in its own description,
// that it must not leave draft (or merge) until another change of the same repository has
// merged.
//
//	Hold-until: #123
//
// The lift is READ, never asserted: the hold clears when the forge reports the named change
// merged. Editing the line out of the description is the only manual lift, and the forge keeps
// that edit in its history. Everything else fails closed: a line that cannot be parsed
// refuses, and a named change that cannot be read is could-not-check.
//
// HoldUntilGate is the one implementation every verb that readies or merges a change runs
// (`deskflip`, `deskpost ready`, `deskautolane merge`), and the board reports the same
// reason, so the advice and the gate cannot disagree.

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// HoldUntilCondition is the name of the gate condition.
const HoldUntilCondition = "hold-until"

var (
	// holdUntilLead is the Markdown a line may open with and still declare a hold: quote,
	// bullet, heading, ordered-list number and task box. unwrapEmphasis has already removed
	// emphasis and code delimiters.
	holdUntilLead = regexp.MustCompile(`^(?:[ \t]*(?:[>+*-]|#+|[0-9]+[.)]|\[[ xX]?\]))*[ \t]*`)
	// holdUntilLine recognises a line that DECLARES a hold, deliberately wider than the one
	// documented spelling. Its first group is the colon: a declaration without it is
	// unparsable, never prose. The spaced spelling counts only with the colon, so that a
	// sentence opening "Hold until ..." is not read as a declaration.
	holdUntilLine = regexp.MustCompile(`(?i)^(?:hold[-_]until\b[ \t]*(:?)|hold[ \t]+until[ \t]*(:))(.*)$`)
	// holdUntilRef is the whole accepted value: `#N`, optionally qualified by this repository.
	holdUntilRef = regexp.MustCompile(`^([\w.-]+(?:/[\w.-]+)+)?#([0-9]+)$`)
)

// parseHoldUntil returns the change numbers body holds itself on, or the first hold line that
// cannot be read. Fenced lines are read too: a hold is a block-direction marker, and a stray
// fence must not be able to hide one.
func parseHoldUntil(body, repo string) (numbers []int, unreadable string) {
	for _, raw := range strings.Split(body, "\n") {
		m := holdUntilLine.FindStringSubmatch(holdUntilLead.ReplaceAllString(unwrapEmphasis(raw), ""))
		if m == nil {
			continue
		}
		ref := holdUntilRef.FindStringSubmatch(strings.TrimSpace(m[3]))
		if m[1]+m[2] == "" || ref == nil || (ref[1] != "" && !strings.EqualFold(ref[1], repo)) {
			return nil, strings.TrimSpace(raw)
		}
		n, err := strconv.Atoi(ref[2])
		if err != nil || n <= 0 {
			return nil, strings.TrimSpace(raw)
		}
		numbers = append(numbers, n)
	}
	return numbers, ""
}

// KeepHoldUntil returns text with every hold line of the description before it that text doesn't have,
// readable or not. A description that is written again does not lift a hold.
func KeepHoldUntil(text, before string) string {
	for _, raw := range strings.Split(before, "\n") {
		if holdUntilLine.MatchString(holdUntilLead.ReplaceAllString(unwrapEmphasis(raw), "")) && !slices.Contains(strings.Split(text, "\n"), raw) {
			text = strings.TrimRight(text, "\n") + "\n\n" + raw + "\n"
		}
	}
	return text
}

// PullReader is the one forge read the hold-until condition needs; every Forge satisfies it.
type PullReader interface {
	GetPullRequest(repo ForgeRepo, number int) (*PullRequest, error)
}

// HoldUntilGate refuses while body holds a change of repo. pulls is read only when body
// declares a hold, and only for the changes it names.
//
// nil means no hold stands. A line that cannot be parsed is a refusal (exit 5). A named
// change that is not merged, or cannot be read, is could-not-check (exit 6).
func HoldUntilGate(body string, repo ForgeRepo, pulls PullReader) error {
	slug := repo.Slug()
	numbers, unreadable := parseHoldUntil(body, slug)
	if unreadable != "" {
		return Refused(fmt.Sprintf(
			"condition %s: the description line %.80q declares a hold that cannot be read. Write it as "+
				"`Hold-until: #<number>`, naming a pull request of %s, or remove the line.",
			HoldUntilCondition, unreadable, slug))
	}
	for _, n := range numbers {
		p, err := pulls.GetPullRequest(repo, n)
		if err != nil || p == nil {
			return Unverifiable(fmt.Sprintf(
				"condition %s: the description holds this change until #%d merges, and #%d could not be "+
					"read as a pull request of %s. An unread change never lifts a hold.",
				HoldUntilCondition, n, n, slug), err)
		}
		if !p.Merged && p.MergedAt == "" {
			return Unverifiable(fmt.Sprintf(
				"condition %s: the description holds this change until #%d merges, and #%d is %s, not merged. "+
					"The hold clears when the forge reports it merged; removing the line from the description "+
					"is the only manual lift.",
				HoldUntilCondition, n, n, strings.ToLower(p.State)), nil)
		}
	}
	return nil
}
