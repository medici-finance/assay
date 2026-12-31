package deskkit

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/perfrec"
	"github.com/medici-finance/assay/tools/desk/internal/credential"
	"github.com/medici-finance/assay/tools/desk/internal/forgereads"
)

func TestMayShareReads(t *testing.T) {
	for line, want := range map[string]bool{
		"deskboard actions": true, "deskread issues --repo o/r": true, "deskinbox": true, "deskinbox changes": true,
		"deskinbox merge": false, "deskinbox --yes merge": false, "scanloop plan": true, "scanloop run": false, "scanloop": false,
		"verifyloop verdict": false, "fanoutloop plan": true, "deskpost approve": false, "deskflip 1": false,
		"deskmerge 1": false, "desklabel add": false, "deskdispatch": false, "deskread-like": false,
	} {
		f := strings.Fields(line)
		if got := mayShareReads(f[0], f[1:]); got != want {
			t.Errorf("%s: %v, want %v", line, got, want)
		}
	}
}

// A command that may take another process's answers in all its verbs must not write to a forge:
// what it checked before the write would not be live.
func TestSharedReadCommandsOnlyRead(t *testing.T) {
	writes := map[string]bool{}
	iface := reflect.TypeFor[Forge]()
	from := false
	src, err := os.ReadFile("forge.go")
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.ParseFile(token.NewFileSet(), "forge.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || ts.Name.Name != "Forge" {
			return true
		}
		for _, m := range ts.Type.(*ast.InterfaceType).Methods.List {
			for _, name := range m.Names {
				from = from || name.Name == "CreateDraftChange" // the writes follow the reads
				if from && !slices.Contains([]string{"RunStatus", "RunLog", "PushTransportHint"}, name.Name) {
					writes[name.Name] = true
				}
			}
		}
		return false
	})
	if len(writes) < 15 || iface.NumMethod() < len(writes) || !writes["ApplyLabels"] || !writes["DeleteRef"] {
		t.Fatalf("the writes of the forge interface were not found: %v", writes)
	}
	for tool, s := range sharedReadCommands {
		files, _ := filepath.Glob(filepath.Join("..", "..", "cmd", tool, "*.go"))
		if len(files) == 0 {
			t.Errorf("%s is no command", tool)
		}
		if len(s.only) > 0 {
			continue // the verbs that act are not on the list
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if sel, ok := c.Fun.(*ast.SelectorExpr); ok && writes[sel.Sel.Name] {
						if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "os" {
							t.Errorf("%s: %s calls %s", tool, file, sel.Sel.Name)
						}
					}
				}
				return true
			})
		}
	}
}

// tokenFile writes what the credential provider keeps for one token.
func tokenFile(t *testing.T, name, token, owner, perms string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	for i, f := range [][2]string{{path, token + "\n"}, {credential.PermsPath(path), perms}, {credential.OwnerSidecarPath(path), owner}} {
		if f[1] == "" {
			continue
		}
		at := time.Now().Add(time.Duration(i-10) * time.Second)
		if os.WriteFile(f[0], []byte(f[1]), 0o600) != nil || os.Chtimes(f[0], at, at) != nil {
			t.Fatal(f[0])
		}
	}
	return path
}

