package record

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func TestEdited(t *testing.T) {
	one := "| 01 | [One](brief-01-one.md) | 0 | S | todo | — | — |\n"
	stale := "| 02 | [Old title](brief-02-two.md) | 0 | S | todo | — | — |\n"
	three := "| 03 | [Three](./brief-03-three.md) | 1 | M | todo |  | — |\n"
	page := func(rows ...string) string {
		return "# Alpha\n\n<!-- statusgen:briefs:begin -->\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n" + strings.Join(rows, "") + "<!-- statusgen:briefs:end -->\n"
	}
	state := strings.Replace(one, "todo", "done", 1)
	for name, c := range map[string]struct {
		now          string
		native, kept []string // the rows edited where records are the state, and where the table still is
	}{
		"nothing":                         {page(one, stale), nil, nil},
		"the text around it":              {"More.\n" + page(one, stale), nil, nil},
		"a new row as newbrief writes it": {page(one, stale, three), nil, nil},
		"rendered again":                  {page(one, strings.Replace(stale, "Old title", "Two", 1), three), nil, nil},
		"a title":                         {page(strings.Replace(one, "One", "Mine", 1), stale), []string{"01"}, []string{"01"}},
		"a wave and an effort":            {page(strings.Replace(one, "0 | S", "1 | L", 1), stale), []string{"01"}, []string{"01"}},
		"a state":                         {page(state, stale), []string{"01"}, nil},
		"a row taken out":                 {page(one), []string{"02"}, []string{"02"}},
		"a false row above":               {page(strings.Replace(one, "One", "Mine", 1), one, stale), []string{"01"}, []string{"01"}},
		"a false row below":               {page(one, strings.Replace(one, "One", "Mine", 1), stale), []string{"01"}, []string{"01"}},
		"a row twice":                     {page(one, one, stale), []string{"01"}, []string{"01"}},
		"a row without a number":          {page(one, stale, "|  | Mine | 0 | S | todo | — | — |\n"), []string{"|  | Mine | 0 | S | todo | — | — |"}, []string{"|  | Mine | 0 | S | todo | — | — |"}},
		"a line of text":                  {page(one, stale, "All is well.\n"), []string{"All is well."}, []string{"All is well."}},
		"another header":                  {strings.Replace(page(one, stale), "| Wave | Effort |", "| Effort | Wave |", 1), []string{"#", "01", "02"}, []string{"#", "01", "02"}},
		"a row of no brief":               {page(one, stale, "| 09 | Nine | 0 | S | todo | — | — |\n"), []string{"09"}, []string{"09"}},
	} {
		s := &tree.Stream{Name: "alpha", Board: "generated"}
		for i, title := range []string{"One", "Two", "Three"} {
			num := "0" + string(rune('1'+i))
			b := &tree.Brief{ID: fact.ID("alpha/" + num), Name: "alpha/" + num, Title: title, Wave: i / 2, Effort: []string{"S", "S", "M"}[i],
				Path: "docs/streams/alpha/brief-" + num + "-" + strings.ToLower(title) + ".md"}
			b.State.Status = fact.Todo
			s.Briefs = append(s.Briefs, b)
		}
		for _, native := range []bool{true, false} {
			want := c.kept
			if s.Native = native; native {
				want = c.native
			}
			if got, err := Edited(page(one, stale), c.now, s); err != nil || !slices.Equal(got, want) {
				t.Errorf("%s, native %v: %v %v, want %v", name, native, got, err, want)
			}
		}
	}
}
