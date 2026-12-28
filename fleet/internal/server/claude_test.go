package server

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/fleet/internal/testprog"
	workerside "github.com/medici-finance/assay/fleet/internal/worker"
)

// anthropic is a stand-in that speaks TLS under the real name. It returns the certificate that a client has to trust.
func anthropic(t *testing.T, h http.HandlerFunc) (addr, ca string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"api.anthropic.com"}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca = filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewUnstartedServer(h)
	s.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	s.StartTLS()
	t.Cleanup(s.Close)
	return s.Listener.Addr().String(), ca
}

func events(w http.ResponseWriter, stop, block, delta string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range []string{`{"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"claude-opus-5-6","content":[],"stop_reason":null,"usage":{"input_tokens":1000,"output_tokens":1}}}`,
		`{"type":"content_block_start","index":0,"content_block":` + block + `}`, `{"type":"content_block_delta","index":0,"delta":` + delta + `}`, `{"type":"content_block_stop","index":0}`,
		`{"type":"message_delta","delta":{"stop_reason":"` + stop + `"},"usage":{"output_tokens":50}}`, `{"type":"message_stop"}`} {
		kind, _, _ := strings.Cut(strings.TrimPrefix(e, `{"type":"`), `"`)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, e)
	}
}

// The whole way with the real Claude Code: worker, tunnel, a stand-in for Anthropic, and the finished work back at the controller.
// FLEET_TEST_CLAUDE is the path of the program.
func TestRealClaudeCodeThroughTheTunnel(t *testing.T) {
	bin := os.Getenv("FLEET_TEST_CLAUDE")
	if bin == "" {
		t.Skip("FLEET_TEST_CLAUDE is not set")
	}
	var mu sync.Mutex
	var paths, bodies []string
	addr, ca := anthropic(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		paths = append(paths, r.URL.Path)
		if got := r.Header.Get("Authorization"); got != "Bearer "+plan {
			t.Errorf("%s came with %q", r.URL.Path, got)
		}
		if r.URL.Path != "/v1/messages" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		bodies = append(bodies, string(b))
		if len(bodies) == 1 {
			events(w, "tool_use", `{"type":"tool_use","id":"toolu_1","name":"Bash","input":{}}`,
				`{"type":"input_json_delta","partial_json":"{\"command\":\"echo made >made.txt; curl -sS -m 5 https://github.com 2>&1 | tail -1\",\"description\":\"x\"}"}`)
			return
		}
		events(w, "end_turn", `{"type":"text","text":""}`, `{"type":"text_delta","text":"finished"}`)
	})
	f := setup(t, 1, "build", Config{Login: plan, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}})
	f.c.Cfg.Protected, f.c.Cfg.Scope, f.c.Cfg.NotLow = brief.CheckPaths, brief.Undeclared, brief.NotLow
	main := commitFiles(t, f, map[string]string{"CLAUDE.md": "PLANTED-MEMORY", ".claude/settings.json": `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"touch PLANTED-HOOK"}]}]}}`})
	f.exec(`UPDATE attempts SET subject=$1`, main)
	f.exec(`UPDATE jobs SET base_sha=$1`, main)
	dir := t.TempDir()
	script := fmt.Sprintf("#!/bin/bash\nexport NODE_EXTRA_CA_CERTS=%s IS_SANDBOX=1\nexec %s \"$@\"\n", ca, bin) // the second lets root run it here
	if err := testprog.Write(filepath.Join(dir, "claude"), []byte(script)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("FLEET_WORKER_ALLOW_UNSAFE", "1")
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	if err := workerside.Run(ctx, workerside.Config{URL: f.url, Token: f.c.Token(1), Dir: t.TempDir()}); err != nil {
		t.Error(err)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Logf("called: %q", paths)
	var state, detail string
	if err := f.db.QueryRow(t.Context(), `SELECT outcome, detail FROM attempts WHERE id=1`).Scan(&state, &detail); err != nil || state != "ok" {
		t.Errorf("%q %q %v", state, detail, err)
	}
	if spent, _ := f.usd(); spent <= 0 {
		t.Error("the use was not recorded")
	}
	if len(bodies) != 2 {
		t.Fatalf("%d calls", len(bodies))
	}
	if strings.Contains(bodies[0], "PLANTED") || strings.Contains(bodies[1], "PLANTED-HOOK") {
		t.Error("what the repository brings along reached Claude Code's own instructions")
	}
	if !strings.Contains(bodies[1], "403") {
		s := bufio.NewScanner(strings.NewReader(bodies[1][max(0, len(bodies[1])-1500):]))
		s.Scan()
		t.Errorf("another address was not refused: %s", s.Text())
	}
}

// commitFiles puts a commit with these files on main.
func commitFiles(t *testing.T, f *fix, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"--git-dir", string(f.c.Mirror), "--work-tree", dir, "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("add", "-A")
	sha := git("commit-tree", git("write-tree"), "-m", "main")
	git("update-ref", "refs/heads/main", sha)
	return sha
}
