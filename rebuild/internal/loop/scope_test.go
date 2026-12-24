package loop

import (
	"slices"
	"testing"
)

func TestScopes(t *testing.T) {
	for _, c := range []struct {
		brief string
		known bool
		want  []string
	}{
		{"---\nbrief: s/01\n---\n## Context\nfiles: a/b.go, `c/`\n", true, []string{"c/"}},
		{"---\nwrite-scopes: [x/]\n---\n## Context\nfiles: a/b.go\n", true, []string{"x/"}},
		{"---\nbrief: s/01\n---\n## Context\nfiles: a/*.go, ../lib/d/e.go\n", true, []string{"a/", "../lib/d/e.go"}},
		{"---\nbrief: s/01\n---\n## Context\nnone\n", false, nil},
	} {
		got := ScopesOf("s/01", c.brief)
		var shown []string
		for _, s := range got.Scopes {
			shown = append(shown, s.String())
		}
		slices.Sort(shown)
		slices.Sort(c.want)
		if got.Known != c.known || !slices.Equal(shown, c.want) {
			t.Errorf("ScopesOf(%q) = %v %v", c.brief, got.Known, shown)
		}
	}
}

func TestOverlapWarnings(t *testing.T) {
	of := func(id, prefix string) Scoped { return Scoped{ID: id, Known: true, Scopes: []Scope{{Prefix: prefix}}} }
	got := OverlapWarnings([]Scoped{of("s/01", "a/b.go"), {ID: "s/02"}},
		[]Scoped{of("s/01", "a/"), of("s/03", "a/"), of("s/04", "ab/"), {ID: "s/05"}})
	if want := []string{"WRITE-OVERLAP: s/01 ~ s/03 on a/", "s/02: scopes: could-not-derive"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
