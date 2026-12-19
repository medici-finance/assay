package deskkit

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The npm cache and lock screen of the admitted npm staging step (#9193).
//
// #7572's staging step installs from a cache filled before the run, but bound
// only what it wrote, not what it read: the cache's bytes were in no record,
// a lock entry without an integrity value (git, file, link or plain-http
// resolutions) was installed from bytes nothing checked, and the step ran under
// whatever node was on PATH. These tests hold the cache digest, the lock screen
// and the Node floor in place.

// npmFilledCache is a cache directory holding one cacache-shaped content file.
func npmFilledCache(t *testing.T) string {
	t.Helper()
	cache := t.TempDir()
	p := filepath.Join(cache, "_cacache", "content-v2", "sha512", "0c", "79", "65f4")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("tarball bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	return cache
}

// npmArg is the value after flag in an npm command line, or "".
func npmArg(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// regression: #9193
// The staging record binds the cache the step installed from: its digest is
// taken before npm runs, is the digest of the cache's files, and is printed on
// the admission receipt. npm writes its logs outside the cache. A record with
// no cache digest refuses at admission.
func TestNpmCacheDigestRecorded(t *testing.T) {
	root, f, _ := npmStagingFixture(t)
	cache := npmFilledCache(t)
	want, err := npmCacheDigest(cache)
	if err != nil {
		t.Fatal(err)
	}
	prev := npmStageCommand
	npmStageCommand = func(dir string, env []string, args ...string) error {
		logs := npmArg(args, "--logs-dir")
		if logs == "" || strings.HasPrefix(logs, cache) {
			t.Errorf("npm %s: logs go to %q, not to the step's own directory", args[0], logs)
		}
		return prev(dir, env, args...)
	}
	staged, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, cache, true)
	if err != nil {
		t.Fatalf("staging refused: %v", err)
	}
	if staged.NpmStaging == nil || staged.NpmStaging.Cache != want {
		t.Fatalf("staging record does not carry the cache digest %s: %+v", want, staged.NpmStaging)
	}
	got, err := CheckVerifierAttestationWithForge(root, "brief.md", f)
	if err != nil {
		t.Fatalf("staged tree refused: %v", err)
	}
	out, err := json.Marshal(got)
	if err != nil || !strings.Contains(string(out), `"Cache":"`+want+`"`) {
		t.Fatalf("printed receipt lacks the cache digest: %s %v", out, err)
	}
	r, err := verifierLoad(root)
	if err != nil {
		t.Fatal(err)
	}
	r.NpmStaging.Cache = ""
	if err := verifierSave(root, r); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckVerifierAttestationWithForge(root, "brief.md", f); err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), "carries no npm cache digest") {
		t.Fatalf("record without a cache digest admitted: %v", err)
	}
}

// regression: #9193
// A cache that changes while the step runs, or that holds anything but regular
// files, refuses and leaves no record. npm drops a cached tarball whose bytes
// miss the lock's integrity and then fails offline; even if it reported
// success, the changed cache is refused.
func TestNpmCacheChangedRefuses(t *testing.T) {
	for _, mode := range []string{"written", "removed", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			root, _, _ := npmStagingFixture(t)
			cache := npmFilledCache(t)
			ran := false
			prev := npmStageCommand
			npmStageCommand = func(dir string, env []string, args ...string) error {
				ran = true
				c := npmArg(args, "--cache")
				switch {
				case args[0] != "ci":
				case mode == "written":
					if err := os.WriteFile(filepath.Join(c, "_cacache", "index"), []byte("x"), 0o644); err != nil {
						return err
					}
				case mode == "removed":
					if err := os.RemoveAll(filepath.Join(c, "_cacache", "content-v2")); err != nil {
						return err
					}
				}
				return prev(dir, env, args...)
			}
			want := "npm cache changed during staging"
			if mode == "symlink" {
				if err := os.Symlink(filepath.Join(root, "brief.md"), filepath.Join(cache, "link")); err != nil {
					t.Fatal(err)
				}
				want = "npm cache path link is not a regular file"
			}
			_, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, cache, false)
			if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), want) {
				t.Fatalf("%s: want exit %d refusal %q, got exit %d: %v", mode, ExitRefused, want, ExitCodeOf(err), err)
			}
			if mode == "symlink" && ran {
				t.Fatalf("npm ran on a cache holding a symlink")
			}
			if r, _ := verifierLoad(root); r.NpmStaging != nil {
				t.Fatalf("%s: a refused staging left a record", mode)
			}
		})
	}
}

