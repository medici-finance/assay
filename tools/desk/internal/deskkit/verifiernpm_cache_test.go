package deskkit

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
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
		"key dotdot":       {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/../../escape":` + good + `}}`, "not a node_modules path"},
		"key vendor":       {`{"lockfileVersion":3,"packages":{` + root + `,"vendor/x":` + good + `}}`, "not a node_modules path"},
		"key scoped":       {`{"lockfileVersion":3,"packages":{` + root + `,"node_modules/@s/x":` + good + `,"node_modules/@s/x/node_modules/y":` + good + `}}`, ""},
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

// npmSpecRefused is the lock screen's refusal of a dependency spec that is not
// a registry version range or an npm: alias.
const npmSpecRefused = "not a registry version range"

// regression: #9193
// npm re-resolves a dependency edge whose spec the locked entry does not
// satisfy, and npm ci checks versions only, so every dependency spec the lock
// carries (in the root entry and in every other entry, in each of its spec
// maps) must be a registry version range or an npm: alias of one. One row per
// spec map; registry ranges, tags and aliases still pass.
func TestNpmLockSpecMaps(t *testing.T) {
	good := `"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"`
	inner := `"node_modules/inner":{` + good + `}`
	entry := func(member string) string {
		return `{"lockfileVersion":3,"packages":{"":{"name":"fixture"},"node_modules/dep":{` + good + `,` + member + `},` + inner + `}}`
	}
	rootWith := func(member string) string {
		return `{"lockfileVersion":3,"packages":{"":{"name":"fixture",` + member + `},"node_modules/dep":{` + good + `},` + inner + `}}`
	}
	cases := map[string]struct{ lock, want string }{
		"entry deps url":      {entry(`"dependencies":{"inner":"http://registry.example.invalid/inner-1.0.0.tgz"}`), npmSpecRefused},
		"entry optional git":  {entry(`"optionalDependencies":{"inner":"git+https://example.invalid/o/r.git"}`), npmSpecRefused},
		"entry peer file":     {entry(`"peerDependencies":{"inner":"file:../inner"}`), npmSpecRefused},
		"entry dev path":      {entry(`"devDependencies":{"inner":"../inner"}`), npmSpecRefused},
		"entry deps dot":      {entry(`"dependencies":{"inner":"."}`), npmSpecRefused},
		"entry alias url":     {entry(`"dependencies":{"inner":"npm:inner@https://example.invalid/inner.tgz"}`), npmSpecRefused},
		"entry overrides":     {entry(`"overrides":{"inner":"https://example.invalid/inner-1.0.0.tgz"}`), npmSpecRefused},
		"root deps url":       {rootWith(`"dependencies":{"dep":"https://example.invalid/dep-1.0.0.tgz"}`), npmSpecRefused},
		"root dev shorthand":  {rootWith(`"devDependencies":{"dep":"o/r"}`), npmSpecRefused},
		"root optional git":   {rootWith(`"optionalDependencies":{"dep":"github:o/r"}`), npmSpecRefused},
		"root peer link":      {rootWith(`"peerDependencies":{"dep":"link:../dep"}`), npmSpecRefused},
		"root overrides nest": {rootWith(`"overrides":{"dep":{".":"1.0.0","inner":"http://example.invalid/i.tgz"}}`), npmSpecRefused},
		"root deps local":     {rootWith(`"dependencies":{"dep":"other.tgz"}`), npmSpecRefused},
		"root dev local":      {rootWith(`"devDependencies":{"dep":"other.TAR.GZ"}`), npmSpecRefused},
		"root optional local": {rootWith(`"optionalDependencies":{"dep":"1.0.0-x.tgz"}`), npmSpecRefused},
		"root peer local":     {rootWith(`"peerDependencies":{"dep":"^1.0.0 || 1.x.tar "}`), npmSpecRefused},
		"root override local": {rootWith(`"overrides":{"dep":{"inner":"other.tgz"}}`), npmSpecRefused},
		"entry deps local":    {entry(`"dependencies":{"inner":"other.tar"}`), npmSpecRefused},
		"entry peer local":    {entry(`"peerDependencies":{"inner":"other.tarxgz"}`), npmSpecRefused},
		"entry alias local":   {entry(`"dependencies":{"inner":"npm:inner@^1.0.0-x.tgz"}`), npmSpecRefused},
		"deps not a map":      {entry(`"dependencies":"inner"`), "not an object"},
		"spec not a string":   {entry(`"dependencies":{"inner":1}`), "not a string"},
		"case dependencies":   {entry(`"Dependencies":{"inner":"http://example.invalid/i.tgz"}`), "not \"dependencies\" exactly"},
		"registry specs": {rootWith(`"dependencies":{"dep":"^1.0.0","a":"~1.2 || >=2.0.0 <3","b":"latest","c":"npm:@s/real@^1.0.0","d":"*","e":"","f":"1.x","g":"npm:real"},` +
			`"overrides":{"dep":"$dep","a@1":{".":"1.2.3"}}`), ""},
		"registry spellings": {rootWith(`"dependencies":{"a":"1.2.3-rc.1 - 2.X","b":"v10.20.30","c":"^19.0.0-rc-66855b96-20241106","d":"1.0.0+7.12","e":">= 1.*","f":"tgz","g":"npm:real@1.0.0-beta.12"}`), ""},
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
// The screen covers every part of the spec maps, names and overrides selectors
// included, and refuses the members it does not read specs from. Each row runs
// against the package.json, the lock's root entry and another lock entry.
func TestNpmSpecSources(t *testing.T) {
	good := `"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"`
	places := map[string]func(member string) string{
		"manifest": func(m string) string { return npmManifestProblem([]byte(`{"name":"fixture",` + m + `}`)) },
		"root": func(m string) string {
			return npmLockProblem([]byte(`{"lockfileVersion":3,"packages":{"":{"name":"fixture",` + m + `},"node_modules/dep":{` + good + `}}}`))
		},
		"entry": func(m string) string {
			return npmLockProblem([]byte(`{"lockfileVersion":3,"packages":{"":{"name":"fixture"},"node_modules/dep":{` + good + `,` + m + `}}}`))
		},
	}
	type row struct{ member, want string }
	rows := map[string]row{
		"dot object":      {`"overrides":{"dep":{".":{".":"1.0.0"}}}`, "not a string"},
		"dot null":        {`"overrides":{"dep":{".":null}}`, "not a string"},
		"rule null":       {`"overrides":{"dep":null}`, "not a string"},
		"selector name":   {`"overrides":{"../dep":"1.0.0"}`, "not a plain package name"},
		"selector file":   {`"overrides":{"dep.TAR.GZ":"1.0.0"}`, "not a plain package name"},
		"extensions":      {`"packageExtensions":{"dep@1":{"dependencies":{"inner":"1.0.0"}}}`, "packageExtensions"},
		"extensions case": {`"PackageExtensions":{}`, "not \"packageExtensions\" exactly"},
		"workspaces":      {`"workspaces":["dep"]`, "workspaces"},
		"selectors pass":  {`"overrides":{"dep@^1.0.0":"1.2.0","@s/n@1 || 2.x":{".":"2.0.0","dep":"$dep"},"@s/n":{"dep@latest":{}}}`, ""},
		"absent pass":     {`"workspaces":null,"packageExtensions":null,"overrides":null,"dependencies":null`, ""},
	}
	for _, key := range npmSpecMapKeys {
		rows[key+" null"] = row{`"` + key + `":{"dep":null}`, "not a string"}
		rows[key+" name"] = row{`"` + key + `":{"../dep":"1.0.0"}`, "not a plain package name"}
		rows[key+" file name"] = row{`"` + key + `":{"dep.tgz":"1.0.0"}`, "not a plain package name"}
		rows[key+" alias file"] = row{`"` + key + `":{"dep":"npm:real.tar@1.0.0"}`, npmSpecRefused}
	}
	rules := map[string]string{"empty": `{}`, "child": `{"inner":"1.0.0"}`, "blank": `{".":""}`, "dot": `{".":"1.0.0"}`, "string": `"1.0.0"`}
	specs := map[string]string{"url": "https://example.invalid/p.tgz", "git": "git+https://example.invalid/o/r.git", "short": "o/r", "file": "file:../p", "local": "other.tgz", "alias": "npm:../p@1", "ref": "$dep"}
	for sn, spec := range specs {
		for _, name := range []string{"dep", "@s/dep"} {
			sel := strconv.Quote(name + "@" + spec)
			for rn, rule := range rules {
				rows[strings.Join([]string{"sel", sn, name, rn}, " ")] = row{`"overrides":{` + sel + `:` + rule + `}`, npmSpecRefused}
			}
			rows[strings.Join([]string{"sel", sn, name, "nested"}, " ")] = row{`"overrides":{"top":{` + sel + `:{}}}`, npmSpecRefused}
		}
	}
	for sn, spec := range map[string]string{"range": "^1.0.0 || 2.x", "alias": "npm:@s/b@1", "none": ""} {
		rows["pass "+sn] = row{`"overrides":{` + strconv.Quote("dep@"+spec) + `:{},` + strconv.Quote("@s/dep@"+spec) + `:"3"}`, ""}
	}
	for pn, screen := range places {
		for name, c := range rows {
			if pn == "entry" && name == "workspaces" {
				c.want = "" // npm reads only the root's
			}
			t.Run(pn+" "+name, func(t *testing.T) {
				got := screen(c.member)
				if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
					t.Fatalf("want refusal %q, got %q", c.want, got)
				}
			})
		}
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
// A shrinkwrap that appears in the package directory after the home was
// closed (here, while the npm version probe runs) is still refused before
// npm ci runs: the on-disk check sits directly before npm.
func TestNpmShrinkwrapLate(t *testing.T) {
	lock := npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`)
	root, _, _ := npmStagingFixtureLock(t, lock)
	_, home, err := verifierHome(root)
	if err != nil {
		t.Fatal(err)
	}
	npmStageNpmVersion = func(string, []string) (string, error) {
		return "10.9.0", os.WriteFile(filepath.Join(home, npmFixturePkg, "npm-shrinkwrap.json"), []byte(lock), 0o644)
	}
	ran := false
	prev := npmStageCommand
	npmStageCommand = func(dir string, env []string, args ...string) error { ran = true; return prev(dir, env, args...) }
	_, err = StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), false)
	if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), "npm-shrinkwrap.json") {
		t.Fatalf("want exit %d refusal naming npm-shrinkwrap.json, got exit %d: %v", ExitRefused, ExitCodeOf(err), err)
	}
	if ran {
		t.Fatalf("npm ci ran with a shrinkwrap in the package directory")
	}
}

// regression: #9193
// npm reads the package's own package.json dependency specs and overrides as
// well as the lock, and re-resolves an edge the locked entry does not satisfy.
// So each spec map and overrides in the attested package.json must hold only
// registry version ranges or npm: aliases. One row per map; a refused package
// runs no npm and leaves no record.
func TestNpmManifestSpecs(t *testing.T) {
	lock := npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`)
	manifest := func(member string) string { return `{"name":"fixture",` + member + `}` }
	cases := map[string]struct{ manifest, want string }{
		"deps url":        {manifest(`"dependencies":{"dep":"http://registry.example.invalid/dep-1.0.0.tgz"}`), npmSpecRefused},
		"dev shorthand":   {manifest(`"devDependencies":{"dep":"o/r"}`), npmSpecRefused},
		"optional git":    {manifest(`"optionalDependencies":{"dep":"git+https://example.invalid/o/r.git"}`), npmSpecRefused},
		"peer file":       {manifest(`"peerDependencies":{"dep":"file:../dep"}`), npmSpecRefused},
		"overrides url":   {manifest(`"dependencies":{"dep":"1.0.0"},"overrides":{"dep":"https://example.invalid/dep-1.0.0.tgz"}`), npmSpecRefused},
		"overrides nest":  {manifest(`"dependencies":{"dep":"1.0.0"},"overrides":{"dep":{".":"1.0.0","inner":"file:../inner"}}`), npmSpecRefused},
		"deps local":      {manifest(`"dependencies":{"dep":"other.tgz"}`), npmSpecRefused},
		"overrides local": {manifest(`"dependencies":{"dep":"1.0.0"},"overrides":{"dep":"other.tar.gz"}`), npmSpecRefused},
		"overrides rule":  {manifest(`"dependencies":{"dep":"1.0.0"},"overrides":{"dep@` + "file:../dep" + `":{}}`), npmSpecRefused},
		"case deps":       {manifest(`"Dependencies":{"dep":"http://example.invalid/d.tgz"}`), "not \"dependencies\" exactly"},
		"registry":        {manifest(`"dependencies":{"dep":"^1.0.0"},"devDependencies":{"t":"npm:@s/t@~2"},"overrides":{"dep":"$dep","t@2":{".":"2.1.0"}}`), ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, _, _ := npmStagingFixtureFiles(t, lock, map[string]string{npmFixturePkg + "/package.json": c.manifest})
			ran := false
			prev := npmStageCommand
			npmStageCommand = func(dir string, env []string, args ...string) error { ran = true; return prev(dir, env, args...) }
			staged, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), false)
			if c.want == "" {
				if err != nil || staged.NpmStaging == nil {
					t.Fatalf("package refused: %v", err)
				}
				return
			}
			if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want exit %d refusal %q, got exit %d: %v", ExitRefused, c.want, ExitCodeOf(err), err)
			}
			if ran {
				t.Fatalf("npm ran on a refused package.json")
			}
			if r, _ := verifierLoad(root); r.NpmStaging != nil {
				t.Fatalf("a refused staging left a record")
			}
		})
	}
}

