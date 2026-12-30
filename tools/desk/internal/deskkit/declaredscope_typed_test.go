package deskkit

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A typed files list names a folder with a slash. The scope of a run is resolved from what the
// reader gives back, so that has to be the declaration without one.
func TestTypedFilesListResolvesAsScope(t *testing.T) {
	got, err := BriefDeclaredFiles("---\nfiles:\n  - tools/x/\n  - tools/a.go\n  - ../one/docs/\n---\n# A brief\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"tools/x", "tools/a.go", "../one/docs"}; !slices.Equal(got, want) {
		t.Fatalf("declared %q, want %q", got, want)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tools", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools", "x", "b.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	local, _ := SplitSiblingDeclarations(got)
	scope, err := ResolveDeclaredScope(local, rootScopeTree{root: root})
	if err != nil {
		t.Fatal(err)
	}
	if scope.Shapes[InputKeyScopePrefix+"tools/x/"] == "" {
		t.Errorf("the folder has no scope: %v", scope.Shapes)
	}
}
