package main

import "testing"

func TestNoChecksRan(t *testing.T) {
	if cov, err := runChecks(nil, t.TempDir()); err == nil || err.Error() != "check list ran zero checks" || cov != "" {
		t.Errorf("%q, %v; want a refusal", cov, err)
	}
}
