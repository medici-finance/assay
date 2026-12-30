package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// roFixture writes a tiny shell-suite tree and a spec over it. The suite reads
// only the answer line, so the control and the first mutation are caught and
// the unit mutation survives: both real verdicts are reachable.
func roFixture(t *testing.T, mutations []Mutation) (root, specPath string) {
	t.Helper()
	root = t.TempDir()
	writeFiles(t, root, map[string]string{"data/value.txt": "answer=42\nunit=cm\n"})
	s := spec{
		Root:      root,
		Test:      "grep -q '^answer=42$' data/value.txt",
		Control:   Mutation{Name: "control: answer moves", File: "data/value.txt", Old: "answer=42", New: "answer=41"},
		Mutations: mutations,
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	specPath = filepath.Join(t.TempDir(), "spec.json")
	if err := os.WriteFile(specPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return root, specPath
}

// makeReadOnly strips every write bit under root and reports whether the tree
// really refuses a write afterwards (a superuser ignores the mode bits).
func makeReadOnly(t *testing.T, root string) bool {
	t.Helper()
	var dirs []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		return os.Chmod(p, 0o444)
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := os.Chmod(dirs[i], 0o555); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, d := range dirs {
			_ = os.Chmod(d, 0o755)
		}
	})
	f, err := os.OpenFile(filepath.Join(root, "data", "value.txt"), os.O_WRONLY, 0)
	if err == nil {
		_ = f.Close()
		return false
	}
	return true
}

