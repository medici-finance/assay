package deskkit

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// NpmStaging is a verifier run's admitted npm dependency set (#7572), the npm
// counterpart of the container bracket's Go module cache. The staging step
// (StageVerifierNpm) runs `npm ci --offline` from a cache filled before the
// run, against the attested package-lock.json of one package directory in the
// home, and records the digest of what it wrote. Admission then passes over the
// staged directories (and only those) instead of refusing them as unattested
// files, and refuses unless their bytes still hash to this digest.
//
// It is local-only like World and never part of the issue body. It is bound
// once: a run that has a staging record cannot be staged again.
type NpmStaging struct {
	// Package is the home-relative directory holding package.json and
	// package-lock.json, slash-separated and clean.
	Package string
	// Lock is the git object id of the attested package-lock.json blob, as
	// the attested source tree lists it.
	Lock string
	// Built records that staging also ran the package's own build script, so
	// the package's dist directory is staged and digested with node_modules.
	Built bool `json:",omitempty"`
	// Digest is sha256:<64 hex> over every staged file's path, mode and content.
	Digest string
	// Cache is sha256:<64 hex> over every file of the npm cache the step
	// installed from (#9193), the npm counterpart of the container bracket's
	// Module-Cache digest. It is taken before npm runs and must be unchanged
	// after, so the record names the exact cache bytes the staged tree came
	// from.
	Cache string
}

// npmStagingDigestRe is the shape of NpmStaging.Digest, matching the
// container bracket's Module-Cache digest.
var npmStagingDigestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// stagedDirs are the home-relative directories staging may write under the
// package directory: node_modules always, dist only when the build ran.
func (s NpmStaging) stagedDirs() []string {
	dirs := []string{path.Join(s.Package, "node_modules")}
	if s.Built {
		dirs = append(dirs, path.Join(s.Package, "dist"))
	}
	return dirs
}

