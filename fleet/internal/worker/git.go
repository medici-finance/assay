package worker

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	resultRef = "refs/heads/result"
	mainRef   = "refs/remotes/origin/main"
)

// git runs one git command in the checkout and returns its trimmed output.
func (w *worker) git(ctx context.Context, env []string, args ...string) (string, error) {
	out, err := w.rawGit(ctx, env, args...)
	return strings.TrimSpace(out), err
}

// rawGit gives the output as it is, since a list of names can begin with a space, or an error with the end of it. Hooks and other programs an
// agent may have put in the repository's configuration are switched off.
// Without a limit git starts a thread for each processor of the node, and each needs memory of its own.
func (w *worker) rawGit(ctx context.Context, env []string, args ...string) (string, error) {
	argv := append([]string{"git", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false",
		"-c", "commit.gpgsign=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"-c", "fetch.unpackLimit=1",
		"-c", "pack.threads=4"}, args...)
	res, err := w.procs.run(ctx, command{dir: w.repo, env: append(w.childEnv(), env...), argv: argv, timeout: 10 * time.Minute})
	if err != nil {
		return "", err
	}
	out := string(res.output)
	if res.timedOut || res.exit != 0 {
		return "", fmt.Errorf("git %s: exit %d: %s", args[0], res.exit, tail(strings.TrimSpace(out), 500))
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
	// Checks compare with main and read old commits, so they get what a clone has: all history, and origin/main.
	want, depth := []string{s.SubjectRef}, []string{"--depth=50"}
	if s.Kind == "check" {
		want, depth = append(want, "+refs/heads/main:"+mainRef), nil
	}
	if s.Earlier != "" {
		want = append(want, s.EarlierRef)
	}
	if s.SeenRef != "" {
		want = append(want, s.SeenRef)
	}
	fetch := func(args ...string) error {
		var last error
		_ = w.retry(ctx, func() error {
			_, last = w.git(ctx, auth, slices.Concat([]string{"fetch", "--no-tags"}, args, []string{url}, want)...)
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
	if err := fetch(depth...); err != nil {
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
		return w.keepPristine(ctx)
	}
	if err := w.workTree(ctx); err != nil || s.Earlier == "" {
		return err
	}
	return w.carry(ctx)
}

// carry brings the change of the try before into the working tree, on top of today's main. If it does not fit there, the tree stays as it is
// and the agent is told where the change is.
func (w *worker) carry(ctx context.Context) error {
	_, err := w.git(ctx, nil, "cherry-pick", "--no-commit", w.spec.Earlier)
	if err == nil {
		w.spec.Carried = true
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	log.Print("worker: the earlier change does not fit on today's main: ", err)
	if _, err := w.git(ctx, nil, "reset", "-q", "--hard", w.spec.Subject); err != nil {
		return err
	}
	return w.atSubject(ctx)
}

func (w *worker) workTree(ctx context.Context) error {
	if o := w.spec.Origin; o != "" {
		if _, err := w.git(ctx, nil, "remote", "add", "origin", o); err != nil {
			return err
		}
	}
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

// pristine is the fetched history, held where no child can reach it: its files have no names any more once
// the first row's directories are made, and /proc/1/fd is closed to children.
type pristine struct {
	files []pristineFile
	main  string // where main was
}

type pristineFile struct {
	name string // below .git
	file *os.File
	sum  [sha256.Size]byte
}

func (w *worker) keepPristine(ctx context.Context) (err error) {
	if w.pure.main, err = w.git(ctx, nil, "rev-parse", "--verify", mainRef); err != nil {
		return err
	}
	dir := filepath.Join(w.repo, ".git")
	packs, err := filepath.Glob(filepath.Join(dir, "objects", "pack", "*.pack"))
	if err != nil || len(packs) != 1 {
		return fmt.Errorf("fetch left %d packs, want 1 (%v)", len(packs), err)
	}
	for _, p := range []string{packs[0], strings.TrimSuffix(packs[0], ".pack") + ".idx"} {
		name, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		f := pristineFile{name: name}
		if f.file, err = os.Open(p); err != nil {
			return err
		}
		h := sha256.New()
		if _, err := io.Copy(h, f.file); err != nil {
			return err
		}
		h.Sum(f.sum[:0])
		w.pure.files = append(w.pure.files, f)
	}
	return nil
}

// restore writes the kept files into the new repository, and fails if they are not what was fetched.
func (p pristine) restore(dir string) error {
	for _, f := range p.files {
		if _, err := f.file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		out, err := os.OpenFile(filepath.Join(dir, f.name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(io.MultiWriter(out, h), f.file)
		if err := errors.Join(err, out.Close()); err != nil {
			return err
		}
		if [sha256.Size]byte(h.Sum(nil)) != f.sum {
			return errors.New("the fetched history was changed")
		}
	}
	return nil
}

// freshRow ends whatever the last row left, deletes all it could write, and makes a new repository with
// Subject checked out from the fetched history. No index, configuration or hook of an earlier row is there to
// be read.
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
	if err := w.pure.restore(filepath.Join(w.repo, ".git")); err != nil {
		return err
	}
	if _, err := w.git(ctx, nil, "update-ref", mainRef, w.pure.main); err != nil {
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
