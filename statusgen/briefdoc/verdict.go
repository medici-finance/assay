package briefdoc

import (
	"regexp"
	"strings"
)

// Verdict is a VERIFY verdict token read from a brief's ## Evidence section.
//
// The Evidence verdict is the single source of truth for a brief's held state
// (docs/verifyloop-evidence-verdict.md). This file is its one reader: the
// board's awaiting bucket (statusgen) and the verify planner (verifyloop) both
// call it, so the two cannot drift on what the last verdict is.
type Verdict string

const (
	VerdictNone    Verdict = ""
	VerdictPass    Verdict = "pass"
	VerdictFail    Verdict = "fail"
	VerdictBlocked Verdict = "blocked"
)

// PassFailVerdictRe matches a PASS or FAIL verdict marker anywhere in a line.
// The marker is written in many surface forms in practice — `**VERIFY: PASS**`,
// `**Non-implementer verifier run — VERIFY: PASS** · …`, `### … — VERIFY: FAIL
// (…)`, `VERIFY:FAIL` — so the emphasis and surrounding prose are not part of
// the test; the verdict token is.
var PassFailVerdictRe = regexp.MustCompile(`VERIFY:[ \t]*(PASS|FAIL)`)

// verdictTokenRe is PassFailVerdictRe plus BLOCKED. BLOCKED is a recorded
// non-verdict: it is held state for the planner, never a pass or a fail.
var verdictTokenRe = regexp.MustCompile(`VERIFY:[ \t]*(PASS|FAIL|BLOCKED)`)

// StrikethroughRe matches a struck-through span — a retracted or superseded
// record, never a live verdict.
var StrikethroughRe = regexp.MustCompile(`~~[^~]*~~`)

// WalkVerdictLines visits every Evidence line a verdict is read from, in
// order: fenced code blocks and blockquote lines are skipped (a marker inside
// them is a quotation), and struck-through spans are removed. tokens holds the
// line's verdict tokens in the order they appear (PASS, FAIL and BLOCKED).
func WalkVerdictLines(evidence string, visit func(line string, tokens []Verdict)) {
	inFence := false
	for _, line := range strings.Split(evidence, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || strings.HasPrefix(trimmed, ">") {
			continue
		}
		line = StrikethroughRe.ReplaceAllString(line, "")
		var tokens []Verdict
		for _, m := range verdictTokenRe.FindAllStringSubmatch(line, -1) {
			switch m[1] {
			case "PASS":
				tokens = append(tokens, VerdictPass)
			case "FAIL":
				tokens = append(tokens, VerdictFail)
			default:
				tokens = append(tokens, VerdictBlocked)
			}
		}
		visit(line, tokens)
	}
}

// LastPassFail is the last PASS or FAIL token on one line's tokens, or
// VerdictNone. A BLOCKED token never replaces a PASS or FAIL here.
func LastPassFail(tokens []Verdict) Verdict {
	v := VerdictNone
	for _, t := range tokens {
		if t == VerdictPass || t == VerdictFail {
			v = t
		}
	}
	return v
}

// LastVerdict returns the LAST verdict an Evidence section records: pass, fail,
// blocked, or none. Evidence accumulates, so the last writer wins: a brief that
// failed, was reworked and then passed reads pass. With blocked=false a
// BLOCKED token is ignored, which is the board's PASS/FAIL reading.
//
// KNOWN LIMIT: a verdict token embedded in ordinary prose ("no VERIFY: FAIL was
// observed") still reads as a verdict; the Evidence convention carries no
// structure that would tell the two apart.
func LastVerdict(evidence string, blocked bool) Verdict {
	v := VerdictNone
	WalkVerdictLines(evidence, func(_ string, tokens []Verdict) {
		if !blocked {
			if t := LastPassFail(tokens); t != VerdictNone {
				v = t
			}
			return
		}
		if len(tokens) > 0 {
			v = tokens[len(tokens)-1]
		}
	})
	return v
}

// WithoutSection returns content with every level-2 section titled exactly
// title removed, heading line included. Content without such a section is
// returned unchanged. A wake receipt hashes a brief through it so that the
// brief's own ## Evidence section — the record the receipt itself lands
// beside — is never one of the receipt's inputs.
func WithoutSection(content, title string) string {
	// Split off the final newline so a section that runs to the end of the file never takes it.
	body, nl := strings.CutSuffix(content, "\n")
	lines := strings.Split(body, "\n")
	for {
		start, end, ok := SectionBounds(lines, title, false)
		if !ok {
			out := strings.Join(lines, "\n")
			if nl {
				out += "\n"
			}
			return out
		}
		lines = append(lines[:start-1:start-1], lines[end:]...)
	}
}
