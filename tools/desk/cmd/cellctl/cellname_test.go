package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A cell is named by ONE directory under the cells root, spelled with lower-case letters, digits
// and '-' (the rule the cell-scoped stop flags read ASSAY_CELL against). These tests hold the
// refusal of every other name — in `new`, in the loader and in `set` — and that the names which
// ARE under the root, a symlinked one included, load as they always did.

// tryRefusal runs fn and reports whether it refused (died), with what it printed on stderr. It
// is refusal without the fatal: a test that walks many names wants to report each one.
func tryRefusal(t *testing.T, fn func()) (msg string, refused bool) {
	t.Helper()
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stderr
	os.Stderr = wr
	done := make(chan string, 1)
	go func() { b, _ := io.ReadAll(rd); done <- string(b) }()
	func() {
		defer func() {
			os.Stderr = prev
			wr.Close()
			if r := recover(); r != nil {
				if _, ok := r.(exitCode); !ok {
					panic(r)
				}
				refused = true
			}
		}()
		fn()
	}()
	msg = <-done
	rd.Close()
	return msg, refused
}

// cellNameRoot is a cells root one level inside the test's own temporary directory, so a name
// that climbs out of the root still lands somewhere this test owns.
func cellNameRoot(t *testing.T) (tmp, root string) {
	t.Helper()
	tmp = defaultsRoot(t)
	if resolved, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = resolved
	}
	root = filepath.Join(tmp, "cells")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CELLS_ROOT", root)
	return tmp, root
}

// notLocalNames are names that are not a cell name under the cells root at `root`, whose parent
// is tmp: a path that leaves the root, the root itself, and (PR #2971) every name
// outside [a-z0-9-] — a nested one, an upper-case one, one with `_` or `.`.
//
// regression: PR #2971
func notLocalNames(tmp string) map[string]string {
	return map[string]string{
		"a nested name":                     "team/demo",
		"an upper-case letter":              "Demo",
		"an underscore":                     "demo_1",
		"a dot":                             "demo.1",
		"climbs out of the root":            "../other/x",
		"climbs out through a nested name":  "team/../../other/x",
		"the root's parent":                 "..",
		"the root itself":                   ".",
		"the root itself, by a longer path": "team/..",
		"an absolute path":                  filepath.Join(tmp, "other", "x"),
	}
}

func assertNotLocalRefusal(t *testing.T, what, msg, name, root string) {
	t.Helper()
	for _, want := range []string{"'" + name + "'", root, "is not a valid cell name under the cells root"} {
		if !strings.Contains(msg, want) {
			t.Errorf("%s: the refusal should name the cell name and the cells root, and say why (missing %q):\n%s", what, want, msg)
		}
	}
}

// TestCellNameNewRefusesANameOutsideTheRoot: `new` scaffolds nothing for a name that is not
// local to the cells root, and says which name and which root.
func TestCellNameNewRefusesANameOutsideTheRoot(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	tmp, root := cellNameRoot(t)
	scaffold := func(name string) func() {
		return func() {
			captureStdout(t, func() {
				newArgv([]string{name, "--kind", "scrubbed", "--repo", repo, "--repo-slug", "o/r", "--roots", "o/r=" + repo})
			})
		}
	}
	for what, name := range notLocalNames(tmp) {
		msg, refused := tryRefusal(t, scaffold(name))
		if !refused {
			t.Errorf("new %q (%s) scaffolded a cell; want a refusal naming the name and the cells root %s", name, what, root)
			continue
		}
		assertNotLocalRefusal(t, "new "+name, msg, name, root)
		if !strings.Contains(msg, "cellctl: new: ") {
			t.Errorf("new %q: the refusal should be `new`'s own:\n%s", name, msg)
		}
	}
	// Nothing was made outside the root, nothing in it, and no defaults file was seeded by a
	// `new` that refused.
	if _, err := os.Lstat(filepath.Join(tmp, "other")); !os.IsNotExist(err) {
		t.Errorf("a refused `new` left %s behind (%v)", filepath.Join(tmp, "other"), err)
	}
	if left, err := os.ReadDir(root); err != nil || len(left) != 0 {
		var names []string
		for _, e := range left {
			names = append(names, e.Name())
		}
		t.Errorf("a refused `new` left %v in the cells root (%v)", names, err)
	}

	// The names that satisfy the rule still scaffold.
	for _, name := range []string{"demo", "cell-1"} {
		if msg, refused := tryRefusal(t, scaffold(name)); refused {
			t.Fatalf("new %q is refused:\n%s", name, msg)
		}
		c, msg := tryLoadCell(t, name)
		if c == nil {
			t.Fatalf("the cell `new %s` scaffolded does not load:\n%s", name, msg)
		}
		if r, n := c.reenter(); r != root || n != filepath.FromSlash(name) {
			t.Errorf("%s re-enters as (%s, %s), want (%s, %s)", name, r, n, root, name)
		}
	}
}

