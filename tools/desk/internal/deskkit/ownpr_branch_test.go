package deskkit

import (
	"reflect"
	"testing"
)

// regression: #5753 (the done-branch landing gate's branch-population read)
func TestSameRepoChangesOnBranch(t *testing.T) {
	const br = "verify-desk/example-04-evidence-20261106"
	same := ChangeRef{Number: 1, State: "MERGED", HeadRef: br, CrossRepo: CrossRepoSame}
	unknown := ChangeRef{Number: 2, State: "CLOSED", HeadRef: br}
	fork := ChangeRef{Number: 3, State: "MERGED", HeadRef: br, CrossRepo: CrossRepoFork}
	other := ChangeRef{Number: 4, State: "MERGED", HeadRef: br + "-1200", CrossRepo: CrossRepoSame}
	upper := ChangeRef{Number: 5, State: "MERGED", HeadRef: "Verify-desk/example-04-evidence-20261106", CrossRepo: CrossRepoSame}
	noRef := ChangeRef{Number: 6, State: "MERGED", CrossRepo: CrossRepoSame}
	all := []ChangeRef{same, unknown, fork, other, upper, noRef}

	cases := []struct {
		name   string
		branch string
		want   []ChangeRef
	}{
		{"same-repo and unknown-origin changes on the name, in order", br, []ChangeRef{same, unknown}},
		{"a longer name is another branch", br + "-1200", []ChangeRef{other}},
		{"an empty name matches nothing, not the change with no head ref", "", nil},
		{"no change on the name", "verify-desk/none", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SameRepoChangesOnBranch(all, tc.branch); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SameRepoChangesOnBranch(%q) = %+v, want %+v", tc.branch, got, tc.want)
			}
		})
	}
}
