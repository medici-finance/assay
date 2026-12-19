package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Declared, path-checked row inputs (statusgen/50): a `host:<name>:` Env
// cell declares ASSAY_INPUT_* names, each `dir` or `map`, and an admitted run
// passes the declaring row each value only once the name passes the
// namespace rule and the value resolves to a directory inside the root the
// operator named with --input-root. Every refusal is could-not-run.

const (
	inDir     = "ASSAY_INPUT_FIXTURE_DIR"
	inMap     = "ASSAY_INPUT_FIXTURE_MAP"
	inDirCell = "host:fixtures:" + inDir + "=dir"
	inMapCell = "host:fixtures:" + inMap + "=map"
)

// stubRowInputDB replaces the user-database lookup for one test.
func stubRowInputDB(t *testing.T, fn func() (string, error)) {
	t.Helper()
	old := rowInputDBHome
	rowInputDBHome = fn
	t.Cleanup(func() { rowInputDBHome = old })
}

// rowInputSameFileReal is the file-identity comparison as built, for a test
// that stubs it and then needs it back.
var rowInputSameFileReal = rowInputSameFile

// stubRowInputSameFile replaces the file-identity comparison for one test.
func stubRowInputSameFile(t *testing.T, fn func(a, b string) (bool, error)) {
	t.Helper()
	old := rowInputSameFile
	rowInputSameFile = fn
	t.Cleanup(func() { rowInputSameFile = old })
}

// rowInputHomes points HOME and the user-database home at two fresh
// directories, so no test depends on the account it runs as.
func rowInputHomes(t *testing.T) (home, dbHome string) {
	t.Helper()
	home, dbHome = t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	stubRowInputDB(t, func() (string, error) { return dbHome, nil })
	return home, dbHome
}

func riMkdir(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func riSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
}

func riResolved(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// inputRows runs a Verify table with an Env column through an admitted
// verifyrun --dry-run, with --input-root ir unless ir is "", and returns its
// exit and everything it printed. Each row is {env, command}.
func inputRows(t *testing.T, root, ir string, rows ...[2]string) (int, string) {
	t.Helper()
	tick := "`"
	body := "# Fixture\n\n## Verify\n\n" + envHeader + "\n" + envSep + "\n"
	for i, r := range rows {
		if strings.Contains(r[1], "|") {
			t.Fatalf("row %d: a | would split the table cell", i+1)
		}
		body += "| " + strconv.Itoa(i+1) + " | check | " + r[0] + " | " + tick + r[1] + tick + " | exit 0 |\n"
	}
	brief := filepath.Join(t.TempDir(), "brief.md")
	if err := os.WriteFile(brief, []byte(body+"\n## Evidence\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--brief", brief, "--root", root, "--dry-run"}
	if ir != "" {
		args = append(args, "--input-root", ir)
	}
	got, out := captureVerifyrunOut(t, args)
	return got.code, out
}

// wantRefused runs one host row declaring inDir with value (unset when value
// is "\x00unset") under the input root ir ("" for none) and asserts it is
// could-not-run naming every fragment, and that nothing verifyrun printed
// holds the value or either form of the root.
func wantRefused(t *testing.T, root, ir, value string, fragments ...string) {
	t.Helper()
	t.Setenv(inDir, value)
	_, out := inputRows(t, root, ir, [2]string{inDirCell, `test -d "$` + inDir + `"`})
	wantRow(t, out, "1", "could-not-run", fragments...)
	var leaks []string
	if len(value) >= 4 {
		leaks = append(leaks, value)
	}
	if ir != "" && len(ir) >= 4 {
		leaks = append(leaks, ir)
		if r, err := filepath.EvalSymlinks(ir); err == nil {
			leaks = append(leaks, r)
		}
	}
	// The notes: the run's input-root line, the row's report line and its
	// table row. (Other lines name the rows' HOME, which a refused root may
	// share, and the fixture brief's path.)
	var notes []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "statusgen verifyrun: no declared path input") ||
			strings.HasPrefix(l, "row 1: ") || strings.HasPrefix(l, "| 1 |") {
			notes = append(notes, l)
		}
	}
	if len(notes) < 2 {
		t.Fatalf("no notes for row 1 in:\n%s", out)
	}
	for _, s := range leaks {
		for _, l := range notes {
			if strings.Contains(l, s) {
				t.Errorf("a note holds %q: %q", s, l)
			}
		}
	}
}

// regression: statusgen/50
// TestRowInputDirAdmit: a declaring row receives the resolved path and an
// origin line relative to the root; a sibling row that does not declare it
// receives nothing; a row declaring a map and a dir gets both; a root given
// through a symbolic link reads <input-root> in either form.
func TestRowInputDirAdmit(t *testing.T) {
	root, _ := admittedFixture(t, true)
	rowInputHomes(t)
	ir := t.TempDir()
	real, other := filepath.Join(ir, "real"), filepath.Join(ir, "other")
	riMkdir(t, filepath.Join(real, "sub"), other)
	riSymlink(t, real, filepath.Join(ir, "link"))
	t.Setenv(inDir, filepath.Join(ir, "link"))
	t.Setenv(inMap, `{"two":"`+other+`","one":"`+filepath.Join(ir, "link")+`"}`)
	resolved := `test "$(cd "$` + inDir + `" && pwd -P)" = "$` + inDir + `"`
	_, out := inputRows(t, root, ir,
		[2]string{inDirCell, resolved + ` && test -d "$` + inDir + `/sub"`},
		[2]string{"host:fixtures", "printenv " + inDir + "; test $? -eq 1"},
		[2]string{"host:fixtures:" + inMap + "=map," + inDir + "=dir", `test -n "$` + inMap + `" && test -d "$` + inDir + `/sub"`},
	)
	wantRow(t, out, "1", "pass", "origin: "+inDir+"=dir:<input-root>/real")
	wantRow(t, out, "2", "pass")
	if l := rowLine(t, out, "2"); strings.Contains(l, "origin:") {
		t.Errorf("the row that declares nothing has an origin record: %q", l)
	}
	wantRow(t, out, "3", "pass", "origin: "+inMap+"=map:{one:<input-root>/real,two:<input-root>/other}, "+inDir+"=dir:<input-root>/real")

	// The root given through a symbolic link: the row prints the resolved
	// form (its value) and the given form, and both read <input-root>.
	linkRoot := filepath.Join(t.TempDir(), "root-link")
	riSymlink(t, ir, linkRoot)
	t.Setenv(inDir, filepath.Join(linkRoot, "real"))
	_, out = inputRows(t, root, linkRoot,
		[2]string{inDirCell, `printf '%s\n' "$` + inDir + `" ` + linkRoot + `/given`})
	want := hashOutput([]byte("<input-root>/real\n<input-root>/given\n"))
	wantRow(t, out, "1", "pass", "sha256:"+want, "origin: "+inDir+"=dir:<input-root>/real")
	if strings.Contains(rowLine(t, out, "1"), riResolved(t, ir)) {
		t.Errorf("the resolved root reached the row's line: %q", rowLine(t, out, "1"))
	}
}