// npmGoodIntegrity is a well-formed sha512 integrity value, computed so the
// fixture carries no literal digest.
var npmGoodIntegrity = func() string {
	sum := sha512.Sum512([]byte("dep-1.0.0.tgz"))
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}()

// npmLock is a lockfileVersion 3 body with a root entry and the given
// node_modules/dep entry.
func npmLock(dep string) string {
	return `{"name":"fixture","lockfileVersion":3,"packages":{"":{"name":"fixture"},"node_modules/dep":` + dep + `}}`
}

// regression: #9193
// The lock screen runs before npm: every installed entry must be an https
// tarball with a sha512 integrity, so npm checks every cached byte it installs
// and no entry can reach git or a local path. No entry is passed over, a
// bundled one included. A lock with no packages map, or one without its root
// entry, gives the screen nothing to walk and refuses rather than passing
// unscreened. A refused lock leaves no record and runs no npm.
func TestNpmLockScreen(t *testing.T) {
	good := `{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`
	cases := map[string]struct{ lock, want string }{
		"registry":      {npmLock(good), ""},
		"bundled":       {`{"lockfileVersion":3,"packages":{"":{},"node_modules/dep":` + good + `,"node_modules/dep/node_modules/inner":{"version":"1.0.0","inBundle":true}}}`, "not an https tarball"},
		"no packages":   {`{"name":"fixture","lockfileVersion":2}`, "has no packages map"},
		"null packages": {`{"name":"fixture","lockfileVersion":3,"packages":null}`, "has no packages map"},
		"no root entry": {`{"name":"fixture","lockfileVersion":3,"packages":{}}`, "has no root entry"},
		"git":           {npmLock(`{"version":"1.0.0","resolved":"git+https://example.invalid/dep.git#0123456789abcdef0123456789abcdef01234567"}`), "not an https tarball"},
		"file":          {npmLock(`{"version":"1.0.0","resolved":"file:../dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`), "not an https tarball"},
		"http":          {npmLock(`{"version":"1.0.0","resolved":"http://registry.example.invalid/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`), "not an https tarball"},
		"no resolved":   {npmLock(`{"version":"1.0.0","integrity":"` + npmGoodIntegrity + `"}`), "not an https tarball"},
		"no integrity":  {npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz"}`), "no sha512 integrity"},
		"sha1 only":     {npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"sha1-2jmj7l5rSw0yVb/vlWAYkK/YBwk="}`), "no sha512 integrity"},
		"link":          {npmLock(`{"resolved":"../dep","link":true}`), "is a link to a local directory"},
		"lockfile v1":   {`{"name":"fixture","lockfileVersion":1,"dependencies":{}}`, "lockfileVersion 1"},
		"not json":      {`{"name":`, "not valid JSON"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, _, _ := npmStagingFixtureLock(t, c.lock)
			ran := false
			prev := npmStageCommand
			npmStageCommand = func(dir string, env []string, args ...string) error { ran = true; return prev(dir, env, args...) }
			staged, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), false)
			if c.want == "" {
				if err != nil || staged.NpmStaging == nil {
					t.Fatalf("lock refused: %v", err)
				}
				return
			}
			if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want exit %d refusal %q, got exit %d: %v", ExitRefused, c.want, ExitCodeOf(err), err)
			}
			if ran {
				t.Fatalf("npm ran on a refused lock")
			}
			if r, _ := verifierLoad(root); r.NpmStaging != nil {
				t.Fatalf("a refused staging left a record")
			}
		})
	}
}

// regression: #9193
// The lock screen reads the lock the way npm does: keys match exactly, so a
// key that only case-folds to a screened one, a repeated key or a key that
// does not decode cleanly refuses; an https resolution counts only as a plain
// registry tarball on a plain lowercase ASCII host; no entry is passed over,
// a bundled one included; and an entry that carries its own shrinkwrap
// refuses.
func TestNpmLockShapes(t *testing.T) {
	good := `{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`
	local := `{"version":"file:../dep/dep-1.0.0.tgz"}`
	root := `"":{"name":"fixture"}`
	listed := `{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `","bundleDependencies":["inner"]}`
	withURL := func(u string) string {
		return `{"version":"1.0.0","resolved":"` + u + `","integrity":"` + npmGoodIntegrity + `"}`
	}
	cases := map[string]struct{ lock, want string }{
		"plain":            {npmLock(good), ""},
		"case packages":    {`{"lockfileVersion":3,"Packages":{` + root + `},"dependencies":{"dep":` + local + `}}`, "not \"packages\" exactly"},
		"case version":     {`{"lockfileVersion":1,"LockfileVersion":3,"packages":{` + root + `}}`, "lockfileVersion"},
		"case inBundle":    {npmLock(`{"version":"1.0.0","resolved":"file:../dep-1.0.0.tgz","InBundle":true}`), "not \"inBundle\" exactly"},
		"case resolved":    {npmLock(`{"version":"1.0.0","resolved":"git+https://example.invalid/o/r.git","Resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`), "not \"resolved\" exactly"},
		"folded s":         {`{"lockfileVersion":3,"packageſ":{` + root + `},"dependencies":{"dep":` + local + `}}`, "not \"packages\" exactly"},
		"folded k":         {`{"lockfileVersion":3,"pac\u212aages":{` + root + `},"dependencies":{"dep":` + local + `}}`, "not \"packages\" exactly"},
		"repeated key":     {`{"lockfileVersion":3,"packages":{` + root + `},"packages":{` + root + `}}`, "repeats the key"},
		"repeated entry":   {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/dep":` + local + `,"node_modules/dep":` + good + `}}`, "repeats the key"},
		"unclean key":      {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/d\ud800":` + local + `,"node_modules/d\ud801":` + good + `}}`, "does not decode cleanly"},
		"entry not object": {npmLock(`"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz"`), "not a JSON object"},
		"link not bool":    {npmLock(`{"resolved":"../dep","link":1}`), "not a boolean"},
		"hosted git sha":   {npmLock(`{"version":"1.0.0","resolved":"https://github.com/o/r.git#0123456789abcdef0123456789abcdef01234567","integrity":"` + npmGoodIntegrity + `"}`), "not an https tarball"},
		"hosted git":       {npmLock(`{"version":"1.0.0","resolved":"https://github.com/o/r","integrity":"` + npmGoodIntegrity + `"}`), "not an https tarball"},
		"hosted git tgz":   {npmLock(`{"version":"1.0.0","resolved":"https://gitlab.com/o/r.tgz","integrity":"` + npmGoodIntegrity + `"}`), "hosted git"},
		"git suffix":       {npmLock(`{"version":"1.0.0","resolved":"https://example.invalid/o/r.git","integrity":"` + npmGoodIntegrity + `"}`), "not an https tarball"},
		"fragment":         {npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz#x","integrity":"` + npmGoodIntegrity + `"}`), "not an https tarball"},
		"userinfo":         {npmLock(`{"version":"1.0.0","resolved":"https://u@registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`), "not an https tarball"},
		"bundled top":      {npmLock(`{"version":"1.0.0","resolved":"file:../dep-1.0.0.tgz","inBundle":true}`), "not an https tarball"},
		"bundled fetch":    {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/dep":` + good + `,"node_modules/dep/node_modules/inner":{"inBundle":true,"resolved":"git+https://example.invalid/o/r.git"}}}`, "not an https tarball"},
		"bundled orphan":   {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/x/node_modules/inner":{"version":"1.0.0","inBundle":true}}}`, "not an https tarball"},
		"bundled nested":   {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/dep":` + good + `,"node_modules/dep/node_modules/inner":{"version":"1.0.0","inBundle":true}}}`, "not an https tarball"},
		"bundled listed":   {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/dep":` + listed + `,"node_modules/dep/node_modules/inner":{"version":"1.0.0","inBundle":true}}}`, "not an https tarball"},
		"bundled spec":     {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/dep":` + good + `,"node_modules/dep/node_modules/inner":{"version":"https://example.invalid/inner-1.0.0.tgz","inBundle":true}}}`, "not an https tarball"},
		"host upper":       {npmLock(withURL("https://Registry.npmjs.org/dep/-/dep-1.0.0.tgz")), "not a plain lowercase ASCII host"},
		"host not ascii":   {npmLock(withURL("https://r\u00e9gistry.example.invalid/dep/-/dep-1.0.0.tgz")), "not a plain lowercase ASCII host"},
		"host punycode":    {npmLock(withURL("https://xn--rgistry-bya.example.invalid/dep/-/dep-1.0.0.tgz")), "not a plain lowercase ASCII host"},
		"host port":        {npmLock(withURL("https://registry.npmjs.org:443/dep/-/dep-1.0.0.tgz")), "not a plain lowercase ASCII host"},
		"host dot":         {npmLock(withURL("https://registry.npmjs.org./dep/-/dep-1.0.0.tgz")), "not a plain lowercase ASCII host"},
		"host one label":   {npmLock(withURL("https://registry/dep/-/dep-1.0.0.tgz")), "not a plain lowercase ASCII host"},
		"url not ascii":    {npmLock(withURL("https://registry.npmjs.org/dep/-/d\u00e9p-1.0.0.tgz")), "not an https tarball"},
		"shrinkwrap entry": {npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `","hasShrinkwrap":true}`), "hasShrinkwrap"},
		"case shrinkwrap":  {npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `","HasShrinkwrap":true}`), "not \"hasShrinkwrap\" exactly"},
		"shrinkwrap false": {npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `","hasShrinkwrap":false}`), ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := npmLockProblem([]byte(c.lock))
			if c.want == "" {
				if got != "" {
					t.Fatalf("lock refused: %s", got)
				}
				return
			}
			if !strings.Contains(got, c.want) {
				t.Fatalf("want refusal %q, got %q", c.want, got)
			}
		})
	}
}

// regression: #9193
// npm ci reads npm-shrinkwrap.json in place of package-lock.json when the
// package directory holds one, so the step refuses a package that has one
// (whatever its case) rather than screen a lock npm would not read. A refused
// package runs no npm and leaves no record.
func TestNpmShrinkwrapRefused(t *testing.T) {
	lock := npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`)
	for _, name := range []string{"npm-shrinkwrap.json", "NPM-Shrinkwrap.json"} {
		t.Run(name, func(t *testing.T) {
			root, _, _ := npmStagingFixtureFiles(t, lock, map[string]string{npmFixturePkg + "/" + name: lock})
			ran := false
			prev := npmStageCommand
			npmStageCommand = func(dir string, env []string, args ...string) error { ran = true; return prev(dir, env, args...) }
			_, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), false)
			if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), "npm-shrinkwrap.json") {
				t.Fatalf("want exit %d refusal naming npm-shrinkwrap.json, got exit %d: %v", ExitRefused, ExitCodeOf(err), err)
			}
			if ran {
				t.Fatalf("npm ran on a package with a shrinkwrap")
			}
			if r, _ := verifierLoad(root); r.NpmStaging != nil {
				t.Fatalf("a refused staging left a record")
			}
		})
	}
	tree := map[string]string{"pkg/package.json": "100644 a", "pkg/package-lock.json": "100644 b", "pkg/npm-shrinkwrap.json": "100644 c"}
	if p := npmPackageProblem("pkg", tree, false); !strings.Contains(p, "npm-shrinkwrap.json") {
		t.Fatalf("admission's package check passed a shrinkwrap: %q", p)
	}
}

// regression: #9193
// The step runs only under Node 22 or later: an older or unreadable node on
// the scrubbed PATH refuses before npm runs. The version probe sees the same
// scrubbed environment npm does.
func TestNpmStagingNodeFloor(t *testing.T) {
	cases := map[string]struct {
		version string
		err     error
		want    string
	}{
		"pinned":   {"v22.11.0", nil, ""},
		"newer":    {"v26.14.0", nil, ""},
		"bookworm": {"v18.20.4", nil, "needs Node 22 or later"},
		"garbled":  {"22", nil, "not a Node version"},
		"no node":  {"", errors.New("executable file not found in $PATH"), "cannot run node --version"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, _, _ := npmStagingFixture(t)
			var seen []string
			npmStageNodeVersion = func(env []string) (string, error) { seen = env; return c.version, c.err }
			ran := false
			prev := npmStageCommand
			npmStageCommand = func(dir string, env []string, args ...string) error { ran = true; return prev(dir, env, args...) }
			t.Setenv("NODE_OPTIONS", "--require=/nonexistent")
			_, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), false)
			for _, kv := range seen {
				if strings.HasPrefix(kv, "NODE_OPTIONS=") {
					t.Errorf("node version probe ran with %s", kv)
				}
			}
			if c.want == "" {
				if err != nil || !ran {
					t.Fatalf("node %s refused: %v", c.version, err)
				}
				return
			}
			if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want exit %d refusal %q, got exit %d: %v", ExitRefused, c.want, ExitCodeOf(err), err)
			}
			if ran {
				t.Fatalf("npm ran under node %q", c.version)
			}
		})
	}
}

// regression: #9193
// The host lane's npm must be npm 10 or later (the major bundled with Node 22):
// an older or unreadable npm on the scrubbed PATH refuses before npm ci runs,
// and the probe runs outside the package directory under the scrubbed
// environment.
func TestNpmStagingNpmFloor(t *testing.T) {
	cases := map[string]struct {
		version string
		err     error
		want    string
	}{
		"bundled": {"10.9.0", nil, ""},
		"newer":   {"11.6.2", nil, ""},
		"old":     {"8.19.4", nil, "needs npm 10 or later"},
		"garbled": {"v10.9.0", nil, "not an npm version"},
		"no npm":  {"", errors.New("executable file not found in $PATH"), "cannot run npm --version"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, _, _ := npmStagingFixture(t)
			var seenDir string
			var seen []string
			npmStageNpmVersion = func(dir string, env []string) (string, error) { seenDir, seen = dir, env; return c.version, c.err }
			ran := false
			prev := npmStageCommand
			npmStageCommand = func(dir string, env []string, args ...string) error { ran = true; return prev(dir, env, args...) }
			t.Setenv("NODE_OPTIONS", "--require=/nonexistent")
			_, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), false)
			for _, kv := range seen {
				if strings.HasPrefix(kv, "NODE_OPTIONS=") {
					t.Errorf("npm version probe ran with %s", kv)
				}
			}
			if seen == nil || seenDir == "" || strings.HasPrefix(seenDir, root) {
				t.Errorf("npm version probe did not run in the step's own scratch: dir %q", seenDir)
			}
			if c.want == "" {
				if err != nil || !ran {
					t.Fatalf("npm %s refused: %v", c.version, err)
				}
				return
			}
			if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want exit %d refusal %q, got exit %d: %v", ExitRefused, c.want, ExitCodeOf(err), err)
			}
			if ran {
				t.Fatalf("npm ran with npm %q", c.version)
			}
		})
	}
}
