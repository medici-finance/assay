package evaluation

import "testing"

// regression: #9527
func TestFailFirstProofMatrix(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  BaseObservation
		want string
	}{
		{"desk-containers/26 missing harness", BaseUnavailable, "unproven"},
		{"desk-containers/26 evaluated wrong database", BaseMismatch, "red"},
		{"desktools-v2/63 pinned commit unavailable", BaseUnavailable, "unproven"},
		{"forge-neutral/48 missing cache", BaseUnavailable, "unproven"},
		{"forge-neutral/48 prior pass", BaseMatch, "green"},
		{"iso-9001/08 empty selection", BaseUnavailable, "unproven"},
		{"iso-9001/08 required named test absent", BaseRequiredAbsent, "absent"},
		{"graph-execution/41 row 3 preservation", BaseMatch, "green"},
		{"graph-execution/41 row 6 ancestry refusal", BaseUnavailable, "unproven"},
		{"not selected", BaseSkipped, "not-selected"},
		{"unknown", BaseObservation(255), "unproven"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := BaseProofState(tc.got); got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
	// An unrelated typed mismatch can use the very same exit as a refusal.
	if !HoldLegacyFailure(2, false, false) || BaseProofState(BaseMismatch) != "red" {
		t.Fatal("exit 2 confused with an evaluated assertion")
	}
	for _, tc := range []struct {
		exit                    int
		consumer, control, hold bool
	}{
		{1, false, false, false}, {1, true, false, true}, {2, true, false, true}, {42, true, true, false}, {1, true, true, true}, {42, true, false, true}, {127, false, false, true}, {-1, false, false, true}, {0, false, false, false}, {0, true, false, true},
	} {
		if got := HoldLegacyFailure(tc.exit, tc.consumer, tc.control); got != tc.hold {
			t.Errorf("%+v: hold=%v", tc, got)
		}
	}
}