// npmStageCommand runs one npm command in dir with exactly env. Tests replace
// it; the shipped step runs the npm on PATH.
var npmStageCommand = func(dir string, env []string, args ...string) error {
	cmd := exec.Command("npm", args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return RunProcess(cmd)
}

// npmStagePassNames are the inherited variables the staging step's npm keeps,
// matched by exact name whatever its case, besides the locale's LC_* settings:
// the shape of an admitted Verify row's allow-list scrub (statusgen's
// admittedRowPassNames) without its Go toolchain settings. Each is a search
// path, an account or shell name, the bare CI flag, a locale or terminal
// setting, a proxy or trust-root setting, or a Windows system location. None
// names a credential; every family not listed here (npm_config_*, NODE_OPTIONS,
// forge and cloud tokens, credential pointers) is dropped.
var npmStagePassNames = []string{
	"PATH", "USER", "LOGNAME", "SHELL",
	"LANG", "LANGUAGE", "TERM", "COLORTERM", "NO_COLOR", "TZ", "COLUMNS", "LINES", "CI",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR",
	"SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATHEXT", "OS",
	"PROCESSOR_ARCHITECTURE", "NUMBER_OF_PROCESSORS", "PROGRAMFILES", "PROGRAMFILES(X86)",
	"PROGRAMW6432", "COMMONPROGRAMFILES", "COMMONPROGRAMFILES(X86)", "COMMONPROGRAMW6432", "PROGRAMDATA",
}

// npmStageURLNames are the listed variables whose value is a URL a client
// authenticates with when it carries a user name; one carrying any '@' is
// dropped, so a proxy login never rides through on a listed name.
var npmStageURLNames = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"}

// npmStageEnv is the whole environment of the staging step's npm commands:
// the allow-listed inherited variables, then a fresh, empty HOME and TMPDIR
// (and their Windows names) that the caller made for this step, and a global
// npm config path that does not exist, so npm reads no user or global npmrc
// and no stored login. Like an admitted row's scrub it removes the pointers,
// not the files: the step runs as the same user.
func npmStageEnv(environ []string, home, tmp string) []string {
	var env []string
	for _, kv := range environ {
		key, value, _ := strings.Cut(kv, "=")
		key = strings.ToUpper(key)
		if slices.Contains(npmStageURLNames, key) && strings.Contains(value, "@") {
			continue
		}
		if strings.HasPrefix(key, "LC_") || slices.Contains(npmStagePassNames, key) {
			env = append(env, kv)
		}
	}
	return append(env,
		"HOME="+home, "USERPROFILE="+home,
		"TMPDIR="+tmp, "TEMP="+tmp, "TMP="+tmp,
		"npm_config_userconfig="+filepath.Join(home, ".npmrc"),
		"npm_config_globalconfig="+filepath.Join(home, "global-npmrc"),
		"npm_config_update_notifier=false")
}

// npmStageDirs makes the staging step's own HOME and TMPDIR: fresh, empty 0700
// directories under a new temporary directory, which the caller removes before
// the home is closed again.
func npmStageDirs() (string, string, string, error) {
	dir, err := os.MkdirTemp("", "npm-stage-")
	if err != nil {
		return "", "", "", err
	}
	home, tmp := filepath.Join(dir, "home"), filepath.Join(dir, "tmp")
	for _, d := range []string{home, tmp} {
		if err := os.Mkdir(d, 0o700); err != nil {
			_ = os.RemoveAll(dir) // best effort; the mkdir error is the one reported
			return "", "", "", err
		}
	}
	return dir, home, tmp, nil
}

// npmPackageProblem validates a --package value and the attested tree under it:
// a clean, home-relative directory whose package.json and package-lock.json are
// tracked files, that has no npm-shrinkwrap.json, and whose staged
// directories are neither tracked paths nor prefixes of one. Skipping a staged directory therefore never hides a tracked
// file from the closure.
func npmPackageProblem(pkg string, tree map[string]string, built bool) string {
	if pkg == "" || !filepath.IsLocal(pkg) || path.Clean(filepath.ToSlash(pkg)) != pkg || strings.Contains(pkg, "\\") {
		return fmt.Sprintf("npm staging package %q is not a clean home-relative directory", pkg)
	}
	for _, f := range []string{"package.json", "package-lock.json"} {
		entry, ok := tree[path.Join(pkg, f)]
		if !ok || !strings.HasPrefix(entry, "100") {
			return fmt.Sprintf("npm staging package %s has no attested %s", pkg, f)
		}
	}
	// npm ci reads npm-shrinkwrap.json in place of package-lock.json, so a
	// package that has one (in any case, for a case-insensitive file system)
	// would install from a lock the screen never read.
	for name := range tree {
		if strings.EqualFold(name, path.Join(pkg, "npm-shrinkwrap.json")) {
			return fmt.Sprintf("npm staging package %s has an npm-shrinkwrap.json (%s), which npm ci reads in place of package-lock.json; npm staging screens only package-lock.json", pkg, name)
		}
	}
	for _, dir := range (NpmStaging{Package: pkg, Built: built}).stagedDirs() {
		for name := range tree {
			if name == dir || strings.HasPrefix(name, dir+"/") {
				return fmt.Sprintf("npm staging directory %s holds attested source %s; only an untracked directory can be staged", dir, name)
			}
		}
	}
	return ""
}

// npmLockObject is the object id of pkg's attested package-lock.json in the
// source tree, or "" when the tree has no such blob. npmPackageProblem has
// already required the entry to be a tracked file.
func npmLockObject(tree map[string]string, pkg string) string {
	return npmTreeBlob(tree, pkg, "package-lock.json")
}

// npmTreeBlob is the attested blob id of file in the package directory, or ""
// when the tree holds no such regular file.
func npmTreeBlob(tree map[string]string, pkg, file string) string {
	entry, ok := tree[path.Join(pkg, file)]
	if !ok || !strings.HasPrefix(entry, "100") {
		return ""
	}
	_, id, _ := strings.Cut(entry, " ")
	return id
}

// npmCacheProblem mirrors moduleCachePathProblem's placement rule: the cache is
// an existing absolute directory outside the home.
func npmCacheProblem(home, cache string) string {
	if !filepath.IsAbs(cache) {
		return fmt.Sprintf("npm cache %s is not an absolute path", cache)
	}
	info, err := os.Stat(cache)
	if err != nil || !info.IsDir() {
		return fmt.Sprintf("npm cache %s is not an existing directory filled before the run", cache)
	}
	resolved, err := filepath.EvalSymlinks(cache)
	if err != nil {
		return fmt.Sprintf("npm cache %s: %v", cache, err)
	}
	// home is in its one spelling (verifierHome); the cache is put in the same
	// one before the two are compared, whatever case the caller used.
	resolved = verifierSpelling(resolved)
	if rel, err := filepath.Rel(home, resolved); err == nil && filepath.IsLocal(rel) || resolved == home {
		return fmt.Sprintf("npm cache %s sits inside the home; the cache must be outside it", cache)
	}
	return ""
}

// npmCacheDigest is the digest of the npm cache the staging step installs
// from (#9193): sha256 over sorted "path NUL mode NUL sha256(content) NUL"
// entries, paths relative to the cache, directories not listed. The cache holds
// only regular files: a symlink or any other file type refuses, so the digest
// never stands for bytes outside the cache.
func npmCacheDigest(cache string) (string, error) {
	type entry struct{ path, mode, sum string }
	var entries []entry
	err := filepath.WalkDir(cache, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(cache, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return Refused("npm cache path " + rel + " is not a regular file")
		}
		content, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		mode := "100644"
		if info.Mode()&0o111 != 0 {
			mode = "100755"
		}
		sum := sha256.Sum256(content)
		entries = append(entries, entry{rel, mode, hex.EncodeToString(sum[:])})
		return nil
	})
	if err != nil {
		if _, ok := err.(*DeskError); ok {
			return "", err
		}
		return "", Unverifiable("cannot digest npm cache "+cache, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	h := sha256.New()
	for _, e := range entries {
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00", e.path, e.mode, e.sum) // hash.Hash.Write never returns an error
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// npmLockEntry is the part of one package-lock.json "packages" entry the lock
// screen reads.
type npmLockEntry struct {
	Resolved      string
	Integrity     string
	Link          bool
	HasShrinkwrap bool
}

// npmSpecMapKeys are the dependency spec maps npm reads from a package.json
// and from each package-lock.json entry. npm re-resolves a dependency edge
// whose spec the locked entry does not satisfy, and npm ci checks only
// versions against the lock, so each spec in these maps (and in "overrides")
// is screened (npmSpecProblem).
var npmSpecMapKeys = []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"}

// npmRefusedKeys are the other members npm adds dependency edges from: local
// workspace directories, and (npm 12) specs added to other packages. Neither is
// screened, so a package.json or lock entry that sets one refuses (but see
// npmLockEntryOf on "workspaces").
var npmRefusedKeys = []string{"workspaces", "packageExtensions"}

// npmLockTopKeys and npmLockEntryKeys are the keys the lock screen reads, at
// the top of the lock and in each "packages" entry; npmManifestKeys are the
// ones it reads from the package's package.json. "inBundle" is not read (no
// entry is passed over), but a key that only case-folds to it still refuses.
var (
	npmLockTopKeys   = []string{"lockfileVersion", "packages"}
	npmLockEntryKeys = append([]string{"resolved", "integrity", "link", "inBundle", "hasShrinkwrap"}, npmManifestKeys...)
	npmManifestKeys  = append(append([]string{"overrides"}, npmRefusedKeys...), npmSpecMapKeys...)
)

// npmNameRe is one package name as npm writes it in a lock key or an npm:
// alias: an optional @scope/ and a name that does not start with "." (legacy
// registry names may hold upper case).
const npmNameRe = `(@[A-Za-z0-9~-][A-Za-z0-9._~-]*/)?[A-Za-z0-9~-][A-Za-z0-9._~-]*`

var (
	npmAliasNameRe = regexp.MustCompile(`^` + npmNameRe + `$`)
	// npmFileNameRe is a name npm reads as a local file (its own pattern).
	npmFileNameRe = regexp.MustCompile(`(?i)\.(?:tgz|tar.gz|tar)$`)
	// npmLockKeyRe is a "packages" key that names a directory under
	// node_modules, nested only through further node_modules directories.
	npmLockKeyRe = regexp.MustCompile(`^node_modules/` + npmNameRe + `(/node_modules/` + npmNameRe + `)*$`)
	// npmRangeRe is the plain spelling of a registry version range or tag. It
	// has no "/", ":", "@", "#", "\" or "%", and every "." follows a letter,
	// digit or "*" and precedes a digit, "x" or "*". So npm cannot read it as a
	// URL, a git or hosted-git address, an alias, or a local path: npm takes a
	// spec with no "/" as a path only when it starts with "." or ends in a
	// tarball file extension (".tgz", ".tar", ".tar.gz"). A valid range or tag
	// with a letter after a "." ("1.0.0-alpha.beta") refuses too.
	npmRangeRe = regexp.MustCompile(`^(?:[0-9A-Za-z*](?:\.[0-9xX*])*|[+^~<>=| -])*$`)
)

// npmSpecProblem is why spec is not a registry version range (or tag) in the
// plain spelling of npmRangeRe, or an npm: alias of one, or "". npm reads a
// URL, a git or hosted-git address, a file:, link: or path spec as a source
// outside the registry, whose bytes the lock's integrity need not bind.
func npmSpecProblem(what, name, spec string) string {
	rng := spec
	if rest, ok := strings.CutPrefix(spec, "npm:"); ok {
		alias := rest
		rng = ""
		if i := strings.LastIndex(rest, "@"); i > 0 {
			alias, rng = rest[:i], rest[i+1:]
		}
		if npmNameProblem("", alias) != "" {
			rng = "/"
		}
	}
	if !npmRangeRe.MatchString(rng) {
		return fmt.Sprintf("%s gives %q the spec %q, which is not a registry version range or tag in a spelling the screen accepts, or an npm: alias of one; npm could resolve it outside the lock", what, name, spec)
	}
	return ""
}

// npmSpecString decodes raw, which must be a JSON string: encoding/json reads
// a null into a string as "", which is not what npm reads.
func npmSpecString(raw json.RawMessage) (spec string, ok bool) {
	v := bytes.TrimSpace(raw)
	ok = len(v) > 0 && v[0] == '"' && json.Unmarshal(v, &spec) == nil
	return spec, ok
}

// npmNameProblem is why name is not a plain package name, or "". npm parses a
// name and its spec as one string in places, so a name must not carry a spec or
// read as a file.
func npmNameProblem(what, name string) string {
	if !npmAliasNameRe.MatchString(name) || npmFileNameRe.MatchString(name) {
		return fmt.Sprintf("%s has the key %q, which is not a plain package name", what, name)
	}
	return ""
}

// npmSpecMapsProblem screens the dependency spec maps and "overrides" of one
// decoded package.json or lock entry, and refuses npmRefusedKeys. A JSON null
// is an absent member.
func npmSpecMapsProblem(what string, obj map[string]json.RawMessage) string {
	for _, key := range npmRefusedKeys {
		if v := bytes.TrimSpace(obj[key]); len(v) > 0 && string(v) != "null" {
			return fmt.Sprintf("%s sets %q, whose dependencies the screen does not read", what, key)
		}
	}
	for _, key := range npmSpecMapKeys {
		m, p := npmSpecObject(what, key, obj[key])
		if p != "" {
			return p
		}
		for _, name := range npmSortedKeys(m) {
			if p := npmNameProblem(what+" "+key, name); p != "" {
				return p
			}
			spec, ok := npmSpecString(m[name])
			if !ok {
				return fmt.Sprintf("%s %s gives %q a spec that is not a string", what, key, name)
			}
			if p := npmSpecProblem(what+" "+key, name, spec); p != "" {
				return p
			}
		}
	}
	return npmOverridesProblem(what+" overrides", obj["overrides"])
}

// npmOverridesProblem screens an "overrides" value. Each key other than "." is
// a selector: a plain package name, alone or with "@" and a spec, which is
// screened like any other. Each string is a spec npmSpecProblem accepts or a
// $name reference to a direct dependency's spec (screened in its own map), and
// each object is screened the same way, at any depth ("." takes a string only).
func npmOverridesProblem(what string, raw json.RawMessage) string {
	m, p := npmSpecObject(what, "", raw)
	if p != "" {
		return p
	}
	for _, sel := range npmSortedKeys(m) {
		if sel != "." {
			// npm splits a selector at its first "@" past the start.
			rest, scoped := strings.CutPrefix(sel, "@")
			name, own, _ := strings.Cut(rest, "@")
			if scoped {
				name = "@" + name
			}
			if p := npmNameProblem(what, name); p != "" {
				return p
			}
			if p := npmSpecProblem(what+" selector", sel, own); p != "" {
				return p
			}
		}
		v := bytes.TrimSpace(m[sel])
		if sel != "." && len(v) > 0 && v[0] == '{' {
			if p := npmOverridesProblem(what+" "+strconv.Quote(sel), v); p != "" {
				return p
			}
			continue
		}
		spec, ok := npmSpecString(v)
		if !ok {
			return fmt.Sprintf("%s gives %q a spec that is not a string", what, sel)
		}
		if ref, ok := strings.CutPrefix(spec, "$"); ok && npmNameProblem("", ref) == "" {
			continue
		}
		if p := npmSpecProblem(what, sel, spec); p != "" {
			return p
		}
	}
	return ""
}

// npmSpecObject decodes one spec map (raw absent or null is an empty map),
// refusing a non-object and a repeated key.
func npmSpecObject(what, key string, raw json.RawMessage) (map[string]json.RawMessage, string) {
	v := bytes.TrimSpace(raw)
	if len(v) == 0 || string(v) == "null" {
		return nil, ""
	}
	label := strings.TrimSpace(what + " " + key)
	if v[0] != '{' {
		return nil, label + " is not an object"
	}
	return npmJSONObject(v, label, nil)
}

// npmSortedKeys is m's keys in order, so the first problem reported is stable.
func npmSortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// npmJSONObject decodes one JSON object into its members, matching keys
// exactly as npm's JSON.parse does (encoding/json's struct decoding folds key
// case, Unicode folding included, so it could read a member npm never sees).
// It refuses a key that only case-folds to one of screened, a repeated key
// (the screen and npm could each keep a different copy), and a key that does
// not decode cleanly (two such keys can collapse into one here and stay two
// for npm). A JSON null is a nil map; any other non-object refuses.
func npmJSONObject(raw []byte, what string, screened []string) (map[string]json.RawMessage, string) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, what + " is not valid JSON: " + err.Error()
	}
	if tok == nil {
		return nil, ""
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, what + " is not a JSON object"
	}
	m := map[string]json.RawMessage{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, what + " is not valid JSON: " + err.Error()
		}
		k, _ := kt.(string) // inside an object, each key comes back as a string
		if strings.ContainsRune(k, utf8.RuneError) {
			return nil, fmt.Sprintf("%s has a key %q that does not decode cleanly, so the lock screen and npm could read different keys", what, k)
		}
		if _, dup := m[k]; dup {
			return nil, fmt.Sprintf("%s repeats the key %q, so the lock screen and npm could read different copies", what, k)
		}
		for _, s := range screened {
			if k != s && strings.EqualFold(k, s) {
				return nil, fmt.Sprintf("%s has a key %q that is not %q exactly; npm reads only the exact key, so it is not screened", what, k, s)
			}
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, what + " is not valid JSON: " + err.Error()
		}
		m[k] = v
	}
	return m, ""
}

// npmLockMember decodes the member key of obj into v, which must be a JSON
// value of kind (a JSON null or an absent member leaves v as it was).
func npmLockMember(obj map[string]json.RawMessage, key, what, kind string, v any) string {
	raw, ok := obj[key]
	if !ok {
		return ""
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Sprintf("%s has a %q that is not a %s", what, key, kind)
	}
	return ""
}

// npmLockEntryOf screens one "packages" entry's keys and reads the members
// the lock screen judges.
func npmLockEntryOf(name string, raw json.RawMessage) (npmLockEntry, string) {
	what := "package-lock.json entry " + strconv.Quote(name)
	obj, p := npmJSONObject(raw, what, npmLockEntryKeys)
	if p != "" {
		return npmLockEntry{}, p
	}
	if obj == nil {
		return npmLockEntry{}, what + " is not a JSON object"
	}
	var e npmLockEntry
	for _, m := range []struct {
		key, kind string
		v         any
	}{{"resolved", "string", &e.Resolved}, {"integrity", "string", &e.Integrity}, {"link", "boolean", &e.Link}, {"hasShrinkwrap", "boolean", &e.HasShrinkwrap}} {
		if p := npmLockMember(obj, m.key, what, m.kind, m.v); p != "" {
			return npmLockEntry{}, p
		}
	}
	if name != "" {
		// npm copies a dependency's own "workspaces" into its entry and reads
		// only the root's.
		delete(obj, "workspaces")
	}
	if p := npmSpecMapsProblem(what, obj); p != "" {
		return npmLockEntry{}, p
	}
	return e, ""
}

// npmGitHosts are the hosted-git services npm resolves an https address on as
// a git repository (fetched with git, its bytes bound by no integrity), for the
// domain itself and every subdomain.
var npmGitHosts = []string{"github.com", "gitlab.com", "bitbucket.org", "sr.ht"}

// npmHostRe is a lowercase ASCII host of two or more labels: no upper case, no
// port, no trailing dot and nothing outside [a-z0-9-], which rules out the case
// folding and internationalised-name mapping a URL parser applies to a host. It
// does not rule out a host whose labels are all numeric, which a WHATWG URL
// parser may read as an IPv4 address in another spelling; that changes where
// npm would fetch from, not which bytes the entry's integrity binds, and npm
// staging fetches nothing (--offline).
var npmHostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// npmTarballProblem is why resolved is not a plain https registry tarball, or
// "". npm reads an https address as git when it names a hosted-git service,
// ends in .git or carries a #committish, and its URL parser folds case and
// maps internationalised host spellings onto other names. So the screen
// accepts only an https URL of printable ASCII with no backslash, no
// credentials and no fragment, whose path ends in .tgz and whose host, as
// written, is a lowercase ASCII name (npmHostRe, no xn-- label) that is not a
// hosted-git service.
func npmTarballProblem(name, resolved string) string {
	notTarball := fmt.Sprintf("package-lock.json entry %s resolves to %q, not an https tarball; npm staging installs only registry tarballs", name, resolved)
	rest, ok := strings.CutPrefix(resolved, "https://")
	if !ok {
		return notTarball
	}
	host := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		host = rest[:i]
	}
	if strings.Contains(host, "@") {
		return notTarball
	}
	if !npmHostRe.MatchString(host) || strings.HasPrefix(host, "xn--") || strings.Contains(host, ".xn--") {
		return fmt.Sprintf("package-lock.json entry %s resolves to %q, whose host is not a plain lowercase ASCII host name; npm staging installs only registry tarballs", name, resolved)
	}
	for i := 0; i < len(resolved); i++ {
		if c := resolved[i]; c <= ' ' || c > '~' || c == '\\' {
			return notTarball
		}
	}
	u, err := url.Parse(resolved)
	if err != nil || u.Host != host || u.User != nil || strings.Contains(resolved, "#") || !strings.HasSuffix(u.Path, ".tgz") {
		return notTarball
	}
	for _, g := range npmGitHosts {
		if host == g || strings.HasSuffix(host, "."+g) {
			return fmt.Sprintf("package-lock.json entry %s resolves to %q, a hosted git address npm would fetch with git; npm staging installs only registry tarballs", name, resolved)
		}
	}
	return ""
}

