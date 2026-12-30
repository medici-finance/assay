package briefstore

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// hashedChecks names each function of a package that has checks in its hands and makes a digest with
// a hash package, itself or through a function of the package that does. A yes and a run are kept for the digest
// that statusgen gives a check; a second way to make it would one day differ, and then a yes counts
// for the wrong question.
func hashedChecks(files []*ast.File) []string {
	type fn struct{ checks, hashes bool }
	fns, calls := map[string]*fn{}, map[string][]string{}
	for _, f := range files {
		hash, briefs := map[string]bool{}, false // the checks of a pull request are another thing
		for _, im := range f.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			briefs = briefs || strings.Contains(p, "assay/statusgen/") || strings.HasSuffix(p, "internal/briefstore")
			if name := filepath.Base(p); strings.HasPrefix(p, "crypto/sha") || p == "crypto/md5" || strings.HasPrefix(p, "hash/") {
				if im.Name != nil {
					name = im.Name.Name
				}
				hash[name] = true
			}
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			name := fd.Name.Name // methods of one name count as one: too strict rather than too lax
			if fns[name] == nil {
				fns[name] = &fn{}
			}
			ast.Inspect(fd, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SelectorExpr:
					pkg, _ := x.X.(*ast.Ident)
					switch {
					case pkg != nil && hash[pkg.Name]:
						fns[name].hashes = true
					case briefs && x.Sel.Name == "Checks", x.Sel.Name == "Question", pkg != nil && pkg.Name == "fact" && x.Sel.Name == "Check":
						fns[name].checks = true
					}
				case *ast.CallExpr:
					switch c := x.Fun.(type) {
					case *ast.Ident:
						calls[name] = append(calls[name], c.Name)
					case *ast.SelectorExpr:
						if pkg, ok := c.X.(*ast.Ident); ok && pkg.Obj != nil { // a method of a local value
							calls[name] = append(calls[name], c.Sel.Name)
						}
					}
				}
				return true
			})
		}
	}
	var out []string
	for name, f := range fns {
		if f.checks && (f.hashes || slices.ContainsFunc(calls[name], func(c string) bool { return fns[c] != nil && fns[c].hashes })) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func TestOnlyStatusgenMakesTheDigestOfACheck(t *testing.T) {
	pkgs := map[string][]*ast.File{}
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() && d.Name() == "testdata" {
			if err != nil {
				return err
			}
			return filepath.SkipDir
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		pkgs[filepath.Dir(p)] = append(pkgs[filepath.Dir(p)], f)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) < 50 {
		t.Errorf("read only %d packages", len(pkgs))
	}
	for dir, files := range pkgs {
		for _, name := range hashedChecks(files) {
			t.Errorf("%s: %s makes a digest of checks: use Asked, ChecksDigest or Digest of statusgen/fact", dir, name)
		}
	}
}

func TestHashedChecksPlant(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"itself", `func a(c fact.Check) { sha256.Sum256([]byte(c.Run)) }`, "a"},
		{"through a helper", `func a(b tree.Brief) { sum(b.Checks) }; func sum(v any) { h.Sum256(nil) }`, "a"},
		{"through a method", `func a(b tree.Brief) { var w W; w.sum(b.Checks) }; func (W) sum(v any) { sha256.New() }`, "a"},
		{"the question", `func (W) a(c C) { sha512.Sum512(enc(c.Question())) }`, "a"},
		{"with statusgen's own", `func a(c fact.Check) { fact.Digest(c); c.Asked() }`, ""},
		{"another text", `func a(b []byte) { sha256.Sum256(b) }; func c(b tree.Brief) { use(b.Checks) }`, ""},
	} {
		src := "package p\nimport (\n\"github.com/medici-finance/assay/statusgen/fact\"\n\"crypto/sha256\"\n\"crypto/sha512\"\nh \"crypto/sha256\"\n)\n" + strings.ReplaceAll(tc.body, "; func", "\nfunc")
		f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := strings.Join(hashedChecks([]*ast.File{f}), ","); got != tc.want {
			t.Errorf("%s: found %q, want %q", tc.name, got, tc.want)
		}
	}
}
