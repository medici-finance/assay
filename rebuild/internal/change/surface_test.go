package change

import "testing"

func TestMatchGlob(t *testing.T) {
	for _, c := range []struct {
		glob, path string
		want       bool
	}{
		{"cmd/*", "cmd/a.go", true}, {"cmd/*", "cmd/a/b.go", false},
		{"cmd/**", "cmd/a/b.go", true}, {"cmd/**", "cmd", true}, {"cmd/**", "cmds/a", false},
		{"a/**/z.go", "a/z.go", true}, {"a/**/z.go", "a/b/c/z.go", true}, {"a/**/z.go", "a/b/z.gox", false},
		{"/a/", "a", true}, {"**", "x/y", true}, {"a*c*e", "abcde", true}, {"a*c*e", "abde", false},
	} {
		if got := MatchGlob(c.glob, c.path); got != c.want {
			t.Errorf("MatchGlob(%q, %q) = %v", c.glob, c.path, got)
		}
	}
}
