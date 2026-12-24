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
	return r.gitIn(ctx, env, "", args...)
}

func (r Repo) gitIn(ctx context.Context, env []string, stdin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", string(r)}, args...)...)
	cmd.Env = append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"), env...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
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
	defer os.Remove(f.Name())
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
	date := fmt.Sprintf("%d +0000", at.Unix())
	env := []string{"GIT_AUTHOR_NAME=Assay fleet", "GIT_AUTHOR_EMAIL=fleet@localhost", "GIT_AUTHOR_DATE=" + date,
		"GIT_COMMITTER_NAME=Assay fleet", "GIT_COMMITTER_EMAIL=fleet@localhost", "GIT_COMMITTER_DATE=" + date}
	return r.git(ctx, env, "commit-tree", tree, "-p", parent, "-p", head, "-m", message)
}

// MakeTag writes an annotated tag object that points at the empty blob, and returns its id. The message is kept byte for byte.
func (r Repo) MakeTag(ctx context.Context, name, tagger, message string, at time.Time) (string, error) {
	blob, err := r.gitIn(ctx, nil, "", "hash-object", "-w", "--stdin")
	if err != nil {
		return "", err
	}
	return r.gitIn(ctx, nil, fmt.Sprintf("object %s\ntype blob\ntag %s\ntagger %s %d +0000\n\n%s", blob, name, tagger, at.Unix(), message), "hash-object", "-w", "-t", "tag", "--stdin")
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
