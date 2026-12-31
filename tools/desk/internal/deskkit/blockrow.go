package deskkit

import "strings"

// afterDisabled marks a block row written while the ledger still owed the row that says
// the kill switch was cleared. Guard finds that transition by looking at the last row
// alone, so without the mark a hook's block, on or just after an armed switch, would hide it.
const afterDisabled = " after=disabled"

// LogBlock records a hook's refusal: one row with result "refused", which no write budget
// counts. detail names the rule and holds nothing of the call.
func LogBlock(tool, detail string) error {
	if lastResultWas(ResultDisabled) {
		detail += afterDisabled
	}
	return Log(Entry{Tool: tool, Verb: "block", ArgsDigest: ArgsDigest(nil), Result: ResultRefused, Detail: detail})
}

// blockAfterDisabled reports whether e is a block that followed a "disabled" row with
// nothing but blocks between.
func blockAfterDisabled(e Entry) bool {
	return e.Verb == "block" && e.Result == ResultRefused && strings.HasSuffix(e.Detail, afterDisabled)
}
