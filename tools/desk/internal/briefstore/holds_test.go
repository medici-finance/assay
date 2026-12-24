package briefstore

import "testing"

func TestHoldReason(t *testing.T) {
	brief := func(front string) string { return "---\nbrief: a:b:c:01\n" + front + "---\n\n# One\n" }
	const plain = "holds:\n  - {id: A5, why: \"two\\nlines\"}\n"
	const card = "holds:\n  - {id: A6, why: shown, on-card: true}\n"
	for _, c := range []struct {
		name, front       string
		waiting, finished bool // held before the checks passed, and after
	}{
		{"none", "", false, false},
		{"empty list", "holds: []\n", false, false},
		{"lifted by itself", plain, true, true},
		{"ruled on by the card", card, false, true},
		{"on a card without a name", "holds:\n  - {why: x, on-card: true}\n", true, true},
		{"not a list", "holds: yes please\n", true, true},
		{"bad card word", "holds:\n  - {id: A, why: x, on-card: perhaps}\n", true, true},
	} {
		h := Holds(brief(c.front))
		if got := HoldReason(h, false) != ""; got != c.waiting {
			t.Errorf("%s: waiting %v", c.name, got)
		}
		if got := HoldReason(h, true) != ""; got != c.finished {
			t.Errorf("%s: finished %v", c.name, got)
		}
	}
}

func TestParseDecisions(t *testing.T) {
	for _, c := range []struct {
		out  string
		want int
		bad  bool
	}{
		{"{\"id\":\"a/01\",\"nextUp\":1}\n\n{\"id\":\"a/02\"}\n", 2, false},
		{"", 0, false},
		{"statusgen: hello\n", 0, true},
		{"{\"other\":1}\n", 0, true},
	} {
		if ds, err := parseDecisions([]byte(c.out)); len(ds) != c.want || (err != nil) != c.bad {
			t.Errorf("%q: %d, %v", c.out, len(ds), err)
		}
	}
}
