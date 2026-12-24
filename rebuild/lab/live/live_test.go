//go:build linux

package main

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

var (
	envToken   = "ghp_" + strings.Repeat("Ab3", 12)
	mintToken  = "ghs_" + strings.Repeat("Zy9", 12)
	opaque     = "correct-horse-battery-staple"
	fileKey    = "MIIEpAIBAAKCAQEA7v5QqBqYk1xW9rK3cZb8J0pXhT2mNfLdSg4RzUwYeVoIaCsE"
	pemKey     = "-----BEGIN RSA PRIVATE KEY-----\n" + fileKey + "\n-----END RSA PRIVATE KEY-----\n"
	hookSecret = strings.Repeat("0123abcd", 5)
	password   = "Tr0ub4dor&3<x>"
	slack      = "XXslackhookvalueXX"
	odd        = "zq81mmv0-unusual-shape-77"
	secrets    = []string{hookSecret, password, slack, "acme/hush-hush", "merger talks", odd, envToken, mintToken, opaque, fileKey, "maria.lopez@corp-mail.org"}
)

var built string

func TestMain(m *testing.M) {
	d, err := os.MkdirTemp("", "record-test")
	if err != nil {
		panic(err)
	}
	built = filepath.Join(d, "assay-record")
	b := exec.Command("go", "build", "-ldflags=-checklinkname=0", "-o", built, ".")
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
	from                   sync.Map // the connections that requests came in on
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
		w.from.Store(r.RemoteAddr, true)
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
		case strings.HasSuffix(r.URL.Path, "/links"):
			io.WriteString(rw, `{"html_url":"https://example.com/acme/undisclosed/pull/5","title":"x"}`)
		case strings.HasSuffix(r.URL.Path, "/ssh"):
			io.WriteString(rw, `{"ssh_url":"git@example.com:acme/undisclosed.git"}`)
		case strings.HasSuffix(r.URL.Path, "/moved"):
			rw.Header().Set("Location", "https://example.com/acme/undisclosed/issues/4")
			rw.WriteHeader(302)
		case strings.HasSuffix(r.URL.Path, "/talk"):
			io.WriteString(rw, `{"repos_url":"https://api.github.com/orgs/acme/repos","documentation_url":"https://docs.github.com/rest/pulls/pulls#get","body":"see acme/undisclosed#12, acme/undisclosed, acme%2Fundisclosed and https:\/\/example.com\/acme\/undisclosed\/pull\/3","client_secret":"`+strings.Repeat("ab12", 10)+`","f":"https://x.example.net/a?sv=1\u0026sig=Qm9sREALSIGNATUREsend%3D"}`)
		case r.URL.Path == "/app/installations":
			io.WriteString(rw, `[{"id":1,"account":{"login":"Acme"}},{"id":2,"account":{"login":"globex"}}]`)
		case strings.HasSuffix(r.URL.Path, "/bin"):
			rw.Write([]byte{0xff, 0xfe, 0, 1})
		case strings.HasSuffix(r.URL.Path, "/half"):
			rw.Header().Set("Content-Length", "1000")
			io.WriteString(rw, "{")
			rw.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		case strings.HasSuffix(r.URL.Path, "/slow"):
			time.Sleep(3 * time.Second)
			io.WriteString(rw, "{}")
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
	w.put("home/.config/assay/apps.env", "WORKER_APP_ID=77\nWORKER_WEBHOOK_SECRET="+hookSecret+"\nSMTP_PASSWORD="+password+"\nHOOK=https://hooks.slack.com/services/T0/B0/"+slack+"\n", 0o600)
	os.MkdirAll(filepath.Join(w.dir, "home/work"), 0o755)
	var z bytes.Buffer
	z.WriteString("PACK\xff\xfe")
	zw := zlib.NewWriter(&z)
	zw.Write([]byte(strings.Repeat("tree tree tree tree\n", 40) + "key " + envToken))
	zw.Close()
	w.put("home/work/pack", z.String(), 0o644)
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

// settle waits until the helpers of earlier runs have finished.
func (w *world) settle() {
	for end := time.Now().Add(40 * time.Second); time.Now().Before(end); time.Sleep(30 * time.Millisecond) {
		busy := false
		es, _ := os.ReadDir("/proc")
		for _, e := range es {
			b, _ := os.ReadFile("/proc/" + e.Name() + "/environ")
			busy = busy || bytes.Contains(b, []byte(role+"=serve")) && bytes.Contains(b, []byte(w.store))
		}
		if !busy {
			return
		}
	}
	w.t.Error("a helper did not finish")
}

func (w *world) one() Record {
	w.t.Helper()
	w.settle()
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
	w.settle()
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
		texts := []string{string(b)}
		var all any
		if json.Unmarshal(b, &all) == nil {
			texts = append(texts, leaves(all)...)
		}
		for _, s := range secrets {
			for _, e := range forms(s) {
				if slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(t, e) }) {
					w.t.Errorf("%s holds %q (%q)", p, s, e)
				}
			}
		}
		return nil
	})
}

