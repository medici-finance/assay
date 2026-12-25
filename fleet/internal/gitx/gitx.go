// Package gitx runs the git commands the controller needs on its bare mirror. The mirror is a cache: everything in it can be
// rebuilt from the forge and the bundles in the database.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrConflict: the two sides do not merge cleanly.
var ErrConflict = errors.New("merge conflict")

var shaRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

// IsSHA reports whether s is a full commit id, and so safe as a git argument.
func IsSHA(s string) bool { return shaRE.MatchString(s) }

// Repo is a bare repository directory.
type Repo string

// Init creates the bare repository if needed.
func Init(ctx context.Context, dir string) (Repo, error) {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	out, err := exec.CommandContext(ctx, "git", "init", "-q", "--bare", "--initial-branch=main", dir).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git init: %s", out)
	}
	r := Repo(dir)
	// Uploaded objects are untrusted: check them on arrival, and never auto-pack under a reader.
	for _, kv := range [][2]string{{"transfer.fsckObjects", "true"}, {"gc.auto", "0"}, {"core.hooksPath", "/dev/null"}, {"http.receivepack", "false"}, {"http.uploadpack", "true"}} {
		if _, err := r.git(ctx, nil, "config", kv[0], kv[1]); err != nil {
			return "", err
		}
	}
	return r, nil
}

func (r Repo) git(ctx context.Context, env []string, args ...string) (string, error) {
	out, err := r.raw(ctx, env, nil, args...)
	if err != nil {
		return out, err
	}
	return strings.TrimSpace(out), nil
}

// feed is git with something on its standard input.
func (r Repo) feed(ctx context.Context, env []string, in string, args ...string) (string, error) {
	out, err := r.raw(ctx, env, []byte(in), args...)
	return strings.TrimSpace(out), err
}

func (r Repo) raw(ctx context.Context, env []string, in []byte, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", string(r)}, args...)...)
	cmd.Env = append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"), env...)
	var out, errb bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

func exitCode(err error) int {
	var e *exec.ExitError
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return -1
}

// Has reports whether the commit and what it needs are present.
func (r Repo) Has(ctx context.Context, sha string) bool {
	_, err := r.git(ctx, nil, "rev-parse", "--quiet", "--verify", sha+"^{tree}")
	return err == nil
}

// Contains reports whether commit is reachable from tip.
func (r Repo) Contains(ctx context.Context, tip, commit string) (bool, error) {
	_, err := r.git(ctx, nil, "merge-base", "--is-ancestor", commit, tip)
	if err == nil {
		return true, nil
	}
	if exitCode(err) == 1 {
		return false, nil
	}
	return false, err
}

// Parents returns a commit's parents.
func (r Repo) Parents(ctx context.Context, sha string) ([]string, error) {
	out, err := r.git(ctx, nil, "rev-list", "--parents", "-n1", sha)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out)[1:], nil
}

// Trailers lists commit and value of a message trailer on the first-parent line from..to; from may be "".
func (r Repo) Trailers(ctx context.Context, from, to, key string) (map[string]string, error) {
	args := []string{"log", "--first-parent", "--grep=^" + key + ": ", "--format=%H %(trailers:key=" + key + ",valueonly,separator=%x20)", to}
	if from != "" {
		args = append(args, "^"+from)
	}
	out, err := r.git(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		for _, v := range f[min(1, len(f)):] {
			found[v] = f[0]
		}
	}
	return found, nil
}

// Both gives the value of one message trailer in the commits on the first-parent line of to that carry another one too, each with the
// newest such commit. Commits with only one of the two do not count, whether they are older or newer.
func (r Repo) Both(ctx context.Context, to, key, other string) (map[string]string, error) {
	of := func(k string) string { return "%(trailers:key=" + k + ",valueonly,unfold,separator=%x20)" }
	out, err := r.git(ctx, nil, "log", "--first-parent", "--all-match", "--grep=^"+key+": ", "--grep=^"+other+": ", "--format=%H%x09"+of(key)+"%x09"+of(other), to)
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 3 || strings.TrimSpace(f[2]) == "" {
			continue
		}
		for _, v := range strings.Fields(f[1]) {
			if found[v] == "" { // the newest comes first
				found[v] = f[0]
			}
		}
	}
	return found, nil
}

// SetRef points ref at sha so that readers can fetch it.
func (r Repo) SetRef(ctx context.Context, ref, sha string) error {
	_, err := r.git(ctx, nil, "update-ref", ref, sha)
	return err
}

// DelRef removes a ref; a missing one is fine.
func (r Repo) DelRef(ctx context.Context, ref string) {
	_, _ = r.git(ctx, nil, "update-ref", "-d", ref)
}

// Unbundle imports a bundle that carries refs/heads/result and returns that commit.
func (r Repo) Unbundle(ctx context.Context, data []byte, keepRef string) (string, error) {
	f, err := os.CreateTemp("", "bundle-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if err2 := f.Close(); err == nil {
		err = err2
	}
	if err != nil {
		return "", err
	}
	if _, err := r.git(ctx, nil, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", f.Name(), "+refs/heads/result:"+keepRef); err != nil {
		return "", err
	}
	return r.git(ctx, nil, "rev-parse", "--verify", keepRef+"^{commit}")
}

