package cli

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

func TestOnlyOneFileHasTheNumber(t *testing.T) {
	b := &tree.Brief{ID: "a/01", Path: "docs/streams/a/brief-01-x.md"}
	for name, c := range map[string]struct {
		paths map[string]tree.PathKind
		want  string
	}{
		"nobody listed them": {nil, "is not known"},
		"one":                {map[string]tree.PathKind{b.Path: 0, "docs/streams/a/brief-02-x.md": 0, "docs/streams/b/brief-01-x.md": 0}, ""},
		"two":                {map[string]tree.PathKind{b.Path: 0, "docs/streams/a/brief-01-y.md": 0}, "more than one file is brief a/01: "},
	} {
		if err := onlyFile(&tree.Tree{Paths: c.paths}, b); (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
