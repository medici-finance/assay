package main

import (
	"os"
	"path/filepath"
	"strings"
)

// baselines is the directory with what each repository answered last.
type baselines string

func openBaselines(env, leaf string) (baselines, error) {
	dir := os.Getenv(env)
	if dir == "" {
		dir = filepath.Join(os.TempDir(), leaf)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", refuse("cannot create state dir '%s'", dir)
	}
	f, err := os.CreateTemp(dir, ".writable-*")
	if err != nil {
		return "", refuse("state dir '%s' is not writable", dir)
	}
	f.Close()
	os.Remove(f.Name())
	return baselines(dir), nil
}

func (b baselines) path(repo string) string {
	return filepath.Join(string(b), strings.ReplaceAll(repo, "/", "__")+".state")
}

func (b baselines) has(repo string) bool {
	st, err := os.Stat(b.path(repo))
	return err == nil && !st.IsDir()
}

func (b baselines) read(repo string) (lines []string, err error) {
	raw, err := os.ReadFile(b.path(repo))
	if err != nil {
		return nil, err
	}
	for l := range strings.SplitSeq(string(raw), "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

func (b baselines) write(repo string, lines []string) error {
	f, err := os.CreateTemp(string(b), ".state-*")
	if err != nil {
		return err
	}
	for _, l := range lines {
		if err == nil {
			_, err = f.WriteString(l + "\n")
		}
	}
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(f.Name(), b.path(repo))
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
