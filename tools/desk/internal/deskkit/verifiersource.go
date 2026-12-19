package deskkit

import (
	"github.com/medici-finance/assay/deskcore/attestation"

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
	"runtime"
	"slices"
	"sort"
	"strings"
)

// verifiersource.go: the verifier home's source closure.
//
// THE CLASS. Admission must bind the dispatched commit to the bytes a Verify row
// actually reads. Asking git whether the worktree differs from the commit does
// not establish that: index flags (assume-unchanged, skip-worktree), replacement
// objects and clean filters each change git's answer without changing the files.
// So admission reads the commit's tree with replacements disabled and compares
// every path under the home, byte for byte, against it. That comparison only
// holds if a row's git reads the same directory, so the home must be its own git
// work tree: git's resolved work tree is the home, and no work tree is configured
// (core.worktree) nor switched off (core.bare).
//
// A Verify row reads the index as well as the files (git grep and git ls-files
// skip a path the index drops; git diff --cached and git grep --cached read its
// blobs), so the index must list exactly the attested tree: every path, mode and
// blob at stage 0, nothing more. The index is read from the home itself, never
// from a GIT_INDEX_FILE the caller names.
//
// Every input to that comparison is the attested commit or the immutable
// binding. A file may differ from its blob only by the checkout conversion, and
// the conversion is rendered from the commit's own .gitattributes files and the
// line-ending settings pinned at dispatch. The attribute source is pinned to the
// attested commit with --attr-source, which outranks the GIT_ATTR_SOURCE
// environment and attr.tree, so no worktree, index or other tree supplies
// attributes. A git without --attr-source (older than 2.41) rejects the option,
// so there a file that differs from its blob refuses rather than being rendered
// with attributes admission cannot pin. The home's own attributes
// (info/attributes refuses; the global and system files are switched off) and
// its current conversion config never take part, and a filter driver's output
// is never accepted as attested bytes. Nothing in the replace namespace
// participates either.
//
// A row's git must also be able to READ the home: configuration that makes its
// reads fail (core.bare, or an invalid grep, diff, log or status setting) turns
// every negated row (! git grep -q X) into a pass, so admission runs the reads a
// row makes and refuses when git fails instead of answering (verifierRowGitReads).
//
// Out of scope, stated so it is not overclaimed: the brief's own Evidence
// section (written by the witness runner during the run, bound only by the plan
// digest); repository configuration that changes how a Verify row's own git
// commands PRESENT or MATCH content without failing (diff drivers, pagers,
// aliases; grep's pattern settings are pinned by the admitted row runner, not
// here); and refs other than HEAD, which a shared repository's other worktrees
// and the refresh before an outcome record move by design. The binding covers
// the attested bytes on disk and in the index, not what a command chooses to
// print about them or which other commit a row names.

// verifierNoReplacements refuses a home whose repository carries replacement
// objects or grafts. Admission itself ignores them, but a Verify row's own git
// reads would not, so the attested commit would not be what the row inspects.
func verifierNoReplacements(home string) error {
	refs, err := verifierGit(home, "for-each-ref", "--format=%(refname)", "refs/replace/")
	if err != nil {
		return err
	}
	if refs != "" {
		return Refused("verifier home carries replacement objects (refs/replace/); a Verify row would not read the attested commit")
	}
	grafts, err := verifierGit(home, "rev-parse", "--path-format=absolute", "--git-path", "info/grafts")
	if err != nil {
		return err
	}
	if _, err := os.Lstat(grafts); err == nil {
		return Refused("verifier home carries replacement objects (info/grafts); a Verify row would not read the attested commit")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Unverifiable("cannot inspect verifier grafts", err)
	}
	return nil
}

