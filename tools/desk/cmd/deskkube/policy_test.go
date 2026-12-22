package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// deniedForms is one spelling of each refused flag, with its value where it takes one.
var deniedForms = [][]string{
	{"--kubeconfig", "/x"}, {"--kubeconfig=/x"}, {"--context", "x"}, {"--cluster=x"}, {"--user", "x"},
	{"--token", "x"}, {"--as", "x"}, {"--as-group=x"}, {"--as-uid", "x"}, {"--server", "x"}, {"-s", "x"},
	{"-shttp://x"}, {"--insecure-skip-tls-verify"}, {"--certificate-authority=x"},
	{"--client-certificate", "x"}, {"--client-key", "x"}, {"--tls-server-name", "x"},
	{"--username", "x"}, {"--password=x"}, {"--raw", "/x"},
}

// regression: F-1 — on logs, -f is --follow and -p is --previous, both boolean. The token after
// them is a flag to kubectl, so the policy must read it as one.
func TestLogsBoolHidesNoFlag(t *testing.T) {
	for _, lead := range []string{"-f", "-p", "-fp", "-c=app"} {
		for _, f := range deniedForms {
			args := append(append([]string{"--", "logs", lead}, f...), "pod")
			t.Run(strings.Join(args[1:], " "), func(t *testing.T) {
				newEnv(t).wantCode(5, args...)
			})
		}
	}
}

// regression: S1 — a value-taking shorthand never hides a flag: a value that begins with "-"
// is refused, whatever the verb.
func TestValueHidesNoFlag(t *testing.T) {
	for _, lead := range []string{"-l", "-o", "-L", "-n", "-v", "--namespace", "--filename"} {
		for _, f := range deniedForms {
			args := append(append([]string{"--", "get", "pods", lead}, f...), "x")
			t.Run(strings.Join(args[1:], " "), func(t *testing.T) {
				newEnv(t).wantCode(5, args...)
			})
		}
	}
}

// regression: S1 — kubectl folds "_" into "-" in flag names, so --client_key is --client-key.
func TestUnderscoreFlagRefused(t *testing.T) {
	for _, f := range []string{
		"--insecure_skip_tls_verify", "--client_key=x", "--tls_server_name=x",
		"--certificate_authority=x", "--as_group=x",
	} {
		t.Run(f, func(t *testing.T) {
			newEnv(t).wantCode(5, "--", "get", "pods", f)
		})
	}
}

// regression: S1 — a long flag given without "=" may take the next token as its value, even
// "--"; the policy cannot tell, so it refuses that shape.
func TestOpenLongFlagRefused(t *testing.T) {
	for _, args := range [][]string{
		{"get", "pods", "--selector", "--", "--server=x"},
		{"get", "pods", "--sort-by", "-s", "x"},
		{"logs", "pod", "--since", "--", "--kubeconfig=/x"},
		{"get", "pods", "--selector", "-o", "yaml"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			newEnv(t).wantCode(5, append([]string{"--"}, args...)...)
		})
	}
}

// regression: S1 — a shorthand kubectl has no table entry for on this verb is refused.
func TestUnknownShorthandRefused(t *testing.T) {
	for _, args := range [][]string{
		{"logs", "pod", "-k", "x"},
		{"get", "pods", "-x"},
		{"version", "-f", "x"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			newEnv(t).wantCode(5, append([]string{"--"}, args...)...)
		})
	}
}

// regression: #9049 — the per-verb tables still let ordinary reads through.
func TestReadShapesPass(t *testing.T) {
	for _, args := range [][]string{
		{"logs", "-f", "pod", "-c", "app"},
		{"logs", "-fp", "pod", "--tail=5"},
		{"logs", "pod", "--follow", "--previous", "-n", "app-one"},
		{"get", "pods", "-l", "app=x", "-o", "wide", "-A"},
		{"get", "pods", "--selector", "app=x", "--show-labels"},
		{"get", "pods", "-w", "-n", "app-one"},
		{"get", "-f", "-"},
		{"describe", "pod", "x", "-n=app-one"},
		{"top", "pod", "-A", "-l", "app=x"},
		{"rollout", "status", "deploy/x", "-w", "-n", "app-one"},
		{"get", "pods", "-v", "6"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			newEnv(t).wantCode(0, append([]string{"--"}, args...)...)
		})
	}
}

