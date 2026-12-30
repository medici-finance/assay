package credit

import (
	"fmt"
	"testing"
)

const (
	spec, oldSpec = "sha256:accepted", "sha256:earlier"
	base, oldBase = "base", "earlier-base"
	head, oldHead = "head", "earlier-head"
)

func rec(p Purpose, o Outcome, edits ...func(*Record)) Record {
	r := Record{CheckID: "s/01#1", SpecDigest: spec, DeliveryBase: base, DeliveryHead: head, Purpose: p, Outcome: o}
	for _, e := range edits {
		e(&r)
	}
	return r
}
func atOldSpec(r *Record) { r.SpecDigest = oldSpec }
func atOldBase(r *Record) { r.DeliveryBase = oldBase }
func atOldHead(r *Record) { r.DeliveryHead = oldHead }

var (
	delivered      = Check{ID: "s/01#1", SpecDigest: spec, DeliveryBase: base, DeliveryHead: head}
	converted      = Check{ID: "s/01#1", SpecDigest: spec, DeliveryBase: base, DeliveryHead: head, Converted: true}
	convertedGuard = Check{ID: "s/01#1", SpecDigest: spec, DeliveryBase: base, DeliveryHead: head, Converted: true, GuardReason: "retention"}
	deliveredGuard = Check{ID: "s/01#1", SpecDigest: spec, DeliveryBase: base, DeliveryHead: head, GuardReason: "retention"}

	completedNotFail = []Outcome{NonDiscriminating, Unstable}
	notCompleted     = []Outcome{Infra, Input, Spec}
	mainPass         = rec(Postmerge, Pass)
	backfillPass     = rec(BackfillMain, Pass)
)

type tc struct {
	name  string
	check Check
	recs  []Record
	want  State
}

func one(name string, c Check, want State, recs ...Record) tc { return tc{name, c, recs, want} }

// each makes one variant per outcome of the record build returns.
func each(name string, c Check, want State, outs []Outcome, build func(Outcome) []Record) []tc {
	var r []tc
	for _, o := range outs {
		r = append(r, tc{name + "/" + string(o), c, build(o), want})
	}
	return r
}