// TestCellNameLoaderRefusesANameOutsideTheRoot: a cell directory that exists, with a cell.env
// that would load, is still not loaded by a name that is not local to the cells root — by the
// loader or by `set`, which reads and writes the same cell.env.
func TestCellNameLoaderRefusesANameOutsideTheRoot(t *testing.T) {
	tmp, root := cellNameRoot(t)
	outside := strings.Replace(demoCell, "CELL=demo", "CELL=x", 1)
	envfile := writeCell(t, tmp, filepath.Join("other", "x"), outside)
	// The root itself made to look like a cell, so `.` and `team/..` have a cell.env to find.
	if err := os.WriteFile(filepath.Join(root, "cell.env"), []byte(demoCell), 0o600); err != nil {
		t.Fatal(err)
	}
	// And its parent, for `..`.
	if err := os.WriteFile(filepath.Join(tmp, "cell.env"), []byte(demoCell), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "team"), 0o700); err != nil {
		t.Fatal(err)
	}
	for what, name := range notLocalNames(tmp) {
		c, msg := tryLoadCell(t, name)
		if c != nil {
			t.Errorf("the loader loaded %q (%s) as the cell at %s; want a refusal naming the name and the cells root %s", name, what, c.Dir, root)
		} else {
			assertNotLocalRefusal(t, "load "+name, msg, name, root)
		}
		msg, refused := tryRefusal(t, func() { setArgv(name, []string{"CELL_COCKPIT=tmux"}) })
		if !refused {
			t.Errorf("set %q (%s) wrote a cell.env; want a refusal naming the name and the cells root %s", name, what, root)
		} else {
			assertNotLocalRefusal(t, "set "+name, msg, name, root)
		}
	}
	if got, err := os.ReadFile(envfile); err != nil || string(got) != outside {
		t.Errorf("a refused `set` changed %s (%v):\n%s", envfile, err, got)
	}

	// A name that is under the root loads, however it is spelled, and re-enters by its path
	// under the root.
	writeCell(t, root, "demo", demoCell)
	for name, ref := range map[string]string{
		"demo":           "demo",
		"team/../demo":   "demo",
		"./demo/":        "demo",
		"./team/../demo": "demo",
	} {
		c, msg := tryLoadCell(t, name)
		if c == nil {
			t.Errorf("%q, a name under the cells root, does not load:\n%s", name, msg)
			continue
		}
		if r, n := c.reenter(); r != root || n != filepath.FromSlash(ref) || c.Dir != filepath.Join(root, filepath.FromSlash(ref)) {
			t.Errorf("%q loads %s and re-enters as (%s, %s), want %s and (%s, %s)", name, c.Dir, r, n, filepath.Join(root, filepath.FromSlash(ref)), root, ref)
		}
	}

	// A cell directory that is a symlink to somewhere else is under the root by its NAME, which
	// is all this rule looks at: it loads, as it did before, and re-enters by that name.
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(tmp, "other", "x"), filepath.Join(root, "linked")); err != nil {
			t.Fatal(err)
		}
		c, msg := tryLoadCell(t, "linked")
		if c == nil {
			t.Fatalf("a symlinked cell directory does not load:\n%s", msg)
		}
		if r, n := c.reenter(); r != root || n != "linked" {
			t.Errorf("a symlinked cell re-enters as (%s, %s), want (%s, linked)", r, n, root)
		}
	}
}

// TestCellNameRuleBindsContainerCellsAndTheCellValue: the one rule is not a kind-specific
// check. A container cell the old container regexp accepted (upper-case, `_`) is refused
// like any other, and a cell.env whose CELL= value is outside the rule — the value cellctl
// stamps into every child as ASSAY_CELL — is refused by the loader.
//
// regression: PR #2971
func TestCellNameRuleBindsContainerCellsAndTheCellValue(t *testing.T) {
	_, root := cellNameRoot(t)
	for _, name := range []string{"Sample", "sample_1", "team/sample", "a.b"} {
		msg, refused := tryRefusal(t, func() {
			captureStdout(t, func() {
				newArgv([]string{name, "--kind", "container", "--repo", "example-org/example-repo"})
			})
		})
		if !refused {
			t.Errorf("new %q --kind container was accepted; want a refusal under the [a-z0-9-] rule", name)
			continue
		}
		assertNotLocalRefusal(t, "new "+name+" --kind container", msg, name, root)
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Errorf("a refused container `new %s` left a directory behind (%v)", name, err)
		}
	}

	for _, bad := range []string{"Demo", "demo_1", "team/demo"} {
		writeCell(t, root, "demo", strings.Replace(demoCell, "CELL=demo", "CELL="+bad, 1))
		c, msg := tryLoadCell(t, "demo")
		if c != nil {
			t.Errorf("the loader accepted CELL=%s; want a refusal", bad)
			continue
		}
		if !strings.Contains(msg, "CELL='"+bad+"' is not a valid cell name") {
			t.Errorf("CELL=%s: refusal should name the value and the rule:\n%s", bad, msg)
		}
	}
	writeCell(t, root, "demo", demoCell)
	if c, msg := tryLoadCell(t, "demo"); c == nil {
		t.Fatalf("a cell with CELL=demo does not load:\n%s", msg)
	}
}

