package main

// pendinglabel_test.go — issue #8120's defect class: a read of "is a human decision still
// owed" that compares a label with the one current spelling (labelNeedsDecision) instead of
// going through hasPendingDecision / pendingDecisionOn / isPendingDecisionLabel, which also
// know the legacy spelling. Such a read silently treats a legacy-labelled issue as undecided
// or as no decision item at all.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// singleSpellingReads returns one entry per call in src that passes labelNeedsDecision to a
// label comparison (hasLabel, itemHasLabel, EqualFold).
func singleSpellingReads(t *testing.T, name string, src any) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	var hits []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := ""
		switch f := call.Fun.(type) {
		case *ast.Ident:
			fn = f.Name
		case *ast.SelectorExpr:
			fn = f.Sel.Name
		}
		if fn != "hasLabel" && fn != "itemHasLabel" && fn != "EqualFold" {
			return true
		}
		for _, arg := range call.Args {
			if id, ok := arg.(*ast.Ident); ok && id.Name == "labelNeedsDecision" {
				hits = append(hits, fset.Position(call.Pos()).String())
			}
		}
		return true
	})
	return hits
}

// regression: #8120
func TestPendingReadsUseAlias(t *testing.T) {
	// Positive control: the matcher must flag a planted single-spelling read, or a broken
	// matcher would report the package clean.
	const plant = "package main\nfunc f(it item) bool { return hasLabel(it, labelNeedsDecision) }\n"
	if got := singleSpellingReads(t, "plant.go", plant); len(got) != 1 {
		t.Fatalf("positive control: the matcher found %d planted reads, want 1", len(got))
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("could-not-check: no package sources found (%v)", err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("could-not-check: %v", err)
		}
		for _, hit := range singleSpellingReads(t, file, src) {
			t.Errorf("%s compares a label with %s alone; use hasPendingDecision, pendingDecisionOn "+
				"or isPendingDecisionLabel so the legacy %s spelling is read too",
				hit, labelNeedsDecision, labelDecisionNeeded)
		}
	}
}
