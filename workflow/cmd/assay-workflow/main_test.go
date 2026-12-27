package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, c := range []struct {
		args string
		code int
		out  string
	}{
		{"patterns --lint --root ../../..", 0, " 0 checked-failed, 0 could-not-check"},
		{"patterns --lint --root testdata", 2, "could-not-check"},
		{"runtime-resource --lint", 2, "--adapters is required"},
		{"instance validate", 2, "--file is required"},
		{"rules", 0, "| `pattern-human-floor-output` |"},
		{"rules pattern", 2, "unexpected argument"},
		{"paterns --lint", 2, "there is no command"},
		{"", 2, "usage"},
		{"help", 0, "usage"},
	} {
		var out bytes.Buffer
		if code := run(strings.Fields(c.args), &out, &out); code != c.code || !strings.Contains(out.String(), c.out) {
			t.Errorf("%q: exit %d, printed %q", c.args, code, out.String())
		}
	}
}
