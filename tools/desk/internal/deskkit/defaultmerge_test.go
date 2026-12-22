package deskkit

import (
	"errors"
	"testing"
)

type defaultMergeForge struct {
	Forge
	def string
	err error
}

func (f defaultMergeForge) RepoDefaultBranch(ForgeRepo) (string, error) { return f.def, f.err }

// TestRequireDefaultMerge: a merge counts as a delivery only into the default
// branch; an unreported base or an unreadable default branch is could-not-check.
//
// regression: #8886
func TestRequireDefaultMerge(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	for _, tc := range []struct {
		name, base, def string
		err             error
		check           func(error) bool
	}{
		{"default branch", "main", "main", nil, func(e error) bool { return e == nil }},
		{"side branch", "stack/fixture-02", "main", nil, IsRefused},
		{"no base reported", "", "main", nil, IsUnverifiable},
		{"default unreadable", "main", "", errors.New("HTTP 502"), IsUnverifiable},
		{"default empty", "main", "", nil, IsUnverifiable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := RequireDefaultBranchMerge(defaultMergeForge{def: tc.def, err: tc.err}, repo,
				&PullRequest{Number: 7038, Merged: true, BaseRef: tc.base})
			if !tc.check(err) {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
	if !IsUnverifiable(RequireDefaultBranchMerge(defaultMergeForge{def: "main"}, repo, nil)) {
		t.Fatal("a nil change must be could-not-check")
	}
}
