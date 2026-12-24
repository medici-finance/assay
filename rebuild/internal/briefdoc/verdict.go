package briefdoc

import (
	"regexp"
	"strings"
)

// Verdict is one VERIFY: token.
type Verdict string

const (
	VerdictNone    Verdict = ""
	VerdictPass    Verdict = "pass"
	VerdictFail    Verdict = "fail"
	VerdictBlocked Verdict = "blocked"
)

var (
	PassFailVerdictRe = regexp.MustCompile(`VERIFY:[ \t]*(PASS|FAIL)`)
	verdictTokenRe    = regexp.MustCompile(`VERIFY:[ \t]*(PASS|FAIL|BLOCKED)`)
	StrikethroughRe   = regexp.MustCompile(`~~[^~]*~~`)
)

func isFence(trimmed string) bool {
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

// WalkVerdictLines visits each evidence line outside fences and quotes, struck text removed.
func WalkVerdictLines(evidence string, visit func(line string, tokens []Verdict)) {
	inFence := false
	for line := range strings.SplitSeq(evidence, "\n") {
		trimmed := strings.TrimSpace(line)
		if isFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence || strings.HasPrefix(trimmed, ">") {
			continue
		}
		line = StrikethroughRe.ReplaceAllString(line, "")
		var tokens []Verdict
		for _, m := range verdictTokenRe.FindAllStringSubmatch(line, -1) {
			tokens = append(tokens, Verdict(strings.ToLower(m[1])))
		}
		visit(line, tokens)
	}
}

func LastPassFail(tokens []Verdict) Verdict {
	for i := len(tokens) - 1; i >= 0; i-- {
		if tokens[i] != VerdictBlocked {
			return tokens[i]
		}
	}
	return VerdictNone
}

// LastVerdict is the evidence's newest verdict; BLOCKED counts only when blocked is set.
func LastVerdict(evidence string, blocked bool) Verdict {
	v := VerdictNone
	WalkVerdictLines(evidence, func(_ string, tokens []Verdict) {
		if t := LastPassFail(tokens); !blocked && t != VerdictNone {
			v = t
		} else if blocked && len(tokens) > 0 {
			v = tokens[len(tokens)-1]
		}
	})
	return v
}
