package cachetest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// --- class guard ------------------------------------------------------------------

// name is a package-level function or variable, or a method, which goes by its bare name. pkg is
// the import path; a package's tests are part of it.
type name struct{ pkg, name string }

// uses is what a module's source says: which names each name mentions, and the strings of its tests.
type uses struct {
	module  string
	of      map[name][]name
	strings map[string][]string // of the test files, by package
	tests   map[string]bool     // packages with tests
}

// readUses reads the module at root. testdata, vendor and dot directories are not packages.
func readUses(root, module string) (uses, error) {
	u := uses{module, map[name][]name{}, map[string][]string{}, map[string]bool{}}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (d.Name() == "testdata" || d.Name() == "vendor" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			return err
		}
		u.add(path.Join(module, filepath.ToSlash(rel)), file, strings.HasSuffix(p, "_test.go"))
		return nil
	})
	return u, err
}

func (u uses) add(pkg string, file *ast.File, test bool) {
	imported := map[string]string{}
	for _, imp := range file.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		local := path.Base(p)
		if imp.Name != nil {
			local = imp.Name.Name
		}
		imported[local] = p
	}
	if test {
		u.tests[pkg] = true
	}
	note := func(from string, body ast.Node) {
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				to := name{pkg, n.Sel.Name} // a method, perhaps one of this package
				if x, ok := n.X.(*ast.Ident); ok && imported[x.Name] != "" {
					to.pkg = imported[x.Name]
				}
				u.of[name{pkg, from}] = append(u.of[name{pkg, from}], to)
			case *ast.Ident:
				u.of[name{pkg, from}] = append(u.of[name{pkg, from}], name{pkg, n.Name})
			case *ast.BasicLit:
				if s, err := strconv.Unquote(n.Value); test && n.Kind == token.STRING && err == nil {
					u.strings[pkg] = append(u.strings[pkg], s)
				}
			}
			return true
		})
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Body != nil {
				note(d.Name.Name, d.Body)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if v, ok := spec.(*ast.ValueSpec); ok {
					for _, value := range v.Values {
						note(v.Names[0].Name, value)
					}
				}
			}
		}
	}
}

// reaching is every name from which target is reached.
func (u uses) reaching(target name) map[name]bool {
	by := map[name][]name{}
	for from, tos := range u.of {
		for _, to := range tos {
			by[to] = append(by[to], from)
		}
	}
	got := map[name]bool{target: true}
	for todo := []name{target}; len(todo) > 0; {
		n := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, from := range by[n] {
			if !got[from] {
				got[from] = true
				todo = append(todo, from)
			}
		}
	}
	return got
}

var (
	builtCommand = regexp.MustCompile(`^(?:\./cmd|\.\.|.*/cmd)/([a-z0-9-]+)$`)
	anyCommand   = regexp.MustCompile(`^\./cmd/(?:\.\.\.)?$`) // all of them, or one whose name is put behind it
)

// unisolated is every package whose tests can reach the user cache directory and whose TestMain does
// not come to isolate: one that mentions what reaches it, or that builds a command whose main does.
// It also returns all packages that can, so that a scan which matches nothing shows. What a test
// reaches through an interface, or in a command that it names in another way, is not seen.
func (u uses) unisolated(isolate name) (missing, all []string) {
	reach, safe := u.reaching(name{"os", "UserCacheDir"}), u.reaching(isolate)
	can := map[string]bool{}
	for n := range reach {
		can[n.pkg] = true
	}
	for pkg := range u.tests {
		builds := slices.ContainsFunc(u.strings[pkg], func(s string) bool {
			m := builtCommand.FindStringSubmatch(s)
			return anyCommand.MatchString(s) || m != nil && reach[name{u.module + "/cmd/" + m[1], "main"}]
		})
		if pkg == isolate.pkg || !can[pkg] && !builds {
			continue
		}
		rel := "." + strings.TrimPrefix(pkg, u.module)
		all = append(all, rel)
		if !safe[name{pkg, "TestMain"}] {
			missing = append(missing, rel)
		}
	}
	slices.Sort(missing)
	slices.Sort(all)
	return missing, all
}

// TestCacheTestsAreIsolated is the class guard: a package whose tests can reach the user cache
// directory calls Isolate in its TestMain, or in the fixture that its TestMain installs.
func TestCacheTestsAreIsolated(t *testing.T) {
	const module = "github.com/medici-finance/assay/tools/desk"
	u, err := readUses(filepath.Join("..", ".."), module)
	if err != nil {
		t.Fatal(err)
	}
	missing, all := u.unisolated(name{module + "/internal/cachetest", "Isolate"})
	for _, want := range []string{"./cmd/deskwt", "./cmd/deskclaim", "./cmd/cellctl", "./internal/deskkit"} {
		if !slices.Contains(all, want) {
			t.Errorf("the scan does not find %s, whose tests reach the cache directory; it finds %v", want, all)
		}
	}
	if len(missing) > 0 {
		t.Errorf("the tests of these packages can write to, and clear, the real cache directory; call cachetest.Isolate in TestMain:\n  %s", strings.Join(missing, "\n  "))
	}
	t.Logf("can reach it: %v", all)
}

// TestIsolationGuardControl plants a module with one package of each kind.
func TestIsolationGuardControl(t *testing.T) {
	const m = "example.com/m"
	u := uses{m, map[name][]name{}, map[string][]string{}, map[string]bool{}}
	for file, src := range map[string]string{
		"kit/kit.go":          `import "os"; func keep() { _, _ = os.UserCacheDir() }; func Check() { new(store).save() }; type store struct{}; func (*store) save() { keep() }; func Other() {}`,
		"cmd/tool/main.go":    `import "example.com/m/kit"; var check = kit.Check; func main() { check() }`,
		"cmd/tool/m_test.go":  `import ct "example.com/m/cachetest"; func install() { ct.Isolate("") }; func TestMain() { install() }`,
		"cmd/quiet/main.go":   `import "example.com/m/kit"; func main() { kit.Other() }`,
		"cmd/quiet/m_test.go": `func TestMain() {}`,
		"calls/a_test.go":     `import k "example.com/m/kit"; func TestA() { k.Check() }`,
		"builds/a_test.go":    `func TestA() { build("../tool") }; func TestMain() {}`,
		"builds2/a_test.go":   `import "example.com/m/cachetest"; func TestA() { build("./cmd/tool") }; func unused() { cachetest.Isolate("") }; func TestMain() {}`,
		"joins/a_test.go":     `func TestA() { build("./cmd/" + name) }; func TestMain() {}`,
		"names/a_test.go":     `func TestA() { build("../quiet", "../../cmd", "tool") }`,
		"untested/a.go":       `import "example.com/m/kit"; func A() { kit.Check() }`,
	} {
		f, err := parser.ParseFile(token.NewFileSet(), file, "package p; "+src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(file, err)
		}
		u.add(path.Join(m, path.Dir(file)), f, strings.HasSuffix(file, "_test.go"))
	}
	missing, all := u.unisolated(name{m + "/cachetest", "Isolate"})
	if got := strings.Join(missing, " "); got != "./builds ./builds2 ./calls ./joins" || len(all) != 5 || !slices.Contains(all, "./cmd/tool") {
		t.Errorf("the guard names %q of %v, want builds builds2 calls joins of those and cmd/tool", got, all)
	}
}