// regression: statusgen/50
// TestRowInputValueRefusals: every value and root refusal leaves the row
// could-not-run with its note, and no note holds the value or the root.
func TestRowInputValueRefusals(t *testing.T) {
	root, _ := admittedFixture(t, true)
	home, dbHome := rowInputHomes(t)
	ir := t.TempDir()
	outside := t.TempDir()
	riMkdir(t, filepath.Join(ir, "real"))
	if err := os.WriteFile(filepath.Join(ir, "file.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	riSymlink(t, outside, filepath.Join(ir, "out"))
	ok := filepath.Join(ir, "real")

	// The control: the same row and value under the same root passes.
	t.Setenv(inDir, ok)
	_, out := inputRows(t, root, ir, [2]string{inDirCell, `test -d "$` + inDir + `"`})
	wantRow(t, out, "1", "pass")

	t.Run("values", func(t *testing.T) {
		wantRefused(t, root, ir, "", inDir, "its value is empty")
		wantRefused(t, root, ir, ok+"\nx", inDir, "NUL, newline or carriage return")
		wantRefused(t, root, ir, filepath.Join(ir, "missing"), inDir, "does not resolve")
		wantRefused(t, root, ir, filepath.Join(ir, "file.txt"), inDir, "is not a directory")
		wantRefused(t, root, ir, ok+"/../../"+filepath.Base(outside), inDir, "not inside the input root")
		wantRefused(t, root, ir, filepath.Join(ir, "out"), inDir, "not inside the input root")
		wantRefused(t, root, "", ok, inDir, "the run names no --input-root")
		pipe := filepath.Join(ir, "a|b")
		if err := os.Mkdir(pipe, 0o755); err != nil {
			t.Logf("this filesystem refuses a | in a name (%v)", err)
		} else if _, _, why := rowInputDir(pipe, rowInputRoot{resolved: riResolved(t, ir)}); !strings.Contains(why, "a | ") {
			t.Errorf("a value holding |: got %q", why)
		}
		if _, _, why := rowInputDir("a\x00b", rowInputRoot{resolved: ir}); !strings.Contains(why, "NUL") {
			t.Errorf("a value holding NUL: got %q", why)
		}
	})

	// Each spelling case holds on its own: the file-identity comparison is
	// made to see nothing, so only the spelling check can refuse.
	t.Run("spelling", func(t *testing.T) {
		stubRowInputSameFile(t, func(a, b string) (bool, error) { return false, nil })
		const contains = "the input root is or contains a home directory"
		wantRefused(t, root, "/", "/tmp", "the input root is the filesystem root")
		wantRefused(t, root, home, home, contains)
		anc := t.TempDir()
		riMkdir(t, filepath.Join(anc, "home", "x"))
		t.Setenv("HOME", filepath.Join(anc, "home"))
		wantRefused(t, root, anc, filepath.Join(anc, "home", "x"), contains)
		// The database home inside the root while HOME points elsewhere.
		dbAnc := t.TempDir()
		riMkdir(t, filepath.Join(dbAnc, "db", "x"))
		stubRowInputDB(t, func() (string, error) { return filepath.Join(dbAnc, "db"), nil })
		t.Setenv("HOME", home)
		wantRefused(t, root, dbAnc, filepath.Join(dbAnc, "db", "x"), contains)
		// A root reaching an ancestor of a home only through a link.
		link := filepath.Join(t.TempDir(), "to-anc")
		riSymlink(t, dbAnc, link)
		wantRefused(t, root, link, filepath.Join(link, "db", "x"), contains)
		// HOME unset with the database home found: the database home alone.
		t.Setenv("HOME", "")
		if err := os.Unsetenv("HOME"); err != nil {
			t.Fatal(err)
		}
		wantRefused(t, root, dbAnc, filepath.Join(dbAnc, "db", "x"), contains)
		t.Setenv("HOME", home)
		stubRowInputDB(t, func() (string, error) { return dbHome, nil })
	})

	t.Run("db-absent", func(t *testing.T) {
		stubRowInputDB(t, func() (string, error) { return "", os.ErrNotExist })
		t.Setenv("HOME", home)
		wantRefused(t, root, ir, ok, inDir, "could-not-check: ", "user-database home could not be determined")
	})

	t.Run("encoder", func(t *testing.T) {
		for _, name := range []string{`q"q`, `b\b`, "c\x01c", "l\u2028l", "p\u2029p", "u\xffu"} {
			if rowInputEncodes(name) {
				t.Errorf("%q survives the map encoder", name)
			}
			bad := filepath.Join(t.TempDir(), name)
			if err := os.MkdirAll(filepath.Join(bad, "x"), 0o755); err != nil {
				t.Logf("%q: this filesystem refuses the name (%v); the encoder rule above still holds", name, err)
				continue
			}
			wantRefused(t, root, bad, filepath.Join(bad, "x"), "map encoder")
		}
	})

	t.Run("getent", func(t *testing.T) {
		uid := os.Getuid()
		if cmd := rowInputGetentCommand(t.Context(), filepath.Join(t.TempDir(), "getent"), "passwd"); cmd != nil {
			t.Fatalf("a path off the fixed list built a command: %v", cmd.Args)
		}
		oldCmd := rowInputGetentCommand
		rowInputGetentCommand = func(ctx context.Context, path string, args ...string) *exec.Cmd {
			return exec.CommandContext(ctx, path, args...)
		}
		t.Cleanup(func() { rowInputGetentCommand = oldCmd })
		fake := func(body string) {
			p := filepath.Join(t.TempDir(), "getent")
			if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			old := rowInputGetent
			rowInputGetent = []string{filepath.Join(t.TempDir(), "absent"), p}
			t.Cleanup(func() { rowInputGetent = old })
		}
		line := func(u, home string) string { return "echo 'fixture:x:" + u + ":20:Fixture:" + home + ":/bin/sh'" }
		fake(line(strconv.Itoa(uid), "/fixture/home"))
		if h, err := rowInputLinuxHome(uid); err != nil || h != "/fixture/home" {
			t.Fatalf("control: got %q, %v", h, err)
		}
		for name, body := range map[string]string{
			"uid not found": "exit 2",
			"another uid":   line(strconv.Itoa(uid+1), "/fixture/home"),
			"empty home":    line(strconv.Itoa(uid), ""),
			"relative home": line(strconv.Itoa(uid), "fixture/home"),
			"two lines":     line(strconv.Itoa(uid), "/a") + "; " + line(strconv.Itoa(uid), "/b"),
			"eight fields":  "echo 'fixture:x:" + strconv.Itoa(uid) + ":20:Fixture:/fixture/home:/bin/sh:extra'",
			"six fields":    "echo 'fixture:x:" + strconv.Itoa(uid) + ":20:Fixture:/fixture/home'",
		} {
			fake(body)
			if h, err := rowInputLinuxHome(uid); err == nil {
				t.Errorf("%s: got home %q, want an error", name, h)
			}
		}
		// Each limit names itself: field count, output cap.
		for body, want := range map[string]string{
			"echo 'fixture:x:" + strconv.Itoa(uid) + ":20:Fixture:/fixture/home:/bin/sh:extra'":                                                                     "not seven passwd fields",
			"printf 'fixture:x:" + strconv.Itoa(uid) + ":20:Fixture:/fixture/home:/bin/sh'; head -c " + strconv.Itoa(rowInputGetentCap) + " /dev/zero | tr '\\0' x": "more than",
		} {
			fake(body)
			if h, err := rowInputLinuxHome(uid); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: got %q, %v, want %q", body[:min(len(body), 60)], h, err, want)
			}
		}
		// A lookup that does not finish within the timeout fails.
		oldTimeout := rowInputGetentTimeout
		t.Cleanup(func() { rowInputGetentTimeout = oldTimeout })
		rowInputGetentTimeout = 200 * time.Millisecond
		fake("exec sleep 30")
		start := time.Now()
		if h, err := rowInputLinuxHome(uid); err == nil || !strings.Contains(err.Error(), "did not finish within") {
			t.Errorf("a hung getent: got %q, %v, want the timeout", h, err)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("a hung getent took %s", d)
		}
		rowInputGetentTimeout = oldTimeout
		rowInputGetent = []string{filepath.Join(t.TempDir(), "absent")}
		if _, err := rowInputLinuxHome(uid); err == nil {
			t.Error("no getent: want an error")
		}
		// The lookup starts with LC_ALL=C and nothing else, whatever the
		// parent holds. The shell itself sets PWD, OLDPWD, SHLVL and _.
		t.Setenv("LANG", "fr_FR.UTF-8")
		t.Setenv("ASSAY_FIXTURE_PLANT", "planted-value")
		p := filepath.Join(t.TempDir(), "getent")
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexec /usr/bin/env\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		got, err := rowInputGetentRun(p, uid)
		if err != nil {
			t.Fatal(err)
		}
		var env []string
		for _, kv := range strings.Split(strings.TrimSpace(string(got)), "\n") {
			if k, _, _ := strings.Cut(kv, "="); !slices.Contains([]string{"PWD", "OLDPWD", "SHLVL", "_"}, k) {
				env = append(env, kv)
			}
		}
		if !slices.Equal(env, []string{"LC_ALL=C"}) {
			t.Errorf("getent's environment: got %q, want only LC_ALL=C", env)
		}
	})

	// The identity rule on every host: the comparison reports the root and
	// a home ancestor, spellings relWithin sees as unrelated, as one file.
	t.Run("file-identity", func(t *testing.T) {
		anc := t.TempDir()
		riMkdir(t, filepath.Join(anc, "user"))
		t.Setenv("HOME", filepath.Join(anc, "user"))
		alias := t.TempDir()
		riMkdir(t, filepath.Join(alias, "x"))
		wantA, wantB := riResolved(t, alias), riResolved(t, anc)
		stubRowInputSameFile(t, func(a, b string) (bool, error) { return a == wantA && b == wantB, nil })
		// The root's own message: the value walk, which now includes the
		// root, would refuse it too, but under its value message.
		wantRefused(t, root, alias, filepath.Join(alias, "x"), inDir, "the input root is the same directory as a home directory or one of its ancestors")
		// The control: with the real comparison the same root is admitted.
		stubRowInputSameFile(t, func(a, b string) (bool, error) { return false, nil })
		t.Setenv(inDir, filepath.Join(alias, "x"))
		_, out := inputRows(t, root, alias, [2]string{inDirCell, `test -d "$` + inDir + `"`})
		wantRow(t, out, "1", "pass")
		t.Setenv("HOME", home)
	})

	// The identity rule below the root: a value, or a directory between it
	// and the root, that is the same file as a home, or as one of a home's
	// ancestors, refuses, though no spelling relates them (a firmlinked data
	// volume, a bind mount).
	t.Run("value-identity", func(t *testing.T) {
		vr := t.TempDir()
		riMkdir(t, filepath.Join(vr, "v", "sub"))
		v, sub := riResolved(t, filepath.Join(vr, "v")), riResolved(t, filepath.Join(vr, "v", "sub"))
		h, hp := riResolved(t, home), riResolved(t, filepath.Dir(home))
		for name, same := range map[string][2]string{
			"value is a home":      {v, h},
			"ancestor is a home":   {v, h},
			"value holds a home":   {v, hp},
			"value is the db home": {v, riResolved(t, dbHome)},
		} {
			stubRowInputSameFile(t, func(a, b string) (bool, error) { return a == same[0] && b == same[1], nil })
			value := v
			if name == "ancestor is a home" {
				value = sub
			}
			t.Logf("%s", name)
			wantRefused(t, root, vr, value, inDir, "the same directory as a home directory or one of its ancestors")
		}
		// The control: with no identity match the same values are admitted.
		stubRowInputSameFile(t, func(a, b string) (bool, error) { return false, nil })
		t.Setenv(inDir, sub)
		_, out := inputRows(t, root, vr, [2]string{inDirCell, `test -d "$` + inDir + `"`})
		wantRow(t, out, "1", "pass")
	})

	// The data volume on every host: with a stand-in data volume, each home
	// gains its spelling through it, so the data volume and each of its
	// ancestors is a root that contains a home, by spelling alone (the
	// identity comparison sees nothing). The control: with no data volume the
	// same roots are admitted.
	t.Run("data-volume", func(t *testing.T) {
		stubRowInputSameFile(t, func(a, b string) (bool, error) { return false, nil })
		top := riResolved(t, t.TempDir())
		vol := filepath.Join(top, "sys", "vols", "data")
		riMkdir(t, filepath.Join(vol, "x"))
		old := rowInputDataVolume
		t.Cleanup(func() { rowInputDataVolume = old })
		roots := []string{vol, filepath.Dir(vol), filepath.Dir(filepath.Dir(vol))}
		rowInputDataVolume = vol
		for _, r := range roots {
			wantRefused(t, root, r, filepath.Join(vol, "x"), inDir, "the input root is or contains a home directory")
		}
		// A home already spelled through the data volume gains its spelling
		// without it.
		if forms := rowInputHomeForms(filepath.Join(vol, "srv", "u")); !slices.Contains(forms, "/srv/u") {
			t.Errorf("a home spelled through the data volume: forms %q lack /srv/u", forms)
		}
		rowInputDataVolume = ""
		for _, r := range roots {
			t.Setenv(inDir, filepath.Join(vol, "x"))
			_, out := inputRows(t, root, r, [2]string{inDirCell, `test -d "$` + inDir + `"`})
			wantRow(t, out, "1", "pass")
		}
	})

	// A value equal to the root (relative path ".") is walked too: the root
	// is compared again, so a value is refused even if the root's own check
	// were passed. The control: with no identity match it is admitted as ".".
	t.Run("value-is-root", func(t *testing.T) {
		r, h := riResolved(t, t.TempDir()), riResolved(t, t.TempDir())
		ri := rowInputRoot{resolved: r, homes: []string{h}}
		stubRowInputSameFile(t, func(a, b string) (bool, error) { return a == r && b == h, nil })
		if _, _, why := rowInputDir(r, ri); !strings.Contains(why, "the same directory as a home directory or one of its ancestors") {
			t.Errorf("a value equal to the root that is a home: got %q", why)
		}
		stubRowInputSameFile(t, func(a, b string) (bool, error) { return false, nil })
		if _, rel, why := rowInputDir(r, ri); why != "" || rel != "." {
			t.Errorf("control: a value equal to the root: got rel %q, refusal %q", rel, why)
		}
	})

	// A stat error on the root, on a value or on a directory between them
	// refuses: the comparison fails closed. A stat error on a home form (a
	// home that does not exist) reads as not the same file.
	t.Run("stat-error", func(t *testing.T) {
		vr := riResolved(t, t.TempDir())
		riMkdir(t, filepath.Join(vr, "v", "sub"))
		v, sub := filepath.Join(vr, "v"), filepath.Join(vr, "v", "sub")
		ri := rowInputRoot{resolved: vr, homes: []string{riResolved(t, home)}}
		for _, bad := range []string{sub, v, vr} {
			stubRowInputSameFile(t, func(a, b string) (bool, error) {
				if a == bad {
					return false, os.ErrPermission
				}
				return false, nil
			})
			if _, _, why := rowInputDir(sub, ri); !strings.Contains(why, "could not be read to compare it with a home directory") {
				t.Errorf("a stat error on %s: got %q", bad, why)
			}
		}
		stubRowInputSameFile(t, func(a, b string) (bool, error) {
			if a == vr {
				return false, os.ErrPermission
			}
			return false, nil
		})
		wantRefused(t, root, vr, sub, inDir, "the input root could not be read to compare it with a home directory")
		// The real comparison: a home form that does not exist is not a
		// match and not an error.
		stubRowInputSameFile(t, rowInputSameFileReal)
		missing := rowInputRoot{resolved: vr, homes: []string{filepath.Join(t.TempDir(), "absent-home")}}
		if _, _, why := rowInputDir(sub, missing); why != "" {
			t.Errorf("a home that does not exist: got %q", why)
		}
		if _, err := rowInputSameFileReal(filepath.Join(vr, "absent"), vr); err == nil {
			t.Error("a walked path that does not exist: want an error")
		}
	})

	// The data volume with the real comparison, where this host has one
	// (darwin): the account's home spelled through it is the home itself, and
	// the data volume and each of its ancestors is refused as a root.
	t.Run("firmlink", func(t *testing.T) {
		if rowInputDataVolume == "" {
			t.Skip("firmlink: this platform has no data volume")
		}
		u, err := user.Current()
		if err != nil || u.HomeDir == "" {
			t.Skip("firmlink: no account home to compare")
		}
		data := rowInputDataVolume
		spelled := data + u.HomeDir
		fa, errA := os.Stat(spelled)
		fb, errB := os.Stat(u.HomeDir)
		if errA != nil || errB != nil || !os.SameFile(fa, fb) {
			t.Skip("firmlink: this host has no data volume that holds the home under another spelling")
		}
		t.Setenv("HOME", u.HomeDir)
		for _, r := range []string{data, filepath.Dir(data), filepath.Dir(filepath.Dir(data))} {
			wantRefused(t, root, r, spelled, inDir, "the input root is or contains a home directory")
		}
		t.Setenv("HOME", home)
	})

	// The identity rule with the real comparison, where the temporary
	// volume is case-insensitive.
	t.Run("case-volume", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "probe-x"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "PROBE-X")); err != nil {
			t.Skip("case-volume: the temporary volume is case-sensitive, so no directory here has two spellings")
		}
		riMkdir(t, filepath.Join(dir, "Anc", "user"), filepath.Join(dir, "Anc", "data"))
		t.Setenv("HOME", filepath.Join(dir, "Anc", "user"))
		other := filepath.Join(dir, "ANC")
		if _, inside := relWithin(other, filepath.Join(dir, "Anc", "user")); inside {
			t.Skip("case-volume: this host's path resolution folds case, so spelling alone already refuses")
		}
		wantRefused(t, root, other, filepath.Join(other, "data"), inDir, "the same directory as a home directory or one of its ancestors")
		t.Setenv("HOME", home)
	})

	t.Run("no-value", func(t *testing.T) {
		t.Setenv(inDir, "")
		if err := os.Unsetenv(inDir); err != nil {
			t.Fatal(err)
		}
		t.Setenv(dsnName, "")
		if err := os.Unsetenv(dsnName); err != nil {
			t.Fatal(err)
		}
		_, out := inputRows(t, root, ir,
			[2]string{inDirCell, `test -d "$` + inDir + `"`},
			[2]string{dsnCell, `test -n "$` + dsnName + `"`})
		wantRow(t, out, "1", "could-not-run", "the row's host tag declares "+inDir+", but this run has no value for it")
		wantRow(t, out, "2", "could-not-run", "the row's service tag declares "+dsnName+", but this run has no value for it")
	})
}

