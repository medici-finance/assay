package kube

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Workers run without multipath TCP whatever their image says, like every other container in the repository.
func TestWorkerPodTurnsOffMPTCP(t *testing.T) {
	var pod struct {
		Spec struct {
			Containers []struct {
				Env []struct{ Name, Value string }
			}
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &pod); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("t"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &Client{base: srv.URL, ns: "work", tokenFile: token, http: srv.Client()}
	if err := c.Create(t.Context(), PodSpec{Name: "a", Env: map[string]string{"FLEET_URL": "u"}}); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range pod.Spec.Containers {
		for _, e := range c.Env {
			got[e.Name] = e.Value
		}
	}
	if got["GODEBUG"] != "multipathtcp=0" || got["FLEET_URL"] != "u" {
		t.Errorf("env = %v", got)
	}
}
