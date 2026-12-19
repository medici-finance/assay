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

// #9389 binds this exception to the reviewed command before and after the
// RustFS delivery. No other change of prose at delivery is transferable.
const drillDelivery = "5cd822baba9f3eb707c60c23a0b45a98d477f412"
const drillBrief = "docs/streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md"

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
// Env. Delivery drift normally disqualifies a command amendment. The one
// exception binds both historical cells for the ruled RustFS delivery.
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
	return delivery == drillDelivery && old.ID == "9" &&
		next.Command == "containers/postgres/kind-drill.sh" &&
		acceptanceSHA([]byte(source.CommandCell)) == "3ea7815fbb9f203e30974413ee947d1eba193691f353469eba2a7268c657565d" &&
		acceptanceSHA([]byte(old.CommandCell)) == "d4a984cb6df33422667a9ba24edf7512e482fe21e2f7f9ec265c69594ac6714b"
}
