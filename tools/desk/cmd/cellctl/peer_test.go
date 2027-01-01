package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// peerWorld is a fixture operator (HOME with a gitconfig, gh config and config home holding an
// App key), a cells root, a desk-tools bin dir and a checkout carrying docs/streams. Everything
// lives under t.TempDir(); the keys are fresh crypto/rsa keys.
type peerWorld struct {
	tmp, opHome, opCfg, cells, repo, bin string
}

func newPeerWorld(t *testing.T) *peerWorld {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	tmp := t.TempDir()
	if r, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = r
	}
	w := &peerWorld{tmp: tmp, opHome: filepath.Join(tmp, "operator"), cells: filepath.Join(tmp, "cells"),
		repo: filepath.Join(tmp, "repo"), bin: filepath.Join(tmp, "bin")}
	w.opCfg = filepath.Join(w.opHome, ".config", "assay")
	for _, d := range []string{w.opCfg, filepath.Join(w.opHome, ".claude"), filepath.Join(w.opHome, ".codex"), filepath.Join(w.opHome, ghConfigRelPath), w.cells, w.bin, filepath.Join(w.repo, "docs", "streams")} {
		must(t, os.MkdirAll(d, 0o700))
	}
	must(t, os.WriteFile(filepath.Join(w.opCfg, "roster.env"), []byte("ASSAY_BLESS_LOGIN=operator:1\nASSAY_TRUSTED_LOGINS=operator:1\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(w.opCfg, "apps.env"), []byte("WORKER_APP_ID=999\n"), 0o600))
	writeKey(t, filepath.Join(w.opCfg, "worker-app.pem"))
	must(t, os.WriteFile(filepath.Join(w.opHome, ".gitconfig"), []byte("[credential]\n\thelper = store\n"), 0o600))
	for _, v := range append(strings.Fields(houseVerbs), "deskwt") {
		must(t, os.WriteFile(filepath.Join(w.bin, v), []byte("#!/bin/sh\nexit 0\n"), 0o755))
	}
	gitInit(t, w.repo)
	t.Setenv("HOME", w.opHome)
	t.Setenv("ASSAY_CONFIG_HOME", w.opCfg)
	t.Setenv("CELLS_ROOT", w.cells)
	t.Setenv("DESK_TOOLS_BIN", w.bin)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GH_CONFIG_DIR", "")
	t.Setenv(operatorConfigKey, "")
	must(t, os.Unsetenv(operatorConfigKey))
	must(t, os.Unsetenv(deskkit.EnvCellIdentityHome))
	return w
}

func writeKey(t *testing.T, path string) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	b := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
	must(t, os.WriteFile(path, b, 0o600))
}

// scaffold runs `cellctl new <name> --kind peer` in process.
func (w *peerWorld) scaffold(t *testing.T, name string) string {
	t.Helper()
	if code := inproc("new", name, "--kind", "peer", "--repo", w.repo, "--roots", "example-org/example-repo="+w.repo); code != 0 {
		t.Fatalf("new --kind peer exited %d", code)
	}
	return filepath.Join(w.cells, name)
}

// complete scaffolds a peer cell and does the README's hand steps: roster trust lines, apps.env,
// a key per role, and a codex harness (so the Claude plugin rows are n/a).
func (w *peerWorld) complete(t *testing.T, name string) string {
	t.Helper()
	d := w.scaffold(t, name)
	cfg := filepath.Join(d, "home", ".config", "assay")
	f, err := os.OpenFile(filepath.Join(cfg, "roster.env"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	_, err = f.WriteString("ASSAY_BLESS_LOGIN=cellowner:2001\nASSAY_TRUSTED_LOGINS=cellowner:2001\n")
	must(t, err)
	must(t, f.Close())
	must(t, os.WriteFile(filepath.Join(cfg, "apps.env"), []byte("WORKER_APP_ID=4242\nWORKER_APP=cell-worker\n"), 0o600))
	for _, role := range knownRoles {
		app, _ := deskkit.TokenRoleForLoop(role)
		writeKey(t, filepath.Join(cfg, app+"-app.pem"))
	}
	writeKey(t, filepath.Join(cfg, "cell-worker.pem"))
	appendCellEnv(t, d, "CELL_HARNESS=codex")
	return d
}

func misses(rows []custodyRow) []string {
	var out []string
	for _, r := range rows {
		if !r.ok {
			out = append(out, r.text)
		}
	}
	return out
}

func anyContains(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// regression: #5877
func TestOwnIdentityScaffold(t *testing.T) {
	w := newPeerWorld(t)
	d := w.scaffold(t, "p")
	raw, err := os.ReadFile(filepath.Join(d, "cell.env"))
	must(t, err)
	env := string(raw)
	for _, want := range []string{"\nCELL_KIND=peer\n", "\nCELL_ROOTS=example-org/example-repo=" + w.repo + "\n",
		"\nROLES=\"" + strings.Join(knownRoles, " ") + "\"\n", "\nDESKD=0\n"} {
		if !strings.Contains(env, want) {
			t.Errorf("cell.env lacks %q:\n%s", strings.TrimSpace(want), env)
		}
	}
	if len(knownRoles) != 5 {
		t.Fatalf("knownRoles is %v, want the five roles", knownRoles)
	}
	home := filepath.Join(d, "home")
	op := map[string]string{
		filepath.Join(home, ".config", "assay"): w.opCfg,
		filepath.Join(home, ghConfigRelPath):    filepath.Join(w.opHome, ghConfigRelPath),
		filepath.Join(home, ".gitconfig"):       filepath.Join(w.opHome, ".gitconfig"),
		home:                                    w.opHome,
		filepath.Join(home, ".config"):          filepath.Join(w.opHome, ".config"),
	}
	for p, opPath := range op {
		st, err := os.Lstat(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if st.Mode()&os.ModeSymlink != 0 {
			t.Errorf("%s is a link", p)
		}
		want := os.FileMode(0o700)
		if !st.IsDir() {
			want = 0o600
			if !st.Mode().IsRegular() {
				t.Errorf("%s is not a regular file", p)
			}
		}
		if st.Mode().Perm() != want {
			t.Errorf("%s mode %v, want %v", p, st.Mode().Perm(), want)
		}
		if ost, err := os.Stat(opPath); err == nil && os.SameFile(st, ost) {
			t.Errorf("%s is the operator's %s", p, opPath)
		}
	}
	roster := filepath.Join(home, ".config", "assay", "roster.env")
	if !modeIs(roster, 0o600) {
		t.Errorf("roster.env is not 0600")
	}
	rb, err := os.ReadFile(roster)
	must(t, err)
	var active []string
	for _, l := range strings.Split(string(rb), "\n") {
		if l != "" && !strings.HasPrefix(l, "#") {
			active = append(active, l)
		}
	}
	if strings.Join(active, "|") != deskkit.EnvAllowedRepos+"=example-org/example-repo" {
		t.Errorf("roster lists more than the roots' repos: %q", active)
	}
	if !gitconfigEmptyHelper(filepath.Join(home, ".gitconfig")) {
		t.Error(".gitconfig does not set the empty credential.helper")
	}
	stderr := captureStderr(t, func() {
		if code := inproc("new", "p", "--kind", "peer", "--repo", w.repo, "--roots", "example-org/example-repo="+w.repo); code == 0 {
			t.Error("new over an existing directory succeeded")
		}
	})
	if !strings.Contains(stderr, "already exists") {
		t.Errorf("refusal text: %s", stderr)
	}
	// --roles is refused rather than silently ignored: a peer scaffold writes all five roles.
	stderr = captureStderr(t, func() {
		if code := inproc("new", "q", "--kind", "peer", "--repo", w.repo, "--roots", "example-org/example-repo="+w.repo, "--roles", "the-desk"); code == 0 {
			t.Error("new --kind peer --roles succeeded")
		}
	})
	if !strings.Contains(stderr, "writes all five roles") || exists(filepath.Join(w.cells, "q")) {
		t.Errorf("--roles refusal: %s", stderr)
	}
	// Host credential, deskd and GitLab configuration is refused, and nothing is written.
	for _, extra := range [][]string{
		{"--deskd-app-pem", filepath.Join(w.opCfg, "worker-app.pem")},
		{"--forge", "gitlab"},
		{"--gitlab-api-base", "https://gitlab.example.invalid/api/v4"},
		{"--cells-yaml", filepath.Join(w.tmp, "cells.yaml")},
		{"--orgs", "example-org"},
		{"--group", "example-group"},
	} {
		args := append([]string{"new", "r", "--kind", "peer", "--repo", w.repo, "--roots", "example-org/example-repo=" + w.repo}, extra...)
		stderr = captureStderr(t, func() {
			if code := inproc(args...); code == 0 {
				t.Errorf("new --kind peer %v succeeded", extra)
			}
		})
		if !strings.Contains(stderr, "does not accept host credential, deskd or gitlab configuration") || exists(filepath.Join(w.cells, "r")) {
			t.Errorf("new --kind peer %v: refusal %q, cell written=%v", extra, stderr, exists(filepath.Join(w.cells, "r")))
		}
	}
}

// regression: #5877
func TestOwnIdentityCheckRows(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	shell := func() []string { return os.Environ() }
	t.Run("complete fixture passes every row", func(t *testing.T) {
		w := newPeerWorld(t)
		w.complete(t, "p")
		c := loadCell("p")
		if m := misses(c.peerCustodyRows(shell())); len(m) > 0 {
			t.Fatalf("complete fixture misses:\n%s", strings.Join(m, "\n"))
		}
		// `check` prints the same rows (its other rows depend on the host's harness login).
		out := captureStdout(t, func() { _ = inproc("check", "p") })
		for _, r := range c.peerCustodyRows(shell()) {
			if !strings.Contains(out, "ok    "+r.text) {
				t.Errorf("check does not print the custody row as ok: %q\n%s", r.text, out)
			}
		}
	})
	cases := []struct {
		name, row string
		mutate    func(t *testing.T, w *peerWorld, d string)
	}{
		{"config home linked to the operator's", "REAL directory (never a link)", func(t *testing.T, w *peerWorld, d string) {
			cfg := filepath.Join(d, "home", ".config", "assay")
			must(t, os.RemoveAll(cfg))
			must(t, os.Symlink(w.opCfg, cfg))
		}},
		{"operator config home is an alias of the cell's", "not the operator's config home", func(t *testing.T, w *peerWorld, d string) {
			alias := filepath.Join(w.tmp, "alias-config")
			must(t, os.Symlink(filepath.Join(d, "home", ".config", "assay"), alias))
			t.Setenv("ASSAY_CONFIG_HOME", alias)
		}},
		{"key link escaping the cell", "role key resolves", func(t *testing.T, w *peerWorld, d string) {
			k := filepath.Join(d, "home", ".config", "assay", "worker-app.pem")
			must(t, os.Remove(k))
			must(t, os.Symlink(filepath.Join(w.opCfg, "worker-app.pem"), k))
		}},
		{"key at 0644", "role key resolves", func(t *testing.T, w *peerWorld, d string) {
			must(t, os.Chmod(filepath.Join(d, "home", ".config", "assay", "verifier-app.pem"), 0o644))
		}},
		{"missing roster.env", "roster.env present", func(t *testing.T, w *peerWorld, d string) {
			must(t, os.Remove(filepath.Join(d, "home", ".config", "assay", "roster.env")))
		}},
		{"missing apps.env", "apps.env present", func(t *testing.T, w *peerWorld, d string) {
			must(t, os.Remove(filepath.Join(d, "home", ".config", "assay", "apps.env")))
		}},
		{"apps.env at 0644", "apps.env present inside the cell, regular, mode 0600", func(t *testing.T, w *peerWorld, d string) {
			must(t, os.Chmod(filepath.Join(d, "home", ".config", "assay", "apps.env"), 0o644))
		}},
		{"deskd key outside the cell", "deskd read App key resolves to a regular 0600 file inside the cell", func(t *testing.T, w *peerWorld, d string) {
			appendCellEnv(t, d, "DESKD=1")
			appendCellEnv(t, d, "DESKD_APP_PEM="+filepath.Join(w.opCfg, "worker-app.pem"))
		}},
		{"gh config linked to the operator's", "gh config is a REAL directory", func(t *testing.T, w *peerWorld, d string) {
			gh := filepath.Join(d, "home", ghConfigRelPath)
			must(t, os.RemoveAll(gh))
			must(t, os.Symlink(filepath.Join(w.opHome, ghConfigRelPath), gh))
		}},
		{".gitconfig is a link", ".gitconfig is a regular file", func(t *testing.T, w *peerWorld, d string) {
			gc := filepath.Join(d, "home", ".gitconfig")
			must(t, os.Remove(gc))
			must(t, os.Symlink(filepath.Join(w.opHome, ".gitconfig"), gc))
		}},
		{".gitconfig sets a helper", ".gitconfig sets the empty credential.helper", func(t *testing.T, w *peerWorld, d string) {
			must(t, os.WriteFile(filepath.Join(d, "home", ".gitconfig"), []byte("[credential]\n\thelper = store\n"), 0o600))
		}},
		{".gitconfig includes an operator file", "window git config names only files in the cell", func(t *testing.T, w *peerWorld, d string) {
			gc := filepath.Join(d, "home", ".gitconfig")
			must(t, os.WriteFile(gc, []byte("[credential]\n\thelper =\n[include]\n\tpath = "+filepath.Join(w.opHome, ".gitconfig")+"\n"), 0o600))
		}},
		{"CELLCTL_DESKWT=0", "CELLCTL_DESKWT is not 0", func(t *testing.T, w *peerWorld, d string) {
			appendCellEnv(t, d, "CELLCTL_DESKWT=0")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newPeerWorld(t)
			d := w.complete(t, "p")
			tc.mutate(t, w, d)
			c := loadCell("p")
			m := misses(c.peerCustodyRows(shell()))
			if !anyContains(m, tc.row) {
				t.Fatalf("no MISS on %q; misses:\n%s", tc.row, strings.Join(m, "\n"))
			}
		})
	}

	// The composed-window rows, given a window that holds what the composition must remove: each
	// MISS names the variable and never its value.
	t.Run("composed window identity and git injection", func(t *testing.T) {
		w := newPeerWorld(t)
		w.complete(t, "p")
		c := loadCell("p")
		base, _ := c.peerWindowEnv(c.peerShellEnv(os.Environ()))
		if m := misses(c.peerComposedRows(base)); len(m) > 0 {
			t.Fatalf("clean composition misses: %v", m)
		}
		const secret = "fixture-value-never-printed"
		for _, inj := range [][]string{
			{"REVIEWER_APP_ID=" + secret}, {"WORKER_PEM=" + secret}, {"GH_TOKEN=" + secret},
			{"ASSAY_CONFIG_HOME=" + w.opCfg},
		} {
			k, _, _ := strings.Cut(inj[0], "=")
			m := misses(c.peerComposedRows(envSet(base, k, strings.SplitN(inj[0], "=", 2)[1])))
			if !anyContains(m, k) {
				t.Errorf("%s: no MISS naming it: %v", k, m)
			}
			if anyContains(m, secret) {
				t.Errorf("%s: a row printed the value: %v", k, m)
			}
		}
		inj := append(append([]string(nil), base...), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=credential.helper", "GIT_CONFIG_VALUE_0=store")
		m := misses(c.peerComposedRows(inj))
		if !anyContains(m, "window git config names only files in the cell") || !anyContains(m, "no non-empty credential.helper") || !anyContains(m, "GIT_CONFIG_COUNT") {
			t.Errorf("GIT_CONFIG_COUNT injection into the window: misses %v", m)
		}
		// The same names in the launching SHELL are stripped by the composition, listed as
		// stripped and never missed.
		t.Setenv("GIT_CONFIG_COUNT", "1")
		t.Setenv("GIT_CONFIG_KEY_0", "credential.helper")
		t.Setenv("GIT_CONFIG_VALUE_0", "store")
		t.Setenv("WORKER_PEM", secret)
		rows := c.peerCustodyRows(os.Environ())
		if m := misses(rows); len(m) > 0 {
			t.Errorf("shell-held names are stripped, not missed: %v", m)
		}
		var strippedRow string
		for _, r := range rows {
			if strings.HasPrefix(r.text, "launching-shell names the window composition strips") {
				strippedRow = r.text
			}
		}
		for _, k := range []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "WORKER_PEM"} {
			if !strings.Contains(strippedRow, k) {
				t.Errorf("stripped row lacks %s: %q", k, strippedRow)
			}
		}
		if strings.Contains(strippedRow, secret) {
			t.Errorf("stripped row printed a value")
		}
	})
}

// regression: #5877
func TestOwnIdentityWindowEnvironment(t *testing.T) {
	w := newPeerWorld(t)
	d := w.complete(t, "p")
	c := loadCell("p")

	// The keep-list's shape.
	if strings.Join(peerKeepList, " ") != "CLAUDE_CODE_OAUTH_TOKEN ANTHROPIC_AUTH_TOKEN" {
		t.Fatalf("keep-list is %v", peerKeepList)
	}
	for _, k := range peerKeepList {
		for _, p := range []string{"GH_", "GITHUB_", "GITLAB_"} {
			if strings.HasPrefix(k, p) {
				t.Errorf("keep-list entry %s begins %s", k, p)
			}
		}
		for _, s := range []string{"_APP", "_APP_ID", "_PEM", "_INSTALL_ID"} {
			if strings.HasSuffix(k, s) {
				t.Errorf("keep-list entry %s ends %s", k, s)
			}
		}
	}

	identity := []string{"ASSAY_CONFIG_HOME", operatorConfigKey, "CELLCTL_GH_AMBIENT", "GH_TOKEN", "GH_ENTERPRISE_TOKEN",
		"GITHUB_TOKEN", "REVIEWER_APP", "REVIEWER_APP_ID", "WORKER_PEM", "DESK_TOKEN", "WORKER_INSTALL_ID", "WORKER_INSTALL_ID_EXAMPLE_ORG"}
	gitNames := []string{"SSH_AUTH_SOCK", "SSH_AGENT_PID", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
		"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_PARAMETERS", "GIT_ASKPASS", "SSH_ASKPASS",
		"GIT_SSH", "GIT_SSH_COMMAND", "GIT_PROXY_COMMAND", "NETRC"}
	shell := append([]string(nil), os.Environ()...)
	for _, k := range append(append([]string(nil), identity...), gitNames...) {
		shell = envSet(shell, k, "/operator/"+k)
	}
	for _, k := range peerKeepList {
		shell = envSet(shell, k, "harness-"+k)
	}
	shell = envSet(shell, "XDG_CONFIG_HOME", "/operator/xdg")

	want := map[string]string{
		"ASSAY_CONFIG_HOME":         c.Config,
		"GH_CONFIG_DIR":             filepath.Join(d, "home", ".config", "gh"),
		deskkit.EnvCellIdentityHome: c.Config,
		"GIT_CONFIG_GLOBAL":         filepath.Join(d, "home", ".gitconfig"),
		"GIT_CONFIG_NOSYSTEM":       "1",
		"GIT_TERMINAL_PROMPT":       "0",
		"NETRC":                     "/dev/null",
		"GIT_SSH_COMMAND":           peerSSHCommand,
		"XDG_CONFIG_HOME":           "/operator/xdg",
		"CLAUDE_CODE_OAUTH_TOKEN":   "harness-CLAUDE_CODE_OAUTH_TOKEN",
		"ANTHROPIC_AUTH_TOKEN":      "harness-ANTHROPIC_AUTH_TOKEN",
	}
	t.Run("claude arm", func(t *testing.T) {
		out, stripped := c.peerWindowEnv(c.peerShellEnv(shell))
		got := map[string]string{}
		for _, kv := range out {
			k, v, _ := strings.Cut(kv, "=")
			got[k] = v
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %q, want %q", k, got[k], v)
			}
		}
		for _, k := range append(append([]string(nil), identity...), gitNames...) {
			if v, ok := got[k]; ok && v != want[k] {
				t.Errorf("%s survived the composition with %q", k, v)
			}
		}
		if _, ok := got["CELLCTL_GH_AMBIENT"]; ok {
			t.Error("CELLCTL_GH_AMBIENT is set")
		}
		if p := strings.SplitN(got["PATH"], string(filepath.ListSeparator), 2)[0]; p != filepath.Join(d, "shim-git") {
			t.Errorf("PATH head is %q, want the cell git wrapper dir", p)
		}
		if !sort.StringsAreSorted(stripped) || !anyContains(stripped, "GH_TOKEN") || anyContains(stripped, "CLAUDE_CODE_OAUTH_TOKEN") {
			t.Errorf("stripped list: %v", stripped)
		}
	})
	t.Run("codex arm", func(t *testing.T) {
		values, err := c.codexCommandEnvironment(shell)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"ASSAY_CONFIG_HOME", "GH_CONFIG_DIR", deskkit.EnvCellIdentityHome, "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "NETRC", "GIT_SSH_COMMAND"} {
			if values[k] != want[k] {
				t.Errorf("codex %s = %q, want %q", k, values[k], want[k])
			}
		}
		if _, ok := values[operatorConfigKey]; ok {
			t.Errorf("codex arm records the operator config context")
		}
		if _, ok := values["CELLCTL_GH_AMBIENT"]; ok {
			t.Error("codex arm sets CELLCTL_GH_AMBIENT")
		}
		if !strings.HasPrefix(values["PATH"], filepath.Join(d, "shim-git")+string(filepath.ListSeparator)) {
			t.Errorf("codex PATH head: %q", values["PATH"])
		}
	})
	t.Run("peer shim never reads the operator gh login", func(t *testing.T) {
		body := shimBody(c, "/gh-wrap", "/bin/deskpr")
		if strings.Contains(body, "CELLCTL_GH_AMBIENT=1") || strings.Contains(body, "GH_CONFIG_DIR") || !strings.Contains(body, "-u CELLCTL_GH_AMBIENT") {
			t.Errorf("peer shim:\n%s", body)
		}
	})
	t.Run("house window unchanged", func(t *testing.T) {
		h := *c
		h.Kind = "house"
		values, err := h.codexCommandEnvironment(shell)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{deskkit.EnvCellIdentityHome, "GIT_CONFIG_GLOBAL", "NETRC", "GIT_SSH_COMMAND"} {
			if _, ok := values[k]; ok {
				t.Errorf("house codex arm sets %s", k)
			}
		}
		if strings.Contains(values["PATH"], "shim-git") {
			t.Error("house PATH carries the peer git wrapper")
		}
		if h.identityShown() != "" {
			t.Error("house launch line gains an identity field")
		}
		if shimBody(&h, "/gh-wrap", "/bin/deskpr") == shimBody(c, "/gh-wrap", "/bin/deskpr") {
			t.Error("house and peer shims are identical")
		}
	})
}

// run runs the BUILT cellctl in the fixture's world: the operator's HOME and config home, the
// fixture desk-tools, and stub harness and cockpit binaries first on PATH.
func (w *peerWorld) run(t *testing.T, extraEnv []string, args ...string) runResult {
	t.Helper()
	stubs := filepath.Join(w.tmp, "stubs")
	must(t, os.MkdirAll(stubs, 0o755))
	for _, name := range []string{"codex", "tmux", "claude"} {
		must(t, os.WriteFile(filepath.Join(stubs, name), []byte("#!/bin/sh\ncase \"$1\" in --version) echo '2.1.278 (stub)';; esac\nexit 0\n"), 0o755))
	}
	cmd := exec.Command(cellctlBinary(t), args...)
	cmd.Env = append([]string{
		"CELLS_ROOT=" + w.cells,
		"HOME=" + w.opHome,
		"ASSAY_CONFIG_HOME=" + w.opCfg,
		"DESK_TOOLS_BIN=" + w.bin,
		"PATH=" + stubs + ":" + os.Getenv("PATH"),
		"KUBECONFIG=/dev/null",
		"TMPDIR=" + os.TempDir(),
	}, extraEnv...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running cellctl %v: %v", args, err)
		}
		code = ee.ExitCode()
	}
	return runResult{out.String(), errb.String(), code}
}

// regression: #5877
func TestOwnIdentityHouseParity(t *testing.T) {
	w := newPeerWorld(t)
	w.complete(t, "p")
	c := loadCell("p")
	if !c.houseMechanics() || !houseMechanicsKind("peer") || houseMechanicsKind("scrubbed") {
		t.Fatal("peer does not take the house mechanics branch")
	}
	r := w.run(t, []string{"DRY_RUN=1"}, "desk", "p", "worker-desk")
	if r.code != 0 {
		t.Fatalf("desk dry-run: %+v", r)
	}
	if !strings.Contains(r.stdout, "kind=peer identity=cell (home/.config/assay)") {
		t.Errorf("dry-run line lacks kind=peer identity=cell:\n%s", r.stdout)
	}
	r = w.run(t, []string{"DRY_RUN=1"}, "up", "p", "--cockpit", "tmux", "--no-attach")
	if r.code != 0 {
		t.Fatalf("up dry-run: %+v", r)
	}
	for _, role := range knownRoles {
		if !strings.Contains(r.stdout, "[dry-run] "+role+":") {
			t.Errorf("up does not open %s:\n%s", role, r.stdout)
		}
	}
}

// regression: #5877
func TestOwnIdentityUpRefusesBrokenCustody(t *testing.T) {
	plants := []struct {
		name, row string
		plant     func(t *testing.T, w *peerWorld, d string) (restore func())
	}{
		{"role key linked into the operator config home", "role key resolves", func(t *testing.T, w *peerWorld, d string) func() {
			k := filepath.Join(d, "home", ".config", "assay", "worker-app.pem")
			saved, err := os.ReadFile(k)
			must(t, err)
			must(t, os.Remove(k))
			must(t, os.Symlink(filepath.Join(w.opCfg, "worker-app.pem"), k))
			return func() { must(t, os.Remove(k)); must(t, os.WriteFile(k, saved, 0o600)) }
		}},
		{".gitconfig linked to the operator's", ".gitconfig is a regular file", func(t *testing.T, w *peerWorld, d string) func() {
			gc := filepath.Join(d, "home", ".gitconfig")
			saved, err := os.ReadFile(gc)
			must(t, err)
			must(t, os.Remove(gc))
			must(t, os.Symlink(filepath.Join(w.opHome, ".gitconfig"), gc))
			return func() { must(t, os.Remove(gc)); must(t, os.WriteFile(gc, saved, 0o600)) }
		}},
	}
	for _, p := range plants {
		t.Run(p.name, func(t *testing.T) {
			w := newPeerWorld(t)
			d := w.complete(t, "p")
			check := w.run(t, nil, "check", "p")
			if strings.Contains(check.stdout, "MISS  peer") || strings.Contains(check.stdout, "MISS  role key") {
				t.Fatalf("fixture fails custody before the plant:\n%s", check.stdout)
			}
			restore := p.plant(t, w, d)
			for _, args := range [][]string{{"desk", "p", "worker-desk"}, {"up", "p", "--cockpit", "tmux", "--no-attach"}} {
				r := w.run(t, []string{"DRY_RUN=1"}, args...)
				if r.code == 0 || !strings.Contains(r.stderr, "fails its custody rows") || !strings.Contains(r.stderr, p.row) {
					t.Errorf("%v with a planted link: %+v", args, r)
				}
				if strings.Contains(r.stdout, "[dry-run]") || strings.Contains(r.stdout, "[launch]") {
					t.Errorf("%v printed a launch line:\n%s", args, r.stdout)
				}
			}
			restore()
			for _, args := range [][]string{{"desk", "p", "worker-desk"}, {"up", "p", "--cockpit", "tmux", "--no-attach"}} {
				if r := w.run(t, []string{"DRY_RUN=1"}, args...); r.code != 0 || !strings.Contains(r.stdout, "[dry-run]") {
					t.Errorf("%v after restoring: %+v", args, r)
				}
			}
		})
	}
}

// setKind rewrites the CELL_KIND line of a fixture cell.env (plus extra lines), as a cell of
// that kind would carry it.
func setKind(t *testing.T, d, kind string, extra ...string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(d, "cell.env"))
	must(t, err)
	body := strings.Replace(string(raw), "\nCELL_KIND=peer\n", "\nCELL_KIND="+kind+"\n", 1)
	for _, l := range extra {
		body += l + "\n"
	}
	must(t, os.WriteFile(filepath.Join(d, "cell.env"), []byte(body), 0o600))
}

func dirListing(t *testing.T, d string) string {
	t.Helper()
	ents, err := os.ReadDir(d)
	must(t, err)
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	return strings.Join(names, " ")
}

// regression: #5877
func TestOwnIdentityKindChange(t *testing.T) {
	refuse := func(t *testing.T, w *peerWorld, d, kind string, wants ...string) {
		t.Helper()
		before, err := os.ReadFile(filepath.Join(d, "cell.env"))
		must(t, err)
		listing := dirListing(t, d)
		r := w.run(t, nil, "set", "p", "CELL_KIND="+kind)
		if r.code == 0 {
			t.Fatalf("set CELL_KIND=%s succeeded: %+v", kind, r)
		}
		for _, want := range append(wants, "nothing written") {
			if !strings.Contains(r.stderr, want) {
				t.Errorf("refusal lacks %q: %s", want, r.stderr)
			}
		}
		after, err := os.ReadFile(filepath.Join(d, "cell.env"))
		must(t, err)
		if string(after) != string(before) || dirListing(t, d) != listing {
			t.Errorf("a refusal wrote: cell.env changed=%v, listing %q -> %q", string(after) != string(before), listing, dirListing(t, d))
		}
	}
	accept := func(t *testing.T, w *peerWorld, d string) {
		t.Helper()
		if r := w.run(t, nil, "set", "p", "CELL_KIND=peer"); r.code != 0 {
			t.Fatalf("set CELL_KIND=peer refused: %+v", r)
		}
		raw, err := os.ReadFile(filepath.Join(d, "cell.env"))
		must(t, err)
		if !strings.Contains(string(raw), "\nCELL_KIND=peer\n") {
			t.Errorf("cell.env after the change:\n%s", raw)
		}
	}
	t.Run("from k8s with passing custody", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		setKind(t, d, "k8s")
		accept(t, w, d)
	})
	t.Run("from scrubbed with passing custody", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		setKind(t, d, "scrubbed", "CELL_REPO_SLUG=example-org/example-repo")
		accept(t, w, d)
	})
	t.Run("from k8s as its scaffold leaves it", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		setKind(t, d, "k8s")
		gc := filepath.Join(d, "home", ".gitconfig")
		must(t, os.Remove(gc))
		must(t, os.Symlink(filepath.Join(w.opHome, ".gitconfig"), gc))
		k := filepath.Join(d, "home", ".config", "assay", "worker-app.pem")
		must(t, os.Remove(k))
		must(t, os.Symlink(filepath.Join(w.opCfg, "worker-app.pem"), k))
		refuse(t, w, d, "peer", ".gitconfig is a regular file", "role key resolves to a regular 0600 file inside the cell: "+k)
	})
	t.Run("from house", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		setKind(t, d, "house")
		refuse(t, w, d, "peer", "scaffold a new peer cell")
	})
	t.Run("from peer to house", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		refuse(t, w, d, "house", "does not become a house cell")
	})
	t.Run("from container", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		setKind(t, d, "container")
		refuse(t, w, d, "peer", "reachable only from k8s or scrubbed, not container")
	})
	t.Run("to peer without CELL_ROOTS", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		setKind(t, d, "k8s")
		raw, err := os.ReadFile(filepath.Join(d, "cell.env"))
		must(t, err)
		var kept []string
		for _, l := range strings.Split(string(raw), "\n") {
			if !strings.HasPrefix(l, "CELL_ROOTS=") {
				kept = append(kept, l)
			}
		}
		must(t, os.WriteFile(filepath.Join(d, "cell.env"), []byte(strings.Join(kept, "\n")), 0o600))
		refuse(t, w, d, "peer", "CELL_KIND=peer needs CELL_ROOTS")
	})
	// No kind change leads out of peer.
	for _, to := range []string{"k8s", "scrubbed", "container"} {
		t.Run("from peer to "+to, func(t *testing.T) {
			w := newPeerWorld(t)
			d := w.complete(t, "p")
			refuse(t, w, d, to, "no kind change leads out of peer")
		})
	}
}

