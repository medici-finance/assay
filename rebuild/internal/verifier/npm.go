package verifier

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// NpmStaging records the npm packages that were installed into a home before its run, and their digests.
type NpmStaging struct {
	Package string
	Lock    string // blob id of the package-lock.json
	Built   bool   `json:",omitempty"`
	Digest  string
	Cache   string
}

func (s NpmStaging) dirs() []string {
	dirs := []string{path.Join(s.Package, "node_modules")}
	if s.Built {
		dirs = append(dirs, path.Join(s.Package, "dist"))
	}
	return dirs
}

// The variables npm may see, besides LC_*. A proxy address that holds a login is not passed.
var (
	npmPassed = strings.Fields(`PATH USER LOGNAME SHELL LANG LANGUAGE TERM COLORTERM NO_COLOR TZ COLUMNS LINES CI
		HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY SSL_CERT_FILE SSL_CERT_DIR
		SYSTEMROOT SYSTEMDRIVE WINDIR COMSPEC PATHEXT OS PROCESSOR_ARCHITECTURE NUMBER_OF_PROCESSORS
		PROGRAMFILES PROGRAMFILES(X86) PROGRAMW6432 COMMONPROGRAMFILES COMMONPROGRAMFILES(X86) COMMONPROGRAMW6432 PROGRAMDATA`)
	npmProxies = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"}
)

func npmEnv(home, tmp string) (env []string) {
	for _, kv := range os.Environ() {
		key, value, _ := strings.Cut(kv, "=")
		key = strings.ToUpper(key)
		if slices.Contains(npmProxies, key) && strings.Contains(value, "@") {
			continue
		}
		if strings.HasPrefix(key, "LC_") || slices.Contains(npmPassed, key) {
			env = append(env, kv)
		}
	}
	return append(env, "HOME="+home, "USERPROFILE="+home, "TMPDIR="+tmp, "TEMP="+tmp, "TMP="+tmp,
		"npm_config_userconfig="+filepath.Join(home, ".npmrc"), "npm_config_globalconfig="+filepath.Join(home, "global-npmrc"),
		"npm_config_update_notifier=false")
}

func npmPackageProblem(pkg string, tree map[string]entry, built bool) string {
	if pkg == "" || !filepath.IsLocal(pkg) || path.Clean(filepath.ToSlash(pkg)) != pkg || strings.Contains(pkg, "\\") {
		return fmt.Sprintf("npm staging package %q is not a clean home-relative directory", pkg)
	}
	for _, f := range []string{"package.json", "package-lock.json"} {
		if npmBlob(tree, pkg, f) == "" {
			return fmt.Sprintf("npm staging package %s has no attested %s", pkg, f)
		}
	}
	names := kit.SortedKeys(tree)
	for _, name := range names {
		if strings.EqualFold(name, path.Join(pkg, "npm-shrinkwrap.json")) {
			return fmt.Sprintf("npm staging package %s has an npm-shrinkwrap.json (%s), which npm ci reads in place of package-lock.json; "+
				"npm staging screens only package-lock.json", pkg, name)
		}
	}
	for _, dir := range (NpmStaging{Package: pkg, Built: built}).dirs() {
		for _, name := range names {
			if name == dir || strings.HasPrefix(name, dir+"/") {
				return fmt.Sprintf("npm staging directory %s holds attested source %s; only an untracked directory can be staged", dir, name)
			}
		}
	}
	return ""
}

// npmBlob is the blob id of an attested regular file of the package.
func npmBlob(tree map[string]entry, pkg, file string) string {
	if e := tree[path.Join(pkg, file)]; strings.HasPrefix(e.mode, "100") {
		return e.object
	}
	return ""
}

func npmCacheProblem(home, cache string) string {
	if !filepath.IsAbs(cache) {
		return fmt.Sprintf("npm cache %s is not an absolute path", cache)
	}
	if info, err := os.Stat(cache); err != nil || !info.IsDir() {
		return fmt.Sprintf("npm cache %s is not an existing directory filled before the run", cache)
	}
	resolved, err := filepath.EvalSymlinks(cache)
	if err != nil {
		return fmt.Sprintf("npm cache %s: %v", cache, err)
	}
	if rel, err := filepath.Rel(home, spelling(resolved)); err == nil && filepath.IsLocal(rel) {
		return fmt.Sprintf("npm cache %s sits inside the home; the cache must be outside it", cache)
	}
	return ""
}

// listing digests files by name, mode and content.
type listing map[string][2]string

// walk adds every file below root under its path from base. A link is read by link, which may be nil.
func (l listing) walk(base, root, what, odd string, link func(rel, p string) (string, error)) error {
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(base, p)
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
		case info.Mode()&fs.ModeSymlink != 0 && link != nil:
			target, err := link(rel, p)
			if err != nil {
				return err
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
			return kit.Refusedf(odd, rel)
		}
		l[rel] = [2]string{mode, kit.Sha256Hex(content)}
		return nil
	})
	var de *kit.DeskError
	if err != nil && !errors.As(err, &de) {
		return kit.Unverifiable("cannot digest "+what, err)
	}
	return err
}

