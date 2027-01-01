package deskkit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/deskcore/ownprogram"
)

// The two install folders are named in both modules.
func TestInstallFolders(t *testing.T) {
	if ownprogram.Pinned != DefaultDeskToolsBin || ownprogram.Hotfix != filepath.Join(DefaultHotfixOverlay, "bin") {
		t.Errorf("%s, %s", ownprogram.Pinned, ownprogram.Hotfix)
	}
	if _, err := ProgramIn(t.TempDir(), "missing", "linux"); !IsRefused(err) {
		t.Errorf("a missing program: %v", err)
	}
}

const (
	installedReason = "found in the root-owned install folder: the package gives its start function that way"
	presentReason   = "asks only whether it is there; the start itself resolves in the root-owned install folder"
	readsReason     = "reads and shows the board, holds no token and refuses nothing"
	writerReason    = "hands text to a writer that takes its own token and makes its own checks"
	setupReason     = "sets up a session or a checkout on the machine of the person who runs it"
	adviceReason    = "reports on the machine; the same check runs again in CI"
)

// startsByName is every place that still finds one of our programs by its name, with the reason. A
// tool that holds a token, or that guards something, does not belong here: it uses OwnProgram.
var startsByName = map[string]string{
	"cmd/deskdispatch/dispatch.go:deskclaim-ref":     installedReason,
	"cmd/deskdispatch/dispatch.go:deskdecision":      installedReason,
	"cmd/deskdispatch/dispatch.go:deskroster":        installedReason,
	"cmd/deskdispatch/dispatch.go:deskwt":            installedReason,
	"cmd/deskdispatch/dispatch.go:statusgen":         installedReason,
	"cmd/deskdispatch/receiptpickup.go:statusgen":    installedReason,
	"cmd/deskdispatch/recordedruling.go:statusgen":   installedReason,
	"cmd/deskdispatch/reviewworktree.go:deskwt":      installedReason,
	"cmd/deskdispatch/runchecks.go:statusgen":        installedReason,
	"cmd/deskevidence/decisiongate.go:statusgen":     presentReason,
	"cmd/deskevidence/flip.go:statusgen":             presentReason,
	"cmd/deskevidence/lintdiff.go:statusgen":         presentReason,
	"cmd/deskevidence/verdictgate.go:statusgen":      presentReason,
	"cmd/deskevidence/verifiedgate.go:statusgen":     presentReason,
	"cmd/deskboard/nextup.go:statusgen":              readsReason,
	"cmd/deskinbox/flow.go:deskboard":                readsReason,
	"cmd/deskinbox/flow.go:statusgen":                readsReason,
	"cmd/deskinbox/html.go:deskboard":                readsReason,
	"cmd/deskinbox/html.go:statusgen":                readsReason,
	"cmd/deskinbox/show_gate.go:statusgen":           readsReason,
	"cmd/deskreconcile/realexec.go:statusgen":        readsReason,
	"cmd/scanloop/lane.go:statusgen":                 readsReason,
	"internal/briefstore/decisions.go:statusgen":     readsReason,
	"cmd/scanloop/monitor.go:deskmonitor":            readsReason,
	"cmd/deskboot/alarm.go:deskfile":                 writerReason,
	"cmd/deskrebaseline/open.go:deskpr":              writerReason,
	"cmd/deskreconcile/realexec.go:deskpr":           writerReason,
	"cmd/desksupervise/actions.go:deskfile":          writerReason,
	"cmd/scanloop/lane.go:deskfile":                  writerReason,
	"cmd/scanloop/lane.go:deskpr":                    writerReason,
	"internal/commsqueue/quarantine.go:deskfile":     writerReason,
	"internal/deskfilestub/deskfilestub.go:deskfile": writerReason,
	"cmd/cellctl/gc.go:deskwt":                       setupReason,
	"cmd/cellctl/upgrade.go:cellctl":                 setupReason,
	"cmd/cellctl/upgrade_look.go:deskboot":           setupReason,
	"cmd/cellctl/upgrade_look.go:statusgen":          setupReason,
	"cmd/deskboot/boot.go:cellctl":                   setupReason,
	"cmd/deskboot/boot.go:deskroster":                setupReason,
	"cmd/deskboot/boot.go:deskwt":                    setupReason,
	"internal/deskkit/migrate.go:statusgen":          setupReason,
	"cmd/deskpreflight/main.go:leaksweep":            adviceReason,
	"cmd/deskpreflight/main.go:statusgen":            adviceReason,
}