// cases holds the design's 27 reader-test cases; the group name carries the case number.
func cases() []tc {
	var t []tc
	add := func(c ...tc) { t = append(t, c...) }
	with := func(fixed ...Record) func(Purpose, ...func(*Record)) func(Outcome) []Record {
		return func(p Purpose, e ...func(*Record)) func(Outcome) []Record {
			return func(o Outcome) []Record { return append(append([]Record{}, fixed...), rec(p, o, e...)) }
		}
	}
	bFail := rec(BackfillBase, Fail)

	// Converted checks.
	add(one("01 converted pair", converted, Verified, bFail, backfillPass))
	add(each("02 old-spec base run does not block", converted, Verified, completedNotFail, with(bFail, backfillPass)(BackfillBase, atOldSpec))...)
	add(each("02 old-base run does not block", converted, Verified, completedNotFail, with(bFail, backfillPass)(BackfillBase, atOldBase))...)
	add(each("03 infra beside the pair", converted, Verified, []Outcome{Infra, Input}, with(bFail, backfillPass)(BackfillBase))...)
	add(one("04 main only", converted, BaseMissing, backfillPass))
	for _, p := range []Purpose{Author, PremergeHead, Impact} {
		add(one("04 main only beside "+string(p)+" FAIL", converted, BaseMissing, backfillPass, rec(p, Fail)))
	}
	add(each("05 base gave no answer", converted, BaseMissing, []Outcome{Infra, Input}, with(backfillPass)(BackfillBase))...)
	add(each("05 with an old-spec FAIL", converted, BaseMissing, []Outcome{Infra, Input}, with(backfillPass, rec(BackfillBase, Fail, atOldSpec))(BackfillBase))...)
	add(each("06 base did not FAIL", converted, NotVerified, []Outcome{NonDiscriminating, Unstable, Spec}, with(backfillPass)(BackfillBase))...)
	add(each("06 beside a FAIL", converted, NotVerified, completedNotFail, with(backfillPass, bFail)(BackfillBase))...)
	add(one("07 no main PASS", converted, NotVerified, bFail))
	add(one("07 main PASS at old spec", converted, NotVerified, bFail, rec(BackfillMain, Pass, atOldSpec)))
	add(one("08 base FAIL at old spec", converted, NotVerified, backfillPass, rec(BackfillBase, Fail, atOldSpec)))
	add(one("08 base FAIL at old base", converted, NotVerified, backfillPass, rec(BackfillBase, Fail, atOldBase)))
	add(one("09 converted guard", convertedGuard, Verified, backfillPass))
	add(one("10 converted guard at old spec", convertedGuard, NotVerified, rec(BackfillMain, Pass, atOldSpec)))

	// Delivered checks that derive verified. "Not run" and D8-allowed pull requests
	// leave the same records, so cases 11 and 12 are one input.
	pmbFail, preFail := rec(PostmergeBase, Fail), rec(PremergeBase, Fail)
	add(one("11-12 postmerge pair", delivered, Verified, pmbFail, mainPass))
	add(each("13 premerge-base gave no answer", delivered, Verified, notCompleted, with(pmbFail, mainPass)(PremergeBase))...)
	add(one("14 premerge FAIL for an earlier head", delivered, Verified, pmbFail, mainPass, rec(PremergeBase, Fail, atOldHead)))
	add(each("15 premerge at an earlier base", delivered, Verified, completedNotFail, with(pmbFail, mainPass)(PremergeBase, atOldBase))...)
	add(each("16 premerge at an earlier spec", delivered, Verified, completedNotFail, with(pmbFail, mainPass)(PremergeBase, atOldSpec))...)
	add(one("17 premerge pair, postmerge", delivered, Verified, preFail, mainPass))
	add(one("17 premerge pair, drift", delivered, Verified, preFail, rec(Drift, Pass)))
	add(each("18 postmerge-base gave no answer", delivered, Verified, notCompleted, with(preFail, mainPass)(PostmergeBase))...)

	// Delivered checks that do not.
	add(one("19 no base record", delivered, NotVerified, mainPass))
	for _, p := range []Purpose{Author, PremergeHead, Impact, Postmerge, Drift} {
		add(one("19 no base record beside "+string(p)+" FAIL", delivered, NotVerified, mainPass, rec(p, Fail)))
	}
	add(each("20 postmerge-base did not FAIL", delivered, NotVerified, append(append([]Outcome{}, completedNotFail...), notCompleted...), with(mainPass)(PostmergeBase))...)
	add(one("21 premerge FAIL, earlier head", delivered, NotVerified, mainPass, rec(PremergeBase, Fail, atOldHead)))
	add(one("21 premerge FAIL, earlier base", delivered, NotVerified, mainPass, rec(PremergeBase, Fail, atOldBase)))
	add(one("21 premerge FAIL, earlier spec", delivered, NotVerified, mainPass, rec(PremergeBase, Fail, atOldSpec)))
	add(one("22 postmerge-base FAIL, earlier spec", delivered, NotVerified, mainPass, rec(PostmergeBase, Fail, atOldSpec)))
	for _, o := range completedNotFail {
		for _, e := range []func(*Record){func(*Record) {}, atOldHead} {
			add(one("23 blocked by premerge-base "+string(o), delivered, NotVerified, mainPass, pmbFail, rec(PremergeBase, o, e)))
			add(one("23 blocked, with INFRA beside "+string(o), delivered, NotVerified, mainPass, pmbFail, rec(PremergeBase, o, e), rec(PremergeBase, Infra)))
		}
	}
	add(each("24 two premerge-base answers", delivered, NotVerified, completedNotFail, with(mainPass, preFail)(PremergeBase))...)
	add(each("25 postmerge-base disagrees", delivered, NotVerified, completedNotFail, with(mainPass, preFail)(PostmergeBase))...)
	for _, f := range []Record{preFail, pmbFail} {
		n := string(f.Purpose)
		add(one("26 main PASS at old spec, "+n, delivered, NotVerified, f, rec(Postmerge, Pass, atOldSpec)))
		add(one("27 no main PASS, "+n, delivered, NotVerified, f))
		add(one("27 premerge-head PASS only, "+n, delivered, NotVerified, f, rec(PremergeHead, Pass)))
		add(one("27 impact PASS only, "+n, delivered, NotVerified, f, rec(Impact, Pass)))
		for _, o := range Outcomes {
			if o != Pass {
				add(one("27 main ended "+string(o)+", "+n, delivered, NotVerified, f, rec(Postmerge, o)))
			}
		}
	}

	// Not in the design's list: a delivered guard, and inputs that must never be credited.
	add(one("x delivered guard", deliveredGuard, Verified, mainPass))
	add(one("x delivered guard needs main", deliveredGuard, NotVerified, pmbFail))
	noBase := converted
	noBase.DeliveryBase = ""
	add(one("x no recorded base", noBase, BaseMissing, rec(BackfillMain, Pass, func(r *Record) { r.DeliveryBase = "" })))
	add(one("x nothing recorded", converted, NotVerified))
	add(one("x another check's records", delivered, NotVerified, rec(Postmerge, Pass, func(r *Record) { r.CheckID = "s/01#2" }), pmbFail))
	return t
}

