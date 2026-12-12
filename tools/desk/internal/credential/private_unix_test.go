//go:build unix

package credential

import (
	"os"
	"testing"
)

func checkPrivateAccess(t *testing.T, path string, directory bool) {
	t.Helper()
	want := os.FileMode(0o600)
	if directory {
		want = 0o700
	}
	if st, err := os.Lstat(path); err != nil || st.IsDir() != directory || st.Mode().Perm() != want {
		t.Fatalf("expected mode %o, got %v, %v", want, st, err)
	}
}

func changeProtection(t *testing.T, path string) {
	t.Helper()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
}