// verifierOwnWorkTree refuses a home whose git does not resolve the home itself
// as its work tree. Admission compares the home's files and index, while a Verify
// row's git reads the work tree git resolves, so the two must be one directory.
// Two independent signals: git's own resolved view must be the home (a home with
// no work tree, core.bare, refuses: every row's git would fail, and a negated row
// reads that failure as a pass), and no work tree may be configured
// (core.worktree, at any scope including the worktree's own config), since a
// configured one that resolves to the home today can be re-pointed after
// admission.
func verifierOwnWorkTree(home string) error {
	top, err := verifierGitBytes(home, "rev-parse", "--show-toplevel")
	if err != nil {
		return Refused("verifier home has no git work tree of its own (core.bare); a Verify row's git would fail instead of reading the home")
	}
	resolved, err := filepath.EvalSymlinks(strings.TrimSuffix(string(top), "\n"))
	if err != nil || verifierSpelling(resolved) != home {
		return Refused("verifier home's git work tree is not the home itself; a Verify row would read " + strings.TrimSpace(string(top)))
	}
	_, err = verifierGitBytes(home, "config", "--get-all", "core.worktree")
	var exit *exec.ExitError
	switch {
	case err == nil:
		return Refused("verifier home configures its git work tree (core.worktree); a Verify row would read whatever it names, not the home")
	case !errors.As(err, &exit) || exit.ExitCode() != 1: // 1: not set
		return Unverifiable("cannot inspect verifier work tree config", err)
	}
	return nil
}

// verifierHome resolves root to the directory the home names (given: absolute,
// links resolved) and to the spelling git itself reports for it (home). A
// case-insensitive or Windows file system admits several spellings of one
// directory (letter case, slash direction, short names), so both are put in
// the directory's one spelling (verifierSpelling) before anything compares or
// binds them: git reports the on-disk name on macOS and Windows but the
// caller's spelling on Linux over a case-insensitive mount, and only a
// spelling read from the file system itself is the same on all of them. The
// home takes git's answer whenever both name the same directory: the record,
// every later check and git's own view then compare as one string, whichever
// spelling a caller passed. A root git resolves to any other directory keeps
// its own spelling, and verifierOwnWorkTree refuses it.
func verifierHome(root string) (given, home string, err error) {
	given, err = filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	given, err = filepath.EvalSymlinks(given)
	if err != nil {
		return "", "", err
	}
	given = verifierSpelling(given)
	top, err := verifierGitBytes(given, "rev-parse", "--show-toplevel")
	if err != nil {
		return given, given, nil
	}
	resolved, err := filepath.EvalSymlinks(strings.TrimSuffix(string(top), "\n"))
	if err != nil || !verifierSameDir(resolved, given) {
		return given, given, nil
	}
	return given, verifierSpelling(resolved), nil
}

// verifierSpelling returns the one spelling of the existing path p (absolute,
// links resolved) that the file system itself lists: each component is kept
// when its parent directory lists it under exactly that name, and otherwise
// replaced by the single entry of that parent that is the same file
// (os.SameFile on the entry itself, so a symbolic link to it never counts). A
// name the file system resolves by folding (letter case on a case-insensitive
// mount, a Windows short name) thus becomes the name stored on disk, while a
// directory that merely differs in case on a case-sensitive file system is
// listed under its own name and keeps it: identity, never a spelling rule,
// decides. A component that cannot be resolved this way (an unreadable parent,
// no entry or more than one entry with its identity) keeps the caller's
// spelling, so the binding is never looser than the spelling it was given.
func verifierSpelling(p string) string {
	vol := filepath.VolumeName(p)
	rest := p[len(vol):]
	if !strings.HasPrefix(rest, string(filepath.Separator)) {
		return p
	}
	out := vol + string(filepath.Separator)
	for _, name := range strings.Split(strings.Trim(rest, string(filepath.Separator)), string(filepath.Separator)) {
		if name == "" {
			continue
		}
		out = filepath.Join(out, verifierEntryName(out, name))
	}
	return out
}