// npmLockProblem is the lock screen (#9193), run before npm: why the attested
// package-lock.json is refused, or "". `npm ci` checks a cached tarball only
// against a lock entry that carries an integrity value, and a git, file, link
// or plain-http resolution is installed from bytes no integrity binds (a git
// one can also reach git transport despite --offline). So the lock must be
// lockfileVersion 2 or 3, and every entry other than the root must resolve to
// a plain https registry tarball (npmTarballProblem) with a sha512 integrity
// and must not set hasShrinkwrap (a shrinkwrap inside a package's tarball
// lists entries this lock does not). No entry is passed over: a bundled entry,
// which carries no resolution of its own, refuses like any other, so a lock
// with bundled dependencies cannot be staged. The screen reads keys exactly
// as npm does (npmJSONObject), so a near-miss, repeated or unclean key
// refuses. It sees entries only through the "packages" map; a lock whose map
// is absent or null, or has no root entry (""), refuses, and every other key
// must name a directory under node_modules (npmLockKeyRe).
//
// npm also re-resolves any dependency edge whose spec the locked entry does
// not satisfy, and npm ci checks only versions against the lock. So every
// entry, the root included, may carry in its dependency spec maps and
// overrides (selectors included) only registry version ranges, tags and npm:
// aliases (npmSpecMapsProblem); the package's own package.json is screened the same
// way (npmManifestProblem), and after npm ci the tree npm records it
// installed is checked against the lock (npmInstalledProblem).
//
// The screen judges the lock's own text only. It does not check what a
// registry tarball contains, what the cache holds beyond the before/after
// digest, or settings in a project .npmrc. What it gives is that each entry
// the lock lists resolves to a registry tarball with a sha512 integrity, which
// npm ci checks the cached bytes against.
func npmLockProblem(lock []byte) string {
	if !utf8.Valid(lock) || !json.Valid(lock) {
		return "the attested package-lock.json is not valid JSON (or not valid UTF-8)"
	}
	doc, p := npmJSONObject(lock, "the attested package-lock.json", npmLockTopKeys)
	if p != "" {
		return p
	}
	if doc == nil {
		return "the attested package-lock.json is not a JSON object"
	}
	var version int
	if p := npmLockMember(doc, "lockfileVersion", "the attested package-lock.json", "whole number", &version); p != "" {
		return p
	}
	if version != 2 && version != 3 {
		return fmt.Sprintf("the attested package-lock.json is lockfileVersion %d; npm staging needs version 2 or 3", version)
	}
	raw, ok := doc["packages"]
	if !ok {
		return "the attested package-lock.json has no packages map, so the lock screen cannot see what npm would install"
	}
	entries, p := npmJSONObject(raw, "the attested package-lock.json packages map", nil)
	if p != "" {
		return p
	}
	if entries == nil {
		return "the attested package-lock.json has no packages map, so the lock screen cannot see what npm would install"
	}
	if r, ok := entries[""]; !ok {
		return "the attested package-lock.json packages map has no root entry, so it is not a lock npm wrote and is not screened"
	} else if _, p := npmLockEntryOf("", r); p != "" {
		return p
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "" {
			continue
		}
		if !npmLockKeyRe.MatchString(name) {
			return "package-lock.json entry " + strconv.Quote(name) + " is not a node_modules path; npm staging installs only registry packages under node_modules"
		}
		e, p := npmLockEntryOf(name, entries[name])
		if p != "" {
			return p
		}
		if e.Link {
			return "package-lock.json entry " + name + " is a link to a local directory; npm staging installs only registry tarballs"
		}
		if p := npmTarballProblem(name, e.Resolved); p != "" {
			return p
		}
		if !npmSha512Re.MatchString(e.Integrity) {
			return "package-lock.json entry " + name + " has no sha512 integrity, so its cached tarball would be installed unchecked"
		}
		if e.HasShrinkwrap {
			return "package-lock.json entry " + name + " sets hasShrinkwrap; npm would install the entries its own shrinkwrap lists, which the lock screen never sees"
		}
	}
	return ""
}

