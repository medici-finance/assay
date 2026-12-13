package loopengine

import (
	"maps"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

var fieldBreaks = strings.NewReplacer("\n", `\n`, "\t", `\t`, "\u2028", `\u2028`, "\u2029", `\u2029`)

// PlanField displays one value inside a plan line. UntrustEscape deliberately
// leaves layout intact, but only the plan template should add a line or column.
func PlanField(s string) string {
	return fieldBreaks.Replace(deskkit.UntrustEscape([]byte(s)))
}

// ForPlanText returns a display copy only for interpolating a prompt. Keep
// the original item for classification, dispatch, JSON and checkout checks.
// A structured block such as a Verify table already has its own row layout.
func (it Item) ForPlanText(blockKey string) (Item, bool) {
	id, path, sha := PlanField(it.ID), PlanField(it.BriefPath), PlanField(it.TargetSHA)
	changed := id != it.ID || path != it.BriefPath || sha != it.TargetSHA
	it.ID, it.BriefPath, it.TargetSHA = id, path, sha
	var payload map[string]string
	for key, value := range it.Payload {
		var display string
		if key == blockKey && blockKey != "" {
			display = deskkit.UntrustEscape([]byte(value))
			display = strings.ReplaceAll(strings.ReplaceAll(display, "\u2028", `\u2028`), "\u2029", `\u2029`)
		} else {
			display = PlanField(value)
		}
		if display != value {
			if payload == nil {
				payload = maps.Clone(it.Payload)
			}
			payload[key] = display
		}
	}
	if payload != nil {
		it.Payload = payload
	}
	return it, changed || payload != nil
}
