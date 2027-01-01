// Package gitx runs the git commands the controller needs on its bare mirror. The mirror is a cache: everything in it can be
// rebuilt from the forge and the bundles in the database.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/pgroup"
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
	// Only this process works here, so a lock is left from one that was killed. It would stand in the way for ever.
	_ = filepath.WalkDir(dir, func(p string, _ fs.DirEntry, _ error) error {
		if strings.HasSuffix(p, ".lock") {
			_ = os.Remove(p)
		}
		return nil
	})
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
	if err := pgroup.Run(ctx, cmd); err != nil {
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
	dir, err := os.MkdirTemp("", "bundle-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	file := filepath.Join(dir, "bundle")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return "", err
	}
	// Before anything is stored: a commit that is here without its history would pass for one that can be built on.
	if _, err := r.git(ctx, nil, "bundle", "verify", "--quiet", file); err != nil {
		return "", err
	}
	// Git 2.43 does not check the objects of a bundle, whatever the settings say. They follow the first empty line.
	_, pack, _ := bytes.Cut(data, []byte("\n\n"))
	if _, err := r.raw(ctx, nil, pack, "index-pack", "--stdin", "--fix-thin", "--fsck-objects"); err != nil {
		return "", err
	}
	if _, err := r.git(ctx, nil, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", file, "+refs/heads/result:"+keepRef); err != nil {
		return "", err
	}
	return r.git(ctx, nil, "rev-parse", "--verify", keepRef+"^{commit}")
}

// Changed lists the paths that differ between two commits, renames shown as both paths. Lists of names are read raw: a name may begin or end
// with a space.
func (r Repo) Changed(ctx context.Context, from, to string) ([]string, error) {
	out, err := r.raw(ctx, nil, nil, "diff-tree", "-r", "--no-renames", "--name-only", "-z", from, to)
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
	tree, _, _ = strings.Cut(tree, "\n")
	switch {
	case exitCode(err) == 1 && IsSHA(tree): // git answers 1 for a commit it does not have too, but then it writes no tree
		return "", ErrConflict
	case err != nil:
		return "", err
	}
	return r.commitTree(ctx, tree, []string{parent, head}, "Assay fleet", "fleet@localhost", message, at)
}

// Existing returns those of the paths that are files at a commit.
func (r Repo) Existing(ctx context.Context, sha string, paths []string) (out []string, err error) {
	all, err := r.raw(ctx, nil, nil, "ls-tree", "-r", "-z", "--name-only", sha)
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

// Entries gives what a commit has at each of these paths: mode, kind and id. One that is not there has none.
func (r Repo) Entries(ctx context.Context, sha string, paths []string) (map[string]string, error) {
	all, err := r.raw(ctx, nil, nil, "ls-tree", "-r", "-z", sha)
	if err != nil {
		return nil, err
	}
	there, out := map[string]string{}, map[string]string{}
	for line := range strings.SplitSeq(all, "\x00") {
		meta, p, _ := strings.Cut(line, "\t")
		there[p] = meta
	}
	for _, p := range paths {
		if meta := there[p]; meta != "" {
			out[p] = meta
		}
	}
	return out, nil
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