// regression: statusgen/50
// TestRowInputMapShape: a map passes re-serialised with sorted keys and
// resolved paths, HTML escaping off; every malformed map refuses whole.
func TestRowInputMapShape(t *testing.T) {
	root, _ := admittedFixture(t, true)
	rowInputHomes(t)
	ir := filepath.Join(t.TempDir(), "a<b>&c")
	odd := filepath.Join(ir, "x\u2028y")
	riMkdir(t, filepath.Join(ir, "one"), filepath.Join(ir, "two"), odd)
	riSymlink(t, filepath.Join(ir, "one"), filepath.Join(ir, "via"))
	if err := os.WriteFile(filepath.Join(ir, "f.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	ck := admittedInputRoot(ir)
	if ck.refusal != "" {
		t.Fatalf("the fixture root is refused: %s", ck.refusal)
	}
	got, origin, why := rowInputMap(`{"two":"`+filepath.Join(ir, "two")+`","one":"`+filepath.Join(ir, "via")+`"}`, ck)
	if want := `{"one":"` + ck.resolved + `/one","two":"` + ck.resolved + `/two"}`; why != "" || got != want {
		t.Errorf("valid map: got %q (%s), want %q", got, why, want)
	}
	if origin != "{one:<input-root>/one,two:<input-root>/two}" {
		t.Errorf("valid map origin: got %q", origin)
	}

	// Through a row: the echo shows <input-root> for the root holding <, >
	// and &, and before the escaped U+2028 below it.
	t.Setenv(inMap, `{"one":"`+filepath.Join(ir, "one")+`","odd":"`+odd+`"}`)
	_, out := inputRows(t, root, ir, [2]string{inMapCell, `printf '%s\n' "$` + inMap + `"`})
	want := hashOutput([]byte(`{"odd":"<input-root>/x\u2028y","one":"<input-root>/one"}` + "\n"))
	wantRow(t, out, "1", "pass", "sha256:"+want, "origin: "+inMap+"=map:{odd:<input-root>/x\u2028y,one:<input-root>/one}")
	if strings.Contains(out, ir) || strings.Contains(out, `\u003c`) {
		t.Errorf("the root reached verifyrun's output:\n%s", out)
	}

	good := `"one":"` + filepath.Join(ir, "one") + `"`
	nine := "{"
	for i, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		if i > 0 {
			nine += ","
		}
		nine += `"` + k + `":"` + filepath.Join(ir, "one") + `"`
	}
	nine += "}"
	for _, c := range []struct{ name, value, why string }{
		{"array", `[]`, "not one JSON object"},
		{"string", `"x"`, "not one JSON object"},
		{"empty", ``, "not one JSON object"},
		{"trailing", `{` + good + `} {}`, "not one JSON object"},
		{"duplicate key", `{` + good + `,` + good + `}`, "names one key twice"},
		{"nine entries", nine, "more than 8 entries"},
		{"bad key", `{` + good + `,"-x":"` + filepath.Join(ir, "two") + `"}`, "lower-case alias"},
		{"long key", `{"abcdefghijklmnopq":"` + filepath.Join(ir, "two") + `"}`, "lower-case alias"},
		{"upper-case key", `{` + good + `,"SRC-1":"` + filepath.Join(ir, "two") + `"}`, "lower-case alias"},
		{"non-string value", `{` + good + `,"two":1}`, "not a string"},
		{"file entry", `{` + good + `,"two":"` + filepath.Join(ir, "f.txt") + `"}`, "is not a directory"},
		{"out-of-root entry", `{` + good + `,"two":"` + outside + `"}`, "not inside the input root"},
	} {
		if got, _, why := rowInputMap(c.value, ck); !strings.Contains(why, c.why) || got != "" {
			t.Errorf("%s: got %q, refusal %q, want a refusal naming %q", c.name, got, why, c.why)
		}
	}
	// One refused map through a row: could-not-run, nothing echoed.
	t.Setenv(inMap, `{`+good+`,"two":"`+outside+`"}`)
	_, out = inputRows(t, root, ir, [2]string{inMapCell, `printf '%s\n' "$` + inMap + `"`})
	wantRow(t, out, "1", "could-not-run", inMap, "not inside the input root")
	if strings.Contains(out, outside) || strings.Contains(out, ir) {
		t.Errorf("a refused map's value reached verifyrun's output:\n%s", out)
	}
}

// regression: statusgen/50
// TestRowInputNameDeny: the lint and, separately, admission with the lint
// bypassed refuse every name outside the namespace, every credential-shaped
// name inside it and every name the run already passes.
func TestRowInputNameDeny(t *testing.T) {
	rowInputHomes(t)
	ir := t.TempDir()
	riMkdir(t, filepath.Join(ir, "real"))
	ck := admittedInputRoot(ir)
	if ck.refusal != "" {
		t.Fatalf("the fixture root is refused: %s", ck.refusal)
	}
	old := admittedRowPassNames
	admittedRowPassNames = append(slices.Clone(old), "ASSAY_INPUT_FIXTURE_PASSED")
	t.Cleanup(func() { admittedRowPassNames = old })
	value := filepath.Join(ir, "real")
	admit := func(name string) rowPathInputs {
		return admittedRowPathInputs([]rowPathDecl{{name: name, kind: rowInputKindDir}}, []string{name + "=" + value}, &ck)
	}
	lint := func(name string) []string {
		return rowEnvProblems(t, envHeader, envSep, "| 1 | check | host:fixtures:"+name+"=dir | `true` | exit 0 |")
	}
	for _, name := range []string{
		"PATH", "LD_PRELOAD", "GIT_DIR", "GH_HOST", "DOCKER_CONFIG", "GNUPGHOME", "CLOUDSDK_CONFIG",
		"AZURE_CONFIG_DIR", "ASSAY_CONFIG_HOME", "ASSAY_TEST_FIXTURE_DIR", "DEVENV_FIXTURE_DIR",
		"ASSAY_DELIVERY_SHA", admittedReplayInputVar, "ASSAY_INPUT_", "ASSAY_INPUT_lower",
		"ASSAY_INPUT_FIXTURE_TOKEN", "ASSAY_INPUT_SECRET_DIR", "ASSAY_INPUT_PASSWORD_DIR",
		"ASSAY_INPUT_CREDENTIAL_DIR", "ASSAY_INPUT_PRIVATE_DIR", "ASSAY_INPUT_SIGNING_KEY",
		"USER", "ASSAY_INPUT_FIXTURE_PASSED",
	} {
		if probs := lint(name); len(probs) == 0 || !strings.Contains(strings.Join(probs, "\n"), "statusgen/50") {
			t.Errorf("lint: %s: got %v, want a statusgen/50 PROBLEM", name, probs)
		}
		if p := admit(name); !strings.Contains(p.refusal, name+", which this run refuses") || len(p.env) > 0 {
			t.Errorf("admission: %s: got %+v, want a refusal and nothing passed", name, p)
		}
	}
	if probs := lint(inDir); len(probs) != 0 {
		t.Errorf("lint: %s: got %v, want none", inDir, probs)
	}
	if p := admit(inDir); p.refusal != "" || !slices.Equal(p.env, []string{inDir + "=" + riResolved(t, value)}) {
		t.Errorf("admission: %s: got %+v, want it passed", inDir, p)
	}
	// An inherited environment carrying the name twice refuses, even when
	// both values would pass: which one the row would read is not settled.
	dup := admittedRowPathInputs([]rowPathDecl{{name: inDir, kind: rowInputKindDir}},
		[]string{inDir + "=" + value, inDir + "=" + value}, &ck)
	if !strings.Contains(dup.refusal, "the inherited environment carries it more than once") || len(dup.env) > 0 {
		t.Errorf("admission: inherited twice: got %+v, want a refusal and nothing passed", dup)
	}
	// A name declared twice refuses at admission with the lint bypassed.
	twice := admittedRowPathInputs([]rowPathDecl{{name: inDir, kind: rowInputKindDir}, {name: inDir, kind: rowInputKindMap}},
		[]string{inDir + "=" + value}, &ck)
	if !strings.Contains(twice.refusal, "it is declared twice") || len(twice.env) > 0 {
		t.Errorf("admission: declared twice: got %+v, want a refusal and nothing passed", twice)
	}
}

// rowInputNS is the namespace TestRowInputToolReads keeps unread.
const rowInputNS = "ASSAY_INPUT_"

// rowInputRead is one match the structural test finds: a file, the function
// it sits in ("(package)" outside any), and its kind (literal, constant,
// prefix or shell).
type rowInputRead struct{ file, fn, kind string }

// rowInputConst returns the string value of a constant expression: a string
// literal, a known constant, a parenthesis or a `+` of those.
func rowInputConst(e ast.Expr, consts map[string]string) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(x.Value)
		return s, err == nil
	case *ast.Ident:
		s, ok := consts[x.Name]
		return s, ok
	case *ast.ParenExpr:
		return rowInputConst(x.X, consts)
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return "", false
		}
		a, ok := rowInputConst(x.X, consts)
		if !ok {
			return "", false
		}
		b, ok := rowInputConst(x.Y, consts)
		return a + b, ok
	}
	return "", false
}

