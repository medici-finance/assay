// Package verifier holds the record that ties one verification run to the commit, brief and model it was dispatched
// with, and the checks that a worktree still is what that record says.
package verifier

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func gitBytes(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "-C", root}, args...)...)
	cmd.Env = kit.IsolatedGitEnv()
	return kit.OutputProcess(cmd)
}

// git gives the trimmed answer, or the raw one when it was asked for with -z.
func git(root string, args ...string) (string, error) {
	out, err := gitBytes(root, args...)
	if err != nil {
		return "", kit.Unverifiable("cannot establish verifier source: git "+forge.RedactArgs(args), err)
	}
	if slices.Contains(args, "-z") {
		return string(out), nil
	}
	return strings.TrimSpace(string(out)), nil
}

func exited(err error) (*exec.ExitError, bool) {
	var e *exec.ExitError
	return e, errors.As(err, &e)
}

func exitedOne(err error) bool { e, ok := exited(err); return ok && e.ExitCode() == 1 }

func gitPath(root, name string) (string, error) {
	return git(root, "rev-parse", "--path-format=absolute", "--git-path", name)
}

// absent refuses a file of the git directory that would change what a Verify row reads.
func absent(home, name, refusal, what string) error {
	path, err := gitPath(home, name)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return kit.Refused(refusal)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return kit.Unverifiable(what, err)
	}
	return nil
}

func noReplacements(home string) error {
	refs, err := git(home, "for-each-ref", "--format=%(refname)", "refs/replace/")
	if err != nil {
		return err
	}
	if refs != "" {
		return kit.Refused("verifier home carries replacement objects (refs/replace/); a Verify row would not read the attested commit")
	}
	return absent(home, "info/grafts", "verifier home carries replacement objects (info/grafts); a Verify row would not read the attested commit",
		"cannot inspect verifier grafts")
}

func noLocalAttributes(home string) error {
	return absent(home, "info/attributes",
		"verifier home carries unattested attributes (info/attributes); a Verify row would not read the attested bytes",
		"cannot inspect verifier attributes")
}

func ownWorkTree(home string) error {
	top, err := gitBytes(home, "rev-parse", "--show-toplevel")
	if err != nil {
		return kit.Refused("verifier home has no git work tree of its own (core.bare); a Verify row's git would fail instead of reading the home")
	}
	resolved, err := filepath.EvalSymlinks(strings.TrimSuffix(string(top), "\n"))
	if err != nil || spelling(resolved) != home {
		return kit.Refused("verifier home's git work tree is not the home itself; a Verify row would read " + strings.TrimSpace(string(top)))
	}
	_, err = gitBytes(home, "config", "--get-all", "core.worktree")
	if err == nil {
		return kit.Refused("verifier home configures its git work tree (core.worktree); a Verify row would read whatever it names, not the home")
	}
	if !exitedOne(err) {
		return kit.Unverifiable("cannot inspect verifier work tree config", err)
	}
	return nil
}

// locate gives root as the disk spells it, and the top of its work tree when that is the same directory.
func locate(root string) (given, home string, err error) {
	if given, err = filepath.Abs(root); err == nil {
		given, err = filepath.EvalSymlinks(given)
	}
	if err != nil {
		return "", "", err
	}
	given = spelling(given)
	top, err := gitBytes(given, "rev-parse", "--show-toplevel")
	if err != nil {
		return given, given, nil
	}
	resolved, err := filepath.EvalSymlinks(strings.TrimSuffix(string(top), "\n"))
	if err != nil || !sameDir(resolved, given) {
		return given, given, nil
	}
	return given, spelling(resolved), nil
}

// spelling writes each part of a path the way its directory lists it, for file systems that ignore case.
func spelling(p string) string {
	vol, sep := filepath.VolumeName(p), string(filepath.Separator)
	rest := p[len(vol):]
	if !strings.HasPrefix(rest, sep) {
		return p
	}
	out := vol + sep
	for _, name := range strings.Split(rest, sep) {
		if name != "" {
			out = filepath.Join(out, listedName(out, name))
		}
	}
	return out
}

func listedName(dir, name string) string {
	f, err := os.Open(dir)
	if err != nil {
		return name
	}
	names, err := f.Readdirnames(-1)
	_ = f.Close()
	if err != nil || slices.Contains(names, name) {
		return name
	}
	want, err := os.Lstat(filepath.Join(dir, name))
	if err != nil {
		return name
	}
	found := ""
	for _, n := range names {
		if fi, err := os.Lstat(filepath.Join(dir, n)); err == nil && os.SameFile(want, fi) {
			if found != "" {
				return name
			}
			found = n
		}
	}
	if found == "" {
		return name
	}
	return found
}

func sameDir(a, b string) bool {
	if a == b {
		return true
	}
	ai, err := os.Stat(a)
	bi, berr := os.Stat(b)
	return err == nil && berr == nil && os.SameFile(ai, bi)
}

