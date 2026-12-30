package deskkit

// gitlabcredsites_test.go — the class guard for review finding SEC-1
// (credential-forwarded-on-redirect).
//
// THE CLASS. A GitLab credential travels as a CUSTOM header (PRIVATE-TOKEN, JOB-TOKEN) or in
// a request body (the pipeline trigger token). net/http strips Authorization and cookies when
// it follows a redirect to another host and forwards every other header, and a 307/308 re-sends
// the body. So any site that sends a GitLab credential through a client that follows redirects
// hands the credential to whatever host a Location header names. SEC-1 was one such site (the
// run-log trace read); the guard has to catch the next one, which the forge's own tests cannot.
//
// THE GUARD. An AST walk of every shipped (non-test, non-testdata) Go file under tools/desk
// enumerates each site that can send a GitLab credential: a call of a client-go constructor
// (gitlab.New*Client) and every string literal naming a GitLab credential header. The set must
// equal gitlabCredSites below, and each entry names the wire test that drives that site through
// a cross-host redirect and asserts the other host received nothing. The guard checks that the
// named test exists. A new site, or a listed one that disappears, fails until it is reviewed.
//
// A STAND-IN for GitLab in the tests is the other end of the wire: it reads the credential of the
// request that comes in and sends nothing, so there is no redirect to drive it through. That is kind
// "read", with a list of its own (gitlabCredReads). It is only the literal in
// `r.Header.Get("<header>")`, where r is the *http.Request parameter of a handler. Every other use
// of the name, in the same function too, stays kind "header". A listed file must belong to a package
// that nothing can start without a testing.TB, and that no shipped file imports.
//
// POSITIVE CONTROL. testdata/gitlabcredclass holds an unlisted client constructor, unlisted header
// literals, a handler that reads a credential and sends it on, and a stand-in that shipped code can
// start; the guard must flag each, or a clean verdict on the real tree means nothing.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// gitlabCredSites is the reviewed register: site key → the test that pins it redirect-safe.
// Key: "<path from tools/desk>|<enclosing func>|<kind>". Kinds: "client" (a gitlab.New*Client
// call) and "header" (a credential-header string literal).
var gitlabCredSites = map[string]string{
	// The forge backend: both clients go through gitlabNoRedirectClient.
	"internal/deskkit/forge_gitlab.go|client|client":        "TestGitLabRunLogRedirectKeepsToken",
	"internal/deskkit/forge_gitlab.go|triggerClient|client": "TestGitLabClientRedirectKeepsToken",
	// Account liveness: no-redirect default, and an injected client is copied with redirects refused.
	"internal/deskkit/trustliveness_gitlab.go|GetAccount|header": "TestGitLabAccountFetcherInjectedClientRefusesRedirect",
	// The credential provider's GitLab rotation and self-check (desktools-v2/58; formerly in
	// cmd/desktoken/gitlab.go): each call copies its client through noRedirect, whatever client
	// the adapter supplies. The pins drive them through the desktoken CLI adapter.
	"internal/credential/gitlab.go|RotateGitLabToken|header": "TestGitLabRotateRefusesRedirect",
	"internal/credential/gitlab.go|GitLabSelfCheck|header":   "TestGitLabSelfCheckRefusesRedirect",
	// deskfleet: noRedirects wraps every client it builds.
	"cmd/deskfleet/client.go|newGitLabClient|header": "TestFleetNeverFollowsRedirect",
	// deskgitlab (the fleet provisioner): newAPIClient sets CheckRedirect to ErrUseLastResponse
	// on every API client, so a 3xx comes back unfollowed as its own status.
	"cmd/deskgitlab/client.go|send|header": "TestAPIClientDoesNotFollowRedirects",
	// The shared label ensure/check (cellctl's install-path label step): NewHTTPTransport
	// copies the caller's client with CheckRedirect = ErrUseLastResponse, so a 3xx to another
	// host comes back as the answer and the other host receives nothing.
	"internal/forgelabels/http.go|NewHTTPTransport|header": "TestNewHTTPTransportRefusesRedirects",
}

// gitlabCredReads is the reviewed list of the stand-ins: site key of kind "read" → why it is one.
var gitlabCredReads = map[string]string{
	"internal/gitlabtest/gitlabtest.go|serve|read": "the GitLab of the tests looks up whose token a request carries",
}

// gitlabCredHeaders are the GitLab credential header names, compared case-insensitively
// (net/http canonicalises PRIVATE-TOKEN to Private-Token, so either spelling sends it).
var gitlabCredHeaders = []string{"private-token", "job-token"}

type gitlabCredSite struct{ key, pos string }

