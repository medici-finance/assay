package tick

import "testing"

func TestCheck(t *testing.T) {
	const ok = "tick role=the-desk outcome=ok swept=3 acted=1 filed=0 duration=5"
	for in, good := range map[string]bool{
		ok:                      true,
		"noise\n" + ok + "\n\n": true,
		ok + "\nafter":          false,
		"":                      false,
		" " + ok:                false,
		"tick role=the-desk outcome=noop swept=3 acted=0 filed=- duration=5":            true,
		"tick role=the-desk outcome=noop swept=- acted=0 filed=0 duration=5":            false,
		"tick role=the-desk outcome=ok swept=3 acted=0 filed=0 duration=5":              false,
		"tick role=the-desk outcome=refused swept=0 acted=0 filed=0 duration=0":         true,
		"tick role=the-desk outcome=refused swept=1 acted=0 filed=0 duration=0":         false,
		"tick role=the-desk outcome=could-not-check swept=- acted=0 filed=0 duration=0": true,
		"tick role=nobody outcome=ok swept=3 acted=1 filed=0 duration=5":                false,
	} {
		if why := Check(in); (why == nil) != good {
			t.Errorf("%q: %q", in, why)
		}
	}
}
