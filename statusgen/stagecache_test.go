package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The verify-runner image's cluster stager (images/verify-runner/stage-cache.sh)
// screens every module path a clone's go.mod files declare before it runs
// `go mod download`. These tests run the real script against a fixture clone.
// No network is used and no target code runs: a stub `git` first on PATH
// answers the two pin checks with the fixture commit and the origin question
// with the fixture's origin, and a stub `go` answers `go mod edit -json` with
// the fixture's parsed go.mod (or hands it to the real go, which makes no
// request) and records whether `go mod download` was reached, and with what.

const stageCacheEntrypoint = "../images/verify-runner/stage-cache.sh"

const stageCacheRepo = "medici-finance/assay"

// stageCacheFixture says how one fixture clone differs from the plain one.
type stageCacheFixture struct {
	repo    string            // --repo; stageCacheRepo when empty
	origin  string            // what git reports for origin; "-" records none
	dep     string            // the one module the parsed go.mod requires
	files   map[string]string // clone files; non-nil hands `go mod edit` to the real go
	links   map[string]string // clone symlinks, name -> target
	environ []string          // extra caller environment
	realGo  bool              // `go mod download` runs the real go with GOPROXY=off
	dirs    *[]string         // when set, receives each directory the download ran in
}

// stageCacheRun stages one fixture clone whose single go.mod requires dep and
// returns the exit code, the stdout, and whether the download was reached.
func stageCacheRun(t *testing.T, script, dep string) (int, string, bool) {
	t.Helper()
	code, out, env := stageCacheStage(t, script, stageCacheFixture{dep: dep})
	return code, out, env != nil
}