func permute(r []Record, f func([]Record)) {
	var rec func(int)
	r = append([]Record{}, r...)
	rec = func(i int) {
		if i >= len(r)-1 {
			f(r)
			return
		}
		for j := i; j < len(r); j++ {
			r[i], r[j] = r[j], r[i]
			rec(i + 1)
			r[i], r[j] = r[j], r[i]
		}
	}
	rec(0)
}

func expect(t *testing.T, name string, c Check, recs []Record, want State) {
	t.Helper()
	permute(recs, func(r []Record) {
		if got, why := Derive(c, r); got != want {
			t.Errorf("%s: got %s (%s), want %s\n records %v", name, got, why, want, r)
		}
	})
}

func TestReaderCases(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range cases() {
		seen[c.name[:2]] = true
		t.Run(c.name, func(t *testing.T) { expect(t, c.name, c.check, c.recs, c.want) })
	}
	for i := 1; i <= 27; i++ {
		if n := fmt.Sprintf("%02d", i); !seen[n] && n != "12" {
			t.Errorf("case %s has no test", n)
		}
	}
}

// credited is the table of pairs, written out separately from the code under test.
func credited(c Check, recs []Record) bool {
	pairs := map[Purpose][]Purpose{Postmerge: {PremergeBase, PostmergeBase}, Drift: {PremergeBase, PostmergeBase}}
	if c.Converted {
		pairs = map[Purpose][]Purpose{BackfillMain: {BackfillBase}}
	}
	ok := func(r Record, o Outcome) bool {
		return r.Outcome == o && r.SpecDigest == c.SpecDigest && r.DeliveryBase == c.DeliveryBase && r.DeliveryHead == c.DeliveryHead
	}
	for _, m := range recs {
		bases, isMain := pairs[m.Purpose]
		if !isMain || !ok(m, Pass) {
			continue
		}
		if c.GuardReason != "" {
			return true
		}
		for _, b := range recs {
			for _, p := range bases {
				if b.Purpose == p && ok(b, Fail) {
					return true
				}
			}
		}
	}
	return false
}

// supports returns the indexes of the records a verified case rests on.
func supports(c tc) []int {
	var s []int
	for i := range c.recs {
		rest := append(append([]Record{}, c.recs[:i]...), c.recs[i+1:]...)
		if !credited(c.check, rest) {
			s = append(s, i)
		}
	}
	return s
}

