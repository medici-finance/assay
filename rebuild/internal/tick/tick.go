// Package tick is the grammar of the summary line a desk prints at the end of a scheduled pass.
package tick

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	roles    = "the-desk|intake-desk|worker-desk|review-desk|pr-review-desk|verify-desk"
	outcomes = "ok|noop|refused|could-not-check"
	count    = `([0-9]+|-)`

	Grammar = "^tick role=(" + roles + ") outcome=(" + outcomes + ") swept=" + count + " acted=" + count + " filed=" + count + " duration=[0-9]+$"
)

var reLine = regexp.MustCompile(Grammar)

// Check validates the last non-blank line of a pass's output. The result is what is wrong, one line each, or nil.
func Check(output string) []string {
	output = strings.TrimRight(output, "\n")
	if output == "" {
		return []string{"empty input — no summary line, so the pass did not complete"}
	}
	last := ""
	for line := range strings.SplitSeq(output, "\n") {
		if strings.TrimSpace(line) != "" {
			last = line
		}
	}
	return Validate(last)
}

func Validate(line string) []string {
	if strings.Contains(line, "\t") {
		return []string{"the line contains a tab; fields are single-space separated"}
	}
	if strings.ContainsAny(line, "\r\n") {
		return []string{"the line contains a line break; the summary is ONE line"}
	}
	m := reLine.FindStringSubmatch(line)
	if m == nil {
		return []string{"does not match the published grammar: " + line,
			"  expected: tick role=<role> outcome=<outcome> swept=<n|-> acted=<n|-> filed=<n|-> duration=<s>",
			"  roles:    " + strings.ReplaceAll(roles, "|", " "), "  outcomes: " + strings.ReplaceAll(outcomes, "|", " ")}
	}
	outcome, swept, acted, why := m[2], m[3], m[4], ""
	switch {
	case outcome == "could-not-check" && swept != "-":
		why = "requires swept=- (the sweep did not complete, so its count is unknown); got swept=" + swept
	case outcome == "noop" && swept == "-":
		why = "requires a numeric swept (a blind pass is could-not-check, never noop); got swept=-"
	case outcome == "noop" && acted != "0":
		why = "requires acted=0 (a pass that acted is ok); got acted=" + acted
	case outcome == "ok" && swept == "-":
		why = "requires a numeric swept; got swept=-"
	case outcome == "ok" && (acted == "-" || acted == "0"):
		why = "requires acted >= 1 (a pass that acted on nothing is noop); got acted=" + acted
	case outcome == "refused" && (swept != "0" || acted != "0"):
		why = fmt.Sprintf("requires swept=0 and acted=0 (the pass declined before sweeping); got swept=%s acted=%s", swept, acted)
	default:
		return nil
	}
	return []string{"outcome=" + outcome + " " + why}
}