// verifierEntryName is the name under which dir lists its entry name (see
// verifierSpelling), or name itself when that is not exactly one entry.
func verifierEntryName(dir, name string) string {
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

// verifierSameDir reports whether two paths name one directory: by the file
// system's own identity, not by spelling, which differs in case on macOS and
// in case, slash direction and short names on Windows.
func verifierSameDir(a, b string) bool {
	if a == b {
		return true
	}
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}

// verifierRowReads are the git reads Verify rows make most, each over a
// pathspec that matches nothing, so the probe reads no file and only the
// configuration can fail it. Each of grep, log, show, diff and status dies on
// an invalid setting of its own (grep.patternType, log.date, diff.algorithm,
// status.showUntrackedFiles, color.ui, ...); an exit of 0 or 1 is an answer.
// Optional locks, the file system monitor and external diff and textconv
// drivers are off, so the probe neither writes the index nor runs a program.
var verifierRowReads = [][]string{
	{"grep", "-q", "-e", "assay-admission-probe", "--", verifierProbePath},
	{"log", "-1", "--format=%H", "--", verifierProbePath},
	{"show", "-s", "--format=%H", "HEAD"},
	{"diff", "--quiet", "--no-ext-diff", "--no-textconv", "HEAD", "--", verifierProbePath},
	{"status", "--porcelain", "--", verifierProbePath},
}

const verifierProbePath = ":(literal).assay-admission-probe"

// verifierRowGitReads refuses a home whose git configuration makes a Verify
// row's own git read fail. Such a row exits 128 instead of reading the home,
// and a negated row (! git grep -q X) or an emptiness test over a read's output
// takes that failure as a pass: the class core.bare belongs to, reached through
// any setting a read parses. Run with the admission environment, so only the
// home's own and the caller's global configuration take part; system config is
// off there and in an admitted run's rows alike (verifierEnv).
func verifierRowGitReads(home string) error {
	for _, read := range verifierRowReads {
		args := append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, read...)
		_, err := verifierGitBytes(home, args...)
		var exit *exec.ExitError
		switch {
		case err == nil:
		case errors.As(err, &exit) && exit.ExitCode() == 1:
		case errors.As(err, &exit) && exit.ExitCode() > 1:
			why, _, _ := strings.Cut(strings.TrimSpace(string(exit.Stderr)), "\n")
			return Refused(fmt.Sprintf("verifier home's git config makes a Verify row's git %s fail (exit %d: %s); a negated row would pass without reading the home", read[0], exit.ExitCode(), why))
		default:
			return Unverifiable("cannot probe verifier row git reads: git "+read[0], err)
		}
	}
	return nil
}

// verifierLacksAttrSource reports whether a failed probe is git rejecting the
// --attr-source option itself, as a git older than 2.41 does (exit 129, naming
// the option), and not any other failure, which says nothing about the git.
func verifierLacksAttrSource(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 129 && bytes.Contains(exit.Stderr, []byte("unknown option: --attr-source"))
}

// verifierNoLocalAttributes refuses a home whose repository carries its own
// attributes file. Those attributes are not attested, are shared by every
// worktree of the repository, and change how git converts a checkout, so the
// bytes a Verify row reads would no longer follow from the attested commit.
func verifierNoLocalAttributes(home string) error {
	attrs, err := verifierGit(home, "rev-parse", "--path-format=absolute", "--git-path", "info/attributes")
	if err != nil {
		return err
	}
	if _, err := os.Lstat(attrs); err == nil {
		return Refused("verifier home carries unattested attributes (info/attributes); a Verify row would not read the attested bytes")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Unverifiable("cannot inspect verifier attributes", err)
	}
	return nil
}

// verifierCheckout is the line-ending conversion a home was checked out with.
// It is read once at dispatch, pinned in the immutable binding, and is the only
// conversion config admission renders with afterwards. source is the attested
// commit the attributes are read from; it is set by the reader, never pinned.
type verifierCheckout struct{ autocrlf, eol, source string }

func (c verifierCheckout) String() string { return "autocrlf=" + c.autocrlf + " eol=" + c.eol }

