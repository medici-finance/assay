package deskkit

import "testing"

// regression: #9460
// TestCompareReleaseTags: releases order numerically field by field, a prefix is ignored, and
// every tag that is not a release's is refused on either side rather than ordered.
func TestCompareReleaseTags(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"v1.0.9", "v1.0.10", -1},
		{"v1.9.0", "v1.10.0", -1},
		{"v9.0.0", "v10.0.0", -1},
		{"v1.0.99", "v1.1.0", -1},
		{"v1.99.99", "v2.0.0", -1},
		{"v0.0.0", "v0.0.1", -1},
		{"v1.0.41", "v1.0.41", 0},
		{"desk-tools/v1.0.41", "v1.0.41", 0},
		{"desk-tools/v1.0.41", "statusgen/v1.0.42", -1},
		{"v1.0.99999999999999999999", "v1.0.100000000000000000000", -1}, // past uint64
	} {
		if got, ok := CompareReleaseTags(c.a, c.b); !ok || got != c.want {
			t.Errorf("CompareReleaseTags(%q, %q) = %d, %v; want %d, true", c.a, c.b, got, ok, c.want)
		}
		if got, ok := CompareReleaseTags(c.b, c.a); !ok || got != -c.want {
			t.Errorf("CompareReleaseTags(%q, %q) = %d, %v; want %d, true", c.b, c.a, got, ok, -c.want)
		}
	}
	for _, bad := range []string{
		"", "dev", "unpinned", "v1.0.41+hotfix-0123456789ab", "v1.0.41+build.7", "v1.0.41-rc.1",
		"v01.0.0", "v1.00.0", "v1.0.01", "1.0.41", "V1.0.41", "v1", "v1.0", "v1.0.41.2", "v1.0.x",
		"v1.0.-1", "v1..0", " v1.0.41", "v1.0.41\n", "/v1.0.41", "a/b/v1.0.41", "desk-tools/",
	} {
		for _, pair := range [][2]string{{bad, "v1.0.41"}, {"v1.0.41", bad}, {bad, bad}} {
			if got, ok := CompareReleaseTags(pair[0], pair[1]); ok || got != 0 {
				t.Errorf("CompareReleaseTags(%q, %q) = %d, %v; want 0, false", pair[0], pair[1], got, ok)
			}
		}
	}
}
