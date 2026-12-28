package kube

import (
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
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

// Code that nobody trusts runs in these pods, so every field of one is a rule: no account, no privileges, no names to
// look up, a limit to all it uses, and an end that comes also when its node is dead.
func TestWorkerPod(t *testing.T) {
	const want = `{"apiVersion": "v1", "kind": "Pod",
		"metadata": {"name": "a-7", "labels": {"app.kubernetes.io/managed-by": "assay-fleet", "app.kubernetes.io/name": "fleet-worker", "job": "7"}},
		"spec": {"restartPolicy": "Never", "serviceAccountName": "worker", "automountServiceAccountToken": false, "enableServiceLinks": false,
			"dnsPolicy": "None", "dnsConfig": {"nameservers": ["127.0.0.1"]}, "terminationGracePeriodSeconds": 1, "activeDeadlineSeconds": 9,
			"securityContext": {"runAsNonRoot": true, "runAsUser": 65532, "runAsGroup": 65532, "fsGroup": 65532, "seccompProfile": {"type": "RuntimeDefault"}},
			"tolerations": [{"key": "node.kubernetes.io/not-ready", "operator": "Exists", "effect": "NoExecute", "tolerationSeconds": 20},
				{"key": "node.kubernetes.io/unreachable", "operator": "Exists", "effect": "NoExecute", "tolerationSeconds": 20}],
			"containers": [{"name": "worker", "image": "i", "imagePullPolicy": "IfNotPresent", "args": ["worker"],
				"env": [{"name": "GODEBUG", "value": "multipathtcp=0"}, {"name": "FLEET_URL", "value": "u"}],
				"resources": {"requests": {"cpu": "1", "memory": "1Gi"}, "limits": {"memory": "3Gi", "ephemeral-storage": "2Gi"}},
				"securityContext": {"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "capabilities": {"drop": ["ALL"]}},
				"volumeMounts": [{"name": "work", "mountPath": "/work"}, {"name": "tmp", "mountPath": "/tmp"}]}],
			"volumes": [{"name": "work", "emptyDir": {"sizeLimit": "2Gi"}}, {"name": "tmp", "emptyDir": {"sizeLimit": "2Gi"}}]}}`
	var asked string
	var got, all any
	c := cluster(t, func(w http.ResponseWriter, r *http.Request) {
		asked = r.Method + " " + r.URL.RequestURI() + " " + r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
	}, own)
	if err := json.Unmarshal([]byte(want), &all); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(t.Context(), PodSpec{Name: "a-7", Image: "i", LimitSecs: 9, CPU: "1", Memory: "1Gi", MemoryLimit: "3Gi", Disk: "2Gi",
		Env: map[string]string{"FLEET_URL": "u"}, Labels: map[string]string{"job": "7"}}); err != nil {
		t.Fatal(err)
	}
	if asked != "POST /api/v1/namespaces/work/pods application/json" {
		t.Errorf("asked for %q", asked)
	}
	if !reflect.DeepEqual(got, all) {
		raw, _ := json.MarshalIndent(got, "", " ")
		t.Errorf("the pod is %s", raw)
	}
}

// What the controller knows of a pod, for each state that the cluster tells.
func TestPodStates(t *testing.T) {
	const made = "2026-01-02T03:04:05Z"
	answer := `{"items":[
		{"metadata":{"name":"runs","creationTimestamp":"` + made + `"},"status":{"phase":"Running","containerStatuses":[{"state":{"running":{}}}]}},
		{"metadata":{"name":"waits","creationTimestamp":"` + made + `"},"status":{"phase":"Pending","containerStatuses":[{"state":{"waiting":{"reason":"ImagePullBackOff"}}}]}},
		{"metadata":{"name":"ended","creationTimestamp":"` + made + `","deletionTimestamp":"` + made + `"},"status":{"phase":"Failed","reason":"x","containerStatuses":[{"state":{"terminated":{"reason":"OOMKilled","exitCode":137}}}]}},
		{"metadata":{"name":"evicted","creationTimestamp":"` + made + `"},"status":{"phase":"Failed","reason":"Evicted","containerStatuses":[{"state":{}}]}}]}`
	code := 200
	c := cluster(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error(r.Method)
		}
		w.WriteHeader(code)
		_, _ = io.WriteString(w, answer)
	}, own)
	at, _ := time.Parse(time.RFC3339, made)
	want := []Pod{{Name: "runs", Phase: "Running", Created: at, Ready: true}, {Name: "waits", Phase: "Pending", Created: at, Reason: "ImagePullBackOff"},
		{Name: "ended", Phase: "Failed", Created: at, Leaving: true, Reason: "OOMKilled (exit 137)", Exit: 137}, {Name: "evicted", Phase: "Failed", Created: at, Reason: "Evicted"}}
	if got, err := c.List(t.Context()); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v %v", got, err)
	}
	for _, code = range []int{300, 500} { // no list is not an empty list: the pods would count as gone
		if got, err := c.List(t.Context()); err == nil {
			t.Errorf("%d: %v", code, got)
		}
	}
	code, answer = 200, `{"items":[`
	if got, err := c.List(t.Context()); err == nil {
		t.Errorf("half an answer: %v", got)
	}
}

// Without its account the client does nothing. An address of version 6 needs brackets.
func TestAccountOfTheController(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "fd00::1")
	t.Setenv("KUBERNETES_SERVICE_PORT", "443")
	dir := t.TempDir() + "/"
	if _, err := fromAccount(dir, "work"); err == nil || !strings.Contains(err.Error(), "ca.crt") {
		t.Error(err)
	}
	ca, _ := os.ReadFile("testdata/other-ca.crt")
	_ = os.WriteFile(dir+"ca.crt", ca, 0o600)
	c, err := fromAccount(dir, "work")
	if err != nil || c.base != "https://[fd00::1]:443" || c.http.Timeout == 0 {
		t.Fatalf("%+v %v", c, err)
	}
	if err := c.Create(t.Context(), PodSpec{Name: "a"}); err == nil || !strings.Contains(err.Error(), "token") {
		t.Errorf("asked without a token: %v", err)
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
		if last := urls[len(urls)-1]; last != "DELETE /api/v1/namespaces/work/pods/a?gracePeriodSeconds=0" {
			t.Errorf("asked for %q", last)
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
	if !slices.Equal(urls, []string{"DELETE /api/v1/namespaces/work/pods?gracePeriodSeconds=0&" + only, "GET /api/v1/namespaces/work/pods?" + only}) {
		t.Errorf("asked for %q", urls)
	}
}

// A refusal may repeat the pod that was asked for, with its token. The error is stored and shown, and its text is cut.
func TestNoSecretInARefusal(t *testing.T) {
	body := ""
	c := cluster(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = io.WriteString(w, body)
	}, own)
	for _, s := range fakes.Secrets() {
		for _, at := range []int{0, 2000 - len(s.Text)/2, 2000 - 9} {
			body = strings.Repeat("-", at) + " " + s.Text
			err := c.Create(t.Context(), PodSpec{Name: "a"})
			if err == nil || !strings.Contains(err.Error(), "422") || s.Left(err.Error()) != "" || len(err.Error()) > 2200 {
				t.Errorf("at %d: %s: %v", at, s.Left(fmt.Sprint(err)), err)
			}
		}
	}
}