// rowInputGoReads finds, in one package's files (display path to parsed
// file), every string literal or named constant whose value starts with the
// namespace and every strings prefix match whose prefix is a non-empty
// prefix of it. Constants are resolved across the package's files.
func rowInputGoReads(files map[string]*ast.File) []rowInputRead {
	consts := map[string]string{}
	for range 4 {
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				if gd, ok := n.(*ast.GenDecl); ok && gd.Tok == token.CONST {
					for _, sp := range gd.Specs {
						vs := sp.(*ast.ValueSpec)
						for i, name := range vs.Names {
							if i < len(vs.Values) {
								if s, ok := rowInputConst(vs.Values[i], consts); ok {
									consts[name.Name] = s
								}
							}
						}
					}
				}
				return true
			})
		}
	}
	var out []rowInputRead
	for path, f := range files {
		for _, d := range f.Decls {
			fn := "(package)"
			if fd, ok := d.(*ast.FuncDecl); ok {
				fn = fd.Name.Name
			}
			ast.Inspect(d, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.BasicLit:
					if s, ok := rowInputConst(x, nil); ok && strings.HasPrefix(s, rowInputNS) {
						out = append(out, rowInputRead{path, fn, "literal"})
					}
				case *ast.Ident:
					if s, ok := consts[x.Name]; ok && strings.HasPrefix(s, rowInputNS) {
						out = append(out, rowInputRead{path, fn, "constant"})
					}
				case *ast.CallExpr:
					sel, ok := x.Fun.(*ast.SelectorExpr)
					if !ok || len(x.Args) != 2 {
						return true
					}
					if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "strings" ||
						!slices.Contains([]string{"HasPrefix", "CutPrefix", "TrimPrefix"}, sel.Sel.Name) {
						return true
					}
					if p, ok := rowInputConst(x.Args[1], consts); ok && p != "" && strings.HasPrefix(rowInputNS, p) {
						out = append(out, rowInputRead{path, fn, "prefix"})
					}
				}
				return true
			})
		}
	}
	return out
}

