package claimref

import "testing"

func TestReviewKeys(t *testing.T) {
	for _, c := range []struct {
		key      string
		good     bool
		lane     string
		security bool
	}{
		{"assay--pr-7", true, "correctness", false},
		{"assay--pr-7--correctness", true, "correctness", false},
		{"assay--pr-7--security", true, "security", true},
		{"assay--pr-7--other", true, "", false},
		{"assay--pr-7--", false, "", false},
		{"assay--pr-7--SECURITY--b", true, "", true},
		{"assay--pr-77", false, "", false},
		{"assay--pr-7-x", false, "", false},
		{"other--pr-7--security", false, "", true},
		{"a/assay--pr-7", false, "", false},
	} {
		if err := CheckReviewKey(c.key, "medici-finance/assay", 7); (err == nil) != c.good {
			t.Errorf("CheckReviewKey(%q) = %v", c.key, err)
		}
		if lane := ReviewLane(c.key, "medici-finance/assay", 7); lane != c.lane {
			t.Errorf("ReviewLane(%q) = %q", c.key, lane)
		}
		if IsSecurityKey(c.key, 7) != c.security {
			t.Errorf("IsSecurityKey(%q) = %v", c.key, !c.security)
		}
	}
}
