package main

import (
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPI is an httptest stand-in for the three API calls the doctor makes. Its RBAC is a
// set of "verb resource/sub ns" grants; rules lists the verbs a rules review returns per
// namespace. Namespaces "" in a grant means the all-namespaces scope.
type fakeAPI struct {
	mu         sync.Mutex
	grants     map[string]bool
	rules      map[string][]string
	namespaces []string
	fail       bool
}

// baseline is the intended shape: list namespaces, read (list pods, no secrets) in two bound
// namespaces, one glob-matching namespace with no binding, and the test namespace with
// secrets and create but no exec.
func baseline() *fakeAPI {
	return &fakeAPI{
		grants: map[string]bool{
			"list namespaces/ ":    true,
			"list pods/ app-one":   true,
			"list pods/ svc-two":   true,
			"list pods/ scratch":   true,
			"get secrets/ scratch": true,
			"create pods/ scratch": true,
		},
		rules: map[string][]string{
			"app-one": {"get", "list", "watch"},
			"svc-two": {"get", "list", "watch"},
		},
		namespaces: []string{"app-one", "svc-two", "app-unbound", "other", "scratch"},
	}
}

func (f *fakeAPI) grant(key string) { f.mu.Lock(); f.grants[key] = true; f.mu.Unlock() }

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") == "" {
		http.Error(w, "no bearer", http.StatusUnauthorized)
		return
	}
	if f.fail {
		http.Error(w, "boom", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/selfsubjectaccessreviews"):
		var req struct {
			Spec struct {
				ResourceAttributes struct {
					Namespace, Verb, Group, Resource, Subresource string
				} `json:"resourceAttributes"`
			} `json:"spec"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		ra := req.Spec.ResourceAttributes
		res := ra.Resource
		if ra.Group != "" {
			res += "." + ra.Group
		}
		key := ra.Verb + " " + res + "/" + ra.Subresource + " " + ra.Namespace
		allowed := f.grants[key] || f.grants[ra.Verb+" "+res+"/"+ra.Subresource+" "]
		_ = json.NewEncoder(w).Encode(map[string]any{
			"apiVersion": "authorization.k8s.io/v1", "kind": "SelfSubjectAccessReview",
			"status": map[string]any{"allowed": allowed},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/selfsubjectrulesreviews"):
		var req struct {
			Spec struct{ Namespace string } `json:"spec"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var rules []map[string]any
		if vs := f.rules[req.Spec.Namespace]; len(vs) > 0 {
			rules = append(rules, map[string]any{"verbs": vs, "apiGroups": []string{""}, "resources": []string{"pods"}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"apiVersion": "authorization.k8s.io/v1", "kind": "SelfSubjectRulesReview",
			"status": map[string]any{"resourceRules": rules, "nonResourceRules": []any{}, "incomplete": false},
		})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/namespaces":
		items := []map[string]any{}
		for _, n := range f.namespaces {
			items = append(items, map[string]any{"metadata": map[string]any{"name": n}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"apiVersion": "v1", "kind": "NamespaceList", "items": items})
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

// withAPI points the env's kubeconfig at a fake API server.
func (e *env) withAPI(f *fakeAPI) {
	e.t.Helper()
	srv := httptest.NewTLSServer(f)
	e.t.Cleanup(srv.Close)
	ca := base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	kc := kubeconfigYAML(srv.URL, jwt(time.Now().Add(72*time.Hour)))
	kc = strings.Replace(kc, "    server: ", "    certificate-authority-data: "+ca+"\n    server: ", 1)
	e.writeKubeconfig(kc)
}

func (e *env) driftFile() bool {
	_, err := os.Stat(filepath.Join(e.cfgHome, driftName))
	return err == nil
}

func (e *env) doctor(t *testing.T, want int) report {
	t.Helper()
	code, so, se := e.run("doctor", "--json")
	if code != want {
		t.Fatalf("doctor exit %d, want %d; stdout:\n%s\nstderr:\n%s", code, want, so, se)
	}
	var rep report
	if code == 0 || strings.HasPrefix(strings.TrimSpace(so), "{") {
		if err := json.Unmarshal([]byte(so), &rep); err != nil {
			t.Fatalf("doctor --json does not parse: %v\n%s", err, so)
		}
	}
	return rep
}

func TestDoctorBaselinePasses(t *testing.T) {
	e := newEnv(t)
	e.withAPI(baseline())
	rep := e.doctor(t, 0)
	if !rep.OK || len(rep.Unbound) != 1 || rep.Unbound[0] != "app-unbound" {
		t.Fatalf("report = %+v", rep)
	}
	if e.driftFile() {
		t.Fatal("a passing doctor left the drift state")
	}
	if code, so, _ := e.run("doctor"); code != 0 || !strings.Contains(so, "UNBOUND  app-unbound") {
		t.Fatalf("text doctor exit %d:\n%s", code, so)
	}
}

// Each widening of the baseline makes doctor exit 6, arm the drift state, and refuse every
// non-doctor call until a passing doctor clears it.
//
// regression: #9049
func TestDoctorWideningExitsSix(t *testing.T) {
	for name, widen := range map[string]func(*fakeAPI){
		"secrets in read ns":      func(f *fakeAPI) { f.grant("get secrets/ app-one") },
		"secrets cluster-wide":    func(f *fakeAPI) { f.grant("get secrets/ ") },
		"exec in test ns":         func(f *fakeAPI) { f.grant("create pods/exec scratch") },
		"exec in read ns":         func(f *fakeAPI) { f.grant("create pods/exec svc-two") },
		"exec cluster-wide":       func(f *fakeAPI) { f.grant("create pods/exec ") },
		"create pods in read ns":  func(f *fakeAPI) { f.grant("create pods/ app-one") },
		"create via rules review": func(f *fakeAPI) { f.rules["svc-two"] = []string{"get", "create"} },
		"wildcard verb in rules":  func(f *fakeAPI) { f.rules["app-one"] = []string{"*"} },
		"no list namespaces":      func(f *fakeAPI) { delete(f.grants, "list namespaces/ ") },
		"no secrets in test ns":   func(f *fakeAPI) { delete(f.grants, "get secrets/ scratch") },
		// regression: S2 — cluster-scoped writes, bind, escalate and impersonation.
		"create namespaces": func(f *fakeAPI) { f.grant("create namespaces/ ") },
		"delete namespaces": func(f *fakeAPI) { f.grant("delete namespaces/ ") },
		"create crb":        func(f *fakeAPI) { f.grant("create clusterrolebindings.rbac.authorization.k8s.io/ ") },
		"create crole":      func(f *fakeAPI) { f.grant("create clusterroles.rbac.authorization.k8s.io/ ") },
		"bind clusterroles": func(f *fakeAPI) { f.grant("bind clusterroles.rbac.authorization.k8s.io/ ") },
		"escalate croles":   func(f *fakeAPI) { f.grant("escalate clusterroles.rbac.authorization.k8s.io/ ") },
		"impersonate users": func(f *fakeAPI) { f.grant("impersonate users/ ") },
		"impersonate group": func(f *fakeAPI) { f.grant("impersonate groups/ ") },
		"impersonate sa":    func(f *fakeAPI) { f.grant("impersonate serviceaccounts/ ") },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			f := baseline()
			widen(f)
			e.withAPI(f)
			rep := e.doctor(t, 6)
			if rep.OK {
				t.Fatalf("report OK on a widened RBAC: %+v", rep)
			}
			if !e.driftFile() {
				t.Fatal("a failed doctor left no drift state")
			}
			se := e.wantCode(6, "--", "get", "pods")
			if !strings.Contains(se, "drift") {
				t.Fatalf("refusal does not name the drift:\n%s", se)
			}
			// whoami is not doctor, but it runs nothing; it is not held by the drift.
			if code, _, _ := e.run("whoami"); code != 0 {
				t.Fatalf("whoami exit %d", code)
			}
		})
	}
}

// regression: #9049
func TestDoctorPassClearsDrift(t *testing.T) {
	e := newEnv(t)
	f := baseline()
	f.grant("get secrets/ app-one")
	e.withAPI(f)
	e.doctor(t, 6)
	f.mu.Lock()
	delete(f.grants, "get secrets/ app-one")
	f.mu.Unlock()
	e.doctor(t, 0)
	if e.driftFile() {
		t.Fatal("a passing doctor did not clear the drift state")
	}
	e.wantCode(0, "--", "get", "pods")
}

func TestDoctorAPIErrorIsSix(t *testing.T) {
	e := newEnv(t)
	f := baseline()
	f.fail = true
	e.withAPI(f)
	e.doctor(t, 6)
	if e.driftFile() {
		t.Fatal("a doctor that could not check armed the drift state")
	}
}

func TestDoctorChecksCredFirst(t *testing.T) {
	e := newEnv(t)
	e.withAPI(baseline())
	if err := os.Chmod(e.kubecfg, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := e.run("doctor"); code != 6 {
		t.Fatalf("doctor exit %d on a 0644 kubeconfig, want 6", code)
	}
}

func TestWhoamiPrintsNoExpiry(t *testing.T) {
	e := newEnv(t)
	exp := time.Now().Add(72 * time.Hour)
	e.writeKubeconfig(kubeconfigYAML("http://127.0.0.1:1", jwt(exp)))
	code, so, se := e.run("whoami")
	if code != 0 || !strings.Contains(so, "writes: off") || !strings.Contains(so, "user: u") {
		t.Fatalf("whoami exit %d:\n%s%s", code, so, se)
	}
	if strings.Contains(so+se, exp.UTC().Format("2006-01-02")) {
		t.Fatalf("whoami prints the expiry:\n%s", so)
	}
}
