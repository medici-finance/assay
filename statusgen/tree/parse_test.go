package tree

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestParseRef(t *testing.T) {
	for in, want := range map[string]Ref{
		"a-b/07":              {ID: "a-b/07"},
		"a/12a":               {ID: "a/12a"},
		"a:07":                {ID: "a/07"},
		"a:b-07@3":            {ID: "a/07", Rev: 3},
		"r:a/07":              {Repo: "r", ID: "a/07"},
		"c:r:a:07":            {Cell: "c", Repo: "r", ID: "a/07"},
		"c:r:a/07":            {Cell: "c", Repo: "r", ID: "a/07"},
		"a/n-issue-9":         {ID: "a/n-issue-9"},
		"#4":                  {Issue: 4},
		"o/n#4":               {Repo: "o/n", Issue: 4},
		"c:r:a:m-02@1":        {Cell: "c", Repo: "r", Milestone: "a:m-02", Rev: 1},
		"":                    {},
		"a":                   {},
		"a/x":                 {},
		"a/7":                 {},
		"a/12345":             {},
		"a/12ab":              {},
		"a/issue-0":           {},
		"a/1234b":             {ID: "a/1234b"},
		"A/07":                {},
		"a/07@":               {},
		"a/07@x":              {},
		"#x":                  {},
		"a:b:c:d:07":          {},
		"see a/07 for more":   {},
		"a/07/09":             {},
		"o/n#999999999999999": {},
	} {
		got, ok := ParseRef(in)
		if ok != (want != Ref{}) || ok && got != want {
			t.Errorf("%q: %+v %v, want %+v", in, got, ok, want)
		}
	}
}

func TestCells(t *testing.T) {
	for in, want := range map[string]string{
		"[T](f.md)":          "T",
		"[a [b](c) d](f.md)": "b",
		"see [x](y) and":     "x",
		"no link":            "no link",
		"odd ](":             "odd ](",
		"[T [x]](f_(1).md)":  "T [x]",
	} {
		if got := unlink(in); got != want {
			t.Errorf("unlink(%q) = %q, want %q", in, got, want)
		}
	}
	if c := fact.Cells(`| a \| b || c |`); len(c) != 3 || c[0] != `a \| b` || c[1] != "" {
		t.Errorf("%q", c)
	}
}

func TestSplit(t *testing.T) {
	for in, want := range map[string][2]string{
		"---\na: 1\n---\nbody\n":     {"a: 1", "body\n"},
		"---\r\na: 1\r\n---\r\nb":    {"a: 1", "b"},
		"---\n---\n":                 {"", ""},
		"--- \na: 1\n--- \nx\n---\n": {"a: 1", "x\n---\n"},
		"---\na: |\n  ---\n---\nx":   {"a: |\n  ---", "x"}, // a command that writes a page
	} {
		if f, b, err := split(in); err != nil || f != want[0] || b != want[1] {
			t.Errorf("%q: %q %q %v", in, f, b, err)
		}
	}
	for _, in := range []string{"", "text", "---\na: 1\n", "---\na: 1\n ---\n"} {
		if _, _, err := split(in); err == nil {
			t.Errorf("%q has no frontmatter", in)
		}
	}
}

// A reference into another cell is no brief of this repository, whatever its alias says.
func TestLocalKeepsToItsCell(t *testing.T) {
	tr := &Tree{Repo: "o/n", Reg: Registers{Cell: "acme", Self: "app", Aliases: map[string]Alias{"app": {Repo: "o/n"}, "two": {Repo: "o/n"}, "far": {Repo: "o/far"}}}}
	for ref, want := range map[string]bool{
		"a/01": true, "app:a/01": true, "two:a:b-01": true, "acme:app:a:01": true, "acme:two:a/01": true,
		"else:app:a:01": false, "else:two:a:b-01": false, "acme:far:a:01": false, "far:a/01": false, "a:m-01@1": false,
	} {
		if id, ok := tr.Local(ref); ok != want || ok && id != "a/01" {
			t.Errorf("%s: %q %v, want %v", ref, id, ok, want)
		}
	}
	tr.Reg.Cell = ""
	if _, ok := tr.Local("else:app:a:01"); ok {
		t.Error("a cell is named, and nobody knows which one this is")
	}
}