// regression: S2 — writes reach namespaced kinds only; kubectl ignores -n for cluster-scoped ones.
func TestClusterScopedWriteRefused(t *testing.T) {
	for _, args := range [][]string{
		{"create", "clusterrolebinding", "x", "--clusterrole=view", "--group=g"},
		{"create", "clusterrole", "x", "--verb=get", "--resource=pods"},
		{"create", "namespace", "x"},
		{"create", "ns", "x"},
		{"create", "priorityclass", "x"},
		{"delete", "namespace", "other"},
		{"delete", "ns/other"},
		{"delete", "pod/x", "ns/other"},
		{"delete", "pods,namespaces", "x"},
		{"delete", "pods.example.com", "x"},
		{"delete", "clusterrolebindings.rbac.authorization.k8s.io", "x"},
		{"label", "node", "x", "a=b"},
		{"annotate", "nodes/x", "a=b"},
		{"patch", "pv", "x", "-p", "{}"},
		{"scale", "nodes/x", "--replicas=1"},
		{"delete", "-l", "a=b"},
		{"apply", "view-last-applied", "pod/x"},
		{"delete", "--selector", "pods", "namespaces"},
		{"delete", "pods", "-n", "scratch", "--", "ns/x"},
		{"label", "pod", "x", "a=b", "--selector", "-n", "scratch"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			e.writeConfig("DESKKUBE_WRITES=on\n")
			full := append([]string{"--"}, args...)
			if !containsNS(args) {
				full = append(full, "-n", "scratch")
			}
			e.wantCode(5, full...)
		})
	}
}

func containsNS(args []string) bool {
	for _, a := range args {
		if a == "-n" {
			return true
		}
	}
	return false
}

// regression: S2 — a -f manifest must hold only namespaced kinds.
func TestClusterScopedManifest(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"crb":    "apiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRoleBinding\nmetadata:\n  name: x\n",
		"ns":     "apiVersion: v1\nkind: Namespace\nmetadata:\n  name: x\n",
		"listns": "apiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  kind: Namespace\n  metadata:\n    name: x\n",
		"nokind": "apiVersion: v1\nmetadata:\n  name: x\n",
		"group":  "apiVersion: example.com/v1\nkind: Deployment\nmetadata:\n  name: x\n",
		"second": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n---\napiVersion: v1\nkind: Node\nmetadata:\n  name: x\n",
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.writeConfig("DESKKUBE_WRITES=on\n")
			p := filepath.Join(dir, name+".yaml")
			writeFile(t, p, body)
			e.wantCode(5, "--", "apply", "-n", "scratch", "-f", p)
		})
	}
}

// regression: S2 — the ordinary namespaced writes still pass.
func TestNamespacedWritesPass(t *testing.T) {
	dir := t.TempDir()
	ok := filepath.Join(dir, "ok.yaml")
	writeFile(t, ok, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: a\n---\n"+
		"apiVersion: v1\nkind: List\nitems:\n- apiVersion: batch/v1\n  kind: Job\n  metadata:\n    name: j\n")
	for _, args := range [][]string{
		{"delete", "pod", "x"},
		{"delete", "pods,configmaps", "x"},
		{"delete", "deployments.apps", "x", "--now"},
		{"create", "configmap", "c", "--from-literal=a=b"},
		{"create", "deployment", "d", "--image=nginx", "-r", "2"},
		{"create", "secret", "generic", "s", "--from-literal=a=b"},
		{"scale", "deploy/x", "--replicas=2"},
		{"patch", "deployment", "x", "-p", "{}"},
		{"label", "pod", "x", "a=b", "--overwrite"},
		{"label", "pod", "x", "example.com/a-"},
		{"annotate", "svc/x", "a=b"},
		{"rollout", "restart", "sts/x"},
		{"run", "x", "--image=busybox", "-n", "scratch", "--rm", "-i", "-t", "--", "sh", "-c", "true"},
		{"apply", "-f", ok},
		{"replace", "-f", ok},
		{"create", "-f", ok},
		{"delete", "-f", ok},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			e.writeConfig("DESKKUBE_WRITES=on\n")
			full := append([]string{"--"}, args...)
			if !containsNS(args) {
				full = append(full, "-n", "scratch")
			}
			e.wantCode(0, full...)
		})
	}
}

