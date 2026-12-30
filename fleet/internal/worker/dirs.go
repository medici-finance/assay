package worker

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// shared are the places outside WORKDIR that every process may write to. In a pod the rest of the root
// file system is read-only.
var shared = []string{"/tmp", "/var/tmp", "/dev/shm"}

func (w *worker) goCache() string { return filepath.Join(w.home, ".cache", "go-build") }

// emptyDirs deletes everything earlier commands could have written and makes new, empty directories.
func (w *worker) emptyDirs() error {
	places, mark := []string{w.cfg.Dir}, filepath.Join(w.cfg.Dir, ".fleet-worker")
	if os.Getpid() == 1 { // otherwise they are shared with strangers
		places = append(places, shared...)
	} else if names, err := os.ReadDir(w.cfg.Dir); err == nil && len(names) > 0 { // outside a pod this may be anybody's
		if _, err := os.Lstat(mark); err != nil {
			return fmt.Errorf("%s holds files that no worker made, and a worker starts by deleting everything there; give it an empty directory with WORKDIR", w.cfg.Dir)
		}
	}
	for _, p := range places {
		if err := empty(p); err != nil {
			return err
		}
	}
	if os.Getpid() == 1 {
		if err := removeIPC(); err != nil {
			return fmt.Errorf("what earlier commands left in shared memory, semaphores or queues: %w", err)
		}
	}
	for _, d := range []string{w.repo, w.home, w.tmp, w.goCache()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(mark, nil, 0o644); err != nil {
		return err
	}
	// Each go command would otherwise leave a process behind that writes to HOME.
	quiet := filepath.Join(w.home, ".config", "go", "telemetry")
	if err := os.MkdirAll(quiet, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(quiet, "mode"), []byte("off"), 0o644)
}

// seedGoCache starts the Go build cache with the one in the image, if there is one that no child can alter.
func (w *worker) seedGoCache() error {
	if seed := os.Getenv("GOCACHE"); seed != "" && !alterable(seed) {
		return os.CopyFS(w.goCache(), os.DirFS(seed))
	}
	return nil
}

// empty deletes what is in dir. What belongs to another user, and so was not made by a command of this
// worker, may stay.
func empty(dir string) error {
	names, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		if os.Chmod(dir, 0o755) != nil {
			return err
		}
		if names, err = os.ReadDir(dir); err != nil {
			return err
		}
	}
	for _, n := range names {
		p := filepath.Join(dir, n.Name())
		if os.RemoveAll(p) == nil {
			continue
		}
		// Directories without write permission, such as those of a Go module cache.
		if ownedByMe(dir) {
			_ = os.Chmod(dir, 0o755)
		}
		_ = filepath.WalkDir(p, func(q string, d fs.DirEntry, _ error) error {
			if d != nil && d.IsDir() {
				_ = os.Chmod(q, 0o700)
			}
			return nil
		})
		if err := os.RemoveAll(p); err != nil && ownedByMe(p) {
			return err
		}
	}
	return nil
}
