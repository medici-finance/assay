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
	scope, err := deskkit.ResolveDeclaredScope([]string{changelogDir}, newFragmentsHidden{evidence, source})
	if err != nil {
		return err
	}
	maps.Copy(after.Shapes, scope.Shapes)
	return nil
}

// newFragmentsHidden is the Evidence tree as the changelog shape reads it. Every
// merged PR adds a fragment, so a brief declaring the directory would otherwise
// see its shape change whenever ANY PR lands between Source and Evidence, and no
// fresh run could outpace that. Its listings omit exactly the flat fragments
// (changelog/<name>.md, not README.md, not a dotfile) that were absent at Source.
// A removed or re-kinded member, a nested or non-fragment member, and every
// literal declaration's kind (PathKind is not filtered) still compare exactly.
type newFragmentsHidden struct {
	evidence deskkit.OutcomeTree
	source   deskkit.OutcomeTree
}

func (t newFragmentsHidden) PathKind(rel string) (string, error) { return t.evidence.PathKind(rel) }

func (t newFragmentsHidden) ReadFile(rel string) ([]byte, error) { return t.evidence.ReadFile(rel) }

func (t newFragmentsHidden) ListFiles(rel string) ([]string, error) {
	all, err := t.evidence.ListFiles(rel)
	if err != nil {
		return nil, err
	}
	kept := make([]string, 0, len(all))
	for _, f := range all {
		if isFlatFragment(f) {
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

// isFlatFragment reports whether p is a fragment the release aggregator reads:
// a .md file directly under changelog/, other than the register and dotfiles.
func isFlatFragment(p string) bool {
	name, ok := strings.CutPrefix(p, changelogDir+"/")
	return ok && !strings.Contains(name, "/") && strings.HasSuffix(name, ".md") &&
		name != "README.md" && !strings.HasPrefix(name, ".")
}
