package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func rawAuditSites(name string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		return nil, err
	}
	var sites []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || (filepath.Base(name) == "statusgen.go" && fn.Name.Name == "statusgenAudit") {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			index := -1
			switch target := call.Fun.(type) {
			case *ast.SelectorExpr:
				if owner, ok := target.X.(*ast.Ident); ok && owner.Name == "exec" {
					switch target.Sel.Name {
					case "Command":
						index = 0
					case "CommandContext":
						index = 1
					}
				}
			case *ast.Ident:
				switch target.Name {
				case "execCommand":
					index = 0
				case "installedCommand":
					index = 1
				}
			}
			if index >= 0 && len(call.Args) > index {
				if lit, ok := call.Args[index].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if value, _ := strconv.Unquote(lit.Value); value == "statusgen" {
						sites = append(sites, fset.Position(call.Pos()).String())
					}
				}
			}
			return true
		})
	}
	return sites, nil
}

// regression: #4823
func TestAuditChildConstruction(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot enumerate production callers: %v", err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sites, err := rawAuditSites(name, src)
		if err != nil || len(sites) != 0 {
			t.Errorf("raw audit child bypasses custody: %v (parse=%v)", sites, err)
		}
	}
	// Positive control: a second caller outside the adapter must be detected.
	plant := []byte(`package main
import "os/exec"
func secondSite() { exec.Command("statusgen", "verifyclosure") }
func thirdSite() { installedCommand(nil, "statusgen", "verifyclosure") }
`)
	if sites, err := rawAuditSites("second.go", plant); err != nil || len(sites) != 2 {
		t.Fatalf("second caller was not detected: %v (%v)", sites, err)
	}
}

// regression: #4823
func TestAuditCannotExecuteRows(t *testing.T) {
	cmd := statusgenAudit(context.Background(), closureAudit("verifyrun"), "example-root", childOptions{acceptanceForge: true}, "--brief", "example.md")
	if !deskkit.IsUnverifiable(cmd.Err) {
		t.Fatal("row executor received an approval audit command")
	}
}

// regression: #4823
func TestFlipApprovalKeepsRole(t *testing.T) {
	for _, loop := range []string{"worker-desk", "verify-desk"} {
		t.Run(loop, func(t *testing.T) {
			flSetup(t)
			t.Setenv("DESK_LOOP", loop)
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			root := flRoot(t)
			flGit(t, root, "remote", "add", "origin", "https://github.com/example-org/tracker.git")
			mints := 0
			mintTokenFn = func(repo string) (deskkit.RoleCredential, error) {
				if repo != "example-org/tracker" {
					t.Fatalf("wrong approval subject: %s", repo)
				}
				mints++
				ghToken = "fixture-minted"
				return deskkit.RoleCredential{Token: ghToken, Resolution: deskkit.ForgeResolution{Kind: deskkit.ForgeGitHub}}, nil
			}
			code := flRun(root, "--acceptance-forge", "--dry-run")
			wantCode, wantMints := deskkit.ExitOK, 1
			if loop == "worker-desk" {
				wantCode, wantMints = deskkit.ExitRefused, 0
			}
			if code != wantCode || mints != wantMints {
				t.Fatalf("flip code=%d mints=%d; want code=%d mints=%d", code, mints, wantCode, wantMints)
			}
			flUnchanged(t, root)
		})
	}
}

// regression: #4823
func TestApprovalForgeCustody(t *testing.T) {
	old := resolveAuditTool
	t.Cleanup(func() { resolveAuditTool = old })
	resolveAuditTool = func(string) (string, error) { return os.DevNull, nil }
	for forge, ok := range map[deskkit.ForgeKind]bool{deskkit.ForgeGitLab: true, "": false} {
		options := fixtureAuditOptions(true, "fixture-foreign", forge)
		for _, kind := range []closureAudit{auditLint, auditBrief, auditClosure, auditFlip, auditVerdict, auditDecision} {
			cmd := statusgenAudit(context.Background(), kind, "example-root", options)
			if ok != (cmd.Err == nil) || !ok && !deskkit.IsUnverifiable(cmd.Err) {
				t.Errorf("%s with a credential for forge %q: %v", kind, forge, cmd.Err)
			}
			for _, given := range slices.Concat(cmd.Env, cmd.Args) {
				if strings.Contains(given, "fixture-foreign") {
					t.Errorf("%s: the approval child was given the foreign credential in %.20q", kind, given)
				}
			}
		}
	}
}

// regression: #8680
func TestAuditResolverRefusal(t *testing.T) {
	old := resolveAuditTool
	defer func() { resolveAuditTool = old }()
	resolveAuditTool = func(string) (string, error) { return "", os.ErrPermission }
	cmd := statusgenAudit(context.Background(), auditLint, t.TempDir(), fixtureAuditOptions(true, "fixture", deskkit.ForgeGitHub))
	if cmd.Err == nil || len(cmd.Env) != 0 || cmd.Path != "" {
		t.Fatal("unverified executable received a command")
	}
	t.Setenv("PATH", "test")
	t.Setenv("UNRELATED_VAR", "test")
	const server = "GITLAB_API_BASE=https://gitlab.example.com/api/v4" // deskread asks the server that deskevidence asks
	t.Setenv("GITLAB_API_BASE", strings.TrimPrefix(server, "GITLAB_API_BASE="))
	if !slices.Contains(auditEnvironment(), server) {
		t.Error("the child does not learn which GitLab to ask")
	}
	for _, kv := range auditEnvironment() {
		if kv == "PATH=test" || strings.HasPrefix(kv, "UNRELATED_VAR=") {
			t.Errorf("unexpected child setting %s", kv)
		}
	}
}