// regression: #5877
func TestPeerKindOverrideRefused(t *testing.T) {
	w := newPeerWorld(t)
	d := w.complete(t, "p")
	for _, kind := range []string{"house", "k8s"} {
		for _, args := range [][]string{{"desk", "p", "worker-desk", "--kind", kind}, {"up", "p", "--cockpit", "tmux", "--no-attach", "--kind", kind}} {
			r := w.run(t, []string{"DRY_RUN=1"}, args...)
			if r.code == 0 || !strings.Contains(r.stderr, "is a peer cell (CELL_KIND=peer); a per-run --kind "+kind+" is never applied") {
				t.Errorf("%v on a peer cell: %+v", args, r)
			}
			if strings.Contains(r.stdout, "[dry-run]") || strings.Contains(r.stdout, "[launch]") {
				t.Errorf("%v printed a launch line:\n%s", args, r.stdout)
			}
		}
	}
	if ents, err := os.ReadDir(filepath.Join(d, "shim")); err == nil {
		for _, en := range ents {
			b, rerr := os.ReadFile(filepath.Join(d, "shim", en.Name()))
			if rerr == nil && strings.Contains(string(b), "CELLCTL_GH_AMBIENT=") {
				t.Errorf("house-form shim written: %s", en.Name())
			}
		}
	}
	// The peer override itself, and no override, still launch.
	for _, args := range [][]string{{"desk", "p", "worker-desk", "--kind", "peer"}, {"desk", "p", "worker-desk"}} {
		if r := w.run(t, []string{"DRY_RUN=1"}, args...); r.code != 0 || !strings.Contains(r.stdout, "[dry-run]") {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

// regression: #5877
func TestPeerShimFormRow(t *testing.T) {
	w := newPeerWorld(t)
	d := w.complete(t, "p")
	c := loadCell("p")
	const row = "desk-verb shims are the peer form"
	if anyContains(misses(c.peerCustodyRows(nil)), row) {
		t.Fatal("an empty shim dir fails the shim row")
	}
	verb := filepath.Join(w.bin, "deskpr")
	shim := filepath.Join(d, "shim", "deskpr")
	must(t, os.WriteFile(shim, []byte(shimBody(c, filepath.Join(d, "shim-gh"), verb)), 0o755))
	if anyContains(misses(c.peerCustodyRows(nil)), row) {
		t.Fatal("a peer-form shim fails the shim row")
	}
	h := *c
	h.Kind = "house"
	must(t, os.WriteFile(shim, []byte(shimBody(&h, filepath.Join(d, "shim-gh"), verb)), 0o755))
	if !anyContains(misses(c.peerCustodyRows(nil)), row+": "+filepath.Join(d, "shim")) {
		t.Fatalf("a house-form shim passes the shim row: %v", misses(c.peerCustodyRows(nil)))
	}
	r := w.run(t, []string{"DRY_RUN=1"}, "desk", "p", "worker-desk")
	if r.code == 0 || !strings.Contains(r.stderr, row) {
		t.Errorf("desk with a house-form shim on disk: %+v", r)
	}
	if r := w.run(t, nil, "check", "p"); !strings.Contains(r.stdout, "MISS") || !strings.Contains(r.stdout, row) {
		t.Errorf("check with a house-form shim on disk:\n%s", r.stdout)
	}
}

// regression: #5877
func TestPeerShimLinkFormRow(t *testing.T) {
	w := newPeerWorld(t)
	d := w.complete(t, "p")
	c := loadCell("p")
	const row = "desk-verb shims are the peer form"
	verb := filepath.Join(w.bin, "deskpr")
	h := *c
	h.Kind = "house"
	// A link in the shim dir to a house-form shim, inside or outside the cell, is read through.
	for _, target := range []string{filepath.Join(d, "bin", "deskpr"), filepath.Join(w.tmp, "house-shim")} {
		must(t, os.MkdirAll(filepath.Dir(target), 0o755))
		must(t, os.WriteFile(target, []byte(shimBody(&h, filepath.Join(d, "shim-gh"), verb)), 0o755))
		link := filepath.Join(d, "shim", "deskpr")
		_ = os.Remove(link)
		must(t, os.Symlink(target, link))
		if !anyContains(misses(c.peerCustodyRows(nil)), row+": "+filepath.Join(d, "shim")) {
			t.Errorf("a link to a house-form shim (%s) passes the shim row", target)
		}
		must(t, os.WriteFile(target, []byte(shimBody(c, filepath.Join(d, "shim-gh"), verb)), 0o755))
		if anyContains(misses(c.peerCustodyRows(nil)), row) {
			t.Errorf("a link to a peer-form shim (%s) fails the shim row", target)
		}
	}
	// A link to a plain binary (no shim marker) is not a shim.
	must(t, os.Remove(filepath.Join(d, "shim", "deskpr")))
	must(t, os.Symlink(verb, filepath.Join(d, "shim", "deskpr")))
	if anyContains(misses(c.peerCustodyRows(nil)), row) {
		t.Error("a link to a plain desk-tools binary fails the shim row")
	}
}

// regression: #5877
func TestPeerRepoGitConfigRow(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	const row = "holds no credential"
	const secret = "fixture-value-never-printed"
	git := func(t *testing.T, repo string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	t.Run("clean repository and ssh remote pass", func(t *testing.T) {
		w := newPeerWorld(t)
		w.complete(t, "p")
		git(t, w.repo, "remote", "add", "origin", "git@github.com:example-org/example-repo.git")
		git(t, w.repo, "config", "credential.helper", "")
		if m := misses(loadCell("p").peerCustodyRows(nil)); len(m) > 0 {
			t.Fatalf("clean repository config misses:\n%s", strings.Join(m, "\n"))
		}
	})
	cases := []struct {
		name string
		args [][]string
	}{
		{"local helper", [][]string{{"config", "credential.helper", "store"}}},
		{"url-scoped helper", [][]string{{"config", "credential.https://example.invalid.helper", "!echo " + secret}}},
		{"extraheader", [][]string{{"config", "http.extraheader", "Authorization: Bearer " + secret}}},
		{"url-scoped extraheader", [][]string{{"config", "http.https://example.invalid/.extraheader", "Authorization: Bearer " + secret}}},
		{"remote userinfo", [][]string{{"remote", "add", "origin", "https://x-access-token:" + secret + "@example.invalid/o/r.git"}}},
		{"pushurl userinfo", [][]string{{"remote", "add", "origin", "https://example.invalid/o/r.git"}, {"config", "remote.origin.pushurl", "https://" + secret + "@example.invalid/o/r.git"}}},
		{"insteadof userinfo", [][]string{{"config", "url.https://u:" + secret + "@example.invalid/.insteadof", "https://example.invalid/"}}},
		{"worktree helper", [][]string{{"config", "extensions.worktreeConfig", "true"}, {"config", "--worktree", "credential.helper", "store"}}},
	}
	for _, tc := range cases {
		for _, where := range []string{"repo", "root"} {
			t.Run(tc.name+" in "+where, func(t *testing.T) {
				w := newPeerWorld(t)
				d := w.complete(t, "p")
				target := w.repo
				if where == "root" {
					target = filepath.Join(w.tmp, "root2")
					must(t, os.MkdirAll(filepath.Join(target, "docs", "streams"), 0o700))
					gitInit(t, target)
					appendCellEnv(t, d, "CELL_ROOTS=example-org/example-repo="+w.repo+",example-org/second="+target)
				}
				for _, a := range tc.args {
					git(t, target, a...)
				}
				rows := loadCell("p").peerCustodyRows(nil)
				m := misses(rows)
				if !anyContains(m, row) || !anyContains(m, target) {
					t.Fatalf("no MISS naming %s; misses:\n%s", target, strings.Join(m, "\n"))
				}
				for _, r := range rows {
					if strings.Contains(r.text, secret) {
						t.Errorf("row prints the value: %q", r.text)
					}
				}
			})
		}
	}
	t.Run("unreadable repository config fails closed", func(t *testing.T) {
		w := newPeerWorld(t)
		w.complete(t, "p")
		must(t, os.WriteFile(filepath.Join(w.repo, ".git", "config"), []byte("[core\n"), 0o600))
		if m := misses(loadCell("p").peerCustodyRows(nil)); !anyContains(m, w.repo) {
			t.Fatalf("a broken repository config passes: %v", m)
		}
	})
}

// regression: #5877
func TestOwnIdentityDeskdCustody(t *testing.T) {
	enter := func(c *Cell) (restore func(), code int) {
		defer func() {
			if r := recover(); r != nil {
				ec, ok := r.(exitCode)
				if !ok {
					panic(r)
				}
				code = ec.code
			}
		}()
		return c.enterDeskCustody(), 0
	}
	// mints records each role-token mint and the custody it saw; a refusal must leave it empty.
	var mints []string
	minter := func(c *Cell) func() {
		mints = nil
		tok := filepath.Join(t.TempDir(), "fixture-mint")
		must(t, os.WriteFile(tok, []byte("fixture-mint-value"), 0o600))
		return deskkit.SetRoleTokenMinter(func(role, owner string) (string, string, error) {
			mints = append(mints, os.Getenv("HOME")+"|"+os.Getenv("ASSAY_CONFIG_HOME")+"|"+os.Getenv(deskkit.EnvCellIdentityHome))
			return tok, "", nil
		})
	}
	t.Cleanup(deskkit.ReloadConfig)
	t.Run("passing peer cell mints as the cell", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		appendCellEnv(t, d, "ORGS=example-org")
		appendCellEnv(t, d, "CELL_REPO_SLUG=example-org/example-repo")
		roster := filepath.Join(d, "home", ".config", "assay", "roster.env")
		rb, err := os.ReadFile(roster)
		must(t, err)
		must(t, os.WriteFile(roster, append(rb, []byte("ASSAY_REPO_FORGES=example-org/example-repo=github\n")...), 0o600))
		c := loadCell("p")
		defer minter(c)()
		restore, code := enter(c)
		if code == 0 {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("deskdMintGitHub died in a passing peer cell: %v", r)
					}
				}()
				c.deskdMintGitHub()
			}()
			want := c.Home + "|" + c.Config + "|" + c.Config
			if len(mints) != 1 || mints[0] != want {
				t.Errorf("mints %q, want one under %q", mints, want)
			}
			restore()
		} else {
			t.Fatalf("enterDeskCustody refused a passing peer cell: %d", code)
		}
	})
	t.Run("passing peer cell", func(t *testing.T) {
		w := newPeerWorld(t)
		w.complete(t, "p")
		c := loadCell("p")
		t.Setenv("SSH_AUTH_SOCK", "/op/agent")
		restore, code := enter(c)
		if code != 0 {
			t.Fatalf("enterDeskCustody refused a passing peer cell: %d", code)
		}
		got := map[string]string{"HOME": os.Getenv("HOME"), "ASSAY_CONFIG_HOME": os.Getenv("ASSAY_CONFIG_HOME"), deskkit.EnvCellIdentityHome: os.Getenv(deskkit.EnvCellIdentityHome)}
		_, agentHeld := os.LookupEnv("SSH_AUTH_SOCK")
		restore()
		if agentHeld || os.Getenv("SSH_AUTH_SOCK") != "/op/agent" {
			t.Errorf("deskd custody: SSH_AUTH_SOCK held in custody=%v, restored=%q", agentHeld, os.Getenv("SSH_AUTH_SOCK"))
		}
		want := map[string]string{"HOME": c.Home, "ASSAY_CONFIG_HOME": c.Config, deskkit.EnvCellIdentityHome: c.Config}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("in custody %s = %q, want %q", k, got[k], v)
			}
		}
		if _, set := os.LookupEnv(deskkit.EnvCellIdentityHome); set || os.Getenv("HOME") != w.opHome {
			t.Error("restore left the custody environment behind")
		}
	})
	t.Run("config home linked into the operator's refuses and restores", func(t *testing.T) {
		w := newPeerWorld(t)
		d := w.complete(t, "p")
		c := loadCell("p")
		cfg := filepath.Join(d, "home", ".config", "assay")
		must(t, os.RemoveAll(cfg))
		must(t, os.Symlink(w.opCfg, cfg))
		defer minter(c)()
		var code int
		stderr := captureStderr(t, func() { _, code = enter(c) })
		if len(mints) != 0 {
			t.Errorf("a refused custody minted: %q", mints)
		}
		if code == 0 || !strings.Contains(stderr, "refused: cell identity home") {
			t.Fatalf("enterDeskCustody did not refuse: code %d stderr %s", code, stderr)
		}
		if _, set := os.LookupEnv(deskkit.EnvCellIdentityHome); set || os.Getenv("HOME") != w.opHome || os.Getenv("ASSAY_CONFIG_HOME") != w.opCfg {
			t.Error("the refusal left the custody environment behind")
		}
	})
	t.Run("house custody unchanged", func(t *testing.T) {
		w := newPeerWorld(t)
		w.complete(t, "p")
		c := loadCell("p")
		c.Kind = "house"
		restore, code := enter(c)
		marker, set := os.LookupEnv(deskkit.EnvCellIdentityHome)
		if code == 0 {
			restore()
		}
		if code != 0 || set {
			t.Errorf("house custody: code %d marker %q", code, marker)
		}
	})
}

