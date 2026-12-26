package fact

import (
	"slices"
	"testing"
	"time"
)

func TestCells(t *testing.T) {
	for l, want := range map[string][]string{
		`| a \| b || c |`: {`a \| b`, "", "c"},
		"  | a | b":       {"a", "b"},
		"a | b |":         {"a", "b"},
		"|  | b |  ":      {"", "b"},
		`| a \`:           {`a \`},
		"|":               {},
		"":                {},
	} {
		if got := Cells(l); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", l, got, want)
		}
	}
	if l := "| a | b |"; l[CellsAt(l)[1][0]:CellsAt(l)[1][1]] != " b " {
		t.Error("a cell's place leaves out its spaces")
	}
	if !IsRow("  | a") || IsRow("a | b") {
		t.Error("a table line begins with a pipe")
	}
}

func TestHasWord(t *testing.T) {
	for text, want := range map[string]bool{"live": true, "a live, b": true, "alive": false, "lives": false, "alive live": true, "live_1": false, "2live": false, "LIVE": false, "": false} {
		if HasWord(text, "live") != want {
			t.Errorf("%q: not %v", text, want)
		}
	}
}

func TestAge(t *testing.T) {
	for d, want := range map[time.Duration]string{59 * time.Minute: "<1h", time.Hour: "1h", 47 * time.Hour: "47h", 48 * time.Hour: "2d", 71 * time.Hour: "2d"} {
		if got := Age(d); got != want {
			t.Errorf("%v: %s, want %s", d, got, want)
		}
	}
}
