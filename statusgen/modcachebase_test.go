package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Fail-first base modules in the open step's --module-cache (#8409). The
// fixture is the container bracket fixture with the module-roots manifest; the
// base commit requires one module version and HEAD another. No container
// engine, module proxy or network is used.

// baseModuleFixture commits the manifest and tools/desk at golang.org/x/text
// v0.43.0 (the base), then moves tools/desk to v0.44.0 (HEAD). It returns the
// full base and pre-manifest commits.
func baseModuleFixture(t *testing.T, fx containerFixture) (base, before string) {
	t.Helper()
	before = gitOutT(t, fx.home, "rev-parse", "HEAD")
	withModuleRoots(t, fx)
	base = gitOutT(t, fx.home, "rev-parse", "HEAD")
	putFile(t, filepath.Join(fx.home, "tools", "desk", "go.mod"), "module example.com/desk\n\ngo 1.27.0\n\nrequire golang.org/x/text v0.44.0\n")
	putFile(t, filepath.Join(fx.home, "tools", "desk", "go.sum"), "golang.org/x/text v0.44.0 h1:fixture=\ngolang.org/x/text v0.44.0/go.mod h1:fixture=\n")
	runGit(t, fx.home, "commit", "-am", "head moves tools/desk")
	prev := failFirstMergeBase
	failFirstMergeBase = func(string) string { return base }
	t.Cleanup(func() { failFirstMergeBase = prev })
	return base, before
}

// recordGoMods wraps the faked download to record the go.mod each call read.
func recordGoMods(t *testing.T) *[]string {
	t.Helper()
	var mods []string
	inner := goModDownload
	goModDownload = func(dir string, env []string) ([]byte, error) {
		b, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
		mods = append(mods, string(b))
		return inner(dir, env)
	}
	t.Cleanup(func() { goModDownload = inner })
	return &mods
}

// regression: #8409
// TestModCacheBaseDownload: --fail-first at the open step downloads the base
// commit's requirements into the same fresh cache, after the head's, from the
// base's own go.mod/go.sum read out of git into a directory outside the home,
// and the receipt binds the base. Before the fix the open step refused
// --fail-first, so the cache held only the head's modules and every base row
// that needed others recorded unproven.
func TestModCacheBaseDownload(t *testing.T) {
	fx := newContainerFixture(t)
	t.Setenv("DESK_LOOP", "")
	base, _ := baseModuleFixture(t, fx)
	dl := stubDownload(t)
	mods := recordGoMods(t)
	stubAmbient(t, t.TempDir())
	fixedClock(t)
	cache := filepath.Join(t.TempDir(), "modcache")
	putFile(t, fx.check, validCheck)
	treeBefore, err := homeTreeDigest(fx.home)
	if err != nil {
		t.Fatal(err)
	}

	res, out := captureVerifyrunOut(t, []string{"--open-bracket", "--root", fx.home, "--brief", fx.brief, "--out", fx.receipt, "--module-cache", cache, "--fail-first", "--base", base})
	if res.code != verifyrunExitPass {
		t.Fatalf("open --fail-first: exit %d: %s", res.code, out)
	}
	if len(dl.calls) != 2 || dl.calls[0] != filepath.Join(fx.home, "tools", "desk") {
		t.Fatalf("download calls %v, want the home's tools/desk then the base's", dl.calls)
	}
	if _, inside := relWithin(fx.home, dl.calls[1]); inside || !strings.HasSuffix(filepath.ToSlash(dl.calls[1]), "/base/tools/desk") {
		t.Fatalf("the base download ran in %s, want a scratch base tree outside the home", dl.calls[1])
	}
	if len(*mods) != 2 || !strings.Contains((*mods)[0], "v0.44.0") || !strings.Contains((*mods)[1], "v0.43.0") {
		t.Fatalf("go.mod per download %q, want HEAD's (v0.44.0) then the base's (v0.43.0)", *mods)
	}
	if !strings.Contains(out, "module-download base="+base+" roots=tools/desk") {
		t.Fatalf("the base download is not announced:\n%s", out)
	}
	var receipt bracketReceipt
	if err := json.Unmarshal([]byte(getFile(t, fx.receipt)), &receipt); err != nil {
		t.Fatal(err)
	}
	mc := receipt.ModuleCache
	if mc == nil || mc.Base != base || !slices.Equal(mc.BaseRoots, []string{"tools/desk"}) {
		t.Fatalf("receipt module cache %+v, want base %s for tools/desk", mc, base)
	}
	if after, _ := homeTreeDigest(fx.home); after != treeBefore {
		t.Fatalf("the open step changed the home tree (%s, then %s)", treeBefore, after)
	}
	if wt := gitOutT(t, fx.home, "worktree", "list", "--porcelain"); strings.Count(wt, "worktree ") != 1 {
		t.Fatalf("the open step left a worktree behind:\n%s", wt)
	}
}

