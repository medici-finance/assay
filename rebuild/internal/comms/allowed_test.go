package comms

import "testing"

func TestAllowed(t *testing.T) {
	for _, c := range []struct {
		fromCell, from, verb, toCell, to string
		want                             bool
	}{
		{"a", Coordinator, CrossVerbs[0], "b", Coordinator, true},
		{"a", Coordinator, "zz", "b", Coordinator, false},
		{"a", "worker-desk", CrossVerbs[0], "b", Coordinator, false},
		{"a", Coordinator, withinVerbs[0], "a", "worker-desk", true},
		{"a", Coordinator, withinVerbs[0], "a", Coordinator, false},
		{"a", Coordinator, withinVerbs[0], "a", "nobody", false},
		{"", Coordinator, withinVerbs[0], "", "worker-desk", false},
	} {
		if got := Allowed(SenderID{Cell: c.fromCell, Role: c.from}, c.verb, Lane{Cell: c.toCell, Role: c.to}); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
