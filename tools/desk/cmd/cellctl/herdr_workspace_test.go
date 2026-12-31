//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// herdrFixture puts a recording herdr stub first on PATH and returns its directory; every call's
// argv lands, one line each, in <dir>/calls. A <id>.ws file is a workspace whose cellctl_owner
// tag is the file's content (an empty file: present but empty); a <id>.bare file is a workspace
// listed with no cellctl_owner tag at all, as Herdr reports one after a restart.
func herdrFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "herdr")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$HERDR_FIXTURE/calls"
case "$1 $2" in
 "workspace --help") echo 'create list close report-metadata';;
 "tab --help") echo 'create list close';;
 "pane --help") echo 'run';;
 "workspace create") shift 2; while test "$#" -gt 0; do if test "$1" = --label; then shift; label="$1"; fi; shift; done; touch "$HERDR_FIXTURE/$label.ws"; printf '{"result":{"workspace":{"workspace_id":"%s"},"tab":{"tab_id":"%s-default"}}}\n' "$label" "$label";;
 "workspace report-metadata") printf '%s' "${7#cellctl_owner=}" > "$HERDR_FIXTURE/$3.ws";;
 "workspace list") printf '{"result":{"workspaces":['; comma=''; for f in "$HERDR_FIXTURE/"*.ws; do test -f "$f" || continue; id="${f##*/}"; id="${id%.ws}"; printf '%s{"workspace_id":"%s","tokens":{"cellctl_owner":"%s"}}' "$comma" "$id" "$(cat "$f")"; comma=,; done; for f in "$HERDR_FIXTURE/"*.bare; do test -f "$f" || continue; id="${f##*/}"; id="${id%.bare}"; printf '%s{"workspace_id":"%s","tokens":{}}' "$comma" "$id"; comma=,; done; printf ']}}\n';;
 "workspace close") rm "$HERDR_FIXTURE/$3.ws";;
 "tab create") printf '{"result":{"tab":{"tab_id":"tab"},"root_pane":{"pane_id":"pane"}}}\n';;
 "tab list") printf '{"result":{"tabs":[]}}\n';;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_FIXTURE", dir)
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return dir
}

func TestHerdrOneWorkspacePerCell(t *testing.T) {
	dir := herdrFixture(t)
	cell := func(name string) *Cell {
		p := filepath.Join(dir, name)
		os.Mkdir(p, 0700)
		return &Cell{Name: name, Dir: p, Env: envWith(map[string]string{})}
	}
	one, two := cell("one"), cell("two")
	a, err := one.ensureHerdrWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	b, err := two.ensureHerdrWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID {
		t.Fatal("cells share workspace")
	}
	again, err := one.ensureHerdrWorkspace()
	if err != nil || again.ID != a.ID {
		t.Fatal("cell workspace not reused", err)
	}
	one.herdrWindow("one-worker", "echo fixture", a.ID)
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := one.scrubbedHerdrAttach("/private/one.sock", "one-cell"); err != nil {
		t.Fatal(err)
	}
	s := &commsSurface{Cockpit: "herdr", Label: "two-comms-fixture"}
	if err := two.openCommsSurface(s); err != nil {
		t.Fatal(err)
	}
	if s.WorkspaceID != b.ID {
		t.Fatal("comms wrong workspace")
	}
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if !strings.Contains(string(calls), "attach -t '=one-cell:'") || strings.Contains(string(calls), "claude") {
		t.Fatal("Herdr must attach to the private session, never start another harness", string(calls))
	}
	if strings.Count(string(calls), "workspace create ") != 2 || !strings.Contains(string(calls), "tab create --workspace two --label two-comms-fixture") || !strings.Contains(string(calls), "tab create --workspace one --label one-worker") {
		t.Fatalf("unscoped creation: %s", calls)
	}
	// regression: #6698 — the scrubbed cell's attach tab is labelled bare, like a role tab.
	if !strings.Contains(string(calls), "tab create --workspace one --label cell\n") {
		t.Fatalf("the attach tab must be labelled cell, not <cell>-cell: %s", calls)
	}
	os.WriteFile(filepath.Join(dir, "two.ws"), []byte("recycled-foreign-owner"), 0600)
	if err := two.closeHerdrWorkspace(); err == nil {
		t.Fatal("reused ID accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "two.ws")); err != nil {
		t.Fatal("foreign space closed")
	}
	if err := one.closeHerdrWorkspace(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "one.ws")); !os.IsNotExist(err) {
		t.Fatal("own workspace not closed")
	}
	// A create that never finished leaves an ID-less receipt; the next run recreates, never wedges.
	three := cell("three")
	os.MkdirAll(three.herdrDir(), 0700)
	if err := three.saveHerdrWorkspace(&herdrWorkspace{Owner: "unfinished"}); err != nil {
		t.Fatal(err)
	}
	c, err := three.ensureHerdrWorkspace()
	if err != nil || c.ID != "three" || c.Owner == "unfinished" {
		t.Fatal("unfinished receipt not healed", c, err)
	}
	if err := three.saveHerdrWorkspace(&herdrWorkspace{Owner: "unfinished"}); err != nil {
		t.Fatal(err)
	}
	if err := three.closeHerdrWorkspace(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(three.herdrDir(), "workspace.json")); !os.IsNotExist(err) {
		t.Fatal("unfinished receipt not dropped on close")
	}
}

