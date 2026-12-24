package decide

import "testing"

func TestAnswer(t *testing.T) {
	q := Must(Question{Answers: []string{"SEND", "HOLD"}, Default: "HOLD"})
	for reply, want := range map[string][2]string{
		"Reason: fine\nsend it": {"SEND", "send it"},
		"SEND or HOLD":          {"", "SEND or HOLD"},
		"nothing":               {"", "nothing"},
		"":                      {"", ""},
	} {
		if a, why := q.Answer(reply); a != want[0] || why != want[1] {
			t.Errorf("Answer(%q) = %q, %q", reply, a, why)
		}
	}
}

func TestMust(t *testing.T) {
	for _, q := range []Question{
		{Answers: []string{"a"}, Default: "b"},
		{Answers: []string{"hold", "merge"}, Default: "hold"},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Must(%v) took it", q.Answers)
				}
			}()
			Must(q)
		}()
	}
}
