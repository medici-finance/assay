package legacy

import (
	"reflect"
	"strings"
	"testing"
)

// TestChecksAlone: a page read for its checks alone asks the same as one read whole, however broken it
// is and whatever its evidence says of them.
func TestChecksAlone(t *testing.T) {
	const table = "| # | Command | Expect | Class |\n|---|---|---|---|\n| 1 | `go test ./x` | exit 0 | check |\n| 2 | `sh a.sh; echo $?` | 0 | check:ci +mutation |\n| 3 | look at it | it is right | gate:model |\n"
	const runs = "## Evidence\n\n### 2030-01-02 runner\n\n| # | Result | Output |\n|---|---|---|\n| 1 | PASS | exit 0 |\n| 2 | FAIL | 1 |\n| 9 | PASS | ok |\n\nVERIFY: FAIL\n"
	seen := map[int]bool{}
	for name, body := range map[string]string{
		"whole":                 "# A\n\n## Verify\n\n" + table + "\n" + runs,
		"no evidence":           "## Verify\n\n" + table,
		"evidence first":        runs + "\n## Verify\n\n" + table,
		"no verify":             runs,
		"nothing":               "",
		"open comment":          "## Verify\n\n" + table + "<!-- \n" + table + runs,
		"open fence":            "## Verify\n\n```\n" + table + runs,
		"fence around evidence": "## Verify\n\n" + table + "\n```\n" + runs + "```\n",
		"second verify":         "## Verify\n\n" + table + runs + "\n## Verify\n\n| Command | Expect |\n|---|---|\n| `true` | exit 0 |\n",
		"a row twice":           "## Verify\n\n" + table + "| 1 | `false` | exit 0 | check |\n\n" + runs,
		"a bare pipe":           "## Verify\n\n" + table + "| 4 | `a | b` | exit 0 | check |\n\n" + runs,
		"an unknown class":      "## Verify\n\n" + strings.Replace(table, "check:ci", "maybe", 1) + runs,
		"carriage returns":      strings.ReplaceAll("## Verify\n\n"+table+runs, "\n", "\r\n"),
		"cut":                   ("## Verify\n\n" + table)[:90],
	} {
		whole, _, _ := Facts(Input{ID: "x/1", Body: body, Status: "verified", Verified: "2030-01-02 runner"})
		if alone := Checks(body); !reflect.DeepEqual(alone, whole) {
			t.Errorf("%s: alone %+v, whole %+v", name, alone, whole)
		}
		seen[len(whole)] = true
	}
	if !seen[0] || !seen[3] || !seen[4] {
		t.Errorf("the pages do not differ: %v", seen)
	}
}
