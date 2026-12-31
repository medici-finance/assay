package worker

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestNoTestRanIsNoPass(t *testing.T) {
	for _, c := range []struct {
		run, want, out string
		pass           bool
	}{
		{"go test -run X ./b", "exit == 0", "testing: warning: no tests to run\nPASS\nok  \ta/b\t0.004s [no tests to run]\n", false},
		{"go test -run X ./b", "exit == 0", "ok  \ta/b\t(cached) [no tests to run]\n", false},
		{"go test ./b", "exit == 0", "?   \ta/b\t[no test files]\n", false},
		{"go test -run X ./...", "exit == 0", "ok  \ta/b\t0.004s [no tests to run]\nok  \ta/c\t0.010s\n", true},
		{"go test -run X ./...", "exit == 0", "ok  \ta/b\t0.004s [no tests to run]\nok  \ta/c\t(cached)\n", true},
		{"go test -v -run X ./b", "exit == 0", "testing: warning: no tests to run\n--- PASS: TestX (0.00s)\nPASS\nok  \ta/b\t0.004s\n", true},
		// The second command ran nothing, and only the names can tell.
		{"go test -v -run X ./b && go test -v -run Y ./c", "exit == 0", "--- PASS: TestX (0.00s)\nok  \ta/b\t0.004s\nok  \ta/c\t0.004s [no tests to run]\n", false},
		// Even when that is what the check asks for: nothing was tested.
		{"go test -run X ./b", "output contains no tests to run", "ok  \ta/b\t0.004s [no tests to run]\n", false},
		{"make", "exit == 0", "all good\n", true},
	} {
		o := judge(ck("1", c.run, c.want), ran{stdout: []byte(c.out), output: []byte(c.out), complete: true}, "")
		if (o.result == fact.Pass) != c.pass || !c.pass && (o.result != fact.Unknown || !o.tells()) {
			t.Errorf("%q on %q: %+v", c.want, c.out, o)
		}
	}
}
