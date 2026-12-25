package worker

import "testing"

func TestNoTestRanIsNoPass(t *testing.T) {
	for _, c := range []struct {
		expect, out string
		pass        bool
	}{
		{"exit 0", "testing: warning: no tests to run\nPASS\nok  \ta/b\t0.004s [no tests to run]\n", false},
		{"", "ok  \ta/b\t(cached) [no tests to run]\n", false},
		{"exit 0", "ok  \ta/b\t0.004s [no tests to run]\nok  \ta/c\t0.010s\n", true},
		{"exit 0", "ok  \ta/b\t0.004s [no tests to run]\nok  \ta/c\t(cached)\n", true},
		{"exit 0", "testing: warning: no tests to run\n--- PASS: TestX (0.00s)\nPASS\nok  \ta/b\t0.004s\n", true},
		{"output contains `no tests to run`", "ok  \ta/b\t0.004s [no tests to run]\n", true},
		{"exit 0", "all good\n", true},
	} {
		if why := parseExpect(c.expect).judge(0, []byte(c.out), true); (why == "") != c.pass {
			t.Errorf("%q on %q: %q", c.expect, c.out, why)
		}
	}
}
