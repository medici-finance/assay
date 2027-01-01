package testbin

import (
	"os"
	"path/filepath"
	"testing"
)

// regression: #10416
func TestRunRemovesDirs(t *testing.T) {
	// The folders go under an empty temp root of this test's own, so what is left is countable.
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	t.Setenv("TMP", root) // Windows reads TMP first.

	if _, err := Dir("x-bin-"); err == nil {
		t.Fatal("Dir outside Run made a folder that nothing would remove")
	}
	code := Run(func() int {
		dir, err := Dir("x-bin-")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "x"), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		if left, err := os.ReadDir(root); err != nil || len(left) != 1 {
			t.Fatalf("temp root during the run: %v %v, want the one folder", left, err)
		}
		return 7
	})
	if code != 7 {
		t.Fatalf("Run = %d, want the code its run returned", code)
	}
	if left, err := os.ReadDir(root); err != nil || len(left) != 0 {
		t.Fatalf("temp root after Run: %v %v, want empty", left, err)
	}
	if _, err := Dir("x-bin-"); err == nil {
		t.Fatal("Dir still allowed after Run returned")
	}
}
