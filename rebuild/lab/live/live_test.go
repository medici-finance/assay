//go:build linux

package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

var (
	envToken  = "ghp_" + strings.Repeat("Ab3", 12)
	mintToken = "ghs_" + strings.Repeat("Zy9", 12)
	opaque    = "correct-horse-battery-staple"
	fileKey   = "MIIEpAIBAAKCAQEA7v5QqBqYk1xW9rK3cZb8J0pXhT2mNfLdSg4RzUwYeVoIaCsE"
	pemKey    = "-----BEGIN RSA PRIVATE KEY-----\n" + fileKey + "\n-----END RSA PRIVATE KEY-----\n"
	odd       = "zq81mmv0-unusual-shape-77"
	secrets   = []string{"acme/hush-hush", "merger talks", odd, envToken, mintToken, opaque, fileKey, "maria.lopez@corp-mail.org"}
)

var built string

func TestMain(m *testing.M) {
	d, err := os.MkdirTemp("", "record-test")
	if err != nil {
		panic(err)
	}
	built = filepath.Join(d, "assay-record")
	b := exec.Command("go", "build", "-o", built, ".")
	b.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-buildvcs=false")
	if out, err := b.CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(d)
	os.Exit(code)
}

type world struct {
	t                      *testing.T
	dir, bin, store, shims string
	env                    []string
	hits                   chan string
}

func (w *world) put(rel, body string, mode os.FileMode) string {
	p := filepath.Join(w.dir, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		w.t.Fatal(err)
	}
	return p
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, dir: t.TempDir(), hits: make(chan string, 1000)}
	w.bin, w.store, w.shims = built, filepath.Join(w.dir, "store"), filepath.Join(w.dir, "shims")
	t.Parallel()
	forge := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.hits <- r.Method + " " + r.Host + r.URL.RequestURI() + " " + r.Header.Get("Authorization") + " " + string(b)
		rw.Header().Set("X-Odd-Header", "kept")
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			tok := mintToken
			if r.Header.Get("X-Shape") != "" {
				tok = odd
			}
			fmt.Fprintf(rw, `{"token":%q}`, tok)
		case strings.HasSuffix(r.URL.Path, "/private"):
			io.WriteString(rw, `{"private": true}`)
		case strings.HasSuffix(r.URL.Path, "/big"):
			io.WriteString(rw, strings.Repeat("0123456789abcdef", 3<<20))
		case strings.HasSuffix(r.URL.Path, "/zip"):
			rw.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(rw)
			io.WriteString(z, `{"title":"zipped","note":"`+opaque+`"}`)
			z.Close()
		case strings.HasSuffix(r.URL.Path, "/cut"):
			panic(http.ErrAbortHandler)
		default:
			fmt.Fprintf(rw, `{"title":"plain","mail":"maria.lopez@corp-mail.org","echo":%q}`, r.Header.Get("Authorization"))
		}
	}))
	t.Cleanup(forge.Close)
	// The caller's own proxy: sends every host to the fake forge.
	own, _ := net.Listen("tcp", "127.0.0.1:0")
	t.Cleanup(func() { own.Close() })
	go http.Serve(own, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		far, err := net.Dial("tcp", forge.Listener.Addr().String())
		if err != nil {
			return
		}
		c, _, _ := rw.(http.Hijacker).Hijack()
		io.WriteString(c, "HTTP/1.1 200 OK\r\n\r\n")
		go func() { io.Copy(far, c); far.Close() }()
		io.Copy(c, far)
		c.Close()
	}))
	ca := w.put("ca.pem", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: forge.Certificate().Raw})), 0o644)
	w.put("home/.config/assay/roster.env", "ASSAY_ALLOWED_REPOS=acme/tool:ci:public,acme/hush-hush:ci:private\nOWNER=maria.lopez@corp-mail.org\n", 0o600)
	w.put("home/.config/assay/audit.jsonl", `{"repo":"acme/tool","detail":"kept line"}`+"\n"+`{"repo":"acme/hush-hush","detail":"merger talks"}`+"\n", 0o600)
	w.put("home/.config/assay/record.json", `{"repo":"acme/hush-hush","title":"merger talks"}`, 0o600)
	w.put("home/.config/assay/worker-token-1", mintToken+"\n", 0o600)
	w.put("home/.config/assay/keys/app.pem", pemKey, 0o600)
	w.put("home/.config/assay/api-token", opaque+"\n", 0o600)
	os.MkdirAll(filepath.Join(w.dir, "home/work"), 0o755)
	w.env = []string{"PATH=" + w.shims + ":" + filepath.Join(w.dir, "real") + ":/usr/bin:/bin", "HOME=" + filepath.Join(w.dir, "home"), "ASSAY_RECORD_DIR=" + w.store,
		"HTTPS_PROXY=http://" + own.Addr().String(), "SSL_CERT_FILE=" + ca, "CURL_CA_BUNDLE=" + ca, "GH_TOKEN=" + envToken, "DESK_LOOP=worker-desk", "USER=maria", "TMPDIR=" + filepath.Join(w.dir, "tmp")}
	os.MkdirAll(filepath.Join(w.dir, "tmp"), 0o755)
	return w
}