// regression: #9193
// After npm ci, the tree npm records it installed (node_modules/.package-lock.json)
// must hold only entries of the attested lock, each with the lock's own
// resolved and integrity: an entry npm installed from anything else refuses,
// as does a missing record. A refused tree leaves no staging record.
func TestNpmInstalledTree(t *testing.T) {
	lock := npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`)
	other := strings.Replace(npmGoodIntegrity, npmGoodIntegrity[7:11], "AAAA", 1)
	cases := map[string]struct{ hidden, want string }{
		"as locked":       {"", ""},
		"resolved other":  {`{"lockfileVersion":3,"packages":{"node_modules/dep":{"version":"1.0.0","resolved":"http://registry.example.invalid/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}}}`, "the attested lock does not bind"},
		"integrity other": {`{"lockfileVersion":3,"packages":{"node_modules/dep":{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + other + `"}}}`, "the attested lock does not bind"},
		"not in lock":     {`{"lockfileVersion":3,"packages":{"node_modules/dep":{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"},"node_modules/extra":{"version":"1.0.0","resolved":"https://registry.npmjs.org/extra/-/extra-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}}}`, "the attested lock does not bind"},
		"link":            {`{"lockfileVersion":3,"packages":{"node_modules/dep":{"version":"1.0.0","link":true,"resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}}}`, "the attested lock does not bind"},
		"no record":       {"-", "no record of the tree it installed"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, _, _ := npmStagingFixtureLock(t, lock)
			prev := npmStageCommand
			npmStageCommand = func(dir string, env []string, args ...string) error {
				if err := prev(dir, env, args...); err != nil || args[0] != "ci" || c.hidden == "" {
					return err
				}
				p := filepath.Join(dir, "node_modules", ".package-lock.json")
				if c.hidden == "-" {
					return os.Remove(p)
				}
				return os.WriteFile(p, []byte(c.hidden), 0o644)
			}
			staged, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), false)
			if c.want == "" {
				if err != nil || staged.NpmStaging == nil {
					t.Fatalf("installed tree refused: %v", err)
				}
				return
			}
			if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want exit %d refusal %q, got exit %d: %v", ExitRefused, c.want, ExitCodeOf(err), err)
			}
			if r, _ := verifierLoad(root); r.NpmStaging != nil {
				t.Fatalf("a refused staging left a record")
			}
		})
	}
}

