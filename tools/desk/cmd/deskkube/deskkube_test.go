package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cachequiet"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

// Every test here is offline. kubectl is a fixture shell script that records its argv and
// environment; the API the doctor reads is an httptest server (doctor_test.go). No test
// contacts a cluster, and KUBECONFIG is /dev/null throughout.

func TestMain(m *testing.M) {
	cachequiet.Isolate()
	os.Exit(gitquiet.Run(m))
}

// env is one isolated deskkube installation: a config home, a kubeconfig and a fake kubectl.
type env struct {
	t       *testing.T
	home    string // HOME: the stop-flag directory lives under it
	cfgHome string // ASSAY_CONFIG_HOME: deskkube.env, deskkube.log, deskkube.drift
	out     string // where the fake kubectl records what it saw
	kubecfg string
	kubectl string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the credential checks are defined in unix modes and owners")
	}
	root := t.TempDir()
	e := &env{
		t: t, home: filepath.Join(root, "home"), cfgHome: filepath.Join(root, "cfg"),
		out: filepath.Join(root, "out"), kubecfg: filepath.Join(root, "kube", "config"),
		kubectl: filepath.Join(root, "bin", "kubectl"),
	}
	for _, d := range []string{e.home, e.cfgHome, e.out, filepath.Dir(e.kubecfg), filepath.Dir(e.kubectl)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", e.home)
	t.Setenv("ASSAY_CONFIG_HOME", e.cfgHome)
	t.Setenv("KUBECONFIG", "/dev/null")
	for _, k := range []string{"DESK_LOOP", "DESK_SESSION", "CLAUDE_SESSION_ID", "DESK_TOOLS_DISABLED"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	// The fixture records its argv and env, and copies each --filename=<file> it is given into
	// staged, one per line, so a test can read the bytes kubectl would have read.
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + e.out + "/argv'\nenv > '" + e.out + "/env'\n" +
		": > '" + e.out + "/staged'\nfor a in \"$@\"; do case \"$a\" in --filename=*) cat \"${a#--filename=}\" >> '" +
		e.out + "/staged'; printf '\\n' >> '" + e.out + "/staged';; esac; done\nexit ${FAKE_KUBECTL_EXIT:-0}\n"
	if err := os.WriteFile(e.kubectl, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	e.writeConfig("")
	e.writeKubeconfig(kubeconfigYAML("http://127.0.0.1:1", jwt(time.Now().Add(72*time.Hour))))
	return e
}

// writeConfig writes deskkube.env with the fixture paths plus extra lines.
func (e *env) writeConfig(extra string) {
	e.t.Helper()
	body := fmt.Sprintf("DESKKUBE_KUBECONFIG=%s\nDESKKUBE_KUBECTL=%s\nDESKKUBE_NAMESPACES=app-*,svc-*\nDESKKUBE_TEST_NAMESPACE=scratch\n%s",
		e.kubecfg, e.kubectl, extra)
	if err := os.WriteFile(filepath.Join(e.cfgHome, configName), []byte(body), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) writeKubeconfig(body string) {
	e.t.Helper()
	if err := os.WriteFile(e.kubecfg, []byte(body), 0o600); err != nil {
		e.t.Fatal(err)
	}
	if err := os.Chmod(e.kubecfg, 0o600); err != nil {
		e.t.Fatal(err)
	}
}

// run executes deskkube in-process.
func (e *env) run(args ...string) (int, string, string) {
	var so, se bytes.Buffer
	code := execute(args, &so, &se)
	return code, so.String(), se.String()
}

// ranKubectl reports whether the fake kubectl ran, and the argv it saw.
func (e *env) ranKubectl() (bool, []string) {
	b, err := os.ReadFile(filepath.Join(e.out, "argv"))
	if err != nil {
		return false, nil
	}
	return true, strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

func (e *env) auditLines() []auditLine {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.cfgHome, logName))
	if err != nil {
		return nil
	}
	var out []auditLine
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var a auditLine
		if err := json.Unmarshal([]byte(l), &a); err != nil {
			e.t.Fatalf("audit line does not parse: %v", err)
		}
		out = append(out, a)
	}
	return out
}

// jwt builds an unsigned token carrying exp; a zero time leaves exp out.
func jwt(exp time.Time) string {
	enc := base64.RawURLEncoding.EncodeToString
	claims := `{"sub":"system:serviceaccount:desk:reader"}`
	if !exp.IsZero() {
		claims = fmt.Sprintf(`{"sub":"system:serviceaccount:desk:reader","exp":%d}`, exp.Unix())
	}
	return enc([]byte(`{"alg":"RS256"}`)) + "." + enc([]byte(claims)) + "." + enc([]byte("sig"))
}

func kubeconfigYAML(server, token string) string {
	return kubeconfigWithUser(server, "    token: "+token+"\n")
}

func kubeconfigWithUser(server, user string) string {
	return "apiVersion: v1\nkind: Config\nclusters:\n- name: c\n  cluster:\n    server: " + server +
		"\ncontexts:\n- name: x\n  context:\n    cluster: c\n    user: u\ncurrent-context: x\nusers:\n- name: u\n  user:\n" + user
}

// wantCode runs args and fails unless deskkube exits code without running kubectl (or, for 0
// and 1, after running it).
func (e *env) wantCode(code int, args ...string) string {
	e.t.Helper()
	got, _, se := e.run(args...)
	if got != code {
		e.t.Fatalf("deskkube %q exit %d, want %d; stderr:\n%s", args, got, code, se)
	}
	ran, _ := e.ranKubectl()
	if want := code == 0 || code == 1; ran != want {
		e.t.Fatalf("deskkube %q: kubectl ran=%v, want %v; stderr:\n%s", args, ran, want, se)
	}
	return se
}

// --- happy path and exec -----------------------------------------------------------------

func TestReadPassesThrough(t *testing.T) {
	e := newEnv(t)
	e.wantCode(0, "--", "get", "pods", "-n", "app-one")
	_, argv := e.ranKubectl()
	if strings.Join(argv, " ") != "get pods -n=app-one" {
		t.Fatalf("kubectl argv = %q", argv)
	}
}

// regression: #9049
func TestKubectlFailureIsOne(t *testing.T) {
	e := newEnv(t)
	t.Setenv("FAKE_KUBECTL_EXIT", "7")
	e.wantCode(1, "--", "get", "pods")
}

// regression: #9049
func TestEnvScrubbed(t *testing.T) {
	e := newEnv(t)
	t.Setenv("KUBECTL_EXTERNAL_DIFF", "x")
	t.Setenv("HTTPS_PROXY", "http://proxy.invalid")
	t.Setenv("https_proxy", "http://proxy.invalid")
	t.Setenv("KUBERC", "/tmp/kuberc")
	e.wantCode(0, "--", "get", "pods")
	b, err := os.ReadFile(filepath.Join(e.out, "env"))
	if err != nil {
		t.Fatal(err)
	}
	got := "\n" + string(b)
	for _, bad := range []string{"\nKUBECTL_EXTERNAL_DIFF=", "\nHTTPS_PROXY=", "\nhttps_proxy=", "\nKUBERC=/tmp", "\nKUBECONFIG=/dev/null"} {
		if strings.Contains(got, bad) {
			t.Errorf("kubectl inherited %q", strings.TrimSpace(bad))
		}
	}
	if !strings.Contains(got, "\nKUBECONFIG="+e.kubecfg+"\n") {
		t.Errorf("kubectl did not get KUBECONFIG=%s", e.kubecfg)
	}
}

// regression: #9049
func TestAuditStartAndEnd(t *testing.T) {
	e := newEnv(t)
	t.Setenv("DESK_SESSION", "s1")
	e.wantCode(0, "--role", "worker", "--", "get", "pods", "-n", "app-one")
	ls := e.auditLines()
	if len(ls) != 2 || ls[0].Phase != "start" || ls[1].Phase != "end" {
		t.Fatalf("audit lines = %+v, want start and end", ls)
	}
	end := ls[1]
	if end.Exit == nil || *end.Exit != 0 || end.Namespace != "app-one" || end.VerbClass != classRead ||
		end.Role != "worker" || end.DeskSession != "s1" || end.Authoritative || end.TokenExpiry == "" || end.UID != os.Getuid() {
		t.Fatalf("end line = %+v", end)
	}
}

func TestAuditRecordsRefusal(t *testing.T) {
	e := newEnv(t)
	e.wantCode(5, "--", "exec", "pod")
	ls := e.auditLines()
	if len(ls) != 2 || ls[1].Exit == nil || *ls[1].Exit != 5 || ls[1].VerbClass != classRefused {
		t.Fatalf("audit lines = %+v", ls)
	}
}

func TestNoDashIsRefused(t *testing.T) {
	e := newEnv(t)
	e.wantCode(5, "get", "pods")
	e.wantCode(5)
}

// --- stop flags ----------------------------------------------------------------------------

// regression: #9049
func TestStopFlagExitsThree(t *testing.T) {
	e := newEnv(t)
	dir := filepath.Join(e.home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "STOP"), []byte("halt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.wantCode(3, "--", "get", "pods")
}

// regression: #9049
func TestDisabledExitsThree(t *testing.T) {
	e := newEnv(t)
	t.Setenv("DESK_TOOLS_DISABLED", "1")
	e.wantCode(3, "--", "get", "pods")
}

// --- credential checks ---------------------------------------------------------------------

// regression: #9049
func TestCredMissing(t *testing.T) {
	e := newEnv(t)
	if err := os.Remove(e.kubecfg); err != nil {
		t.Fatal(err)
	}
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestCredMode(t *testing.T) {
	e := newEnv(t)
	if err := os.Chmod(e.kubecfg, 0o640); err != nil {
		t.Fatal(err)
	}
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestCredOtherOwner(t *testing.T) {
	e := newEnv(t)
	real := getuid
	t.Cleanup(func() { getuid = real })
	getuid = func() int { return real() + 1 }
	se := e.wantCode(6, "--", "get", "pods")
	if !strings.Contains(se, "owned by uid") {
		t.Fatalf("stderr does not name the owner:\n%s", se)
	}
}

// regression: #9049
func TestConfigWritableIsSix(t *testing.T) {
	e := newEnv(t)
	if err := os.Chmod(filepath.Join(e.cfgHome, configName), 0o620); err != nil {
		t.Fatal(err)
	}
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestCredTwoClusters(t *testing.T) {
	e := newEnv(t)
	kc := kubeconfigYAML("http://127.0.0.1:1", jwt(time.Now().Add(time.Hour*72)))
	kc = strings.Replace(kc, "clusters:\n", "clusters:\n- name: c2\n  cluster:\n    server: http://127.0.0.1:2\n", 1)
	e.writeKubeconfig(kc)
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestCredTwoUsers(t *testing.T) {
	e := newEnv(t)
	kc := kubeconfigYAML("http://127.0.0.1:1", jwt(time.Now().Add(time.Hour*72)))
	// The second user is valid on its own, so the count check is the only thing that refuses it,
	// whichever user the map hands back first.
	kc = strings.Replace(kc, "users:\n", "users:\n- name: u2\n  user:\n    token: "+jwt(time.Now().Add(time.Hour*72))+"\n", 1)
	e.writeKubeconfig(kc)
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestCredTwoContexts(t *testing.T) {
	e := newEnv(t)
	kc := kubeconfigYAML("http://127.0.0.1:1", jwt(time.Now().Add(time.Hour*72)))
	kc = strings.Replace(kc, "contexts:\n", "contexts:\n- name: second\n  context:\n    cluster: c\n    user: u\n", 1)
	e.writeKubeconfig(kc)
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestCredNotBearer(t *testing.T) {
	tok := jwt(time.Now().Add(72 * time.Hour))
	for name, user := range map[string]string{
		"client-cert":   "    token: " + tok + "\n    client-certificate-data: Y2VydA==\n    client-key-data: a2V5\n",
		"exec":          "    token: " + tok + "\n    exec:\n      apiVersion: client.authentication.k8s.io/v1\n      command: /bin/true\n",
		"auth-provider": "    token: " + tok + "\n    auth-provider:\n      name: oidc\n",
		"basic":         "    token: " + tok + "\n    username: a\n    password: b\n",
		"impersonate":   "    token: " + tok + "\n    as: someone\n",
		"no-token":      "    {}\n",
		"token-file":    "    tokenFile: /dev/null\n",
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.writeKubeconfig(kubeconfigWithUser("http://127.0.0.1:1", user))
			e.wantCode(6, "--", "get", "pods")
		})
	}
}

// regression: #9049
func TestCredExpired(t *testing.T) {
	e := newEnv(t)
	e.writeKubeconfig(kubeconfigYAML("http://127.0.0.1:1", jwt(time.Now().Add(-time.Minute))))
	se := e.wantCode(6, "--", "get", "pods")
	if !strings.Contains(se, "expired") {
		t.Fatalf("stderr does not say expired:\n%s", se)
	}
}

func TestCredNotJWT(t *testing.T) {
	e := newEnv(t)
	e.writeKubeconfig(kubeconfigYAML("http://127.0.0.1:1", "opaque-token"))
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestCredNoExpClaim(t *testing.T) {
	e := newEnv(t)
	e.writeKubeconfig(kubeconfigYAML("http://127.0.0.1:1", jwt(time.Time{})))
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestExpiryWarnsOnce(t *testing.T) {
	e := newEnv(t)
	exp := time.Now().Add(2 * time.Hour)
	e.writeKubeconfig(kubeconfigYAML("http://127.0.0.1:1", jwt(exp)))
	se := e.wantCode(0, "--", "get", "pods")
	if n := strings.Count(se, "expires within 24h"); n != 1 {
		t.Fatalf("want one expiry warning, got %d:\n%s", n, se)
	}
	if strings.Contains(se, fmt.Sprint(exp.Unix())) || strings.Contains(se, exp.UTC().Format(time.RFC3339)) {
		t.Fatalf("stderr prints the expiry:\n%s", se)
	}
}

func TestConfigMissingIsSix(t *testing.T) {
	e := newEnv(t)
	if err := os.Remove(filepath.Join(e.cfgHome, configName)); err != nil {
		t.Fatal(err)
	}
	e.wantCode(6, "--", "get", "pods")
}

// regression: #9049
func TestConfigUnknownKey(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITE=on\n")
	e.wantCode(6, "--", "get", "pods")
}

// --- argv refusals -------------------------------------------------------------------------

// regression: #9049
func TestDeniedFlags(t *testing.T) {
	for _, f := range [][]string{
		{"--kubeconfig", "/x"}, {"--kubeconfig=/x"}, {"--context", "x"}, {"--cluster=x"}, {"--user", "x"},
		{"--token", "x"}, {"--as", "x"}, {"--as-group=x"}, {"--as-uid", "x"}, {"--server", "x"}, {"-s", "x"},
		{"-shttp://x"}, {"-As", "x"}, {"--insecure-skip-tls-verify"}, {"--certificate-authority=x"},
		{"--client-certificate", "x"}, {"--client-key", "x"}, {"--tls-server-name", "x"},
		{"--username", "x"}, {"--password=x"},
	} {
		t.Run(strings.Join(f, " "), func(t *testing.T) {
			e := newEnv(t)
			e.wantCode(5, append([]string{"--", "get", "pods"}, f...)...)
		})
	}
}

// regression: #9049
func TestGetRawRefused(t *testing.T) {
	e := newEnv(t)
	e.wantCode(5, "--", "get", "--raw", "/api")
	e.wantCode(5, "--", "get", "--raw=/api")
}

// regression: #9049
func TestDeniedVerbs(t *testing.T) {
	for _, v := range []string{"exec", "attach", "port-forward", "proxy", "cp", "debug", "plugin", "config", "edit", "ns", "auth reconcile", "rollout undo"} {
		t.Run(v, func(t *testing.T) {
			e := newEnv(t)
			e.wantCode(5, append([]string{"--"}, strings.Fields(v)...)...)
		})
	}
}

func TestFlagBeforeVerbRefused(t *testing.T) {
	e := newEnv(t)
	e.wantCode(5, "--", "-n", "app-one", "get", "pods")
}

func TestReadVerbsPass(t *testing.T) {
	for _, v := range []string{"get pods", "describe pod x", "logs x", "events", "top pods", "explain pods",
		"api-resources", "api-versions", "version", "wait --for=condition=Ready pod/x", "auth can-i get pods",
		"auth whoami", "rollout status deploy/x", "rollout history deploy/x", "get pods -A",
		"get pods -o jsonpath={.items[*].metadata.name}"} {
		t.Run(v, func(t *testing.T) {
			e := newEnv(t)
			e.wantCode(0, append([]string{"--"}, strings.Fields(v)...)...)
		})
	}
}

// --- writes --------------------------------------------------------------------------------

// regression: #9049
func TestWritesOffByDefault(t *testing.T) {
	e := newEnv(t)
	se := e.wantCode(5, "--", "label", "pod", "x", "a=b", "-n", "scratch")
	if !strings.Contains(se, "switched off") {
		t.Fatalf("stderr:\n%s", se)
	}
}

func TestWriteToTestNSPasses(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITES=on\n")
	e.wantCode(0, "--", "label", "pod", "x", "a=b", "-n", "scratch")
	e.wantCode(0, "--", "rollout", "restart", "deploy/x", "--namespace=scratch")
}

// regression: #9049
func TestWriteNeedsTestNS(t *testing.T) {
	for _, args := range [][]string{
		{"delete", "pod", "x"},
		{"delete", "pod", "x", "-n", "app-one"},
		{"delete", "pod", "x", "-n", "scratch", "-A"},
		{"delete", "pod", "x", "-n", "scratch", "--all-namespaces"},
		{"delete", "pods", "-n", "scratch", "--all"},
		{"apply", "-n", "scratch", "--prune", "-f", "x.yaml"},
		{"apply", "-n", "scratch", "-k", "dir"},
		{"delete", "pod", "x", "-n", "scratch", "-n", "app-one"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			e.writeConfig("DESKKUBE_WRITES=on\n")
			e.wantCode(5, append([]string{"--"}, args...)...)
		})
	}
}

// regression: #9049
func TestManifestOtherNS(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITES=on\n")
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.yaml")
	bad := filepath.Join(dir, "bad.yaml")
	list := filepath.Join(dir, "list.yaml")
	writeFile(t, ok, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n  namespace: scratch\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: b\n")
	writeFile(t, bad, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: b\n  namespace: app-one\n")
	writeFile(t, list, "apiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: b\n    namespace: app-one\n")
	e.wantCode(5, "--", "apply", "-n", "scratch", "-f", bad)
	e.wantCode(5, "--", "apply", "-n", "scratch", "--filename="+list)
	e.wantCode(5, "--", "apply", "-n", "scratch", "-f", "-")
	e.wantCode(5, "--", "apply", "-n", "scratch", "-f", dir)
	// A device or FIFO could hand the check one stream and kubectl another.
	e.wantCode(5, "--", "apply", "-n", "scratch", "-f", os.DevNull)
	e.wantCode(0, "--", "apply", "-n", "scratch", "-f", ok)
}

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
