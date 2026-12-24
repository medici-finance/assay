package claim

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestNoDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	c := Claim{Item: "x", Owner: "me"}
	for name, f := range map[string]func(Dir) error{
		"Acquire":         func(d Dir) error { _, err := d.Acquire(c); return err },
		"IsStale":         func(d Dir) error { _, err := d.IsStale("x"); return err },
		"Release":         func(d Dir) error { return d.Release("x") },
		"ReleaseMatching": func(d Dir) error { _, err := d.ReleaseMatching(c); return err },
		"List":            func(d Dir) error { _, err := d.List(); return err },
	} {
		if err := f(Dir{}); err == nil || !strings.Contains(err.Error(), "claim: "+name+" needs a ClaimsDir") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if left, _ := os.ReadDir("."); len(left) > 0 {
		t.Errorf("wrote %v", left)
	}
}

func TestStaleAfterIsTheDefault(t *testing.T) {
	d := Dir{Path: t.TempDir()}
	if _, err := d.Acquire(Claim{Item: "x", Owner: "me"}); err != nil {
		t.Fatal(err)
	}
	for age, want := range map[time.Duration]bool{time.Hour: false, StaleAfter + time.Minute: true} {
		at := time.Now().Add(-age)
		if err := os.Chtimes(d.File("x"), at, at); err != nil {
			t.Fatal(err)
		}
		if got, err := d.IsStale("x"); got != want || err != nil {
			t.Errorf("%s old: %v, %v", age, got, err)
		}
	}
}
