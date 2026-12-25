package credit

import (
	"strings"
	"testing"
)

func at(commit string, attempt int32) func(*Record) {
	return func(r *Record) { r.Commit, r.Attempt = commit, attempt }
}

// stable is n agreeing runs at one commit.
func stable(p Purpose, o Outcome, commit string, n int32) (rs []Record) {
	for i := range n {
		rs = append(rs, rec(p, o, at(commit, i)))
	}
	return rs
}

func timeCases() []tc {
	hist := func(c Check) Check {
		c.Main = NewHistory([]string{"c1", "c2", "c3", "c4"}, []string{"gone"})
		return c
	}
	d, conv, guard := hist(delivered), hist(converted), hist(deliveredGuard)
	b, cb := rec(PostmergeBase, Fail, at(base, 0)), rec(BackfillBase, Fail, at(base, 0))
	pass := func(c string) Record { return rec(Postmerge, Pass, at(c, 0)) }
	drift := func(o Outcome, c string) Record { return rec(Drift, o, at(c, 0)) }
	bmain := rec(BackfillMain, Pass, at("c1", 0))
	noBase := conv
	noBase.DeliveryBase = ""
	atNoBase := func(r *Record) { r.DeliveryBase = "" }

	t := []tc{
		one("later FAIL", d, Stale, b, pass("c1"), drift(Fail, "c2")),
		one("later FAIL, premerge pair", d, Stale, rec(PremergeBase, Fail, at(base, 0)), pass("c1"), drift(Fail, "c2")),
		one("later FAIL, guard", guard, Stale, pass("c1"), drift(Fail, "c2")),
		one("later FAIL, converted", conv, Stale, cb, bmain, drift(Fail, "c2")),
		one("later FAIL, converted, as a backfill", conv, Stale, cb, bmain, rec(BackfillMain, Fail, at("c3", 0))),
		one("later FAIL made for another delivery", d, Stale, b, pass("c1"), rec(Drift, Fail, at("c2", 0), atOldHead)),
		one("later DISPUTE", d, Stale, b, pass("c1"), drift(Dispute, "c2")),
		one("FAIL then PASS", d, Verified, b, drift(Fail, "c1"), pass("c2")),
		one("PASS, FAIL, PASS", d, Verified, b, pass("c1"), drift(Fail, "c2"), drift(Pass, "c3")),
		one("converted, PASS, FAIL, drift PASS", conv, Verified, cb, bmain, drift(Fail, "c2"), drift(Pass, "c3")),
		one("converted, drift PASS alone", conv, NotVerified, cb, drift(Pass, "c3")),
		one("PASS after a FAIL, for another delivery", d, Stale, b, pass("c1"), drift(Fail, "c2"), rec(Drift, Pass, at("c3", 0), atOldHead)),
		one("later FAIL at another spec", d, Verified, b, pass("c1"), rec(Drift, Fail, at("c2", 0), atOldSpec)),
		one("both answers at a later commit", d, Stale, b, pass("c1"), drift(Fail, "c2"), rec(Drift, Pass, at("c2", 1))),
		one("both answers at the only commit", d, NotVerified, b, pass("c1"), drift(Fail, "c1")),
		one("later UNSTABLE", d, Quarantined, b, pass("c1"), drift(Unstable, "c2")),
		one("later UNSTABLE beside its own PASS and FAIL", d, Quarantined, b, pass("c1"), drift(Fail, "c2"), rec(Drift, Pass, at("c2", 1)), rec(Drift, Unstable, at("c2", 2))),
		one("UNSTABLE where it first passed", d, NotVerified, b, pass("c1"), rec(Postmerge, Unstable, at("c1", 1))),
		one("UNSTABLE, then one PASS", d, NotVerified, b, drift(Unstable, "c1"), pass("c2")),
		one("PASS, UNSTABLE, one PASS", d, Quarantined, b, pass("c1"), drift(Unstable, "c2"), drift(Pass, "c3")),
		one("PASS, UNSTABLE, FAIL", d, Stale, b, pass("c1"), drift(Unstable, "c2"), drift(Fail, "c3")),
		one("PASS, UNSTABLE, FAIL, one PASS", d, Quarantined, b, pass("c1"), drift(Unstable, "c2"), drift(Fail, "c3"), drift(Pass, "c4")),
		one("one PASS stored twice is one PASS", d, Quarantined, b, pass("c1"), drift(Unstable, "c2"), drift(Pass, "c3"), drift(Pass, "c3"), drift(Pass, "c3"), drift(Pass, "c3"), drift(Pass, "c3")),
		one("a base run that was UNSTABLE", d, NotVerified, pass("c1"), rec(PostmergeBase, Unstable, at(base, 0))),
		one("stale, and the base blocks", d, NotVerified, pass("c1"), drift(Fail, "c2"), rec(PostmergeBase, NonDiscriminating, at(base, 0))),
		one("base-missing and stale is not up for sign-off", conv, NotVerified, bmain, drift(Fail, "c2")),
		one("no recorded base and stale", noBase, NotVerified, rec(BackfillMain, Pass, at("c1", 0), atNoBase), rec(Drift, Fail, at("c2", 0), atNoBase)),
		one("FAIL at a commit removed from main", d, Verified, b, pass("c1"), drift(Fail, "gone")),
		one("PASS at a commit removed from main", d, NotVerified, b, pass("gone")),
		one("FAIL at a commit nobody can place", d, NotVerified, b, pass("c1"), drift(Fail, "lost")),
		one("PASS at a commit nobody can place", d, NotVerified, b, pass("lost")),
		one("no history, one commit", delivered, Verified, b, pass("c1")),
		one("no history, agreeing commits", delivered, Verified, b, pass("c1"), drift(Pass, "c2")),
		one("no history, disagreeing commits", delivered, NotVerified, b, pass("c1"), drift(Fail, "c2")),
		one("no history, UNSTABLE elsewhere", delivered, NotVerified, b, pass("c1"), drift(Unstable, "c2")),
	}
	for _, o := range notCompleted {
		t = append(t, one("later "+string(o)+" says nothing", d, Verified, b, pass("c1"), drift(o, "c2")))
	}
	return t
}

