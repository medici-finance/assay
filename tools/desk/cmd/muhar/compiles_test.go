package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
)

// Defect class: a mutation lands but does not compile, for example because it leaves a variable
// unused. muhar reports COULD_NOT_MUTATE for it, so its guard is never tested. The anchor check in
// anchors_test.go cannot see that, and most specs run in no workflow.
//
// The check below type-checks every planted Go edit in memory, together with the tests of its package.
// It builds and runs nothing, so it can run on every PR.
//
// It is not the compiler. It does not see an initialisation cycle through a function of another file, a
// changed build constraint, a fault in a go:embed or go:linkname line, a function without a body, a test
// function with a wrong signature, or a function body in another package that the edit breaks. And it
// reports an edit that imports a package which the unchanged source does not depend on.

// specEdit is one planted Go edit: the file, its new content and where the edit begins and ends in
// the old content.
type specEdit struct {
	spec, name, file string
	old, mutated     []byte
	start, end       int
}

var specTagsRe = regexp.MustCompile(`-tags[ =]+['"]?([\w,]+)`)

// goEdits returns the Go edits of every muhar spec under root, grouped by the module directory of the
// edited file and the build tags of the spec's test command.
func goEdits(root string) (map[[2]string][]specEdit, error) {
	groups := map[[2]string][]specEdit{}
	err := walkSpecFiles(root, func(rel, modDir string, s spec, err error) {
		if err != nil || modDir == "" || s.Test == "" {
			return // not a spec muhar can run; TestSpecAnchorsLand reports the first two
		}
		tags := ""
		if m := specTagsRe.FindStringSubmatch(s.Test); m != nil {
			tags = m[1]
		}
		for _, m := range append([]Mutation{s.Control}, s.Mutations...) {
			file := m.File
			if !filepath.IsAbs(file) {
				file = filepath.Join(modDir, file)
			}
			mod, ok := moduleDir(root, filepath.Dir(file))
			src, err := os.ReadFile(file)
			if !ok || err != nil || !strings.HasSuffix(file, ".go") {
				continue // no Go, or reported by TestSpecAnchorsLand
			}
			mutated, err := applyEdit(string(src), m)
			if err != nil {
				continue
			}
			at := strings.Index(string(src), m.Old)
			key := [2]string{mod, tags}
			groups[key] = append(groups[key], specEdit{rel, m.Name, file, src, []byte(mutated), at, at + len(m.Old)})
		}
	})
	return groups, err
}

// noBodyRe matches the errors that only leaving out function bodies causes.
var noBodyRe = regexp.MustCompile(`imported (as \S+ )?and not used|missing function body|must have a body`)

type listedPackage struct {
	ImportPath, Dir, ForTest string
	Standard                 bool
	GoFiles, CgoFiles        []string
	ImportMap                map[string]string
	Module                   *struct{ GoVersion string }
}

// typeChecker type-checks the packages of one `go list -deps -test` from source. Packages that are
// only imported are checked without their function bodies.
//
// The maps are filled before the edits of a directory are checked, and only read while that happens at
// the same time for several of them.
type typeChecker struct {
	fset  *token.FileSet
	pkgs  map[string]*listedPackage
	std   map[string]*types.Package // shared between modules
	done  map[string]*types.Package
	files map[string]*ast.File // without function bodies
	whole map[string]*ast.File
}

func listPackages(modDir, tags string, dirs []string) (map[string]*listedPackage, error) {
	args := []string{"list", "-e", "-deps", "-test", "-tags=" + tags, "-json=ImportPath,Dir,ForTest,Standard,GoFiles,CgoFiles,ImportMap,Module"}
	cmd := exec.Command("go", append(args, dirs...)...)
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOOS=linux", "CGO_ENABLED=0")
	startIn(cmd, modDir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list in %s: %w: %s", modDir, err, stderr.String())
	}
	pkgs := map[string]*listedPackage{}
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		p := &listedPackage{}
		if err := dec.Decode(p); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, err
		}
		pkgs[p.ImportPath] = p
	}
}