// args pins the attribute source and the conversion for one git call and
// switches off the global attributes file; system attributes are off in
// verifierEnv. Command-line values outrank every config file and the
// environment.
func (c verifierCheckout) args(rest ...string) []string {
	return append([]string{"--attr-source=" + c.source, "-c", "core.autocrlf=" + c.autocrlf, "-c", "core.eol=" + c.eol, "-c", "core.attributesFile=" + os.DevNull}, rest...)
}

func parseVerifierCheckout(s string) (verifierCheckout, error) {
	a, e, _ := strings.Cut(s, " ")
	c := verifierCheckout{autocrlf: strings.TrimPrefix(a, "autocrlf="), eol: strings.TrimPrefix(e, "eol=")}
	if !attestation.CheckoutOK(s) {
		return c, Refused("invalid verifier binding: checkout conversion")
	}
	return c, nil
}

// verifierConfig reads one config value; set is false when the key is absent.
func verifierConfig(home string, args ...string) (value string, set bool, err error) {
	out, err := verifierGitBytes(home, append([]string{"config"}, args...)...)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(string(out)), true, nil
}

// readVerifierCheckout reads the home's effective conversion settings. An
// unrecognised value refuses rather than guessing what the checkout did.
func readVerifierCheckout(home string) (verifierCheckout, error) {
	c := verifierCheckout{autocrlf: "false", eol: "native"}
	if b, set, err := verifierConfig(home, "--type=bool", "--get", "core.autocrlf"); err == nil && set {
		c.autocrlf = b
	} else if err != nil {
		raw, _, rerr := verifierConfig(home, "--get", "core.autocrlf")
		if rerr != nil || !strings.EqualFold(raw, "input") {
			return c, Refused("verifier home has an unrecognised core.autocrlf; cannot pin its checkout conversion")
		}
		c.autocrlf = "input"
	}
	raw, set, err := verifierConfig(home, "--get", "core.eol")
	if err != nil {
		return c, Unverifiable("cannot read verifier checkout conversion", err)
	}
	if set {
		c.eol = strings.ToLower(raw)
	}
	return parseVerifierCheckout(c.String())
}

// verifierTree lists commit's full tree as path -> "<mode> <object>", read with
// replacement objects disabled.
func verifierTree(home, commit string) (map[string]string, error) {
	out, err := verifierGit(home, "ls-tree", "-r", "--full-tree", "-z", commit)
	if err != nil {
		return nil, err
	}
	tree := map[string]string{}
	for _, rec := range strings.Split(out, "\x00") {
		if rec == "" {
			continue
		}
		meta, name, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			return nil, Unverifiable("cannot read attested source tree", fmt.Errorf("malformed entry %q", rec))
		}
		tree[name] = f[0] + " " + f[2]
	}
	return tree, nil
}

func verifierObjectHash(home string) (func() hash.Hash, error) {
	format, err := verifierGit(home, "rev-parse", "--show-object-format")
	if err != nil {
		return nil, err
	}
	switch format {
	case "sha1":
		return sha1.New, nil
	case "sha256":
		return sha256.New, nil
	}
	return nil, Unverifiable("cannot establish verifier source", fmt.Errorf("unknown object format %q", format))
}

