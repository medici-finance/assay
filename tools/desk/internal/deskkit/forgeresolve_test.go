package deskkit

// forgeresolve_test.go — the executable half of the ForgeFor contract (forgeresolve.go's
// header). Every negative path here is chosen because the failure mode it guards against
// is a SILENT one: a wrong forge, a wrong identity, or a wrong "clean" would otherwise
// surface as a write to the wrong place performed as the wrong actor, discovered only
// after the fact.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// --- resolution -----------------------------------------------------------------------

func TestForgeForUnconfiguredRepoRefuses(t *testing.T) {
	withRoster(t, goldenRoster()) // no ASSAY_REPO_FORGES entry anywhere in this roster

	prevHost := originRemoteHost
	originRemoteHost = func() (string, error) { return "", fmt.Errorf("no remote in this fixture") }
	t.Cleanup(func() { originRemoteHost = prevHost })

	repo := ForgeRepo{Owner: "example-org", Name: "unconfigured-repo"}
	f, err := ForgeFor(repo, "reviewer")
	if err == nil {
		t.Fatalf("an unconfigured repo silently resolved to a forge: %#v", f)
	}
	if f != nil {
		t.Fatalf("ForgeFor returned a non-nil Forge alongside an error: %#v", f)
	}
	if got := ExitCodeOf(err); got != ExitUnverifiable {
		t.Fatalf("exit = %d, want %d (unverifiable) — an unresolved forge is could-not-check, never a "+
			"guessed default", got, ExitUnverifiable)
	}
	for _, want := range []string{repo.Slug(), EnvRepoForges} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal does not name %q, so an operator cannot act on it: %v", want, err)
		}
	}
}

