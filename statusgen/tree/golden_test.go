package tree

import "testing"

// What blocks a brief is read whether or not the brief says which model it needs, and why.
func TestWhatBlocksABriefIsRead(t *testing.T) {
	for _, c := range []struct{ text, by, tier, why string }{
		{"blocked-by: env", "env", "", ""},
		{"exec-tier: strong\nexec-tier-why: it is hard\nblocked-by: env", "env", "strong", "it is hard"},
		{"blocked-by: env\nexec-tier: strong\nexec-tier-why: it is hard", "env", "strong", "it is hard"},
		{"exec-tier: strong\nexec-tier-why: it is hard", "", "strong", "it is hard"},
	} {
		b, f := readFields(t, c.text)
		if b.BlockedBy != c.by || b.ExecTier != c.tier || b.ExecTierWhy != c.why || len(f.bad) != 0 {
			t.Errorf("%q: blocked by %q, tier %q because %q, %v", c.text, b.BlockedBy, b.ExecTier, b.ExecTierWhy, f.bad)
		}
	}
}
