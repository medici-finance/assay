package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The class (#7095): a verb that ends a role session without ending what that session started.
// What a session started can only be listed while its supervisor runs, so every function that
// reaches a role teardown lists it first (recordRoleSessions, or the per-role recordSession
// probe), or is named here with why it does not have to.
var teardownAllowed = map[string]string{
	"down.go:cmdDown":                  "hands closeCockpits to downRoles, which lists before it runs it",
	"cadence.go:stopCadences":          "the STOP primitive over every role; its callers list first",
	"lifecycle.go:liveLifecycleProbes": "wires the stop and the listing into the probes; Stop orders them",
}

var teardownCalls = map[string]bool{
	"closeCockpits": true, "stopCadences": true, "stopRoleCadence": true, "stopCadence": true,
}

// unlistedTeardowns returns the functions in one source file that reach a role teardown with no
// listing of the sessions before it.
func unlistedTeardowns(name string, src any) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		var listed, ended token.Pos
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			teardown := teardownCalls[sel.Sel.Name]
			if x, ok := sel.X.(*ast.SelectorExpr); ok && x.Sel.Name == "cockpit" && sel.Sel.Name == "Close" {
				teardown = true
			}
			if teardown && (!ended.IsValid() || sel.Pos() < ended) {
				ended = sel.Pos()
			}
			if s := sel.Sel.Name; (s == "recordRoleSessions" || s == "recordSession") && (!listed.IsValid() || sel.Pos() < listed) {
				listed = sel.Pos()
			}
			return true
		})
		if ended.IsValid() && (!listed.IsValid() || listed > ended) {
			out = append(out, filepath.Base(name)+":"+fn.Name.Name)
		}
	}
	return out, nil
}

// regression: #7095
func TestTeardownClassGuard(t *testing.T) {
	files, err := os.ReadDir(".")
	must(t, err)
	scanned, seen := 0, map[string]bool{}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		scanned++
		sites, err := unlistedTeardowns(f.Name(), nil)
		must(t, err)
		for _, s := range sites {
			seen[s] = true
			if _, ok := teardownAllowed[s]; !ok {
				t.Errorf("%s ends a role session without listing what it started first — call recordRoleSessions before the teardown (down_sessions.go)", s)
			}
		}
	}
	if scanned == 0 {
		t.Fatal("no source scanned")
	}
	for s := range teardownAllowed {
		if !seen[s] {
			t.Errorf("allow-list entry %s matches no unlisted teardown; remove it", s)
		}
	}
	// Positive control: each shape of an unlisted teardown, and a listing that comes too late.
	sites, err := unlistedTeardowns("planted.go", `package main
func (c *Cell) a() { _ = c.stopCadences() }
func (l *interimLifecycle) b() { _ = l.probes.cockpit.Close(rec) }
func (c *Cell) late() { c.closeCockpits(""); c.recordRoleSessions(nil) }
func (c *Cell) fine() { s := c.recordRoleSessions(nil); c.closeCockpits(""); _ = s }
`)
	must(t, err)
	if got := strings.Join(sites, " "); got != "planted.go:a planted.go:b planted.go:late" {
		t.Fatalf("positive control: %q", got)
	}
}
