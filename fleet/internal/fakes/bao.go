package fakes

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/bodycap"
)

// Bao is an OpenBao for tests, with a wire in front of it that can be cut. If FLEET_TEST_BAO names the program, the real one runs behind that
// wire, in dev mode, with Kubernetes auth against a stand-in for the cluster's TokenReview; otherwise a careful imitation does.
type Bao struct {
	// Fault is asked about each request. "": it goes through. "cut": it never arrives. "lost": it is carried out, but nobody hears of it.
	// "sealed": 503. "hang": no answer until the caller gives up.
	Fault func(method, path string) string
	Real  bool

	dir   string
	front *httptest.Server
	back  http.Handler
	stop  []func()
	mu    sync.Mutex
	asked []string
	fake  *baoStore
}

// baoJWT is the service account's token, as far as OpenBao looks into it before it asks the cluster.
var baoJWT = strings.Replace(jwt(map[string]any{"aud": []string{"openbao"}, "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nbf": time.Now().Unix(), "sub": baoAccount,
	"kubernetes.io": map[string]any{"namespace": "fleet", "serviceaccount": map[string]string{"name": "fleet-controller", "uid": "u"}}}),
	enc([]byte(`{"alg":"none"}`)), enc([]byte(`{"alg":"RS256"}`)), 1)

const (
	baoAccount = "system:serviceaccount:fleet:fleet-controller"
	// BaoPolicy is all that the controller may do. SETUP.md has the same text.
	BaoPolicy = `path "kv/codex-logins/data/pool/*" { capabilities = ["create", "read", "update"] }
path "kv/codex-logins/metadata/pool/" { capabilities = ["list"] }
path "kv/codex-logins/metadata/pool/*" { capabilities = ["read", "delete"] }`
)

// NewBao starts one with an empty store, in which writes without compare-and-swap are refused.
func NewBao(dir string) (*Bao, error) {
	b := &Bao{dir: dir}
	if err := os.WriteFile(filepath.Join(dir, "jwt"), []byte(baoJWT+"\n"), 0o600); err != nil {
		return nil, err
	}
	b.front = httptest.NewServer(http.HandlerFunc(b.serve))
	b.stop = append(b.stop, func() { b.front.CloseClientConnections(); b.front.Close() })
	if bin := os.Getenv("FLEET_TEST_BAO"); bin != "" {
		b.Real = true
		if err := b.start(bin); err != nil {
			b.Close()
			return nil, err
		}
		return b, nil
	}
	b.fake = &baoStore{data: map[string][]json.RawMessage{}, tokens: map[string]string{"root": "root"}}
	b.back = b.fake
	return b, nil
}

// Close ends it.
func (b *Bao) Close() {
	for i := len(b.stop) - 1; i >= 0; i-- {
		b.stop[i]()
	}
	b.stop = nil
}

// Config is what a controller is given.
func (b *Bao) Config() bao.Config {
	return bao.Config{Addr: b.front.URL, Auth: "kubernetes", Role: "fleet", Mount: "kv/codex-logins", Path: "pool", TokenFile: filepath.Join(b.dir, "jwt")}
}

// Asked lists the requests so far, as "METHOD path".
func (b *Bao) Asked() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.asked...)
}

