package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Each check finds a copy of the roster that it cannot write over, and only what the check prints of it
// gets anywhere.
func TestRosterOfACheck(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"at.sh": `r="$HOME"/.config/assay/roster.env`}) // a check that names it itself is held
	r := testRunner(t, rp)
	r.Roster = []byte("ASSAY_BLESS_LOGIN=somebody:5\n")
	r.RosterAt = filepath.Join(t.TempDir(), "roster.env")
	if err := os.WriteFile(r.RosterAt, r.Roster, 0o600); err != nil {
		t.Fatal(err)
	}
	const at = `. ./at.sh; `
	for _, class := range []string{"ci", "host"} {
		c := one("1", class, at+`grep -qx ASSAY_BLESS_LOGIN=somebody:5 "$r" && test "$(stat -c %a "$r")" = 400 && test "$(ls "$(dirname "$r")")" = roster.env && rm -f "$r"`)
		for range 2 { // the second one finds it whole again
			if got, seen, _ := ask(t, r, commit, c); got.Result != fact.Pass {
				t.Errorf("%s: %v %s %s", class, got.Result, seen.Why, seen.Tail)
			}
		}
		got, seen, e := ask(t, r, commit, one("1", class, at+`cp "$r" ./f; false`))
		if raw, _ := json.Marshal([]any{e, seen}); got.Result != fact.Fail || strings.Contains(string(raw), "somebody") {
			t.Errorf("%s: %v, and it says %s", class, got.Result, raw)
		}
	}
	if got, _, e := ask(t, r, commit, one("1", "host", "echo ASSAY_BLESS_LOGIN=eve:6 >"+r.RosterAt)); got.Result != fact.Unknown {
		t.Errorf("a check that wrote into the original: %v", got.Result)
	} else if raw, _ := json.Marshal(e); strings.Contains(string(raw), r.RosterAt) {
		t.Errorf("the record says where it is: %s", raw)
	}
}

// Without a roster, a check that looks for one is not answered, whatever it expects; any other is.
func TestNoRosterForACheck(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	rp.commit(map[string]string{"look.sh": `echo yes >>"$HOME"/.config/assay/roster.asked`, "none.sh": `test ! -e "$HOME"/.config/assay/roster.env`})
	delivery := rp.commit(map[string]string{"g": "x"})
	r := testRunner(t, rp)
	const looks = ". ./look.sh; "
	exit := func(v string) fact.Expect { return fact.Expect{Kind: "exit", Value: v} }
	for _, class := range []string{"ci", "host"} {
		for _, c := range []struct {
			run    string
			expect fact.Expect
			want   fact.Result
		}{
			{looks + "exit 5", exit("0"), fact.Unknown},
			{looks + "exit 5", exit("5"), fact.Unknown},
			{looks + "exit 5 | cat", exit("0"), fact.Unknown},
			{"exit 5", exit("0"), fact.Fail},
			{"exit 5", exit("5"), fact.Pass},
			{". ./none.sh", exit("0"), fact.Pass},
		} {
			e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{one("1", class, c.run, c.expect)}, Commit: delivery, Delivery: delivery, Base: []string{"1"}, By: verifier})
			if err != nil {
				t.Fatal(err)
			}
			got := e.Run.Checks[0]
			if got.Result != c.want || got.Base != c.want || (c.want == fact.Unknown) != (got.Exit == nil) || c.want == fact.Unknown && got.Blocker.Kind != BlockEnvironment {
				t.Errorf("%s: %s, expecting %s: %+v", class, c.run, c.expect.Value, got)
			}
		}
	}
	r.Roster = []byte("# nobody\n")
	if got, _, _ := ask(t, r, delivery, one("1", "ci", "exit 5")); got.Result != fact.Fail {
		t.Errorf("with a roster: %v", got.Result)
	}
}

// A service that only a pod may answer for is refused before anything starts, and no other is.
func TestOnlyInAPod(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	r := testRunner(t, rp)
	r.Lanes["service"] = Lane{Sandbox: None{}, Target: "pg"}
	r.Grant, r.Host = []string{"ASSAY_TEST_POSTGRES_DSN"}, append(r.Host, "ASSAY_TEST_POSTGRES_DSN=here")
	c := one("1", "service", "true")
	c.Env = "service:pg:ASSAY_TEST_POSTGRES_DSN"
	for name, want := range map[string]fact.Result{"pg": fact.Held, "PG": fact.Held, "other": fact.Pass} {
		r.InPod = []string{name}
		got, _, _ := ask(t, r, commit, c)
		if got.Result != want || want == fact.Held && (got.Exit != nil || got.Blocker.Kind != BlockEnvironment || got.Blocker.Lacks != "") {
			t.Errorf("%s only in a pod: %+v", name, got)
		}
	}
}
