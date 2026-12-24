package itemref

import "testing"

func TestParse(t *testing.T) {
	for in, want := range map[string]string{
		"a/b#7": "a/b#7", "https://github.com/a/b/issues/7": "a/b#7", "https://github.com/a/b/pull/7": "a/b!7",
		"a/b#0": "", "b#7": "", "a/b": "", "": "",
	} {
		got, err := Parse(in)
		if (err == nil) != (want != "") || err == nil && got.String() != want {
			t.Errorf("Parse(%q) = %v, %v", in, got, err)
		}
	}
}
