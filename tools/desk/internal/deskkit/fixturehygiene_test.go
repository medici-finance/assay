package deskkit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The desk-tools test suites leave nothing behind in $TMPDIR (#1195). Three shapes did:
//
//  1. a TestMain that installed the roster fixture (a private HOME under $TMPDIR) and
//     registered its cleanup with `defer`, then called os.Exit — a defer never fires past
//     os.Exit, so one fixture HOME survived per run;
//  2. a TestMain that built a fake `gh`/`desktoken` with HOME already relocated and no
//     GOMODCACHE / GOPATH / GOCACHE pin, so `go build` grew a fresh module and build cache
//     inside the fixture on every run (read-only files RemoveAll cannot delete);
//  3. a fake `desktoken` whose `worker` verb wrote its token file into the REAL temp dir
//     (os.CreateTemp("", …)), outside every fixture directory anything removes.
//
// This test is the static guard on all three, read from the test sources themselves, so a
// regression is a red run here rather than a slow disk audit. It walks every _test.go under
// cmd/ and internal/ — the same directory set the echo-coverage test walks — and it is a
// source-level check on purpose: the runtime evidence (the fixture HOME is gone after
// m.Run()) lives in each affected package's own finishFixtureRoster, which only fires if the
// package's TestMain reaches it; this test is what catches the shapes that never reach it.
func TestTestMainsLeaveNothingInTempDir(t *testing.T) {
	var files []string
	for _, root := range []string{cmdDir, filepath.Join("..", "..", "internal")} {
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(d.Name(), "_test.go") {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
	if len(files) == 0 {
		t.Fatal("no _test.go files found — the walk roots are wrong")
	}

	fset := token.NewFileSet()
	checkedMains := 0
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("cannot read %s: %v", p, err)
		}
		src := string(b)
		rel, _ := filepath.Rel(filepath.Join("..", ".."), p)

		// Shape 3: a fake desktoken must write its token under a directory a fixture removes.
		// (The literal is assembled so this file does not match itself.)
		for _, prefix := range []string{"fake-worker-token-", "fleet-harness-token-"} {
			if strings.Contains(src, `os.CreateTemp("", "`+prefix) {
				t.Errorf("%s: a fake desktoken writes %s… into the REAL temp dir; route it into the "+
					"fixture directory (os.CreateTemp(os.Getenv(\"FAKE_TOKEN_DIR\"), …)) so the "+
					"fixture's RemoveAll covers it", rel, prefix)
			}
		}

		f, err := parser.ParseFile(fset, p, b, 0)
		if err != nil {
			t.Fatalf("cannot parse %s: %v", p, err)
		}
		var testMain *ast.FuncDecl
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "TestMain" {
				testMain = fd
			}
		}
		if testMain == nil {
			continue
		}
		installsFixture := strings.Contains(src, "installFixtureRoster()")
		if !installsFixture {
			continue
		}
		checkedMains++

		// Shape 1: no `defer` in a TestMain that installs the fixture. Every such TestMain
		// exits through os.Exit (directly, or via a run function whose code it hands on), and
		// a deferred cleanup is exactly the call that never happens. The cleanup must be an
		// explicit call between m.Run() and os.Exit — the twelve packages that always did it
		// that way never leaked.
		ast.Inspect(testMain, func(n ast.Node) bool {
			if ds, ok := n.(*ast.DeferStmt); ok {
				t.Errorf("%s: TestMain defers %s — a defer never fires past os.Exit, so the roster "+
					"fixture HOME under $TMPDIR is never removed; call the cleanup explicitly "+
					"between m.Run() and os.Exit", rel, exprString(ds.Call.Fun))
			}
			return true
		})

		// Shape 2: a fake-binary build in a fixture-installing package runs with HOME relocated,
		// so unless the host's Go caches are pinned every run downloads/compiles into the fixture.
		if strings.Contains(src, `"go", "build"`) && !strings.Contains(src, "fakeBuildEnv(") {
			t.Errorf("%s: builds a fake binary with HOME relocated into the roster fixture without "+
				"fakeBuildEnv() — the build must carry the host GOMODCACHE/GOPATH/GOCACHE the fixture "+
				"pinned before HOME moved, or every run fills the fixture with a fresh cache", rel)
		}
	}
	if checkedMains < 6 {
		t.Fatalf("checked only %d fixture-installing TestMains; the six the leak audit named must all be seen", checkedMains)
	}
}

func exprString(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name + "()"
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return id.Name + "." + x.Sel.Name + "()"
		}
		return x.Sel.Name + "()"
	}
	return "a call"
}

