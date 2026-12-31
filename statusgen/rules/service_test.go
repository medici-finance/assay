package rules

import (
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A check of the test database asks for its address, by its own name. Another service has a name of
// the check's choice, or none.
func TestAKnownServiceSaysWhereItIs(t *testing.T) {
	for env, ok := range map[string]bool{
		"service:disposable-postgres":                                              false,
		"service:disposable-postgres:ASSAY_TEST_OTHER_DSN":                         false,
		"service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN":                      true,
		"service:disposable-postgres:ASSAY_TEST_OTHER_DSN,ASSAY_TEST_POSTGRES_DSN": true,
		"service:orders-staging":                                                   true,
		"service:orders-staging:ASSAY_TEST_OTHER_DSN":                              true,
	} {
		for _, rule := range []string{"check-address", "check-address-new"} { // the second stops a change
			tr := clean()
			tr.Base = clean()
			check(fact.Check{ID: "c2", Class: "service", Env: env, Run: "x", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}})(tr)
			fs := tree.Run(tr, Table)
			if got := !slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Rule == rule && f.Key == "c2" }); got != ok {
				t.Errorf("%s, %s: allowed %v, want %v: %v", env, rule, got, ok, fs)
			}
		}
	}
}