// npmSha512Re is one sha512 Subresource Integrity value, the form npm writes.
var npmSha512Re = regexp.MustCompile(`^sha512-[A-Za-z0-9+/]{86}==$`)

// npmLockBytes reads the package's package-lock.json from the home and
// requires its git blob id to be the attested one, so the lock screen reads
// exactly the attested bytes.
func npmLockBytes(home, pkg, want string) ([]byte, error) {
	return npmAttestedBytes(home, pkg, "package-lock.json", want)
}

// npmAttestedBytes reads file in the package directory and requires its git
// blob id to be want. The id's length names the object format (40 hex for
// sha1, 64 for sha256), so no git process is run.
func npmAttestedBytes(home, pkg, file, want string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(pkg), file))
	if err != nil {
		return nil, Unverifiable("cannot read the package's "+file, err)
	}
	var got string
	switch len(want) {
	case 40:
		got = verifierBlobID(sha1.New, b)
	case 64:
		got = verifierBlobID(sha256.New, b)
	}
	if got == "" || got != want {
		return nil, Refused("the package's " + file + " is not the attested blob " + want)
	}
	return b, nil
}

// npmManifestProblem screens the attested package.json the way the lock
// screen screens a lock entry (#9193): npm reads its dependency spec maps and
// overrides alongside the lock and re-resolves an edge the locked entry does
// not satisfy, so each must hold only registry version ranges, tags and npm:
// aliases. Its keys are read exactly as npm reads them.
func npmManifestProblem(manifest []byte) string {
	what := "the attested package.json"
	if !utf8.Valid(manifest) || !json.Valid(manifest) {
		return what + " is not valid JSON (or not valid UTF-8)"
	}
	obj, p := npmJSONObject(manifest, what, npmManifestKeys)
	if p != "" {
		return p
	}
	if obj == nil {
		return what + " is not a JSON object"
	}
	return npmSpecMapsProblem(what, obj)
}