func (l listing) digest() string {
	h := sha256.New()
	for _, name := range kit.SortedKeys(l) {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00", name, l[name][0], l[name][1])
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func npmCacheDigest(cache string) (string, error) {
	l := listing{}
	err := l.walk(cache, cache, "npm cache "+cache, "npm cache path %s is not a regular file", nil)
	return l.digest(), err
}

// digest is of the staged directories as they are now. Their links must stay inside them.
func (s NpmStaging) digest(home string) (string, error) {
	l := listing{}
	for _, dir := range s.dirs() {
		root := filepath.Join(home, filepath.FromSlash(dir))
		if info, err := os.Lstat(root); err != nil || !info.IsDir() {
			return "", kit.Refused("npm staging directory " + dir + " is missing or not a directory")
		}
		real, err := filepath.EvalSymlinks(root)
		if err != nil {
			return "", kit.Unverifiable("cannot resolve npm staging directory "+dir, err)
		}
		link := func(rel, p string) (string, error) {
			target, err := os.Readlink(p)
			if err != nil {
				return "", err
			}
			refuse := func(why string) (string, error) { return "", kit.Refused("npm staging symlink " + rel + " " + why) }
			if filepath.IsAbs(target) {
				return refuse("has an absolute target")
			}
			if in, err := filepath.Rel(root, filepath.Join(filepath.Dir(p), target)); err != nil || !filepath.IsLocal(in) {
				return refuse("leaves its staged directory " + dir)
			}
			resolved, err := filepath.EvalSymlinks(p)
			if err != nil {
				return refuse("does not resolve to an existing path")
			}
			if in, err := filepath.Rel(real, resolved); err != nil || !filepath.IsLocal(in) {
				return refuse("resolves outside its staged directory " + dir)
			}
			return target, nil
		}
		if err := l.walk(home, root, "npm staging directory "+dir, "npm staging path %s is neither a regular file nor a symlink", link); err != nil {
			return "", err
		}
	}
	return l.digest(), nil
}

var stagedDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// check refuses a home whose staged packages are not those that were recorded.
func (s NpmStaging) check(home, source string) error {
	tree, err := readTree(home, source)
	if err != nil {
		return err
	}
	if !stagedDigest.MatchString(s.Digest) || s.Lock == "" {
		return kit.Refused("invalid npm staging record")
	}
	if !stagedDigest.MatchString(s.Cache) {
		return kit.Refused("npm staging record carries no npm cache digest; re-admit a new run and stage it again")
	}
	if p := npmPackageProblem(s.Package, tree, s.Built); p != "" {
		return kit.Refused(p)
	}
	if npmBlob(tree, s.Package, "package-lock.json") != s.Lock {
		return kit.Refused("npm staging record names a different package-lock.json than the attested source")
	}
	got, err := s.digest(home)
	if err != nil {
		return err
	}
	if got != s.Digest {
		return kit.Refusedf("npm staging changed since it was staged (staged %s, now %s); no Verify rows or Evidence admitted", s.Digest, got)
	}
	return nil
}

// attestedFile reads a file of the package, and refuses one that is not the blob the commit has.
func attestedFile(home, pkg, file, want string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(pkg), file))
	if err != nil {
		return nil, kit.Unverifiable("cannot read the package's "+file, err)
	}
	if newHash := hashes[map[int]string{40: "sha1", 64: "sha256"}[len(want)]]; newHash == nil || blobID(newHash, b) != want {
		return nil, kit.Refused("the package's " + file + " is not the attested blob " + want)
	}
	return b, nil
}

var toolVersion = regexp.MustCompile(`^([0-9]+)\.[0-9]+\.[0-9]+$`)

// npmTool refuses a program that is older than npm staging was made for.
func npmTool(env []string, dir, tool, prefix, name, article string, floor int) error {
	cmd := exec.Command(tool, "--version")
	cmd.Env, cmd.Dir = env, dir
	out, err := cmd.Output()
	if err != nil {
		return kit.Refused("cannot run " + tool + " --version for npm staging: " + err.Error())
	}
	version := strings.TrimSpace(string(out))
	bare, ok := strings.CutPrefix(version, prefix)
	m := toolVersion.FindStringSubmatch(bare)
	if !ok || m == nil {
		return kit.Refusedf("%s --version printed %q, not %s version", tool, version, article)
	}
	if major, _ := strconv.Atoi(m[1]); major < floor {
		return kit.Refusedf("npm staging needs %s %d or later; the %s on PATH is %s", name, floor, tool, version)
	}
	return nil
}

