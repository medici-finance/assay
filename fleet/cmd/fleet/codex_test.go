package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

const poolAnswer = `{"on":true,"note":"","logins":[{"name":"kim","kind":"chatgpt","state":"used","since":"2027-01-01T10:00:00Z","job":7,"key":"s/1","work":"build","note":""},
{"name":"bo","kind":"key","state":"resting","since":"2027-01-01T10:00:00Z","until":"2027-01-01T15:30:00Z","note":"its limit is reached"}]}`

func TestCodexCommand(t *testing.T) {
	ai := &fakes.OpenAI{}
	good := ai.ChatGPT("kim")
	var asked, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		asked, body = r.Method+" "+r.URL.Path, string(b)
		_, _ = io.WriteString(w, poolAnswer)
	}))
	defer srv.Close()
	t.Setenv("FLEET_URL", srv.URL)
	t.Setenv("OPERATOR_TOKEN", "o")
	for _, c := range []struct{ args, in, asked, err string }{
		{"list", "", "GET /api/codex", ""},
		{"add kim", good, "POST /api/codex/kim/add", ""},
		{"add kim --replace", good, "POST /api/codex/kim/add", ""},
		{"renew kim", good, "POST /api/codex/kim/renew", ""},
		{"remove kim", "", "POST /api/codex/kim/remove", ""},
		{"release kim", "", "POST /api/codex/kim/release", ""},
		{"release --force kim", "", "POST /api/codex/kim/release", ""},
		{"remove --force kim", "", "", "fleet codex add NAME"},
		{"add kim --ask=chatgpt", "", "POST /api/codex/kim/add", ""},
		{"renew kim --replace --ask=key", "", "POST /api/codex/kim/renew", ""},
		{"add kim --ask=x", "", "", "fleet codex add NAME"}, {"remove kim --ask=key", "", "", "fleet codex add NAME"},
		{"add kim", "{}", "", "neither a ChatGPT login nor an API key"},
		{"add ../kim", good, "", "a name has"},
		{"add", good, "", "fleet codex add NAME"}, {"eat kim", "", "", "fleet codex add NAME"}, {"list --replace", "", "", "fleet codex add NAME"}, {"remove kim --replace", "", "", "fleet codex add NAME"},
	} {
		asked, body = "", ""
		var out bytes.Buffer
		err := codexCommand(context.Background(), strings.Fields(c.args), strings.NewReader(c.in), &out)
		if asked != c.asked || (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: asked %q, %v", c.args, asked, err)
		}
		if err != nil {
			continue
		}
		if _, kind, ok := strings.Cut(c.args, "--ask="); ok {
			var q struct{ Auth, Ask string }
			if json.Unmarshal([]byte(body), &q) != nil || q.Ask != kind || q.Auth != "" || out.String() != "kim: can be stored\n" {
				t.Errorf("%s: sent %s, said %s", c.args, body, &out)
			}
			continue
		}
		for _, want := range []string{"kim   ChatGPT  in use ", "build of s/1 (job 7)", "bo    API key  resting until 2027-01-01 15:30 UTC"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s: no %q in\n%s", c.args, want, &out)
			}
		}
		var sent struct {
			Auth    string
			Replace bool
			Force   bool
		}
		if force := strings.Contains(c.args, "--force"); force != strings.Contains(out.String(), "OpenBao was not asked") || json.Unmarshal([]byte(cmp.Or(body, "{}")), &sent) != nil || sent.Force != force {
			t.Errorf("%s: sent %.60s, said %s", c.args, body, &out)
		}
		if c.in != "" && (json.Unmarshal([]byte(body), &sent) != nil || sent.Auth != good || sent.Replace != strings.Contains(c.args, "--replace")) {
			t.Errorf("%s: sent %.60s", c.args, body)
		}
	}
}