// rowInputParseDir parses the given Go files (repository-relative display
// path to file path) of one directory, grouped by package name.
func rowInputParseDir(t *testing.T, paths map[string]string) []map[string]*ast.File {
	t.Helper()
	fset := token.NewFileSet()
	byPkg := map[string]map[string]*ast.File{}
	for display, p := range paths {
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", display, err)
		}
		if byPkg[f.Name.Name] == nil {
			byPkg[f.Name.Name] = map[string]*ast.File{}
		}
		byPkg[f.Name.Name][display] = f
	}
	var out []map[string]*ast.File
	for _, files := range byPkg {
		out = append(out, files)
	}
	return out
}

// rowInputAllowed reads rowinput_reads.txt: one `<file> <function> — <reason>`
// entry per line, # comments and blank lines ignored.
func rowInputAllowed(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile("rowinput_reads.txt")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	for i, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 4 || f[2] != "—" {
			t.Fatalf("rowinput_reads.txt:%d: want `<file> <function> — <reason>`, got %q", i+1, l)
		}
		allowed[f[0]+" "+f[1]] = true
	}
	return allowed
}

// regression: statusgen/50
// TestRowInputToolReads: no Go source of any module and no tracked `.sh`
// file outside testdata/ reads the ASSAY_INPUT_ namespace, except the
// committed list's sites, and every list entry still matches; each planted
// fixture under testdata/rowinput/ is flagged.
func TestRowInputToolReads(t *testing.T) {
	ls, err := exec.Command("git", "-C", "..", "ls-files", "-z", "--", "*go.mod", "*.go", "*.sh").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	testdata := func(p string) bool { return slices.Contains(strings.Split(p, "/"), "testdata") }
	var mods []string
	dirs := map[string]map[string]string{}
	var shells []string
	for _, p := range strings.Split(strings.TrimRight(string(ls), "\x00"), "\x00") {
		switch {
		case p == "" || testdata(p):
		case filepath.Base(p) == "go.mod":
			mods = append(mods, filepath.Dir(p))
		case strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go"):
			if dirs[filepath.Dir(p)] == nil {
				dirs[filepath.Dir(p)] = map[string]string{}
			}
			dirs[filepath.Dir(p)][p] = filepath.Join("..", p)
		case strings.HasSuffix(p, ".sh"):
			shells = append(shells, p)
		}
	}
	if len(mods) < 2 || len(dirs) == 0 || len(shells) == 0 {
		t.Fatalf("the repository listing looks empty: %d modules, %d package directories, %d scripts", len(mods), len(dirs), len(shells))
	}
	covered := map[string]bool{}
	var loose []string
	var found []rowInputRead
	for dir, paths := range dirs {
		mod := ""
		for _, m := range mods {
			if (m == "." || dir == m || strings.HasPrefix(dir, m+"/")) && len(m) >= len(mod) {
				mod = m
			}
		}
		if mod == "" {
			// A standalone `go run` script: scanned all the same.
			loose = append(loose, dir)
		} else {
			covered[mod] = true
		}
		for _, files := range rowInputParseDir(t, paths) {
			found = append(found, rowInputGoReads(files)...)
		}
	}
	for _, p := range shells {
		b, err := os.ReadFile(filepath.Join("..", p))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), rowInputNS) {
			found = append(found, rowInputRead{p, "(script)", "shell"})
		}
	}
	slices.Sort(loose)
	t.Logf("scanned %d package directories in %d of %d modules (plus standalone %v) and %d scripts", len(dirs), len(covered), len(mods), loose, len(shells))
	for _, m := range mods {
		if !covered[m] {
			t.Logf("module %s holds no non-test Go source outside testdata/", m)
		}
	}
	allowed := rowInputAllowed(t)
	seen := map[string]bool{}
	for _, r := range found {
		key := r.file + " " + r.fn
		seen[key] = true
		if !allowed[key] || r.kind == "shell" {
			t.Errorf("%s: %s reads the %s namespace (%s match), and it is not on rowinput_reads.txt", r.file, r.fn, rowInputNS, r.kind)
		}
	}
	for key := range allowed {
		if !seen[key] {
			t.Errorf("rowinput_reads.txt lists %s, which no longer matches: drop the entry", key)
		}
	}

	// Each planted fixture is flagged, with its kind.
	for file, kind := range map[string]string{
		"literal.go":  "literal",
		"constant.go": "constant",
		"prefix.go":   "prefix",
		"read.sh":     "shell",
	} {
		p := filepath.Join("testdata", "rowinput", "reads", file)
		var got []rowInputRead
		if kind == "shell" {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(b), rowInputNS) {
				got = append(got, rowInputRead{p, "(script)", "shell"})
			}
		} else {
			for _, files := range rowInputParseDir(t, map[string]string{p: p}) {
				got = append(got, rowInputGoReads(files)...)
			}
		}
		if !slices.ContainsFunc(got, func(r rowInputRead) bool { return r.kind == kind && !allowed[r.file+" "+r.fn] }) {
			t.Errorf("planted fixture %s: got %v, want an unlisted %s match", p, got, kind)
		}
	}
}

