package briefdoc

import "testing"

func TestVerifyCommandSubscriptChains(t *testing.T) {
	for _, cell := range []string{
		`python3 -c "print(d['a']['b'])"`,
		`python3 -c "print(x[0][1])"`,
		`python3 -c "print(d['a'][0]['b'])"`,
	} {
		if got := VerifyCommand(cell); got != cell {
			t.Errorf("VerifyCommand(%q) = %q, want unchanged", cell, got)
		}
	}
	for _, cell := range []string{
		`see [text](url)`,
		`see [text][ref]`,
		`x[0][1](url)`,
		`x[0][1] [text](url)`,
		`x[0][ref]`,
		`see ['a'][ref]`,
	} {
		if got := VerifyCommand(cell); got != "" {
			t.Errorf("VerifyCommand(%q) = %q, want refused", cell, got)
		}
	}
}
