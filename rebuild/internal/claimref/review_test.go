package claimref

import "testing"

func TestIsSecurityKey(t *testing.T) {
	for key, want := range map[string]bool{
		"assay--pr-7--security": true, "assay--pr-7--SECURITY--b": true, "assay--pr-7": false,
		"assay--pr-7--correctness": false, "assay--pr-77--security": false, "security--pr-7": false,
	} {
		if got := IsSecurityKey(key, 7); got != want {
			t.Errorf("%s: got %v", key, got)
		}
	}
}
