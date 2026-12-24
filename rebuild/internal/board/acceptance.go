package board

import "strings"

// acceptancePlan is the Verify and Evidence a closed brief is judged by: its own, or what its delivery fixed.
type acceptancePlan struct{ Verify, Evidence string }

const verificationTable = "Verification-Table:"

// acceptance resolves an immutable-delivery record; refusal is why it cannot be used.
func (v *View) acceptance(bf *BriefFile) (plan acceptancePlan, refusal string) {
	if len(markedLines(bf.Evidence, verificationTable)) > 0 {
		gap("Verification-Table delivery records")
	}
	switch {
	case strings.HasSuffix(bf.Path, coordinatorBrief) && (strings.Contains(bf.Evidence, "VERIFY: PASS") || strings.Contains(bf.Verify, "forgeread/refresh/gate.go")):
		gap("the coordinator adoption brief")
	case len(markedLines(bf.Evidence, "Acceptance-Transition:")) > 0:
		return plan, "protected table: acceptance transition requires immutable delivery provenance"
	case len(markedLines(bf.Evidence, "Re-Baseline:")) > 0:
		return plan, "protected table: a Re-Baseline line requires immutable delivery provenance"
	}
	return acceptancePlan{bf.Verify, bf.Evidence}, ""
}

const coordinatorBrief = "docs/streams/forge-neutral/brief-51-store-injected-mirror-read-through-coordinator-and-shared-refresh-gate-port.md"

// markedLines are the live lines that open with a marker, outside comments and code.
func markedLines(evidence, marker string) (out []string) {
	stripped, _ := stripComments(evidence)
	for line := range strings.SplitSeq(withoutCode(stripped), "\n") {
		if strings.HasPrefix(line, marker) {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}
