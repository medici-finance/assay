package board

import (
	"fmt"
	"path"
	"strings"

	"github.com/medici-finance/assay/statusgen/tree"
)

// target resolves a brief ref here or in a sibling checkout. The string says why it could not.
func target(t *tree.Tree, r tree.Ref) (*tree.Brief, string) {
	if r.Cell != "" {
		return nil, "it is in another cell"
	}
	if r.Repo == "" {
		if b := t.ByID[r.ID]; b != nil {
			return pinned(b, r)
		}
		return nil, "no such brief in this repository"
	}
	a, ok := t.Reg.Aliases[r.Repo]
	switch {
	case !ok:
		return nil, "alias " + r.Repo + " is not in docs/streams/graph-repos.yaml"
	case a.Unpublished || a.Repo == "":
		return nil, "alias " + r.Repo + " names a repository this tree does not publish"
	case a.Streams == nil:
		why := a.Why
		if why == "" {
			why = "no checkout of " + path.Base(a.Repo) + " next to this one"
		}
		return nil, why
	}
	for _, s := range a.Streams {
		if s.Name != r.ID.Stream() {
			continue
		}
		for _, b := range s.Briefs {
			if b.ID == r.ID {
				return pinned(b, r)
			}
		}
	}
	return nil, "no such brief in " + a.Repo
}

// pinned: a reference may ask for one version of a brief, and another one does not stand in for it.
func pinned(b *tree.Brief, r tree.Ref) (*tree.Brief, string) {
	if r.Rev != 0 && r.Rev != b.Revision {
		return nil, fmt.Sprintf("version %d is asked for, and the brief has version %d", r.Rev, b.Revision)
	}
	return b, ""
}

// issueRef reports whether s names a forge issue somebody can open.
func issueRef(s string) bool {
	if i := strings.Index(s, "/issues/"); i >= 0 {
		s = s[i+len("/issues/"):]
		return s != "" && digit(s[0])
	}
	i := strings.IndexByte(s, '#')
	return i >= 0 && i+1 < len(s) && digit(s[i+1])
}

func digit(c byte) bool { return c >= '0' && c <= '9' }
