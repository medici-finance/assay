package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The class these tests hold closed: deskkube checks one reading of the argv and the manifests,
// and kubectl acts on its own. deskkube now hands kubectl the argv as it read it, with every
// flag self-contained, and the manifest objects it checked, staged as JSON.

// staged returns the manifest objects the fake kubectl read through --filename, one per line.
func (e *env) staged() []string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.out, "staged"))
	if err != nil {
		e.t.Fatal(err)
	}
	return strings.Fields(strings.TrimSpace(string(b)))
}

// regression: S2 — yaml.v3 lets a key written in the map win over a "<<" merge that follows
// it; kubectl's decoder lets the merge win. The check read a ConfigMap, kubectl a
// ClusterRoleBinding.
func TestManifestMergeKeyKind(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITES=on\n")
	p := filepath.Join(t.TempDir(), "m.yaml")
	writeFile(t, p, "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n"+
		"<<: {apiVersion: rbac.authorization.k8s.io/v1, kind: ClusterRoleBinding}\n")
	e.wantCode(5, "--", "apply", "-n", "scratch", "-f", p)
}

// regression: class — a planted second instance of the S2 decoder split, on the namespace
// field rather than the kind: the merge that follows metadata.namespace names another one.
func TestManifestMergeKeyNS(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITES=on\n")
	p := filepath.Join(t.TempDir(), "m.yaml")
	writeFile(t, p, "apiVersion: v1\nkind: ConfigMap\n"+
		"metadata: {name: a, namespace: scratch, <<: {namespace: app-one}}\n")
	e.wantCode(5, "--", "apply", "-n", "scratch", "-f", p)
}

// regression: class — kubectl reads the objects deskkube checked, staged as JSON, never the
// caller's file, so a decoder split or a file changed after the check cannot reach kubectl.
func TestKubectlReadsChecked(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITES=on\n")
	p := filepath.Join(t.TempDir(), "m.yaml")
	writeFile(t, p, "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n---\n"+
		"apiVersion: v1\nkind: Secret\nmetadata: {name: b, namespace: scratch}\n")
	e.wantCode(0, "--", "apply", "-n", "scratch", "-f", p)
	_, argv := e.ranKubectl()
	joined := strings.Join(argv, " ")
	if strings.Contains(joined, p) {
		t.Fatalf("kubectl was handed the caller's file: %q", argv)
	}
	if !strings.Contains(joined, "--cache-dir=") {
		t.Fatalf("a write runs without its own discovery cache: %q", argv)
	}
	docs := e.staged()
	if len(docs) != 2 {
		t.Fatalf("staged objects = %q, want 2", docs)
	}
	for i, want := range []string{"ConfigMap", "Secret"} {
		var m map[string]any
		if err := json.Unmarshal([]byte(docs[i]), &m); err != nil || m["kind"] != want {
			t.Fatalf("staged object %d = %q (%v), want a %s", i, docs[i], err, want)
		}
	}
}

// regression: class — deskkube hands kubectl each flag in a form whose value cannot be the next
// token, so kubectl's flag tables cannot shift a token deskkube read as something else.
func TestCanonicalArgv(t *testing.T) {
	e := newEnv(t)
	e.wantCode(0, "--", "get", "-Rn", "app-one", "pods", "--watch", "-o", "wide", "--chunk_size=5")
	_, argv := e.ranKubectl()
	want := "get -R=true -n=app-one pods --watch=true -o=wide --chunk-size=5"
	if got := strings.Join(argv, " "); got != want {
		t.Fatalf("kubectl argv = %q, want %q", got, want)
	}
}

// regression: class — kubectl gives --dry-run, --validate and --cascade a value when bare;
// deskkube writes that value out, so the token after them is never read as theirs.
func TestNoOptDefaultsExplicit(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITES=on\n")
	for _, c := range []struct{ args, want []string }{
		{[]string{"delete", "pods", "a", "-n", "scratch", "--cascade", "--dry-run"},
			[]string{"--cascade=background", "--dry-run=unchanged"}},
		{[]string{"create", "configmap", "a", "-n", "scratch", "--validate"},
			[]string{"--validate=strict"}},
	} {
		e.wantCode(0, append([]string{"--"}, c.args...)...)
		_, argv := e.ranKubectl()
		got := strings.Join(argv, " ")
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("kubectl argv %q lacks %s", got, w)
			}
		}
	}
}

// regression: class — kubectl reads "-o=" as the value "=", not as empty.
func TestEmptyShortValueRefused(t *testing.T) {
	for _, a := range []string{"-o=", "-A=", "-Ro="} {
		t.Run(a, func(t *testing.T) {
			newEnv(t).wantCode(5, "--", "get", "pods", a)
		})
	}
}

// regression: A5 — --edit opens an editor on the object after the check; --cache-dir and
// KUBECACHEDIR choose a discovery cache the caller can write.
func TestEditCacheDirRefused(t *testing.T) {
	e := newEnv(t)
	e.writeConfig("DESKKUBE_WRITES=on\n")
	e.wantCode(5, "--", "create", "-n", "scratch", "configmap", "a", "--edit")
	e.wantCode(5, "--", "get", "pods", "--cache-dir=/x")
	e.wantCode(5, "--", "get", "pods", "--cache_dir", "/x")
	for _, k := range []string{"KUBECACHEDIR", "KUBE_EDITOR", "EDITOR"} {
		t.Setenv(k, "/x")
	}
	e.wantCode(0, "--", "get", "pods")
	b, err := os.ReadFile(filepath.Join(e.out, "env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"KUBECACHEDIR", "KUBE_EDITOR", "EDITOR"} {
		if strings.Contains("\n"+string(b), "\n"+k+"=") {
			t.Errorf("kubectl inherited %s", k)
		}
	}
}

// regression: class — kubectl skips empty and null documents and cannot read an object whose
// metadata is not an object; a write with nothing deskkube can stage is refused.
func TestManifestNothingStaged(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"empty":    "---\n---\n",
		"null":     "null\n---\n~\n",
		"metadata": "apiVersion: v1\nkind: ConfigMap\nmetadata: x\n",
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

// regression: class — a refusal names its own guard, so a guard another check happens to back
// up is still tested: a directory is not a manifest file, and a List item must be an object.
func TestManifestRefusalReason(t *testing.T) {
	dir := t.TempDir()
	list := filepath.Join(dir, "list.yaml")
	writeFile(t, list, "apiVersion: v1\nkind: List\nitems: [5, null]\n")
	for _, c := range []struct{ path, want string }{
		{dir, "must name a local manifest file"},
		{list, "List item that is not an object"},
	} {
		e := newEnv(t)
		e.writeConfig("DESKKUBE_WRITES=on\n")
		if se := e.wantCode(5, "--", "apply", "-n", "scratch", "-f", c.path); !strings.Contains(se, c.want) {
			t.Errorf("-f %s: stderr %q lacks %q", c.path, se, c.want)
		}
	}
}