func TestSettingsOfThePool(t *testing.T) {
	pool := map[string]string{"FLEET_REPO": "o/r", "MODEL_LOGIN": "codex", "MODEL_KEY": "", "MODEL": "m", "CODEX_POOL_ADDR": "https://bao.example.com:8200", "CODEX_POOL_ROLE": "fleet", "CODEX_POOL_MOUNT": "kv/codex-logins", "CODEX_POOL_PATH": "pool", "CODEX_RUNS_PER_DAY": "20",
		"CODEX_POOL_AUTH": "", "CODEX_POOL_TOKEN_FILE": "", "CODEX_POOL_CA_FILE": "", "MODEL_PRICES": "", "WORKER_NODE_SELECTOR": ""}
	given(t, pool)
	_, cfg, scfg, err := settings()
	if err != nil {
		t.Fatal(err)
	}
	if p := cfg.Pool; p == nil || p.Mount != "kv/codex-logins" || p.Path != "pool" || p.Auth != "kubernetes" || p.TokenFile != "/var/run/secrets/openbao/token" || cfg.CodexRuns != 20 || scfg.ModelKey != "" || scfg.Login != "" {
		t.Errorf("%+v %+v", cfg.Pool, scfg)
	}
	for _, c := range [][3]string{{"CODEX_POOL_ADDR", "", "CODEX_POOL_ADDR"}, {"CODEX_POOL_ADDR", "http://bao.example.com", "https"}, {"CODEX_POOL_ROLE", "", "CODEX_POOL_ROLE"}, {"CODEX_POOL_MOUNT", "", "CODEX_POOL_MOUNT"},
		{"CODEX_POOL_PATH", "", "CODEX_POOL_PATH"}, {"CODEX_POOL_AUTH", "a b", "CODEX_POOL_AUTH"}, {"CODEX_RUNS_PER_DAY", "", "CODEX_RUNS_PER_DAY"}, {"MODEL", "claude-opus-5-6", "is a model of Anthropic"}, {"CODEX_PUBLIC_REPO", "yes", "must be on or off"}, {"WORKER_ENV_FLEET_AGENT_CMD", "x", "WORKER_ENV_FLEET_AGENT_CMD"}} {
		given(t, pool)
		t.Setenv(c[0], c[1])
		if _, _, _, err := settings(); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s=%s: %v", c[0], c[1], err)
		}
	}
	for v, want := range map[string]bool{"": false, "off": false, "on": true} {
		given(t, pool)
		t.Setenv("CODEX_PUBLIC_REPO", v)
		if _, cfg, _, err := settings(); err != nil || cfg.CodexPublic != want {
			t.Errorf("CODEX_PUBLIC_REPO=%q: %v (%v)", v, cfg.CodexPublic, err)
		}
	}
}