func (c *typeChecker) parse(path string, bodies bool) (*ast.File, error) {
	cache := c.files
	if bodies {
		cache = c.whole
	}
	if f := cache[path]; f != nil {
		return f, nil
	}
	f, err := parser.ParseFile(c.fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	if !bodies {
		dropBodies(f)
	}
	cache[path] = f
	return f, nil
}

func dropBodies(f *ast.File) {
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			fn.Body = nil
		}
	}
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// imported returns the package for an import path as `go list` names it, checked from source.
func (c *typeChecker) imported(path string) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	p := c.pkgs[path]
	if p == nil {
		return nil, fmt.Errorf("%s is not listed", path)
	}
	cache := c.done
	if p.Standard {
		cache = c.std
	}
	if t := cache[path]; t != nil {
		return t, nil
	}
	var files []*ast.File
	for _, name := range p.GoFiles {
		f, err := parser.ParseFile(c.fset, absIn(p.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		dropBodies(f)
		files = append(files, f)
	}
	t, _ := c.check(p, files) // errors here show up where the package is used
	cache[path] = t
	return t, nil
}

func absIn(dir, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(dir, name)
}

// check type-checks one package and returns every error.
func (c *typeChecker) check(p *listedPackage, files []*ast.File) (*types.Package, []types.Error) {
	var errs []types.Error
	conf := types.Config{
		Sizes: types.SizesFor("gc", runtime.GOARCH),
		Error: func(err error) {
			var te types.Error
			if errors.As(err, &te) {
				errs = append(errs, te)
			}
		},
		Importer: importerFunc(func(path string) (*types.Package, error) {
			if mapped := p.ImportMap[path]; mapped != "" {
				path = mapped
			}
			return c.imported(path)
		}),
	}
	if p.Module != nil && p.Module.GoVersion != "" {
		conf.GoVersion = "go" + p.Module.GoVersion
	}
	path, _, _ := strings.Cut(p.ImportPath, " ")
	t, _ := conf.Check(path, c.fset, files, nil)
	return t, errs
}

// problem type-checks p with the given files replaced and returns the first error, or "". Function
// bodies of the other files are read only when all is set. The errors that leaving them out causes
// there are not reported.
func (c *typeChecker) problem(p *listedPackage, changed map[string][]byte, all bool) (*types.Package, string) {
	var files []*ast.File
	for _, name := range p.GoFiles {
		path := absIn(p.Dir, name)
		var f *ast.File
		var err error
		if src, ok := changed[path]; ok {
			f, err = parser.ParseFile(c.fset, path, src, parser.SkipObjectResolution)
		} else {
			f, err = c.parse(path, all)
		}
		if err != nil {
			return nil, err.Error()
		}
		files = append(files, f)
	}
	t, errs := c.check(p, files)
	for _, e := range errs {
		pos := c.fset.Position(e.Pos)
		if _, ok := changed[pos.Filename]; !ok && !all && noBodyRe.MatchString(e.Msg) {
			continue
		}
		return t, fmt.Sprintf("%s:%d: %s", filepath.Base(pos.Filename), pos.Line, e.Msg)
	}
	return t, ""
}

// outline describes everything that the types of another file of the package, or of another package, can
// depend on in t. The value of a constant is part of it: an array index or a case needs it.
func outline(t *types.Package) string {
	var b strings.Builder
	for _, name := range t.Scope().Names() {
		o := t.Scope().Lookup(name)
		fmt.Fprintln(&b, types.ObjectString(o, nil))
		if c, ok := o.(*types.Const); ok {
			fmt.Fprintln(&b, c.Val().ExactString())
		}
		if tn, ok := o.(*types.TypeName); ok && !tn.IsAlias() {
			if named, ok := tn.Type().(*types.Named); ok {
				for m := range named.Methods() {
					fmt.Fprintln(&b, types.ObjectString(m, nil))
				}
			}
		}
	}
	return b.String()
}

// testVariants returns the packages that `go test -c` compiles for a directory: the package with its
// own test files, and the external test package if there is one.
func (c *typeChecker) testVariants(dir string) (in, external *listedPackage) {
	for _, p := range c.pkgs {
		if p.Dir != dir || strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		switch {
		case p.ForTest == "" && in == nil, p.ImportPath == p.ForTest+" ["+p.ForTest+".test]":
			in = p
		case strings.HasPrefix(p.ImportPath, p.ForTest+"_test ["):
			external = p
		}
	}
	return in, external
}

// insideFunc reports whether the edit lies in the body of one function, so that no other file can
// notice it.
func insideFunc(e specEdit) bool {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, e.file, e.old, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil &&
			fset.Position(fn.Body.Lbrace).Offset < e.start && e.end <= fset.Position(fn.Body.Rbrace).Offset {
			return true
		}
	}
	return false
}

