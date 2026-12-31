//go:build unix

package main

import (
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

	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// What install.sh and uninstall.sh do with what they find in a cluster. The kubectl here keeps a list of what it was asked to change, and applies nothing.
func TestInstallLooksFirst(t *testing.T) {
	real, err := exec.LookPath("kubectl")
	if err != nil {
		t.Skip("no kubectl")
	}
	const made = "POSTGRES_PASSWORD DATABASE_URL OPERATOR_TOKEN ATTEMPT_SECRET FORGE_TOKEN MODEL_KEY"
	const realOne, testOne, unknown = "there is a real fleet", "is one for tests", "it is not known what is there"
	for name, c := range map[string]struct {
		script, args, spaces, keys, config, volumes, broken string
		says                                                string // the error, "" when it goes on
	}{
		"nothing there":                      {"install.sh", "", "", "", "", "", "", ""},
		"nothing there, a test":              {"install.sh", "--test", "", "", "", "", "", ""},
		"an update":                          {"install.sh", "", "yes", made, "yes", "", "", ""},
		"an update of a test":                {"install.sh", "--test", "yes", made + " TEST_ONLY", "yes", "fake-forge", "", ""},
		"an update of an older test":         {"install.sh", "--test", "yes", made, "yes", "fake-forge", "", ""},
		"the other test":                     {"install.sh", "--test-gitlab", "yes", made + " TEST_ONLY", "yes", "fake-forge", "", ""},
		"only the namespaces":                {"install.sh", "--test", "yes", "", "", "", "", ""},
		"a test that stopped half way":       {"install.sh", "--test", "yes", made + " TEST_ONLY", "", "", "", ""},
		"a test over a real one":             {"install.sh", "--test", "yes", made, "yes", "", "", realOne},
		"a GitLab test over a real one":      {"install.sh", "--test-gitlab", "yes", made, "yes", "", "", realOne},
		"a test over a real one's database":  {"install.sh", "--test", "yes", made, "", "data-postgres-0", "", realOne},
		"a test over one with other secrets": {"install.sh", "--test", "yes", "", "yes", "", "", realOne},
		"a real one over a test":             {"install.sh", "", "yes", made + " TEST_ONLY", "yes", "fake-forge", "", testOne},
		"a real one over an older test":      {"install.sh", "", "yes", made, "yes", "fake-forge", "", testOne},
		"a real one over a removed test":     {"install.sh", "", "yes", made, "", "fake-forge", "", testOne},
		"the first read fails":               {"install.sh", "", "yes", made, "yes", "", "get namespace fleet ", unknown},
		"the second read fails":              {"install.sh", "", "yes", made, "yes", "", "get namespace fleet-work ", unknown},
		"which kind cannot be read":          {"install.sh", "", "yes", made, "yes", "", "claim fake-forge", "refused"},
		"the volume cannot be read":          {"install.sh", "", "yes", "OPERATOR_TOKEN", "yes", "data-postgres-0", "pvc data-postgres-0", "refused"},
		"removing":                           {"uninstall.sh", "", "yes", made, "yes", "", "", ""},
		"removing, the first read fails":     {"uninstall.sh", "", "yes", made, "yes", "", "get namespace fleet ", unknown},
		"removing, the second read fails":    {"uninstall.sh", "--delete-data", "yes", made, "yes", "", "get namespace fleet-work ", unknown},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			fake := `#!/bin/bash
[ -z "$BROKEN" ] || case "$* " in *"$BROKEN"*) echo "connection refused" >&2; exit 1 ;; esac
case "$*" in
  kustomize*) exec "$KUBECTL" "$@" ;;
  *"get namespace"*) [ -z "$SPACES" ] || for n in fleet fleet-work; do case " $* " in *" $n "*) printf %s "$n/assay-fleet" ;; esac; done ;;
  *"get secret fleet-secrets"*template*range*) printf %s "$KEYS" ;;
  *"get secret fleet-secrets"*"-o name"*) [ -z "$KEYS" ] || echo secret/fleet-secrets ;;
  *"get secret fleet-secrets"*) printf made-up ;;
  *"get configmap fleet-config"*"-o name"*) [ -z "$CONFIG" ] || echo configmap/fleet-config ;;
  *"get persistentvolumeclaim "*|*"get pvc "*) for v in $VOLUMES; do case " $* " in *" $v "*) echo "persistentvolumeclaim/$v" ;; esac; done ;;
  *"config "*|*" get "*|*"rollout status"*) ;;
  *" apply -f "*) echo "changed: $*" >>"$OUT"; cat "${@: -1}" >>"$OUT" ;;
  *) echo "changed: $*" >>"$OUT" ;;
esac
`
			if err := testprog.Write(filepath.Join(dir, "kubectl"), []byte(fake)); err != nil {
				t.Fatal(err)
			}
			path, _ := filepath.Abs("../../deploy/" + c.script)
			args := append([]string{path, "--context", "c"}, strings.Fields(c.args)...)
			if c.script == "install.sh" {
				args = append(args, "--merging", "approve", "--set", "FLEET_REPO=o/r")
			}
			cmd := exec.Command("bash", args...)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "KUBECTL="+real, "OUT="+filepath.Join(dir, "out"), "SPACES="+c.spaces, "KEYS="+c.keys, "CONFIG="+c.config,
				"VOLUMES="+c.volumes, "BROKEN="+c.broken, "FORGE_TOKEN=made-up", "MODEL_KEY=made-up")
			said, err := cmd.CombinedOutput()
			b, _ := os.ReadFile(filepath.Join(dir, "out"))
			changed := strings.ReplaceAll(string(b), "changed: --context c get --raw /version\n", "")
			if c.says != "" {
				if err == nil || !strings.Contains(string(said), c.says) || changed != "" {
					t.Fatalf("%v, it changed %q and said: %s", err, changed, said)
				}
				return
			}
			if err != nil || changed == "" {
				t.Fatalf("%v: %s", err, said)
			}
			if c.script != "install.sh" {
				return
			}
			// Both scripts go by the label of the namespaces, so there is no moment without it.
			first, _, _ := strings.Cut(strings.SplitN(changed, "changed: ", 3)[1], "changed: ")
			if strings.Count(first, "kind: Namespace") != 2 || strings.Count(first, "app.kubernetes.io/part-of: assay-fleet") != 2 {
				t.Errorf("the namespaces are applied without their label:\n%s", first)
			}
			if marks := strings.Contains(string(said), "TEST_ONLY"); marks != (c.args != "" && !strings.Contains(c.keys, "TEST_ONLY")) {
				t.Errorf("marked as a test: %v\n%s", marks, said)
			}
		})
	}
}

