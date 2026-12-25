package cards

import "testing"

func TestTheCardSaysThatACheckWaits(t *testing.T) {
	a := Answer{ID: "1", Code: "check-waits", Why: "waits for a builder: a second file"}
	if a.word() != "**WAITS FOR A BUILDER**" || a.reason() != a.Why || counted([]Answer{a}) {
		t.Errorf("%s %s", a.word(), a.reason())
	}
}
