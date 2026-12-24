package change

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

// A choice the desk made itself is declared in one section of the pull request's body, and by a label.
const (
	DecidedHeading   = "## Desk-decided"
	DecidedMarker    = "<!-- desk-r3-decision v1 -->"
	DecidedCondition = "desk-decided"
)

var DecidedLabel = forge.LabelSpec{Name: "desk-decided", Color: "5319e7",
	Description: "A desk took a reversible default here — see the item's Desk-decided block"}

type Decision struct{ Decision, Alternative, Cost string }

var (
	decisionStart = regexp.MustCompile(`(?m)^[ \t]*(\d+)\.[ \t]*decision:[ \t]*(.*)$`)
	alternative   = regexp.MustCompile(`(?im)^[ \t]*alternative:[ \t]*(.*)$`)
	cost          = regexp.MustCompile(`(?im)^[ \t]*cost:[ \t]*(.*)$`)
	anyHeading    = regexp.MustCompile(`^#{1,6}[ \t]`)
	anyFence      = regexp.MustCompile("^[ \t]*(```|~~~)")
	undeclared    = regexp.MustCompile(`(?im)^[ \t]*Undeclared-desk-decision:[ \t]*(.*?)[ \t\r]*$`)
	declaredNone  = regexp.MustCompile(`(?i)^none(?:[ \t]+(?:found|observed|identified))?(?:[ \t]*(?:[.,;:(…—–]|-[ \t]).*)?$`)
)

func ParseDecisions(text string) (out []Decision, err error) {
	starts := decisionStart.FindAllStringSubmatchIndex(text, -1)
	if len(starts) == 0 {
		return nil, errors.New("no numbered decision items found — each item starts `N. decision: <text>` " +
			"(an empty --decided file is refused, not treated as \"no decision\")")
	}
	for i, at := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		item := text[at[0]:end]
		field := func(re *regexp.Regexp) string {
			if m := re.FindStringSubmatch(item); m != nil {
				return strings.TrimSpace(m[1])
			}
			return ""
		}
		d := Decision{strings.TrimSpace(text[at[4]:at[5]]), field(alternative), field(cost)}
		var missing []string
		for _, f := range [][2]string{{"decision", d.Decision}, {"alternative", d.Alternative}, {"cost", d.Cost}} {
			if f[1] == "" {
				missing = append(missing, f[0])
			}
		}
		if len(missing) > 0 {
			return nil, fmt.Errorf("item %s is missing field(s): %s — every item needs decision:, "+
				"alternative: and cost:", text[at[2]:at[3]], strings.Join(missing, ", "))
		}
		out = append(out, d)
	}
	return out, nil
}

func decidedSection(body string) (start, end int, found bool) {
	pos, fenced := 0, false
	for line := range strings.SplitAfterSeq(body, "\n") {
		text := strings.TrimRight(line, "\n\r")
		switch {
		case anyFence.MatchString(text):
			fenced = !fenced
		case fenced:
		case !found && strings.TrimSpace(text) == DecidedHeading:
			start, found = pos, true
		case found && anyHeading.MatchString(text):
			return start, pos, true
		}
		pos += len(line)
	}
	return start, len(body), found
}

func HasDecisions(body string) bool {
	_, _, found := decidedSection(body)
	return found
}

// WithDecisions writes the section in place of the one the body has, or at its end.
func WithDecisions(body string, ds []Decision) string {
	block := DecidedHeading + "\n" + DecidedMarker + "\n\n"
	for i, d := range ds {
		block += fmt.Sprintf("%d. decision: %s\n   alternative: %s\n   cost: %s\n", i+1, d.Decision, d.Alternative, d.Cost)
	}
	before, after := body, ""
	if start, end, found := decidedSection(body); found {
		before, after = body[:start], body[end:]
	}
	if before = strings.TrimRight(before, "\n"); before != "" {
		before += "\n\n"
	}
	if after != "" && !strings.HasPrefix(after, "\n") {
		after = "\n" + after
	}
	return before + block + after
}

// decisionsIn checks the section that a body has.
func decisionsIn(body string) (found bool, err error) {
	start, end, found := decidedSection(body)
	if !found {
		return false, nil
	}
	_, rest, _ := strings.Cut(body[start:end], "\n")
	_, list, marked := strings.Cut(rest, DecidedMarker)
	if !marked {
		return true, fmt.Errorf("%s section is missing the %s marker", DecidedHeading, DecidedMarker)
	}
	if _, err := ParseDecisions(list); err != nil {
		return true, fmt.Errorf("%s section is malformed: %w", DecidedHeading, err)
	}
	return true, nil
}

// DecidedRefusal says why undeclared or badly declared decisions keep a pull request from being flipped ready, or "".
func DecidedRefusal(pr int, labels []string, body string, reviews []forge.Review, reviewer, head string) string {
	const rerun = "`deskpr edit --body-file <the PR's current body> --decided F`"
	labelled := false
	for _, l := range labels {
		labelled = labelled || strings.EqualFold(l, DecidedLabel.Name)
	}
	present, err := decisionsIn(body)
	prefix, detail := fmt.Sprintf("condition %s: PR #%d", DecidedCondition, pr), ""
	switch {
	case err != nil:
		return fmt.Sprintf("%s's `%s` section does not parse: %v — fix the block (%s) before the flip.", prefix, DecidedHeading, err, rerun)
	case labelled && !present:
		detail = fmt.Sprintf("carries the %s label but its body has no `%s` section", DecidedLabel.Name, DecidedHeading)
	case present && !labelled:
		detail = fmt.Sprintf("body carries a `%s` section but not the %s label", DecidedHeading, DecidedLabel.Name)
	}
	if detail != "" {
		return fmt.Sprintf("%s %s — the label and the block must agree. Re-run %s (it applies both together), or drop whichever one is stale.",
			prefix, detail, rerun)
	}
	for _, lane := range []string{"correctness", "security"} {
		if line := standingUndeclared(reviews, reviewer, head, lane == "security"); line != "" {
			return fmt.Sprintf("condition %s: %s's %s review at head %s names an undeclared desk decision: %q — declare it "+
				"(%s), then a fresh %s verdict at this head that omits the line clears it.",
				DecidedCondition, reviewer, lane, head[:min(8, len(head))], line, rerun, lane)
		}
	}
	return ""
}

// standingUndeclared is the first such line of the lane's last verdict at head, or "".
func standingUndeclared(reviews []forge.Review, reviewer, head string, security bool) (standing string) {
	for _, r := range reviews {
		if !forge.SameActor(r.Author.Login, reviewer) || r.CommitID != head ||
			(forge.SecurityPassed(r.Body) || forge.SecurityFailed(r.Body)) != security {
			continue
		}
		line := ""
		for _, v := range forge.MarkValues(r.Body, undeclared, false) {
			if v == "" {
				v = "(empty value)"
			}
			if line == "" && !declaredNone.MatchString(v) {
				line = v
			}
		}
		if line != "" || security || r.State == "APPROVED" || r.State == "CHANGES_REQUESTED" {
			standing = line
		}
	}
	return standing
}