// chaos.py reports no time for a stop that it could not watch.
func TestChaosSeesTheWorkers(t *testing.T) {
	for name, c := range map[string]struct{ pods, minutes, says string }{
		"on another machine": {"echo 'a Running'", "1", "cannot be measured from here"},
		"none runs":          {"true", "0.02", "the stop was not pressed"},
		"no answer":          {"echo refused >&2; exit 1", "1", "kubectl: refused"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Errorf("%s %s", r.Method, r.URL)
				}
				_, _ = io.WriteString(w, `{"live": [{}], "jobs": [], "counts": {"building": 1}, "worker_losses": 0, "writes_last_hour": 0}`)
			}))
			defer srv.Close()
			if err := testprog.Write(filepath.Join(dir, "kubectl"), []byte("#!/bin/sh\n"+c.pods+"\n")); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "python3", "../../tools/chaos.py", "--context", "c", "--out", dir, "--stop-at", "0", "--worker-every", "1000", "--minutes", c.minutes)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "FLEET_URL="+srv.URL, "OPERATOR_TOKEN=made-up")
			at := time.Now()
			if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), c.says) || strings.Contains(string(out), "seconds_until") || time.Since(at) > 40*time.Second {
				t.Errorf("%v after %s: %s", err, time.Since(at), out)
			}
		})
	}
}

// replay.py says 2, and not that all is right, when nobody told it which spoiled tries were caught.
func TestReplayDoesNotKnow(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name string, v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "main")
	write("repo/f", "x")
	git("add", "f")
	git("commit", "-qm", "a landing\n\nBrief: replay/0001")
	write("truth.json", []map[string]any{{"key": "replay/0001", "_spoiled": true, "_sha": git("rev-parse", "HEAD"), "_paths": []string{"f"}}})
	write("none.json", map[string]any{"jobs": []any{}})
	write("tried.json", map[string]any{"jobs": []map[string]any{{"key": "replay/0001", "tries": 1}}})
	for name, c := range map[string]struct {
		args []string
		exit int
	}{
		"nothing said":          {nil, 2},
		"the state shows none":  {[]string{"--state", dir + "/none.json"}, 2},
		"the state shows it":    {[]string{"--state", dir + "/tried.json"}, 0},
		"the list lacks it":     {[]string{"--failed", os.DevNull}, 1},
		"not even all is there": {[]string{"--landed", dir + "/empty"}, 1},
	} {
		if c.exit == 1 && c.args[0] == "--landed" {
			if out, err := exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@localhost", "clone", "-q", repo, dir+"/empty").CombinedOutput(); err != nil {
				t.Fatalf("%s", out)
			}
			if out, err := exec.Command("git", "-C", dir+"/empty", "-c", "user.name=t", "-c", "user.email=t@localhost", "commit", "-q", "--amend", "-m", "no job").CombinedOutput(); err != nil {
				t.Fatalf("%s", out)
			}
		}
		cmd := exec.Command("python3", append([]string{"../../tools/replay.py", "check", "--repo", repo, "--landed", repo, "--out", dir}, c.args...)...)
		out, _ := cmd.CombinedOutput()
		if got := cmd.ProcessState.ExitCode(); got != c.exit {
			t.Errorf("%s: exit %d, want %d: %s", name, got, c.exit, out)
		}
	}
}