// regression: statusgen/50
// TestRowInputLint: a well-formed host declaration lints clean; a missing
// kind, an unknown kind, names on a bare host cell, a duplicate and a
// check:ci row with a declaration are each a PROBLEM; a service declaration
// lints as before.
func TestRowInputLint(t *testing.T) {
	row := func(class, cell string) string { return "| 1 | " + class + " | " + cell + " | `true` | exit 0 |" }
	if probs := rowEnvProblems(t, envHeader, envSep,
		row("check", "host:fixtures:"+inDir+"=dir,"+inMap+"=map")); len(probs) != 0 {
		t.Fatalf("well-formed host declaration: got %v, want none", probs)
	}
	for _, c := range []struct {
		class, cell string
		fragments   []string
	}{
		{"check", "host:fixtures:" + inDir, []string{inDir, "without a kind", "statusgen/50"}},
		{"check", "host:fixtures:" + inDir + "=", []string{"without a kind"}},
		{"check", "host:fixtures:" + inDir + "=file", []string{inDir, `kind "file"`, "statusgen/50"}},
		{"check", "host::" + inDir + "=dir", []string{"bare `host` cell carries no names", "statusgen/50"}},
		{"check", "host:" + inDir + "=dir", []string{"bare `host` cell carries no names", "statusgen/50"}},
		{"check", "host:fixtures:" + inDir + "=dir," + inDir + "=map", []string{inDir, "twice", "statusgen/50"}},
		{"check:ci", inDirCell, []string{"check:ci", "issue #6065"}},
	} {
		wantOneEnvProblem(t, rowEnvProblems(t, envHeader, envSep, row(c.class, c.cell)), c.fragments...)
	}
	// A kind-less entry is still judged by name: an out-of-namespace name
	// is named in the one problem, not only the missing kind; an in-namespace
	// name is not.
	wantOneEnvProblem(t, rowEnvProblems(t, envHeader, envSep, row("check", "host:fixtures:FIXTURE_DIR")),
		"without a kind", `As a path input "FIXTURE_DIR" would also be refused`, "outside the path-input namespace")
	if probs := rowEnvProblems(t, envHeader, envSep, row("check", "host:fixtures:"+inDir)); len(probs) != 1 || strings.Contains(probs[0], "would also be refused") {
		t.Errorf("kind-less in-namespace entry: got %q, want one problem naming no name refusal", probs)
	}
	if probs := rowEnvProblems(t, envHeader, envSep, row("check", "host:fixtures:"+inDir+"=dir,"+inDir)); len(probs) != 2 || !strings.Contains(probs[1], "twice") {
		t.Errorf("a kind-less repeat of a declared name: got %q, want the missing kind and the duplicate", probs)
	}
	if probs := rowEnvProblems(t, envHeader, envSep, row("check", dsnCell)); len(probs) != 0 {
		t.Errorf("service declaration: got %v, want none", probs)
	}
	wantOneEnvProblem(t, rowEnvProblems(t, envHeader, envSep, row("check", "tree:x:"+inDir+"=dir")),
		"only a `service:<name>` environment may carry declared names")
}

