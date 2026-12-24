// Package gitkeep maintains the object store and the temporary references of a repository, offline, one run at a time.
package gitkeep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	coordinatorLock = "assay-maintenance.lock"
	TempRefLock     = "assay-maintenance-temprefs.lock"
	successName     = "assay-maintenance.json"
	attemptName     = "assay-maintenance-attempt.json"
	activeMark      = "assay-maintenance-active.json"

	maxListed = 4096
)

// openFile words kit's refusals for this package's files.
func openFile(path, what string, create bool) (*os.File, error) {
	f, err := kit.OpenRegular(path, create)
	var at *os.PathError
	switch {
	case err == nil:
		return f, nil
	case errors.As(err, &at):
		at.Op = "open maintenance " + what
		return nil, err
	case !create:
		return nil, errors.New("maintenance state is not a regular file")
	}
	return nil, errors.New(strings.Replace(err.Error(), "roster file must be regular", "maintenance lock must be a regular file", 1))
}

func OpenLock(path string) (*os.File, error) { return openFile(path, "lock", true) }

// tryLock takes a lock file at once. ok is false when another process has it.
func tryLock(path string) (release func(), ok bool, err error) {
	f, err := OpenLock(path)
	if err != nil {
		return nil, false, err
	}
	if err := kit.TryLockExclusive(f); err != nil {
		f.Close()
		if errors.Is(err, kit.ErrLockBusy) {
			return nil, false, nil
		}
		if filepath.Base(path) == coordinatorLock {
			err = fmt.Errorf("maintenance: lock could not be acquired: %w", err)
		}
		return nil, false, err
	}
	return func() { _ = kit.UnlockFile(f); f.Close() }, true, nil
}

func readFile(path string, limit int64) ([]byte, error) {
	f, err := openFile(path, "state", false)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, limit+1))
	if err := errors.Join(readErr, f.Close()); err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("maintenance: metadata file exceeds inventory budget")
	}
	return data, nil
}

// list reads a real directory of at most limit entries.
func list(ctx context.Context, dir string, limit int, tooMany string) ([]os.DirEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := openDir(dir)
	if err != nil {
		return nil, err
	}
	entries, readErr := f.ReadDir(limit + 1)
	closeErr := f.Close()
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(entries) > limit {
		return nil, errors.New(tooMany)
	}
	return entries, nil
}

func packs(ctx context.Context, common string) ([]os.DirEntry, error) {
	return list(ctx, filepath.Join(common, "objects", "pack"), maxListed, "maintenance: pack directory exceeds inventory budget")
}

func worktrees(common string) ([]os.DirEntry, error) {
	return list(context.Background(), filepath.Join(common, "worktrees"), maxListed, "maintenance: worktree roster exceeds inventory budget")
}

// replaceJSON writes a file at once, through a temporary one beside it.
func replaceJSON(path, pattern string, v any) error {
	f, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := writeJSON(f, v); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func writeJSON(f *os.File, v any) error {
	return errors.Join(json.NewEncoder(f).Encode(v), f.Sync(), f.Close())
}

func createJSON(path string, v any) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return writeJSON(f, v)
}

type successStamp struct {
	Version   int       `json:"version"`
	SuccessAt time.Time `json:"success_at"`
}

type attemptStamp struct {
	Version     int       `json:"version"`
	AttemptedAt time.Time `json:"attempted_at"`
}

func lastSuccess(common string) (*time.Time, error) {
	var s successStamp
	return readStamp(filepath.Join(common, successName), "success", &s, &s.Version, &s.SuccessAt)
}

func lastAttempt(common string) (*time.Time, error) {
	var s attemptStamp
	return readStamp(filepath.Join(common, attemptName), "attempt", &s, &s.Version, &s.AttemptedAt)
}

// readStamp fills stamp, whose fields are version and at. A missing file gives nil.
func readStamp(path, kind string, stamp any, version *int, at *time.Time) (*time.Time, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1024 {
		return nil, fmt.Errorf("maintenance: invalid %s stamp file", kind)
	}
	f, err := openFile(path, "state", false)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 1025))
	dec.DisallowUnknownFields()
	if err := dec.Decode(stamp); err != nil {
		return nil, fmt.Errorf("maintenance: invalid %s stamp: %w", kind, err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("maintenance: trailing %s stamp data", kind)
	}
	if *version != 1 || at.IsZero() || at.After(time.Now()) {
		return nil, fmt.Errorf("maintenance: invalid or future %s timestamp", kind)
	}
	return at, nil
}

func commonDir(repo string) (string, error) {
	common, err := git.CommonDir(repo)
	if err != nil {
		return "", err
	}
	if common, err = filepath.EvalSymlinks(common); err != nil {
		return "", fmt.Errorf("maintenance: common directory is unreadable: %w", err)
	}
	return filepath.Abs(common)
}

// checkActive refuses after a run whose children may still be at work.
func checkActive(common string) error {
	_, err := os.Lstat(filepath.Join(common, activeMark))
	if err == nil {
		return errors.New("maintenance: prior run process cleanup is unconfirmed; an operator must confirm its children have stopped " +
			"before removing the active marker")
	}
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func beginActive(common string) error {
	return createJSON(filepath.Join(common, activeMark), struct {
		Version   int       `json:"version"`
		StartedAt time.Time `json:"started_at"`
	}{1, time.Now().UTC()})
}

func endActive(common string) error { return os.Remove(filepath.Join(common, activeMark)) }