// curl's certificate check wants the host's own name, so the fake forge's one name is used for every host.
const host = "https://example.com"

func (w *world) tool(name, script string) {
	w.put("real/"+name, "#!/bin/sh\n"+script+"\n", 0o755)
}

func (w *world) cli(args ...string) string {
	c := exec.Command(w.bin, args...)
	c.Env = w.env
	b, err := c.CombinedOutput()
	if err != nil {
		w.t.Fatalf("%v: %v %s", args, err, b)
	}
	return string(b)
}

func (w *world) start(extra ...string) {
	w.cli(append([]string{"install", "--real", filepath.Join(w.dir, "real"), "--shim", w.shims, "--repo", "acme/tool", "--host", "example.com"}, extra...)...)
	w.cli("on")
}

func (w *world) run(stdin string, name string, args ...string) (string, string, int) {
	c := exec.Command(filepath.Join(w.shims, name), args...)
	c.Env, c.Dir, c.Stdin = w.env, filepath.Join(w.dir, "home/work"), strings.NewReader(stdin)
	var o, e bytes.Buffer
	c.Stdout, c.Stderr = &o, &e
	c.Run()
	return o.String(), e.String(), c.ProcessState.ExitCode()
}

func (w *world) one() Record {
	w.t.Helper()
	ids := saved(filepath.Join(w.store, "runs"))
	if len(ids) != 1 {
		w.t.Fatalf("saved %d runs, want 1; log: %s", len(ids), w.log())
	}
	r, err := load(filepath.Join(w.store, "runs", ids[0]+".json.gz"))
	if err != nil {
		w.t.Fatal(err)
	}
	return r
}

func (w *world) log() string { b, _ := os.ReadFile(filepath.Join(w.store, "log")); return string(b) }

func (w *world) none(why string) {
	w.t.Helper()
	if n := len(saved(filepath.Join(w.store, "runs"))); n != 0 || !strings.Contains(w.log(), why) {
		w.t.Fatalf("saved %d runs, want none because %q; log: %s", n, why, w.log())
	}
}

// Everything on disk, unpacked, must be free of the planted secrets in every encoding.
func (w *world) spotless() {
	w.t.Helper()
	filepath.Walk(w.store, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		if fi.Mode().Perm()&0o077 != 0 {
			w.t.Errorf("%s is readable by others", p)
		}
		b, _ := os.ReadFile(p)
		if z, err := gzip.NewReader(bytes.NewReader(b)); err == nil {
			b, _ = io.ReadAll(z)
		}
		for _, s := range secrets {
			for _, e := range encodings(s) {
				if bytes.Contains(b, []byte(e)) {
					w.t.Errorf("%s holds %q (%q)", p, s, e)
				}
			}
		}
		return nil
	})
}

const talk = `echo "tok $GH_TOKEN in acme/hush-hush"; cat; T=$(curl -s -X POST -H "Authorization: Bearer $GH_TOKEN" ` + host + `/app/installations/1/access_tokens); echo "$T"
S=$(echo "$T" | cut -d'"' -f4); curl -s -H "Authorization: token $S" ` + host + `/repos/acme/tool/pulls/1; curl -s ` + host + `/repos/acme/tool/zip --compressed
curl -s -u "x-access-token:$S" -d "body for $S" ` + host + `/repos/acme/tool/issues; cat $HOME/.config/assay/keys/app.pem $HOME/.config/assay/api-token
printf 'x-access-token:%s' "$S" | base64 -w0; echo oops >&2; exit 7`

