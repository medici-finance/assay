//go:build unix

package main

import (
	"bufio"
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
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
)

// The controller as its container starts it: it opens the database, the mirror, the forge and the cluster that its settings name, serves
// the owner, starts a worker, and ends soon when it is told to. A port that is taken is an error and no silence.
func TestTheControllerStartsAsItIsSet(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root to put a service account where the cluster puts it")
	}
	t.Parallel()
	dsn, dir := database(t), t.TempDir()
	db, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	real, _ := url.Parse(dsn)
	at := db.Addr().String()
	_ = db.Close() // whole clusters start at once, so the database may come later than the controller
	time.AfterFunc(1500*time.Millisecond, func() { forward(at, real.Host) })
	late := *real
	late.Host = at
	dsn = late.String()
	run := func(script string) string {
		out, err := exec.Command("sh", "-ec", "cd "+dir+"; "+script).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("git init -q -b main from; cd from; echo x > x; git add x; git -c user.name=x -c user.email=x@example.com commit -qm x")
	if _, err := fakes.SeedRepo(dir+"/forge", "own/repo", dir+"/from", "HEAD"); err != nil {
		t.Fatal(err)
	}
	f, err := fakes.NewForge(dir+"/forge", "forge-token")
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(f)
	defer api.Close()
	var mu sync.Mutex
	var pod map[string]any
	var asked []string
	cluster := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		if r.Method == "POST" {
			_ = json.NewDecoder(r.Body).Decode(&pod)
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = io.WriteString(w, `{"items":[]}`)
	}))
	defer cluster.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cluster.Certificate().Raw})
	for name, b := range map[string][]byte{"ca.crt": ca, "token": []byte("account")} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	kubeHost, kubePort, _ := net.SplitHostPort(cluster.Listener.Addr().String())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := l.Addr().String()
	start := func(out io.Writer) *exec.Cmd {
		cmd := exec.Command("unshare", "--mount", "sh", "-ec", `mount -t tmpfs none /run; d=/var/run/secrets/kubernetes.io/serviceaccount; mkdir -p $d; cp "$1/ca.crt" "$1/token" $d; exec "$2" controller`, "sh", dir, os.Args[0])
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "FLEET_TEST_MAIN=1", "HOME=" + dir, "DATABASE_URL=" + dsn, "OPERATOR_TOKEN=owner-token", "ATTEMPT_SECRET=" + strings.Repeat("s", 32), "FLEET_REPO=own/repo", "WORKER_IMAGE=im",
			"FORGE_URL=" + api.URL, "FORGE_TOKEN=forge-token", "MODEL_URL=http://m.invalid", "MODEL_KEY=k", "FLEET_URL=http://c", "LISTEN=" + listen, "MIRROR_DIR=" + dir + "/mirror", "WORKER_NAMESPACE=apart",
			"KUBERNETES_SERVICE_HOST=" + kubeHost, "KUBERNETES_SERVICE_PORT=" + kubePort}
		cmd.Stderr = out
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	var said strings.Builder
	taken := start(&said) // while this test listens there
	if _ = taken.Wait(); taken.ProcessState.ExitCode() != 1 || !strings.Contains(said.String(), "fleet: listen tcp "+listen+": bind: address already in use") {
		t.Errorf("a port that is taken: %s, %s", taken.ProcessState, &said)
	}
	_ = l.Close()
	log, err := os.Create(filepath.Join(dir, "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()
	cmd := start(log)
	defer func() { _ = cmd.Process.Kill() }()
	owner := []string{"FLEET_URL=http://" + listen, "OPERATOR_TOKEN=owner-token"}
	job := filepath.Join(dir, "jobs")
	if err := os.WriteFile(job, []byte(`[{"key":"s/01","title":"T","brief":"---\nfiles: [x]\n---\nb","checks":[{"id":"1","class":"ci","run":"grep -c . x","expect":[{"kind":"stdout","op":"==","value":"1"}]}],"gate":"model"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	soon := func(what string, ok func() bool) {
		for end := time.Now().Add(time.Minute); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				b, _ := os.ReadFile(log.Name())
				t.Fatalf("not %s: %s", what, b)
			}
		}
	}
	soon("serving", func() bool { _, _, code := fleet(t, owner, "submit", job); return code == 0 })
	if _, errs, code := fleet(t, owner, "set", "daily_usd_cap=5"); code != 0 {
		t.Fatal(errs)
	}
	soon("starting a worker", func() bool { mu.Lock(); defer mu.Unlock(); return pod != nil })
	mu.Lock()
	spec, _ := json.Marshal(pod)
	for _, want := range []string{`"image":"im"`, `{"name":"FLEET_URL","value":"http://c"}`} {
		if !strings.Contains(string(spec), want) {
			t.Errorf("the worker has no %s: %s", want, spec)
		}
	}
	if !slices.Contains(asked, "POST /api/v1/namespaces/apart/pods Bearer account") {
		t.Errorf("the cluster was asked %q", asked)
	}
	mu.Unlock()
	if at := run("git -C mirror/repo.git rev-parse --is-bare-repository"); at != "true" {
		t.Error("no mirror")
	}
	if b, _ := os.ReadFile(log.Name()); !strings.Contains(string(b), `"msg":"fleet controller up","repo":"own/repo"}`) {
		t.Errorf("the log is %s", b)
	}
	// A request under way still gets its answer. One that lasts, as every heartbeat does, holds up the end for five seconds at most.
	const body = `{"daily_usd_cap":6}`
	under, err := net.Dial("tcp", listen)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = under.Close() }()
	_, _ = fmt.Fprintf(under, "POST /api/settings HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer owner-token\r\nContent-Type: application/json\r\nContent-Length: %d\r\nExpect: 100-continue\r\n\r\n", len(body))
	_ = under.SetReadDeadline(time.Now().Add(time.Minute))
	answer := bufio.NewReader(under)
	if l, _ := answer.ReadString('\n'); !strings.Contains(l, " 100 ") { // its body is being read now
		t.Fatalf("%q", l)
	}
	told := time.Now()
	_ = cmd.Process.Signal(syscall.SIGTERM)
	soon("closed", func() bool {
		c, err := net.Dial("tcp", listen)
		if err == nil {
			_ = c.Close()
		}
		return err != nil
	})
	_, _ = io.WriteString(under, body)
	if rest, _ := io.ReadAll(answer); !strings.Contains(string(rest), "HTTP/1.1 200") {
		t.Errorf("the request under way was answered %q", rest)
	}
	err = cmd.Wait()
	if b, _ := os.ReadFile(log.Name()); err != nil || time.Since(told) > 20*time.Second {
		t.Errorf("told to end, after %s: %v %s", time.Since(told), err, b)
	}
	if n := fmt.Sprint(asked); strings.Contains(n, "DELETE") {
		t.Errorf("the end of a controller ended workers: %s", n)
	}
}

// forward passes connections on until the test program ends.
func forward(at, to string) {
	l, err := net.Listen("tcp", at)
	if err != nil {
		return // somebody else has the port by now: then the test says that there is no database
	}
	for {
		a, err := l.Accept()
		if err != nil {
			return
		}
		b, err := net.Dial("tcp", to)
		if err != nil {
			_ = a.Close()
			continue
		}
		go func() { _, _ = io.Copy(a, b); _ = a.Close() }()
		go func() { _, _ = io.Copy(b, a); _ = b.Close() }()
	}
}