// TestOwnIdentityResolvesToCellApp is verify row 6 as restated by the ruling on #5877. A role
// mint made inside the composed window runs under the cell's own custody (its HOME, config home
// and identity marker), never the operator's, whose config home holds a different App. The mint
// is a fake that records the custody each call ran under, the same approach as row 14; no seam
// is added to deskkit.GitHubAPIBase.
//
// regression: #5877
func TestOwnIdentityResolvesToCellApp(t *testing.T) {
	w := newPeerWorld(t)
	d := w.complete(t, "p")
	appendCellEnv(t, d, "ORGS=example-org")
	appendCellEnv(t, d, "CELL_REPO_SLUG=example-org/example-repo")
	roster := filepath.Join(d, "home", ".config", "assay", "roster.env")
	rb, err := os.ReadFile(roster)
	must(t, err)
	must(t, os.WriteFile(roster, append(rb, []byte("ASSAY_REPO_FORGES=example-org/example-repo=github\n")...), 0o600))
	c := loadCell("p")
	t.Cleanup(deskkit.ReloadConfig)
	if c.Config == w.opCfg || c.Home == w.opHome {
		t.Fatalf("fixture error: the cell and the operator share custody (cell %s|%s, operator %s|%s)", c.Home, c.Config, w.opHome, w.opCfg)
	}

	var mints []string
	fixture := filepath.Join(t.TempDir(), "fixture-mint")
	must(t, os.WriteFile(fixture, []byte("fixture-mint-value"), 0o600))
	defer deskkit.SetRoleTokenMinter(func(role, owner string) (string, string, error) {
		mints = append(mints, os.Getenv("HOME")+"|"+os.Getenv("ASSAY_CONFIG_HOME")+"|"+os.Getenv(deskkit.EnvCellIdentityHome))
		return fixture, "", nil
	})()
	// The per-process memo is keyed on (role, owner), so each mint below uses its own owner and
	// reaches the fake instead of a memo hit.
	mint := func(t *testing.T, owner string) {
		t.Helper()
		if _, _, err := deskkit.RoleTokenForRepo("desk", owner+"/example-repo"); err != nil {
			t.Fatalf("role mint: %v", err)
		}
	}
	cell := c.Home + "|" + c.Config + "|" + c.Config
	operator := w.opHome + "|" + w.opCfg + "|"

	t.Run("a mint in the window runs as the cell", func(t *testing.T) {
		mints = nil
		restore := c.enterDeskCustody()
		mint(t, "in-window-org")
		restore()
		if len(mints) != 1 || mints[0] != cell {
			t.Errorf("mints %q, want exactly one under the cell's custody %q", mints, cell)
		}
		for _, m := range mints {
			if strings.Contains(m, w.opCfg) || strings.Contains(m, w.opHome) {
				t.Errorf("a mint saw the operator's custody: %q", m)
			}
		}
	})
	t.Run("the same mint outside the window runs as the operator", func(t *testing.T) {
		// The failure the test must be able to see: a mint run under the wrong custody records
		// the operator's, which is not the cell's.
		mints = nil
		mint(t, "outside-org")
		if len(mints) != 1 || mints[0] != operator {
			t.Fatalf("mints %q, want one under the operator's custody %q", mints, operator)
		}
		if mints[0] == cell {
			t.Error("the operator's custody is indistinguishable from the cell's, so the check proves nothing")
		}
	})
	t.Run("restore returns custody to the operator", func(t *testing.T) {
		mints = nil
		restore := c.enterDeskCustody()
		restore()
		mint(t, "after-restore-org")
		if len(mints) != 1 || mints[0] != operator {
			t.Errorf("after restore, mints %q, want one under the operator's custody %q", mints, operator)
		}
	})
}

