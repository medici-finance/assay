package git

import "testing"

func TestBareURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://github.com/o/r.git":       "https://github.com/o/r.git",
		"https://u:p@github.com/o/r?a=b#c": "https://github.com/o/r",
		"git@github.com:o/r.git":           "ssh://github.com/o/r.git",
		"ssh://git@github.com/o/r":         "ssh://github.com/o/r",
		"ssh://a@b@github.com/o/r":         "",
		"ssh://git@github.com/o/r?x":       "",
		"https://github.com?x/o/r":         "",
		"file:///srv/r.git":                "",
		"/srv/r.git":                       "",
		" https://github.com/o/r":          "",
		"git@github.com:o/r@x":             "",
		"ext::sh -c x":                     "",
	} {
		if got := bareURL(raw); got != want {
			t.Errorf("bareURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMayMatch(t *testing.T) {
	for _, c := range []struct {
		pattern, text string
		fold, want    bool
	}{
		{"/w/**", "/w/a/b", false, true}, {"/w/*", "/w/a/b", false, false}, {"**/b", "/w/a/b", false, true},
		{"/W/?", "/w/a", false, false}, {"/W/?", "/w/a", true, true},
		{"/x/[ab]", "/w/a", false, true}, {"/x", "/é", false, true}, // not modelled, so it may
	} {
		if got := mayMatch(c.pattern, c.text, c.fold); got != c.want {
			t.Errorf("mayMatch(%q, %q, %v) = %v", c.pattern, c.text, c.fold, got)
		}
	}
}