func sweepOut(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

// A read-only source tree must not discard the run: the sweep goes through an
// isolated copy and reaches the same real verdicts a writable tree gives,
// byte for byte, and the source is left untouched. It covers both in-place
// routes, the default -j 1 and -j 2 with a single mutation, and a parallel
// sweep whose copies inherit the source's read-only modes.
//
// regression: #9274
func TestReadOnlyTreeSweeps(t *testing.T) {
	both := []Mutation{
		{Name: "answer changes", File: "data/value.txt", Old: "answer=42", New: "answer=43"},
		{Name: "unit changes", File: "data/value.txt", Old: "unit=cm", New: "unit=mm"},
	}
	one := []Mutation{both[1]}
	for _, tc := range []struct {
		name string
		ms   []Mutation
		args []string
		want string
	}{
		{"j1", both, nil, "Totals: 1 caught, 1 NOT CAUGHT, 0 could-not-mutate."},
		{"j2", both, []string{"-j", "2"}, "Totals: 1 caught, 1 NOT CAUGHT, 0 could-not-mutate."},
		{"j2-single", one, []string{"-j", "2"}, "Totals: 0 caught, 1 NOT CAUGHT, 0 could-not-mutate."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, wSpec := roFixture(t, tc.ms)
			wCode, wOut, _ := sweepOut(t, append([]string{"-spec", wSpec}, tc.args...)...)
			if wCode != codeFor(wOut) || !strings.Contains(wOut, tc.want) {
				t.Fatalf("writable tree: exit %d\n%s", wCode, wOut)
			}

			root, spec := roFixture(t, tc.ms)
			if !makeReadOnly(t, root) {
				t.Skip("the tree stays writable after chmod (running as a superuser); could not check the read-only route")
			}
			code, out, errOut := sweepOut(t, append([]string{"-spec", spec}, tc.args...)...)
			if code != wCode {
				t.Fatalf("read-only tree: exit %d, want that of the writable one\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}
			if out != wOut {
				t.Fatalf("read-only verdicts differ from the writable tree's:\n%s\nwant:\n%s", out, wOut)
			}
			if !strings.Contains(errOut, "cannot be edited in place") {
				t.Fatalf("stderr does not say the sweep left the tree:\n%s", errOut)
			}
			got, err := os.ReadFile(filepath.Join(root, "data", "value.txt"))
			if err != nil || string(got) != "answer=42\nunit=cm\n" {
				t.Fatalf("source changed: %q %v", got, err)
			}
		})
	}
}

// The copy does not loosen the restore invariant: a planted file the copy
// still cannot write makes the control COULD_NOT_MUTATE and discards the run.
// The suite here really catches the control, so the run is broken only
// because the write failed in the copy: with Isolate ignored, the sweep runs
// in the writable source, the control is caught, and this test fails.
//
// regression: #9274
func TestIsolatedCopyStillBreaks(t *testing.T) {
	// The superuser check probes a sentinel of its own, before the run, so
	// a harness that loosens the planted file cannot turn a failure into a
	// skip (correctness review C1).
	if !modeBitsBind(t) {
		t.Skip("a 0444 file stays writable (superuser); could not check")
	}
	src, path := writeSrc(t, "v.txt", "answer=42\n")
	var probe string
	inSource := false
	h := &Harness{
		Root:    src,
		Isolate: true,
		Test: func(root string) bool {
			if root == src {
				inSource = true
			}
			got, err := os.ReadFile(filepath.Join(root, "v.txt"))
			return err != nil || string(got) != "answer=42\n"
		},
		Control: Mutation{Name: "control", File: "v.txt", Old: "answer=42", New: "answer=41"},
		Workspace: func(int) (string, func(), error) {
			dir := t.TempDir()
			probe = filepath.Join(dir, "v.txt")
			if err := os.WriteFile(probe, []byte("answer=42\n"), 0o444); err != nil {
				return "", nil, err
			}
			return dir, nil, nil
		},
	}
	rep := h.Run()
	if inSource {
		t.Fatalf("the suite ran in the source tree, not in the isolated copy:\n%s", rep.Summary())
	}
	if !rep.Broken || !strings.Contains(rep.Summary(), "HARNESS BROKEN") {
		t.Fatalf("an unwritable planted file in the copy must discard the run:\n%s", rep.Summary())
	}
	// runOne reports the failed write, or the failed restore that follows it,
	// for the copy's file; either way it names that file.
	why := rep.BrokenReason
	if !strings.Contains(why, "positive control could not be validated") ||
		!strings.Contains(why, "write "+probe) && !strings.Contains(why, "restore "+probe) {
		t.Fatalf("the run must break on the failed write or restore in the copy, got: %s", why)
	}
	if got, _ := os.ReadFile(path); string(got) != "answer=42\n" {
		t.Fatalf("source changed: %q", got)
	}
}

// A planted file reached through a symlink that leads out of the tree must
// not be loosened or written through the copy: copyTree keeps the link text,
// so the copy's link still names the original. Provisioning refuses, the run
// is HARNESS BROKEN as it was before #9274, and the outside file keeps its
// mode and bytes and never holds a mutant. Both shapes are covered: the file
// itself is an absolute symlink, and its directory is one. A read-only file
// inside the tree (ro.txt) sends the run into the copy: an outside file alone
// is left to the in-place sweep (TestWritableTreeInPlace).
//
// regression: #9274 (security review S1)
func TestSymlinkOutsideCopyRefused(t *testing.T) {
	const orig = "answer=42\nunit=cm\n"
	for _, shape := range []string{"file-link", "dir-link"} {
		t.Run(shape, func(t *testing.T) {
			outDir := t.TempDir()
			outside := filepath.Join(outDir, "value.txt")
			if err := os.WriteFile(outside, []byte(orig), 0o444); err != nil {
				t.Fatal(err)
			}
			if f, err := os.OpenFile(outside, os.O_WRONLY, 0); err == nil {
				_ = f.Close()
				t.Skip("a 0444 file stays writable (superuser); could not check")
			}
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "ro.txt"), []byte("ro=1\n"), 0o444); err != nil {
				t.Fatal(err)
			}
			if shape == "file-link" {
				if err := os.Mkdir(filepath.Join(root, "data"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(root, "data", "value.txt")); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Symlink(outDir, filepath.Join(root, "data")); err != nil {
				t.Fatal(err)
			}
			seen := filepath.Join(t.TempDir(), "seen.log")
			s := spec{
				Root:    root,
				Test:    "cat data/value.txt >> '" + seen + "'; grep -q '^answer=42$' data/value.txt",
				Control: Mutation{Name: "control: answer moves", File: "data/value.txt", Old: "answer=42", New: "answer=41"},
				Mutations: []Mutation{
					{Name: "answer changes", File: "data/value.txt", Old: "answer=42", New: "answer=43"},
					{Name: "unit changes", File: "data/value.txt", Old: "unit=cm", New: "unit=mm"},
					{Name: "read-only file", File: "ro.txt", Old: "ro=1", New: "ro=2"},
				},
			}
			raw, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			specPath := filepath.Join(t.TempDir(), "spec.json")
			if err := os.WriteFile(specPath, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			code, out, errOut := sweepOut(t, "-spec", specPath)
			info, err := os.Stat(outside)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o444 {
				t.Errorf("outside file mode is %o after the run, want 444", info.Mode().Perm())
			}
			if got, _ := os.ReadFile(outside); string(got) != orig {
				t.Errorf("outside file changed: %q", got)
			}
			if log, _ := os.ReadFile(seen); strings.Contains(string(log), "answer=41") ||
				strings.Contains(string(log), "answer=43") || strings.Contains(string(log), "unit=mm") {
				t.Errorf("the outside file held a mutant while the suite ran:\n%s", log)
			}
			if code != 2 || !strings.Contains(out, "HARNESS BROKEN") ||
				!strings.Contains(out, "resolves outside the isolated copy") {
				t.Errorf("exit %d, want 2 and HARNESS BROKEN\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}
		})
	}
}

// A file outside the tree cannot be isolated by copying the tree, so the
// probe leaves it alone and the sweep behaves as it always did.
func TestUnwritableOutsideTreeKept(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}
	if f, err := unwritableFile(root, []string{outside, "missing.txt"}); f != "" {
		t.Fatalf("unwritableFile = %q (%v), want none", f, err)
	}
}

// modeBitsBind reports whether a 0444 file refuses a write here. A superuser
// ignores the mode bits, and then the read-only routes cannot be checked. It
// probes a sentinel of its own, never a file the code under test handles.
func modeBitsBind(t *testing.T) bool {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sentinel")
	if err := os.WriteFile(p, []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(p, os.O_WRONLY, 0)
	if err == nil {
		_ = f.Close()
		return false
	}
	return true
}

// writeSpec writes s as a spec file and returns its path.
func writeSpec(t *testing.T, s spec) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "spec.json")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// A tree whose files are all writable is swept in place, as before #9274:
// the suite runs in the tree itself and no copy is announced. A spec `file`
// that no copy of the tree could make writable stays one COULD_NOT_MUTATE
// mutation in a healthy run instead of sending the run into a copy
// (correctness review C2): a directory, and an in-tree symlink (absolute,
// relative, or a directory link) to a read-only file outside the tree. The
// outside file keeps its mode and bytes.
//
// regression: #9274 (correctness review C2)
func TestWritableTreeInPlace(t *testing.T) {
	answer := Mutation{Name: "answer changes", File: "data/value.txt", Old: "answer=42", New: "answer=43"}
	dirFile := Mutation{Name: "names a directory", File: "data", Old: "a", New: "b"}
	viaLink := Mutation{Name: "via an outside link", File: "ext", Old: "answer=42", New: "answer=43"}
	viaDir := Mutation{Name: "via an outside dir", File: "lnk/value.txt", Old: "answer=42", New: "answer=43"}
	oneCNM := []string{"COULD_NOT_MUTATE", "Totals: 1 caught, 0 NOT CAUGHT, 1 could-not-mutate."}
	for _, tc := range []struct {
		name string
		link string // "", "abs", "rel" or "dir": how the tree reaches the outside file
		ms   []Mutation
		want []string
	}{
		{"plain", "", []Mutation{answer}, []string{"Totals: 1 caught, 0 NOT CAUGHT, 0 could-not-mutate."}},
		{"dir-file", "", []Mutation{answer, dirFile}, oneCNM},
		{"link-abs", "abs", []Mutation{answer, viaLink}, oneCNM},
		{"link-rel", "rel", []Mutation{answer, viaLink}, oneCNM},
		{"link-dir", "dir", []Mutation{answer, viaDir}, oneCNM},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{"data/value.txt": "answer=42\nunit=cm\n"})
			var outside string
			if tc.link != "" {
				if !modeBitsBind(t) {
					t.Skip("a 0444 file stays writable (superuser); could not check")
				}
				outDir := t.TempDir()
				outside = filepath.Join(outDir, "value.txt")
				if err := os.WriteFile(outside, []byte("answer=42\n"), 0o444); err != nil {
					t.Fatal(err)
				}
				at, name := outside, "ext"
				switch tc.link {
				case "rel":
					rel, err := filepath.Rel(root, outside)
					if err != nil {
						t.Fatal(err)
					}
					at = rel
				case "dir":
					at, name = outDir, "lnk"
				}
				if err := os.Symlink(at, filepath.Join(root, name)); err != nil {
					t.Fatal(err)
				}
			}
			realRoot, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}
			cwds := filepath.Join(t.TempDir(), "cwd.log")
			code, out, errOut := sweepOut(t, "-spec", writeSpec(t, spec{
				Root:      root,
				Test:      "pwd -P >> '" + cwds + "'; grep -q '^answer=42$' data/value.txt",
				Control:   Mutation{Name: "control: answer moves", File: "data/value.txt", Old: "answer=42", New: "answer=41"},
				Mutations: tc.ms,
			}))
			if outside != "" {
				info, err := os.Stat(outside)
				if err != nil {
					t.Fatal(err)
				}
				if got, _ := os.ReadFile(outside); string(got) != "answer=42\n" || info.Mode().Perm() != 0o444 {
					t.Errorf("the outside file changed: %q, mode %o", got, info.Mode().Perm())
				}
			}
			if code != codeFor(out) || !strings.Contains(out, "Harness healthy") {
				t.Fatalf("exit %d, want that of a healthy run\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Fatalf("report lacks %q:\n%s", w, out)
				}
			}
			if strings.Contains(errOut, "cannot be edited in place") {
				t.Fatalf("a writable tree was sent into a copy:\n%s", errOut)
			}
			log, err := os.ReadFile(cwds)
			if err != nil {
				t.Fatal(err)
			}
			for _, cwd := range strings.Fields(string(log)) {
				if cwd != realRoot {
					t.Fatalf("the suite ran in %s, not in the tree %s", cwd, realRoot)
				}
			}
		})
	}
}