func (b *Bao) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	b.mu.Lock()
	b.asked = append(b.asked, r.Method+" "+path)
	fault := b.Fault
	b.mu.Unlock()
	how := ""
	if fault != nil {
		how = fault(r.Method, path)
	}
	body, err := bodycap.ReadForgeBodyUpTo(r.Body, "request", 4<<20)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cut := func() {
		if c, _, err := http.NewResponseController(w).Hijack(); err == nil {
			_ = c.Close()
		}
	}
	switch how {
	case "cut":
		cut()
		return
	case "hang":
		<-r.Context().Done()
		return
	case "sealed":
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"errors":["Vault is sealed"]}`)
		return
	}
	in := r.Clone(context.WithoutCancel(r.Context()))
	in.Body, in.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	rec := httptest.NewRecorder()
	b.back.ServeHTTP(rec, in)
	if how == "lost" {
		cut()
		return
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write(rec.Body.Bytes())
}

// SetFault changes what the wire does.
func (b *Bao) SetFault(f func(method, path string) string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Fault = f
}

// admin makes a request past the wire, with all rights.
func (b *Bao) admin(method, path string, in any) (int, []byte) {
	body, _ := json.Marshal(in)
	r := httptest.NewRequest(method, "/v1/"+path, bytes.NewReader(body))
	r.Header.Set("X-Vault-Token", "root")
	rec := httptest.NewRecorder()
	b.back.ServeHTTP(rec, r)
	return rec.Code, rec.Body.Bytes()
}

// Get reads a login as the owner would. version is 0 if there is none.
func (b *Bao) Get(name string) (e bao.Entry) {
	code, body := b.admin(http.MethodGet, "kv/codex-logins/data/pool/"+name, nil)
	var out struct {
		Data struct {
			Data     bao.Entry
			Metadata struct{ Version int }
		}
	}
	if code == http.StatusOK && json.Unmarshal(body, &out) == nil {
		e = out.Data.Data
		e.Version = out.Data.Metadata.Version
	}
	return e
}

// Put writes one as the owner would, whatever is there.
func (b *Bao) Put(name, auth, reserved string) error {
	return b.Raw(name, bao.Entry{Auth: auth, Reserved: reserved})
}

// Raw is Put with any fields.
func (b *Bao) Raw(name string, data any) error {
	code, body := b.admin(http.MethodPost, "kv/codex-logins/data/pool/"+url.PathEscape(name), map[string]any{"options": map[string]int{"cas": b.version(name)}, "data": data})
	if code != http.StatusOK {
		return fmt.Errorf("put: %d %s", code, body)
	}
	return nil
}

// Drop deletes the newest version only, as "bao kv delete" does.
func (b *Bao) Drop(name string) error {
	if code, body := b.admin(http.MethodDelete, "kv/codex-logins/data/pool/"+url.PathEscape(name), nil); code != http.StatusNoContent {
		return fmt.Errorf("drop: %d %s", code, body)
	}
	return nil
}

func (b *Bao) version(name string) int {
	_, body := b.admin(http.MethodGet, "kv/codex-logins/data/pool/"+url.PathEscape(name), nil)
	var out struct {
		Data struct{ Metadata struct{ Version int } }
	}
	_ = json.Unmarshal(body, &out)
	return out.Data.Metadata.Version
}

func (b *Bao) start(bin string) error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr := l.Addr().String()
	_ = l.Close()
	cmd := exec.Command(bin, "server", "-dev", "-dev-no-store-token", "-dev-root-token-id=root", "-dev-listen-address="+addr)
	cmd.Env = []string{"HOME=" + b.dir, "PATH=" + os.Getenv("PATH")}
	if err := cmd.Start(); err != nil {
		return err
	}
	b.stop = append(b.stop, func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	hc := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 32}}
	b.back = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out, _ := http.NewRequest(r.Method, "http://"+addr+r.URL.RequestURI(), r.Body)
		out.Header = r.Header.Clone()
		resp, err := hc.Do(out)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := bodycap.ReadForgeBodyUpTo(resp.Body, "answer", 4<<20)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
	})
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if code, _ := b.admin(http.MethodGet, "sys/health", nil); code == http.StatusOK {
			break
		}
		if time.Now().After(end) {
			return errors.New("OpenBao does not start")
		}
	}
	// The cluster, as far as OpenBao asks it: whose is this token?
	review := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Spec struct {
				Token     string
				Audiences []string
			}
		}
		body, err := bodycap.ReadForgeBodyUpTo(r.Body, "request", 1<<20)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.Unmarshal(body, &in)
		status := map[string]any{"authenticated": false}
		if in.Spec.Token == baoJWT {
			status = map[string]any{"authenticated": true, "audiences": in.Spec.Audiences, "user": map[string]any{"username": baoAccount, "uid": "u",
				"groups": []string{"system:serviceaccounts"}}}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"apiVersion": "authentication.k8s.io/v1", "kind": "TokenReview", "status": status})
	}))
	b.stop = append(b.stop, review.Close)
	for _, s := range []struct {
		path string
		in   any
	}{
		{"sys/mounts/kv/codex-logins", map[string]any{"type": "kv", "options": map[string]string{"version": "2"}}},
		{"sys/auth/kubernetes", map[string]any{"type": "kubernetes"}},
		{"auth/kubernetes/config", map[string]any{"kubernetes_host": review.URL, "kubernetes_ca_cert": string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: review.Certificate().Raw})), "disable_local_ca_jwt": true, "token_reviewer_jwt": "reviewer"}},
		{"sys/policies/acl/fleet", map[string]any{"policy": BaoPolicy}},
		{"auth/kubernetes/role/fleet", map[string]any{"bound_service_account_names": "fleet-controller", "bound_service_account_namespaces": "fleet", "audience": "openbao",
			"token_policies": "fleet", "token_ttl": "2m", "token_max_ttl": "2m", "token_no_default_policy": false}},
	} {
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
			code, body := b.admin(http.MethodPost, s.path, s.in)
			if code < 300 {
				break
			}
			if time.Now().After(end) {
				return fmt.Errorf("%s: %d %s", s.path, code, body)
			}
		}
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) { // a new KV store is upgraded for a moment
		code, body := b.admin(http.MethodPost, "kv/codex-logins/config", map[string]any{"cas_required": true})
		if code < 300 {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("cas_required: %d %s", code, body)
		}
	}
}

// baoStore imitates what the fleet uses of OpenBao: Kubernetes auth, a KV version 2 store that asks for compare-and-swap, and the policy.
type baoStore struct {
	mu     sync.Mutex
	data   map[string][]json.RawMessage
	tokens map[string]string
	made   int
}

func (s *baoStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, err := bodycap.ReadForgeBodyUpTo(r.Body, "request", 4<<20)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	answer := func(code int, v any) {
		w.WriteHeader(code)
		if v != nil {
			_ = json.NewEncoder(w).Encode(v)
		}
	}
	refuse := func(code int, why ...string) {
		if why == nil {
			why = []string{}
		}
		answer(code, map[string]any{"errors": why})
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	if path == "auth/kubernetes/login" {
		var in struct{ Role, JWT string }
		_ = json.Unmarshal(body, &in)
		if in.Role != "fleet" || in.JWT != baoJWT {
			refuse(http.StatusForbidden, "permission denied")
			return
		}
		s.made++
		token := fmt.Sprintf("made-up-token-%d", s.made)
		s.tokens[token] = "fleet"
		answer(http.StatusOK, map[string]any{"auth": map[string]any{"client_token": token}})
		return
	}
	token := r.Header.Get("X-Vault-Token")
	if s.tokens[token] == "" {
		refuse(http.StatusForbidden, "permission denied")
		return
	}
	if path == "auth/token/revoke-self" {
		delete(s.tokens, token)
		answer(http.StatusNoContent, nil)
		return
	}
	if name, ok := strings.CutPrefix(path, "kv/codex-logins/data/pool/"); ok && !strings.Contains(name, "/") {
		all := s.data[name]
		if r.Method == http.MethodGet {
			if len(all) == 0 {
				refuse(http.StatusNotFound)
				return
			}
			code := http.StatusOK
			if all[len(all)-1] == nil {
				code = http.StatusNotFound
			}
			answer(code, map[string]any{"data": map[string]any{"data": all[len(all)-1], "metadata": map[string]int{"version": len(all)}}})
			return
		}
		if r.Method == http.MethodDelete && s.tokens[token] == "root" {
			all[len(all)-1] = nil
			answer(http.StatusNoContent, nil)
			return
		}
		var in struct {
			Options struct{ CAS *int }
			Data    json.RawMessage
		}
		_ = json.Unmarshal(body, &in)
		switch {
		case in.Options.CAS == nil:
			refuse(http.StatusBadRequest, "check-and-set parameter required for this call")
		case *in.Options.CAS != len(all):
			refuse(http.StatusBadRequest, "check-and-set parameter did not match the current version")
		default:
			s.data[name] = append(all, in.Data)
			answer(http.StatusOK, map[string]any{"data": map[string]int{"version": len(all) + 1}})
		}
		return
	}
	if name, ok := strings.CutPrefix(path, "kv/codex-logins/metadata/pool/"); ok && r.Method == http.MethodDelete && name != "" {
		delete(s.data, name)
		answer(http.StatusNoContent, nil)
		return
	}
	if path == "kv/codex-logins/metadata/pool/" && r.URL.Query().Get("list") == "true" {
		names := []string{}
		for n := range s.data {
			names = append(names, n)
		}
		if len(names) == 0 {
			refuse(http.StatusNotFound)
			return
		}
		answer(http.StatusOK, map[string]any{"data": map[string]any{"keys": names}})
		return
	}
	refuse(http.StatusForbidden, "permission denied")
}
