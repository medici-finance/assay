package main

import "testing"

func TestAreas(t *testing.T) {
	for entry, valid := range map[string]bool{
		"o/r:docs/**:ann": true, "o/r:docs/a*/x.md:ann": true,
		"o/*:docs/**:ann": false, "o/r:docs/**": false, "o/r:**:ann": false, "o/r:*/x:ann": false, "o/r:/docs:ann": false,
		"o/r:docs/../x:ann": false, "o/r:docs/a**:ann": false, "o/r:docs/{a,b}:ann": false, "o/r:docs/**:a b": false,
		"o/r:a/**/b/**/c/**/d/**:ann": false,
	} {
		if _, err := parseArea(entry); (err == nil) != valid {
			t.Errorf("%q: %v", entry, err)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"docs/**", "docs/x.md", true}, {"docs/**", "cmd/**", false}, {"docs/*/x", "docs/**", true}, {"docs/a", "docs/b*", false}} {
		if got := overlap(c.a, c.b); (got != "") != c.want {
			t.Errorf("overlap(%q, %q) = %q", c.a, c.b, got)
		}
	}
}