// Rule 1: swap any record the credit rests on, one at a time and all together.
func TestRuleSwapARecord(t *testing.T) {
	swaps := 0
	for _, c := range cases() {
		if c.want != Verified {
			continue
		}
		sup := supports(c)
		if len(sup) == 0 {
			t.Fatalf("%s: rests on no record", c.name)
		}
		try := func(what string, recs []Record) {
			swaps++
			if credited(c.check, recs) {
				return // the table credits the new pair
			}
			permute(recs, func(r []Record) {
				if got, why := Derive(c.check, r); got == Verified {
					t.Errorf("%s, %s: still verified (%s)\n records %v", c.name, what, why, r)
				}
			})
		}
		edit := func(idx []int, f func(*Record)) []Record {
			r := append([]Record{}, c.recs...)
			for _, i := range idx {
				f(&r[i])
			}
			return r
		}
		moves := map[string]func(*Record){"old spec": atOldSpec, "old base": atOldBase, "old head": atOldHead}
		for _, i := range sup {
			for _, o := range Outcomes {
				if o != c.recs[i].Outcome {
					try("outcome "+string(o), edit([]int{i}, func(r *Record) { r.Outcome = o }))
				}
			}
			for _, p := range Purposes {
				if p != c.recs[i].Purpose {
					try("purpose "+string(p), edit([]int{i}, func(r *Record) { r.Purpose = p }))
				}
			}
			for n, m := range moves {
				try(n, edit([]int{i}, m))
			}
		}
		for n, m := range moves {
			try("all together, "+n, edit(sup, m))
		}
		// Replace the pair with every pair for the other kind of check.
		other := [][]Record{{rec(BackfillMain, Pass), rec(BackfillBase, Fail)}}
		if c.check.Converted {
			other = nil
			for _, m := range []Purpose{Postmerge, Drift} {
				for _, b := range []Purpose{PremergeBase, PostmergeBase} {
					other = append(other, []Record{rec(m, Pass), rec(b, Fail)})
				}
			}
		}
		inSup := map[int]bool{}
		for _, i := range sup {
			inSup[i] = true
		}
		for _, o := range other {
			recs := append([]Record{}, o...)
			for i, r := range c.recs {
				if !inSup[i] {
					recs = append(recs, r)
				}
			}
			try("other kind's pair", recs)
		}
	}
	if swaps < 300 {
		t.Fatalf("only %d swaps tried", swaps)
	}
}

// Rule 2: a completed base run at the delivery's base that did not FAIL blocks credit.
func TestRuleBlockingBaseRun(t *testing.T) {
	n := 0
	for _, c := range cases() {
		if c.want != Verified || c.check.Converted || c.check.GuardReason != "" {
			continue
		}
		for _, o := range append([]Outcome{Pass, Dispute}, completedNotFail...) {
			for _, r := range []Record{rec(PremergeBase, o), rec(PremergeBase, o, atOldHead), rec(PostmergeBase, o)} {
				n++
				expect(t, c.name+" + "+string(r.Purpose)+" "+string(o), c.check, append(append([]Record{}, c.recs...), r), NotVerified)
			}
		}
	}
	if n == 0 {
		t.Fatal("no case exercised")
	}
}

// Rule 3: a brief needs every one of its checks.
func TestRuleTwoChecks(t *testing.T) {
	rename := func(c tc) (Check, []Record) {
		c.check.ID = "s/01#2"
		var rs []Record
		for _, r := range c.recs {
			if r.CheckID == "s/01#1" {
				r.CheckID = "s/01#2"
			} else {
				r.CheckID = "s/01#3"
			}
			rs = append(rs, r)
		}
		return c.check, rs
	}
	good := one("", delivered, Verified, rec(PremergeBase, Fail), mainPass)
	uncredited := []tc{one("no records at all", delivered, NotVerified)}
	for _, c := range cases() {
		if c.want != Verified {
			uncredited = append(uncredited, c)
		}
	}
	for _, u := range uncredited {
		c2, r2 := rename(u)
		recs := append(append([]Record{}, good.recs...), r2...)
		for _, order := range [][]Check{{good.check, c2}, {c2, good.check}} {
			if got := briefOf(order, recs); got != u.want {
				t.Errorf("%s: brief is %s, want %s", u.name, got, u.want)
			}
		}
	}
	c2, r2 := rename(good)
	if got := briefOf([]Check{good.check, c2}, append(r2, good.recs...)); got != Verified {
		t.Errorf("two credited checks: %s", got)
	}
	if got := briefOf(nil, good.recs); got == Verified {
		t.Error("a brief with no checks is verified")
	}
}
