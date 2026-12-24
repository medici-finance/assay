package preflight

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// AlarmLabel goes on the issue that a red preflight raises.
const AlarmLabel = "help wanted"

// DedupeRefusalPrefix opens deskfile's refusal of a title that is filed already, the one refusal that means the alarm is up.
const DedupeRefusalPrefix = "refused: likely duplicate of #"

var (
	alarmTally   = regexp.MustCompile(`preflight role=([a-z][a-z0-9-]*) (RED|GREEN) ([0-9]+)/([0-9]+) checked-clean`)
	alarmVerdict = regexp.MustCompile(`· ([a-z][a-z0-9-]*)=([a-z-]+)`)
	alarmChecks  = []string{ColdMint, AppScopes, WriteTransport, CommitIdentity, Siblings, AmbientID}
	alarmStates  = []State{Clean, Failed, Unknown, NotApplicable}
)

func AlarmTitle(role, day string) string {
	return fmt.Sprintf("deskboot: red operating-envelope preflight (role %s, %s)", role, day)
}

// AlarmBody retells a red preflight for an issue that may be public. Of the output it repeats only the tally and the
// known check names and states, for a check's detail names local things.
func AlarmBody(role, output string) string {
	evidence := []string{"deskroster preflight --role " + role + " --root <boot root, withheld>",
		"(no preflight summary line was recognised in the roster output)"}
	if m := alarmTally.FindStringSubmatch(output); m != nil {
		evidence[1] = fmt.Sprintf("preflight role=%s %s %s/%s checked-clean", role, m[2], m[3], m[4])
	}
	withheld := 0
	for _, m := range alarmVerdict.FindAllStringSubmatch(output, -1) {
		line := m[1] + "=" + m[2]
		if !slices.Contains(alarmChecks, m[1]) || !slices.Contains(alarmStates, State(m[2])) {
			withheld++
		} else if !slices.Contains(evidence, line) {
			evidence = append(evidence, line)
		}
	}
	if withheld > 0 {
		evidence = append(evidence, fmt.Sprintf("(%d further verdict token(s) outside the known check vocabulary withheld)", withheld))
	}
	return fmt.Sprintf("deskboot's operating-envelope preflight came back RED for role `%[1]s` and the boot stopped "+
		"(could-not-run for the whole pass — nothing was claimed). A red envelope otherwise reaches no one "+
		"but the window it printed to, so deskboot files this one alarm, addressed to the desk, deduped by a "+
		"marker per role per day.\n\n"+
		"### Evidence\n\n"+
		"Check names and states only. Each check's detail and remediation name local specifics "+
		"(identities, credential-helper commands, paths) and are deliberately NOT published here.\n\n"+
		"```\n%[2]s\n```\n\n"+
		"Re-run `deskroster preflight --role %[1]s --verbose` in the booting checkout for each failing "+
		"check's detail and its remediation. Fix the envelope, then re-run deskboot for role `%[1]s`.\n",
		role, strings.Join(evidence, "\n"))
}
