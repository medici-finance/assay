package installtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/cachequiet"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

func TestMain(m *testing.M) {
	cachequiet.Isolate()
	os.Exit(gitquiet.Run(m))
}

// The hooks come from the test's own folder, and from nowhere once it is empty.
func TestHooksComeFromTheOwnFolder(t *testing.T) {
	old, git := readHookConfig, resolveGit
	t.Cleanup(func() { readHookConfig, resolveGit = old, git })
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	defer Install()()
	if plan, err := deskkit.HookDryRunLine(deskkit.HookBeforeRun); err != nil || plan != "HOOK before_run: none" {
		t.Fatalf("an empty installation: %q, %v", plan, err)
	}
	made, err := filepath.Glob(filepath.Join(os.TempDir(), "desk-install-*"))
	if err != nil || len(made) != 1 {
		t.Fatalf("folders made: %v, %v", made, err)
	}
	if err := os.Mkdir(filepath.Join(made[0], "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(made[0], "etc", "hooks.yaml"), []byte("before_run: exit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if plan, err := deskkit.HookDryRunLine(deskkit.HookBeforeRun); err != nil || plan != "HOOK before_run: would run" {
		t.Fatalf("a hook in the own folder: %q, %v", plan, err)
	}
	if git, err := resolveGit(); err != nil || filepath.Base(git) != "git" {
		t.Fatalf("git: %q, %v", git, err)
	}
}

// Everything but the namespace is still the real rule.
func TestOwnedByKeepsTheRule(t *testing.T) {
	dir, me := t.TempDir(), uint32(os.Getuid())
	file := filepath.Join(dir, "tool")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := OwnedBy(me)(file); err != nil {
		t.Skipf("the folders above the temporary one do not pass here: %v", err)
	}
	if err := OwnedBy(me + 1)(file); err == nil {
		t.Error("another owner was accepted")
	}
	if err := os.Chmod(file, 0o622); err != nil {
		t.Fatal(err)
	}
	if err := OwnedBy(me)(file); err == nil {
		t.Error("a file that others may write was accepted")
	}
}

func TestOnlyTestsUseIt(t *testing.T) {
	const self = "github.com/medici-finance/assay/tools/desk/internal/installtest"
	users := 0
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range f.Imports {
			if strings.Trim(i.Path.Value, `"`) != self {
				continue
			}
			if users++; !strings.HasSuffix(p, "_test.go") {
				t.Errorf("%s is no test and imports %s", p, self)
			}
		}
		return nil
	})
	if err != nil || users == 0 {
		t.Errorf("%d files import it, %v", users, err)
	}
}

// hooked are the variables that only a test may assign, by folder, with what each starts as.
var hooked = map[string]struct{ name, starts string }{
	"cmd/deskdispatch":        {"resolveChild", "dispatchExecutable"},
	"cmd/deskgit":             {"systemGit", "deskkit.SystemGit"},
	"cmd/deskrebaseline":      {"systemGit", "deskkit.SystemGit"},
	"internal/gitmaintenance": {"resolveGit", "deskkit.SystemGit"},
	"internal/deskkit":        {"readHookConfig", ""}, // a function literal
}

// touches says where a file declares the variable, as "package = value", and where it does anything
// with it but call it.
func touches(f *ast.File, name string) (out []string) {
	text := func(e ast.Expr) string {
		switch e := e.(type) {
		case *ast.Ident:
			return e.Name
		case *ast.SelectorExpr:
			if x, ok := e.X.(*ast.Ident); ok {
				return x.Name + "." + e.Sel.Name
			}
		}
		return ""
	}
	fine := map[*ast.Ident]bool{}
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.VAR {
			for _, s := range g.Specs {
				v := s.(*ast.ValueSpec)
				if len(v.Names) == 1 && v.Names[0].Name == name && len(v.Values) == 1 {
					fine[v.Names[0]] = true
					out = append(out, "starts as "+text(v.Values[0]))
				}
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if i, ok := n.Fun.(*ast.Ident); ok {
				fine[i] = true
			}
		case *ast.Ident:
			if n.Name == name && !fine[n] {
				out = append(out, "is used other than by a call")
			}
		}
		return true
	})
	for _, g := range f.Comments {
		for _, c := range g.List {
			if strings.HasPrefix(c.Text, "//go:linkname") && strings.Contains(c.Text, name) {
				out = append(out, "is linked by name")
			}
		}
	}
	return out
}

func TestOnlyTestsAssignTheHooks(t *testing.T) {
	parse := func(name string, src any) *ast.File {
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for dir, v := range hooked {
		files, err := filepath.Glob(filepath.Join("../..", dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range files {
			if !strings.HasSuffix(p, "_test.go") {
				got = append(got, touches(parse(p, nil), v.name)...)
			}
		}
		if want := "starts as " + v.starts; len(got) != 1 || got[0] != want {
			t.Errorf("%s: %s %q, want only %q", dir, v.name, got, want)
		}
	}
	const start = "package p\nvar systemGit = deskkit.SystemGit\n"
	for what, src := range map[string]string{
		"assigned":           start + "func init() { systemGit = nil }",
		"assigned with more": start + "func f() { var err error; systemGit, err = g(); _ = err }",
		"its address taken":  start + "func f() { p := &systemGit; *p = nil }",
		"another start":      "package p\nvar systemGit = other",
		"linked":             start + "//go:linkname x example.org/p.systemGit\nvar x func()",
	} {
		if got := touches(parse("p.go", src), "systemGit"); len(got) == 1 && got[0] == "starts as deskkit.SystemGit" {
			t.Errorf("%s: not seen", what)
		}
	}
	if got := touches(parse("p.go", start+"func f() { systemGit() }"), "systemGit"); len(got) != 1 {
		t.Errorf("a call: %q", got)
	}
}

// No shipped file but this package's reaches into deskkit or gitmaintenance by name.
func TestOnlyThisPackageLinksByName(t *testing.T) {
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || filepath.Dir(p) == filepath.Join("..", "..", "internal", "installtest") {
			return err
		}
		body, err := os.ReadFile(p)
		if links(string(body)) {
			t.Errorf("%s links by name", p)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
	const link = "//go:linkname other example.org/p.systemGit\n"
	for src, want := range map[string]bool{
		link + "var other func()":                        true,
		"var (\n\t" + link + "\tother func()\n)":         true,
		"var (\n  " + link + "  other func()\n)":         true,
		"// see //go:linkname\nvar text = `go:linkname`": false,
	} {
		if links(src) != want {
			t.Errorf("%q: want %v", src, want)
		}
	}
}

// links says whether a file has a go:linkname directive. The compiler takes one after white space too.
func links(src string) bool {
	for line := range strings.Lines(src) {
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "//go:linkname") {
			return true
		}
	}
	return false
}