// stageCacheStage stages fixture f with script and returns the exit code, the
// output, and the Go settings the download ran with (nil when not reached).
func stageCacheStage(t *testing.T, script string, f stageCacheFixture) (int, string, map[string]string) {
	t.Helper()
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	clone := filepath.Join(cache, "clone")
	bin := filepath.Join(root, "bin")
	reached := filepath.Join(root, "download.reached")
	for _, d := range []string{filepath.Join(clone, ".git"), bin, filepath.Join(root, "mod"), filepath.Join(root, "gocache")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if f.repo == "" {
		f.repo = stageCacheRepo
	}
	if f.origin == "" {
		f.origin = "https://github.com/" + stageCacheRepo + ".git"
	}
	origin := ""
	for _, u := range strings.Split(f.origin, "\n") {
		origin += "echo " + shq(t, u) + "; "
	}
	origin += "exit 0"
	if f.origin == "-" {
		origin = "exit 1"
	}
	edit := "cat " + shq(t, filepath.Join(root, "parsed.json")) + "; exit 0"
	files := f.files
	if files == nil {
		files = map[string]string{"go.mod": "module github.com/medici-finance/assay/fixture\n"}
		parsed, err := json.Marshal(map[string]any{
			"Module":  map[string]string{"Path": "github.com/medici-finance/assay/fixture"},
			"Require": []map[string]string{{"Path": f.dep, "Version": "v1.0.0"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		putFile(t, filepath.Join(root, "parsed.json"), string(parsed))
	} else {
		real, err := exec.LookPath("go")
		if err != nil {
			t.Skip("SKIP (could-not-check, not a pass): no go on this host")
		}
		// the caller's HOME keeps the real go's own state out of the fixture
		edit = "HOME=" + shq(t, os.Getenv("HOME")) + " exec " + shq(t, real) + " \"$@\""
	}
	download := "exit 0"
	if f.realGo {
		real, err := exec.LookPath("go")
		if err != nil {
			t.Skip("SKIP (could-not-check, not a pass): no go on this host")
		}
		// GOPROXY=off: nothing leaves the host; a private path still meets GOVCS
		// first. The caller's HOME keeps the real go's own state out of the fixture.
		download = "HOME=" + shq(t, os.Getenv("HOME")) + " GOPROXY=off exec " + shq(t, real) + " \"$@\""
	}
	dirsFile := filepath.Join(root, "download.dirs")
	for name, body := range files {
		path := filepath.Join(root, "cache", "clone", filepath.FromSlash(name))
		if strings.HasPrefix(name, "../") {
			path = filepath.Join(cache, filepath.FromSlash(strings.TrimPrefix(name, "../")))
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		putFile(t, path, body)
	}
	for name, target := range f.links {
		if err := os.Symlink(target, filepath.Join(clone, name)); err != nil {
			t.Fatal(err)
		}
	}
	stubs := map[string]string{
		"git": "#!/bin/bash\n" +
			"for a in \"$@\"; do\n" +
			"  [ \"$a\" = rev-parse ] && { echo " + stageSourceSHA + "; exit 0; }\n" +
			"  [ \"$a\" = remote.origin.url ] && { " + origin + "; }\n" +
			"done\n" +
			"exit 99\n",
		"go": "#!/bin/bash\n" +
			"case \"$1 $2\" in\n" +
			"  'mod edit') " + edit + " ;;\n" +
			"  'mod download') printf 'GOPRIVATE=%s\\nGOENV=%s\\nGOWORK=%s\\n' \"${GOPRIVATE-}\" \"${GOENV-}\" \"${GOWORK-}\" > " + shq(t, reached) + "; pwd -P >> " + shq(t, dirsFile) + "; " + download + " ;;\n" +
			"esac\n" +
			"exit 99\n",
	}
	for name, body := range stubs {
		putFile(t, filepath.Join(bin, name), body)
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", script, "--repo="+f.repo, "--sha="+stageSourceSHA)
	cmd.Env = append([]string{
		"PATH=" + bin + string(os.PathListSeparator) + "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + root,
		"VR_CACHE_DIR=" + cache,
		"GOVCS=*:off",
		"GOPROXY=https://proxy.golang.org",
		"GOSUMDB=sum.golang.org",
		"GOTOOLCHAIN=local",
		"GOMODCACHE=" + filepath.Join(root, "mod"),
		"GOCACHE=" + filepath.Join(root, "gocache"),
	}, f.environ...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("start %s: %v", script, err)
	}
	if f.dirs != nil {
		if raw, err := os.ReadFile(dirsFile); err == nil {
			for _, d := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
				*f.dirs = append(*f.dirs, d)
			}
		}
	}
	var env map[string]string
	if raw, err := os.ReadFile(reached); err == nil {
		env = map[string]string{}
		for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
			k, v, _ := strings.Cut(line, "=")
			env[k] = v
		}
	}
	return code, stdout.String() + stderr.String(), env
}

func requireStageCacheHost(t *testing.T) {
	t.Helper()
	requireStageBash(t)
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("SKIP (could-not-check, not a pass): no python3 on this host")
	}
}

// The cluster lane has no public-repository proof. Its owner refusal remains
// in force even for public Assay modules; only the host bracket can prove them.
var (
	stageCacheAdmitted = []string{"github.com/example-org/public-lib"}
	stageCacheRefused  = []string{
		"github.com/medici-finance/assay/tools/desk",
		"github.com/medici-finance/assay-other/x",
		"github.com/medici-finance/assayx/y",
		"github.com/Medici-Finance/assay/tools/desk",
		"github.com/medici-finance/assay/../assay-other/x",
		"github.com/medici-finance/assay/./x",
		"github.com/medici-finance/assay//x",
		"github.com/medici-finance/assay/.x",
	}
)

// stageCacheFailures runs every case through script and returns one line per
// case it decided wrongly.
func stageCacheFailures(t *testing.T, script string) []string {
	t.Helper()
	var bad []string
	for _, p := range stageCacheAdmitted {
		code, out, reached := stageCacheRun(t, script, p)
		if code != 0 || !reached || !strings.Contains(out, "stage-done "+stageSourceSHA) {
			bad = append(bad, p+": refused: exit "+strconv.Itoa(code)+" "+strconv.Quote(out))
		}
	}
	for _, p := range stageCacheRefused {
		code, out, reached := stageCacheRun(t, script, p)
		if code != 3 || reached || !strings.Contains(out, "outside the approved public set") {
			bad = append(bad, p+": admitted: exit "+strconv.Itoa(code)+" "+strconv.Quote(out))
		}
	}
	return bad
}

// regression: #4683
// TestStageCachePublicOwned: without host-side identity/visibility proof,
// the cluster stager refuses every owner path before download.
func TestStageCachePublicOwned(t *testing.T) {
	requireStageCacheHost(t)
	if bad := stageCacheFailures(t, stageCacheEntrypoint); len(bad) != 0 {
		t.Fatalf("stage-cache.sh decided %d cases wrongly:\n%s", len(bad), strings.Join(bad, "\n"))
	}
}

// regression: #4683
// TestStageCachePublicOwnedMutants: dropping the owner refusal or inserting
// an unproven public-prefix bypass makes the real script admit refused paths.
func TestStageCachePublicOwnedMutants(t *testing.T) {
	requireStageCacheHost(t)
	raw, err := os.ReadFile(stageCacheEntrypoint)
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	const owner = `case $lc in "github.com/$OWNER_LC/"*) BAD="$BAD $p"; continue ;; esac`
	const anchor = `  lc=$(printf '%s' "$p" | tr '[:upper:]' '[:lower:]')`
	var publicPaths []string
	for _, p := range stageCacheRefused {
		if strings.HasPrefix(p, "github.com/medici-finance/assay/") {
			publicPaths = append(publicPaths, p)
		}
	}
	mutants := []struct {
		name, before, after string
		want                []string
	}{
		{"owner-refusal-dropped", owner, ":", stageCacheRefused},
		{"unproven-public-prefix", anchor, `  case $p in github.com/medici-finance/assay/*) continue ;; esac` + "\n" + anchor, publicPaths},
	}
	for _, m := range mutants {
		if n := strings.Count(src, m.before); n != 1 {
			t.Fatalf("%s: mutation anchor found %d times, want 1", m.name, n)
		}
		// Each mutant runs its cases in its own temp dirs and environment, so
		// the mutants run at the same time (#8639).
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			script := filepath.Join(t.TempDir(), "stage-cache.sh")
			putFile(t, script, strings.Replace(src, m.before, m.after, 1))
			bad := stageCacheFailures(t, script)
			if len(bad) != len(m.want) {
				t.Errorf("%s: %d cases failed, want exactly %v: %q", m.name, len(bad), m.want, bad)
				return
			}
			for i, w := range m.want {
				if !strings.HasPrefix(bad[i], w+": ") {
					t.Errorf("%s: failure %d is %q, want case %s", m.name, i, bad[i], w)
				}
			}
		})
	}
}

// regression: #4268
// TestStageCacheRepoArg: a `.` or `..` segment in --repo, and a clone whose
// recorded origin is not that repository, are refused before any download.
func TestStageCacheRepoArg(t *testing.T) {
	requireStageCacheHost(t)
	dep := stageCacheAdmitted[0]
	for _, repo := range []string{"./assay", "../assay", "medici-finance/.", "medici-finance/.."} {
		code, out, env := stageCacheStage(t, stageCacheEntrypoint, stageCacheFixture{
			dep: dep, repo: repo, origin: "https://github.com/" + repo + ".git"})
		if code != 2 || env != nil || !strings.HasPrefix(out, "usage: ") {
			t.Errorf("--repo=%s: exit %d download %v output %q, want the usage refusal", repo, code, env != nil, out)
		}
	}
	for _, c := range []struct{ origin, why string }{
		{"https://github.com/example-org/assay.git", "origin is not the selected repository"},
		{"https://github.com/medici-finance/other.git", "origin is not the selected repository"},
		{"https://example.com/medici-finance/assay.git", "origin is not the selected repository"},
		{"https://github.com/medici-finance/assay.git\nhttps://github.com/example-org/assay.git", "origin is not the selected repository"},
		{"-", "records no origin"},
	} {
		code, out, env := stageCacheStage(t, stageCacheEntrypoint, stageCacheFixture{dep: dep, origin: c.origin})
		if code != 1 || env != nil || !strings.Contains(out, c.why) {
			t.Errorf("origin %q: exit %d download %v output %q, want exit 1 naming %q", c.origin, code, env != nil, out, c.why)
		}
	}
}

// ownerPrivate reports whether the GOPRIVATE list covers module, matching as
// Go does: each glob against the path prefix with as many segments.
func ownerPrivate(list, module string) bool {
	for _, glob := range strings.Split(list, ",") {
		parts := strings.Split(module, "/")
		n := strings.Count(glob, "/") + 1
		if glob == "" || len(parts) < n {
			continue
		}
		if ok, err := path.Match(glob, strings.Join(parts[:n], "/")); err == nil && ok {
			return true
		}
	}
	return false
}

// regression: #4268
// TestStageCacheOwnerPrivate: the download runs with GOPRIVATE covering every
// module under the repository's owner, in any letter case and no other owner,
// and with no Go environment file.
func TestStageCacheOwnerPrivate(t *testing.T) {
	requireStageCacheHost(t)
	code, out, env := stageCacheStage(t, stageCacheEntrypoint, stageCacheFixture{
		dep: stageCacheAdmitted[0], environ: []string{"GOENV=/elsewhere/env"}})
	if code != 0 || env == nil {
		t.Fatalf("the plain clone was not staged: exit %d %q", code, out)
	}
	for _, m := range []string{"github.com/medici-finance/assay", "github.com/medici-finance/other/v2", "github.com/Medici-Finance/ASSAY/tools"} {
		if !ownerPrivate(env["GOPRIVATE"], m) {
			t.Errorf("GOPRIVATE=%q does not cover %s", env["GOPRIVATE"], m)
		}
	}
	for _, m := range []string{"github.com/example-org/public-lib", "github.com/medici-finance-x/y", "golang.org/x/mod"} {
		if ownerPrivate(env["GOPRIVATE"], m) {
			t.Errorf("GOPRIVATE=%q covers %s, which is not under the owner", env["GOPRIVATE"], m)
		}
	}
	if env["GOENV"] != "off" {
		t.Errorf("the download ran with GOENV=%q, want off", env["GOENV"])
	}
}

const stageCacheModule = "module github.com/medici-finance/assay/fixture\n\ngo 1.16\n\n"

// regression: #4268
// TestStageCacheReplacedDir: a directory replacement is admitted only when the
// go.mod it leads to was itself screened; one under testdata/ or vendor/,
// outside the clone, or reached through a link out of it is could-not-check
// with nothing downloaded.
func TestStageCacheReplacedDir(t *testing.T) {
	requireStageCacheHost(t)
	// the replaced module's own path passes the screen; what it requires does not
	dep := "module github.com/example-org/dep\n\ngo 1.16\n\nrequire vanity.example.com/more v1.0.0\n"
	clean := "module github.com/example-org/dep\n\ngo 1.16\n"
	replace := func(dir string) string {
		return stageCacheModule + "require github.com/example-org/dep v1.0.0\n\nreplace github.com/example-org/dep => " + dir + "\n"
	}
	code, out, env := stageCacheStage(t, stageCacheEntrypoint, stageCacheFixture{
		files: map[string]string{"go.mod": replace("./sib"), "sib/go.mod": clean}})
	if code != 0 || env == nil {
		t.Fatalf("a replacement by a screened sibling was refused: exit %d %q", code, out)
	}
	for _, c := range []struct {
		name, dir, at string
		links         map[string]string
	}{
		{name: "testdata", dir: "./testdata/dep", at: "testdata/dep/go.mod"},
		{name: "vendor", dir: "./vendor/dep", at: "vendor/dep/go.mod"},
		{name: "outside the clone", dir: "../outside", at: "../outside/go.mod"},
		{name: "link out", dir: "./linked", at: "../outside/go.mod", links: map[string]string{"linked": "../outside"}},
		{name: "no go.mod", dir: "./empty", at: "empty/keep"},
	} {
		code, out, env := stageCacheStage(t, stageCacheEntrypoint, stageCacheFixture{
			files: map[string]string{"go.mod": replace(c.dir), c.at: dep}, links: c.links})
		if code != 3 || env != nil || !strings.Contains(out, "a go.mod that was not screened") {
			t.Errorf("%s: exit %d download %v output %q, want could-not-check", c.name, code, env != nil, out)
		}
	}
}

// stageCacheRefusalProblems runs the vanity-host, unparseable-go.mod and
// go.work cases through script and returns one line per wrong decision.
func stageCacheRefusalProblems(t *testing.T, script string) []string {
	t.Helper()
	var bad []string
	code, out, env := stageCacheStage(t, script, stageCacheFixture{dep: "vanity.example.com/lib"})
	if code != 3 || env != nil || !strings.Contains(out, "outside the approved public set") {
		bad = append(bad, "vanity-host: exit "+strconv.Itoa(code)+" "+strconv.Quote(out))
	}
	code, out, env = stageCacheStage(t, script, stageCacheFixture{
		files: map[string]string{"go.mod": stageCacheModule + "require (\n"}})
	if code != 3 || env != nil || !strings.Contains(out, "does not parse as a go.mod") {
		bad = append(bad, "unparseable: exit "+strconv.Itoa(code)+" "+strconv.Quote(out))
	}
	code, out, env = stageCacheStage(t, script, stageCacheFixture{
		dep: stageCacheAdmitted[0], environ: []string{"GOWORK=/elsewhere/go.work"}})
	if code != 0 || env == nil || env["GOWORK"] != "off" {
		bad = append(bad, "go-work: exit "+strconv.Itoa(code)+" GOWORK="+env["GOWORK"]+" "+strconv.Quote(out))
	}
	return bad
}

// regression: #4268
// TestStageCacheRefusals: an unapproved vanity host and a go.mod that does not
// parse are could-not-check, and a caller's GOWORK is overridden. Each is
// pinned by a copy of the script with that one control removed.
func TestStageCacheRefusals(t *testing.T) {
	requireStageCacheHost(t)
	if bad := stageCacheRefusalProblems(t, stageCacheEntrypoint); len(bad) != 0 {
		t.Fatalf("stage-cache.sh decided %d cases wrongly:\n%s", len(bad), strings.Join(bad, "\n"))
	}
	raw, err := os.ReadFile(stageCacheEntrypoint)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ want, before, after string }{
		{"vanity-host", "  BAD=\"$BAD $p\"\ndone\n", "done\n"},
		{"unparseable", `|| cnc "${m#"$CLONE"/} does not parse as a go.mod, nothing was sent to the proxy"`, `|| continue`},
		{"go-work", "export GOWORK=off", ":"},
	} {
		if n := strings.Count(string(raw), m.before); n != 1 {
			t.Fatalf("%s: mutation anchor found %d times, want 1", m.want, n)
		}
		script := filepath.Join(t.TempDir(), "stage-cache.sh")
		putFile(t, script, strings.Replace(string(raw), m.before, m.after, 1))
		bad := stageCacheRefusalProblems(t, script)
		if len(bad) != 1 || !strings.HasPrefix(bad[0], m.want+": ") {
			t.Errorf("%s mutant: failures %q, want exactly that case", m.want, bad)
		}
	}
}

// The in-clone fixture: tools/desk and an in-clone vanity module are
// downloadable; statusgen reaches tools/desk through a directory replacement;
// deskd requires tools/desk by version with no replacement, as on main; outer
// reaches it only through its directory replacement of deskd; uses requires
// the in-clone vanity module by version.
var stageCacheInClone = map[string]string{
	"tools/desk/go.mod": "module github.com/medici-finance/assay/tools/desk\n\ngo 1.16\n",
	"statusgen/go.mod": "module github.com/medici-finance/assay/statusgen\n\ngo 1.16\n\n" +
		"require github.com/medici-finance/assay/tools/desk v0.0.0-00010101000000-000000000000\n\n" +
		"replace github.com/medici-finance/assay/tools/desk => ../tools/desk\n",
	"deskd/go.mod": "module github.com/medici-finance/assay/deskd\n\ngo 1.16\n\n" +
		"require github.com/medici-finance/assay/tools/desk v0.0.0-20260908135545-8217692d48e4\n",
	"outer/go.mod": "module github.com/medici-finance/assay/outer\n\ngo 1.16\n\n" +
		"require github.com/medici-finance/assay/deskd v0.0.0-00010101000000-000000000000\n\n" +
		"replace github.com/medici-finance/assay/deskd => ../deskd\n",
	"lib/go.mod":  "module example.com/inclone/lib\n\ngo 1.16\n",
	"uses/go.mod": "module example.com/inclone/uses\n\ngo 1.16\n\nrequire example.com/inclone/lib v1.0.0\n",
}

// stageCacheInCloneProblems stages the in-clone fixture with script and the
// real go (offline) and returns one line per wrong decision.
func stageCacheInCloneProblems(t *testing.T, script string) []string {
	t.Helper()
	var dirs []string
	code, out, _ := stageCacheStage(t, script, stageCacheFixture{files: stageCacheInClone, realGo: true, dirs: &dirs})
	var bad []string
	if code != 0 || !strings.Contains(out, "stage-done "+stageSourceSHA) {
		bad = append(bad, "staged: exit "+strconv.Itoa(code)+" "+strconv.Quote(out))
	}
	for _, skip := range []string{
		"stage-skip deskd: requires github.com/medici-finance/assay/tools/desk by version",
		"stage-skip outer: requires github.com/medici-finance/assay/tools/desk by version",
		"stage-skip uses: requires example.com/inclone/lib by version",
	} {
		if !strings.Contains(out, skip) {
			bad = append(bad, "no line "+strconv.Quote(skip))
		}
	}
	got := map[string]bool{}
	for _, d := range dirs {
		_, rel, _ := strings.Cut(d, "/cache/clone/")
		got[rel] = true
	}
	for _, d := range []string{"tools/desk", "statusgen", "lib"} {
		if !got[d] {
			bad = append(bad, "not downloaded: "+d)
		}
	}
	for _, d := range []string{"deskd", "outer", "uses"} {
		if got[d] {
			bad = append(bad, "downloaded: "+d)
		}
	}
	return bad
}

// regression: F-k8s-stage-govcs
// TestStageCacheInCloneByVersion: a module that reaches a module declared in
// the clone by version alone (deskd's tools/desk requirement) is skipped and
// named, never downloaded, so GOVCS=*:off no longer fails the whole stage; a
// directory-replaced in-clone module is still downloaded.
func TestStageCacheInCloneByVersion(t *testing.T) {
	requireStageCacheHost(t)
	if bad := stageCacheInCloneProblems(t, stageCacheEntrypoint); len(bad) != 0 {
		t.Fatalf("stage-cache.sh staged the in-clone fixture wrongly:\n%s", strings.Join(bad, "\n"))
	}
	raw, err := os.ReadFile(stageCacheEntrypoint)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = `  if [ -n "$why" ]; then`
	if n := strings.Count(string(raw), anchor); n != 1 {
		t.Fatalf("mutation anchor found %d times, want 1", n)
	}
	script := filepath.Join(t.TempDir(), "stage-cache.sh")
	putFile(t, script, strings.Replace(string(raw), anchor, "  if false; then", 1))
	if bad := stageCacheInCloneProblems(t, script); len(bad) == 0 {
		t.Errorf("a stager that downloads every module staged the in-clone fixture cleanly")
	}
	// every module skipped: nothing to provision is could-not-check
	code, out, env := stageCacheStage(t, stageCacheEntrypoint, stageCacheFixture{files: map[string]string{
		"a/go.mod": "module example.com/inclone/a\n\ngo 1.16\n\nrequire example.com/inclone/b v1.0.0\n",
		"b/go.mod": "module example.com/inclone/b\n\ngo 1.16\n\nrequire example.com/inclone/a v1.0.0\n",
	}, realGo: true})
	if code != 3 || env != nil || !strings.Contains(out, "no module of this clone can be provisioned") {
		t.Errorf("all modules skipped: exit %d download %v output %q, want could-not-check", code, env != nil, out)
	}
}
