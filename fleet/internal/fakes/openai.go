package fakes

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bodycap"
)

// OpenAI is a stand-in for chatgpt.com, auth.openai.com and api.openai.com, as far as Codex uses them. It knows a few made-up logins,
// renews them, and refuses a refresh token that was used before, as the real one does.
type OpenAI struct {
	// Turn says what the model does when it is called for the nth time (from 1) by this account: a command to run, or the end of the
	// work with this text. body is what Codex sent.
	Turn func(account string, n int, body string) (command, text string)
	// Refuse, if set, answers a model call of this account in place of Turn; "" lets it through.
	Refuse func(account string, n int) (status int, body string)
	// Life is how long the first access token of a login is good for; 0 is a day, as it is for every renewed one. Codex renews a token
	// that has less than five minutes left.
	Life time.Duration

	mu      sync.Mutex
	made    int
	access  map[string]string // access token -> account
	refresh map[string]string // refresh token that is still good -> account
	keys    map[string]bool   // API keys
	calls   map[string]int
	Seen    []string // what was asked, as "METHOD host/path account"
	Bodies  []string // of the model calls
	Renewed int
	Reused  int // refresh tokens that came a second time
}

const claims = "https://api.openai.com/auth"

var enc = base64.RawURLEncoding.EncodeToString

func jwt(v any) string {
	b, _ := json.Marshal(v)
	return enc([]byte(`{"alg":"none"}`)) + "." + enc(b) + "." + enc([]byte("stand-in"))
}

// ChatGPT makes a login of this account, as `codex login` would write it.
func (o *OpenAI) ChatGPT(account string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	b, _ := json.MarshalIndent(map[string]any{"auth_mode": "chatgpt", "OPENAI_API_KEY": nil, "tokens": o.tokens(account, o.Life), "last_refresh": time.Now().UTC().Format(time.RFC3339Nano)}, "", "  ")
	return string(b)
}

// Key makes an API key and the auth.json that holds it.
func (o *OpenAI) Key(name string) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.keys == nil {
		o.keys = map[string]bool{}
	}
	key := "Made-Up-Key-Number-1-of-" + name
	o.keys[key] = true
	b, _ := json.Marshal(map[string]string{"auth_mode": "apikey", "OPENAI_API_KEY": key})
	return string(b)
}

func (o *OpenAI) tokens(account string, life time.Duration) map[string]any {
	if o.access == nil {
		o.access, o.refresh = map[string]string{}, map[string]string{}
	}
	o.made++
	if life == 0 {
		life = 24 * time.Hour
	}
	id := map[string]any{"email": account + "@example.invalid", "sub": "user-" + account, "n": o.made, claims: map[string]any{"chatgpt_plan_type": "pro", "chatgpt_user_id": "user-" + account, "chatgpt_account_id": "acct-" + account}}
	at := map[string]any{"exp": time.Now().Add(life).Unix(), "n": o.made, claims: map[string]any{"chatgpt_user_id": "user-" + account, "chatgpt_account_id": "acct-" + account}}
	t := map[string]any{"id_token": jwt(id), "access_token": jwt(at), "refresh_token": fmt.Sprintf("Made-Up-Refresh-of-%s-%d", account, 10000+o.made), "account_id": "acct-" + account}
	o.access[t["access_token"].(string)] = account
	o.refresh[t["refresh_token"].(string)] = account
	return t
}

// Serve answers under the real names. A client has to trust the certificate in the file ca, which is made in dir.
func (o *OpenAI) Serve(dir string) (addr, ca string, stop func(), err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", nil, err
	}
	from, till := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	top := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "stand-in"}, NotBefore: from, NotAfter: till, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	root, err := x509.CreateCertificate(rand.Reader, top, top, &key.PublicKey, key)
	if err != nil {
		return "", "", nil, err
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: []string{"chatgpt.com", "auth.openai.com", "api.openai.com"}, NotBefore: from, NotAfter: till, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, top, &key.PublicKey, key)
	if err != nil {
		return "", "", nil, err
	}
	ca = filepath.Join(dir, "openai-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root}), 0o644); err != nil {
		return "", "", nil, err
	}
	s := httptest.NewUnstartedServer(o)
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	s.StartTLS()
	return s.Listener.Addr().String(), ca, s.CloseClientConnections, nil
}

