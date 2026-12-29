package worker

import (
	"os"
	"path/filepath"
	"testing"
)

// Outside a pod a worker deletes nothing but what a worker made. Its own directory it empties as ever.
func TestAWorkerDoesNotEmptyAStrangersDirectory(t *testing.T) {
	dir := t.TempDir()
	theirs := filepath.Join(dir, "theirs", "file")
	if err := os.MkdirAll(filepath.Dir(theirs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(theirs, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	of := func(dir string) *worker {
		return &worker{cfg: Config{Dir: dir}, repo: filepath.Join(dir, "repo"), home: filepath.Join(dir, "home"), tmp: filepath.Join(dir, "tmp")}
	}
	if err := of(dir).emptyDirs(); err == nil {
		t.Error("it was taken")
	}
	if _, err := os.Stat(theirs); err != nil {
		t.Fatal("it was deleted")
	}
	own := filepath.Join(dir, "own")
	if err := of(own).emptyDirs(); err != nil {
		t.Fatal(err)
	}
	left := filepath.Join(own, "repo", "left")
	if err := os.WriteFile(left, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := of(own).emptyDirs(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(left); err == nil {
		t.Error("its own was not emptied")
	}
}