// Changed lists the paths that differ between two commits, renames shown as both paths.
func (r Repo) Changed(ctx context.Context, from, to string) ([]string, error) {
	out, err := r.git(ctx, nil, "diff-tree", "-r", "--no-renames", "--name-only", "-z", from, to)
	if err != nil {
		return nil, err
	}
	out = strings.Trim(out, "\x00")
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\x00"), nil
}

// Merge makes the commit that joins the one commit head into parent. The same inputs always give the same commit id.
func (r Repo) Merge(ctx context.Context, parent, head, message string, at time.Time) (string, error) {
	tree, err := r.git(ctx, nil, "merge-tree", "--write-tree", "--no-messages", "--merge-base="+head+"^", parent, head)
	if err != nil {
		if exitCode(err) == 1 {
			return "", ErrConflict
		}
		return "", err
	}
	tree, _, _ = strings.Cut(tree, "\n")
	return r.commitTree(ctx, tree, []string{parent, head}, "Assay fleet", "fleet@localhost", message, at)
}

// Existing returns those of the paths that are files at a commit.
func (r Repo) Existing(ctx context.Context, sha string, paths []string) (out []string, err error) {
	all, err := r.git(ctx, nil, "ls-tree", "-r", "-z", "--name-only", sha)
	if err != nil {
		return nil, err
	}
	there := map[string]bool{}
	for _, p := range strings.Split(all, "\x00") {
		there[p] = true
	}
	for _, p := range paths {
		if there[p] {
			out = append(out, p)
		}
	}
	return out, nil
}

// Links returns which of the paths are no plain files at a commit: symbolic links and submodules.
func (r Repo) Links(ctx context.Context, sha string, paths []string) (out []string, err error) {
	all, err := r.git(ctx, nil, "ls-tree", "-r", "-z", sha)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(all, "\x00") {
		if meta, p, _ := strings.Cut(line, "\t"); (strings.HasPrefix(meta, "120000 ") || strings.HasPrefix(meta, "160000 ")) && slices.Contains(paths, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// File returns a file's text at a commit; ok is false when there is no such file.
func (r Repo) File(ctx context.Context, sha, path string) (text string, ok bool, err error) {
	out, err := r.git(ctx, nil, "ls-tree", "-z", sha, "--", path)
	if err != nil {
		return "", false, err
	}
	f := strings.Fields(out)
	if len(f) < 3 || f[0] != "100644" { // never through a link
		return "", false, nil
	}
	text, err = r.raw(ctx, nil, nil, "cat-file", "blob", f[2])
	return text, err == nil, err
}

// Commit makes a commit on parent that sets the given files. The same inputs always give the same commit id.
func (r Repo) Commit(ctx context.Context, parent string, files map[string]string, name, email, message string, at time.Time) (string, error) {
	dir, err := os.MkdirTemp("", "index-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	index := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	if _, err := r.git(ctx, index, "read-tree", parent); err != nil {
		return "", err
	}
	var list strings.Builder
	for path, text := range files {
		blob, err := r.raw(ctx, nil, []byte(text), "hash-object", "-w", "--stdin")
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&list, "100644 %s\t%s\x00", strings.TrimSpace(blob), path)
	}
	if _, err := r.raw(ctx, index, []byte(list.String()), "update-index", "-z", "--add", "--index-info"); err != nil {
		return "", err
	}
	tree, err := r.git(ctx, index, "write-tree")
	if err != nil {
		return "", err
	}
	return r.commitTree(ctx, tree, []string{parent}, name, email, message, at)
}

func (r Repo) commitTree(ctx context.Context, tree string, parents []string, name, email, message string, at time.Time) (string, error) {
	date := fmt.Sprintf("%d +0000", at.Unix())
	env := []string{"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + email, "GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_NAME=" + name, "GIT_COMMITTER_EMAIL=" + email, "GIT_COMMITTER_DATE=" + date}
	args := []string{"commit-tree", tree}
	for _, p := range parents {
		args = append(args, "-p", p)
	}
	return r.git(ctx, env, append(args, "-m", message)...)
}

// MakeTag writes an annotated tag object that points at the empty blob, and returns its id. The message is kept byte for byte.
func (r Repo) MakeTag(ctx context.Context, name, tagger, message string, at time.Time) (string, error) {
	blob, err := r.feed(ctx, nil, "", "hash-object", "-w", "--stdin")
	if err != nil {
		return "", err
	}
	return r.feed(ctx, nil, fmt.Sprintf("object %s\ntype blob\ntag %s\ntagger %s %d +0000\n\n%s", blob, name, tagger, at.Unix(), message), "hash-object", "-w", "-t", "tag", "--stdin")
}

// Tag reads an annotated tag object: its message, and its date in Unix seconds (0 when it has none).
func (r Repo) Tag(ctx context.Context, id string) (message string, at int64, err error) {
	out, err := r.git(ctx, nil, "cat-file", "tag", id)
	if err != nil {
		return "", 0, err
	}
	head, message, _ := strings.Cut(out, "\n\n")
	for _, l := range strings.Split(head, "\n") {
		if f := strings.Fields(l); len(f) > 3 && f[0] == "tagger" {
			at, _ = strconv.ParseInt(f[len(f)-2], 10, 64)
		}
	}
	return message, at, nil
}