// regression: #9193
// The npm project root is fixed to the package: both npm calls name the
// package directory, absolute, as --prefix.
func TestNpmRootFixed(t *testing.T) {
	root, _, _ := npmStagingFixture(t)
	_, home, err := verifierHome(root)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, npmFixturePkg)
	var calls []string
	prev := npmStageCommand
	npmStageCommand = func(dir string, env []string, args ...string) error {
		calls = append(calls, args[0])
		if got := npmArg(args, "--prefix"); got != want || !filepath.IsAbs(got) {
			t.Errorf("npm %s: project root is %q, want the package directory %q", args[0], got, want)
		}
		return prev(dir, env, args...)
	}
	if _, err := StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), true); err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, " ") != "ci run" {
		t.Fatalf("npm calls = %q, want ci then run", calls)
	}
}

// regression: #9193
// A package.json in a directory above the package, up to the home, that sets
// workspaces refuses, as does one whose keys cannot be read as npm reads them.
// A refused package runs no npm and leaves no record; a parent package.json
// without workspaces, or one beside the package's parents, stages as before.
func TestNpmParentWorkspaces(t *testing.T) {
	const pkg = "apps/web"
	lock := npmLock(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/dep/-/dep-1.0.0.tgz","integrity":"` + npmGoodIntegrity + `"}`)
	cases := map[string]struct{ file, body, want string }{
		"home":       {"package.json", `{"name":"top","workspaces":["apps/*"]}`, "package.json sets workspaces"},
		"between":    {"apps/package.json", `{"workspaces":{"packages":["web"]}}`, "apps/package.json sets workspaces"},
		"other glob": {"package.json", `{"workspaces":["libs/*"]}`, "package.json sets workspaces"},
		"repeated":   {"package.json", `{"workspaces":["apps/*"],"workspaces":null}`, "repeats the key"},
		"case":       {"package.json", `{"Workspaces":["apps/*"]}`, "not \"workspaces\" exactly"},
		"not json":   {"package.json", `{"workspaces":["apps/*"]`, "not valid JSON"},
		"not object": {"package.json", `[]`, "not a JSON object"},
		"none":       {"package.json", `{"name":"top","private":true}`, ""},
		"sibling":    {"libs/package.json", `{"workspaces":["x"]}`, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, _, _ := npmStagingFixtureFiles(t, lock, map[string]string{
				pkg + "/package.json": `{"name":"web"}`, pkg + "/package-lock.json": lock, c.file: c.body})
			ran := false
			prev := npmStageCommand
			npmStageCommand = func(dir string, env []string, args ...string) error { ran = true; return prev(dir, env, args...) }
			staged, err := StageVerifierNpm(root, "brief.md", pkg, npmFixtureCache(t), false)
			if c.want == "" {
				if err != nil || staged.NpmStaging == nil {
					t.Fatalf("package refused: %v", err)
				}
				return
			}
			if err == nil || ExitCodeOf(err) != ExitRefused || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want exit %d refusal %q, got exit %d: %v", ExitRefused, c.want, ExitCodeOf(err), err)
			}
			if ran {
				t.Fatalf("npm ran below a refused package.json")
			}
			if r, _ := verifierLoad(root); r.NpmStaging != nil {
				t.Fatalf("a refused staging left a record")
			}
		})
	}
}

