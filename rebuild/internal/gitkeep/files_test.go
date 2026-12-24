package gitkeep

import (
	"os"
	"path/filepath"
	"testing"
)

func TestActiveMarkIsExclusive(t *testing.T) {
	dir := t.TempDir()
	if err := checkActive(dir); err != nil {
		t.Fatal(err)
	}
	if err := beginActive(dir); err != nil {
		t.Fatal(err)
	}
	if checkActive(dir) == nil || beginActive(dir) == nil {
		t.Error("a second maintenance may start beside the first")
	}
	if err := endActive(dir); err != nil || checkActive(dir) != nil {
		t.Error("the mark outlives its maintenance")
	}
}

func TestReadFileIsBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := readFile(path, 5); err != nil || string(b) != "12345" {
		t.Errorf("%q, %v", b, err)
	}
	if _, err := readFile(path, 4); err == nil {
		t.Error("read past the limit")
	}
}