// scanGitLabCredSites walks root's shipped Go files and returns every site, plus the set of
// Test function names declared in root's _test.go files (the register's pins must exist).
func scanGitLabCredSites(root string) (sites []gitlabCredSite, tests map[string]bool, files int, err error) {
	tests = map[string]bool{}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if n := d.Name(); path != root && (n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return perr
		}
		if strings.HasSuffix(path, "_test.go") {
			for _, decl := range f.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
					tests[fn.Name.Name] = true
				}
			}
			return nil
		}
		files++
		rel, _ := filepath.Rel(root, path)
		sites = append(sites, gitlabCredSitesIn(fset, f, filepath.ToSlash(rel))...)
		return nil
	})
	return sites, tests, files, err
}

// gitlabCredSitesIn returns one file's sites. A site outside any function (a package-level
// var or const) is keyed to "<package>" — it still has to be listed.
func gitlabCredSitesIn(fset *token.FileSet, f *ast.File, rel string) []gitlabCredSite {
	var sites []gitlabCredSite
	reads := map[ast.Expr]bool{}
	visit := func(fn string, root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			kind := ""
			switch x := n.(type) {
			case *ast.CallExpr:
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == "gitlab" &&
						strings.HasPrefix(sel.Sel.Name, "New") && strings.HasSuffix(sel.Sel.Name, "Client") {
						kind = "client"
					}
				}
				if fn, ok := root.(*ast.FuncDecl); ok && readsIncoming(fn, x) {
					reads[x.Args[0]] = true // visited next
				}
			case *ast.BasicLit:
				if x.Kind == token.STRING {
					if v, err := strconv.Unquote(x.Value); err == nil {
						for _, h := range gitlabCredHeaders {
							if strings.EqualFold(strings.TrimSpace(v), h) {
								kind = "header"
								if reads[x] {
									kind = "read"
								}
							}
						}
					}
				}
			}
			if kind != "" {
				sites = append(sites, gitlabCredSite{key: rel + "|" + fn + "|" + kind, pos: fset.Position(n.Pos()).String()})
			}
			return true
		})
	}
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			if fn.Body != nil {
				visit(fn.Name.Name, fn)
			}
			continue
		}
		visit("<package>", decl)
	}
	return sites
}

// readsIncoming reports whether call is r.Header.Get(x), with r the request that the handler fn is
// given to answer.
func readsIncoming(fn *ast.FuncDecl, call *ast.CallExpr) bool {
	get, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || get.Sel.Name != "Get" || len(call.Args) != 1 {
		return false
	}
	header, ok := get.X.(*ast.SelectorExpr)
	if !ok || header.Sel.Name != "Header" {
		return false
	}
	req, ok := header.X.(*ast.Ident)
	return ok && hasParam(fn, "", "http.ResponseWriter") && hasParam(fn, req.Name, "*http.Request")
}

// hasParam reports whether fn takes a parameter of the type, of that name unless name is empty.
func hasParam(fn *ast.FuncDecl, name, typ string) bool {
	for _, p := range fn.Type.Params.List {
		if types.ExprString(p.Type) == typ && (name == "" || slices.ContainsFunc(p.Names, func(n *ast.Ident) bool { return n.Name == name })) {
			return true
		}
	}
	return false
}

