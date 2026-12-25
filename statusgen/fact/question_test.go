package fact

import "testing"

// What a reader is asked is the text, whatever else the check has. Of a command it is a remark.
func TestTheTextOfAQuestionIsInItsDigest(t *testing.T) {
	for class, counts := range map[string]bool{"model": true, "human": true, "ci": false, "host": false} {
		a := Check{ID: "1", Class: class, Run: "cat f", Expect: []Expect{{Kind: "exit", Value: "0"}}, Text: "is it clear?"}
		b := a
		b.Text = "is it there?"
		if (a.Asked() != b.Asked()) != counts || (a.Question().Text != "") != counts {
			t.Errorf("%s: %+v", class, a.Question())
		}
	}
}