// The script that signs in: the login goes to the fleet on stdin and is nowhere afterwards, whatever happens.
func TestCodexLoginScript(t *testing.T) {
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("no program that makes a terminal")
	}
	path, _ := filepath.Abs("../../deploy/codex-login.sh")
	for _, shell := range []string{"bash", "zsh", "dash"} {
		if _, err := exec.LookPath(shell); err != nil {
			continue
		}
		for name, c := range map[string]struct {
			args, typed, fail string
			got, said         string
			ok                bool
		}{
			"ChatGPT":       {"--context c kim", "", "", `add kim|{"made":"up"}`, "", true},
			"renewed":       {"--context c --renew kim", "", "", `renew kim|{"made":"up"}`, "", true},
			"replaced":      {"--context c --replace kim", "", "", `add kim --replace|{"made":"up"}`, "", true},
			"a key":         {"--context c --key kim", "made-up-key-1\n", "", `add kim|{"auth_mode":"apikey","OPENAI_API_KEY":"made-up-key-1"}`, "", true},
			"no key":        {"--context c --key kim", "a \"b\n", "", "", "that is no API key", false},
			"not taken":     {"--context c kim", "n\n", "add", `add kim|{"made":"up"}`, "not stored", false},
			"sign-in fails": {"--context c kim", "", "login", "", "", false},
			"no pool":       {"--context c kim", "", "list", "", "gives no answer about its pool", false},
			"cannot be":     {"--context c --renew kim", "", "ask", "", "Nobody has to sign in", false},
			"key cannot be": {"--context c --key kim", "", "ask", "", "Nobody has to sign in", false},
			"current":       {"kim", "here\n", "", `add kim|{"made":"up"}`, "", true},
			"another":       {"kim", "there\n", "", "", "nothing changed", false},
			"a bad name":    {"--context c Kim@x", "", "", "", "a name has", false},
		} {
			dir, tmp := t.TempDir(), t.TempDir()
			for prog, text := range map[string]string{
				"codex":   `touch "$OUT/signed-in"; [ "$*" = "login --device-auth" ] && [ "$FAIL" != login ] && grep -q file "$CODEX_HOME/config.toml" && printf '{"made":"up"}' >"$CODEX_HOME/auth.json"`,
				"kubectl": `case "$*" in *current-context) echo here ;; *"codex list") [ "$FAIL" != list ] ;; *" --ask="*) case "$*" in *"--ask=chatgpt"|*"--ask=key") ;; *) exit 9 ;; esac; [ "$FAIL" != ask ] ;; *" -- fleet codex "*) { a=$*; printf '%s|' "${a##* -- fleet codex }"; cat; } >"$OUT/got"; [ "$FAIL" != add ] ;; *) exit 9 ;; esac`,
			} {
				if err := testprog.Write(filepath.Join(dir, prog), []byte("#!/bin/bash\n"+text+"\n")); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("script", "-qec", shell+" "+path+" "+c.args, "/dev/null")
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "TMPDIR="+tmp, "FAIL="+c.fail, "OUT="+dir)
			cmd.Stdin = strings.NewReader(c.typed)
			out, err := cmd.CombinedOutput()
			got, _ := os.ReadFile(filepath.Join(dir, "got"))
			if (err == nil) != c.ok || string(got) != c.got || !strings.Contains(string(out), c.said) {
				t.Errorf("%s, %s: %v, the fleet got %q\n%s", shell, name, err, got, out)
			}
			if _, err := os.Stat(filepath.Join(dir, "signed-in")); err == nil && c.fail == "ask" {
				t.Errorf("%s, %s: somebody had to sign in for nothing", shell, name)
			}
			if left, _ := os.ReadDir(tmp); len(left) != 0 {
				t.Errorf("%s, %s: %v is left", shell, name, left)
			}
		}
	}
}

// late gives a key only when a file is there.
type late struct{ file, key string }

func (l *late) Read(p []byte) (int, error) {
	for range 1000 {
		if _, err := os.Stat(l.file); err == nil && l.key != "" {
			n := copy(p, l.key)
			l.key = ""
			return n, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return 0, io.EOF
}

// Whoever breaks off the sign-in leaves no login behind, with whichever key and shell.
func TestCodexLoginScriptBrokenOff(t *testing.T) {
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("no program that makes a terminal")
	}
	path, _ := filepath.Abs("../../deploy/codex-login.sh")
	for _, shell := range []string{"bash", "zsh", "dash"} {
		if _, err := exec.LookPath(shell); err != nil {
			continue
		}
		for name, key := range map[string]string{"Ctrl-C": "\x03", "Ctrl-\\": "\x1c"} {
			dir, tmp := t.TempDir(), t.TempDir()
			for prog, text := range map[string]string{
				"codex":   `echo x >"$CODEX_HOME/auth.json"; touch "$OUT/ready"; sleep 5`,
				"kubectl": `case "$*" in *"codex list"|*" --ask=chatgpt") ;; *) touch "$OUT/got" ;; esac`,
			} {
				if err := testprog.Write(filepath.Join(dir, prog), []byte("#!/bin/bash\n"+text+"\n")); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("script", "-qec", shell+" "+path+" --context c kim", "/dev/null")
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "TMPDIR="+tmp, "OUT="+dir)
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			go func() { _, _ = io.Copy(in, &late{filepath.Join(dir, "ready"), key}) }()
			out, err := cmd.CombinedOutput()
			if _, stored := os.Stat(filepath.Join(dir, "got")); err == nil || stored == nil {
				t.Errorf("%s, %s: %v, it went on\n%s", shell, name, err, out)
			}
			if left, _ := os.ReadDir(tmp); len(left) != 0 {
				t.Errorf("%s, %s: %v is left", shell, name, left)
			}
		}
	}
}