// startCalls are the functions, by name, through which the desk tools start or look up a program.
var startCalls = regexp.MustCompile(`(?i)^(command|commandcontext|lookpath|outputcmd|runcmd|runcmdenv|output|resolveflowbin|statusgenbin)$`)

func TestOurProgramsAreNotFoundByName(t *testing.T) {
	ours := map[string]bool{"statusgen": true, "leaksweep": true}
	cmds, err := os.ReadDir(filepath.Join(deskTreeRoot, "cmd"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cmds {
		ours[c.Name()] = true
	}
	found := map[string]bool{}
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(deskTreeRoot, top), func(dir string, d os.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
			if err != nil {
				return err
			}
			pkg := map[string]*ast.File{}
			for _, path := range paths {
				if strings.HasSuffix(path, "_test.go") {
					continue
				}
				if pkg[path], err = parser.ParseFile(token.NewFileSet(), path, nil, 0); err != nil {
					return err
				}
			}
			for key := range nameStarts(pkg, ours) {
				found[key] = true
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for key := range found {
		if startsByName[key] == "" {
			t.Errorf("%s finds one of our programs by its name, and any program on PATH can carry that name. Take it from the install folder: deskkit.OwnProgram", key)
		}
	}
	for key := range startsByName {
		if !found[key] {
			t.Errorf("%s is listed and no longer there; remove the line", key)
		}
	}
}

// nameStarts are the "file:program" pairs of a package that hand one of ours, as a literal or a
// constant, to a function that starts or looks up a program.
func nameStarts(pkg map[string]*ast.File, ours map[string]bool) map[string]bool {
	consts := map[string]string{}
	word := func(e ast.Expr) string {
		if l, ok := e.(*ast.BasicLit); ok && l.Kind == token.STRING {
			s, _ := strconv.Unquote(l.Value)
			return strings.TrimSuffix(s, ".exe")
		}
		if id, ok := e.(*ast.Ident); ok {
			return consts[id.Name]
		}
		return ""
	}
	for _, f := range pkg {
		ast.Inspect(f, func(n ast.Node) bool {
			if v, ok := n.(*ast.ValueSpec); ok {
				for i, val := range v.Values {
					if s := word(val); s != "" && i < len(v.Names) {
						consts[v.Names[i].Name] = s
					}
				}
			}
			return true
		})
	}
	out := map[string]bool{}
	for path, f := range pkg {
		rel, _ := filepath.Rel(deskTreeRoot, path)
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch fn := c.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			}
			if !startCalls.MatchString(name) {
				return true
			}
			for _, a := range c.Args[:min(4, len(c.Args))] {
				if w := word(a); ours[w] {
					out[filepath.ToSlash(rel)+":"+w] = true
				}
			}
			return true
		})
	}
	return out
}

// The search itself: it sees a literal and a constant, and leaves OwnProgram and other programs alone.
func TestNameStartsSees(t *testing.T) {
	src := `package p
const helper = "desktoken"
func f() {
	exec.Command("deskpr", "x")
	lookPath(helper)
	runCmd("", "deskfile.exe")
	deskkit.OwnProgram("deskwt")
	exec.Command("git")
}`
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(deskTreeRoot, "p.go"), src, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours := map[string]bool{"desktoken": true, "deskpr": true, "deskfile": true, "deskwt": true}
	got := nameStarts(map[string]*ast.File{filepath.Join(deskTreeRoot, "p.go"): f}, ours)
	if len(got) != 3 || !got["p.go:desktoken"] || !got["p.go:deskpr"] || !got["p.go:deskfile"] {
		t.Errorf("%v", got)
	}
}
