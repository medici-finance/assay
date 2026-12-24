package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const resultRef = "refs/heads/result"

// git runs one git command in the checkout and returns its trimmed output. Hooks and other programs an
// agent may have put in the repository's configuration are switched off.
func (w *worker) git(ctx context.Context, env []string, args ...string) (string, error) {
	return w.gitIn(ctx, nil, env, args...)
}

func (w *worker) gitIn(ctx context.Context, stdin io.Reader, env []string, args ...string) (string, error) {
	argv := append([]string{"git", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false",
		"-c", "commit.gpgsign=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"-c", "fetch.unpackLimit=1"}, args...)
	res, err := w.procs.run(ctx, command{dir: w.repo, env: append(w.childEnv(), env...), argv: argv, stdin: stdin, timeout: 10 * time.Minute})
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(string(redact(res.output)))
	if res.timedOut || res.exit != 0 {
		return out, fmt.Errorf("git %s: exit %d: %s", args[0], res.exit, tail(out, 500))
	}
	return out, nil
}

// checkout makes a fresh repository with Subject checked out, and Base present when it is needed.
func (w *worker) checkout(ctx context.Context) error {
	s := w.spec
	if s.Base == "" {
		w.spec.Base, s.Base = s.Subject, s.Subject
	}
	url := w.cfg.URL + s.RepoPath
	// Only the fetches see the token, and only in their environment, before any agent or check runs.
	auth := []string{"GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader",
		"GIT_CONFIG_VALUE_0=Authorization: Bearer " + w.cfg.Token}
	giveUp := time.Now().Add(w.cfg.StartWait) // git does not say whether trying again can help
	fetch := func(args ...string) error {
		var last error
		_ = w.retry(ctx, func() error {
			_, last = w.git(ctx, auth, append(append([]string{"fetch", "--no-tags"}, args...), url, s.SubjectRef)...)
			if time.Now().After(giveUp) {
				return nil
			}
			return last
		})
		return last
	}
	if _, err := w.git(ctx, nil, "init", "-q"); err != nil {
		return err
	}
	if err := fetch("--depth=50"); err != nil {
		return err
	}
	if head, err := w.git(ctx, nil, "rev-parse", "FETCH_HEAD^{commit}"); err != nil || head != s.Subject {
		return fmt.Errorf("fetched %q, want %s: %v", head, s.Subject, err)
	}
	for _, more := range []string{"", "--deepen=500", "--unshallow"} {
		if s.Kind == "check" { // looks at one commit only
			break
		}
		if more != "" {
			if err := fetch(more); err != nil {
				return err
			}
		}
		if _, err := w.git(ctx, nil, "cat-file", "-e", s.Base+"^{commit}"); err == nil {
			break
		} else if more == "--unshallow" {
			return fmt.Errorf("base %s is not in the history of %s", s.Base, s.Subject)
		}
	}
	if s.Kind == "check" {
		return w.keepPristine()
	}
	return w.workTree(ctx)
}

func (w *worker) workTree(ctx context.Context) error {
	for _, args := range [][]string{
		{"config", "user.name", "Assay fleet"}, {"config", "user.email", "fleet@localhost"},
		{"checkout", "-q", "-B", "work", w.spec.Subject},
	} {
		if _, err := w.git(ctx, nil, args...); err != nil {
			return err
		}
	}
	if err := w.atSubject(ctx); err != nil {
		return err
	}
	return w.seedGoCache()
}

// pristine is the fetched history, held where no child can reach it: the pack file has no name any more
// once the first row's directories are made, and /proc/1/fd is closed to children.
type pristine struct {
	pack    *os.File
	shallow []byte
}

func (w *worker) keepPristine() error {
	packs, err := filepath.Glob(filepath.Join(w.repo, ".git", "objects", "pack", "*.pack"))
	if err != nil || len(packs) != 1 {
		return fmt.Errorf("fetch left %d packs, want 1 (%v)", len(packs), err)
	}
	if w.pure.pack, err = os.Open(packs[0]); err != nil {
		return err
	}
	w.pure.shallow, err = os.ReadFile(filepath.Join(w.repo, ".git", "shallow"))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return err
}

// freshRow ends whatever the last row left, deletes all it could write, and makes a new repository with
// Subject checked out. index-pack computes the name of every object from its content, so a checkout of
// Subject is Subject even if the pack had been changed; no index, configuration or hook of an earlier
// row is there to be read.
func (w *worker) freshRow(ctx context.Context) error {
	if !w.procs.sweep(5*time.Second, false) {
		return errors.New("processes of an earlier row could not be killed")
	}
	if err := w.emptyDirs(); err != nil {
		return err
	}
	if _, err := w.git(ctx, nil, "init", "-q"); err != nil {
		return err
	}
	if len(w.pure.shallow) > 0 {
		if err := os.WriteFile(filepath.Join(w.repo, ".git", "shallow"), w.pure.shallow, 0o644); err != nil {
			return err
		}
	}
	if _, err := w.pure.pack.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := w.gitIn(ctx, w.pure.pack, nil, "index-pack", "--stdin"); err != nil {
		return err
	}
	return w.workTree(ctx)
}

// atSubject confirms that the checkout is exactly Subject, ignoring untracked files.
func (w *worker) atSubject(ctx context.Context) error {
	head, err := w.git(ctx, nil, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	dirty, err := w.git(ctx, nil, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return err
	}
	if head != w.spec.Subject || dirty != "" {
		return fmt.Errorf("checkout is not %s: HEAD %s, changes %q", w.spec.Subject, head, tail(dirty, 200))
	}
	return nil
}

var errNoChange = errors.New("no change")

// snapshot commits the whole working tree as one commit on Base and returns the commit and its tree.
// It uses its own copy of the index, so it can run beside an agent. Any commits the agent made
// itself are folded in.
func (w *worker) snapshot(ctx context.Context, message string) (commit, tree string, err error) {
	index := filepath.Join(w.cfg.Dir, "snapshot-index")
	_ = os.Remove(index)
	_ = os.Remove(index + ".lock")
	env := []string{"GIT_INDEX_FILE=" + index}
	if b, err := os.ReadFile(filepath.Join(w.repo, ".git", "index")); err == nil {
		if err := os.WriteFile(index, b, 0o600); err != nil {
			return "", "", err
		}
	}
	if _, err = w.git(ctx, env, "add", "-A"); err != nil {
		return "", "", err
	}
	if tree, err = w.git(ctx, env, "write-tree"); err != nil {
		return "", "", err
	}
	base, err := w.git(ctx, nil, "rev-parse", w.spec.Base+"^{tree}")
	if err != nil {
		return "", "", err
	}
	if tree == base {
		return "", tree, errNoChange
	}
	who := []string{"GIT_AUTHOR_NAME=Assay fleet", "GIT_AUTHOR_EMAIL=fleet@localhost",
		"GIT_COMMITTER_NAME=Assay fleet", "GIT_COMMITTER_EMAIL=fleet@localhost"}
	commit, err = w.git(ctx, who, "commit-tree", tree, "-p", w.spec.Base, "-m", message)
	return commit, tree, err
}

// bundle packs Base..commit as refs/heads/result.
func (w *worker) bundle(ctx context.Context, commit string) ([]byte, error) {
	if _, err := w.git(ctx, nil, "update-ref", resultRef, commit); err != nil {
		return nil, err
	}
	file := filepath.Join(w.cfg.Dir, "result.bundle")
	defer func() { _ = os.Remove(file) }()
	if _, err := w.git(ctx, nil, "bundle", "create", "-q", file, resultRef, "^"+w.spec.Base); err != nil {
		return nil, err
	}
	return os.ReadFile(file)
}

func tail(s string, n int) string {
	if len(s) > n {
		return "…" + strings.ToValidUTF8(s[len(s)-n:], "")
	}
	return s
}