func TestSameAnswerAndNoSecrets(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", talk)
	direct := func() (string, string, int) {
		c := exec.Command(filepath.Join(w.dir, "real/deskpr"), "-")
		c.Env, c.Dir, c.Stdin = w.env, filepath.Join(w.dir, "home/work"), strings.NewReader("in "+opaque+"\n")
		var o, e bytes.Buffer
		c.Stdout, c.Stderr = &o, &e
		c.Run()
		return o.String(), e.String(), c.ProcessState.ExitCode()
	}
	o1, e1, c1 := direct()
	var before []string
	for len(w.hits) > 0 {
		before = append(before, <-w.hits)
	}
	w.start()
	o2, e2, c2 := w.run("in "+opaque+"\n", "deskpr", "-")
	if o1 != o2 || e1 != e2 || c1 != c2 || c2 != 7 {
		t.Fatalf("differs under the recorder:\n%s\n%s\n%d\n---\n%s\n%s\n%d", o1, e1, c1, o2, e2, c2)
	}
	var after []string
	for len(w.hits) > 0 {
		after = append(after, <-w.hits)
	}
	if fmt.Sprint(before) != fmt.Sprint(after) || len(after) != 4 {
		t.Fatalf("the forge saw different requests:\n%s\n%s", before, after)
	}
	r := w.one()
	w.spotless()
	if len(r.Tape) != 4 || r.Live.Exit != 7 || r.Tool != "deskpr" || r.Env["GH_TOKEN"] != "$LAB_TOKEN" || r.Env["DESK_LOOP"] != "worker-desk" || r.Home[".config/assay/roster.env"] == "" || len(r.Home) != 3 ||
		r.Home[".config/assay/audit.jsonl"] != `{"repo":"acme/tool","detail":"kept line"}`+"\n" || r.Home[".config/assay/worker-token-1"] != dummy(mintToken)+"\n" {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Tape[2].Response, "zipped") || !strings.Contains(r.Tape[0].Response, dummy(mintToken)) {
		t.Fatalf("%+v", r.Tape)
	}
	if es, _ := os.ReadDir(filepath.Join(w.dir, "tmp")); len(es) > 0 {
		t.Errorf("left behind: %v", es)
	}
}

func TestNotSaved(t *testing.T) {
	gql := func(q string) string {
		return `curl -s ` + host + `/graphql -d '` + q + `'`
	}
	for _, c := range []struct{ name, script, why string }{
		{"private answer", "curl -s " + host + "/repos/acme/tool/private", "something private"},
		{"other repository", "curl -s " + host + "/repos/acme/secret-plans", "not on the list"},
		{"look-alike repository", "curl -s " + host + "/repos/acme/tool-private/pulls", "not on the list"},
		{"too large", "curl -s " + host + "/repos/acme/tool/big | wc -c", "too large"},
		{"broken connection", "curl -s " + host + "/repos/acme/tool/cut; echo rc $?", "a connection failed"},
		{"graphql other", gql(`{"query":"query($owner:String!){x}","variables":{"owner":"acme","name":"secret-plans"}}`), "named a repository not on the list"},
		{"graphql search", gql(`{"query":"query{search(query:\"repo:acme/secret-plans\"){x}}"}`), "named a repository not on the list"},
		{"graphql unknown id", gql(`{"query":"mutation($id:ID!){x}","variables":{"id":"PRRT_unknown"}}`), "named no repository"},
		{"binary output", `printf '\377\376'`, "not text"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.tool("deskpr", c.script+"; exit 3")
			w.start()
			if o, _, code := w.run("", "deskpr"); code != 3 || c.name == "too large" && strings.TrimSpace(o) != "50331648" {
				t.Fatalf("exit %d %q", code, o)
			}
			w.none(c.why)
			w.spotless()
		})
	}
}

func TestMintedTokenOfUnknownShape(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", `curl -s -X POST -H "X-Shape: odd" `+host+`/app/installations/1/access_tokens | cut -d\" -f4; exit 0`)
	w.start()
	if o, _, _ := w.run("", "deskpr"); !strings.Contains(o, odd) {
		t.Fatalf("%q", o)
	}
	w.one()
	w.spotless()
}

func TestGraphQLListed(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", `curl -s `+host+`/graphql -d '{"query":"query($owner:String!){x}","variables":{"owner":"Acme","name":"Tool"}}'`)
	w.start()
	w.run("", "deskpr")
	w.one()
}

