package preflight

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/verifyctl/token/githubtest"
)

var appKey = sync.OnceValue(func() *rsa.PrivateKey { k, _ := rsa.GenerateKey(rand.Reader, 2048); return k })

func appKeyPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(appKey())})
}

// forge adds to the stand-in for GitHub what only preflight asks: the installation, the
// records branch and its rulesets, shown as GitHub shows them to the App.
type forge struct {
	*httptest.Server
	gh       *githubtest.Server
	noBranch bool
	unknown  bool
	rules    []map[string]any
	sets     map[string]map[string]any
	fail     string // a path that answers 500
	owners   map[string]string
	garbled  bool
	broken   []any
	review   []map[string]any
}

func newForge(t *testing.T) *forge {
	f := &forge{gh: githubtest.New(&appKey().PublicKey, func() time.Time { return now })}
	f.gh.Repos["records"], f.gh.Repos["r"] = nil, nil
	f.owners = map[string]string{"CODEOWNERS": "* @o/all\n/docs/streams/ @o/verifiers # who decides what proof is\n"}
	f.review = []map[string]any{{"type": "deletion"}, {"type": "pull_request", "parameters": map[string]any{"require_code_owner_review": true}}}
	rule := func(kind string, id int) map[string]any { return map[string]any{"type": kind, "ruleset_id": id} }
	f.rules = []map[string]any{rule("non_fast_forward", 1), rule("deletion", 1), rule("update", 2)}
	f.sets = map[string]map[string]any{
		"1": {"name": "keep", "current_user_can_bypass": "never", "bypass_actors": []any{}},
		"2": {"name": "app only", "current_user_can_bypass": "always", "bypass_actors": []any{map[string]any{"actor_id": f.gh.AppID, "actor_type": "Integration"}}},
	}
	back, _ := url.Parse(f.gh.URL)
	proxy := httputil.NewSingleHostReverseProxy(back)
	send := func(w http.ResponseWriter, ok bool, v any) {
		if !ok {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(v)
	}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, isSet := strings.CutPrefix(r.URL.Path, "/repos/o/records/rulesets/")
		file, isFile := strings.CutPrefix(r.URL.Path, "/repos/o/r/contents/")
		switch p := r.URL.Path; {
		case f.fail != "" && strings.HasPrefix(p, f.fail):
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
		case f.unknown && strings.HasPrefix(p, "/app/"):
			http.Error(w, `{"message":"A JSON web token could not be decoded"}`, http.StatusUnauthorized)
		case strings.HasPrefix(p, "/app/installations/") && !strings.HasSuffix(p, "/access_tokens"):
			send(w, p == fmt.Sprintf("/app/installations/%d", f.gh.Installation), map[string]any{"permissions": f.gh.Granted})
		case p == "/repos/o/records/branches/main":
			send(w, !f.noBranch, map[string]any{"name": "main"})
		case p == "/repos/o/records/rules/branches/main":
			send(w, true, f.rules)
		case p == "/repos/o/r/rules/branches/main":
			send(w, true, f.review)
		case p == "/repos/o/r/codeowners/errors":
			send(w, true, map[string]any{"errors": f.broken})
		case isFile:
			text, ok := f.owners[file]
			if f.garbled {
				send(w, true, map[string]any{"content": "?"})
				return
			}
			send(w, ok, map[string]any{"content": base64.StdEncoding.EncodeToString([]byte(text)) + "\n"})
		case isSet:
			send(w, f.sets[id] != nil, f.sets[id])
		default:
			proxy.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(func() { f.Close(); f.gh.Close() })
	return f
}

// withApp does what deploy/app/kustomization.yaml does to the Deployment. The patch replaces
// the whole argument list, so the arguments it repeats have to be the tenant layer's.
func withApp(t *testing.T, d *appsv1.Deployment) {
	var patch appsv1.Deployment
	raw, err := os.ReadFile("../deploy/app/controller-patch.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &patch); err != nil {
		t.Fatal(err)
	}
	more, base := &patch.Spec.Template.Spec.Containers[0], []string(nil)
	for _, o := range manifests(t, "tenant") {
		if tenant, ok := o.(*appsv1.Deployment); ok {
			base = tenant.Spec.Template.Spec.Containers[0].Args
		}
	}
	for i, a := range more.Args { // manifests fills in the tenant layer's
		more.Args[i] = strings.ReplaceAll(a, "kubernetes.default.svc.replace-with-its-ip:443", api)
	}
	if len(base) == 0 || len(more.Args) <= len(base) || !slices.Equal(more.Args[:len(base)], base) {
		t.Fatalf("deploy/app has other arguments than deploy/tenant:\n%q\n%q", more.Args, base)
	}
	c := &d.Spec.Template.Spec.Containers[0]
	if patch.Name != d.Name || patch.Namespace != d.Namespace || more.Name != c.Name {
		t.Fatalf("the patch is for %s/%s %s", patch.Namespace, patch.Name, more.Name)
	}
	site := strings.NewReplacer("replace-with-the-app-id", "77", "replace-with-the-installation-id", "4242", "replace-with-owner/name", "o/records")
	for _, a := range more.Args[len(base):] {
		c.Args = append(c.Args, site.Replace(a))
	}
	c.VolumeMounts = append(c.VolumeMounts, more.VolumeMounts...)
	d.Spec.Template.Spec.Volumes = append(d.Spec.Template.Spec.Volumes, patch.Spec.Template.Spec.Volumes...)
}

func TestTheAppIsTried(t *testing.T) {
	arg := func(t *testing.T, s *site, old, new string) {
		c := &find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0]
		for i, a := range c.Args {
			if strings.HasPrefix(a, old) {
				c.Args[i] = new
				return
			}
		}
		t.Fatalf("no argument %s", old)
	}
	drop := func(kind string) func(*testing.T, *site) {
		return func(_ *testing.T, s *site) {
			var keep []map[string]any
			for _, r := range s.gh.rules {
				if r["type"] != kind {
					keep = append(keep, r)
				}
			}
			s.gh.rules = keep
		}
	}
	set := func(id, k string, v any) func(*testing.T, *site) {
		return func(_ *testing.T, s *site) {
			if s.gh.sets[id][k] = v; v == nil {
				delete(s.gh.sets[id], k)
			}
		}
	}
	owners := func(file, text string) func(*testing.T, *site) {
		return func(_ *testing.T, s *site) { s.gh.owners = map[string]string{file: text} }
	}
	for _, c := range []struct {
		name  string
		edit  func(*testing.T, *site)
		level Level
		says  string
	}{
		{"no App", func(t *testing.T, s *site) { arg(t, s, "-app-key", "") }, Unknown, "no GitHub App is set"},
		{"no records repository", func(t *testing.T, s *site) { arg(t, s, "-records-repo", "") }, NotOK, "no repository for the records"},
		{"placeholder id", func(t *testing.T, s *site) { arg(t, s, "-app-id", "-app-id=replace-with-the-app-id") }, NotOK, "are not numbers"},
		{"no installation", func(t *testing.T, s *site) { arg(t, s, "-installation-id", "") }, NotOK, "are not numbers"},
		{"another API", func(t *testing.T, s *site) { arg(t, s, "-github-api", "-github-api=https://x.example") }, NotOK, "would send its credentials to https://x.example by -github-api"},
		{"another records host", func(t *testing.T, s *site) { arg(t, s, "-mirror", "-records-base-url=https://x.example") }, NotOK, "would send its credentials to https://x.example by -records-base-url"},
		{"another source host", func(t *testing.T, s *site) { arg(t, s, "-mirror", "-source-base-url=https://x.example") }, NotOK, "would send its credentials to https://x.example by -source-base-url"},
		{"plain http", func(t *testing.T, s *site) {
			arg(t, s, "-github-api", "-github-api=http://x.example")
			find[*corev1.ConfigMap](t, s, "verify-policy").Data["forgeAPI"] = "http://x.example"
		}, NotOK, "is not https"},
		{"no key", func(t *testing.T, s *site) { find[*corev1.Secret](t, s, "verifyctl-app-key").Data = nil }, NotOK, "has no key private-key.pem (for -app-key)"},
		{"no key to try", func(t *testing.T, s *site) { find[*corev1.Secret](t, s, "verifyctl-app-key").Data = nil }, Unknown, "whether the App key works"},
		{"not a key", func(t *testing.T, s *site) {
			find[*corev1.Secret](t, s, "verifyctl-app-key").Data["private-key.pem"] = []byte("x")
		}, NotOK, "the App key cannot be used"},
		{"a key GitHub does not know", func(t *testing.T, s *site) { s.gh.unknown = true }, NotOK, "GitHub does not accept the App key"},
		{"another App's key", func(t *testing.T, s *site) { s.gh.gh.Key = &rsa.PublicKey{N: appKey().N, E: 3} }, Unknown, "whether the App key works"},
		{"another installation", func(t *testing.T, s *site) { arg(t, s, "-installation-id", "-installation-id=5") }, NotOK, "GitHub does not accept the App key"},
		{"GitHub is down", func(t *testing.T, s *site) { s.gh.fail = "/app/installations/" }, Unknown, "whether the App key works"},
		{"may not write records", func(t *testing.T, s *site) { s.gh.gh.Granted["contents"] = "read" }, NotOK, "may not write contents, which o/records needs"},
		{"may not write checks", func(t *testing.T, s *site) {
			s.gh.gh.Granted = maps.Clone(s.gh.gh.Granted)
			delete(s.gh.gh.Granted, "checks")
			arg(t, s, "-mirror", "-check-run-repos=o/r")
		}, NotOK, "may not write checks, which o/r needs"},
		{"not installed there", func(t *testing.T, s *site) { delete(s.gh.gh.Repos, "records") }, NotOK, "cannot reach the records repository"},
		{"token not revoked", func(t *testing.T, s *site) { s.gh.fail = "/installation/token" }, Unknown, "whether a token made for these questions is gone"},
		{"no branch", func(t *testing.T, s *site) { s.gh.noBranch = true }, NotOK, "o/records branch main does not exist"},
		{"branch unreadable", func(t *testing.T, s *site) { s.gh.fail = "/repos/o/records/branches" }, Unknown, "the records repository o/records branch main"},
		{"rules unreadable", func(t *testing.T, s *site) { s.gh.fail = "/repos/o/records/rules/" }, Unknown, "who may change"},
		{"ruleset unreadable", func(t *testing.T, s *site) { s.gh.fail = "/repos/o/records/rulesets/2" }, Unknown, "who may push records"},
		{"force pushes", drop("non_fast_forward"), NotOK, "may rewrite the records"},
		{"deletion", drop("deletion"), NotOK, "may delete the records"},
		{"pushes by anyone", drop("update"), NotOK, "may push records"},
		{"the App may rewrite", set("1", "current_user_can_bypass", "always"), NotOK, "the App itself, or another on the bypass list, may rewrite the records"},
		{"an owner may rewrite", set("1", "bypass_actors", []any{map[string]any{"actor_id": 1, "actor_type": "OrganizationAdmin"}}), NotOK, "may rewrite the records"},
		{"hidden: who may rewrite", set("1", "bypass_actors", nil), Unknown, "whether anyone may rewrite the records"},
		{"the App may not push", set("2", "current_user_can_bypass", "never"), NotOK, "keeps the App itself from pushing"},
		{"not said whether the App may push", set("2", "current_user_can_bypass", nil), Unknown, `whether ruleset "app only" lets the App push`},
		{"others may push", set("2", "bypass_actors", []any{map[string]any{"actor_id": 77, "actor_type": "Integration"}, map[string]any{"actor_id": 5, "actor_type": "RepositoryRole"}}), NotOK, "others beside the App may push"},
		{"a role with the App's number", set("2", "bypass_actors", []any{map[string]any{"actor_id": 77, "actor_type": "RepositoryRole"}}), NotOK, "others beside the App may push"},
		{"another App may push", set("2", "bypass_actors", []any{map[string]any{"actor_id": 78, "actor_type": "Integration"}}), NotOK, "others beside the App may push"},
		{"hidden: who may push", set("2", "bypass_actors", nil), Unknown, "whether anyone beside the App may push"},

		{"nobody to ask with", func(t *testing.T, s *site) { arg(t, s, "-app-key", "") }, Unknown, "whether anyone has to approve a change to a check in o/r: there is no App"},
		{"App not installed on a polled repository", func(t *testing.T, s *site) { delete(s.gh.gh.Repos, "r") }, NotOK, "the App cannot reach o/r"},
		{"no CODEOWNERS", owners("nowhere", ""), NotOK, "it has no CODEOWNERS"},
		{"checks without an owner", owners("CODEOWNERS", "/src @a\nCODEOWNERS @a"), NotOK, "docs/streams/*/checks/01/1.yaml in o/r: CODEOWNERS gives it no owner"},
		{"briefs without an owner", owners("CODEOWNERS", "docs/streams/**/checks/** @a\nCODEOWNERS @a"), NotOK, "docs/streams/*/brief-01-*.md in o/r"},
		{"CODEOWNERS without an owner", owners(".github/CODEOWNERS", "/docs/streams/ @a"), NotOK, "change to .github/CODEOWNERS in o/r"},
		{"CODEOWNERS taken out again", owners("CODEOWNERS", "* @a\nCODEOWNERS # not @a"), NotOK, "change to CODEOWNERS in o/r"},
		{"one stream left out", owners("CODEOWNERS", "* @a\n/docs/streams/x/"), NotOK, "gives it no owner"},
		{"the first CODEOWNERS counts", func(_ *testing.T, s *site) { s.gh.owners[".github/CODEOWNERS"] = "/src @a" }, NotOK, ".github/CODEOWNERS gives it no owner"},
		{"a line GitHub skips", func(_ *testing.T, s *site) { s.gh.broken = []any{map[string]any{"line": 2}} }, NotOK, "GitHub skips line 2 of CODEOWNERS"},
		{"review not required", func(_ *testing.T, s *site) { s.gh.review = s.gh.review[:1] }, NotOK, "no ruleset for main requires review from code owners"},
		{"review by anyone", func(_ *testing.T, s *site) { s.gh.review[1]["parameters"] = map[string]any{} }, NotOK, "no ruleset for main requires review from code owners"},
		{"CODEOWNERS unreadable", func(_ *testing.T, s *site) { s.gh.fail = "/repos/o/r/contents" }, Unknown, "approve a change to a check in o/r: GitHub refused GET /repos/o/r/contents"},
		{"CODEOWNERS garbled", func(_ *testing.T, s *site) { s.gh.garbled = true }, Unknown, "approve a change to a check in o/r: illegal base64"},
		{"CODEOWNERS errors unreadable", func(_ *testing.T, s *site) { s.gh.fail = "/repos/o/r/codeowners" }, Unknown, "approve a change to a check in o/r: GitHub refused GET /repos/o/r/codeowners"},
		{"review rules unreadable", func(_ *testing.T, s *site) { s.gh.fail = "/repos/o/r/rules" }, Unknown, "approve a change to a check in o/r: GitHub refused GET /repos/o/r/rules"},
		{"no token for a polled repository", func(t *testing.T, s *site) { arg(t, s, "-poll-repos", "-poll-repos=nonsense") }, Unknown, "approve a change to a check in nonsense"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newSite(t)
			c.edit(t, s)
			lines := s.run(t)
			out, code := report(lines)
			found := false
			for _, l := range lines {
				found = found || l.Level == c.level && strings.Contains(l.What, c.says) && l.Fix != ""
			}
			if !found {
				t.Errorf("no %s line says %q:\n%s", c.level, c.says, out)
			}
			if code == 0 {
				t.Error("exit 0")
			}
			for _, tok := range s.gh.gh.Tokens {
				if !tok.Revoked && c.name != "token not revoked" {
					t.Error("a token was left behind")
				}
				if tok.Permissions["contents"] != "read" || len(tok.Permissions) != 2 {
					t.Errorf("a token may do more than read: %v", tok.Permissions)
				}
			}
		})
	}
}

