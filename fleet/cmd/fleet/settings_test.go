package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// given sets the least that a controller needs, and then what the test changes.
func given(t *testing.T, change map[string]string) {
	t.Helper()
	m := map[string]string{"DATABASE_URL": "d", "OPERATOR_TOKEN": "o", "ATTEMPT_SECRET": strings.Repeat("s", 32), "FLEET_REPO": "own/repo", "WORKER_IMAGE": "i", "FORGE_URL": "http://f.invalid/", "FORGE_PLAIN_HTTP": "on", "MODEL_URL": "u", "MODEL_KEY": "k", "FLEET_URL": "http://c",
		"FORGE_TOKEN": "t", "FORGE_APP_ID": "", "REVIEWER": "", "POD_IP": "10.0.0.1"}
	for _, k := range strings.Fields("FLEET_CONTROLLER_SERVICE_HOST FORGE FORGE_GIT_URL FORGE_CA_FILE WORKER_CPU WORKER_MEMORY WORKER_MEMORY_LIMIT WORKER_DISK MODEL LEASE_SECONDS BUILD_LIMIT_SECONDS CHECK_LIMIT_SECONDS START_LIMIT_SECONDS MAX_STARTING MAX_LOSSES TRAIN_DEPTH " +
		"FORGE_PARALLEL DATA_CLASS FLEET_ON_BEHALF_OF SHARED_CLAIM CLAIM_NAME WORKER_ENV_FLEET_AGENT_CMD WORKER_ENV_GOPROXY WORKER_ENV_GOFLAGS MODEL_USD_IN MODEL_USD_OUT MODEL_PRICES MODEL_BETAS MODEL_LOGIN CLAUDE_CODE_OAUTH_TOKEN LISTEN") {
		m[k] = ""
	}
	for k, v := range change {
		m[k] = v
	}
	for k, v := range m {
		t.Setenv(k, v)
	}
}

// A setting that is missing or wrong keeps the controller from starting, and is named.
func TestWrongSettingsAreRefused(t *testing.T) {
	for _, c := range [][2]string{{"DATABASE_URL", ""}, {"OPERATOR_TOKEN", ""}, {"ATTEMPT_SECRET", ""}, {"ATTEMPT_SECRET", strings.Repeat("s", 31)}, {"FLEET_REPO", ""}, {"WORKER_IMAGE", ""}, {"FORGE", "bitbucket"}, {"FORGE_URL", "f.invalid"}, {"FORGE_URL", "https://u:p@f.invalid"}, {"FORGE_GIT_URL", "git://f.invalid"}, {"FORGE_PLAIN_HTTP", ""}, {"FORGE_PLAIN_HTTP", "yes"}, {"FLEET_REPO", "repo"}, {"FLEET_REPO", "a/b/c"}, {"MODEL_URL", ""}, {"FLEET_URL", ""},
		{"LEASE_SECONDS", "0"}, {"LEASE_SECONDS", "-1"}, {"LEASE_SECONDS", "13"}, {"BUILD_LIMIT_SECONDS", "2h"}, {"CHECK_LIMIT_SECONDS", "x"}, {"START_LIMIT_SECONDS", "0"},
		{"MAX_STARTING", "many"}, {"MAX_STARTING", "-1"}, {"MAX_LOSSES", "0"}, {"TRAIN_DEPTH", "0"}, {"FORGE_PARALLEL", "0"}, {"MODEL_USD_IN", "NaN"}, {"MODEL_USD_OUT", "-3"}, {"MODEL_USD_OUT", "Inf"},
		{"SHARED_CLAIM", "yes"}, {"MODEL_KEY", ""}, {"MODEL_LOGIN", "both"}, {"MODEL_LOGIN", "subscription"}, {"MODEL_KEY", "sk-ant-oat01-x"}, {"MODEL", "unknown"}, {"MODEL_PRICES", "{"}, {"FORGE_TOKEN", ""}, {"LISTEN", "8080"}, {"REVIEWER", "x"}} {
		given(t, map[string]string{c[0]: c[1]})
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond) // it would wait for its database
		err := controller(ctx)
		cancel()
		name := map[string]string{"MODEL": "MODEL_PRICES"}[c[0]]
		if name == "" {
			name = c[0]
		}
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%q: %v", c[0], c[1], err)
		}
	}
}