func TestStaysOutOfTheWay(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", `echo "$HTTPS_PROXY|$PATH|$ASSAY_RECORD_INSIDE|$0"`)
	w.tool("desktoken", `echo "$HTTPS_PROXY"`)
	w.tool("deskread", `deskpr; echo "$ASSAY_RECORD_INSIDE"`)
	w.start()
	mine := w.env[3][len("HTTPS_PROXY="):]
	if _, err := os.Lstat(filepath.Join(w.shims, "desktoken")); err == nil {
		t.Error("desktoken is linked")
	}
	if o, _, _ := w.run("", "deskread"); strings.Contains(o, w.shims) || strings.HasPrefix(o, mine) {
		t.Errorf("inside: %q", o)
	}
	if r := w.one(); r.Tool != "deskread" {
		t.Errorf("saved %s", r.Tool)
	}
	w.cli("off")
	if o, _, _ := w.run("", "deskpr"); !strings.HasPrefix(o, mine+"|"+filepath.Join(w.dir, "real")) || strings.Contains(o, "|1|") {
		t.Errorf("off: %q", o)
	}
	w.one()
	// A shell loop's input is not taken away by a command that does not read it.
	w.cli("on")
	c := exec.Command("sh", "-c", `printf 'a\nb\nc\n' | while read x; do deskpr >/dev/null; echo $x; done`)
	c.Env, c.Dir = w.env, w.dir
	if b, _ := c.Output(); string(b) != "a\nb\nc\n" {
		t.Errorf("loop saw %q", b)
	}
	w.cli("uninstall")
	if es, _ := os.ReadDir(w.shims); len(es) != 0 {
		t.Errorf("links left: %v", es)
	}
}

func TestSignals(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", `trap 'echo bye; exit 9' TERM; echo up; while :; do sleep 0.05; done`)
	w.tool("deskread", `echo $$; exec sleep 60`)
	w.start()
	start := func(name string) (*exec.Cmd, io.Reader) {
		c := exec.Command(filepath.Join(w.shims, name))
		c.Env, c.Dir = w.env, w.dir
		o, _ := c.StdoutPipe()
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		return c, o
	}
	c, o := start("deskpr")
	b := make([]byte, 64)
	o.Read(b)
	c.Process.Signal(syscall.SIGTERM)
	rest, _ := io.ReadAll(o)
	c.Wait()
	if string(rest) != "bye\n" || c.ProcessState.ExitCode() != 9 {
		t.Errorf("term: %q %v", rest, c.ProcessState)
	}
	c, o = start("deskread")
	n, _ := o.Read(b)
	pid := strings.TrimSpace(string(b[:n]))
	c.Process.Kill()
	c.Wait()
	time.Sleep(200 * time.Millisecond)
	if s, err := os.ReadFile("/proc/" + pid + "/stat"); err == nil && !strings.Contains(string(s), ") Z ") {
		t.Errorf("command %s outlived a hard kill", pid)
	}
}

func TestEndsByItself(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", "echo ok")
	w.start()
	p := filepath.Join(w.store, "config.json")
	var c Config
	b, _ := os.ReadFile(p)
	json.Unmarshal(b, &c)
	c.Until = time.Now().Add(-time.Minute)
	b, _ = json.Marshal(c)
	os.WriteFile(p, b, 0o600)
	if o, _, code := w.run("", "deskpr"); o != "ok\n" || code != 0 || len(saved(filepath.Join(w.store, "runs"))) != 0 {
		t.Errorf("%q %d", o, code)
	}
}

// The last check before saving stands on its own: each kind of secret alone must stop a record, however it is written.
func TestLeaksStopsARecord(t *testing.T) {
	c := &cleaner{salt: []byte("s")}
	c.learn(opaque)
	c.learn("two\nlines\\and more")
	for _, s := range []string{opaque, "x" + envToken, pemKey, "AKIAABCDEFGHIJKLMNOP", "two\nlines\\and more"} {
		b, _ := json.Marshal(map[string]string{"a": "before " + s + " after"})
		if !c.leaks(b) {
			t.Errorf("missed %q", s)
		}
		b, _ = json.Marshal(map[string]string{"a": c.text("before " + s + " after")})
		if c.leaks(b) {
			t.Errorf("not cleaned: %s", b)
		}
	}
	if c.leaks([]byte(`{"title":"a normal answer","sha":"1f11c00aa1f11c00aa1f11c00aa1f11c00aa1f11"}`)) {
		t.Error("stopped a clean record")
	}
}

func TestEncodingsFindEveryAlignment(t *testing.T) {
	for pad := range 7 {
		s := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", pad) + opaque + "tail"))
		c := &cleaner{salt: []byte("s")}
		c.learn(opaque)
		if !c.leaks([]byte(s)) || c.leaks([]byte(c.text(s))) {
			t.Errorf("pad %d", pad)
		}
	}
}