// regression: #5877, #9157, #10725
func TestOwnIdentityRawGitNoOperatorCredential(t *testing.T) {
	w := newPeerWorld(t)
	w.complete(t, "p")
	c := loadCell("p")
	must(t, c.writePeerGitWrapper())

	// The operator fixture's credential surfaces, each naming the same fixture helper.
	marker := filepath.Join(w.tmp, "helper-ran")
	helper := filepath.Join(w.tmp, "op-helper")
	must(t, os.WriteFile(helper, []byte("#!/bin/sh\ntouch '"+marker+"'\necho username=operator\necho password=operator-secret\n"), 0o755))
	helperCfg := "[credential]\n\thelper = " + helper + "\n"
	must(t, os.WriteFile(filepath.Join(w.opHome, ".gitconfig"), []byte(helperCfg), 0o600))
	xdg := filepath.Join(w.opHome, "xdg")
	must(t, os.MkdirAll(filepath.Join(xdg, "git"), 0o700))
	must(t, os.WriteFile(filepath.Join(xdg, "git", "config"), []byte(helperCfg), 0o600))
	system := filepath.Join(w.tmp, "system-gitconfig")
	must(t, os.WriteFile(system, []byte(helperCfg), 0o600))
	must(t, os.WriteFile(filepath.Join(w.opHome, ".netrc"), []byte("machine 127.0.0.1 login operator password operator-secret\n"), 0o600))
	shell := append([]string(nil), os.Environ()...)
	for k, v := range map[string]string{
		"HOME": w.opHome, "XDG_CONFIG_HOME": xdg, "GIT_CONFIG_SYSTEM": system, "SSH_AUTH_SOCK": filepath.Join(w.tmp, "agent.sock"),
		"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "credential.helper", "GIT_CONFIG_VALUE_0": helper,
	} {
		shell = envSet(shell, k, v)
	}
	window, _ := c.peerWindowEnv(c.peerShellEnv(shell))
	outside := filepath.Join(w.tmp, "outside")
	must(t, os.MkdirAll(outside, 0o700))
	run := func(env []string, stdin string, name string, args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env, cmd.Dir = env, outside
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return string(out), code
	}
	git := filepath.Join(c.peerGitWrapDir(), "git")
	if lookupEnv(window, "PATH") == "" || !strings.HasPrefix(lookupEnv(window, "PATH"), c.peerGitWrapDir()) {
		t.Fatalf("window PATH does not start with the wrapper dir")
	}

	fill := "protocol=https\nhost=example.invalid\n\n"
	t.Run("credential fill", func(t *testing.T) {
		for _, env := range [][]string{window, envSet(window, "GIT_CONFIG_SYSTEM", system)} {
			out, _ := run(env, fill, git, "credential", "fill")
			if strings.Contains(out, "operator-secret") {
				t.Errorf("credential fill returned the operator password:\n%s", out)
			}
			if exists(marker) {
				t.Fatal("the operator's credential helper ran")
			}
		}
		// Control: the same fill under the operator fixture's shell does run the helper.
		ctl, _ := run(envSet(shell, "GIT_TERMINAL_PROMPT", "0"), fill, "git", "credential", "fill")
		if !strings.Contains(ctl, "operator-secret") {
			t.Errorf("control: the operator fixture's helper did not answer:\n%s", ctl)
		}
	})
	t.Run("effective config", func(t *testing.T) {
		out, code := run(window, "", git, "config", "--list", "--show-origin")
		if code != 0 && code != 1 {
			t.Fatalf("git config exit %d: %s", code, out)
		}
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			if line != "" && !strings.HasPrefix(line, "file:"+filepath.Join(c.Home, ".gitconfig")+"\t") {
				t.Errorf("window git config names %q", line)
			}
		}
	})
	t.Run("ssh agent and identity", func(t *testing.T) {
		if _, err := exec.LookPath("ssh-add"); err == nil {
			if out, code := run(window, "", "ssh-add", "-l"); code != 2 {
				t.Errorf("ssh-add -l exit %d (want 2, no agent): %s", code, out)
			}
		}
		if _, err := exec.LookPath("ssh"); err != nil {
			t.Skip("no ssh")
		}
		argv := append(sshAccountPrefix(t), "sh", "-c", `$GIT_SSH_COMMAND -G example.invalid`)
		out, code := run(window, "", argv[0], argv[1:]...)
		if code != 0 {
			t.Fatalf("ssh -G exit %d: %s", code, out)
		}
		if !strings.Contains(out, "identityagent none") {
			t.Errorf("ssh -G lacks identityagent none:\n%s", out)
		}
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "identityfile ") && l != "identityfile /dev/null" {
				t.Errorf("ssh -G names %q", l)
			}
		}
	})
	t.Run("netrc", func(t *testing.T) {
		var mu sync.Mutex
		var auths []string
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			mu.Lock()
			auths = append(auths, r.Header.Get("Authorization"))
			mu.Unlock()
			rw.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			rw.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()
		sent := func() bool {
			mu.Lock()
			defer mu.Unlock()
			for _, a := range auths {
				if a != "" {
					return true
				}
			}
			return false
		}
		_, _ = run(window, "", git, "ls-remote", srv.URL+"/repo.git")
		mu.Lock()
		n := len(auths)
		mu.Unlock()
		if n == 0 {
			t.Fatal("the window's git sent no request")
		}
		if sent() {
			t.Error("the window's git sent an Authorization header")
		}
		// Control: the operator fixture's HOME (with no helper) sends the netrc login.
		auths = nil
		ctl := envSet(envSet(envSet(shell, "GIT_TERMINAL_PROMPT", "0"), "GIT_CONFIG_NOSYSTEM", "1"), "GIT_CONFIG_GLOBAL", os.DevNull)
		ctl = envUnset(envUnset(envUnset(envUnset(ctl, "GIT_CONFIG_COUNT"), "GIT_CONFIG_KEY_0"), "GIT_CONFIG_VALUE_0"), "GIT_CONFIG_SYSTEM")
		_, _ = run(ctl, "", "git", "ls-remote", srv.URL+"/repo.git")
		if !sent() {
			t.Error("control: the operator fixture's netrc was not sent, so the assertion cannot fail")
		}
	})
}

