package kube

import (
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cluster is an API server with its own certificate, and a client made from a service account that trusts ca.
func cluster(t *testing.T, h http.HandlerFunc, ca func(*httptest.Server) []byte) *Client {
	t.Helper()
	srv := httptest.NewUnstartedServer(h)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	host, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	t.Setenv("KUBERNETES_SERVICE_HOST", host)
	t.Setenv("KUBERNETES_SERVICE_PORT", port)
	dir := t.TempDir() + "/"
	for name, text := range map[string][]byte{"ca.crt": ca(srv), "token": []byte("account-token\n")} {
		if err := os.WriteFile(filepath.Join(dir, name), text, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := fromAccount(dir, "work")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func own(s *httptest.Server) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
}

// Only a server with a certificate of the cluster's CA gets the account's token, and no proxy stands in between.
func TestClusterMustProveItself(t *testing.T) {
	var asked []string
	answer := func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Header.Get("Authorization"))
		_, _ = io.WriteString(w, `{"items":[]}`)
	}
	other, err := os.ReadFile("testdata/other-ca.crt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cluster(t, answer, func(*httptest.Server) []byte { return other }).List(t.Context()); err == nil || len(asked) != 0 {
		t.Errorf("a server that the cluster's CA did not sign was trusted, and got %q", asked)
	}
	c := cluster(t, answer, own)
	if tr, is := c.http.Transport.(*http.Transport); !is || tr.Proxy != nil {
		t.Error("the account's token can go through a proxy")
	}
	if _, err := c.List(t.Context()); err != nil || len(asked) != 1 || asked[0] != "Bearer account-token" {
		t.Errorf("the real one: %v, got %q", err, asked)
	}
}

// Code that nobody trusts runs in these pods.
func TestWorkerPodHasNoPrivileges(t *testing.T) {
	var pod map[string]any
	c := cluster(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&pod); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
	}, own)
	if err := c.Create(t.Context(), PodSpec{Name: "a", LimitSecs: 9, MemoryLimit: "1Gi", Disk: "2Gi"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(pod["spec"])
	for _, want := range []string{`"automountServiceAccountToken":false`, `"restartPolicy":"Never"`, `"runAsNonRoot":true`, `"allowPrivilegeEscalation":false`, `"readOnlyRootFilesystem":true`,
		`"capabilities":{"drop":["ALL"]}`, `"seccompProfile":{"type":"RuntimeDefault"}`, `"activeDeadlineSeconds":9`, `"dnsPolicy":"None"`, `"nameservers":["127.0.0.1"]`,
		`"limits":{"ephemeral-storage":"2Gi","memory":"1Gi"}`, `"enableServiceLinks":false`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the pod has no %s: %s", want, raw)
		}
	}
}

// Where and how a worker is isolated is the cluster owner's choice. What is not set is left to the cluster.
func TestWorkerPlacement(t *testing.T) {
	var raw string
	c := cluster(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		raw = string(b)
		w.WriteHeader(http.StatusCreated)
	}, own)
	set := []string{`"runtimeClassName":"sandboxed"`, `"nodeSelector":{"pool":"jobs"}`, `"cpu":"2"`}
	for _, s := range []PodSpec{{Name: "a"}, {Name: "a", RuntimeClass: "sandboxed", NodeSelector: map[string]string{"pool": "jobs"}, CPULimit: "2"}} {
		if err := c.Create(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		for _, want := range set {
			if strings.Contains(raw, want) != (s.CPULimit != "") {
				t.Errorf("%+v: wrong for %s: %s", s, want, raw)
			}
		}
		if s.CPULimit == "" && (strings.Contains(raw, "runtimeClassName") || strings.Contains(raw, "nodeSelector")) {
			t.Errorf("set although not asked: %s", raw)
		}
	}
}

// Creating what is there and deleting what is gone succeed; any other refusal is an error. Only the fleet's pods are touched.
func TestPodCallsSortTheAnswers(t *testing.T) {
	code, body := 0, ""
	var urls []string
	c := cluster(t, func(w http.ResponseWriter, r *http.Request) {
		urls = append(urls, r.Method+" "+r.URL.RequestURI())
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}, own)
	for _, tc := range []struct {
		code         int
		body         string
		create, kill bool // succeed
	}{{200, "{}", true, true}, {409, `{"reason":"AlreadyExists"}`, true, false}, {409, `{"reason":"Conflict"}`, false, false}, {404, "{}", false, true}, {403, "{}", false, false}, {500, "{}", false, false}} {
		code, body = tc.code, tc.body
		if err := c.Create(t.Context(), PodSpec{Name: "a"}); (err == nil) != tc.create {
			t.Errorf("create, %d %s: %v", code, body, err)
		}
		if err := c.Delete(t.Context(), "a"); (err == nil) != tc.kill {
			t.Errorf("delete, %d %s: %v", code, body, err)
		}
	}
	code, body, urls = 200, "{}", nil
	if err := c.DeleteAll(t.Context()); err != nil {
		t.Error(err)
	}
	if _, err := c.List(t.Context()); err != nil {
		t.Error(err)
	}
	const only = "labelSelector=app.kubernetes.io%2Fmanaged-by%3Dassay-fleet"
	if len(urls) != 2 || !strings.HasSuffix(urls[0], "/namespaces/work/pods?gracePeriodSeconds=0&"+only) || !strings.HasSuffix(urls[1], "/namespaces/work/pods?"+only) {
		t.Errorf("asked for %q", urls)
	}
}