// End makes every token of an account worthless.
func (o *OpenAI) End(account string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, m := range []map[string]string{o.access, o.refresh} {
		for k, v := range m {
			if v == account {
				delete(m, k)
			}
		}
	}
}

// Renew does what Codex does with an auth.json whose access token has run out, and returns the new auth.json.
func (o *OpenAI) Renew(auth string) (string, error) {
	var f map[string]any
	if err := json.Unmarshal([]byte(auth), &f); err != nil {
		return "", err
	}
	t, _ := f["tokens"].(map[string]any)
	ask, _ := json.Marshal(map[string]any{"refresh_token": t["refresh_token"]})
	r := httptest.NewRequest(http.MethodPost, "https://auth.openai.com/oauth/token", bytes.NewReader(ask))
	w := httptest.NewRecorder()
	o.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		return "", fmt.Errorf("refused: %s", w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &t); err != nil {
		return "", err
	}
	f["last_refresh"] = time.Now().UTC().Format(time.RFC3339Nano)
	b, err := json.Marshal(f)
	return string(b), err
}

// Good says whether a refresh token would still be taken.
func (o *OpenAI) Good(refresh string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.refresh[refresh] != ""
}

func (o *OpenAI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := bodycap.ReadForgeBodyUpTo(r.Body, "request", 32<<20)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	o.mu.Lock()
	account := o.access[token]
	if o.keys[token] {
		account = token
	}
	o.Seen = append(o.Seen, strings.TrimSpace(r.Method+" "+r.Host+r.URL.Path+" "+account))
	o.mu.Unlock()
	fail := func(code int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}
	switch {
	case r.Host == "auth.openai.com" && r.URL.Path == "/oauth/token":
		var in struct {
			Refresh string `json:"refresh_token"`
		}
		_ = json.Unmarshal(body, &in)
		o.mu.Lock()
		defer o.mu.Unlock()
		who := o.refresh[in.Refresh]
		if who == "" {
			o.Reused++
			fail(http.StatusUnauthorized, `{"error":{"code":"refresh_token_reused","message":"used before"}}`)
			return
		}
		delete(o.refresh, in.Refresh)
		o.Renewed++
		_ = json.NewEncoder(w).Encode(o.tokens(who, 0))
	case account == "":
		fail(http.StatusUnauthorized, `{"error":{"code":"token_invalidated","message":"no such login"}}`)
	case strings.HasSuffix(r.URL.Path, "/responses"):
		if r.Header.Get("Upgrade") != "" {
			o.socket(w, r, account)
			return
		}
		if code, text := o.refused(account); code != 0 {
			fail(code, text)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range o.answer(account, string(body)) {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", e)
		}
	case strings.HasSuffix(r.URL.Path, "/wham/accounts/check"): // Codex asks where the account's workspace lives before its first call
		_, _ = fmt.Fprintf(w, `{"accounts":[{"id":"acct-%s","workspace_backend_origin":"NO_CONSTRAINT","account_routing_override":"NO_CONSTRAINT"}],"default_account_id":"acct-%s","account_ordering":["acct-%s"]}`, account, account, account)
	default:
		fail(http.StatusNotFound, `{}`)
	}
}

func (o *OpenAI) refused(account string) (int, string) {
	if o.Refuse == nil {
		return 0, ""
	}
	o.mu.Lock()
	n := o.calls[account] + 1
	o.mu.Unlock()
	return o.Refuse(account, n)
}

// answer is one turn of the model, as the events of the Responses API.
func (o *OpenAI) answer(account, body string) []string {
	var in struct {
		Generate *bool `json:"generate"`
	}
	if json.Unmarshal([]byte(body), &in) == nil && in.Generate != nil && !*in.Generate { // only to warm the connection up: no turn
		return []string{`{"type":"response.created","response":{"id":"resp_warm"}}`, `{"type":"response.completed","response":{"id":"resp_warm","usage":{"input_tokens":0,"output_tokens":0,"total_tokens":0}}}`}
	}
	o.mu.Lock()
	if o.calls == nil {
		o.calls = map[string]int{}
	}
	o.calls[account]++
	n := o.calls[account]
	o.Bodies = append(o.Bodies, body)
	o.mu.Unlock()
	command, text := o.Turn(account, n, body)
	id := fmt.Sprintf("resp_%d", time.Now().UnixNano())
	item := map[string]any{"type": "message", "role": "assistant", "id": "m" + id, "content": []any{map[string]any{"type": "output_text", "text": text}}}
	if command != "" {
		args, _ := json.Marshal(map[string]any{"cmd": command, "yield_time_ms": 20000})
		item = map[string]any{"type": "function_call", "id": "f" + id, "call_id": "c" + id, "name": "exec_command", "arguments": string(args)}
	}
	var out []string
	for _, e := range []map[string]any{
		{"type": "response.created", "response": map[string]any{"id": id}},
		{"type": "response.output_item.done", "output_index": 0, "item": item},
		{"type": "response.completed", "response": map[string]any{"id": id, "usage": map[string]any{"input_tokens": 1000, "input_tokens_details": map[string]int{"cached_tokens": 400}, "output_tokens": 50, "output_tokens_details": map[string]int{"reasoning_tokens": 20}, "total_tokens": 1050}}},
	} {
		b, _ := json.Marshal(e)
		out = append(out, string(b))
	}
	return out
}

// socket is as much of a WebSocket as Codex needs: whole text frames, one request after another.
func (o *OpenAI) socket(w http.ResponseWriter, r *http.Request, account string) {
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(sum[:]))
	var whole []byte
	for {
		op, fin, data, err := frame(rw.Reader)
		if err != nil || op == 8 {
			return
		}
		if op == 9 {
			_ = send(conn, 10, data)
			continue
		}
		if op > 2 {
			continue
		}
		if whole = append(whole, data...); !fin {
			continue
		}
		text := string(whole)
		whole = nil
		if code, body := o.refused(account); code != 0 {
			_ = send(conn, 1, []byte(fmt.Sprintf(`{"type":"error","status":%d,%s`, code, strings.TrimPrefix(body, "{"))))
			continue
		}
		for _, e := range o.answer(account, text) {
			if send(conn, 1, []byte(e)) != nil {
				return
			}
		}
	}
}

func frame(r *bufio.Reader) (op byte, fin bool, data []byte, err error) {
	var h [2]byte
	if _, err = io.ReadFull(r, h[:]); err != nil {
		return
	}
	n := uint64(h[1] & 127)
	switch n {
	case 126:
		var b [2]byte
		_, err = io.ReadFull(r, b[:])
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		_, err = io.ReadFull(r, b[:])
		n = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	if err == nil {
		_, err = io.ReadFull(r, mask[:])
	}
	if err != nil || n > 32<<20 {
		return 8, true, nil, io.ErrUnexpectedEOF
	}
	data = make([]byte, n)
	_, err = io.ReadFull(r, data)
	for i := range data {
		data[i] ^= mask[i%4]
	}
	return h[0] & 15, h[0]&128 != 0, data, err
}

func send(w io.Writer, op byte, data []byte) error {
	h := []byte{128 | op, byte(len(data))}
	switch n := len(data); {
	case n > 65535:
		h = binary.BigEndian.AppendUint64([]byte{h[0], 127}, uint64(n))
	case n > 125:
		h = binary.BigEndian.AppendUint16([]byte{h[0], 126}, uint16(n))
	}
	_, err := w.Write(append(h, data...))
	return err
}
