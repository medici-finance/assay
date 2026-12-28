package main

import "testing"

// The checks read the lists that git and gofmt print, so a warning on stderr is no entry of one.
func TestRealOutputKeepsWarningsOut(t *testing.T) {
	for script, want := range map[string]string{
		"echo warning >&2; echo a.go":         "a.go\n",
		"echo warning >&2; echo a.go; exit 1": "a.go\nwarning\n",
	} {
		if out, _, ran := realOutput(t.TempDir(), "sh", "-c", script); !ran || string(out) != want {
			t.Errorf("%s: %q, %v", script, out, ran)
		}
	}
}