// regression: statusgen/50
// TestRowInputContainerLane: in the container-netns lane a row declaring
// path inputs is could-not-run with the host-only note and never runs; the
// same row on the host lane passes.
func TestRowInputContainerLane(t *testing.T) {
	stubIfaces(t, netnoneIfaces)
	rowInputHomes(t)
	ir := t.TempDir()
	riMkdir(t, filepath.Join(ir, "real"))
	ck := admittedInputRoot(ir)
	plan := declaredRunPlan(t, resolveShellPlan())
	plan.inputRoot = &ck
	plan.inherited = append(plan.inherited, inDir+"="+filepath.Join(ir, "real"))
	marker := filepath.Join(t.TempDir(), "ran")
	v := declaredTable(
		[4]string{"1", inDirCell, "touch " + marker, "exit 0"},
		[4]string{"2", "host:fixtures", "true", "exit 0"})
	run := func(sandbox string) []witness {
		ws := runWitnessesSandboxed(plan, sandbox, t.TempDir(), withRowDeclared(briefVerifyRows(v), v), "assay-verifier-app[bot]", "", r51Tree, r51Date, time.Minute, false)
		if len(ws) != 2 {
			t.Fatalf("got %d witnesses, want 2", len(ws))
		}
		return ws
	}
	ws := run(sandboxContainerNetns)
	if ws[0].State != stateCouldNotRun || !strings.Contains(ws[0].Note, "admitted on the host lane only") {
		t.Errorf("container lane, declaring row: %+v", ws[0])
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the declaring row ran in the container lane")
	}
	if ws[1].State != statePass {
		t.Errorf("container lane, row without path inputs: %+v", ws[1])
	}
	ws = run(sandboxUnshare)
	if ws[0].State != statePass || !strings.Contains(ws[0].Note, "origin: "+inDir+"=dir:<input-root>/real") {
		t.Errorf("host lane, declaring row: %+v", ws[0])
	}
}

