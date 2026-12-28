//go:build darwin || linux

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// repinWorld is a fixture cell whose reader `comms init` pinned to the 1.0.0 release of a stub
// Codex, installed the way Codex installs: one folder per release and a link on PATH.
type repinWorld struct {
	*cliWorld
	manifest string
	first    string // the 1.0.0 executable
}

// installCodex installs one stub release and points PATH's codex at it. The stub answers
// --version and the reader's initialize call, which is as far as an empty reader input goes.
func (w *repinWorld) installCodex(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(w.root, "releases", version, "codex")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	w.writeCodex(t, path, version)
	link := filepath.Join(w.binDir, "codex")
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	return path
}

func (w *repinWorld) writeCodex(t *testing.T, path, version string) {
	t.Helper()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'codex-cli " + version + "'; exit 0; fi\n" +
		"while read -r line; do echo '{\"id\":1,\"result\":{}}'; done\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func newRepinWorld(t *testing.T, initArgs ...string) *repinWorld {
	t.Helper()
	w := &repinWorld{cliWorld: newCLIWorld(t, "")}
	w.manifest = filepath.Join(w.cellDir, "comms", "comms.json")
	for _, name := range []string{"commsgw", "commsloop"} {
		if err := os.WriteFile(filepath.Join(w.deskToolsDir(), name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(w.cellDir, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.cellDir, ".codex", "auth.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.first = w.installCodex(t, "1.0.0")
	if len(initArgs) == 0 {
		initArgs = []string{"--model", "fixture-model"}
	}
	if r := w.init(t, nil, initArgs...); r.Code != 0 {
		t.Fatalf("comms init: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	// A held message stands in for the queue contents a re-pin must keep.
	if err := os.WriteFile(filepath.Join(w.cellDir, "comms", "queue", "held.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *repinWorld) init(t *testing.T, env []string, args ...string) cliRun {
	t.Helper()
	return w.run(t, env, append([]string{"comms", "example", "init"}, args...)...)
}

func (w *repinWorld) config(t *testing.T) (cfg deskCommsConfig, decider map[string]any) {
	t.Helper()
	b, err := os.ReadFile(w.manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(cfg.Decider, &decider); err != nil {
		t.Fatal(err)
	}
	return cfg, decider
}

// reader runs the stored reader command on empty input: exit 0 means it accepted its Codex.
func (w *repinWorld) reader(t *testing.T) cliRun {
	t.Helper()
	_, decider := w.config(t)
	var argv []string
	for _, word := range decider["cmd"].([]any) {
		argv = append(argv, word.(string))
	}
	return w.runBin(t, argv[0], nil, argv[1:]...)
}

// wantNoSettings fails when a refusal names a path or a stored setting.
func (w *repinWorld) wantNoSettings(t *testing.T, r cliRun) {
	t.Helper()
	var said []string
	for _, line := range strings.Split(r.Stderr, "\n") {
		// The roster echo every cellctl line prints names its own file; it is not the refusal.
		if !strings.HasPrefix(line, "assay-config:") {
			said = append(said, line)
		}
	}
	refusal := strings.Join(said, "\n")
	_, decider := w.config(t)
	for _, word := range decider["cmd"].([]any)[2:] {
		if s := word.(string); !strings.HasPrefix(s, "--") && s != "low" && strings.Contains(refusal, s) {
			t.Errorf("the refusal shows the stored value %q:\n%s", s, refusal)
		}
	}
	if strings.Contains(refusal, w.root) {
		t.Errorf("the refusal shows a path:\n%s", refusal)
	}
}

// regression: #9620
func TestCommsRepinRestoresReader(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		upgrade      func(t *testing.T, w *repinWorld)
	}{
		{"changed", "hash changed", func(t *testing.T, w *repinWorld) { w.writeCodex(t, w.first, "2.0.0") }},
		{"missing", "is missing", func(t *testing.T, w *repinWorld) {
			w.installCodex(t, "2.0.0")
			if err := os.Remove(w.first); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newRepinWorld(t)
			if r := w.reader(t); r.Code != 0 {
				t.Fatalf("fresh reader: exit %d\n%s", r.Code, r.Stderr)
			}
			oldCfg, oldDecider := w.config(t)
			tc.upgrade(t, w)
			before := snapshotTree(t, w.cellDir)

			r := w.reader(t)
			if r.Code != 6 || !strings.Contains(r.Stderr, tc.reason) || !strings.Contains(r.Stderr, "--repin-reader") {
				t.Errorf("reader after the upgrade: exit %d, want 6 naming %q and the re-pin\n%s", r.Code, tc.reason, r.Stderr)
			}
			w.wantNoSettings(t, r)
			r = w.init(t, nil)
			if r.Code != 3 || !strings.Contains(r.Stderr, tc.reason) || !strings.Contains(r.Stderr, "--repin-reader") || strings.Contains(r.Stdout, "valid") {
				t.Errorf("init after the upgrade: exit %d, want 3 naming %q and the re-pin\n%s%s", r.Code, tc.reason, r.Stdout, r.Stderr)
			}
			w.wantNoSettings(t, r)
			dry := w.init(t, []string{"DRY_RUN=1"}, "--repin-reader")
			if dry.Code != 0 || !strings.Contains(dry.Stdout, "2.0.0") {
				t.Errorf("dry re-pin: exit %d\n%s%s", dry.Code, dry.Stdout, dry.Stderr)
			}
			if after := snapshotTree(t, w.cellDir); after != before {
				t.Fatalf("a refusal or a dry run changed the cell:\nbefore:\n%s\nafter:\n%s", before, after)
			}

			r = w.init(t, nil, "--repin-reader")
			if r.Code != 0 {
				t.Fatalf("re-pin: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
			}
			newCfg, newDecider := w.config(t)
			oldCmd, newCmd := oldDecider["cmd"].([]any), newDecider["cmd"].([]any)
			for _, want := range []string{"1.0.0", "2.0.0", oldCmd[5].(string), newCmd[5].(string)} {
				if !strings.Contains(r.Stdout, want) {
					t.Errorf("the re-pin does not show %q:\n%s", want, r.Stdout)
				}
			}
			if oldCmd[5] == newCmd[5] || !strings.HasSuffix(newDecider["pin"].(string), "codex-cli 2.0.0") {
				t.Errorf("the re-pin kept the old hash or version: %v", newDecider)
			}
			// Only the executable, its hash and the version pin may differ.
			newCmd[3], newCmd[5], newDecider["pin"] = oldCmd[3], oldCmd[5], oldDecider["pin"]
			if !reflect.DeepEqual(oldDecider, newDecider) {
				t.Errorf("the re-pin changed other reader settings:\n%v\n%v", oldDecider, newDecider)
			}
			oldCfg.Decider, newCfg.Decider = nil, nil
			if !reflect.DeepEqual(oldCfg, newCfg) {
				t.Errorf("the re-pin changed the manifest outside the reader:\n%+v\n%+v", oldCfg, newCfg)
			}
			if got, want := w.withoutManifest(t), stripManifest(before, w.manifest); got != want {
				t.Errorf("the re-pin changed another file:\nbefore:\n%s\nafter:\n%s", want, got)
			}
			if fi, err := os.Stat(w.manifest); err != nil || fi.Mode().Perm() != 0o600 {
				t.Errorf("manifest custody after the re-pin: %v %v", fi, err)
			}
			if r := w.reader(t); r.Code != 0 {
				t.Errorf("reader after the re-pin: exit %d\n%s", r.Code, r.Stderr)
			}
			if r := w.init(t, nil); r.Code != 0 || !strings.Contains(r.Stdout, "existing configuration valid") {
				t.Errorf("init after the re-pin: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
			}
		})
	}
}

// TestCommsRepinOnlyExplicit: with a changed Codex, no other comms line writes the manifest, and
// the option is refused wherever it could not mean what it says.
//
// regression: #9620
func TestCommsRepinOnlyExplicit(t *testing.T) {
	w := newRepinWorld(t)
	w.writeCodex(t, w.first, "2.0.0")
	before := snapshotTree(t, w.cellDir)
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"init"}, 3},
		{[]string{"init", "--model", "other-model"}, 3},
		{[]string{"init", "--repin-reader=false"}, 3},
		{[]string{"init", "--repin-reader", "--model", "other-model"}, 3},
		{[]string{"check"}, 0},
		{[]string{"check", "--repin-reader"}, 3},
		{[]string{"recover", "--repin-reader"}, 3},
	} {
		if r := w.run(t, nil, append([]string{"comms", "example"}, tc.args...)...); r.Code != tc.code {
			t.Errorf("comms %q: exit %d, want %d\n%s%s", tc.args, r.Code, tc.code, r.Stdout, r.Stderr)
		}
	}
	if r := w.reader(t); r.Code != 6 {
		t.Errorf("the reader accepted an unreviewed Codex: exit %d", r.Code)
	}
	if after := snapshotTree(t, w.cellDir); after != before {
		t.Errorf("a line without the explicit option changed the cell:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// TestCommsRepinRefusals: the option repairs an existing native reader and nothing else.
//
// regression: #9620
func TestCommsRepinRefusals(t *testing.T) {
	external := newRepinWorld(t, "--reader-cmd", `["/opt/readers/acp"]`, "--model", "fixture-model", "--reader-pin", "r1", "--reader-contained")
	before := snapshotTree(t, external.cellDir)
	if r := external.init(t, nil, "--repin-reader"); r.Code != 3 || !strings.Contains(r.Stderr, "external reader") {
		t.Errorf("external reader: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if after := snapshotTree(t, external.cellDir); after != before {
		t.Error("a refused re-pin changed an external reader's cell")
	}
	if r := external.init(t, nil); r.Code != 0 {
		t.Errorf("init with an external reader: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}

	current := newRepinWorld(t)
	before = snapshotTree(t, current.cellDir)
	if r := current.init(t, nil, "--repin-reader"); r.Code != 0 || !strings.Contains(r.Stdout, "nothing changed") {
		t.Errorf("current pin: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if after := snapshotTree(t, current.cellDir); after != before {
		t.Error("a re-pin to the pinned executable wrote the cell")
	}

	empty := newRepinWorld(t)
	if err := os.RemoveAll(filepath.Join(empty.cellDir, "comms")); err != nil {
		t.Fatal(err)
	}
	empty.writeHouseEnv(t, "")
	if r := empty.init(t, nil, "--repin-reader"); r.Code != 3 || !strings.Contains(r.Stderr, "no comms configuration") {
		t.Errorf("no configuration: exit %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	if _, err := os.Stat(filepath.Join(empty.cellDir, "comms")); !os.IsNotExist(err) {
		t.Error("a re-pin without a configuration created one")
	}
}

func stripManifest(tree, manifest string) string {
	var rows []string
	for _, row := range strings.Split(tree, "\n") {
		// The manifest's own row, and its directory's, whose mtime an atomic replace moves.
		if strings.HasPrefix(row, manifest+" ") || strings.HasPrefix(row, filepath.Dir(manifest)+" ") {
			continue
		}
		rows = append(rows, row)
	}
	return strings.Join(rows, "\n")
}

func (w *repinWorld) withoutManifest(t *testing.T) string {
	t.Helper()
	return stripManifest(snapshotTree(t, w.cellDir), w.manifest)
}