// contains reports whether file lies inside root, both as the disk has them.
func contains(root, file string) bool {
	root, err := filepath.Abs(root)
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		return false
	}
	if file, err = filepath.EvalSymlinks(file); err != nil {
		return false
	}
	rel, err := filepath.Rel(spelling(root), spelling(file))
	return err == nil && rel != "." && !outside(rel)
}

func outside(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

const probe = ":(literal).assay-admission-probe"

// rowReads are the reads a Verify row makes. A row that negates one would pass if the home's settings made it fail.
var rowReads = [][]string{
	{"grep", "-q", "-e", "assay-admission-probe", "--", probe},
	{"log", "-1", "--format=%H", "--", probe},
	{"show", "-s", "--format=%H", "HEAD"},
	{"diff", "--quiet", "--no-ext-diff", "--no-textconv", "HEAD", "--", probe},
	{"status", "--porcelain", "--", probe},
}

func rowGitReads(home string) error {
	for _, read := range rowReads {
		_, err := gitBytes(home, append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, read...)...)
		if err == nil || exitedOne(err) {
			continue
		}
		if exit, ok := exited(err); ok && exit.ExitCode() > 1 {
			why, _, _ := strings.Cut(strings.TrimSpace(string(exit.Stderr)), "\n")
			return kit.Refusedf("verifier home's git config makes a Verify row's git %s fail (exit %d: %s); "+
				"a negated row would pass without reading the home", read[0], exit.ExitCode(), why)
		}
		return kit.Unverifiable("cannot probe verifier row git reads: git "+read[0], err)
	}
	return nil
}

// conversion is how a checkout turns blobs into files, with the commit whose attributes apply.
type conversion struct{ autocrlf, eol, source string }

var conversionText = regexp.MustCompile(`^autocrlf=(true|false|input) eol=(lf|crlf|native)$`)

func (c conversion) String() string { return "autocrlf=" + c.autocrlf + " eol=" + c.eol }

func (c conversion) args(rest ...string) []string {
	return append([]string{"--attr-source=" + c.source, "-c", "core.autocrlf=" + c.autocrlf, "-c", "core.eol=" + c.eol,
		"-c", "core.attributesFile=" + os.DevNull}, rest...)
}

func parseConversion(s string) (conversion, error) {
	m := conversionText.FindStringSubmatch(s)
	if m == nil {
		return conversion{}, kit.Refused("invalid verifier binding: checkout conversion")
	}
	return conversion{autocrlf: m[1], eol: m[2]}, nil
}

func config(home string, args ...string) (value string, set bool, err error) {
	out, err := gitBytes(home, append([]string{"config"}, args...)...)
	if exitedOne(err) {
		return "", false, nil
	}
	return strings.TrimSpace(string(out)), err == nil, err
}

func readConversion(home string) (conversion, error) {
	c := conversion{autocrlf: "false", eol: "native"}
	if b, set, err := config(home, "--type=bool", "--get", "core.autocrlf"); err != nil {
		raw, _, rerr := config(home, "--get", "core.autocrlf")
		if rerr != nil || !strings.EqualFold(raw, "input") {
			return c, kit.Refused("verifier home has an unrecognised core.autocrlf; cannot pin its checkout conversion")
		}
		c.autocrlf = "input"
	} else if set {
		c.autocrlf = b
	}
	raw, set, err := config(home, "--get", "core.eol")
	if err != nil {
		return c, kit.Unverifiable("cannot read verifier checkout conversion", err)
	}
	if set {
		c.eol = strings.ToLower(raw)
	}
	return parseConversion(c.String())
}

// entries reads the records of ls-tree -z or ls-files --stage -z: three fields, a tab, the name.
func entries(out, malformed string, each func(name string, f []string)) error {
	for rec := range strings.SplitSeq(out, "\x00") {
		if rec == "" {
			continue
		}
		meta, name, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			return kit.Unverifiable(malformed, fmt.Errorf("malformed entry %q", rec))
		}
		each(name, f)
	}
	return nil
}

type entry struct{ mode, object string }

func readTree(home, commit string) (map[string]entry, error) {
	out, err := git(home, "ls-tree", "-r", "--full-tree", "-z", commit)
	if err != nil {
		return nil, err
	}
	tree := map[string]entry{}
	err = entries(out, "cannot read attested source tree", func(name string, f []string) { tree[name] = entry{f[0], f[2]} })
	return tree, err
}

var hashes = map[string]func() hash.Hash{"sha1": sha1.New, "sha256": sha256.New}

func objectHash(home string) (func() hash.Hash, error) {
	format, err := git(home, "rev-parse", "--show-object-format")
	if err != nil {
		return nil, err
	}
	if h := hashes[format]; h != nil {
		return h, nil
	}
	return nil, kit.Unverifiable("cannot establish verifier source", fmt.Errorf("unknown object format %q", format))
}