// npmParentCheck refuses a package that has, in a directory above it up to and
// including the home, a package.json that sets workspaces (#9193): such a
// package can belong to its parent's npm project, and the step screens and
// stages the package alone. It reads the files on disk, which the home's
// closure has already held to the attested source. A package.json whose keys
// cannot be read exactly as npm reads them refuses too.
func npmParentCheck(home, pkg string) error {
	for dir := pkg; dir != "."; {
		dir = path.Dir(dir)
		name := path.Join(dir, "package.json")
		b, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(name)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Unverifiable("cannot read "+name+", above npm staging package "+pkg, err)
		}
		what := name + ", above npm staging package " + pkg + ","
		if !utf8.Valid(b) || !json.Valid(b) {
			return Refused(what + " is not valid JSON (or not valid UTF-8)")
		}
		obj, p := npmJSONObject(b, what, []string{"workspaces"})
		if p != "" {
			return Refused(p)
		}
		if obj == nil {
			return Refused(what + " is not a JSON object")
		}
		if _, ok := obj["workspaces"]; ok {
			return Refused(name + " sets workspaces above npm staging package " + pkg + "; npm staging stages only a package that is its own npm project")
		}
	}
	return nil
}

// npmInstalledProblem checks, after npm ci, the record npm keeps of the tree
// it installed (node_modules/.package-lock.json) against the attested lock
// (#9193): every entry in it must be an entry of the lock with the lock's own
// resolved and integrity, and none may be a link. A lock entry npm did not
// install (an optional dependency for another platform) is not an error. The
// check reads npm's own record of what it installed; it does not recompute the
// installed files' bytes.
func npmInstalledProblem(dir string, lock []byte) string {
	p := filepath.Join(dir, "node_modules", ".package-lock.json")
	noRecord := "npm ci left no record of the tree it installed (node_modules/.package-lock.json), so the installed tree cannot be checked against the attested lock"
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
		return noRecord
	}
	b, err := os.ReadFile(p)
	if err != nil || !utf8.Valid(b) || !json.Valid(b) {
		return noRecord
	}
	installed, msg := npmPackagesOf(b, "npm's record of the installed tree")
	if msg != "" {
		return msg
	}
	locked, msg := npmPackagesOf(lock, "the attested package-lock.json")
	if msg != "" {
		return msg
	}
	for _, name := range npmSortedKeys(installed) {
		if name == "" {
			continue
		}
		got, msg := npmInstalledEntryOf("npm's record of "+strconv.Quote(name), installed[name])
		if msg != "" {
			return msg
		}
		raw, ok := locked[name]
		if !ok {
			return fmt.Sprintf("npm installed %q, which the attested lock does not bind (it has no such entry)", name)
		}
		want, msg := npmInstalledEntryOf("package-lock.json entry "+strconv.Quote(name), raw)
		if msg != "" {
			return msg
		}
		if got.Link || got.Resolved != want.Resolved || got.Integrity != want.Integrity {
			return fmt.Sprintf("npm installed %q from %q (%q), which the attested lock does not bind (it locks %q, %q)", name, got.Resolved, got.Integrity, want.Resolved, want.Integrity)
		}
	}
	return ""
}

