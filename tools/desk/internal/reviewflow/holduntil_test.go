package reviewflow

import "testing"

// A change that is already out of draft reads "awaiting human/merge" whenever no earlier
// arm claims it. A declared hold must win there too (#8391).

// regression: #8391
func TestReadyArmShowsHold(t *testing.T) {
	in := ClassifyInput{Ever: true, AtHead: true, Pending: 1}
	if a, _ := Classify(in, "reviewer"); a != ActReady {
		t.Fatalf("control action = %q, want READY — the fixture never reaches the arm", a)
	}
	in.DeclarationHold = "condition hold-until: pull 9 has not merged"
	if a, note := Classify(in, "reviewer"); a != ActBlocked {
		t.Errorf("held ready change = %q (%s), want BLOCKED", a, note)
	}
}
