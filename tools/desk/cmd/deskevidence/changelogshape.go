package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// changelogDir is the flat per-PR fragment directory (changelog/README.md). Its
// fragment names say which PR wrote them, never which brief owns them.
const changelogDir = "changelog"

// hideNewFragments re-resolves a bare changelog directory declaration against
// the Evidence tree with newFragmentsHidden, replacing that one shape (#9442).
// Every other declaration keeps the exact Source-versus-Evidence comparison.
func hideNewFragments(after *deskkit.DeclaredScope, declarations []string, evidence, source deskkit.OutcomeTree) error {
	if !slices.Contains(declarations, changelogDir) {
		return nil
	}
	scope, err := deskkit.ResolveDeclaredScope([]string{changelogDir}, newFragmentsHidden(evidence, source))
	if err != nil {
		return err
	}
	maps.Copy(after.Shapes, scope.Shapes)
	return nil
}

// newFragmentsHidden is the Evidence tree as the changelog shape reads it. Every
// merged PR adds a fragment, so a brief declaring the directory would otherwise
// see its shape change whenever ANY PR lands between Source and Evidence, and no
// fresh run could outpace that. Fragment names cannot be attributed to a brief,
// so the brief's OWN new flat fragment is hidden too; a brief that must pin its
// fragment names it literally (PathKind is not filtered). Its listings omit
// exactly the regular-file flat fragments absent at Source. A removed or
// re-kinded member, a nested, non-fragment, symlink or gitlink member, and every
// literal declaration's kind still compare exactly.
func newFragmentsHidden(evidence, source deskkit.OutcomeTree) newMembersHidden {
	return newMembersHidden{evidence, source, func(f string) (bool, error) {
		if !isFlatFragment(f) {
			return false, nil
		}
		return isRegularFile(evidence, f)
	}}
}

// isFlatFragment reports whether p is a flat changelog fragment: a .md file
// directly under changelog/, other than the register. It is a deliberate subset
// of what the release aggregator reads: dotfiles are excluded, failing closed.
func isFlatFragment(p string) bool {
	name, ok := strings.CutPrefix(p, changelogDir+"/")
	return ok && !strings.Contains(name, "/") && strings.HasSuffix(name, ".md") &&
		name != "README.md" && !strings.HasPrefix(name, ".")
}

// modeTree is an OutcomeTree that also reports a path's git file mode.
type modeTree interface {
	PathMode(rel string) (string, error)
}

// isRegularFile reports whether rel is a regular file (mode 100644 or 100755) in
// tree. A tree that cannot report modes answers false, so nothing is hidden.
func isRegularFile(tree deskkit.OutcomeTree, rel string) (bool, error) {
	mt, ok := tree.(modeTree)
	if !ok {
		return false, nil
	}
	mode, err := mt.PathMode(rel)
	if err != nil {
		return false, err
	}
	return mode == "100644" || mode == "100755", nil
}

// newMembersHidden is the Evidence tree as a shape comparison reads it over a
// directory that unrelated landings append to (#9439, #9442). Its listings omit
// each member that hide selects AND that was absent at Source; PathKind and
// ReadFile are never filtered, so a literal declaration's kind compares exactly.
type newMembersHidden struct {
	evidence deskkit.OutcomeTree
	source   deskkit.OutcomeTree
	hide     func(string) (bool, error)
}

func (t newMembersHidden) PathKind(rel string) (string, error) { return t.evidence.PathKind(rel) }

func (t newMembersHidden) ReadFile(rel string) ([]byte, error) { return t.evidence.ReadFile(rel) }

func (t newMembersHidden) ListFiles(rel string) ([]string, error) {
	all, err := t.evidence.ListFiles(rel)
	if err != nil {
		return nil, err
	}
	kept := make([]string, 0, len(all))
	for _, f := range all {
		hidden, err := t.hide(f)
		if err != nil {
			return nil, err
		}
		if hidden {
			kind, err := t.source.PathKind(f)
			if err != nil {
				return nil, err
			}
			if kind == "" {
				continue
			}
		}
		kept = append(kept, f)
	}
	return kept, nil
}
