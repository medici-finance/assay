package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A version-2 (cross-repository) bracket whose deliverable home lists Go
// module roots. The open step downloads the home's roots; the container step
// must check the receipt's cache against that same home. The brief lives in
// a tracking checkout that is a Git repository with module roots of its own,
// so a container step that derives its home from the brief reads the wrong
// manifest.

// withTrackingModuleRoots makes the tracking checkout a Git repository whose
// own module-roots manifest lists a root the home does not.
func withTrackingModuleRoots(t *testing.T, tracking string) {
	t.Helper()
	gitInit(t, tracking, "fixture", "fixture@example.invalid")
	p := filepath.Join(tracking, filepath.FromSlash(moduleRootsManifest))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	putFile(t, p, "tracking/only\n")
	runGit(t, tracking, "add", ".")
	runGit(t, tracking, "commit", "-m", "tracking")
}

// regression: #8766
// TestCrossRepoModRootsHome: the container step of a version-2 bracket never
// takes the brief's repository (the tracking checkout) as its home. Without
// --root it refuses before any row, naming --root, instead of comparing the
// receipt's module cache with the tracking checkout's roots; with --root
// naming the tracking checkout it refuses on the binding, again naming
// --root; with --root naming the deliverable home the row runs.
func TestCrossRepoModRootsHome(t *testing.T) {
	fx, tracking := newCrossRepoFixture(t)
	t.Setenv("DESK_LOOP", "")
	withModuleRoots(t, fx)
	withTrackingModuleRoots(t, tracking)
	stubDownload(t)
	stubAmbient(t, t.TempDir())
	clock := fixedClock(t)
	cache := filepath.Join(t.TempDir(), "modcache")
	putFile(t, fx.check, crossCheck(t, crossBinding(t, fx), tracking, fx.home))

	res, out := captureVerifyrunOut(t, []string{"--open-bracket", "--root", fx.home, "--brief", fx.brief, "--out", fx.receipt, "--module-cache", cache})
	if res.code != verifyrunExitPass {
		t.Fatalf("open: exit %d: %s", res.code, out)
	}
	containerModuleEnv(t, cache)
	stubMountRO(t, true)
	before := getFile(t, fx.brief)
	tail := []string{"--admission-receipt", fx.receipt, "--container-image-digest", fixtureImage, "--witness", fx.witness}

	for _, tc := range []struct {
		name string
		root []string
	}{
		{"no --root", nil},
		{"--root the tracking checkout", []string{"--root", tracking}},
	} {
		args := append([]string{"--sandbox=" + sandboxContainerNetns, "--brief", fx.brief}, tc.root...)
		res, stderr := captureVerifyrun(t, append(args, tail...))
		if res.code == verifyrunExitPass || !strings.Contains(stderr, "--root") || strings.Contains(stderr, "but the home lists") {
			t.Errorf("%s: exit %d stderr %q; want a refusal naming --root, not a module-roots mismatch against the tracking checkout", tc.name, res.code, stderr)
		}
		fx.assertNothingRan(t, before)
	}

	*clock = clock.Add(time.Minute)
	if res, stderr := captureVerifyrun(t, fx.runArgs()); res.code != verifyrunExitPass {
		t.Fatalf("--root the deliverable home: exit %d stderr %q", res.code, stderr)
	}
	if _, err := os.Stat(fx.marker); err != nil {
		t.Fatal("the container run with --root naming the deliverable home did not execute its row")
	}
}