// acceptedSessionNames are names that look odd and that every tmux tried keeps and finds.
var acceptedSessionNames = []string{"demo-cell", "a_b", "my cell", "team/demo", "/a", "pts/x", "ttys", "a;b", ";a", "cell#1", "#a", "#[a]",
	"=a", "@1", "%1", "-a", "~a", "a*b", "{a}", "a'b", `a"b`, "a+b", "a,b", "a%Hb", "é"}

// TestSessionNameRefused: a session name that tmux reads as something else is refused by the loader,
// whether the cell's file or the launching shell gives it, and by `set`, which writes nothing.
func TestSessionNameRefused(t *testing.T) {
	for _, name := range []string{"a:b", "a.b", `a\b`, `\a`, "$0", "$a", "a;", ";", `a\;`, "a#", "a##b", "#{pid}", "#(id)", "a#,b", "a#}b",
		"#h", "#D", "#F", "#H", "#I", "#P", "#S", "#T", "#W", "/dev/pts/2", "/dev/ttys003", "pts/2", "ttys003",
		"tty1", "ttyS0", "ttyUSB0", "client-27992"} {
		if sessionNameOK(name) {
			t.Errorf("%q was taken", name)
		}
	}
	for _, name := range acceptedSessionNames {
		if !sessionNameOK(name) {
			t.Errorf("%q was refused, and works", name)
		}
	}
	_, root := cellNameRoot(t)
	const why = "is not usable as a tmux session name"
	load := func(what, session string, ok bool) {
		t.Helper()
		c, msg := tryLoadCell(t, "demo")
		switch {
		case ok && (c == nil || c.Session != session):
			t.Errorf("%s: want session %q, got %+v:\n%s", what, session, c, msg)
		case !ok && (c != nil || !strings.Contains(msg, "TMUX_SESSION='"+session+"' "+why)):
			t.Errorf("%s: want session %q refused by name:\n%s", what, session, msg)
		}
	}
	envfile := writeCell(t, root, "demo", demoCell+"TMUX_SESSION='my:session'\n")
	load("cell.env", "my:session", false)
	writeCell(t, root, "demo", demoCell+"TMUX_SESSION=my.session\n")
	load("cell.env, a dot", "my.session", false)
	writeCell(t, root, "demo", demoCell+"TMUX_SESSION='$0'\n")
	load("cell.env, a session's id", "$0", false)

	// `set` mends the cell, and never writes such a name itself, with --force or without.
	if msg, refused := tryRefusal(t, func() { captureStdout(t, func() { setArgv("demo", []string{"TMUX_SESSION=my-session"}) }) }); refused {
		t.Fatalf("set refused a good session name:\n%s", msg)
	}
	load("a name without either", "my-session", true)
	before, err := os.ReadFile(envfile)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"TMUX_SESSION=a:b"}, {"TMUX_SESSION=a:b", "--force"}, {"TMUX_SESSION=a.b"}, {"TMUX_SESSION=$0"}} {
		msg, refused := tryRefusal(t, func() { captureStdout(t, func() { setArgv("demo", args) }) })
		if !refused || !strings.Contains(msg, "set: "+strings.Replace(args[0], "=", "='", 1)+"' "+why) {
			t.Errorf("set %v: want the name refused:\n%s", args, msg)
		}
		if !strings.Contains(msg, "cellctl set <cell> TMUX_SESSION=<name>") {
			t.Errorf("set %v: the refusal does not say what to do:\n%s", args, msg)
		}
	}
	if after, err := os.ReadFile(envfile); err != nil || string(after) != string(before) {
		t.Errorf("a refused `set` changed the file (%v):\n%s", err, after)
	}

	writeCell(t, root, "demo", demoCell)
	load("the default", "demo-cell", true)
	t.Setenv("TMUX_SESSION", "shell:session")
	load("the launching shell", "shell:session", false)
}
