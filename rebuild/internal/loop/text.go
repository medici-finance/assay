package loop

import (
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/scan"
)

var breaks = strings.NewReplacer("\n", `\n`, "\t", `\t`, "\u2028", `\u2028`, "\u2029", `\u2029`)

// PlanField shows untrusted text on one line of a plan, with every invisible character spelt out.
func PlanField(s string) string { return breaks.Replace(scan.EscapeUntrusted([]byte(s))) }