// leaves gives every text in a JSON value, as it reads once the JSON is undone.
func leaves(v any) (out []string) {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		for _, x := range v {
			out = append(out, leaves(x)...)
		}
	case map[string]any:
		for k, x := range v {
			out = append(append(out, k), leaves(x)...)
		}
	}
	return out
}

// forms gives the ways a secret can be written, made here and not by the code under test.
func forms(s string) []string {
	var plain bytes.Buffer
	e := json.NewEncoder(&plain)
	e.SetEscapeHTML(false)
	e.Encode(s)
	html, _ := json.Marshal(s)
	out := []string{s, strings.Trim(strings.TrimSpace(plain.String()), `"`), strings.Trim(string(html), `"`), url.QueryEscape(s), url.PathEscape(s), fmt.Sprintf("%x", s)}
	for i := range 3 { // base64, wherever in a group of three bytes the secret starts
		b := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", i) + s))
		out = append(out, b[(i*8+5)/6:(i+len(s))*8/6])
	}
	return out
}

const talk = `echo "tok $GH_TOKEN"; cat; T=$(curl -s -X POST -H "Authorization: Bearer $GH_TOKEN" ` + host + `/app/installations/1/access_tokens); echo "$T"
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
	if len(r.Tape) != 4 || r.Tool != "deskpr" || r.Env["GH_TOKEN"] != "$LAB_TOKEN" || r.Env["DESK_LOOP"] != "worker-desk" || r.Home[".config/assay/roster.env"] == "" || len(r.Home) != 4 || r.Home[".config/assay/apps.env"] != "WORKER_APP_ID=77\n" ||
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
		{"graphql unknown id", gql(`{"query":"mutation($id:ID!){x}","variables":{"id":"PRRT_unknown"}}`), "from elsewhere"},
		{"graphql second repository", gql(`{"query":"query{a:repository(owner:$owner,name:$name){x} b:repository(owner:$o2,name:$n2){x}}","variables":{"owner":"acme","name":"tool","o2":"acme","n2":"secret-plans"}}`), "not on the list"},
		{"graphql turned round", gql(`{"query":"{viewer{login} repository(name:\"secret-plans\",owner:\"acme\"){x}}"}`), "not on the list"},
		{"graphql unknown id", gql(`{"query":"query{repository(owner:$owner,name:$name){x} node(id:$id){x}}","variables":{"owner":"acme","name":"tool","id":"PR_x"}}`), "from elsewhere"},
		{"graphql own repositories", gql(`{"query":"{viewer{repositories(first:9){nodes{name}}}}"}`), "no repository"},
		{"graphql other variable", gql(`{"query":"query{repository(owner:$owner,name:$name){x} node(id:$x){x}}","variables":{"owner":"acme","name":"tool","x":"PR_x"}}`), "from elsewhere"},
		{"graphql search", gql(`{"query":"query{repository(owner:$owner,name:$name){x} search(query:$q){x}}","variables":{"owner":"acme","name":"tool","q":"org:acme is:pr"}}`), "no repository"},
		{"graphql by address", gql(`{"query":"{resource(url:\"https://example.com/acme/undisclosed\"){x}}"}`), "no repository"},
		{"ssh address in an answer", "curl -s " + host + "/repos/acme/tool/ssh", "an answer named a repository"},
		{"sent elsewhere", "curl -s " + host + "/repos/acme/tool/moved", "an answer pointed to a repository"},
		{"answer links elsewhere", "curl -s " + host + "/repos/acme/tool/links", "an answer named a repository"},
		{"cut in the middle", "curl -s " + host + "/repos/acme/tool/half", "a connection failed"},
		{"binary answer", "curl -s " + host + "/repos/acme/tool/bin", "binary data"},
		{"secret in git data", "head -c 0 /dev/null; curl -s --data-binary @pack " + host + "/acme/tool.git/git-receive-pack", "a secret in git data"},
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

// both runs a script directly and through the link, the same way each time, and returns what the caller saw.
func (w *world) both(script string) (direct, linked string) {
	w.t.Helper()
	one := func(bin string) string {
		c := exec.Command("bash", "-c", script)
		c.Env, c.Dir = append(w.env, "T="+bin), filepath.Join(w.dir, "home/work")
		b, err := c.CombinedOutput()
		w.settle()
		n := 0
		for ; len(w.hits) > 0; n++ {
			<-w.hits
		}
		return fmt.Sprintf("%s|%v|%d requests", jobNumber.ReplaceAll(b, []byte("line 1: PID ")), err, n)
	}
	return one(filepath.Join(w.dir, "real/deskpr")), one(filepath.Join(w.shims, "deskpr"))
}

var jobNumber = regexp.MustCompile(`line 1: +[0-9]+ +`)

func TestBehavesTheSame(t *testing.T) {
	post := "curl -s -d x " + host + "/repos/acme/tool/issues"
	for _, c := range []struct{ name, tool, script string }{
		{"order of output", "for i in 1 2 3 4 5 6 7 8 9; do echo o$i; echo e$i >&2; done", "$T > f 2>&1; cat f"},
		{"child posts after the end", "(sleep 0.6; " + post + ") >/dev/null 2>&1 & echo done", "$T; sleep 2"},
		{"child holds the output", "(sleep 3; echo late) & echo done", "s=$SECONDS; $T > f 2>&1; echo $((SECONDS-s < 2)); sleep 4; cat f"},
		{"interrupted, then posts", "trap : INT; touch up; sleep 0.4; sleep 0.1; r=$(" + post + "); echo $r $?", "rm -f up; set -m; $T & while [ ! -e up ]; do sleep 0.02; done; kill -INT -- -$!; wait; wait"},
		{"nohup", "kill -HUP $$; echo survived", "nohup $T; echo $?"},
		{"broken pipe", "trap '' PIPE; sleep 0.3; echo b; " + post + " >/dev/null", "$T 2>/dev/null | true; echo ${PIPESTATUS[0]}"},
		{"full output", "echo x || exit 5", "$T > /dev/full 2>/dev/null; echo $?"},
		{"quit", "kill -QUIT $$", "ulimit -c 0; $T 2>/dev/null; echo $?"},
		{"segv", "kill -SEGV $$", "ulimit -c 0; $T 2>/dev/null; echo $?"},
		{"group interrupt", "trap 'echo int' INT; touch up; sleep 0.5; sleep 0.2; echo end", "rm -f up; set -m; $T & while [ ! -e up ]; do sleep 0.02; done; kill -INT -- -$!; wait; wait"},
		{"other home", "echo ok", "HOME=/nonexistent $T; env -i $T; echo $?"},
		{"parent and children", "ps -o ppid= -p $$ > f; tr -d ' ' < f; ps -o comm= --ppid $$ > f; cat f", `$T | sed "s/^$$\$/me/"`},
		{"two writes", post + "; " + post + "; echo", "$T"},
		{"slow answer cancelled", "curl -s -m 1.5 -d x " + host + "/repos/acme/tool/slow; echo $?", "$T; sleep 2"},
		{"only one certificate setting", post, "unset SSL_CERT_FILE; $T; echo $?"},
		{"other proxy kind", post + "; echo $?", "HTTPS_PROXY=socks5h://127.0.0.1:1 $T"},
		{"many at once", "r=$(" + post + "); echo \"$r rc $?\"", "for i in 1 2 3 4 5 6 7 8; do $T & done | sort; wait"},
		{"open files", "for f in /proc/$$/fd/*; do echo ${f##*/}; done; cat", "echo x | $T -"},
		{"input shared with a loop", "echo one", "seq 3 | while read l; do $T; echo $l; done"},
		{"input closed early", "head -c 3; exec 0<&-; sleep 0.1; echo end", "head -c 3000000 /dev/zero | tr '\\0' a | $T -; echo ${PIPESTATUS[2]}"},
		{"large input", "wc -c", "head -c 20000000 /dev/zero | $T -"},
		{"lock let go", "echo x", "exec 9>lock; flock 9; $T >f; exec 9>&-; flock -n lock echo free || echo held"},
		{"pipe let go", "(sleep 3) >/dev/null 2>&1 7>&- & echo x", "s=$SECONDS; exec 6>&1; x=$( { $T 7>&1 >&6; } ); echo $((SECONDS-s < 2)); sleep 2"},
		{"ignored signals", "grep SigIgn /proc/self/status", "trap '' HUP INT QUIT PIPE USR1 TERM; $T"},
		{"ignored pipe", post + " >/dev/null; echo x; " + post + " >/dev/null", "trap '' PIPE; $T 2>/dev/null | true; sleep 0.5"},
		{"own numbers", "cat <&200", "echo mine > g; $T - 200<g </dev/null"},
		{"file as input", "head -c 2; echo", "printf abcdef > g; { $T -; cat; } < g"},
		{"unreachable", "curl -s https://example.org:1/ ; test $? -ne 0; echo $?", "$T"},
		{"another name", "echo ok; exit 3", "ln -sf $T pre-push; ./pre-push; echo $?"},
		{"cleaned environment", "(sleep 0.5; env -i PATH=$PATH HTTPS_PROXY=$HTTPS_PROXY SSL_CERT_FILE=$SSL_CERT_FILE sh -c 'sleep 1; " + post + "') >/dev/null 2>&1 &", "$T; sleep 3"},
		{"exit code", "exit 42", "$T; echo $?"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.tool("deskpr", c.tool)
			w.start()
			if a, b := w.both(c.script); a != b {
				t.Errorf("direct %q\nlinked %q\nlog %s", a, b, w.log())
			}
			w.spotless()
		})
	}
}

func TestNamesInAnswersAreReplaced(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", "curl -s "+host+"/repos/acme/tool/talk; curl -s "+host+"/app/installations; curl -s https://intranet.globex.example:1/")
	w.start()
	if o, _, _ := w.run("", "deskpr"); !strings.Contains(o, "globex") || !strings.Contains(o, "undisclosed") {
		t.Errorf("the command saw a changed answer: %s", o)
	}
	b, _ := json.Marshal(w.one())
	for _, s := range []string{"globex", "undisclosed", "ab12ab12", "REALSIGNATURE", "SIGNATUREsend", "send%3D"} {
		if strings.Contains(string(b), s) {
			t.Errorf("saved %q: %s", s, b)
		}
	}
	if !strings.Contains(string(b), "Acme") || !strings.Contains(string(b), "other/repo-") {
		t.Errorf("%s", b)
	}
}

func TestOnlyKnownSettings(t *testing.T) {
	w := newWorld(t)
	at := "home/.config/assay/"
	w.put(at+"roster.env", "ASSAY_TRUSTED_LOGINS=kept:1\nASSAY_WITHHELD_IDENTIFIERS=globex-takeover\nASSAY_SWEEP_WITHHELD_STREAMS=docs/streams/globex-plan\nASSAY_HUMAN_LOGIN_MAP=ml:Maria Lopez\nASSAY_CELL_NOTE=Tr0ub4dor-3x\n", 0o600)
	w.put(at+"audit.jsonl", `{"repo":"acme/tool","detail":"kept"}`+"\n"+`{"repo":"","detail":"about acme/undisclosed#12"}`+"\n"+`{"repo":"acme/tool","detail":"from elsewhere/undisclosed"}`+"\n"+`{"repo":"acme/tool","detail":"also acme/undisclosed#12"}`+"\n", 0o600)
	w.put(at+"claims/acme_undisclosed_12", "x", 0o600)
	w.put(at+"claims/acme_tool_12", "y", 0o600)
	w.put(at+"STOP", "because of globex", 0o600)
	w.tool("deskpr", "echo hi")
	w.env = append(w.env, "ASSAY_HUMAN_LOGIN_MAP=ml:Maria Lopez", "DESK_LOOP=kept-loop", "DESK_MADE_UP=Tr0ub4dor-3x")
	w.start()
	w.run("", "deskpr")
	b, _ := json.Marshal(w.one())
	for _, s := range []string{"globex", "undisclosed", "Maria", "Tr0ub4dor"} {
		if strings.Contains(string(b), s) {
			t.Errorf("saved %q: %s", s, b)
		}
	}
	for _, s := range []string{"kept:1", `\"detail\":\"kept\"`, "acme_tool_12", "stopped", "kept-loop"} {
		if !strings.Contains(string(b), s) {
			t.Errorf("not saved %q: %s", s, b)
		}
	}
}