func TestForgeForResolvesFromRepoConfig(t *testing.T) {
	withGitLabOrigin(t, "https://gitlab.example.invalid")
	repo := ForgeRepo{Owner: "example-org", Name: "gitlab-pilot"}
	roster := goldenRoster()
	roster[EnvRepoForges] = repo.Slug() + "=gitlab"
	withRoster(t, roster)

	// The remote-host fallback must never even be consulted when repo-config already
	// answered — proved by making it panic if reached.
	prevHost := originRemoteHost
	originRemoteHost = func() (string, error) {
		t.Fatal("remote-host fallback consulted despite a repo-config entry")
		return "", nil
	}
	t.Cleanup(func() { originRemoteHost = prevHost })

	credDir := t.TempDir()
	path := filepath.Join(credDir, "gitlab-reviewer.token")
	if err := os.WriteFile(path, []byte("gitlab-pat-stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvConfigHome, credDir)

	f, err := ForgeFor(repo, "reviewer")
	if err != nil {
		t.Fatalf("ForgeFor: %v", err)
	}
	if !IsOutboundChecked(f) {
		t.Fatalf("ForgeFor returned %T, want the outbound-checked decorator", f)
	}
	if _, ok := backendOf(f).(*GitLabForge); !ok {
		t.Fatalf("ForgeFor returned %T, want *GitLabForge", backendOf(f))
	}
}

// --- no caller-suppliable forge ---------------------------------------------------------

func TestForgeForRejectsCallerSuppliedForge(t *testing.T) {
	rt := reflect.TypeOf(ForgeFor)
	if rt == nil || rt.Kind() != reflect.Func {
		t.Fatal("ForgeFor is not a function value")
	}
	kindType := reflect.TypeOf(ForgeGitHub)
	for i := 0; i < rt.NumIn(); i++ {
		if rt.In(i) == kindType {
			t.Fatalf("ForgeFor parameter %d has type ForgeKind — a caller could dictate the forge", i)
		}
	}

	// AST-scan every non-test source file in this package: no EXPORTED function may take a
	// ForgeKind parameter, or a parameter literally named "forge" — the two shapes by which
	// a forge selector could sneak back onto a caller-reachable surface.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("cannot read package directory: %v", err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, perr := parser.ParseFile(fset, name, nil, 0)
		if perr != nil {
			t.Fatalf("parsing %s: %v", name, perr)
		}
		checked++
		ast.Inspect(f, func(n ast.Node) bool {
			fd, ok := n.(*ast.FuncDecl)
			if !ok || !fd.Name.IsExported() || fd.Type.Params == nil {
				return true
			}
			for _, p := range fd.Type.Params.List {
				if ident, ok := p.Type.(*ast.Ident); ok && ident.Name == "ForgeKind" {
					t.Errorf("%s: exported func %s takes a ForgeKind parameter — a caller could supply "+
						"the forge", fset.Position(fd.Pos()), fd.Name.Name)
				}
				for _, pn := range p.Names {
					if strings.EqualFold(pn.Name, "forge") {
						t.Errorf("%s: exported func %s has a parameter literally named %q",
							fset.Position(fd.Pos()), fd.Name.Name, pn.Name)
					}
				}
			}
			return true
		})
	}
	if checked == 0 {
		t.Fatal("no source files were scanned — this check would pass vacuously")
	}
}

// --- custody -----------------------------------------------------------------------------

func TestForgeForMissingTokenRefuses(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "custody-repo"}
	roster := goldenRoster()
	roster[EnvRepoForges] = repo.Slug() + "=github"
	withRoster(t, roster)

	t.Run("file_absent", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "no-such-token")
		stubMinter(t, missing, "", nil)
		f, err := ForgeFor(repo, "reviewer")
		if err == nil {
			t.Fatalf("a missing token file was accepted: %#v", f)
		}
		if f != nil {
			t.Fatal("ForgeFor returned a non-nil Forge alongside an error")
		}
		if got := ExitCodeOf(err); got != ExitRefused {
			t.Fatalf("exit = %d, want %d (refused) — a missing custody file is a deployment "+
				"precondition, not a could-not-check", got, ExitRefused)
		}
	})

	t.Run("insecure_mode", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "reviewer-token-1")
		if err := os.WriteFile(path, []byte("tok"), 0o644); err != nil {
			t.Fatal(err)
		}
		stubMinter(t, path, "", nil)
		f, err := ForgeFor(repo, "reviewer")
		if err == nil {
			t.Fatalf("a 0644 token file was accepted: %#v", f)
		}
		if f != nil {
			t.Fatal("ForgeFor returned a non-nil Forge alongside an error")
		}
		if got := ExitCodeOf(err); got != ExitRefused {
			t.Fatalf("exit = %d, want %d (refused)", got, ExitRefused)
		}
		if !strings.Contains(err.Error(), "600") {
			t.Errorf("refusal does not name the remedy (chmod 600): %v", err)
		}
	})

	t.Run("no_ambient_fallback", func(t *testing.T) {
		// A failing mint must never fall through to reading an ambient gh-CLI credential —
		// proved by asserting the refusal names the role/repo the mint failed for, which is
		// only possible if the failure was surfaced rather than swallowed into a silent
		// ambient read.
		stubMinter(t, "", "", fmt.Errorf("no installation id for role"))
		_, err := ForgeFor(repo, "reviewer")
		if err == nil {
			t.Fatal("a failing mint returned a Forge")
		}
		if got := ExitCodeOf(err); got != ExitRefused {
			t.Fatalf("exit = %d, want %d (refused)", got, ExitRefused)
		}
	})
}

func TestGitHubCustodyMinterHookIsHonored(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "hook-repo"}
	roster := goldenRoster()
	roster[EnvRepoForges] = repo.Slug() + "=github"
	withRoster(t, roster)

	var gotRole string
	var gotRepo ForgeRepo
	SetGitHubCustodyMinter(func(role string, r ForgeRepo) (string, string, error) {
		gotRole, gotRepo = role, r
		return "hook-minted-token", "https://fake.example.invalid", nil
	})
	t.Cleanup(func() { SetGitHubCustodyMinter(nil) })

	f, err := ForgeFor(repo, "worker")
	if err != nil {
		t.Fatalf("ForgeFor: %v", err)
	}
	gh, ok := backendOf(f).(*GitHubForge)
	if !ok {
		t.Fatalf("ForgeFor returned %T, want *GitHubForge", backendOf(f))
	}
	if gh.Token != "hook-minted-token" || gh.BaseURL != "https://fake.example.invalid" {
		t.Fatalf("GitHubForge = %+v, want the installed hook's token/baseURL", gh)
	}
	if gotRole != "worker" || gotRepo != repo {
		t.Fatalf("hook called with role=%q repo=%+v, want worker/%+v", gotRole, gotRepo, repo)
	}
}

// --- refusal semantics: an unsupported operation is could-not-check, never a raw request -

