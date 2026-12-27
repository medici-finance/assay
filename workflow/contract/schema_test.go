package contract

import (
	"slices"
	"sort"
	"strings"
	"testing"
)

func assertValidatorCoversKeywords(t *testing.T, schema *schemaNode) {
	t.Helper()
	var unknown []string
	var walk func(node any)
	walk = func(node any) {
		m, ok := node.(map[string]any)
		if !ok {
			return
		}
		for k, v := range m {
			// Under `properties` and `risk.properties`, the keys are field NAMES,
			// not schema keywords — recurse into their subschemas but do not treat
			// the field name as a keyword.
			if k == "properties" {
				if props, ok := v.(map[string]any); ok {
					for _, sub := range props {
						walk(sub)
					}
				}
				continue
			}
			if !schemaKeywords[k] {
				unknown = append(unknown, k)
			}
			walk(v)
		}
	}
	walk(schema.raw)
	if len(unknown) > 0 {
		sort.Strings(unknown)
		t.Fatalf("committed schema uses keyword(s) the validator does not implement: %v — implement them in schema.go or the contract is under-enforced", slices.Compact(unknown))
	}
}

// A keyword in schemaKeywords that validateNode does not apply would pass every coverage test.
func TestValidatorMinimumIsEnforced(t *testing.T) {
	node := map[string]any{"type": "integer", "minimum": 1}
	if v := validateNode(node, 0, "version"); len(v) == 0 {
		t.Fatal("minimum is in schemaKeywords but validateNode did not reject a value below it — the keyword is declared and inert")
	}
	if v := validateNode(node, 1, "version"); len(v) != 0 {
		t.Fatalf("minimum rejected a value at the bound: %v", v)
	}
}

func anyContains(lines []string, want string) bool {
	return slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, want) })
}