func TestInputSurvivesTheHelper(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", `for p in /proc/[0-9]*; do if grep -qa "ASSAY_RECORD_ROLE=serve $$ " $p/environ 2>/dev/null; then kill -9 ${p#/proc/}; fi; done; sleep 0.2; wc -c`)
	w.start()
	if o, _, code := w.run(strings.Repeat("a", 3000000), "deskpr", "-"); strings.TrimSpace(o) != "3000000" || code != 0 {
		t.Errorf("%q %d", o, code)
	}
	w.none("") // so the helper was really stopped
}

func TestOwnConnections(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", fmt.Sprintf("curl -s -d x %[1]s/repos/acme/tool/issues %[1]s/repos/acme/tool/issues %[1]s/repos/acme/tool/issues", host))
	w.start()
	w.run("", "deskpr")
	if n := len(w.one().Tape); n != 3 {
		t.Errorf("%d requests", n)
	}
	n := 0
	w.from.Range(func(_, _ any) bool { n++; return true })
	if n != 3 {
		t.Errorf("three requests used %d connections", n)
	}
}

func TestBrokenSettings(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", "echo ok")
	w.start()
	w.env = append(w.env, "PATH="+w.shims+":/usr/bin:/bin") // the real directory is found without PATH
	for _, p := range []string{filepath.Join(w.shims, settings), filepath.Join(w.store, "salt")} {
		b, _ := os.ReadFile(p)
		os.WriteFile(p, nil, 0o600)
		if o, _, code := w.run("", "deskpr"); o != "ok\n" || code != 0 {
			t.Errorf("%s empty: %q %d", p, o, code)
		}
		os.WriteFile(p, b, 0o600)
	}
	os.Rename(w.store, w.store+"-gone")
	if o, _, code := w.run("", "deskpr"); o != "ok\n" || code != 0 {
		t.Errorf("no store: %q %d", o, code)
	}
}