// regression: #8409
// TestModCacheBaseRefusals: the base download is screened as the head's is,
// and every refusal sends nothing and writes no receipt.
func TestModCacheBaseRefusals(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, fx containerFixture, base, before string) []string
		code  int
		want  string
	}{
		{"fail-first without module-cache", func(t *testing.T, fx containerFixture, base, _ string) []string {
			return []string{"--fail-first", "--base", base}
		}, verifyrunExitUsageError, "pass --module-cache"},
		{"base without fail-first", func(t *testing.T, fx containerFixture, base, _ string) []string {
			return []string{"--module-cache", filepath.Join(t.TempDir(), "c"), "--base", base}
		}, verifyrunExitUsageError, "only apply to --fail-first"},
		{"base path off the approved set", func(t *testing.T, fx containerFixture, _, _ string) []string {
			// A base whose go.sum names a path the screen refuses.
			sum := filepath.Join(fx.home, "tools", "desk", "go.sum")
			good := getFile(t, sum)
			putFile(t, sum, good+"evil.example/mod v1.0.0 h1:fixture=\n")
			runGit(t, fx.home, "commit", "-am", "bad base")
			bad := gitOutT(t, fx.home, "rev-parse", "HEAD")
			putFile(t, sum, good)
			runGit(t, fx.home, "commit", "-am", "head again")
			failFirstMergeBase = func(string) string { return bad }
			return []string{"--module-cache", filepath.Join(t.TempDir(), "c"), "--fail-first", "--base", bad}
		}, verifyrunExitCouldNot, "evil.example/mod (not on the approved public set)"},
		{"base without the roots", func(t *testing.T, fx containerFixture, _, before string) []string {
			failFirstMergeBase = func(string) string { return before }
			return []string{"--module-cache", filepath.Join(t.TempDir(), "c"), "--fail-first", "--base", before}
		}, verifyrunExitCouldNot, "carries none of the module roots"},
		{"base that is no commit", func(t *testing.T, fx containerFixture, _, _ string) []string {
			return []string{"--module-cache", filepath.Join(t.TempDir(), "c"), "--fail-first", "--base", "no-such-rev"}
		}, verifyrunExitCouldNot, "names no commit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newContainerFixture(t)
			t.Setenv("DESK_LOOP", "")
			base, before := baseModuleFixture(t, fx)
			dl := stubDownload(t)
			stubAmbient(t, t.TempDir())
			fixedClock(t)
			putFile(t, fx.check, validCheck)
			extra := tc.setup(t, fx, base, before)
			args := append([]string{"--open-bracket", "--root", fx.home, "--brief", fx.brief, "--out", fx.receipt}, extra...)
			res, out := captureVerifyrunOut(t, args)
			if res.code != tc.code || !strings.Contains(out, tc.want) {
				t.Fatalf("exit %d (want %d), output lacks %q:\n%s", res.code, tc.code, tc.want, out)
			}
			if len(dl.calls) != 0 {
				t.Fatalf("a refused open step downloaded: %v", dl.calls)
			}
			if getFile(t, fx.receipt) != "" {
				t.Fatal("a refused open step wrote a receipt")
			}
		})
	}
}

// regression: #8409
// TestModCacheBaseBindsContainer: a container --fail-first run whose resolved
// base is not the base the receipt's cache was filled for refuses before any
// row runs, and the receipt's base fields are validated.
func TestModCacheBaseBindsContainer(t *testing.T) {
	fx := newContainerFixture(t)
	t.Setenv("DESK_LOOP", "")
	base, before := baseModuleFixture(t, fx)
	stubDownload(t)
	stubAmbient(t, t.TempDir())
	clock := fixedClock(t)
	cache := filepath.Join(t.TempDir(), "modcache")
	putFile(t, fx.check, validCheck)
	if res, out := captureVerifyrunOut(t, []string{"--open-bracket", "--root", fx.home, "--brief", fx.brief, "--out", fx.receipt, "--module-cache", cache, "--fail-first", "--base", base}); res.code != verifyrunExitPass {
		t.Fatalf("open --fail-first: exit %d: %s", res.code, out)
	}
	containerModuleEnv(t, cache)
	stubMountRO(t, true)
	*clock = clock.Add(time.Minute)
	brief := getFile(t, fx.brief)
	// origin/main moved between the open step and the run: the run's
	// default base is no longer the one the cache holds.
	failFirstMergeBase = func(string) string { return before }
	res, stderr := captureVerifyrun(t, append(fx.runArgs(), "--fail-first"))
	if res.code != verifyrunExitCouldNot || !strings.Contains(stderr, "holds the requirements of base "+ffShort(base)) {
		t.Fatalf("other base: exit %d stderr %q", res.code, stderr)
	}
	fx.assertNothingRan(t, brief)

	if p := containerBaseCacheProblem("sha256:x", base, base); p != "" {
		t.Fatalf("matching base refused: %s", p)
	}
	if p := containerBaseCacheProblem("sha256:x", "", before); p != "" {
		t.Fatalf("a cache recording no base refused: %s", p)
	}
}

