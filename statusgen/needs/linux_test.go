package needs

import (
	"strings"
	"testing"
)

func TestLinuxOnly(t *testing.T) {
	for script, want := range map[string]string{
		`diff <(a) <(b)`:                            "<(...)",
		`x=$(comm -3 <(a) b)`:                       "<(...)",
		"x=`comm -3 <(a) b`":                        "<(...)",
		`cat < f > g; echo "<(a)"; (a) < f`:         "",
		`grep -qP '\d' f`:                           "grep -P",
		`grep --perl-regexp x f`:                    "grep -P",
		`grep -e -P f; grep -A3 P f; grep -- -P f`:  "",
		`date -d yesterday +%d`:                     "date -d",
		`date -u -d@0`:                              "date -d",
		`date --date=yesterday`:                     "date -d",
		`date -u +%Y-%m-%d; date -r 0; date -Idate`: "",
		`stat -c %a f`:                              "stat -c",
		`/usr/bin/stat --format=%s f`:               "stat -c",
		`stat -f %c f`:                              "",
		`readlink -f x`:                             "readlink -f",
		`readlink x; rm -f x`:                       "",
		`a | xargs -r rm -f`:                        "xargs -r",
		`a | xargs -0r -n 1 rm`:                     "xargs -r",
		`a | xargs --no-run-if-empty rm`:            "xargs -r",
		`a | xargs rm -r; a | xargs -I r b`:         "",
		`a | xargs readlink -f`:                     "readlink -f",
		`sort -V f`:                                 "sort -V",
		`sort -t V -k1,1n f`:                        "",
		`tac f`:                                     "tac",
		`echo tac; cat tac`:                         "",
		`mapfile -t a < f`:                          "mapfile",
		`readarray a < f`:                           "readarray",
		`sed -i s/a/b/ f`:                           "sed -i without a suffix",
		`sed -Ei s/a/b/ f`:                          "sed -i without a suffix",
		`sed --in-place s/a/b/ f`:                   "sed -i without a suffix",
		`sed -i.bak s/a/b/ f`:                       "",
		`sed -i '' s/a/b/ f; sed -n -e i f`:         "",
		`bash -c 'sort -V f'`:                       "sort -V",
		`! sort -V f && { tac g; }`:                 "sort -V, tac",
		`echo "sort -V f" # tac f`:                  "",
	} {
		var got []string
		for _, w := range LinuxOnly(script) {
			what, instead, _ := strings.Cut(w, " (")
			if got = append(got, what); instead == "" {
				t.Errorf("%s: %q does not say what to write instead", script, w)
			}
		}
		if s := strings.Join(got, ", "); s != want {
			t.Errorf("%s: %q, want %q", script, s, want)
		}
	}
}

func TestGoRun(t *testing.T) {
	for script, want := range map[string]bool{
		`go run ./cmd/tool --flag`:                   true,
		`cd statusgen && go run . --lint`:            true,
		`go run ./cmd/t | head -3`:                   true,
		`GOWORK=off go -C tools run ./x; echo $?`:    true,
		`! timeout 9 go run .`:                       true,
		`bash -c 'go run .'`:                         true,
		`x=$(go run .)`:                              true,
		`go test ./... -run X`:                       false,
		`go test -run run ./x; go build run`:         false,
		`grep -c "go run" docs/brief-rules.md`:       false,
		`echo go run; go build -o x . && ./x go run`: false,
	} {
		if got := GoRun(script); got != want {
			t.Errorf("%s: %v", script, got)
		}
	}
}
