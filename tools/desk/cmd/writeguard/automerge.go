package main

import (
	"regexp"
	"strings"
)

// automergeSetting is where the operator says what may be merged without a person
// (docs/what-merges-without-you.md). It is a repository variable on GitHub and a project variable on GitLab.
const automergeSetting = "AUTOMERGE_CATEGORIES"

// rosterSetting is the variable that says whose Apps review and merge. Whoever writes it decides whose
// approval counts. The roster file on a desk's own machine is another matter, and not judged here.
const rosterSetting = "ASSAY_TRUSTED_BOT_SLUGS"

var (
	automergeNamedRe  = regexp.MustCompile(`(?i)\b(` + automergeSetting + `|` + rosterSetting + `)\b`)
	gitlabVariableRe  = regexp.MustCompile(`\bglab\b[^|;&\n]*\bvariable\s+(set|create|update|delete|remove)\b`)
	gitlabVariablesRe = regexp.MustCompile(`\bprojects/[^\s"']+/variables\b`)
	fleetMergeModeRe  = regexp.MustCompile(`\bfleet\s+set\b[^|;&\n]*\bmerge_mode=`)
)

// automergeRefusal keeps the operator's answer out of every session's hands: a session that could give it
// would decide for itself which of its changes need no person.
// It looks at the call as a whole: judged one command at a time, a name that one of them hands to the next
// would pass.
func automergeRefusal(command string) (Verdict, bool) {
	command = strings.ReplaceAll(command, "\\\n", " ")
	api := variablesAPIRe.MatchString(command) || gitlabVariablesRe.MatchString(command)
	variable := repoVariableRe.MatchString(command) || gitlabVariableRe.MatchString(command) || api && apiWriteRe.MatchString(command)
	answers := variable && automergeNamedRe.MatchString(command)
	if !answers && !fleetMergeModeRe.MatchString(command) {
		return Verdict{}, false
	}
	return Verdict{Block: true, Reason: "writeguard: BLOCKED — only the operator says what may be merged without a person, and whose Apps review and merge (the variables " +
		automergeSetting + " and " + rosterSetting + ", or the fleet's merge_mode). Give the operator the command to run in their own terminal: docs/what-merges-without-you.md. " +
		"If this call only quotes such a command, write the text to a file with the file tool and pass the file (git commit -F, gh pr create --body-file)."}, true
}