func TestCallsThatNameOthers(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		in   string
	}{
		{"flag", []string{"--repo", "acme/undisclosed", "--title", "merger with Globex"}, ""},
		{"flag with equals", []string{"--repo=acme/undisclosed"}, ""},
		{"position", []string{"check", "acme/undisclosed", "7"}, ""},
		{"numbered", []string{"-"}, "see acme/undisclosed#7"},
		{"address", []string{"-"}, "see https://example.com/acme/undisclosed/pull/7"},
		{"in words", []string{"--comment", "see acme/undisclosed for it"}, ""},
		{"at a commit", []string{"acme/undisclosed@1a2b3c4d"}, ""},
		{"any flag", []string{"--json", "acme/undisclosed"}, ""},
		{"ssh", []string{"push", "git@example.com:acme/undisclosed.git"}, ""},
		{"with a branch", []string{"acme/undisclosed:main"}, ""},
		{"withheld name", []string{"-"}, "the Globex-Takeover plan"},
		{"known from settings", []string{"-"}, "about acme/hush-hush"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.tool("deskpr", "cat; echo hi")
			w.env = append(w.env, "ASSAY_WITHHELD_IDENTIFIERS=other,globex-takeover")
			w.start()
			w.run(c.in, "deskpr", c.args...)
			w.none("not on the list")
		})
	}
	w := newWorld(t)
	w.tool("deskpr", "echo hi")
	w.start()
	w.run("", "deskpr", "--branch", "feat/thing", "--repo", "Acme/Tool")
	w.one()
}

