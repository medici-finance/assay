//go:build unix

package main

import (
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The program hides its own secrets in all that it prints about a failure, whatever they look like and whoever repeats them.
func TestOwnSecretsAreNotPrinted(t *testing.T) {
	secrets := map[string]string{"DATABASE_URL": "postgres://fleet:odd-database-word@db.invalid/fleet", "OPERATOR_TOKEN": "odd-operator-word", "ATTEMPT_SECRET": "odd-attempt-word", "MODEL_KEY": "odd-model-word", "CLAUDE_CODE_OAUTH_TOKEN": "odd-login-word",
		"FORGE_TOKEN": "odd-forge-word", "REVIEWER_FORGE_TOKEN": "odd-reviewer-word"}
	all := ""
	for _, v := range secrets {
		all += v + " and "
	}
	all += "odd-database-word"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "refused: "+all, http.StatusConflict) }))
	defer srv.Close()
	cmd := exec.Command("/proc/self/exe", "status")
	cmd.Env = append(os.Environ(), "FLEET_TEST_MAIN=1", "FLEET_URL="+srv.URL)
	for k, v := range secrets {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "refused: [redacted] and") || strings.Contains(string(out), "-word") {
		t.Errorf("%v: %s", err, out)
	}
}

// Every log and message goes through the writer that hides them; only the usage and the init, which knows nothing, print directly.
func TestLogsHideSecrets(t *testing.T) {
	was := log.Writer()
	defer log.SetOutput(was)
	if hideSecrets(); log.Writer() != stderr {
		t.Error("the standard log goes past it")
	}
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.Lines(string(src)) {
		if strings.Contains(l, "os.Stderr") && !strings.Contains(l, "usage") && !strings.Contains(l, "redact.Writer(") {
			t.Errorf("this prints past it: %s", l)
		}
	}
}
