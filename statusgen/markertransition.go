package main

import (
	"reflect"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/briefdoc"
)

// A new typed v2 approval is essential. A historical Command approval
// never selected a previously ambiguous span or replaced an entire cell.
const markerApproval = "CommandMarker"

// Keep execution policy here. Only briefdoc reads the Markdown spans.
func markerInsertion(old, next verifyRow) bool {
	return (old.Command == "" || old.ProseLed != "") && next.ProseLed == "" &&
		!isVacuousCommand(next.Command) &&
		briefdoc.OnlyCommandMarkerAdded(old.CommandCell, next.CommandCell, next.Command)
}

// Compare the authored line as well as the compiled cells. Even whitespace
// edits that disappear when the parser trims a cell are outside this approval.
func markerLine(table string, row verifyRow) string {
	for line := range strings.SplitSeq(table, "\n") {
		fields := briefdoc.SplitRowEscaped(line)
		if len(fields) > 0 && strings.TrimSpace(fields[0]) == row.ID && strings.Count(line, row.CommandCell) == 1 {
			return line
		}
	}
	return ""
}

// Preserve the entire row, including raw class tokens, extra columns and
// Env. Delivery drift disqualifies a command amendment except for the one
// ruled exception that markerDrill owns.
func markerContext(baseline, delivered, amended, delivery string, source, old, next verifyRow) bool {
	line := markerLine(delivered, old)
	if line == "" || strings.Replace(line, old.CommandCell, next.CommandCell, 1) != markerLine(amended, next) {
		return false
	}
	prior := plainCommandRowContext(baseline, source)
	if prior == nil || !slices.Equal(prior, plainCommandRowContext(delivered, old)) ||
		!slices.Equal(prior, plainCommandRowContext(amended, next)) {
		return false
	}
	if reflect.DeepEqual(source, old) {
		return true
	}
	return markerDrill.admits(delivery, source, old, next)
}
