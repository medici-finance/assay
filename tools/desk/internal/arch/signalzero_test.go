package arch_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Defect class: a liveness check that stops at signal 0 reads a zombie (exited,
// unreaped) as running, and one that stops at a missing /proc record reads a
// hidden process as dead. Each function below sends signal 0 or reads such a
// record and says why that is safe there; any other probe asks
// procstate.GroupEmpty or deskkit.ProcessStart.
var signalZeroAllowed = map[string]string{
	"loopadmin/procstate/group_unix.go:GroupEmpty":                "reads member states after the probe",
	"loopadmin/procstate/state_linux.go:scan":                     "a view that may hide a process proves nothing",
	"tools/desk/internal/deskkit/lockproc_linux.go:procStartIn":   "readProc decides what a missing record means",
	"tools/desk/internal/deskkit/lockproc_linux.go:procCommandIn": "readProc decides what a missing record means",
	"tools/desk/cmd/cellctl/status.go:pidAlive":                   "asks deskkit.ProcessStart after the probe",
	"tools/desk/internal/deskkit/lockproc_darwin.go:procAlive":    "its caller procInfo reads SZOMB after the probe",
	"tools/desk/internal/deskkit/lockproc_linux.go:readProc":      "asked only when /proc has no record; an answer is could-not-check, never running",
	"tools/desk/internal/cellstop/table_linux.go:processTable":    "a process it does not show is never a stop target, and one that ran is asked of deskkit.ProcessStart",
	"tools/desk/internal/deskkit/lockproc_other.go:procStart":     "no process state is readable on these platforms",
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

// procRecord matches a string naming the /proc record of a process's state or
// command, whole or as the last element of a built path. A bare "status" is too
// common a word to count; namesProcRecord asks for /proc beside it.
var procRecord = regexp.MustCompile(`^((.*/)?(stat|comm)|/proc/.*/status)$`)

// namesProcRecord reports whether n names a /proc stat, status or comm record,
// or asks os.Stat or os.Lstat about a /proc path. It reads one expression at a
// time: a status path put together over several statements is not seen.
func namesProcRecord(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.BasicLit:
		return procRecord.MatchString(stringValue(n))
	case *ast.CallExpr, *ast.BinaryExpr:
		var proc, status bool
		ast.Inspect(n, func(part ast.Node) bool {
			if lit, ok := part.(*ast.BasicLit); ok {
				v := stringValue(lit)
				proc = proc || v == "/proc" || strings.HasPrefix(v, "/proc/")
				status = status || v == "status" || strings.HasSuffix(v, "/status")
			}
			_, body := part.(*ast.FuncLit)
			return !body
		})
		return proc && (status || asksExistence(n))
	}
	return false
}

// asksExistence matches a call of os.Stat or os.Lstat.
func asksExistence(n ast.Node) bool {
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, _ := sel.X.(*ast.Ident)
	return pkg != nil && pkg.Name == "os" && (sel.Sel.Name == "Stat" || sel.Sel.Name == "Lstat")
}

// stringValue is the value of a string literal in either quoting, else "".
func stringValue(lit *ast.BasicLit) string {
	if lit.Kind != token.STRING {
		return ""
	}
	v, _ := strconv.Unquote(lit.Value)
	return v
}

// signalZeroSites lists file:function for every signal-0 probe and every /proc
// record read in the non-test Go files under each root, keyed by the root's repository path.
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
					if call, ok := n.(*ast.CallExpr); ok && sendsSignalZero(call) || namesProcRecord(n) {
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

// regression: #9215, #9554
func TestSignalZeroProbes(t *testing.T) {
	sites, err := signalZeroSites(map[string]string{"tools/desk": "../..", "loopadmin": "../../../../loopadmin"})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, s := range sites {
		seen[s] = true
		if signalZeroAllowed[s] == "" {
			t.Errorf("R-zombie-liveness: %s probes with signal 0, which a zombie answers, or reads a /proc record, which can be hidden (%s)", s, registerHint)
		}
	}
	for s := range signalZeroAllowed {
		if !seen[s] {
			t.Errorf("R-zombie-liveness: stale allow entry %s", s)
		}
	}

	// Positive control: every spelling planted in a scratch tree is reported.
	root := t.TempDir()
	src := strings.ReplaceAll(`package p
func group(id int)  { _ = syscall.Kill(-id, 0) }
func pid(id int)    { _ = unix.Kill(id, syscall.Signal(0)) }
func handle()       { _ = p.Signal(syscall.Signal(0)) }
func shell(s string) { _ = exec.Command("kill", "-0", s).Run() }
func record(s string) { _, _ = os.ReadFile("/proc/" + s + "/stat") }
func joined(s string) { _, _ = os.ReadFile(filepath.Join("/proc", s, "comm")) }
func format(id int) { _, _ = os.ReadFile(fmt.Sprintf("/proc/%d/status", id)) }
func added(s string) { _, _ = os.ReadFile("/proc/" + s + "/status") }
func parts(s string) { _, _ = os.ReadFile(filepath.Join("/proc", s, "status")) }
func mixed(s string) { _, _ = os.ReadFile(filepath.Join("/proc", s) + "/status") }
func assigned(s string) { path := "/proc/" + s + "/status"; _, _ = os.ReadFile(path) }
func raw(s string) { _, _ = os.ReadFile('/proc/' + s + '/stat') }
func exists(s string) { _, _ = os.Stat("/proc/" + s) }
func subcommand(s string) { run("status", s) }
func other(s string) { _, _ = os.ReadFile("/proc/" + s + "/environ") }
func stop(id int)   { _ = syscall.Kill(id, syscall.SIGTERM) }
`, "'", "`")
	if err := os.WriteFile(filepath.Join(root, "p.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := signalZeroSites(map[string]string{"plant": root})
	want := "plant/p.go:added plant/p.go:assigned plant/p.go:exists plant/p.go:format plant/p.go:group plant/p.go:handle plant/p.go:joined plant/p.go:mixed plant/p.go:parts plant/p.go:pid plant/p.go:raw plant/p.go:record plant/p.go:shell"
	if err != nil || strings.Join(got, " ") != want {
		t.Fatalf("positive control: got %v (%v), want %s", got, err, want)
	}
}
