package rules

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// TestMilestonesNeedTheNewestSchema: a reader of an older schema would not see that a brief waits for a
// milestone, so only the newest schema may say it.
func TestMilestonesNeedTheNewestSchema(t *testing.T) {
	for _, schema := range []string{"brief-v1", "brief-v2", "brief-v4"} {
		tr := clean()
		setMeta("alpha/01", "schema", schema, "requires-milestones", []any{"alpha:m-01@1"})(tr)
		refused := false
		for _, f := range tree.Run(tr, Table) {
			refused = refused || f.Rule == "brief-schema" && subject(f) == "alpha/01" && f.Key == "requires-milestones" && strings.Contains(f.Msg, "needs schema brief-v4")
		}
		if refused != (schema != "brief-v4") {
			t.Errorf("%s: refused %v", schema, refused)
		}
	}
}
