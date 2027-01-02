// Package cachetest gives a test a user cache directory of its own.
//
// os.UserCacheDir asks another variable on each platform: XDG_CACHE_HOME on Linux and the BSDs,
// LocalAppData on Windows, and HOME alone on macOS. A test that sets only the first looks at the
// wrong folder on the others, and there it writes to and deletes from the real cache.
package cachetest

import (
	"os"
	"path/filepath"
	"testing"
)

// Fresh points os.UserCacheDir at an empty folder that belongs to t, and returns that folder. A
// second call in the same test gives an empty one again. It ends the test when the directory
// that os.UserCacheDir names is not one of t's own, before anything in it is touched.
//
// Call it after whatever sets HOME: a HOME outside t's own folders is replaced where the cache
// directory follows it.
func Fresh(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	own := filepath.Dir(dir) // every TempDir of one test is made in here
	point(t, dir, own)
	cache, err := os.UserCacheDir()
	if err != nil || !Within(own, cache) {
		t.Fatalf("the cache directory is %q (%v), which is not in this test's folder %s", cache, err, own)
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(cache)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		if err := os.RemoveAll(filepath.Join(cache, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	return cache
}

// None leaves t without a usable cache directory: os.UserCacheDir fails or names a relative path.
func None(t testing.TB) {
	t.Helper()
	point(t, "relative", "")
	if cache, err := os.UserCacheDir(); err == nil && filepath.IsAbs(cache) {
		t.Fatalf("the cache directory is still %s", cache)
	}
}

// point sets the variables to dir. HOME is left alone where it does not decide, and where the
// cache directory it gives is already in own.
func point(t testing.TB, dir, own string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LocalAppData", dir)
	cache, err := os.UserCacheDir()
	if err == nil && filepath.IsAbs(cache) && !Within(own, cache) {
		t.Setenv("HOME", dir)
	}
}

// Within reports whether path is inside the folder dir. A relative path, and "", is in none.
func Within(dir, path string) bool {
	if dir == "" || !filepath.IsAbs(path) {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}