// accountShim answers getpwuid for the running uid, and for no other, with a plain account.
const accountShim = `#include <pwd.h>
#include <stddef.h>
#include <unistd.h>
struct passwd *getpwuid(uid_t uid) {
	static struct passwd p = {.pw_name = "fixture", .pw_passwd = "x", .pw_gecos = "", .pw_dir = "/nonexistent", .pw_shell = "/bin/sh"};
	if (uid != getuid()) return NULL;
	p.pw_uid = uid;
	p.pw_gid = getgid();
	return &p;
}
`

// sshAccountPrefix returns the argv prefix under which `ssh -G` can resolve the running uid's
// account. OpenSSH exits 255 ("No user exists for uid N") before it evaluates any option when
// getpwuid finds no entry, which is the case in a runner container started with a bare
// numeric uid (#9157). That says nothing about the config under test, so the uid gets an
// account instead: a new user namespace mapping it to root, whose entry every image carries,
// or, where a namespace is refused as in the verify container (#10725), a preloaded getpwuid
// that knows the uid. The ssh options, environment and assertions are unchanged; -F /dev/null
// keeps any per-user file out of the evaluation. Where neither can be had, the subtest is
// skipped with that reason, never passed.
func sshAccountPrefix(t *testing.T) []string {
	t.Helper()
	uid := strconv.Itoa(os.Getuid())
	if _, err := user.LookupId(uid); err == nil {
		return nil
	}
	why := "could-not-run: uid " + uid + " has no passwd entry, so ssh -G cannot start (#9157)"
	if runtime.GOOS != "linux" {
		t.Skip(why + ", and only on Linux can the test give it one")
	}
	if exec.Command("unshare", "--user", "--map-root-user", "true").Run() == nil {
		return []string{"unshare", "--user", "--map-root-user"}
	}
	dir := t.TempDir()
	src, lib := filepath.Join(dir, "account.c"), filepath.Join(dir, "account.so")
	must(t, os.WriteFile(src, []byte(accountShim), 0o600))
	if out, err := exec.Command("cc", "-shared", "-fPIC", "-o", lib, src).CombinedOutput(); err != nil {
		t.Skipf("%s, a user namespace is refused here, and no account shim can be built: %v: %s", why, err, strings.TrimSpace(string(out)))
	}
	return []string{"env", "LD_PRELOAD=" + lib}
}