// uncompilable returns one line per edit under root that does not compile, and the number of edits
// it checked.
func uncompilable(root string) (int, []string, error) {
	groups, err := goEdits(root)
	if err != nil {
		return 0, nil, err
	}
	std := map[string]*types.Package{}
	fset := token.NewFileSet()
	n := 0
	var problems []string
	for key, edits := range groups {
		byDir := map[string][]specEdit{}
		var names []string
		for _, e := range edits {
			dir := filepath.Dir(e.file)
			if byDir[dir] == nil {
				rel, err := filepath.Rel(key[0], dir)
				if err != nil {
					return 0, nil, err
				}
				names = append(names, "./"+filepath.ToSlash(rel))
			}
			byDir[dir] = append(byDir[dir], e)
		}
		sort.Strings(names)
		pkgs, err := listPackages(key[0], key[1], names)
		if err != nil {
			return 0, nil, err
		}
		c := &typeChecker{fset, pkgs, std, map[string]*types.Package{}, map[string]*ast.File{}, nil}
		for path := range pkgs {
			if !strings.HasSuffix(path, ".test") {
				if _, err := c.imported(path); err != nil {
					return 0, nil, err
				}
			}
		}
		for dir, edits := range byDir {
			c.whole = map[string]*ast.File{} // one directory at a time
			found, err := c.checkDir(dir, edits)
			if err != nil {
				return 0, nil, err
			}
			n += len(edits)
			problems = append(problems, found...)
		}
	}
	sort.Strings(problems)
	return n, problems, nil
}

// checkDir checks every edit of the files in one directory.
func (c *typeChecker) checkDir(dir string, edits []specEdit) ([]string, error) {
	var problems []string
	in, external := c.testVariants(dir)
	outlines := map[*listedPackage]string{}
	for _, p := range []*listedPackage{in, external} {
		if p == nil {
			continue
		}
		// The unchanged source must pass, or the answer about an edit means nothing.
		t, why := c.problem(p, nil, true)
		if why != "" {
			return nil, fmt.Errorf("the unchanged package in %s does not type-check here: %s", dir, why)
		}
		outlines[p] = outline(t)
		for _, name := range p.GoFiles {
			if _, err := c.parse(absIn(p.Dir, name), false); err != nil {
				return nil, err
			}
		}
	}
	var mu sync.Mutex
	report := func(e specEdit, why string) {
		if why != "" {
			mu.Lock()
			defer mu.Unlock()
			problems = append(problems, fmt.Sprintf("%s: %q does not compile: %s", e.spec, e.name, why))
		}
	}
	alone := func(p *listedPackage, e specEdit) string {
		changed := map[string][]byte{e.file: e.mutated}
		t, why := c.problem(p, changed, false)
		if why != "" || outline(t) == outlines[p] {
			return why
		}
		// Other files can see the edit.
		if t, why = c.problem(p, changed, true); why == "" && p == in && external != nil {
			why = c.externalProblem(in, external, t)
		}
		return why
	}
	// Edits inside functions of different files can't influence each other, so they are checked
	// together: waiting[p][i] holds at most one edit per file. Only when a batch fails is each of
	// its edits checked alone.
	var work sync.WaitGroup
	free := make(chan struct{}, runtime.GOMAXPROCS(0))
	start := func(f func()) {
		free <- struct{}{}
		work.Go(func() {
			defer func() { <-free }()
			f()
		})
	}
	waiting := map[*listedPackage][]map[string]specEdit{}
	for _, e := range edits {
		p := in
		if external != nil && contains(external, e.file) {
			p = external
		} else if in == nil || !contains(in, e.file) {
			report(e, filepath.Base(e.file)+" is not built on Linux with the tags of this spec")
			continue
		}
		if !insideFunc(e) {
			start(func() { report(e, alone(p, e)) })
			continue
		}
		i := 0
		for ; i < len(waiting[p]); i++ {
			if _, taken := waiting[p][i][e.file]; !taken {
				break
			}
		}
		if i == len(waiting[p]) {
			waiting[p] = append(waiting[p], map[string]specEdit{})
		}
		waiting[p][i][e.file] = e
	}
	for p, batches := range waiting {
		for _, batch := range batches {
			start(func() {
				changed := map[string][]byte{}
				for file, e := range batch {
					changed[file] = e.mutated
				}
				if _, why := c.problem(p, changed, false); why == "" {
					return
				}
				for _, e := range batch {
					report(e, alone(p, e))
				}
			})
		}
	}
	work.Wait()
	return problems, nil
}

func contains(p *listedPackage, file string) bool {
	for _, name := range p.GoFiles {
		if absIn(p.Dir, name) == file {
			return true
		}
	}
	return false
}

// externalProblem checks the external test package against the edited package t.
func (c *typeChecker) externalProblem(in, external *listedPackage, t *types.Package) string {
	fresh := *c
	fresh.done = map[string]*types.Package{}
	for path, p := range c.done {
		if !strings.HasSuffix(path, ".test]") {
			fresh.done[path] = p
		}
	}
	fresh.done[in.ImportPath] = t
	_, why := fresh.problem(external, nil, true)
	return why
}

