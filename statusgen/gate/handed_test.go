package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Work that landed in parts is delivered and handed on once the last one is in, also when that brought only
// the pages.
func TestHandedInParts(t *testing.T) {
	named := []string{"src/a.go", "src/b.go", "docs/a.md"}
	type land struct {
		file   string
		part   bool // the brief calls it a part
		undone bool
	}
	a, b, pages := land{"src/a.go", true, false}, land{"src/b.go", true, false}, land{"docs/a.md", false, false}
	for name, c := range map[string]struct {
		files []string
		lands []land
		never bool // the brief calls one a part that did not land
		want  fact.Result
	}{
		"code, then its pages":           {named, []land{a, pages}, false, fact.Pass},
		"code twice, then the pages":     {named, []land{a, b, pages}, false, fact.Pass},
		"pages twice":                    {named, []land{a, {"docs/c.md", true, false}, pages}, false, fact.Pass},
		"nothing calls the first a part": {named, []land{{"src/a.go", false, false}, pages}, false, fact.Pass}, // the first is the whole
		"no code":                        {named, []land{{"docs/c.md", true, false}, pages}, false, fact.Fail},
		"the code was taken back":        {named, []land{{"src/a.go", true, true}, pages}, false, fact.Fail},
		"half of the code was":           {named, []land{a, {"src/b.go", true, true}, pages}, false, fact.Fail},
		"the pages came first":           {named, []land{pages, a}, false, fact.Fail},
		"the pages came between":         {named, []land{a, pages, b}, false, fact.Fail},
		"a part is not in":               {named, []land{a, pages}, true, fact.Fail},
		"pages that it does not name":    {named, []land{a, {"docs/b.md", false, false}}, false, fact.Fail},
		"it names no pages":              {named[:2], []land{a, pages}, false, fact.Fail},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Files = c.files })
		var parts []any
		part := func(pr int) {
			parts = append(parts, map[string]any{"in": repo + "#" + fmtInt(int64(pr)), "covers": "partial"})
		}
		undone := map[*tree.Commit]bool{}
		for _, l := range c.lands {
			m := w.deliver(b, builder)
			m.Files, m.Code = []string{l.file}, l.file[:3] == "src"
			if undone[m] = l.undone; l.part {
				part(m.PR)
			}
		}
		if c.never {
			part(9999)
		}
		b.Meta = map[string]any{"delivery": parts}
		w.SinceBy(func(_ *tree.Brief, at *tree.Commit) (tree.Since, error) {
			if undone[at] {
				return tree.Since{Revision: 1, Undone: "back"}, nil
			}
			return tree.Since{Revision: 1}, nil
		})
		if got, _, detail := New(w.Tree).Handed(b); got != c.want {
			t.Errorf("%s: %s %s, want %s", name, got, detail, c.want)
		}
		if v := Decide(w.Tree, b.ID, fact.Implemented); (v.Result == fact.Pass) != (c.want == fact.Pass) && len(parts) > 0 {
			t.Errorf("%s: the gate says %s (%+v), and who builds on it hears %s", name, v.Result, v.Reasons, c.want)
		}
	}
}
