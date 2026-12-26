package needs

import "testing"

func TestBlind(t *testing.T) {
	for script, want := range map[string]int{
		`grep -E "a|b" f`:                                 0,
		`grep -E "a\|b" f || echo none`:                   1,
		`! grep -qE 'x\|zzz' f`:                           1,
		`! grep -q 'x|zzz' f`:                             1,
		`grep "a\|b" f`:                                   1,
		`grep -e a -e b f`:                                0,
		`grep -c 'a[|]b' f && grep -E 'a[\|]b' f`:         0,
		`grep -E '[]|]x' f`:                               0,
		`grep -F 'a|b' f; fgrep 'a|b' f`:                  0,
		`grep -m 1 -e 'a|b' -f 'c|d' f`:                   1,
		`grep -f 'c|d' 'e|f'`:                             0,
		`grep --regexp='a|b' f`:                           1,
		`grep -A3 'a' 'x|y'`:                              0,
		`xargs grep 'a|b' < list`:                         1,
		`git grep -n 'a|b' -- src`:                        1,
		`git -C sub grep -E 'a|b'`:                        0,
		`bash -c "grep -q 'a|b' f"`:                       1,
		`echo $(grep 'a|b' f)`:                            1,
		`cat f | grep a | wc -l`:                          0,
		`echo "grep 'a|b' f"`:                             0,
		`go test -run 'A\|B' ./x`:                         1,
		`go test -run='A|B' ./x`:                          0,
		`grep -q x src/<name>.txt`:                        1,
		`! grep -q 'x|zzz' src/<name>.txt 2>/dev/null`:    2,
		`tool --issue <N> --pr <PR number>`:               2,
		`cat <in.txt >out.txt; cat <in.txt>out.txt`:       0,
		`wc -l < in.txt > out.txt; diff <(a) <(b)`:        0,
		"cat <<EOF > f\n<name>\nEOF":                      0,
		`grep -Eq "<script[^>]*src=" f # <later>`:         0,
		`statusgen --consumers --base origin/main`:        1,
		`tool --base=refs/remotes/origin/main`:            1,
		`tool --base $(git merge-base origin/main HEAD)`:  0,
		`tool --base "$BASE" --base 0123abc --since 1d`:   0,
		`git diff origin/main...HEAD -- src`:              1,
		`git log main..HEAD; git diff "origin/main..x"`:   2,
		`git diff HEAD~1..HEAD; git show origin/main:f`:   0,
		`cat ../main ../../main && go vet ./cmd/main/...`: 0,
	} {
		if got := Blind(script); len(got) != want {
			t.Errorf("%s: %q, want %d", script, got, want)
		}
	}
}