// committedGoEdits counts the Go edits of the lists that git knows, by another way than goEdits: from the
// index and the plain JSON.
func committedGoEdits(t *testing.T, root string) int {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "*.json").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	n := 0
	for _, name := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			continue // deleted in this worktree
		}
		var list map[string]any
		if json.Unmarshal(raw, &list) != nil || list["test"] == nil {
			continue // no list that muhar can run
		}
		mutations, _ := list["mutations"].([]any)
		for _, m := range append(mutations, list["control"]) {
			edit, _ := m.(map[string]any)
			if file, _ := edit["file"].(string); strings.HasSuffix(file, ".go") {
				n++
			}
		}
	}
	return n
}

// TestSpecMutationsCompile is the class guard: every Go edit of every muhar spec in the repo must
// compile together with the tests of its package.
func TestSpecMutationsCompile(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("it checks the build for Linux, and the Linux job does that")
	}
	needGo(t)
	root := repoRoot(t)
	n, problems, err := uncompilable(root)
	if err != nil {
		t.Fatalf("could not check: %v", err)
	}
	if want := committedGoEdits(t, root); want == 0 || n < want {
		t.Errorf("checked %d of the %d Go edits in the committed lists: the others are stale (see TestSpecAnchorsLand), or the check loses them", n, want)
	}
	for _, p := range problems {
		t.Errorf("mutation that cannot be tested — %s", p)
	}
	t.Logf("%d Go edits checked", n)
}