// standInProblems says why the package of the file at rel is not one that only a test can start:
// an exported function that asks for no testing.TB, or none at all, an exported variable, which can hold
// one, or a shipped file that imports it.
func standInProblems(root, rel string) (problems []string, err error) {
	dir := path.Dir(rel)
	starts := 0
	err = filepath.WalkDir(root, func(file string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			if n := d.Name(); file != root && (n == "testdata" || n == "vendor" || strings.HasPrefix(n, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if perr != nil {
			return perr
		}
		at, _ := filepath.Rel(root, file)
		at = filepath.ToSlash(at)
		for _, i := range f.Imports {
			if name, _ := strconv.Unquote(i.Path.Value); strings.HasSuffix(name, "/"+dir) {
				problems = append(problems, "shipped file "+at+" imports the stand-in "+dir)
			}
		}
		if path.Dir(at) != dir {
			return nil
		}
		for _, decl := range f.Decls {
			if vars, ok := decl.(*ast.GenDecl); ok && vars.Tok == token.VAR {
				for _, spec := range vars.Specs {
					for _, name := range spec.(*ast.ValueSpec).Names {
						if name.IsExported() {
							problems = append(problems, at+": "+name.Name+" is a variable, which asks for no testing.TB")
						}
					}
				}
			}
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.IsExported() {
				starts++
				if !hasParam(fn, "", "testing.TB") {
					problems = append(problems, at+": "+fn.Name.Name+" asks for no testing.TB")
				}
			}
		}
		return nil
	})
	if starts == 0 {
		problems = append(problems, dir+" has no function that starts it")
	}
	return problems, err
}

// reconcileGitLabCredSites returns the problems: unlisted sites, listed sites no longer
// present, and pins naming a test that does not exist. A site of kind "read" is looked up in reads,
// every other one in the register.
func reconcileGitLabCredSites(sites []gitlabCredSite, tests map[string]bool, register, reads map[string]string) []string {
	var problems []string
	seen := map[string]bool{}
	for _, s := range sites {
		if seen[s.key] {
			continue
		}
		seen[s.key] = true
		if strings.HasSuffix(s.key, "|read") {
			if _, ok := reads[s.key]; !ok {
				problems = append(problems, "UNLISTED GitLab credential site — a handler reads the credential of a request; "+
					"if it is a stand-in for the tests, list it in gitlabCredReads: "+s.pos+" "+s.key)
			}
			continue
		}
		if _, ok := register[s.key]; !ok {
			problems = append(problems, "UNLISTED GitLab credential site — a custom-header or body credential is forwarded "+
				"on a followed redirect; route the call through a no-redirect client, add a cross-host redirect wire test, "+
				"and list it in gitlabCredSites: "+s.pos+" "+s.key)
		}
	}
	for k, pin := range register {
		if !seen[k] {
			problems = append(problems, "listed GitLab credential site no longer present (remove it or restore the call): "+k)
		}
		if tests != nil && !tests[pin] {
			problems = append(problems, "pinning test "+pin+" for "+k+" does not exist")
		}
	}
	for k := range reads {
		if !seen[k] {
			problems = append(problems, "listed stand-in no longer reads a credential (remove it): "+k)
		}
	}
	sort.Strings(problems)
	return problems
}

// TestGitLabCredSitesRegistered is the class guard over the real tree.
func TestGitLabCredSitesRegistered(t *testing.T) {
	sites, tests, files, err := scanGitLabCredSites(deskTreeRoot)
	if err != nil {
		t.Fatalf("could not scan the desk tree: %v — could-not-check, NOT clean", err)
	}
	if files == 0 || len(sites) == 0 || len(tests) == 0 {
		t.Fatalf("scanned %d file(s), %d site(s), %d test(s) — a scanner that sees nothing certifies everything", files, len(sites), len(tests))
	}
	problems := reconcileGitLabCredSites(sites, tests, gitlabCredSites, gitlabCredReads)
	for k := range gitlabCredReads {
		rel, _, _ := strings.Cut(k, "|")
		more, err := standInProblems(deskTreeRoot, rel)
		if err != nil {
			t.Fatalf("could not check the stand-in %s: %v — could-not-check, NOT clean", rel, err)
		}
		problems = append(problems, more...)
	}
	if len(problems) > 0 {
		t.Fatalf("GitLab credential sites do not match the reviewed register:\n  %s", strings.Join(problems, "\n  "))
	}
}

// TestGitLabCredGuardSeesPlant is the positive control.
func TestGitLabCredGuardSeesPlant(t *testing.T) {
	dir := filepath.Join("testdata", "gitlabcredclass")
	if _, err := os.Stat(filepath.Join(dir, "planted.go")); err != nil {
		t.Fatalf("positive-control fixture missing: %v", err)
	}
	sites, _, _, err := scanGitLabCredSites(dir)
	if err != nil {
		t.Fatalf("scan the planted fixture: %v", err)
	}
	problems := strings.Join(reconcileGitLabCredSites(sites, nil, gitlabCredSites, gitlabCredReads), "\n")
	for _, want := range []string{"planted.go|plantedClient|client", "planted.go|plantedHeader|header",
		"planted.go|plantedHandler|read", "planted.go|plantedHandler|header", "planted.go|plantedOwnRequest|header"} {
		if !strings.Contains(problems, "UNLISTED GitLab credential site") || !strings.Contains(problems, want) {
			t.Errorf("the guard did not flag the planted instance %q; it reported:\n%s", want, problems)
		}
	}
	// A handler that is listed for what it reads is still caught for what it sends.
	listed := map[string]string{"planted.go|plantedHandler|read": "planted"}
	problems = strings.Join(reconcileGitLabCredSites(sites, nil, gitlabCredSites, listed), "\n")
	if strings.Contains(problems, "planted.go|plantedHandler|read") || !strings.Contains(problems, "planted.go|plantedHandler|header") {
		t.Errorf("a handler that sends the credential on, listed for reading it, reported:\n%s", problems)
	}
	why, err := standInProblems(dir, "standin/standin.go")
	if want := []string{"shipped file planted.go imports the stand-in standin", "standin/standin.go: New asks for no testing.TB",
		"standin/standin.go: Start is a variable, which asks for no testing.TB"}; err != nil || !slices.Equal(why, want) {
		t.Errorf("a stand-in that shipped code can start and does import: %q %v, want %q", why, err, want)
	}
}