func blobID(newHash func() hash.Hash, b []byte) string {
	h := newHash()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

func changed(what string) error {
	return kit.Refused("source files changed since verifier dispatch: " + what)
}

// closure refuses a home that holds anything but the commit's files. The files named in allowed may differ, and the
// staged directories are judged on their own.
func closure(home, commit string, c conversion, allowed, staged []string) error {
	c.source = commit
	tree, err := readTree(home, commit)
	if err != nil {
		return err
	}
	if err := indexMatches(home, tree); err != nil {
		return err
	}
	newHash, err := objectHash(home)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	err = filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(home, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		e, tracked := tree[rel]
		switch {
		case rel == ".":
			return nil
		case rel == ".git" && d.IsDir():
			return filepath.SkipDir
		case rel == ".git":
			return nil
		case d.IsDir() && tracked:
			return kit.Refused("verifier home has a submodule, whose content is not attested: " + rel)
		case d.IsDir() && slices.Contains(staged, rel):
			return filepath.SkipDir
		case d.IsDir():
			return nil
		case !tracked:
			return kit.Refused("unattested worktree file: " + rel)
		}
		seen[rel] = true
		if slices.Contains(allowed, rel) {
			return nil
		}
		return sameEntry(home, rel, p, e, newHash, c)
	})
	if err != nil {
		return err
	}
	for _, name := range kit.SortedKeys(tree) {
		if !seen[name] && !slices.Contains(allowed, name) {
			return changed(name + " (missing)")
		}
	}
	return nil
}

func indexMatches(home string, tree map[string]entry) error {
	out, err := git(home, "ls-files", "--stage", "--full-name", "-z")
	if err != nil {
		return err
	}
	var bad []string
	seen := map[string]bool{}
	err = entries(out, "cannot read verifier index", func(name string, f []string) {
		if seen[name] || f[2] != "0" || tree[name] != (entry{f[0], f[1]}) {
			bad = append(bad, name)
		}
		seen[name] = true
	})
	if err != nil {
		return err
	}
	for name := range tree {
		if !seen[name] {
			bad = append(bad, name)
		}
	}
	if len(bad) > 0 {
		return changed(slices.Min(bad) + " (index)")
	}
	return nil
}

// entryBytes reads a file the way git stores it, and refuses another kind or mode than the commit has.
func entryBytes(rel, p, mode string) ([]byte, error) {
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, changed(rel + " (missing)")
	}
	if err != nil {
		return nil, kit.Unverifiable("cannot read verifier source file "+rel, err)
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0 && mode == "120000":
		target, err := os.Readlink(p)
		if err != nil {
			return nil, kit.Unverifiable("cannot read verifier source link "+rel, err)
		}
		return []byte(filepath.ToSlash(target)), nil
	case info.Mode().IsRegular():
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, kit.Unverifiable("cannot read verifier source file "+rel, err)
		}
		want := "100644"
		if info.Mode()&0o111 != 0 {
			want = "100755"
		}
		if runtime.GOOS == "windows" || mode == want {
			return data, nil
		}
	}
	return nil, changed(rel)
}

func sameEntry(home, rel, p string, e entry, newHash func() hash.Hash, c conversion) error {
	data, err := entryBytes(rel, p, e.mode)
	if err != nil {
		return err
	}
	if blobID(newHash, data) == e.object {
		return nil
	}
	if e.mode == "120000" {
		return changed(rel)
	}
	expect, err := render(home, rel, e.object, c)
	if err != nil {
		return err
	}
	if !bytes.Equal(expect, data) {
		return changed(rel)
	}
	return nil
}

// render gives the file that a checkout under c makes of a blob.
func render(home, rel, object string, c conversion) ([]byte, error) {
	attr, err := git(home, c.args("check-attr", "-z", "filter", "--", rel)...)
	if err != nil {
		_, probe := gitBytes(home, "--attr-source="+c.source, "version")
		if e, ok := exited(probe); ok && e.ExitCode() == 129 && bytes.Contains(e.Stderr, []byte("unknown option: --attr-source")) {
			return nil, kit.Refusedf("verifier home cannot be admitted on this git: %s differs from its blob "+
				"(its checkout form cannot be rendered from the attested attributes; rendering needs git 2.41 or later, "+
				"and this git cannot tell a converted file from a changed one, so re-run on a newer git)", rel)
		}
		return nil, kit.Unverifiable("cannot read attested attributes of "+rel, err)
	}
	if f := strings.Split(attr, "\x00"); len(f) < 3 || f[2] != "unspecified" && f[2] != "unset" {
		return nil, changed(rel + " (filter driver)")
	}
	expect, err := gitBytes(home, c.args("cat-file", "--filters", "--path="+rel, object)...)
	if err != nil {
		return nil, kit.Unverifiable("cannot render attested source file "+rel, err)
	}
	return expect, nil
}

// CheckSourceTree refuses a checkout that is not exactly the commit.
func CheckSourceTree(root, commit string) error {
	c, err := readConversion(root)
	if err != nil {
		return err
	}
	for _, check := range []func(string) error{noReplacements, noLocalAttributes} {
		if err := check(root); err != nil {
			return err
		}
	}
	return closure(root, commit, c, nil, nil)
}