// TestCompileCheckAgreesWithTheCompiler plants one edit per way to break a package, and some that
// break nothing, and asks both the check above and the build that muhar itself runs.
func TestCompileCheckAgreesWithTheCompiler(t *testing.T) {
	needGo(t)
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.22\n",
		"sub/sub.go":  "package sub\n\nfunc One() int { return 1 }\n",
		"p/a.go":      "package p\n\nimport (\n\t\"os\"\n\t\"strings\"\n)\n\nconst size = 2\n\nconst Width = 2\n\nvar words = []string{\"a\", \"b\"}\n\ntype T struct{ n int }\n\nfunc (t T) Get() int { return t.n }\n\nfunc Up(s string) string {\n\tif s == \"\" {\n\t\treturn os.Args[0]\n\t}\n\treturn strings.ToUpper(s)\n}\n\nfunc Exported() int { return size }\n\nfunc Count(n int) int { return n }\n",
		"p/b.go":      "package p\n\nimport \"example.com/m/sub\"\n\nvar table = [2]int{0: 1, size - 1: 2}\n\nfunc use() int {\n\tn := T{n: table[0]}.Get() + sub.One()\n\treturn n + len(words)\n}\n\nfunc wide() [2]int { return [2]int{0: len(words), Width - 1: 2} }\n",
		"p/tag.go":    "//go:build special\n\npackage p\n\nfunc special() int { return 1 }\n",
		"q/q.go":      "package q\n\nimport \"example.com/m/p\"\n\nfunc Make() p.T { return p.T{} }\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestIn(t *testing.T) {\n\tif use() == 0 || wide()[0] == 0 || len(Up(\"x\")) != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
		"p/x_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n\t\"example.com/m/q\"\n)\n\nfunc TestOut(t *testing.T) {\n\tvar made p.T = q.Make()\n\tif p.Exported() == 0 || made.Get() != 0 {\n\t\tt.Fatal()\n\t}\n\tswitch p.Count(1) {\n\tcase p.Width, 3:\n\t\tt.Fatal()\n\t}\n}\n",
	})
	edits := []struct {
		Mutation
		breaks bool
	}{
		{Mutation{Name: "another result", File: "p/a.go", Old: "strings.ToUpper(s)", New: "strings.ToLower(s)"}, false},
		{Mutation{Name: "another value", File: "p/a.go", Old: `{"a", "b"}`, New: `{"a"}`}, false},
		{Mutation{Name: "last use of an import", File: "p/a.go", Old: "strings.ToUpper(s)", New: "s"}, true},
		{Mutation{Name: "unused variable", File: "p/b.go", Old: "return n + len(words)", New: "return len(words)"}, true},
		{Mutation{Name: "no return", File: "p/b.go", Old: "\treturn n + len(words)\n", New: "\t_ = n\n"}, true},
		{Mutation{Name: "syntax", File: "p/b.go", Old: "return n + len(words)", New: "return n +"}, true},
		{Mutation{Name: "a constant that another file needs", File: "p/a.go", Old: "size = 2", New: "size = 9"}, true},
		{Mutation{Name: "a constant that a function of another file needs", File: "p/a.go", Old: "Width = 2", New: "Width = 1"}, true},
		{Mutation{Name: "a constant that only the external test needs", File: "p/a.go", Old: "Width = 2", New: "Width = 3"}, true},
		{Mutation{Name: "newer Go than the module says", File: "p/a.go", Old: "return n }", New: "for range func(func() bool) {} {\n\t}\n\treturn n }"}, true},
		{Mutation{Name: "something new that other files can see", File: "p/a.go", Old: "func Exported()", New: "func Extra() {}\n\nfunc Exported()"}, false},
		{Mutation{Name: "a type that another file needs", File: "p/a.go", Old: `words = []string{"a", "b"}`, New: "words = 2"}, true},
		{Mutation{Name: "a field that another file needs", File: "p/a.go", Old: "struct{ n int }", New: "struct{ n string }"}, true},
		{Mutation{Name: "a method that another file needs", File: "p/a.go", Old: "Get() int", New: "Got() int"}, true},
		{Mutation{Name: "only the test in the package needs it", File: "p/a.go", Old: "Up(s string) string {", New: "Upper(s string) string {"}, true},
		{Mutation{Name: "only the external test needs it", File: "p/a.go", Old: "Exported() int", New: "Hidden() int"}, true},
		{Mutation{Name: "in the external test", File: "p/x_test.go", Old: "p.Exported() == 0", New: "p.Exported() == \"\""}, true},
		{Mutation{Name: "in the test", File: "p/p_test.go", Old: "use() == 0", New: "use() == 1"}, false},
	}
	s := spec{Test: "go test ./p", Control: edits[0].Mutation}
	want := map[string]bool{}
	for _, e := range edits {
		s.Mutations = append(s.Mutations, e.Mutation)
		want[e.Name] = e.breaks
		planted := t.TempDir()
		if err := os.CopyFS(planted, os.DirFS(root)); err != nil {
			t.Fatal(err)
		}
		src, _ := os.ReadFile(filepath.Join(planted, e.File))
		mutated, err := applyEdit(string(src), e.Mutation)
		if err != nil {
			t.Fatal(err)
		}
		writeFiles(t, planted, map[string]string{e.File: mutated})
		cmd := exec.Command("go", "test", "-vet=off", "-c", "-o", os.DevNull, "./p")
		startIn(cmd, planted)
		if out, err := cmd.CombinedOutput(); (err != nil) != e.breaks {
			t.Fatalf("%s: the compiler says %v, want an error: %v\n%s", e.Name, err, e.breaks, out)
		}
	}
	tagged := s
	tagged.Test = "go test -tags special ./p"
	tagged.Mutations = []Mutation{
		{Name: "with its tag", File: "p/tag.go", Old: "return 1", New: "return 2"},
		{Name: "broken with its tag", File: "p/tag.go", Old: "return 1", New: `return ""`},
	}
	untagged := s
	untagged.Mutations = []Mutation{{Name: "without its tag", File: "p/tag.go", Old: "return 1", New: "return 2"}}
	want["with its tag"], want["broken with its tag"], want["without its tag"] = false, true, true
	for name, s := range map[string]spec{"mutations": s, "tagged": tagged, "untagged": untagged} {
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		writeFiles(t, root, map[string]string{name + ".json": string(raw)})
	}
	n, problems, err := uncompilable(root)
	if err != nil || n != len(edits)+3+3 {
		t.Fatalf("%d edits checked, error %v", n, err)
	}
	for name, breaks := range want {
		found := 0
		for _, p := range problems {
			if strings.Contains(p, fmt.Sprintf(": %q", name)) {
				found++
			}
		}
		if (found == 1) != breaks || found > 1 {
			t.Errorf("%s: reported %d times, breaks: %v\n%s", name, found, breaks, strings.Join(problems, "\n"))
		}
	}

	for name, files := range map[string]map[string]string{
		"a function is missing": {"sub/sub.go": "package sub\n\nfunc Two() int { return 2 }\n"},
		"an import is unused":   {"sub/sub.go": "package sub\n\nfunc One() int { return 1 }\n", "p/c.go": "package p\n\nimport \"os\"\n"},
	} {
		writeFiles(t, root, files)
		if _, _, err := uncompilable(root); err == nil {
			t.Errorf("no error when the unchanged source does not compile: %s", name)
		}
		if err := os.RemoveAll(filepath.Join(root, "p/c.go")); err != nil {
			t.Fatal(err)
		}
	}
}
