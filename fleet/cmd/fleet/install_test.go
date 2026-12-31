package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// What install.sh would put into a cluster for Codex. The kubectl here renders like the real one and applies nothing.
func TestInstallForCodex(t *testing.T) {
	real, err := exec.LookPath("kubectl")
	if err != nil {
		t.Skip("no kubectl")
	}
	path, _ := filepath.Abs("../../deploy/install.sh")
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if out, err := exec.Command("openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes", "-subj", "/CN=test", "-days", "2", "-keyout", os.DevNull, "-out", ca).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	config := filepath.Join(filepath.Dir(ca), "config")
	if err := os.WriteFile(config, []byte("{apiVersion: v1, kind: Config, contexts: [{name: c, context: {cluster: c}}], clusters: [{name: c, cluster: {server: 'http://127.0.0.1:1'}}]}"), 0o600); err != nil {
		t.Fatal(err)
	}
	pool := "--set MODEL_LOGIN=codex --set CODEX_POOL_ADDR=https://bao.example.com:8200 --set CODEX_POOL_ROLE=fleet --set CODEX_POOL_MOUNT=kv/codex-logins --set CODEX_POOL_PATH=pool --set CODEX_POOL_AUDIENCE=made-up/audience"
	const base = "FLEET_REPO=o/r\nMODEL=claude-opus-5-6\n"
	for name, c := range map[string]struct {
		args, live, ca, err string
		want, not           []string
	}{
		"new": {pool + " --set CODEX_RUNS_PER_DAY=20", "", ca, "", []string{"audience: made-up/audience", "mountPath: /var/run/secrets/openbao", "BEGIN CERTIFICATE", "CODEX_POOL_CA_FILE: /etc/fleet/openbao/ca.crt",
			"CODEX_POOL_MOUNT: kv/codex-logins", `CODEX_RUNS_PER_DAY: "20"`, `MODEL: ""`, "name: mirror", "Add a login:"}, []string{"audience: openbao"}},
		"changed over, a public authority": {pool + " --set CODEX_RUNS_PER_DAY=20", base, "", "", []string{`MODEL: ""`, `CODEX_POOL_CA_FILE: ""`}, []string{"BEGIN CERTIFICATE"}},
		"again": {"--set WORKER_CPU=1", base + "MODEL=m\nMODEL_LOGIN=codex\nCODEX_POOL_ADDR=https://b\nCODEX_POOL_ROLE=r\nCODEX_POOL_MOUNT=m\nCODEX_POOL_PATH=p\nCODEX_POOL_AUDIENCE=kept\nCODEX_POOL_CA_FILE=/etc/fleet/openbao/ca.crt\nCODEX_RUNS_PER_DAY=5\n", "", "",
			[]string{"audience: kept", "CODEX_POOL_CA_FILE: /etc/fleet/openbao/ca.crt", "MODEL: m\n"}, nil},
		"a price":             {pool + ` --set MODEL=m --set MODEL_PRICES={"m":{"in":1,"out":2}}`, "", "", "", []string{"MODEL: m\n"}, nil},
		"a price and a limit": {pool + ` --set MODEL=m --set MODEL_PRICES={"m":{"in":1,"out":2}} --set CODEX_RUNS_PER_DAY=3`, "", "", "--set CODEX_RUNS_PER_DAY=", nil, nil},
		"another's price":     {pool + ` --set MODEL=m --set MODEL_PRICES={"n":{"in":1,"out":2}}`, "", "", "CODEX_RUNS_PER_DAY=...", nil, nil},
		"no limit":            {pool, "", "", "CODEX_RUNS_PER_DAY=...", nil, nil},
		"no address":          {"--set MODEL_LOGIN=codex", "", "", "CODEX_POOL_ADDR=...", nil, nil},
		"a wrong model":       {pool + " --set MODEL=claude-opus-5-6", "", "", "one of Anthropic", nil, nil},
		"no certificate":      {pool, "", path, "holds no certificate", nil, nil},
		"back to a key":       {"--set MODEL_LOGIN=key --set MODEL=m", base + "MODEL_LOGIN=codex\n", "", "", []string{"MODEL: m\n"}, []string{"openbao-token"}},
		"the image stays":     {"--set WORKER_CPU=1", base + "WORKER_IMAGE=r.example.com/worker:t1\n", "", "", []string{"image: r.example.com:5000/a/fleet:t1", "WORKER_IMAGE: r.example.com/worker:t1", "replicas: 2"}, []string{"fleet:dev"}},
		"by digest":           {"", base + "WORKER_IMAGE=r.example.com/fleet@sha256:aa\n", "", "", []string{"image: r.example.com/fleet@sha256:aa", "WORKER_IMAGE: r.example.com/fleet@sha256:aa"}, []string{"fleet:dev"}},
		"a new image":         {"--image r.example.com/fleet:t2", base + "WORKER_IMAGE=r.example.com/fleet:t1\n", "", "", []string{"image: r.example.com/fleet:t2", "WORKER_IMAGE: r.example.com/fleet:t2"}, []string{"fleet:t1", "fleet:dev"}},
		"the image in a test": {"--test", base, "", "", []string{"image: r.example.com/fleet:t1", "WORKER_IMAGE: r.example.com/fleet:t1"}, []string{"fleet:dev"}},
		"the number stays":    {"", base, "", "", []string{"replicas: 3"}, []string{"replicas: 2"}},
		"none runs":           {"", base, "", "", []string{"replicas: 2"}, nil},
		"it does not start":   {"", base, "", "", []string{"workers still have Codex logins", "logs fleet-controller-new"}, []string{"the old one is well"}},
		"without it":          {"", base, "", "", []string{"MODEL: claude-opus-5-6"}, []string{"openbao-token", "Add a login"}},
	} {
		in := map[string]struct{ image, count, state string }{ // what runs in the cluster: the controller's image, how many, and whether they become ready
			"the image stays": {"r.example.com:5000/a/fleet:t1", "2", ""}, "by digest": {"r.example.com/fleet@sha256:aa", "2", ""}, "a new image": {"r.example.com/fleet:t1", "2", ""},
			"the image in a test": {"r.example.com/fleet:t1", "2", ""}, "the number stays": {"r.example.com/fleet:t1", "3", ""}, "none runs": {"r.example.com/fleet:t1", "0", ""}, "it does not start": {"r.example.com/fleet:t1", "2", "bad"},
		}[name]
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			fake := `#!/bin/bash
case "$*" in
  kustomize*|*"create configmap"*) exec "$KUBECTL" "$@" ;;
  *"get namespace"*) [ -z "$LIVE" ] || for n in fleet fleet-work; do case " $* " in *" $n "*) printf %s "$n/assay-fleet" ;; esac; done ;;
  *"get configmap fleet-config"*) printf %s "$LIVE" ;;
  *"get secret fleet-secrets"*template*range*) [ -z "$LIVE" ] || echo "POSTGRES_PASSWORD DATABASE_URL OPERATOR_TOKEN ATTEMPT_SECRET" ;;
  *"get persistentvolumeclaim fake-forge"*) case $ARGS in *--test*) echo persistentvolumeclaim/fake-forge ;; esac ;;
  *"get deployment fleet-controller"*image*) printf %s "$IMAGE" ;;
  *"get deployment fleet-controller"*replicas*) printf %s "$COUNT" ;;
  *"get deployment -l"*) [ -z "$LIVE" ] || echo deployment.apps/fleet-controller ;;
  *"rollout status deployment"*) [ -z "$STATE" ] ;;
  *"get pods"*jsonpath*) printf 'fleet-controller-old true\nfleet-controller-new false\n' ;;
  *"logs fleet-controller-new"*--previous*) echo "error: workers still have Codex logins" ;;
  *"logs fleet-controller-old"*) echo "the old one is well" ;;
  *"apply -f -") cat >>"$OUT" ;;
  *"apply -f "*) cat "${@: -1}" >>"$OUT" ;;
esac
`
			if err := testprog.Write(filepath.Join(dir, "kubectl"), []byte(fake)); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", append([]string{path, "--context", "c", "--merging", "approve", "--set", "FLEET_REPO=o/r"}, strings.Fields(c.args)...)...)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "KUBECTL="+real, "KUBECONFIG="+config, "LIVE="+c.live, "ARGS="+c.args, "OUT="+filepath.Join(dir, "out"), "IMAGE="+in.image, "COUNT="+in.count, "STATE="+in.state, "FORGE_TOKEN=made-up", "MODEL_KEY=made-up", "OPENBAO_CA_FILE="+c.ca)
			said, err := cmd.CombinedOutput()
			applied, _ := os.ReadFile(filepath.Join(dir, "out"))
			if in.state != "" {
				if err == nil {
					t.Fatalf("it is not ready, and nothing is said: %s", said)
				}
				applied, err = nil, nil
			} else if c.err != "" {
				if err == nil || !strings.Contains(string(said), c.err) || len(applied) != 0 {
					t.Fatalf("%v, applied %d bytes: %s", err, len(applied), said)
				}
				return
			}
			if err != nil {
				t.Fatalf("%v: %s", err, said)
			}
			all := string(applied) + string(said)
			for _, w := range c.want {
				if !strings.Contains(all, w) {
					t.Errorf("no %q in\n%s", w, said)
				}
			}
			for _, w := range c.not {
				if strings.Contains(all, w) {
					t.Errorf("%q is there", w)
				}
			}
		})
	}
}