// regression: A-1 — kubectl uses the checked context only when current-context names it.
func TestCredNoCurrentContext(t *testing.T) {
	for name, edit := range map[string]func(string) string{
		"missing": func(kc string) string { return strings.Replace(kc, "current-context: x\n", "", 1) },
		"other":   func(kc string) string { return strings.Replace(kc, "current-context: x\n", "current-context: y\n", 1) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.writeKubeconfig(edit(kubeconfigYAML("http://127.0.0.1:1", jwt(time.Now().Add(72*time.Hour)))))
			e.wantCode(6, "--", "get", "pods")
		})
	}
}

// regression: A1 — the cluster entry may not switch off TLS checks or route through a proxy.
func TestCredClusterOverrides(t *testing.T) {
	for name, line := range map[string]string{
		"skip-tls":   "    insecure-skip-tls-verify: true\n",
		"proxy":      "    proxy-url: http://proxy.invalid\n",
		"tls-server": "    tls-server-name: other.invalid\n",
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			kc := kubeconfigYAML("http://127.0.0.1:1", jwt(time.Now().Add(72*time.Hour)))
			kc = strings.Replace(kc, "    server: ", line+"    server: ", 1)
			e.writeKubeconfig(kc)
			e.wantCode(6, "--", "get", "pods")
		})
	}
}

// regression: S1 — -s and -k are refused by name, not only because a later check happens to
// catch them, so the message points at the real rule.
func TestRefusalNamesFlag(t *testing.T) {
	for _, c := range []struct {
		want string
		args []string
	}{
		{"--server", []string{"get", "pods", "-s", "x"}},
		{"-k", []string{"apply", "-n", "scratch", "-k", "dir"}},
	} {
		t.Run(strings.Join(c.args, " "), func(t *testing.T) {
			e := newEnv(t)
			e.writeConfig("DESKKUBE_WRITES=on\n")
			if se := e.wantCode(5, append([]string{"--"}, c.args...)...); !strings.Contains(se, c.want) {
				t.Fatalf("stderr does not name %s:\n%s", c.want, se)
			}
		})
	}
}

// regression: A-1 — a kubeconfig with no context has no current context to check.
func TestCredNoContext(t *testing.T) {
	e := newEnv(t)
	kc := kubeconfigYAML("http://127.0.0.1:1", jwt(time.Now().Add(time.Hour*72)))
	i := strings.Index(kc, "contexts:\n")
	j := strings.Index(kc, "current-context:")
	e.writeKubeconfig(kc[:i] + kc[j:])
	e.wantCode(6, "--", "get", "pods")
}

// regression: A-2 — a read refused on a flag is recorded as refused, not as a read.
func TestAuditFlagRefusalClass(t *testing.T) {
	e := newEnv(t)
	e.wantCode(5, "--", "get", "pods", "--server=x")
	ls := e.auditLines()
	if len(ls) != 2 || ls[0].VerbClass != classRefused || ls[1].VerbClass != classRefused {
		t.Fatalf("audit lines = %+v", ls)
	}
}