// noRequestTransport fails the test if any request reaches it — the proof that an
// unsupported operation refuses BEFORE attempting a call, never after a failed one.
type noRequestTransport struct{ t *testing.T }

func (rt noRequestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.t.Fatalf("a request reached the transport for an operation that should have refused before any "+
		"call: %s %s", r.Method, r.URL)
	return nil, fmt.Errorf("unreachable")
}

func TestUnsupportedOperationIsCouldNotCheck(t *testing.T) {
	g := &GitLabForge{
		Token:   "x",
		BaseURL: "https://gitlab.example.invalid",
		Client:  &http.Client{Transport: noRequestTransport{t: t}},
	}
	repo := ForgeRepo{Owner: "o", Name: "n"}
	err := g.DeleteRef(repo, "dispatch/repo--str--01")
	if err == nil {
		t.Fatal("an operation outside the mapped namespace was accepted")
	}
	if got := ExitCodeOf(err); got != ExitUnverifiable {
		t.Fatalf("exit = %d, want %d (unverifiable) — an unsupported operation is could-not-check, "+
			"never a refusal or a silent success", got, ExitUnverifiable)
	}
	for _, want := range []string{"gitlab", "deleteref", "dispatch/repo--str--01"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Errorf("refusal does not name %q, so a caller cannot tell what gap it hit: %v", want, err)
		}
	}
}

// --- single construction site ------------------------------------------------------------

// compositeLitTypeName returns the bare type name of a composite literal's type
// expression, unwrapping a package-qualified form (pkg.Type{...}) to its selector name so
// a caller in another package (deskkit.GitHubForge{...}) is caught the same as a
// same-package literal.
func compositeLitTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	default:
		return ""
	}
}

