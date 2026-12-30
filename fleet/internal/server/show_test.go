package server

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// The owner sees what a live worker says; an ended one can say nothing more.
func TestWhatAWorkerSaysIsOnTheBoard(t *testing.T) {
	f := setup(t, 1, "check", Config{OperatorToken: "op"})
	say := func(text string) int {
		code, _ := f.do(t.Context(), "POST", "/attempt/show", f.c.Token(1), strings.NewReader(text))
		return code
	}
	if c := say("check 1 of 2\npassword is sk-ant-api03-" + strings.Repeat("a", 90)); c != 200 {
		t.Fatal(c)
	}
	if c := say(strings.Repeat("x", 3*api.ShowLimit)); c == 200 {
		t.Error("too much was taken")
	}
	_, b := f.do(t.Context(), "GET", "/api/jobs/1", "op", nil)
	if !strings.Contains(b, "check 1 of 2") || strings.Contains(b, "aaaaaaaa") || strings.Count(b, "check 1 of 2") != 1 {
		t.Errorf("%s", b)
	}
	f.exec(`UPDATE attempts SET live=false, outcome='ok', ended_at=now()`)
	if c := say("late"); c != 410 {
		t.Error(c)
	}
}
