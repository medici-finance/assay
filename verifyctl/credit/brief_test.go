package credit

import (
	"strings"
	"testing"
)

// briefOf derives a brief whose table has exactly one row for each check.
func briefOf(checks []Check, records []Record) State {
	b := Brief{}
	for _, c := range checks {
		c.RowDigest = "d" + rowOf(c)
		b.Rows, b.Checks = append(b.Rows, Row{rowOf(c), "d" + rowOf(c)}), append(b.Checks, c)
	}
	s, _ := DeriveBrief(b, records)
	return s
}

// threeRows is a brief with rows 1 to 3, a proven check for each, and its records.
func threeRows() (Brief, []Record) {
	var b Brief
	var recs []Record
	for _, n := range []string{"1", "2", "3"} {
		c := delivered
		c.ID, c.RowDigest = "s/01#"+n, "d"+n
		b.Rows, b.Checks = append(b.Rows, Row{n, "d" + n}), append(b.Checks, c)
		for _, r := range []Record{mainPass, rec(PostmergeBase, Fail)} {
			r.CheckID = c.ID
			recs = append(recs, r)
		}
	}
	return b, recs
}

func TestBriefNeedsEveryRow(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(*Brief)
		want State
		says string
	}{
		{"every row proven", func(*Brief) {}, Verified, "3 of 3 rows proven"},
		{"a row needs a person", func(b *Brief) { b.Checks, b.Unconverted = b.Checks[:2], b.Rows[2:] }, NotVerified, "2 of 3 rows proven; 1 needs a person: 3"},
		{"two rows need a person", func(b *Brief) { b.Checks, b.Unconverted = b.Checks[:1], b.Rows[1:] }, NotVerified, "1 of 3 rows proven; 2 need a person: 2, 3"},
		{"the list was deleted", func(b *Brief) { b.Checks = b.Checks[:2] }, NotVerified, "row 3 has neither"},
		{"a row was added", func(b *Brief) { b.Rows = append(b.Rows, Row{"4", "d4"}) }, NotVerified, "3 of 4 rows proven; row 4 has neither"},
		{"a row was renumbered", func(b *Brief) { b.Rows = []Row{b.Rows[0], b.Rows[1], {"4", "d3"}} }, NotVerified, "row 3 has a check, but the brief has no such row"},
		{"two rows swapped numbers", func(b *Brief) { b.Rows[0].Digest, b.Rows[1].Digest = "d2", "d1" }, NotVerified, "1 of 3 rows proven; row 1 changed since the check was written"},
		{"a row changed", func(b *Brief) { b.Rows[1].Digest = "new" }, NotVerified, "row 2 changed since the check was written"},
		{"a check without a digest", func(b *Brief) { b.Checks[1].RowDigest = "" }, NotVerified, "row 2 has a check that does not say"},
		{"neither has a digest", func(b *Brief) { b.Checks[1].RowDigest, b.Rows[1].Digest = "", "" }, NotVerified, "row 2 of the brief has no digest"},
		{"an amended check", func(b *Brief) { b.Checks[1].Amended = true }, NotVerified, "2 of 3 rows proven; row 2 has a check that differs from the brief: change row 2 of the brief (needs a human's approval), then import again"},
		{"a check that differs silently", func(b *Brief) { b.Checks[1].Differs = "run" }, NotVerified, "2 of 3 rows proven; row 2 has a check that differs from the brief (run) and does not say so"},
		{"a listed row changed", func(b *Brief) { b.Checks, b.Unconverted = b.Checks[:2], []Row{{"3", "old"}} }, NotVerified, "row 3 changed since it was listed"},
		{"a listed row without a digest", func(b *Brief) { b.Checks, b.Unconverted = b.Checks[:2], []Row{{"3", ""}} }, NotVerified, "row 3 is listed as having no check, without"},
		{"a listed row that is not there", func(b *Brief) { b.Unconverted = []Row{{"9", "d9"}} }, NotVerified, "row 9 is listed as having no check, but"},
		{"a row with a check that is also listed", func(b *Brief) { b.Unconverted = b.Rows[2:] }, NotVerified, "row 3 has a check and is also listed"},
		{"a check for no row", func(b *Brief) { b.Rows = b.Rows[:2] }, NotVerified, "2 of 2 rows proven; row 3 has a check, but"},
		{"something could not be read", func(b *Brief) { b.Problems = []string{"x.yaml: broken"} }, NotVerified, "x.yaml: broken"},
		{"no table", func(b *Brief) { *b = Brief{} }, NotVerified, "0 of 0 rows proven"},
		{"a blocked run is shown", func(b *Brief) { b.Checks[0].DeliveryHead, b.Checks[0].Blocked = "x", "INPUT: no source" }, NotVerified, "not proven: 1 not-verified; row 1: INPUT: no source"},
	} {
		b, recs := threeRows()
		c.edit(&b)
		if got, why := DeriveBrief(b, recs); got != c.want || !strings.Contains(why, c.says) {
			t.Errorf("%s: %s, %q; want %s, %q", c.name, got, why, c.want, c.says)
		}
	}
}

func TestCheckThatDiffersFromTheBriefGetsNoCredit(t *testing.T) {
	amended, silent := delivered, delivered
	amended.Amended, silent.Differs = true, "expect"
	for want, c := range map[string]Check{"change row 1 of the brief": amended, "(expect) and does not say so": silent} {
		s, why := Derive(c, []Record{mainPass, rec(PostmergeBase, Fail)})
		if s != NotVerified || !strings.Contains(why, want) || !strings.Contains(why, "would give verified: PASS on main") {
			t.Errorf("%s, %q", s, why)
		}
	}
}