// regression: A2 — trust-root variables would choose kubectl's CA when the kubeconfig has none.
func TestTrustRootEnvDropped(t *testing.T) {
	e := newEnv(t)
	t.Setenv("SSL_CERT_FILE", "/tmp/ca.pem")
	t.Setenv("SSL_CERT_DIR", "/tmp/ca")
	e.wantCode(0, "--", "get", "pods")
	b, err := os.ReadFile(filepath.Join(e.out, "env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"\nSSL_CERT_FILE=", "\nSSL_CERT_DIR="} {
		if strings.Contains("\n"+string(b), bad) {
			t.Errorf("kubectl inherited %q", strings.TrimSpace(bad))
		}
	}
}

// regression: F-2 — kubectl reads "-f -" as stdin and an http(s) value as a URL, whatever is on
// disk, so a local file of the same name must not let the check read a different document.
func TestManifestLiteralStdinURL(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	cm := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n"
	writeFile(t, "-", cm)
	for _, p := range []string{"https:", "http:", "HTTPS:"} {
		if err := os.MkdirAll(filepath.Join(dir, p, "example.invalid"), 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, p, "example.invalid", "m.yaml"), cm)
	}
	for _, args := range [][]string{
		{"-f", "-"}, {"-f-"}, {"--filename=-"}, {"--filename", "-"},
		{"-f", "https://example.invalid/m.yaml"}, {"-f", "http://example.invalid/m.yaml"},
		{"-f", "HTTPS://example.invalid/m.yaml"}, {"--filename=https://example.invalid/m.yaml"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			e := newEnv(t)
			e.writeConfig("DESKKUBE_WRITES=on\n")
			e.wantCode(5, append([]string{"--", "apply", "-n", "scratch"}, args...)...)
		})
	}
}

// regression: F-2 — kubectl splits a -f value on commas (a CSV list), so each part is a file.
// The check must read the same parts, not one path that merely contains a comma.
func TestManifestCommaList(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	cm := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n"
	crb := "apiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRoleBinding\nmetadata:\n  name: x\n"
	writeFile(t, "ok.yaml", cm)
	writeFile(t, "crb.yaml", crb)
	writeFile(t, "ok.yaml,crb.yaml", cm)
	writeFile(t, "ok.yaml,-", cm)
	writeFile(t, "\"ok.yaml\"", cm)
	for _, v := range []string{"ok.yaml,crb.yaml", "ok.yaml,-", "\"ok.yaml\"", ""} {
		t.Run(v, func(t *testing.T) {
			e := newEnv(t)
			e.writeConfig("DESKKUBE_WRITES=on\n")
			e.wantCode(5, "--", "apply", "-n", "scratch", "--filename="+v)
		})
	}
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITES=on\n")
	e.wantCode(0, "--", "apply", "-n", "scratch", "-f", "ok.yaml,ok.yaml")
	if docs := e.staged(); len(docs) != 2 {
		t.Fatalf("kubectl read %d staged objects, want one per listed file: %q", len(docs), docs)
	}
}

// regression: F-3 — kubectl decodes any object carrying "items" as a list and applies the
// items, so only a v1 List may carry them, and every item must itself be an object.
func TestManifestItemsOutsideList(t *testing.T) {
	dir := t.TempDir()
	crbItem := "items:\n- apiVersion: rbac.authorization.k8s.io/v1\n  kind: ClusterRoleBinding\n  metadata:\n    name: probe-crb\n"
	for name, body := range map[string]string{
		"cm-items":    "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n" + crbItem,
		"cm-nullitem": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\nitems: null\n",
		"deploy":      "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: a\n" + crbItem,
		"in-list":     "apiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  kind: ConfigMap\n  metadata:\n    name: a\n  " + strings.ReplaceAll(crbItem, "\n", "\n  "),
		"list-scalar": "apiVersion: v1\nkind: List\nitems:\n- 7\n",
		"list-map":    "apiVersion: v1\nkind: List\nitems:\n  a: b\n",
		"json":        `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"a"},"items":[{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"x"}}]}`,
		"json-stream": `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"a"}}` + "\n" + `{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"x"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.writeConfig("DESKKUBE_WRITES=on\n")
			p := filepath.Join(dir, name+".yaml")
			writeFile(t, p, body)
			e.wantCode(5, "--", "apply", "-n", "scratch", "-f", p)
		})
	}
}
