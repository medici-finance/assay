package arch_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Defect class: a liveness check that stops at signal 0 reads a zombie (exited,
// unreaped) as running. Each function below sends signal 0 and says why that is
// safe there; any other probe asks procstate.GroupEmpty or deskkit.ProcessStart.
var signalZeroAllowed = map[string]string{
	"loopadmin/procstate/group_unix.go:GroupEmpty":             "reads member states after the probe",
	"tools/desk/cmd/cellctl/status.go:pidAlive":                "asks deskkit.ProcessStart after the probe",
	"tools/desk/internal/deskkit/lockproc_darwin.go:procAlive": "its caller procInfo reads SZOMB after the probe",
	"tools/desk/internal/deskkit/lockproc_other.go:procStart":  "no process state is readable on these platforms",
}

// zeroSignal reports whether e spells signal 0.
func zeroSignal(e ast.Expr) bool {
	if lit, ok := e.(*ast.BasicLit); ok {
		return lit.Value == "0"
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Signal" && zeroSignal(call.Args[0])
}

// sendsSignalZero matches syscall.Kill / unix.Kill with signal 0,
// Process.Signal(syscall.Signal(0)) and an exec of `kill -0`.
func sendsSignalZero(call *ast.CallExpr) bool {
	var literals []string
	for _, a := range call.Args {
		if lit, ok := a.(*ast.BasicLit); ok {
			literals = append(literals, lit.Value)
		}
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, _ := sel.X.(*ast.Ident)
	switch sel.Sel.Name {
	case "Kill":
		return pkg != nil && (pkg.Name == "syscall" || pkg.Name == "unix") && len(call.Args) == 2 && zeroSignal(call.Args[1])
	case "Signal":
		// The conversion syscall.Signal(0) is itself a "Signal" call; only a
		// method taking a signal is a probe.
		return len(call.Args) == 1 && !zeroLiteral(call.Args[0]) && zeroSignal(call.Args[0])
	case "Command", "CommandContext":
		joined := strings.Join(literals, " ")
		return strings.Contains(joined, `"kill" "-0"`)
	}
	return false
}

func zeroLiteral(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Value == "0"
}

// signalZeroSites lists file:function for every signal-0 probe in the non-test
// Go files under each root, keyed by the root's repository path.
func signalZeroSites(roots map[string]string) ([]string, error) {
	found := map[string]bool{}
	for prefix, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if name := d.Name(); path != root && (name == "testdata" || name == "vendor" || name == "node_modules" || strings.HasPrefix(name, ".")) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			for _, decl := range f.Decls {
				owner := ""
				if fn, ok := decl.(*ast.FuncDecl); ok {
					owner = fn.Name.Name
				}
				ast.Inspect(decl, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok && sendsSignalZero(call) {
						found[prefix+"/"+filepath.ToSlash(rel)+":"+owner] = true
					}
					return true
				})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sites := make([]string, 0, len(found))
	for s := range found {
		sites = append(sites, s)
	}
	sort.Strings(sites)
	return sites, nil
}

// regression: #9215
func TestSignalZeroProbes(t *testing.T) {
	sites, err := signalZeroSites(map[string]string{"tools/desk": "../..", "loopadmin": "../../../../loopadmin"})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, s := range sites {
		seen[s] = true
		if signalZeroAllowed[s] == "" {
			t.Errorf("R-zombie-liveness: %s probes with signal 0, which a zombie answers (%s)", s, registerHint)
		}
	}
	for s := range signalZeroAllowed {
		if !seen[s] {
			t.Errorf("R-zombie-liveness: stale allow entry %s", s)
		}
	}

	// Positive control: every spelling planted in a scratch tree is reported.
	root := t.TempDir()
	src := `package p
func group(id int)  { _ = syscall.Kill(-id, 0) }
func pid(id int)    { _ = unix.Kill(id, syscall.Signal(0)) }
func handle()       { _ = p.Signal(syscall.Signal(0)) }
func shell(s string) { _ = exec.Command("kill", "-0", s).Run() }
func stop(id int)   { _ = syscall.Kill(id, syscall.SIGTERM) }
`
	if err := os.WriteFile(filepath.Join(root, "p.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := signalZeroSites(map[string]string{"plant": root})
	want := "plant/p.go:group plant/p.go:handle plant/p.go:pid plant/p.go:shell"
	if err != nil || strings.Join(got, " ") != want {
		t.Fatalf("positive control: got %v (%v), want %s", got, err, want)
	}
}
