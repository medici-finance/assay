package cachetest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFreshIsEmptyAndTheTestsOwn(t *testing.T) {
	t.Setenv("HOME", filepath.Join(t.TempDir(), "home"))
	for range 2 {
		cache := Fresh(t)
		if got, err := os.UserCacheDir(); err != nil || got != cache {
			t.Fatalf("os.UserCacheDir says %q (%v), want %q", got, err, cache)
		}
		if left, err := os.ReadDir(cache); err != nil || len(left) != 0 {
			t.Fatalf("the cache directory holds %v (%v), want nothing", left, err)
		}
		if err := os.WriteFile(filepath.Join(cache, "kept"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	None(t)
	if got, err := os.UserCacheDir(); err == nil && filepath.IsAbs(got) {
		t.Errorf("there is still a cache directory: %s", got)
	}
}

// A cache directory in a real home is never taken for the test's own.
func TestFreshLeavesARealHome(t *testing.T) {
	real := t.TempDir()
	kept := filepath.Join(real, "kept")
	if err := os.WriteFile(kept, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(name, real)
	}
	t.Run("another test", func(t *testing.T) {
		if cache := Fresh(t); Within(real, cache) || cache == real {
			t.Errorf("the cache directory is in the real home: %s", cache)
		}
	})
	if _, err := os.Stat(kept); err != nil {
		t.Error(err)
	}
}

func TestWithin(t *testing.T) {
	dir := t.TempDir()
	for path, want := range map[string]bool{
		filepath.Join(dir, "a", "b"): true, dir: false, filepath.Dir(dir): false, dir + "x": false, "": false, "a": false,
	} {
		if got := Within(dir, path); got != want {
			t.Errorf("Within(%q, %q) = %v, want %v", dir, path, got, want)
		}
	}
}