// npmInstall runs npm offline, with no scripts, in a home directory of its own.
func npmInstall(dir, pkg, cache string, lock []byte, build bool) error {
	scratch, err := os.MkdirTemp("", "npm-stage-")
	defer func() { _ = os.RemoveAll(scratch) }()
	home, tmp, logs := filepath.Join(scratch, "home"), filepath.Join(scratch, "tmp"), filepath.Join(scratch, "logs")
	for _, d := range []string{home, tmp} {
		if err == nil {
			err = os.Mkdir(d, 0o700)
		}
	}
	if err != nil {
		return kit.Unverifiable("cannot make the npm staging step's own HOME and TMPDIR", err)
	}
	env := npmEnv(home, tmp)
	if err := npmTool(env, "", "node", "v", "Node", "a Node", 22); err != nil {
		return err
	}
	if err := npmTool(env, tmp, "npm", "", "npm", "an npm", 10); err != nil {
		return err
	}
	switch _, err := os.Lstat(filepath.Join(dir, "npm-shrinkwrap.json")); {
	case err == nil:
		return kit.Refused("npm staging package " + pkg + " has an npm-shrinkwrap.json, which npm ci reads in place of package-lock.json; " +
			"npm staging screens only package-lock.json")
	case !errors.Is(err, fs.ErrNotExist):
		return kit.Unverifiable("cannot check npm staging package "+pkg+" for an npm-shrinkwrap.json", err)
	}
	npm := func(args ...string) error {
		cmd := exec.Command("npm", append(args, "--logs-dir", logs)...)
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, os.Stderr, os.Stderr
		return kit.RunProcess(cmd)
	}
	if err := npm("ci", "--prefix", dir, "--offline", "--ignore-scripts", "--no-audit", "--no-fund", "--cache", cache); err != nil {
		return kit.Unverifiable("npm ci --offline could not stage the package's dependencies from the cache", err)
	}
	if p := npmInstalledProblem(dir, lock); p != "" {
		return kit.Refused(p)
	}
	if build {
		if err := npm("run", "build", "--prefix", dir, "--offline", "--ignore-scripts"); err != nil {
			return kit.Unverifiable("the package's build script failed during npm staging", err)
		}
	}
	return nil
}

// StageNpm installs the locked packages of one package directory into the home, and records them.
func StageNpm(root, brief, pkg, cache string, build bool) (Receipt, error) {
	r, err := load(root)
	if err == nil {
		err = r.stageNpm(root, brief, filepath.ToSlash(pkg), cache, build)
	}
	return r.Receipt, err
}

func (r *record) stageNpm(root, brief, pkg, cache string, build bool) error {
	if r.Binding.Version != 1 {
		return kit.Refused("npm staging is admitted for a same-repository verifier run only")
	}
	if r.NpmStaging != nil {
		return kit.Refused("verifier run already has an npm staging record; re-admit a new run")
	}
	if err := r.check(root, or(brief, r.Binding.Brief)); err != nil {
		return err
	}
	_, home, err := locate(root)
	if err != nil {
		return err
	}
	tree, err := readTree(home, r.Binding.Source)
	if err != nil {
		return err
	}
	if p := npmPackageProblem(pkg, tree, build); p != "" {
		return kit.Refused(p)
	}
	if p := npmCacheProblem(home, cache); p != "" {
		return kit.Refused(p)
	}
	s := NpmStaging{Package: pkg, Lock: npmBlob(tree, pkg, "package-lock.json"), Built: build}
	lock, err := attestedFile(home, pkg, "package-lock.json", s.Lock)
	if err != nil {
		return err
	}
	if p := npmLockProblem(lock); p != "" {
		return kit.Refused(p)
	}
	manifest, err := attestedFile(home, pkg, "package.json", npmBlob(tree, pkg, "package.json"))
	if err != nil {
		return err
	}
	if p := npmManifestProblem(manifest); p != "" {
		return kit.Refused(p)
	}
	if err := npmParentCheck(home, pkg); err != nil {
		return err
	}
	if s.Cache, err = npmCacheDigest(cache); err != nil {
		return err
	}
	if err := npmInstall(filepath.Join(home, filepath.FromSlash(pkg)), pkg, cache, lock, build); err != nil {
		return err
	}
	after, err := npmCacheDigest(cache)
	if err != nil {
		return err
	}
	if after != s.Cache {
		return kit.Refusedf("npm cache changed during staging (%s before npm ran, %s after); nothing staged is admitted", s.Cache, after)
	}
	if s.Digest, err = s.digest(home); err != nil {
		return err
	}
	c, err := parseConversion(r.Binding.Checkout)
	if err != nil {
		return err
	}
	if err := closure(home, r.Binding.Source, c, []string{r.Binding.Brief}, s.dirs()); err != nil {
		return err
	}
	r.NpmStaging = &s
	return r.save(root)
}