func TestCheckouts(t *testing.T) {
	for _, c := range []struct{ name, setup, why string }{
		{"unlisted", "git init -q . && git remote add origin git@example.com:acme/undisclosed.git", "a checkout of a repository not on the list"},
		{"bare", "git init -q --bare .", "a checkout that cannot be read"},
		{"no origin", "git init -q .", "no origin"},
		{"listed", "git init -q . && git remote add origin https://example.com/Acme/Tool.git && git -c user.name=a -c user.email=a@example.com commit -q --allow-empty -m x", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.tool("deskpr", "echo hi")
			s := exec.Command("sh", "-c", c.setup)
			s.Env, s.Dir = w.env, filepath.Join(w.dir, "home/work")
			os.Remove(filepath.Join(s.Dir, "pack"))
			if b, err := s.CombinedOutput(); err != nil {
				t.Fatalf("%s", b)
			}
			w.start()
			w.run("", "deskpr")
			if c.why != "" {
				w.none(c.why)
			} else if r := w.one(); r.Commit == "" || r.Dir != "assay" || !r.Live.Unpushed {
				t.Errorf("%+v", r)
			}
		})
	}
}

func TestCachedToken(t *testing.T) {
	w := newWorld(t)
	at := "home/.config/assay/worker-"
	w.put(at+"token-77", envToken, 0o600)
	w.put(at+"token-77.owner", "worker-app acme\n", 0o600)
	w.put(at+"token-77.expires", "2026-12-24T05:06:36Z", 0o600)
	w.put(at+"token-88.owner", "worker-app globex\n", 0o600)
	w.put(at+"app-install-globex", "88", 0o600)
	w.put(at+"app-install-acme", "77", 0o600)
	w.tool("deskpr", "echo hi")
	w.start()
	w.run("", "deskpr")
	h := w.one().Home
	for n, want := range map[string]bool{"token-77": true, "token-77.owner": true, "token-77.expires": true, "app-install-acme": true, "token-88.owner": false, "app-install-globex": false} {
		if _, ok := h[".config/assay/worker-"+n]; ok != want {
			t.Errorf("%s saved: %v", n, ok)
		}
	}
	w.spotless()
}

