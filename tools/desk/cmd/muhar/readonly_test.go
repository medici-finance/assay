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
			if wCode != 0 || !strings.Contains(wOut, tc.want) {
				t.Fatalf("writable tree: exit %d\n%s", wCode, wOut)
			}

			root, spec := roFixture(t, tc.ms)
			if !makeReadOnly(t, root) {
				t.Skip("the tree stays writable after chmod (running as a superuser); could not check the read-only route")
			}
			code, out, errOut := sweepOut(t, append([]string{"-spec", spec}, tc.args...)...)
			if code != 0 {
				t.Fatalf("read-only tree: exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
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
// still cannot write makes the control COULD_NOT_MUTATE and discards the run,
// and the source is never written.
//
// regression: #9274
func TestIsolatedCopyStillBreaks(t *testing.T) {
	src, path := writeSrc(t, "v.txt", "answer=42\n")
	var probe string
	h := &Harness{
		Root:    src,
		Isolate: true,
		Test:    func(root string) bool { return true },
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
	if f, err := os.OpenFile(probe, os.O_WRONLY, 0); err == nil {
		_ = f.Close()
		t.Skip("a 0444 file stays writable (superuser); could not check")
	}
	if !rep.Broken || !strings.Contains(rep.Summary(), "HARNESS BROKEN") {
		t.Fatalf("an unwritable planted file in the copy must discard the run:\n%s", rep.Summary())
	}
	if got, _ := os.ReadFile(path); string(got) != "answer=42\n" {
		t.Fatalf("source changed: %q", got)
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