// npmPackagesOf is the "packages" map of a lock-shaped document.
func npmPackagesOf(doc []byte, what string) (map[string]json.RawMessage, string) {
	top, p := npmJSONObject(doc, what, npmLockTopKeys)
	if p != "" {
		return nil, p
	}
	if top == nil {
		return nil, what + " is not a JSON object"
	}
	entries, p := npmJSONObject(top["packages"], what+" packages map", nil)
	if p != "" {
		return nil, p
	}
	if entries == nil {
		return nil, what + " has no packages map"
	}
	return entries, ""
}

// npmInstalledEntryOf reads the resolved, integrity and link members of one
// entry, keys matched exactly.
func npmInstalledEntryOf(what string, raw json.RawMessage) (npmLockEntry, string) {
	obj, p := npmJSONObject(raw, what, []string{"resolved", "integrity", "link"})
	if p != "" {
		return npmLockEntry{}, p
	}
	if obj == nil {
		return npmLockEntry{}, what + " is not a JSON object"
	}
	var e npmLockEntry
	for _, m := range []struct {
		key, kind string
		v         any
	}{{"resolved", "string", &e.Resolved}, {"integrity", "string", &e.Integrity}, {"link", "boolean", &e.Link}} {
		if p := npmLockMember(obj, m.key, what, m.kind, m.v); p != "" {
			return npmLockEntry{}, p
		}
	}
	return e, ""
}

// npmNodeFloor is the oldest Node major the staging step runs under (#9193).
const npmNodeFloor = 22