// regression: statusgen/50
// TestRowInputFlow: verifyrun end to end. A host row testing a directory
// below its declared input passes with --input-root and is could-not-run
// without it; a row running the committed helper script, which reads a dir
// and a map input its command never names, passes with both origin lines.
// The lint, the reader and the witness agree on the declarations.
func TestRowInputFlow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX rows")
	}
	root, _ := admittedFixture(t, true)
	rowInputHomes(t)
	helper, err := filepath.Abs(filepath.Join("testdata", "rowinput", "flow-helper.sh"))
	if err != nil {
		t.Fatal(err)
	}
	const flowDir, flowMap = "ASSAY_INPUT_FLOW_DIR", "ASSAY_INPUT_FLOW_MAP"
	ir := t.TempDir()
	riMkdir(t, filepath.Join(ir, "dir", "sub"), filepath.Join(ir, "co", "one"), filepath.Join(ir, "co", "two"))
	if err := os.WriteFile(filepath.Join(ir, "dir", "marker.txt"), []byte("marker\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(flowDir, filepath.Join(ir, "dir"))
	t.Setenv(flowMap, `{"two":"`+filepath.Join(ir, "co", "two")+`","one":"`+filepath.Join(ir, "co", "one")+`"}`)
	cell1 := "host:fixtures:" + flowDir + "=dir"
	cell2 := "host:fixtures:" + flowDir + "=dir," + flowMap + "=map"
	rows := [][2]string{
		{cell1, `test -d "$` + flowDir + `/sub"`},
		{cell2, "sh " + helper},
	}
	if probs := rowEnvProblems(t, envHeader, envSep,
		"| 1 | check | "+cell1+" | `true` | exit 0 |", "| 2 | check | "+cell2+" | `true` | exit 0 |"); len(probs) != 0 {
		t.Fatalf("lint: got %v, want none", probs)
	}
	if got := rowEnvPathInputs(cell2); !slices.Equal(got, []rowPathDecl{{flowDir, "dir"}, {flowMap, "map"}}) {
		t.Fatalf("reader: got %v", got)
	}
	dirOrigin := flowDir + "=dir:<input-root>/dir"
	_, out := inputRows(t, root, ir, rows...)
	wantRow(t, out, "1", "pass", "origin: "+dirOrigin)
	wantRow(t, out, "2", "pass", "origin: "+dirOrigin+", "+flowMap+"=map:{one:<input-root>/co/one,two:<input-root>/co/two}")
	if strings.Contains(out, ir) {
		t.Errorf("the root reached verifyrun's output:\n%s", out)
	}
	_, out = inputRows(t, root, "", rows...)
	wantRow(t, out, "1", "could-not-run", "the run names no --input-root")
	wantRow(t, out, "2", "could-not-run", "the run names no --input-root")
}

// regression: statusgen/50
// TestRowInputRootNotAdmitted: --input-root outside an admitted run is not
// ignored silently; the run says once that it checks nothing against it.
func TestRowInputRootNotAdmitted(t *testing.T) {
	root, _ := admittedFixture(t, false)
	rowInputHomes(t)
	ir := t.TempDir()
	note := "--input-root is read only by an admitted run"
	if _, out := inputRows(t, root, ir, [2]string{"host", "true"}); !strings.Contains(out, note) {
		t.Errorf("not admitted, --input-root given: want %q, got %q", note, out)
	}
	if _, out := inputRows(t, root, "", [2]string{"host", "true"}); strings.Contains(out, note) {
		t.Errorf("not admitted, no --input-root: want no notice, got %q", out)
	}
}