// regression: #9193
// The check for a late npm-shrinkwrap.json passes only on "no such file": any
// other error (here the package directory became a file) stops before npm ci.
func TestNpmShrinkwrapUnread(t *testing.T) {
	root, _, _ := npmStagingFixture(t)
	_, home, err := verifierHome(root)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, npmFixturePkg)
	npmStageNpmVersion = func(string, []string) (string, error) {
		if err := os.Rename(dir, dir+".moved"); err != nil {
			return "", err
		}
		return "10.9.0", os.WriteFile(dir, nil, 0o644)
	}
	ran := false
	npmStageCommand = func(string, []string, ...string) error { ran = true; return nil }
	_, err = StageVerifierNpm(root, "brief.md", npmFixturePkg, npmFixtureCache(t), false)
	if err == nil || ExitCodeOf(err) != ExitUnverifiable || !strings.Contains(err.Error(), "npm-shrinkwrap.json") {
		t.Fatalf("want exit %d naming npm-shrinkwrap.json, got exit %d: %v", ExitUnverifiable, ExitCodeOf(err), err)
	}
	if ran {
		t.Fatalf("npm ci ran after an unreadable shrinkwrap check")
	}
}

// regression: #9193
// A package at the home's root (--package .) is checked for a tracked
// npm-shrinkwrap.json like any other.
func TestNpmShrinkwrapAtRoot(t *testing.T) {
	tree := map[string]string{"package.json": "100644 a", "package-lock.json": "100644 b"}
	if p := npmPackageProblem(".", tree, false); p != "" {
		t.Fatalf("root package refused: %q", p)
	}
	tree["npm-shrinkwrap.json"] = "100644 c"
	if p := npmPackageProblem(".", tree, false); !strings.Contains(p, "npm-shrinkwrap.json") {
		t.Fatalf("root package's shrinkwrap passed: %q", p)
	}
}

// regression: #9193
// Names and values from npm's record of the installed tree are quoted in a
// refusal, so a control character in one never reaches the terminal.
func TestNpmInstalledQuoted(t *testing.T) {
	const esc = `\u001b[2J`
	entry := func(integrity string) string { return `{"resolved":"r","integrity":"` + integrity + `"}` }
	doc := func(name, integrity string) string {
		return `{"lockfileVersion":3,"packages":{"` + name + `":` + entry(integrity) + `}}`
	}
	for name, c := range map[string]struct{ hidden, lock string }{
		"no such entry": {doc("node_modules/"+esc, "i"), doc("node_modules/dep", "i")},
		"differs":       {doc("node_modules/"+esc, "a"+esc), doc("node_modules/"+esc, "b"+esc)},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "node_modules"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "node_modules", ".package-lock.json"), []byte(c.hidden), 0o644); err != nil {
				t.Fatal(err)
			}
			p := npmInstalledProblem(dir, []byte(c.lock))
			if !strings.Contains(p, "the attested lock does not bind") || strings.Contains(p, "\x1b") {
				t.Fatalf("want a quoted refusal, got %q", p)
			}
		})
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