// A changed Deployment must not be able to send the App's credential elsewhere through an
// admin's own preflight.
func TestNothingIsSentToAnotherAPI(t *testing.T) {
	asked := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { asked++; w.WriteHeader(500) }))
	defer other.Close()
	s := newSite(t)
	c := &find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0]
	c.Args = append(c.Args, "-github-api="+other.URL)
	out, _ := report(s.run(t))
	if asked != 0 || !strings.Contains(out, "nothing was sent there") {
		t.Errorf("asked %d times:\n%s", asked, out)
	}
}

// The patterns and answers are the ones in GitHub's documentation of CODEOWNERS.
func TestOwns(t *testing.T) {
	for _, c := range []struct {
		pattern, file string
		want          bool
	}{
		{"*", "a/b/c.go", true},
		{"*.js", "a/b.js", true},
		{"*.js", "a/b.jsx", false},
		{"/build/logs/", "build/logs/a/b", true},
		{"/build/logs/", "x/build/logs/a", false},
		{"/build/logs/", "build/logs", false},
		{"docs/*", "docs/getting-started.md", true},
		{"docs/*", "docs/build-app/troubleshooting.md", false},
		{"apps/", "x/apps/a", true},
		{"/docs/", "docs/a/b", true},
		{"/docs/", "x/docs/a", false},
		{"/scripts/", "scripts/a", true},
		{"**/logs", "deeply/nested/logs/a", true},
		{"**/logs", "logs/a", true},
		{"/apps/github", "apps/github/a", true},
		{"docs/streams/**/checks/**", "docs/streams/any/checks/01/1.yaml", true},
		{"docs/streams/**/checks/**", "docs/streams/any/brief-01-any.md", false},
		{"docs/stream?/any", "docs/streams/any/x", true},
		{"docs.streams", "docs/streams", false},
	} {
		if got := owns(c.pattern, c.file); got != c.want {
			t.Errorf("%s covers %s: %v", c.pattern, c.file, got)
		}
	}
}