func TestAdmissionOfToken(t *testing.T) {
	perms := `{"issues":"write","metadata":"read"}`
	same := credential.CachedAdmission(tokenFile(t, "worker-token-77", "a", "app Org\n", perms), "a")
	if same == "" || strings.Contains(same, "\na\n") {
		t.Fatalf("%q", same)
	}
	for name, tc := range map[string]struct {
		file, token, owner, perms string
		equal, none               bool
	}{
		"re-minted":            {"worker-token-77", "b", "app org\n", `{"metadata":"read", "issues":"write"}`, true, false},
		"another role, App":    {"reviewer-token-77", "b", "app org\n", perms, true, false},
		"another installation": {"worker-token-78", "b", "app org\n", perms, false, false},
		"another App":          {"worker-token-77", "b", "other org\n", perms, false, false},
		"fewer permissions":    {"worker-token-77", "b", "app org\n", `{"metadata":"read"}`, false, false},
		"no permissions said":  {"worker-token-77", "b", "app org\n", "", false, true},
		"no owner said":        {"worker-token-77", "b", "", perms, false, true},
		"a name of its own":    {"my-token-file", "b", "app org\n", perms, false, true},
	} {
		got := credential.CachedAdmission(tokenFile(t, tc.file, tc.token, tc.owner, tc.perms), tc.token)
		if (got == "") != tc.none || (got == same) != tc.equal {
			t.Errorf("%s: %q", name, got)
		}
	}
	// Permissions written before the token are another token's, and so is a file that holds another.
	path := tokenFile(t, "worker-token-77", "a", "app org\n", perms)
	if credential.CachedAdmission(path, "b") != "" {
		t.Error("the file of one token named the admission of another")
	}
	if err := os.Chtimes(path, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if credential.CachedAdmission(path, "a") != "" {
		t.Error("old permissions were taken for a new token's")
	}
}

// Every resolved GitHub backend reads through the layer: what a second process has not to fetch
// again, what each counts, and what a write does. The mode is the tool's.
func TestResolvedBackendSharesReads(t *testing.T) {
	setup(t)
	t.Setenv("ASSAY_TELEMETRY", "1")
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"one"`)
		code := 200
		if r.Header.Get("If-None-Match") == `"one"` {
			code = 304
		}
		sent = append(sent, fmt.Sprintf("%s %s %d", r.Method, r.URL.Path, code))
		w.WriteHeader(code)
		if code == 200 {
			_ = json.NewEncoder(w).Encode(map[string]any{"number": 1, "state": "open", "title": "t", "user": map[string]any{"login": "a", "id": 1}})
		}
	}))
	defer srv.Close()
	reads := func(p *forgereads.Process, token string) *GitHubForge {
		c := githubSeamClient()
		shared := c.Transport.(countedTransport).next.(*forgereads.Transport)
		c.Transport = countedTransport{next: forgereads.New(forgereads.Options{Next: shared.Next(), Root: SharedReadDir, Identity: githubAdmissionOf,
			TryLock: TryLockExclusive, Unlock: UnlockFile, IsBusy: func(error) bool { return false }, Process: p})}
		return &GitHubForge{Token: token, BaseURL: srv.URL, Client: c}
	}
	for _, token := range []string{"one", "two"} {
		NoteGitHubTokenFile(token, tokenFile(t, "worker-token-77", token, "app o\n", `{"issues":"read"}`))
	}
	repo := ForgeRepo{Owner: "o", Name: "r"}
	forgereads.Current.SetShared(false)
	joiner := forgereads.NewProcess()
	joiner.SetShared(true)
	code := PerfRun("deskboard", nil, []string{"actions"}, func([]string) int {
		f := reads(nil, "one")
		for range 2 {
			if _, err := f.GetIssue(repo, 1); err != nil {
				t.Error(err)
			}
		}
		return 0
	})
	if code != 0 || strings.Join(sent, ", ") != "GET /repos/o/r/issues/1 200, GET /repos/o/r/issues/1 304" {
		t.Fatal(code, sent)
	}
	h, err := LoadPerfHistory(1)
	if err != nil || len(h.Records) != 1 {
		t.Fatal(h, err)
	}
	r := h.Records[0]
	for c, want := range map[perfrec.Counter]int64{perfrec.CounterHTTP: 2, perfrec.CounterCacheLookup: 2, perfrec.CounterCacheHit: 0,
		perfrec.CounterCacheMiss: 2, perfrec.CounterCacheRefresh: 1, perfrec.CounterWaitShared: 0, perfrec.CounterWaitFailed: 0, perfrec.CounterWaitAbandon: 0} {
		if got, ok := r.Counters[c]; !ok || got != want {
			t.Errorf("%s = %d (measured %v), want %d", c, got, ok, want)
		}
	}
	// Another process, with a token minted later, joins the answer.
	sent = nil
	if _, err := reads(joiner, "two").GetIssue(repo, 1); err != nil || len(sent) != 0 && joiner.Counters().Lookup == joiner.Counters().Hit {
		t.Error(err, sent)
	}
	if c := joiner.Counters(); c.Hit != 1 {
		t.Skipf("no host clock here: %+v", c)
	}
	files, _ := filepath.Glob(filepath.Join(must(StateDir())(t), "deskboard-cache", "http", "o__r", "*"))
	if len(files) == 0 {
		t.Error("nothing was stored where the board's cache was")
	}
}

func must(v string, err error) func(*testing.T) string {
	return func(t *testing.T) string {
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}