func TestSecretsFromElsewhere(t *testing.T) {
	w := newWorld(t)
	os.Rename(filepath.Join(w.dir, "home/.config/assay/api-token"), filepath.Join(w.dir, "real-secret"))
	os.Symlink(filepath.Join(w.dir, "real-secret"), filepath.Join(w.dir, "home/.config/assay/api-token"))
	w.put("other-home/roster.env", "ASSAY_X=1\n", 0o600)
	named := w.put("elsewhere", odd+"\n", 0o600)
	w.env = append(w.env, "ASSAY_CONFIG_HOME="+filepath.Join(w.dir, "other-home"), "MYSQL_PWD="+password)
	w.tool("deskpr", `curl -s -d "$(cat)" `+host+`/repos/acme/tool/issues`)
	w.start()
	js, _ := json.Marshal(map[string]string{"a": opaque + " " + password + " " + odd + " " + hookSecret + " " + slack, "b": "https://x.example.com/f?sig=abcdefghijk&se=2"})
	w.run(string(js), "deskpr", "-", "--token-file", named, "--password", "hunter2hunter2")
	r := w.one()
	w.spotless()
	if b, _ := json.Marshal(r); strings.Contains(string(b), "abcdefghijk") || strings.Contains(string(b), "hunter2") {
		t.Errorf("%s", b)
	}
}

func TestEndsByItself(t *testing.T) {
	w := newWorld(t)
	w.tool("deskpr", "echo ok")
	w.start()
	p := filepath.Join(w.shims, settings)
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