// regression: assay#3027 — an unfinished create names the possible orphan; a finished one is silent.
func TestHerdrUnfinishedReceiptWarns(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	c := &Cell{Name: "orphan-cell"}
	c.warnUnfinishedHerdrReceipt(&herdrWorkspace{Owner: "o"}, "recreating it")
	c.warnUnfinishedHerdrReceipt(&herdrWorkspace{ID: "ws", Owner: "o"}, "recreating it")
	c.warnUnfinishedHerdrReceipt(nil, "recreating it")
	os.Stderr = old
	w.Close()
	b := make([]byte, 4096)
	n, _ := r.Read(b)
	got := string(b[:n])
	if strings.Count(got, "unfinished Herdr workspace create") != 1 || !strings.Contains(got, `"orphan-cell"`) {
		t.Fatalf("want exactly one orphan warning naming the cell, got %q", got)
	}
}

// regression: #8815 — after a Herdr restart drops the owner tag, ensure recreates and close drops
// the receipt, each naming the untagged leftover; a foreign or empty owner value still refuses.
func TestHerdrUntaggedOwnerTag(t *testing.T) {
	dir := herdrFixture(t)
	p := filepath.Join(dir, "four")
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	c := &Cell{Name: "four", Dir: p, Env: envWith(map[string]string{})}
	if err := os.MkdirAll(c.herdrDir(), 0700); err != nil {
		t.Fatal(err)
	}
	receipt := func(id, owner, tab string) {
		t.Helper()
		if err := c.saveHerdrWorkspace(&herdrWorkspace{ID: id, Owner: owner, DefaultTab: tab}); err != nil {
			t.Fatal(err)
		}
	}
	calls := func() string { b, _ := os.ReadFile(filepath.Join(dir, "calls")); return string(b) }
	leftover := func(id string) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(dir, id+".bare")); err != nil {
			t.Fatalf("untagged workspace %s was touched: %v", id, err)
		}
		if strings.Contains(calls(), "workspace close "+id) {
			t.Fatalf("closed a workspace it cannot prove it owns: %s", calls())
		}
	}
	warned := func(got, id string) {
		t.Helper()
		if strings.Count(got, "\n") != 1 || !strings.Contains(got, id) || !strings.Contains(got, `"four"`) {
			t.Fatalf("want one stderr line naming workspace %s and label \"four\", got %q", id, got)
		}
	}

	// Absent key, ensure: a fresh workspace is created and tagged; the leftover is named, not closed.
	if err := os.WriteFile(filepath.Join(dir, "old.bare"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	receipt("old", "mine", "")
	var w *herdrWorkspace
	var err error
	got := captureStderr(t, func() { w, err = c.ensureHerdrWorkspace() })
	if err != nil || w.ID != "four" || w.Owner == "mine" {
		t.Fatalf("untagged workspace not recreated: %+v %v", w, err)
	}
	warned(got, "old")
	leftover("old")

	// Absent key, close: the receipt is dropped without closing the leftover.
	receipt("old", "mine", "")
	got = captureStderr(t, func() { err = c.closeHerdrWorkspace() })
	if err != nil {
		t.Fatalf("close refused an untagged workspace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.herdrDir(), "workspace.json")); !os.IsNotExist(err) {
		t.Fatal("untagged workspace receipt not dropped on close")
	}
	warned(got, "old")
	leftover("old")

	// Absent key, default-tab drop: the existing "disappeared during launch" refusal stands.
	receipt("old", "mine", "old-default")
	err = c.dropHerdrDefault(&herdrWorkspace{ID: "old", Owner: "mine", DefaultTab: "old-default"})
	if err == nil || !strings.Contains(err.Error(), "disappeared during launch") {
		t.Fatalf("default-tab drop on an untagged workspace: %v", err)
	}
	leftover("old")

	// Present with a different value, and present but empty: both still refuse ensure and close.
	for name, tag := range map[string]string{"foreign": "someone-else", "empty": ""} {
		if err := os.WriteFile(filepath.Join(dir, name+".ws"), []byte(tag), 0600); err != nil {
			t.Fatal(err)
		}
		receipt(name, "mine", "")
		if _, err := c.ensureHerdrWorkspace(); err == nil || !strings.Contains(err.Error(), "refusing control") {
			t.Fatalf("%s owner tag: ensure did not refuse: %v", name, err)
		}
		if err := c.closeHerdrWorkspace(); err == nil || !strings.Contains(err.Error(), "refusing control") {
			t.Fatalf("%s owner tag: close did not refuse: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(dir, name+".ws")); err != nil {
			t.Fatalf("%s owner tag: workspace closed", name)
		}
	}
}

// regression: #6698 — herdr's agents window shows "<workspace> - <tab>", and the workspace is
// already named after the cell, so every tab `up` opens is labelled with the bare window name.
func TestHerdrUpLabelsBareRoles(t *testing.T) {
	dir := herdrFixture(t)
	defer func(d time.Duration) { upStagger = d }(upStagger)
	upStagger = 0
	p := filepath.Join(dir, "example")
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	c := &Cell{Name: "example", Dir: p, Env: envWith(map[string]string{})}
	probes := []upProbe{{Role: "worker-desk", Kind: probeAbsent}, {Role: "verify-desk", Kind: probeAbsent}}
	rows := c.upHerdr("/cfg", probes, nil, 0, "deskd", "echo deskd", upOverrides{Cockpit: "herdr"}, func([]upRow) {})
	if len(rows) != 2 || rows[0].State != upStateUp || rows[1].State != upStateUp {
		t.Fatalf("rows %+v", rows)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "calls"))
	calls := string(b)
	for _, label := range []string{"deskd", "worker-desk", "verify-desk"} {
		if !strings.Contains(calls, "tab create --workspace example --label "+label+"\n") {
			t.Errorf("no tab labelled %q: %s", label, calls)
		}
	}
	if strings.Contains(calls, "--label example-") {
		t.Errorf("a tab label repeats the cell name: %s", calls)
	}
}