func verifierBlobID(newHash func() hash.Hash, b []byte) string {
	h := newHash()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// verifierSourceClosure refuses unless every file under home is a path of
// commit's tree holding that path's attested bytes and mode, and every tree path
// is present. Paths in allowed (the brief, and at Evidence time its stream
// index) are checked by their own rules instead.
func verifierSourceClosure(home, commit string, checkout verifierCheckout, allowed map[string]bool) error {
	return verifierSourceClosureStaged(home, commit, checkout, allowed, nil)
}

// verifierSourceClosureStaged is verifierSourceClosure that passes over the
// untracked directories in staged, the home-relative directories an npm
// staging record names (#7572). A staged directory is passed over only when it
// is a real directory that is not a tracked path; a symlink or file of that name
// is still an unattested worktree file. The caller binds the staged bytes to
// the record's digest (verifierNpmCheck); with staged empty this is the
// unchanged closure.
func verifierSourceClosureStaged(home, commit string, checkout verifierCheckout, allowed map[string]bool, staged []string) error {
	checkout.source = commit
	tree, err := verifierTree(home, commit)
	if err != nil {
		return err
	}
	if err := verifierIndexMatches(home, tree); err != nil {
		return err
	}
	newHash, err := verifierObjectHash(home)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	walkErr := filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(home, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if rel == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		entry, tracked := tree[rel]
		if d.IsDir() {
			if tracked {
				// A gitlink: its content is another repository's commit, which
				// this closure does not attest.
				return Refused("verifier home has a submodule, whose content is not attested: " + rel)
			}
			if slices.Contains(staged, rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !tracked {
			return Refused("unattested worktree file: " + rel)
		}
		seen[rel] = true
		if allowed[rel] {
			return nil
		}
		return verifierSameEntry(home, rel, p, entry, newHash, checkout)
	})
	if walkErr != nil {
		return walkErr
	}
	var missing []string
	for name := range tree {
		if !seen[name] && !allowed[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return Refused("source files changed since verifier dispatch: " + missing[0] + " (missing)")
	}
	return nil
}

// verifierIndexMatches refuses unless the home's index lists exactly tree:
// each path with its attested mode and blob at stage 0, and no other entry.
// Index flags (assume-unchanged, skip-worktree) change no content and are left
// to the file comparison.
func verifierIndexMatches(home string, tree map[string]string) error {
	out, err := verifierGit(home, "ls-files", "--stage", "--full-name", "-z")
	if err != nil {
		return err
	}
	var changed []string
	seen := map[string]bool{}
	for _, rec := range strings.Split(out, "\x00") {
		if rec == "" {
			continue
		}
		meta, name, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			return Unverifiable("cannot read verifier index", fmt.Errorf("malformed entry %q", rec))
		}
		if seen[name] || f[2] != "0" || tree[name] != f[0]+" "+f[1] {
			changed = append(changed, name)
		}
		seen[name] = true
	}
	for name := range tree {
		if !seen[name] {
			changed = append(changed, name)
		}
	}
	if len(changed) > 0 {
		sort.Strings(changed)
		return Refused("source files changed since verifier dispatch: " + changed[0] + " (index)")
	}
	return nil
}

// verifierEntryBytes returns the bytes a Verify row reads at p (a link's
// target for a link), refusing a missing path or a type or mode change.
func verifierEntryBytes(rel, p, mode string) ([]byte, error) {
	changed := Refused("source files changed since verifier dispatch: " + rel)
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Refused("source files changed since verifier dispatch: " + rel + " (missing)")
	}
	if err != nil {
		return nil, Unverifiable("cannot read verifier source file "+rel, err)
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		if mode != "120000" {
			return nil, changed
		}
		target, err := os.Readlink(p)
		if err != nil {
			return nil, Unverifiable("cannot read verifier source link "+rel, err)
		}
		return []byte(filepath.ToSlash(target)), nil
	case info.Mode().IsRegular():
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, Unverifiable("cannot read verifier source file "+rel, err)
		}
		// Windows has no executable bit, and a link may be checked out as a
		// file holding its target; the content comparison still binds.
		want := "100644"
		if info.Mode()&0o111 != 0 {
			want = "100755"
		}
		if runtime.GOOS != "windows" && mode != want {
			return nil, changed
		}
		return data, nil
	}
	return nil, changed
}

func verifierSameEntry(home, rel, p, entry string, newHash func() hash.Hash, checkout verifierCheckout) error {
	mode, object, _ := strings.Cut(entry, " ")
	data, err := verifierEntryBytes(rel, p, mode)
	if err != nil {
		return err
	}
	if verifierBlobID(newHash, data) == object {
		return nil
	}
	if mode == "120000" {
		return Refused("source files changed since verifier dispatch: " + rel)
	}
	expect, err := verifierRender(home, rel, object, checkout)
	if err != nil {
		return err
	}
	if !bytes.Equal(expect, data) {
		return Refused("source files changed since verifier dispatch: " + rel)
	}
	return nil
}

