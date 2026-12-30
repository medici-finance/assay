package deskkit

import (
	"encoding/json"
	"testing"
)

// TestGraphicText: text without such characters is not touched, and each of them shows.
func TestGraphicText(t *testing.T) {
	for in, want := range map[string]string{
		`/cells/é a/"b"\c \n`:    `/cells/é a/"b"\c \n`,
		"a\x1b[2Kb\r\nc\td\x7f":  `a\x1b[2Kb\r\nc\td\x7f`,
		"a\u009bb\u202ec\u2028d": `a\u009bb\u202ec\u2028d`,
		"a\x9bb":                 `a\x9bb`,
	} {
		if got := GraphicText(in); got != want {
			t.Errorf("%q\n got %s\nwant %s", in, got, want)
		}
	}
}

// TestGraphicJSON: nothing in the document acts on a terminal, and it says the same.
func TestGraphicJSON(t *testing.T) {
	const name = "é \"q\" \\ \x1b[2K\r\x7f\u009b2K\u202egnp\u2028\U000e0041\U0001f600"
	in, err := json.MarshalIndent(map[string]string{name: name}, "", "\t")
	if err != nil {
		t.Fatal(err)
	}
	got := GraphicJSON(in)
	want := "{\n\t" + `"é \"q\" \\ \u001b[2K\r\u007f\u009b2K\u202egnp\u2028\udb40\udc41😀": "é \"q\" \\ \u001b[2K\r\u007f\u009b2K\u202egnp\u2028\udb40\udc41😀"` + "\n}"
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	var back map[string]string
	if err := json.Unmarshal(got, &back); err != nil || back[name] != name {
		t.Errorf("read back %q, %v", back, err)
	}
}
