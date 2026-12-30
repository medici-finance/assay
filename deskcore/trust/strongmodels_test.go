package trust

import (
	"slices"
	"testing"
)

func TestStrongModels(t *testing.T) {
	for raw, want := range map[string]struct {
		names    []string
		problems int
	}{
		"":                             {},
		" , ":                          {},
		"Oak-7, vendor/elm-2[1m]":      {[]string{"oak-7", "vendor/elm-2[1m]"}, 0},
		"oak-7,OAK-7":                  {[]string{"oak-7"}, 1},
		"oak-*,*,oak?,=oak,.oak,elm-2": {[]string{"elm-2"}, 5},
	} {
		if got, problems := StrongModels(raw); !slices.Equal(got, want.names) || len(problems) != want.problems {
			t.Errorf("%q: %v, %q", raw, got, problems)
		}
	}
	m, _ := StrongModels("oak-7")
	for name, want := range map[string]bool{"oak-7": true, " Oak-7 ": true, "oak-7b": false, "oak": false, "": false, "oak-7,elm": false} {
		if m.Has(name) != want || Models(nil).Has(name) {
			t.Errorf("%q", name)
		}
	}
}