// verifierRender renders the attested blob as a checkout would write it (eol,
// ident, working-tree encoding), with the attributes of the commit's own
// .gitattributes files and the pinned conversion only, and never through a
// filter driver: a driver's output is not the attested bytes, so a filtered
// path that differs from its blob is refused.
func verifierRender(home, rel, object string, checkout verifierCheckout) ([]byte, error) {
	if checkout.source == "" {
		return nil, Unverifiable("cannot render attested source file "+rel, errors.New("no attested attribute source"))
	}
	attr, err := verifierGit(home, checkout.args("check-attr", "-z", "filter", "--", rel)...)
	if err != nil {
		if _, probe := verifierGitBytes(home, "--attr-source="+checkout.source, "version"); verifierLacksAttrSource(probe) {
			// A git without --attr-source cannot render from the attested
			// attributes, so it cannot tell a converted file from a changed
			// one: any file that differs from its blob refuses there, and the
			// refusal names the git rather than claiming a change.
			return nil, Refused(fmt.Sprintf("verifier home cannot be admitted on this git: %s differs from its blob (its checkout form cannot be rendered from the attested attributes; rendering needs git 2.41 or later, and this git cannot tell a converted file from a changed one, so re-run on a newer git)", rel))
		}
		return nil, Unverifiable("cannot read attested attributes of "+rel, err)
	}
	if f := strings.Split(attr, "\x00"); len(f) < 3 || (f[2] != "unspecified" && f[2] != "unset") {
		return nil, Refused("source files changed since verifier dispatch: " + rel + " (filter driver)")
	}
	expect, err := verifierGitBytes(home, checkout.args("cat-file", "--filters", "--path="+rel, object)...)
	if err != nil {
		return nil, Unverifiable("cannot render attested source file "+rel, err)
	}
	return expect, nil
}

// verifierIndexEdit admits the stream index at Evidence time only as its
// attested bytes, or as those bytes with the attested brief's own row's
// lifecycle cells changed (nn is that row; empty when the brief has no row, and
// then nothing may change). It is the same property a row-scoped landing binds.
func verifierIndexEdit(home, commit, index, nn string, checkout verifierCheckout) error {
	checkout.source = commit
	entry, err := verifierGit(home, "ls-tree", "-z", commit, "--", index)
	if err != nil {
		return err
	}
	if entry == "" {
		return nil // never attested: the closure refuses the path if present
	}
	meta, name, _ := strings.Cut(strings.TrimSuffix(entry, "\x00"), "\t")
	f := strings.Fields(meta)
	if len(f) != 3 || name != index {
		return Unverifiable("cannot read attested stream index", fmt.Errorf("malformed entry %q", entry))
	}
	mode, object := f[0], f[2]
	data, err := verifierEntryBytes(index, filepath.Join(home, filepath.FromSlash(index)), mode)
	if err != nil {
		return err
	}
	newHash, err := verifierObjectHash(home)
	if err != nil {
		return err
	}
	if id := verifierBlobID(newHash, data); id == object {
		return nil
	}
	changed := Refused("source files changed since verifier dispatch: " + index + " (beyond the attested brief's own row lifecycle cells)")
	if mode == "120000" {
		return changed
	}
	// The own-row edit of an unconverted checkout needs no rendering, so it is
	// admitted even on a git that cannot pin the attribute source.
	ownRowEdit := func(base []byte) bool {
		if nn == "" {
			return false
		}
		rebased, _, _, err := RebaseNamedRows(base, data, []string{nn})
		return err == nil && bytes.Equal(rebased, data)
	}
	raw, err := verifierGitBytes(home, "cat-file", "blob", object)
	if err != nil {
		return Unverifiable("cannot read attested stream index", err)
	}
	if ownRowEdit(raw) {
		return nil
	}
	rendered, err := verifierRender(home, index, object, checkout)
	if err != nil {
		return err
	}
	if bytes.Equal(rendered, data) || ownRowEdit(rendered) {
		return nil
	}
	return changed
}