// A subscription is used only when it is asked for, with Claude Code and Anthropic only.
func TestSubscriptionSettings(t *testing.T) {
	all := map[string]string{"MODEL_LOGIN": "subscription", "CLAUDE_CODE_OAUTH_TOKEN": "login\n", "MODEL_URL": "https://api.anthropic.com", "MODEL_KEY": "k"}
	given(t, all)
	if _, _, s, err := settings(); err != nil || s.Login != "login" || s.ModelKey != "" {
		t.Errorf("%q %q %v", s.Login, s.ModelKey, err)
	}
	for k, v := range map[string]string{"MODEL_URL": "https://gateway.invalid", "WORKER_ENV_FLEET_AGENT_CMD": "claude -p", "CLAUDE_CODE_OAUTH_TOKEN": " "} {
		given(t, all)
		t.Setenv(k, v)
		if _, _, _, err := settings(); err == nil {
			t.Errorf("%s=%q", k, v)
		}
	}
	given(t, map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "login", "MODEL_KEY": "k"})
	if _, _, s, err := settings(); err != nil || s.Login != "" || s.ModelKey != "k" {
		t.Errorf("used without being asked for: %q %v", s.Login, err)
	}
}

// What holds when nothing is said is the careful choice.
func TestSettingsLeftOut(t *testing.T) {
	given(t, map[string]string{"FLEET_URL": "", "FLEET_CONTROLLER_SERVICE_HOST": "fd00::1", "WORKER_ENV_FLEET_AGENT_CMD": "a", "WORKER_ENV_GOPROXY": "p", "WORKER_ENV_GOFLAGS": "f"})
	_, c, s, err := settings()
	if err != nil {
		t.Fatal(err)
	}
	if c.Settle < 2*time.Second || c.Claim != "repo" || c.DataClass != "real" || c.URL != "http://[fd00::1]:8080" || c.Site.Origin() != "http://f.invalid/own/repo.git" {
		t.Errorf("%+v", c)
	}
	if c.Lease != 12*time.Second || c.BuildLimit != 2*time.Hour || c.CheckLimit != time.Hour || c.StartLimit != 10*time.Minute || c.MaxStarting != 20 || c.MaxLosses != 20 || c.TrainDepth != 8 || c.ForgeParallel != 6 {
		t.Errorf("limits: %+v", c)
	}
	if c.Self != "10.0.0.1:8080" {
		t.Errorf("the other controllers find it at %q", c.Self)
	}
	if why := c.Protected([]string{".github/workflows/ci.yml"}, ""); why == "" {
		t.Error("no path needs the owner")
	}
	if len(c.WorkerEnv) != 3 || c.WorkerEnv["FLEET_AGENT_CMD"] != "a" {
		t.Errorf("the workers' environment: %v", c.WorkerEnv)
	}
	if s.OperatorToken != "o" || s.ModelURL != "u" {
		t.Errorf("%+v", s)
	}
	given(t, map[string]string{"FLEET_REPO": "own/MyRepo"}) // the old tools name the claim with the same letters
	if _, c, _, err := settings(); err != nil || c.Claim != "MyRepo" {
		t.Errorf("the claim's name: %q, %v", c.Claim, err)
	}
	given(t, map[string]string{"SHARED_CLAIM": "off", "MAX_STARTING": "0", "WORKER_ENV_OPERATOR_TOKEN": "x"})
	if _, c, _, err = settings(); err != nil || c.Claim != "" || c.MaxStarting != 0 || len(c.WorkerEnv) != 0 {
		t.Errorf("%+v %v", c, err)
	}
}

// The owner's commands send the owner's token, and what the controller refuses is an error.
func TestOwnersCommands(t *testing.T) {
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.WriteHeader(code)
		_, _ = io.WriteString(w, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(b))
	}))
	defer srv.Close()
	t.Setenv("FLEET_URL", srv.URL)
	t.Setenv("OPERATOR_TOKEN", "tok")
	b, err := request(t.Context(), "POST", "/api/jobs", []byte("x"))
	if err != nil || string(b) != "POST /api/jobs Bearer tok x" {
		t.Errorf("%s %v", b, err)
	}
	for _, code = range []int{204, 401, 409, 500} {
		if err := call(t.Context(), "POST", "/api/resume", nil); err == nil {
			t.Errorf("%d was taken for a yes", code)
		}
	}
}