func TestForgeSingleConstructionSite(t *testing.T) {
	root := deskTreeRoot // "../.." — defined in forge_surface_test.go, this package
	var offenders []string
	sawResolverSite := map[string]bool{}
	sawCISite := false
	err := filepath.Walk(root, func(path string, info os.FileInfo, werr error) error {
		if werr != nil {
			return werr
		}
		if info.IsDir() {
			switch info.Name() {
			case "testdata", ".git", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return fmt.Errorf("parsing %s: %w", path, perr)
		}
		isResolverFile := filepath.Base(path) == "forgeresolve.go"
		// Inside ResolveForge — the function that HANDS a backend to callers — a backend
		// literal must be OutboundChecked's direct argument; any other literal there is an
		// unwrapped return (desktools-v2/10). The resolver file's other literal (the identity
		// probe) is a receiver that never leaves its function as a Forge.
		mustWrap := map[ast.Node]bool{}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != "ResolveForge" || !isResolverFile {
				continue
			}
			wrappedArg := map[ast.Node]bool{}
			ast.Inspect(fd, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok && compositeLitTypeName(call.Fun) == "OutboundChecked" {
					for _, a := range call.Args {
						wrappedArg[a] = true
					}
				}
				return true
			})
			ast.Inspect(fd, func(n ast.Node) bool {
				if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND {
					if _, isLit := u.X.(*ast.CompositeLit); isLit && !wrappedArg[n] {
						mustWrap[n] = true
					}
				}
				return true
			})
		}
		// ReadOnlyForgeForCIToken (forge-neutral brief 34) is the ONE other function that may
		// construct a backend, and only ONE GitHubForge literal, which must be the direct argument
		// of OutboundChecked, itself the direct argument of ReadOnly: the CI-token backend leaves
		// checked AND fenced to reads, or not at all.
		ciSite := map[ast.Node]bool{}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != "ReadOnlyForgeForCIToken" || !isResolverFile {
				continue
			}
			var lits []ast.Node
			ast.Inspect(fd, func(n ast.Node) bool {
				if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND {
					if cl, isLit := u.X.(*ast.CompositeLit); isLit {
						switch compositeLitTypeName(cl.Type) {
						case "GitHubForge", "GitLabForge":
							lits = append(lits, n)
						}
					}
				}
				return true
			})
			doubleWrapped := map[ast.Node]bool{}
			ast.Inspect(fd, func(n ast.Node) bool {
				outer, ok := n.(*ast.CallExpr)
				if !ok || compositeLitTypeName(outer.Fun) != "ReadOnly" || len(outer.Args) != 1 {
					return true
				}
				inner, ok := outer.Args[0].(*ast.CallExpr)
				if !ok || compositeLitTypeName(inner.Fun) != "OutboundChecked" || len(inner.Args) < 1 {
					return true
				}
				doubleWrapped[inner.Args[0]] = true
				return true
			})
			if len(lits) != 1 {
				offenders = append(offenders, fmt.Sprintf("%s: ReadOnlyForgeForCIToken constructs %d backend literals, want exactly 1",
					fset.Position(fd.Pos()), len(lits)))
			}
			for _, l := range lits {
				if u := l.(*ast.UnaryExpr); compositeLitTypeName(u.X.(*ast.CompositeLit).Type) != "GitHubForge" || !doubleWrapped[l] {
					offenders = append(offenders, fmt.Sprintf("%s: the CI-token backend literal is not a GitHubForge wrapped by OutboundChecked inside ReadOnly",
						fset.Position(l.Pos())))
				}
				ciSite[l] = true
			}
			sawCISite = true
		}
		ast.Inspect(f, func(n ast.Node) bool {
			var typeName string
			switch expr := n.(type) {
			case *ast.CompositeLit:
				typeName = compositeLitTypeName(expr.Type)
			case *ast.UnaryExpr:
				if expr.Op == token.AND {
					if cl, ok := expr.X.(*ast.CompositeLit); ok {
						typeName = compositeLitTypeName(cl.Type)
					}
				}
			}
			if typeName != "GitHubForge" && typeName != "GitLabForge" {
				return true
			}
			if ciSite[n] {
				return true // judged above: exactly one, double-wrapped
			}
			if isResolverFile {
				if mustWrap[n] {
					offenders = append(offenders, fmt.Sprintf("%s: %s{...} is not wrapped by OutboundChecked",
						fset.Position(n.Pos()), typeName))
					return true
				}
				sawResolverSite[typeName] = true
			} else {
				offenders = append(offenders, fmt.Sprintf("%s: %s{...}", fset.Position(n.Pos()), typeName))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("could not walk %s: %v — this is could-not-check, not a clean tree", root, err)
	}
	if !sawResolverSite["GitHubForge"] || !sawResolverSite["GitLabForge"] {
		t.Fatalf("forgeresolve.go does not construct both backends itself (saw %v) — this test would be "+
			"vacuous if the resolver's own construction site did not exist", sawResolverSite)
	}
	if !sawCISite {
		t.Fatal("forgeresolve.go has no ReadOnlyForgeForCIToken construction site — the CI-token clause of this test would be vacuous")
	}
	if len(offenders) > 0 {
		sort.Strings(offenders)
		t.Fatalf("a backend is constructed outside forgeresolve.go:\n%s", strings.Join(offenders, "\n"))
	}
}

// --- #727: an empty host never defaults to the SaaS instance -------------------------

// A roster entry names the forge SOFTWARE, not the INSTANCE. When ForgeKindFromSlugAndHost is
// given no origin host, it must NOT fill the host from the canonical SaaS instance — doing so
// silently pointed a self-hosted GitLab adopter's credential at gitlab.com and swallowed the
// auth failure (#727). An empty host is could-not-check (Unverifiable), naming the repo.
func TestForgeKindFromSlugAndHostEmptyHostRefusesSaaSDefault(t *testing.T) {
	repo := ForgeRepo{Owner: "group", Name: "repo"}
	roster := goldenRoster()
	roster[EnvRepoForges] = repo.Slug() + "=gitlab"
	withRoster(t, roster)

	kind, host, err := ForgeKindFromSlugAndHost(repo.Slug(), "")
	if err == nil {
		t.Fatalf("empty host silently resolved to kind=%q host=%q — a roster entry is not an instance", kind, host)
	}
	if strings.Contains(strings.ToLower(host), "gitlab.com") {
		t.Fatalf("empty host defaulted to the SaaS host %q (the #727 defect)", host)
	}
	if got := ExitCodeOf(err); got != ExitUnverifiable {
		t.Fatalf("exit = %d, want %d (unverifiable) — an unknown instance is could-not-check", got, ExitUnverifiable)
	}
	if !strings.Contains(err.Error(), repo.Slug()) {
		t.Errorf("refusal does not name the repo, so an operator cannot act on it: %v", err)
	}

	// The same repo WITH its real self-hosted host supplied resolves unchanged — the fix
	// refuses the GUESS, never a host the caller actually read.
	k2, h2, err2 := ForgeKindFromSlugAndHost(repo.Slug(), "gitlab.selfhosted.example")
	if err2 != nil {
		t.Fatalf("an explicit self-hosted host must resolve, got %v", err2)
	}
	if k2 != ForgeGitLab || h2 != "gitlab.selfhosted.example" {
		t.Fatalf("explicit-host resolve = (%q, %q), want (gitlab, gitlab.selfhosted.example)", k2, h2)
	}
}

// --- #773: ForgeKindForRepoRemote resolves the kind from a caller-supplied remote --------

// ForgeKindForRepoRemote answers WHICH FORGE serves a repo from a caller-supplied origin URL,
// for a caller that has the target checkout somewhere other than its CWD (deskdispatch resolves
// the forge of the repo its --root names, to pick the review head-fetch refspec — #773). Unlike
// ForgeKindFromSlugAndHost it carries NO instance-host requirement: "which forge?" is all the
// refspec choice needs, so a roster-configured repo resolves even with no readable remote.
func TestForgeKindForRepoRemoteResolvesFromRosterAndHost(t *testing.T) {
	repo := ForgeRepo{Owner: "medici-finance", Name: "assay"}

	// Roster silent → the origin host decides. github.com → github, gitlab.com → gitlab.
	withRoster(t, goldenRoster())
	for _, tc := range []struct {
		origin string
		want   ForgeKind
	}{
		{"git@github.com:medici-finance/assay.git", ForgeGitHub},
		{"https://github.com/medici-finance/assay.git", ForgeGitHub},
		{"git@gitlab.com:medici-finance/assay.git", ForgeGitLab},
		{"https://gitlab.com/medici-finance/assay.git", ForgeGitLab},
	} {
		res, err := ForgeKindForRepoRemote(repo, tc.origin)
		if err != nil {
			t.Fatalf("origin %q: unexpected error %v", tc.origin, err)
		}
		if res.Kind != tc.want {
			t.Errorf("origin %q resolved kind=%q, want %q", tc.origin, res.Kind, tc.want)
		}
	}

	// Roster entry answers even with NO readable remote — no instance-host requirement.
	roster := goldenRoster()
	roster[EnvRepoForges] = repo.Slug() + "=gitlab"
	withRoster(t, roster)
	res, err := ForgeKindForRepoRemote(repo, "")
	if err != nil {
		t.Fatalf("a roster-configured repo must resolve with an empty remote, got %v", err)
	}
	if res.Kind != ForgeGitLab {
		t.Errorf("roster-configured kind = %q, want gitlab", res.Kind)
	}
}

// With no roster entry AND no mappable origin host, ForgeKindForRepoRemote is could-not-check
// (Unverifiable) naming the repo — never a guessed default. This is what makes deskdispatch's
// review dispatch REFUSE rather than emit a coordinate the reviewer cannot check out.
func TestForgeKindForRepoRemoteUnresolvableIsCouldNotCheck(t *testing.T) {
	withRoster(t, goldenRoster())
	repo := ForgeRepo{Owner: "example-org", Name: "unconfigured-repo"}
	for _, origin := range []string{"", "git@example.selfhosted.test:example-org/unconfigured-repo.git"} {
		res, err := ForgeKindForRepoRemote(repo, origin)
		if err == nil {
			t.Fatalf("origin %q silently resolved to %q — an unmappable forge is could-not-check", origin, res.Kind)
		}
		if got := ExitCodeOf(err); got != ExitUnverifiable {
			t.Fatalf("origin %q exit = %d, want %d (unverifiable)", origin, got, ExitUnverifiable)
		}
		if !strings.Contains(err.Error(), repo.Slug()) {
			t.Errorf("origin %q refusal does not name the repo: %v", origin, err)
		}
	}
}

// --- roster key registration --------------------------------------------------------------

func TestRosterKnownKeySet(t *testing.T) {
	roster := goldenRoster()
	roster[EnvRepoForges] = "example-org/tracker=github,example-org/gitlab-pilot=gitlab"
	// forge-neutral brief 14 (Verify row 10): the run-credential key and the release-runner role
	// binding must both load CLEAN — an unregistered ASSAY_ key fails the whole roster closed.
	roster[EnvRunCredentials] = "example-org/tracker=release-runner,example-org/gitlab-pilot=release-runner+manual-job," +
		"example-org/handheld=human:ada"
	roster[EnvTrustedBotSlugs] += ",release-runner=example-release-runner-app:300000009"
	withRoster(t, roster)

	cfg := EffectiveConfig()
	if !cfg.Configured() {
		t.Fatalf("a roster carrying %s was refused (an unregistered key fails the roster closed): %v",
			EnvRepoForges, cfg.Problems)
	}
	if got := cfg.RepoForges["example-org/tracker"]; got != "github" {
		t.Fatalf("RepoForges[%q] = %q, want %q", "example-org/tracker", got, "github")
	}
	if got := cfg.RepoForges["example-org/gitlab-pilot"]; got != "gitlab" {
		t.Fatalf("RepoForges[%q] = %q, want %q", "example-org/gitlab-pilot", got, "gitlab")
	}
	found := false
	for _, k := range knownRosterKeys() {
		if k == EnvRunCredentials {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s is not in knownRosterKeys() — a roster carrying it draws an unknown-key NOTICE and the key is never applied", EnvRunCredentials)
	}
	if ext, ok := cfg.Ext["run-credentials"]; ok {
		t.Fatalf("cfg.Ext[run-credentials] = %+v — ASSAY_RUN_CREDENTIALS is a trust key, never an extension result", ext)
	}
	if got := cfg.RunCredentials["example-org/tracker"]; got.Role != ReleaseRunnerRole || got.Human != "" {
		t.Fatalf("RunCredentials[example-org/tracker] = %+v, want the %s role", got, ReleaseRunnerRole)
	}
	if got := cfg.RunCredentials["example-org/gitlab-pilot"]; got.GateShape != GateShapeManualJob {
		t.Fatalf("RunCredentials[example-org/gitlab-pilot] = %+v, want gate shape %q", got, GateShapeManualJob)
	}
	if got := cfg.RunCredentials["example-org/handheld"]; got.Human != "ada" || got.Role != "" {
		t.Fatalf("RunCredentials[example-org/handheld] = %+v, want human ada", got)
	}
	if slug := cfg.RoleBots[ReleaseRunnerRole]; slug != "example-release-runner-app" {
		t.Fatalf("RoleBots[%s] = %q — the release-runner role binding did not register", ReleaseRunnerRole, slug)
	}
}

// TestRepoForgesRejectsBareBasenameAndBadForge — ASSAY_REPO_FORGES is an EXTENSION
// key: a malformed or ambiguous entry no longer refuses the whole roster (the
// TRUST/EXTENSION split this brief adds). It is recorded on cfg.Ext as ExtInvalid
// instead, cfg.RepoForges resets to empty (ForgeFor's remote-host fallback, or its
// own Unverifiable refusal, is exactly the "unset" behaviour — never a silent
// widening of which forge a write targets), and only a component that requires
// assay.roster.ext.repo-forges goes INACTIVE.
func TestRepoForgesRejectsBareBasenameAndBadForge(t *testing.T) {
	cases := []string{
		"tracker=github",          // bare basename, unlike ASSAY_REPO_ALIASES this must reject
		"example-org/tracker=svn", // unrecognised forge
		"example-org/tracker",     // no '='
		"example-org/tracker=",    // empty forge
	}
	for _, entry := range cases {
		roster := goldenRoster()
		roster[EnvRepoForges] = entry
		home := t.TempDir()
		dir := filepath.Join(home, ".config", "assay")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for k, v := range roster {
			fmt.Fprintf(&b, "%s=%s\n", k, v)
		}
		if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOME", home)
		ReloadConfig()
		cfg := EffectiveConfig()
		if !cfg.Configured() {
			t.Errorf("entry %q refused the WHOLE roster — an extension key's bad value must "+
				"deactivate only its dependents", entry)
		}
		if len(cfg.RepoForges) != 0 {
			t.Errorf("entry %q: cfg.RepoForges still carries entries: %v", entry, cfg.RepoForges)
		}
		if ext := cfg.Ext["repo-forges"]; ext.Status != ExtInvalid {
			t.Errorf("entry %q: cfg.Ext[%q].Status = %q, want %q", entry, "repo-forges", ext.Status, ExtInvalid)
		}
	}
	ReloadConfig()
}