func TestCreditOverTime(t *testing.T) {
	for _, c := range timeCases() {
		t.Run(c.name, func(t *testing.T) { expect(t, c.name, c.check, c.recs, c.want) })
	}
}

func TestFiveAgreeingRunsEndQuarantine(t *testing.T) {
	d := delivered
	d.Main = NewHistory([]string{"c1", "c2", "c3"}, nil)
	before := []Record{rec(PostmergeBase, Fail, at(base, 0)), rec(Postmerge, Pass, at("c1", 0)), rec(Drift, Unstable, at("c2", 0))}
	for n := int32(0); n <= StableRuns; n++ {
		want := Quarantined
		if n == StableRuns {
			want = Verified
		}
		if got, why := Derive(d, append(before[:3:3], stable(Drift, Pass, "c3", n)...)); got != want {
			t.Errorf("%d runs: %s (%s), want %s", n, got, why, want)
		}
	}
	mixed := append(stable(Drift, Pass, "c3", 5), rec(Drift, Fail, at("c3", 5)))
	if got, _ := Derive(d, append(before[:3:3], mixed...)); got != Stale {
		t.Errorf("five PASS beside a FAIL: %s", got)
	}
}

func TestReasonNamesTheCommit(t *testing.T) {
	for _, c := range timeCases() {
		_, why := Derive(c.check, c.recs)
		for name, commit := range map[string]string{"later FAIL": "c2", "later UNSTABLE": "c2", "FAIL at a commit nobody can place": "lost"} {
			if c.name == name && !strings.Contains(why, commit) {
				t.Errorf("%s: %q does not name %s", name, why, commit)
			}
		}
	}
}

func TestBriefOverTime(t *testing.T) {
	h := NewHistory([]string{"c1", "c2", "c3"}, nil)
	mk := func(id string, conv bool) Check {
		c := delivered
		c.ID, c.Main, c.Converted = "s/01#"+id, h, conv
		return c
	}
	r := func(id string, p Purpose, o Outcome, commit string) Record {
		return rec(p, o, at(commit, 0), func(r *Record) { r.CheckID = "s/01#" + id })
	}
	both := []Record{r("a", PostmergeBase, Fail, base), r("b", PostmergeBase, Fail, base), r("a", Postmerge, Pass, "c1")}
	for _, c := range []struct {
		name  string
		conv  bool // check b is a converted one
		extra []Record
		want  State
	}{
		{"both pass", false, []Record{r("b", Postmerge, Pass, "c1")}, Verified},
		{"one later fails", false, []Record{r("b", Postmerge, Pass, "c1"), r("a", Drift, Fail, "c2")}, Stale},
		{"one later unstable", false, []Record{r("b", Postmerge, Pass, "c1"), r("a", Drift, Unstable, "c2")}, Quarantined},
		{"one of each", false, []Record{r("b", Postmerge, Pass, "c1"), r("a", Drift, Unstable, "c2"), r("b", Drift, Fail, "c2")}, Stale},
		{"never passed together, FAIL", false, []Record{r("a", Drift, Fail, "c2"), r("b", Postmerge, Pass, "c3")}, NotVerified},
		{"never passed together, UNSTABLE", false, []Record{r("a", Drift, Unstable, "c2"), r("b", Postmerge, Pass, "c3")}, NotVerified},
		{"one uncredited", false, []Record{r("a", Drift, Fail, "c2")}, NotVerified},
		{"stale beside base-missing", true, []Record{r("b", BackfillMain, Pass, "c1"), r("a", Drift, Fail, "c2")}, NotVerified},
		{"only base-missing", true, []Record{r("b", BackfillMain, Pass, "c1")}, BaseMissing},
	} {
		checks := []Check{mk("a", false), mk("b", c.conv)}
		permute(append(both[:3:3], c.extra...), func(rs []Record) {
			for _, order := range [][]Check{{checks[0], checks[1]}, {checks[1], checks[0]}} {
				if got := briefOf(order, rs); got != c.want {
					t.Errorf("%s: %s, want %s", c.name, got, c.want)
				}
			}
		})
	}
}