// A fourth shape (#10416): a folder under the temp root that nothing removes. The packages that
// built their binary under test once per process made one on every run, tens of megabytes each.
// A function that calls os.MkdirTemp on the temp root must hand that folder to os.RemoveAll itself;
// a folder that has to outlive the function comes from testbin.Dir, which testbin.Run removes. The
// check reads syntax, so it does not prove the removal runs on every path.
//
// regression: #10416
func TestTempDirsAreRemoved(t *testing.T) {
	fset := token.NewFileSet()
	examined := 0
	for _, root := range []string{cmdDir, filepath.Join("..", "..", "internal")} {
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				return err
			}
			kept, n := keptTempDirs(f)
			examined += n
			for _, pos := range kept {
				t.Errorf("%s: os.MkdirTemp makes a folder under the temp root that this function never "+
					"removes; remove it here (defer or t.Cleanup), or take one that lasts the whole test "+
					"binary from testbin.Dir", fset.Position(pos))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
	if examined < 30 {
		t.Fatalf("examined only %d os.MkdirTemp calls; the walk is not reading the test sources", examined)
	}
}

// keptTempDirs returns the os.MkdirTemp calls on the temp root (an empty or literal parent, or
// os.TempDir()) whose folder the enclosing declaration never passes to os.RemoveAll, or to a
// function of the same file that passes its argument there, and how many such calls it read.
func keptTempDirs(f *ast.File) (kept []token.Pos, examined int) {
	isOS := func(e ast.Expr, name string) (*ast.CallExpr, bool) {
		call, ok := e.(*ast.CallExpr)
		if !ok || types.ExprString(call.Fun) != "os."+name {
			return nil, false
		}
		return call, true
	}
	removes := map[string]bool{"os.RemoveAll": true}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || len(fn.Type.Params.List) != 1 || len(fn.Type.Params.List[0].Names) != 1 {
			continue
		}
		param := fn.Type.Params.List[0].Names[0].Name
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok {
				if call, ok := isOS(e, "RemoveAll"); ok && types.ExprString(call.Args[0]) == param {
					removes[fn.Name.Name] = true
				}
			}
			return true
		})
	}
	for _, d := range f.Decls {
		var made []*ast.CallExpr
		into, removed := map[*ast.CallExpr]string{}, map[string]bool{}
		ast.Inspect(d, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				if call, ok := isOS(x.Rhs[0], "MkdirTemp"); ok {
					into[call] = types.ExprString(x.Lhs[0])
				}
			case *ast.CallExpr:
				if removes[types.ExprString(x.Fun)] && len(x.Args) == 1 {
					removed[types.ExprString(x.Args[0])] = true
				}
				if _, ok := isOS(x, "MkdirTemp"); ok {
					_, literal := x.Args[0].(*ast.BasicLit)
					if _, temp := isOS(x.Args[0], "TempDir"); literal || temp {
						made = append(made, x)
					}
				}
			}
			return true
		})
		examined += len(made)
		for _, call := range made {
			if !removed[into[call]] {
				kept = append(kept, call.Pos())
			}
		}
	}
	return kept, examined
}

// The rule above on sources it must and must not report, so a clean walk is not the walk of a rule
// that reports nothing.
//
// regression: #10416
func TestTempDirRuleControl(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       int
	}{
		{"built once", `once.Do(func() { d, err := os.MkdirTemp("", "x-bin-"); use(d, err) })`, 1},
		{"kept in a variable", `d, _ := os.MkdirTemp("", "x-"); kept = d`, 1},
		{"under /tmp", `d, _ := os.MkdirTemp("/tmp", "x-"); use(d)`, 1},
		{"never assigned", `use(os.MkdirTemp(os.TempDir(), "x-"))`, 1},
		{"another folder removed", `d, _ := os.MkdirTemp("", "x-"); use(d); _ = os.RemoveAll(other)`, 1},
		{"deferred", `d, _ := os.MkdirTemp("", "x-"); defer os.RemoveAll(d)`, 0},
		{"cleanup", `d, _ := os.MkdirTemp("", "x-"); t.Cleanup(func() { _ = os.RemoveAll(d) })`, 0},
		{"under an owned parent", `d, _ := os.MkdirTemp(parent, "x-"); use(d)`, 0},
		{"through a remover", `d, _ := os.MkdirTemp("", "x-"); drop(d)`, 0},
		{"through another function", `d, _ := os.MkdirTemp("", "x-"); use(d)`, 1},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "control.go", "package p\nfunc drop(dir string) { _ = os.RemoveAll(dir) }\nfunc f() { "+c.body+" }", 0)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if kept, _ := keptTempDirs(f); len(kept) != c.want {
			t.Errorf("%s: reported %d, want %d", c.name, len(kept), c.want)
		}
	}
}