// npmStageNodeVersion prints `node --version` for the node on env's PATH.
// Tests replace it.
var npmStageNodeVersion = func(env []string) (string, error) {
	cmd := exec.Command("node", "--version")
	cmd.Env = env
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// npmNodeVersionRe is a `node --version` line: v<major>.<minor>.<patch>.
var npmNodeVersionRe = regexp.MustCompile(`^v([0-9]+)\.[0-9]+\.[0-9]+$`)

// npmNodeProblem is why the node the step would run is below npmNodeFloor or
// unreadable, or "".
func npmNodeProblem(version string, err error) string {
	if err != nil {
		return "cannot run node --version for npm staging: " + err.Error()
	}
	m := npmNodeVersionRe.FindStringSubmatch(version)
	if m == nil {
		return fmt.Sprintf("node --version printed %q, not a Node version", version)
	}
	if major, _ := strconv.Atoi(m[1]); major < npmNodeFloor {
		return fmt.Sprintf("npm staging needs Node %d or later; the node on PATH is %s", npmNodeFloor, version)
	}
	return ""
}

// npmNpmFloor is the oldest npm major the staging step runs (#9193): the major
// bundled with Node 22, which the verify-runner image also gates on. The host
// lane brings its own npm, and one too old to know --logs-dir would write its
// logs into the cache.
const npmNpmFloor = 10

// npmStageNpmVersion prints `npm --version` for the npm on env's PATH, run in
// dir (the step's own empty scratch, so no project npmrc is read). Tests
// replace it.
var npmStageNpmVersion = func(dir string, env []string) (string, error) {
	cmd := exec.Command("npm", "--version")
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// npmVersionRe is an `npm --version` line: <major>.<minor>.<patch>.
var npmVersionRe = regexp.MustCompile(`^([0-9]+)\.[0-9]+\.[0-9]+$`)

// npmNpmProblem is why the npm the step would run is below npmNpmFloor or
// unreadable, or "".
func npmNpmProblem(version string, err error) string {
	if err != nil {
		return "cannot run npm --version for npm staging: " + err.Error()
	}
	m := npmVersionRe.FindStringSubmatch(version)
	if m == nil {
		return fmt.Sprintf("npm --version printed %q, not an npm version", version)
	}
	if major, _ := strconv.Atoi(m[1]); major < npmNpmFloor {
		return fmt.Sprintf("npm staging needs npm %d or later; the npm on PATH is %s", npmNpmFloor, version)
	}
	return ""
}

// npmStagingDigest is the digest of the staged directories of one record:
// sha256 over sorted "path NUL mode NUL sha256(content) NUL" entries, with paths
// relative to home (the shape of the container bracket's homeTreeDigest). Each
// staged directory must be a real directory. A symlink is recorded by its
// target, which must stay inside its staged directory both as written and once
// its whole chain is resolved, and must resolve to an existing path; any other
// file type refuses.
func npmStagingDigest(home string, s NpmStaging) (string, error) {
	type entry struct{ path, mode, sum string }
	var entries []entry
	for _, dir := range s.stagedDirs() {
		root := filepath.Join(home, filepath.FromSlash(dir))
		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() {
			return "", Refused("npm staging directory " + dir + " is missing or not a directory")
		}
		rootReal, err := filepath.EvalSymlinks(root)
		if err != nil {
			return "", Unverifiable("cannot resolve npm staging directory "+dir, err)
		}
		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(home, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			info, err := d.Info()
			if err != nil {
				return err
			}
			var content []byte
			mode := "100644"
			switch {
			case info.Mode()&fs.ModeSymlink != 0:
				target, err := os.Readlink(p)
				if err != nil {
					return err
				}
				if filepath.IsAbs(target) {
					return Refused("npm staging symlink " + rel + " has an absolute target")
				}
				in, err := filepath.Rel(root, filepath.Join(filepath.Dir(p), target))
				if err != nil || !filepath.IsLocal(in) {
					return Refused("npm staging symlink " + rel + " leaves its staged directory " + dir)
				}
				// The lexical check above does not see through a chain: a link
				// whose target names another link (a/b/l1 -> ../.., then
				// l2 -> a/b/l1/../../x) can stay inside lexically and still
				// resolve outside. Resolve the whole chain and require the
				// result to exist inside the staged directory.
				resolved, err := filepath.EvalSymlinks(p)
				if err != nil {
					return Refused("npm staging symlink " + rel + " does not resolve to an existing path")
				}
				if in, err := filepath.Rel(rootReal, resolved); err != nil || !filepath.IsLocal(in) {
					return Refused("npm staging symlink " + rel + " resolves outside its staged directory " + dir)
				}
				content, mode = []byte(target), "120000"
			case info.Mode().IsRegular():
				if content, err = os.ReadFile(p); err != nil {
					return err
				}
				if info.Mode()&0o111 != 0 {
					mode = "100755"
				}
			default:
				return Refused("npm staging path " + rel + " is neither a regular file nor a symlink")
			}
			sum := sha256.Sum256(content)
			entries = append(entries, entry{rel, mode, hex.EncodeToString(sum[:])})
			return nil
		})
		if err != nil {
			if _, ok := err.(*DeskError); ok {
				return "", err
			}
			return "", Unverifiable("cannot digest npm staging directory "+dir, err)
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	h := sha256.New()
	for _, e := range entries {
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00", e.path, e.mode, e.sum) // hash.Hash.Write never returns an error
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// verifierNpmCheck is admission's half of the staging record: the record is
// well formed, names the package's attested lock, and the staged directories'
// bytes still hash to the recorded digest. The closure has already established
// that the package and the staged directories are where the record says.
func verifierNpmCheck(home, source string, s NpmStaging) error {
	tree, err := verifierTree(home, source)
	if err != nil {
		return err
	}
	if !npmStagingDigestRe.MatchString(s.Digest) || s.Lock == "" {
		return Refused("invalid npm staging record")
	}
	if !npmStagingDigestRe.MatchString(s.Cache) {
		return Refused("npm staging record carries no npm cache digest; re-admit a new run and stage it again")
	}
	if p := npmPackageProblem(s.Package, tree, s.Built); p != "" {
		return Refused(p)
	}
	if npmLockObject(tree, s.Package) != s.Lock {
		return Refused("npm staging record names a different package-lock.json than the attested source")
	}
	got, err := npmStagingDigest(home, s)
	if err != nil {
		return err
	}
	if got != s.Digest {
		return Refused(fmt.Sprintf("npm staging changed since it was staged (staged %s, now %s); no Verify rows or Evidence admitted", s.Digest, got))
	}
	return nil
}

// npmStageRun runs the staging step's npm commands in dir under npmStageEnv,
// with a fresh HOME and TMPDIR that are removed before it returns. npm writes
// its logs beside them (--logs-dir), not into the cache, whose default log
// directory would otherwise change the cache digest. The node and npm on the
// scrubbed PATH must be npmNodeFloor and npmNpmFloor or later before npm runs.
// Directly before npm ci, the package directory must hold no
// npm-shrinkwrap.json (admission refuses a tracked one; this catches one that
// appeared since, and stops on any error but "no such file"). Both npm
// commands name dir, which is absolute, as --prefix, so the npm project root is
// fixed to the package. Directly after npm ci, the installed tree must match the
// attested lock (npmInstalledProblem) before any build script runs.
func npmStageRun(dir, pkg, cache string, lock []byte, build bool) error {
	scratch, home, tmp, err := npmStageDirs()
	if err != nil {
		return Unverifiable("cannot make the npm staging step's own HOME and TMPDIR", err)
	}
	defer func() { _ = os.RemoveAll(scratch) }() // best effort; the run's own result is what is reported
	env := npmStageEnv(os.Environ(), home, tmp)
	if p := npmNodeProblem(npmStageNodeVersion(env)); p != "" {
		return Refused(p)
	}
	if p := npmNpmProblem(npmStageNpmVersion(tmp, env)); p != "" {
		return Refused(p)
	}
	logs := filepath.Join(scratch, "logs")
	switch _, err := os.Lstat(filepath.Join(dir, "npm-shrinkwrap.json")); {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return Unverifiable("cannot check npm staging package "+pkg+" for an npm-shrinkwrap.json", err)
	case err == nil:
		return Refused("npm staging package " + pkg + " has an npm-shrinkwrap.json, which npm ci reads in place of package-lock.json; npm staging screens only package-lock.json")
	}
	if err := npmStageCommand(dir, env, "ci", "--prefix", dir, "--offline", "--ignore-scripts", "--no-audit", "--no-fund", "--cache", cache, "--logs-dir", logs); err != nil {
		return Unverifiable("npm ci --offline could not stage the package's dependencies from the cache", err)
	}
	if p := npmInstalledProblem(dir, lock); p != "" {
		return Refused(p)
	}
	if build {
		if err := npmStageCommand(dir, env, "run", "build", "--prefix", dir, "--offline", "--ignore-scripts", "--logs-dir", logs); err != nil {
			return Unverifiable("the package's build script failed during npm staging", err)
		}
	}
	return nil
}

// StageVerifierNpm is the admitted npm staging step (#7572). The home must pass
// local pre-work admission first, so nothing is staged into a home that already
// holds an unattested file. It runs, in the package directory,
//
//	npm ci --prefix <package> --offline --ignore-scripts --no-audit --no-fund --cache <cache>
//
// and, with build, `npm run build --prefix <package> --offline
// --ignore-scripts` (the package's own attested build script; no dependency's
// install script runs), both under npmStageEnv: an allow-listed environment
// with a fresh, empty HOME and TMPDIR.
// (An admitted Verify row's fresh HOME holds a keys-only roster copy; this
// step's holds nothing.) Before npm runs (#9193), the attested lock must pass
// npmLockProblem and the attested package.json npmManifestProblem, no
// package.json above the package may set workspaces (npmParentCheck), the node
// and npm on the scrubbed PATH must be npmNodeFloor and npmNpmFloor or later,
// and the cache's digest is taken; after npm ci, the tree npm records it
// installed must match the lock (npmInstalledProblem), and after the step the
// cache must still hash to that digest. The home is then closed again with
// only the staged directories passed over, so the step wrote nothing else, and
// the digests of the staged directories and of the cache are bound to the run
// record once. Only a version-1 (same-repository)
// run can be staged.
func StageVerifierNpm(root, brief, pkg, cache string, build bool) (VerifierReceipt, error) {
	r, err := verifierLoad(root)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if r.Binding.Version != 1 {
		return r.VerifierReceipt, Refused("npm staging is admitted for a same-repository verifier run only")
	}
	if r.NpmStaging != nil {
		return r.VerifierReceipt, Refused("verifier run already has an npm staging record; re-admit a new run")
	}
	if brief == "" {
		brief = r.Binding.Brief
	}
	if err := verifierLocalCheck(root, brief, r, verifierExecution); err != nil {
		return r.VerifierReceipt, err
	}
	_, home, err := verifierHome(root)
	if err != nil {
		return r.VerifierReceipt, err
	}
	pkg = filepath.ToSlash(pkg)
	tree, err := verifierTree(home, r.Binding.Source)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if p := npmPackageProblem(pkg, tree, build); p != "" {
		return r.VerifierReceipt, Refused(p)
	}
	if p := npmCacheProblem(home, cache); p != "" {
		return r.VerifierReceipt, Refused(p)
	}
	s := NpmStaging{Package: pkg, Lock: npmLockObject(tree, pkg), Built: build}
	lock, err := npmLockBytes(home, pkg, s.Lock)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if p := npmLockProblem(lock); p != "" {
		return r.VerifierReceipt, Refused(p)
	}
	manifest, err := npmAttestedBytes(home, pkg, "package.json", npmTreeBlob(tree, pkg, "package.json"))
	if err != nil {
		return r.VerifierReceipt, err
	}
	if p := npmManifestProblem(manifest); p != "" {
		return r.VerifierReceipt, Refused(p)
	}
	if err := npmParentCheck(home, pkg); err != nil {
		return r.VerifierReceipt, err
	}
	// The cache's bytes are bound before npm reads them and must be the same
	// after: with --offline npm only reads the cache, and on a tarball whose
	// bytes miss the lock's integrity it drops the entry and fails, so a cache
	// that changed under the step is refused even if npm reported success.
	if s.Cache, err = npmCacheDigest(cache); err != nil {
		return r.VerifierReceipt, err
	}
	dir := filepath.Join(home, filepath.FromSlash(pkg))
	if err := npmStageRun(dir, pkg, cache, lock, build); err != nil {
		return r.VerifierReceipt, err
	}
	after, err := npmCacheDigest(cache)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if after != s.Cache {
		return r.VerifierReceipt, Refused(fmt.Sprintf("npm cache changed during staging (%s before npm ran, %s after); nothing staged is admitted", s.Cache, after))
	}
	if s.Digest, err = npmStagingDigest(home, s); err != nil {
		return r.VerifierReceipt, err
	}
	// Close the home again exactly as admission will: the step may have
	// written the staged directories and nothing else.
	checkout, err := parseVerifierCheckout(r.Binding.Checkout)
	if err != nil {
		return r.VerifierReceipt, err
	}
	if err := verifierSourceClosureStaged(home, r.Binding.Source, checkout, map[string]bool{r.Binding.Brief: true}, s.stagedDirs()); err != nil {
		return r.VerifierReceipt, err
	}
	r.NpmStaging = &s
	if err := verifierSave(root, r); err != nil {
		return r.VerifierReceipt, err
	}
	return r.VerifierReceipt, nil
}
