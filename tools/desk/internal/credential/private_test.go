package credential

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/custodytest"
)

// regression: F-output-publication
func TestPrivatePublication(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	path := filepath.Join(dir, "fixture")
	for _, content := range []string{"first", "second"} {
		checked := false
		err := WriteTokenCache(path, content, func() {
			checkPrivateAccess(t, dir, true)
			tmp := stagedFile(t, dir)
			checkPrivateAccess(t, tmp, false)
			checked = true
		})
		if err != nil || !checked {
			t.Fatalf("publication failed: %v", err)
		}
		checkPrivateAccess(t, path, false)
		if data, err := os.ReadFile(path); err != nil || string(data) != content {
			t.Fatalf("incorrect contents, err=%v", err)
		}
	}
	err := WriteTokenCache(path, "third", func() { changeProtection(t, stagedFile(t, dir)) })
	if err == nil {
		t.Fatal("published after protection changed")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "second" {
		t.Fatalf("lost prior file, err=%v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("unexpected entries after refusal: %v, %v", entries, err)
	}
}

func stagedFile(t *testing.T, dir string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one temporary file: %v, %v", files, err)
	}
	return files[0]
}

// regression: F-output-publication
func TestPrivatePublicationRechecksAccess(t *testing.T) {
	dir := custodytest.PrivateTempDir(t)
	path := filepath.Join(dir, "fixture")
	checked := false
	err := WriteTokenCache(path, "dummy", func() {
		checked = true
		changeProtection(t, stagedFile(t, dir))
	})
	if !checked {
		t.Fatalf("publication stopped before staging: %v", err)
	}
	if err == nil {
		t.Fatal("published after protection changed")
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected published file: %v", err)
	}
}
