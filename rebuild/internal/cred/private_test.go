package cred

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "cache")
	if err := ensureCacheDir(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "token")
	f, err := createPrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPrivateHandle(f, false); err != nil {
		t.Error(err)
	}
	f.Close()
	if f, err := createPrivate(path); err == nil {
		f.Close()
		t.Error("made a private file over another")
	}
	unprotect(t, path)
	if f, err = os.Open(path); err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if checkPrivateHandle(f, false) == nil {
		t.Error("took an unprotected file for a private one")
	}
}
