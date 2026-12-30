package needs

import "testing"

func TestExit(t *testing.T) {
	for script, want := range map[string]struct {
		bare, label  string
		shown, hides bool
	}{
		`make x; echo rc=$?`:                       {"make x", "rc=", true, true},
		`make x ; echo "exit=$?"`:                  {"make x", "exit=", true, true},
		"make x\necho $?":                          {"make x", "", true, true},
		`cd a && make "x; y" > /dev/null; echo $?`: {`cd a && make "x; y" > /dev/null`, "", true, true},
		`echo $?`:                        {`echo $?`, "", false, true},
		`make x; echo done`:              {`make x; echo done`, "", false, true},
		`make x || true`:                 {`make x || true`, "", false, true},
		`make x; rm -rf "$D"`:            {`make x; rm -rf "$D"`, "", false, true},
		`make x && echo rc=$?`:           {`make x && echo rc=$?`, "", false, false},
		`make x; echo "rc=$? of $D"`:     {`make x; echo "rc=$? of $D"`, "", false, true},
		`sh -c 'make x; echo rc=$?'`:     {`sh -c 'make x; echo rc=$?'`, "", false, false},
		`(make x; echo rc=$?)`:           {`(make x; echo rc=$?)`, "", false, false},
		`make x || exit 1; echo ok`:      {`make x || exit 1; echo ok`, "", false, false},
		`if a; then exit 1; fi; echo ok`: {`if a; then exit 1; fi; echo ok`, "", false, false},
		`set -e; make x; echo ok`:        {`set -e; make x; echo ok`, "", false, false},
		`grep '; true' f`:                {`grep '; true' f`, "", false, false},
		`make x`:                         {`make x`, "", false, false},
	} {
		bare, label, shown := Shown(script)
		if bare != want.bare || label != want.label || shown != want.shown || Hides(script) != want.hides {
			t.Errorf("%s: %q %q %v, hides %v", script, bare, label, shown, Hides(script))
		}
	}
}

func TestSingle(t *testing.T) {
	for script, want := range map[string]bool{
		"grep -c a f": true, "cat f | grep a | wc -l": true, "grep -c a f || true": true, `sh -c "a; b"`: true,
		"grep -c a f; grep -c b f": false, "grep -c a f\ngrep -c b f": false, "test -f f && grep -c a f": false, "a || b": false,
	} {
		if Single(script) != want {
			t.Errorf("%s: %v", script, !want)
		}
	}
}
