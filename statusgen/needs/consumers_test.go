package needs

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// regression: #9527
func TestConsumerCheck(t *testing.T) {
	for run, want := range map[string]bool{
		"statusgen --root . --consumers --brief desk-containers/26 --delivery abcdef0 --base 1122334": true,
		"\"$SG\" --consumers=true || exit 1":                                           true,
		"echo $(statusgen consumers)":                                                  true,
		"go run ./statusgen --consumers":                                               true,
		"statusgen --root . --consumers --brief graph-execution/41 --delivery aabbccd": true,
		"command /bin/statusgen consumers --brief desk-containers/26":                  true,
		"(o=$(mktemp) && statusgen --consumers > \"$o\" && grep ok \"$o\")":            true,
		"bash -c 'statusgen --consumers || exit 1'":                                    true,
		"echo '--consumers'":                                                           false,
		"printf '%s' 'statusgen consumers'":                                            false,
		"true # statusgen --consumers":                                                 false,
		"grep consumers report":                                                        false,
		// Tracked checks build the tool under other names.
		`(cd statusgen && go build -o /tmp/statusgen-fn22 .) && /tmp/statusgen-fn22 --root . --consumers --brief forge-neutral/22`:      true,
		`d=$(mktemp -d) && (cd statusgen && GOWORK=off go build -o "$d/sg" .) && "$d/sg" --root . --consumers --brief forge-neutral/55`: true,
		`"$d/sg" consumers`:                         true,
		"sg --consumers || exit 1":                  true,
		"/tmp/sg --root . consumers":                true,
		"cd statusgen && go run . consumers":        true,
		"go -C statusgen run . --root .. consumers": true,
		`args="--root . --consumers"; $SG $args`:    true,
		"go test ./x -args --consumers":             false,
		"go test ./x -run TestA consumers":          false,
		"$KUBECTL get consumers":                    false,
		"$KUBECTL -n x get consumers":               false,
		"ls consumers":                              false,
		"git grep -q -e --consumers -- docs":        false,
		"test -d consumers":                         false,
		"go test ./...":                             false,
	} {
		if got := ConsumerCheck(run); got != want {
			t.Errorf("%q: got %t want %t", run, got, want)
		}
	}
}

// Before the work a new test is missing, and then only some failures say so.
// regression: #9527
func TestMissedTest(t *testing.T) {
	exit := fact.Expect{Kind: "exit", Op: "==", Value: "0"}
	says := func(v string) fact.Expect { return fact.Expect{Kind: "stdout", Op: "contains", Value: v} }
	const old, added = "^TestOld$", "^TestNew$"
	for _, c := range []struct {
		run    string
		expect []fact.Expect
		empty  []string
		want   bool
	}{
		{"go test -v -run '^TestNew$' . > o 2>&1 && grep -F -e '--- PASS: TestNew' o", nil, []string{added}, true},
		{`f=$(mktemp); go test -v -run '^TestNew$' . > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestNew " "$f")" -eq 1`, nil, []string{added}, true},
		{"go test -v -run '^TestNew$' . | grep -F -- '--- PASS: TestNew '", nil, nil, true},
		{"go test -v -run New . | grep -c -- '--- PASS'", nil, []string{"New"}, true},
		{"bash -c \"go test -v -run TestNew . | grep -- '--- PASS: TestNew'\"", nil, []string{"TestNew"}, true},
		{"if ! go test -v -run TestNew . | grep -q -- '--- PASS: TestNew'; then exit 1; fi", nil, []string{"TestNew"}, true},
		{"go test -v -run '^TestNew$' .", []fact.Expect{exit, says("--- PASS: TestNew")}, []string{added}, true},
		{"go test -run TestNew . >/dev/null; test -f feature", []fact.Expect{exit}, []string{"TestNew"}, true},

		{"go test -run TestNew . && false", nil, []string{"TestNew"}, false},
		{"go test -v -run '^TestNew$' . | grep -F -e '--- PASS: TestOther '", nil, []string{added}, false},
		{"go test -v -run '^TestOld$' . | grep -- '--- PASS: TestOld' && go test -run '^TestNew$' . | grep '5 cases'", nil, []string{added}, false},
		{"go test -v -run '^TestOld$' . | grep -- '--- PASS: TestOld' && go test -run '^TestNew$' . | grep '5 cases'", nil, []string{old}, true},
		{"go test -v -run TestNew . | grep -v -e '--- PASS: TestNew'; false", nil, []string{"TestNew"}, false},
		{"! go test -v -run TestNew . | grep '5 cases'; ! grep -- '--- PASS: TestNew' o", nil, []string{"TestNew"}, false},
		{"grep -- '--- PASS: TestNew' o || true; false", nil, []string{"TestNew"}, false},
		{"echo '--- PASS: TestNew'; false", nil, []string{"TestNew"}, false},
		{"go test -run TestNew . | grep -q '5 cases'; test -f feature", nil, []string{"TestNew"}, false},
		{"go test -run TestNew . > out; test -s out", nil, []string{"TestNew"}, false},
		{`n=$(go test -run TestNew . | wc -l); test "$n" -gt 9`, nil, []string{"TestNew"}, false},
		{"go test -run TestNew . ; test -f feature", []fact.Expect{says("5 cases")}, []string{"TestNew"}, false},
	} {
		if got := MissedTest(fact.Check{Run: c.run, Expect: c.expect}, c.empty); got != c.want {
			t.Errorf("%q with nothing for %q: got %t want %t", c.run, c.empty, got, c.want)
		}
	}
}
