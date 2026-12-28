package needs

import "testing"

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
		"go test ./...":                                                                false,
	} {
		if got := ConsumerCheck(run); got != want {
			t.Errorf("%q: got %t want %t", run, got, want)
		}
	}
}
