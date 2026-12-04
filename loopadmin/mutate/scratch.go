package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// copyModuleTree copies src to dst and then re-points every filesystem
// `replace` directive the copy cannot resolve on its own.
//
// Why (#8143). A go.mod `replace X => ../sibling` is resolved relative to the
// go.mod's own directory. The scratch copy lives in a fresh temp directory, so
// a relative target that escapes the copied tree points at nothing there
// (loopadmin's `../perfrec`): every mutant fails at setup and the gate
// measures nothing. The copy is only a faithful copy of the module when its
// module graph resolves the way the real build does.
//
// So, for each go.mod in the copy, a filesystem replacement (no version on the
// right-hand side, relative path) whose target lies OUTSIDE src is rewritten
// to the absolute path of that target in the source tree — the directory the
// source go.mod already resolves to. The replaced module is only read there;
// confine keeps every mutation inside the copy, so a mutant never touches it.
// A relative target INSIDE src was copied too and is left alone. Module
// replacements (a versioned right-hand side) and absolute paths already
// resolve from anywhere and are left alone.
//
// This mirrors tools/desk/cmd/muhar's copyModuleTree (#2550), which closed the
// same class for that harness; the two live in separate modules.
func copyModuleTree(src, dst string) error {
	if err := copyTree(src, dst); err != nil {
		return err
	}
	return relinkLocalReplaces(src, dst)
}

// goModReplace is the slice of `go mod edit -json` output this file reads.
type goModReplace struct {
	Old struct{ Path, Version string }
	New struct{ Path, Version string }
}

// relinkLocalReplaces applies copyModuleTree's rewrite to every go.mod under
// dst that the go command would treat as a module root; it skips the
// directories the go command itself ignores (testdata, names starting with
// "." or "_", and the paths the module's own go.mod `ignore`s), so a go.mod
// there is copied byte-for-byte and never parsed.
func relinkLocalReplaces(src, dst string) error {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	var ignored []string
	if _, err := os.Stat(filepath.Join(dst, "go.mod")); err == nil {
		mod, err := readModFile(filepath.Join(dst, "go.mod"))
		if err != nil {
			return err
		}
		for _, ig := range mod.Ignore {
			ignored = append(ignored, ig.Path)
		}
	}
	return filepath.WalkDir(dst, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == dst {
				return nil
			}
			name := d.Name()
			if name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			rel, err := filepath.Rel(dst, path)
			if err != nil {
				return err
			}
			if ignoredDir(filepath.ToSlash(rel), ignored) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "go.mod" || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dst, filepath.Dir(path))
		if err != nil {
			return err
		}
		return relinkGoMod(path, filepath.Join(absSrc, rel), absSrc)
	})
}

// relinkGoMod rewrites the escaping filesystem replacements of the go.mod at
// path (a copy of the go.mod in origDir), then re-reads it to prove each
// rewrite landed. An error here fails the scratch copy, which the gate reports
// as an error, never as a kill.
func relinkGoMod(path, origDir, absSrc string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Contains(raw, []byte("replace")) {
		return nil
	}
	reps, err := readReplaces(path)
	if err != nil {
		return err
	}
	want := map[string]string{} // old module path[@version] -> absolute target
	var args []string
	for _, r := range reps {
		if r.New.Version != "" || filepath.IsAbs(r.New.Path) {
			continue
		}
		target := filepath.Join(origDir, filepath.FromSlash(r.New.Path))
		if within(absSrc, target) {
			continue
		}
		old := replaceKey(r)
		want[old] = target
		args = append(args, "-replace="+old+"="+target)
	}
	if len(args) == 0 {
		return nil
	}
	cmd := exec.Command("go", append(append([]string{"mod", "edit"}, args...), path)...)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("re-point relative replace directives in %s: %v: %s", path, err, strings.TrimSpace(string(out)))
	}
	after, err := readReplaces(path)
	if err != nil {
		return err
	}
	for _, r := range after {
		old := replaceKey(r)
		if target, ok := want[old]; ok {
			if r.New.Path != target {
				return fmt.Errorf("%s: replace %s still points at %q after re-pointing it to %q", path, old, r.New.Path, target)
			}
			delete(want, old)
		}
	}
	if len(want) != 0 {
		return fmt.Errorf("%s: replace directive(s) not re-pointed: %v", path, want)
	}
	return nil
}

func replaceKey(r goModReplace) string {
	if r.Old.Version != "" {
		return r.Old.Path + "@" + r.Old.Version
	}
	return r.Old.Path
}

// ignoredDir reports whether rel (slash-separated, relative to the module
// root) is a directory a go.mod `ignore` directive names. A path starting with
// "./" is rooted at the module; any other path matches a directory with that
// path at any depth, as the go command reads the directive.
func ignoredDir(rel string, ignored []string) bool {
	for _, ig := range ignored {
		ig = strings.TrimSuffix(ig, "/")
		if rooted, ok := strings.CutPrefix(ig, "./"); ok {
			if rel == rooted {
				return true
			}
			continue
		}
		if rel == ig || strings.HasSuffix(rel, "/"+ig) {
			return true
		}
	}
	return false
}

// goModFile is the slice of `go mod edit -json` output this file reads.
type goModFile struct {
	Replace []goModReplace
	Ignore  []struct{ Path string }
}

// readReplaces parses the replace directives of the go.mod at path.
func readReplaces(path string) ([]goModReplace, error) {
	mod, err := readModFile(path)
	if err != nil {
		return nil, err
	}
	return mod.Replace, nil
}

// readModFile parses the go.mod at path with the go command's own parser, so
// no hand-rolled go.mod grammar can drift from it.
func readModFile(path string) (goModFile, error) {
	cmd := exec.Command("go", "mod", "edit", "-json", path)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.Output()
	if err != nil {
		var stderr string
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			stderr = strings.TrimSpace(string(ee.Stderr))
		}
		return goModFile{}, fmt.Errorf("read replace directives of %s: %v %s", path, err, stderr)
	}
	var mod goModFile
	if err := json.Unmarshal(out, &mod); err != nil {
		return goModFile{}, fmt.Errorf("parse `go mod edit -json` for %s: %w", path, err)
	}
	return mod, nil
}

// within reports whether target is root itself or lies under it. Both are
// cleaned absolute paths built from the same root, so a lexical check suffices.
func within(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