// regression: #5877
func TestOwnIdentityModelPolicyHook(t *testing.T) {
	f := newPolicyFixture(t, "2.1.278")
	f.prepareLocalLaunch(t)
	recordingClaude(t, f)
	s, _ := launchPolicyDesk(t, f, "pr-review-desk")
	command := s.Hooks["PreModelSwitch"][0].Hooks[0].Command

	other := filepath.Join(filepath.Dir(f.cellsRoot), "other-cell", "home", ".config", "assay")
	must(t, os.MkdirAll(other, 0o700))
	// A cell whose config home is a link out of it: the marker names a path inside that cell,
	// which resolves outside it.
	operatorCfg := filepath.Join(filepath.Dir(f.cellsRoot), "operator", ".config", "assay")
	must(t, os.MkdirAll(operatorCfg, 0o700))
	linked := filepath.Join(filepath.Dir(f.cellsRoot), "linked-cell", "home", ".config", "assay")
	must(t, os.MkdirAll(filepath.Dir(linked), 0o700))
	must(t, os.Symlink(operatorCfg, linked))
	own := filepath.Join(f.cellDir, "home", ".config", "assay")
	event := map[string]any{"hook_event_name": "PreModelSwitch", "to_model": "claude-opus-4-8[1m]"}
	cases := []struct {
		name   string
		marker string
		code   int
	}{
		{"own config home", own, 0},
		{"another cell's config home", other, wantBlock},
		{"a marker linking outside its cell", linked, wantBlock},
		{"empty marker", "", wantBlock},
	}
	run := func(t *testing.T, peer bool) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				code, stderr := runHookEnv(t, f, command, event, "HOME="+filepath.Dir(filepath.Dir(operatorCfg)), deskkit.EnvCellIdentityHome+"="+tc.marker)
				want := tc.code
				if !peer {
					want = 0 // a house cell's hook decisions do not read the marker
				}
				if code != want {
					t.Fatalf("hook exit %d, want %d: %s", code, want, stderr)
				}
				// cellctl echoes its effective config on stderr first on every run; the hook's
				// own block line is the one that must begin with the refusal.
				if want != 0 && !anyLinePrefix(stderr, "model-policy: refused: cell identity home") {
					t.Errorf("no stderr line begins with the marker refusal: %s", stderr)
				}
			})
		}
	}
	t.Run("house", func(t *testing.T) { run(t, false) })
	raw, err := os.ReadFile(filepath.Join(f.cellDir, "cell.env"))
	must(t, err)
	must(t, os.WriteFile(filepath.Join(f.cellDir, "cell.env"), []byte(strings.Replace(string(raw), "CELL_KIND=house", "CELL_KIND=peer", 1)), 0o600))
	t.Run("peer", func(t *testing.T) { run(t, true) })
}

func anyLinePrefix(s, prefix string) bool {
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}