// regression: #8409
// TestModCacheBaseReceipt: the receipt's base and base_roots are validated
// when read: both or neither, base a full commit id, base_roots a subset of
// roots. Each case names the one branch of receiptModuleCacheProblem it pins.
func TestModCacheBaseReceipt(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	base := strings.Repeat("b", 40)
	roots := []string{"tools/desk", "statusgen"}
	for _, tc := range []struct {
		name string
		mc   receiptModuleCache
		want string
	}{
		{"base roots without a base", receiptModuleCache{Digest: digest, Roots: roots, BaseRoots: []string{"tools/desk"}}, "base roots but no base commit"},
		{"base not a full commit id", receiptModuleCache{Digest: digest, Roots: roots, Base: "abc", BaseRoots: []string{"tools/desk"}}, "is not a full commit id"},
		{"base without base roots", receiptModuleCache{Digest: digest, Roots: roots, Base: base}, "names a base commit but no base root"},
		{"base root not a root", receiptModuleCache{Digest: digest, Roots: roots, Base: base, BaseRoots: []string{"tools/desk", "cmd/other"}}, `base root "cmd/other" is not one of its roots`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := receiptModuleCacheProblem(&tc.mc)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("receipt module cache %+v: err %v, want %q", tc.mc, err, tc.want)
			}
		})
	}
	for _, good := range []receiptModuleCache{
		{Digest: digest, Roots: roots},
		{Digest: digest, Roots: roots, Base: base, BaseRoots: []string{"statusgen"}},
	} {
		if err := receiptModuleCacheProblem(&good); err != nil {
			t.Fatalf("a valid record %+v refused: %v", good, err)
		}
	}
}

// regression: #8409
// TestModCacheBaseScreenFirst: the base tree is screened before the head's
// public Assay proof request. With a head that carries a public Assay binding
// (so the proof GET would be sent), a base whose go.sum names a path off the
// approved set, or a public Assay version the head does not bind, refuses with
// zero proof calls, no download and an error naming the base.
func TestModCacheBaseScreenFirst(t *testing.T) {
	path := "github.com/medici-finance/assay/tools/desk"
	for _, tc := range []struct {
		name, sum, want string
	}{
		{"base path off the approved set", "evil.example/mod v1.0.0 h1:fixture=\n", "evil.example/mod (not on the approved public set)"},
		{"base public version unbound", path + " v0.9.0 " + publicAssayFixtureSum() + "\n" + path + " v0.9.0/go.mod " + publicAssayFixtureSum() + "\n", path + "@v0.9.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newContainerFixture(t)
			withModuleRoots(t, fx)
			sum := filepath.Join(fx.home, "tools", "desk", "go.sum")
			putFile(t, sum, getFile(t, sum)+tc.sum)
			runGit(t, fx.home, "commit", "-am", "base")
			base := gitOutT(t, fx.home, "rev-parse", "HEAD")
			publicAssayRoot(t, fx)
			noOperatorPrivate(t)
			count := stubPublicAssay(t, http.StatusOK, publicAssayMetadata)
			dl := stubDownload(t)
			stubAmbient(t)
			_, err := prepareModuleCache(fx.home, filepath.Join(t.TempDir(), "cache"), []string{"medici-finance"}, base, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), ffShort(base)) {
				t.Fatalf("base refusal: err=%v, want %q naming base %s", err, tc.want, ffShort(base))
			}
			if *count != 0 || len(dl.calls) != 0 {
				t.Fatalf("a refused base sent a request: proof calls=%d downloads=%v", *count, dl.calls)
			}
		})
	}
}
