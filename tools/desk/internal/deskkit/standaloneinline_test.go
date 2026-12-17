package deskkit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// standaloneInlineWriteSites lists every reference to the two unexported inline-comment
// writes in shipped code, keyed by file and enclosing function. Like the reaction
// writes, they sit outside the Forge interface, so only the guarded verb may reach them.
func standaloneInlineWriteSites(t *testing.T, root string) map[string]int {
	t.Helper()
	sites := map[string]int{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "testdata", "vendor", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		for _, decl := range file.Decls {
			enclosing := "<package>"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				enclosing = fn.Name.Name
			}
			ast.Inspect(decl, func(node ast.Node) bool {
				if sel, ok := node.(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "postInlineReview", "postInlineDiscussion":
						sites[rel+":"+enclosing+":"+sel.Sel.Name]++
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sites
}

// regression: #7853
func TestInlineWriteSites(t *testing.T) {
	want := map[string]int{
		"internal/deskkit/standaloneinline.go:writeGitHubInline:postInlineReview":     2,
		"internal/deskkit/standaloneinline.go:writeGitLabInline:postInlineDiscussion": 1,
	}
	got := standaloneInlineWriteSites(t, deskTreeRoot)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("inline writes must be reached only through PublishReviewComments: got %v, want %v", got, want)
	}
}

func TestInlineWriteSitesPlanted(t *testing.T) {
	root := t.TempDir()
	const source = `package deskkit
func bypass(g *GitHubForge, l *GitLabForge) {
	_, _ = g.postInlineReview(ForgeRepo{}, 1, "", 0, nil)
	_, _ = l.postInlineDiscussion(ForgeRepo{}, 1, 0, inlinePending{})
}
var later = (*GitHubForge).postInlineReview
`
	if err := os.WriteFile(filepath.Join(root, "caller.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"caller.go:bypass:postInlineReview":     1,
		"caller.go:bypass:postInlineDiscussion": 1,
		"caller.go:<package>:postInlineReview":  1,
	}
	if got := standaloneInlineWriteSites(t, root); !reflect.DeepEqual(got, want) {
		t.Fatalf("scan missed planted inline writes: got %v, want %v", got, want)
	}
}

func TestGitLabOldLine(t *testing.T) {
	patch := "@@ -1,3 +1,4 @@\n one\n+two\n three\n four\n@@ -10,3 +11,2 @@\n ten\n-eleven\n-twelve\n+twelve!\n"
	for _, tc := range []struct {
		line, old int
		added     bool
	}{
		{line: 1, old: 1}, {line: 2, added: true}, {line: 3, old: 2}, {line: 4, old: 3},
		{line: 8, old: 7}, {line: 11, old: 10}, {line: 12, added: true}, {line: 13, old: 13},
	} {
		old, added := gitlabOldLine(patch, tc.line)
		if old != tc.old || added != tc.added {
			t.Errorf("line %d: old %d added %v, want old %d added %v", tc.line, old, added, tc.old, tc.added)
		}
	}
}