// A `file` under a regular file (data/value.txt/x) names nothing muhar could
// write. In place that is one COULD_NOT_MUTATE mutation; the isolated copy of
// a read-only tree must report it the same way, not discard the run
// (correctness review A4).
//
// regression: #9274 (correctness review A4)
func TestFileUnderFileSkipped(t *testing.T) {
	root, spec := roFixture(t, []Mutation{
		{Name: "answer changes", File: "data/value.txt", Old: "answer=42", New: "answer=43"},
		{Name: "under a file", File: "data/value.txt/x", Old: "a", New: "b"},
	})
	if !makeReadOnly(t, root) {
		t.Skip("the tree stays writable after chmod (running as a superuser); could not check the read-only route")
	}
	code, out, errOut := sweepOut(t, "-spec", spec)
	if code != exitOpen || !strings.Contains(out, "Totals: 1 caught, 0 NOT CAUGHT, 1 could-not-mutate.") {
		t.Fatalf("exit %d, want 3 and one could-not-mutate\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if !strings.Contains(errOut, "cannot be edited in place") {
		t.Fatalf("the read-only tree did not take the copy route:\n%s", errOut)
	}
}

// A planted path under a directory symlink is not "missing" just because
// the file is not there yet: if the link does not resolve, or resolves out
// of the copy, a file that appears there while the suite runs would carry
// every mutant out of the copy. Provisioning refuses both, whether the link
// is absolute or relative, and nothing is written.
//
// regression: #9274 (security review S1)
func TestMissingUnderLinkRefused(t *testing.T) {
	if !modeBitsBind(t) {
		t.Skip("a 0444 file stays writable (superuser); could not check")
	}
	for _, tc := range []struct{ shape, want string }{
		{"absolute", "does not resolve"},
		{"relative", "does not resolve"},
		{"outside-dir", "resolves outside the isolated copy"},
	} {
		shape := tc.shape
		t.Run(shape, func(t *testing.T) {
			tmp := t.TempDir()
			root := t.TempDir()
			seen := filepath.Join(t.TempDir(), "seen.log")
			if err := os.WriteFile(filepath.Join(root, "ctl.txt"), []byte("ok\n"), 0o444); err != nil {
				t.Fatal(err)
			}
			// Each target is where the copy's link would lead: the relative
			// one resolves from the copy, which is made under TMPDIR.
			link, later := filepath.Join(tmp, "out", "later"), filepath.Join(tmp, "out", "later")
			switch shape {
			case "relative":
				link, later = filepath.Join("..", "later"), filepath.Join(tmp, "later")
			case "outside-dir":
				// The link resolves, but the file under it is not there yet.
				if err := os.MkdirAll(later, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(link, filepath.Join(root, "data")); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TMPDIR", tmp)
			code, out, errOut := sweepOut(t, "-spec", writeSpec(t, spec{
				Root: root,
				// The suite creates the link's target on its first run.
				Test: `mkdir -p "$(readlink data)" && { [ -f data/value.txt ] || printf 'answer=42\nunit=cm\n' > data/value.txt; } && ` +
					"cat data/value.txt >> '" + seen + "'; grep -q '^ok$' ctl.txt",
				Control: Mutation{Name: "control: ctl moves", File: "ctl.txt", Old: "ok", New: "no"},
				Mutations: []Mutation{
					{Name: "answer changes", File: "data/value.txt", Old: "answer=42", New: "answer=43"},
					{Name: "unit changes", File: "data/value.txt", Old: "unit=cm", New: "unit=mm"},
				},
			}))
			if log, _ := os.ReadFile(seen); strings.Contains(string(log), "answer=43") || strings.Contains(string(log), "unit=mm") {
				t.Errorf("a mutant was written through the link:\n%s", log)
			}
			if got, err := os.ReadFile(filepath.Join(later, "value.txt")); err == nil && string(got) != "answer=42\nunit=cm\n" {
				t.Errorf("the link's target was changed: %q", got)
			}
			if code != 2 || !strings.Contains(out, "HARNESS BROKEN") || !strings.Contains(out, tc.want) {
				t.Errorf("exit %d, want 2 and HARNESS BROKEN\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
			}
		})
	}
}

// A relative `file` that climbs out of the tree would, in a copy, name a file
// next to the copy instead of the one the spec meant. The isolated route
// refuses it, and neither file is written.
//
// regression: #9274 (security review S1)
func TestEscapingFileRefused(t *testing.T) {
	if !modeBitsBind(t) {
		t.Skip("a 0444 file stays writable (superuser); could not check")
	}
	tmp := t.TempDir()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"data/value.txt": "answer=42\n"})
	if err := os.Chmod(filepath.Join(root, "data", "value.txt"), 0o444); err != nil {
		t.Fatal(err)
	}
	meant := filepath.Join(filepath.Dir(root), "x.txt")
	astray := filepath.Join(tmp, "x.txt")
	for _, p := range []string{meant, astray} {
		if err := os.WriteFile(p, []byte("x=1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TMPDIR", tmp)
	code, out, errOut := sweepOut(t, "-spec", writeSpec(t, spec{
		Root:      root,
		Test:      "grep -q '^answer=42$' data/value.txt",
		Control:   Mutation{Name: "control: answer moves", File: "data/value.txt", Old: "answer=42", New: "answer=41"},
		Mutations: []Mutation{{Name: "sibling changes", File: "../x.txt", Old: "x=1", New: "x=2"}},
	}))
	for _, p := range []string{meant, astray} {
		if got, _ := os.ReadFile(p); string(got) != "x=1\n" {
			t.Errorf("%s changed: %q", p, got)
		}
	}
	if code != 2 || !strings.Contains(out, "HARNESS BROKEN") || !strings.Contains(out, "leaves the tree") {
		t.Errorf("exit %d, want 2 and HARNESS BROKEN\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
}

// The copy's own path is resolved before a planted path is checked against
// it, so a TMPDIR reached through a symlink does not make every in-copy file
// look like it leads out of the copy.
//
// regression: #9274 (correctness review A2)
func TestTmpdirSymlinkSweeps(t *testing.T) {
	both := []Mutation{
		{Name: "answer changes", File: "data/value.txt", Old: "answer=42", New: "answer=43"},
		{Name: "unit changes", File: "data/value.txt", Old: "unit=cm", New: "unit=mm"},
	}
	root, specPath := roFixture(t, both)
	if !makeReadOnly(t, root) {
		t.Skip("the tree stays writable after chmod (running as a superuser); could not check the read-only route")
	}
	tmp := t.TempDir()
	realTmp := filepath.Join(tmp, "real")
	if err := os.Mkdir(realTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realTmp, filepath.Join(tmp, "link")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", filepath.Join(tmp, "link"))
	code, out, errOut := sweepOut(t, "-spec", specPath)
	if code != exitOpen || !strings.Contains(out, "Totals: 1 caught, 1 NOT CAUGHT, 0 could-not-mutate.") {
		t.Fatalf("exit %d, want 3 and the writable tree's verdicts\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	if left, _ := os.ReadDir(realTmp); len(left) != 0 {
		t.Fatalf("the copy was left behind: %v", left)
	}
}
