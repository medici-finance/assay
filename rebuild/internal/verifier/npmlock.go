package verifier

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The screens below admit a lock only when npm can install nothing from it but registry tarballs with a sha512, and
// can read nothing in it that the screen did not.

type object = map[string]json.RawMessage

var (
	npmSpecMaps     = []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies"}
	npmUnread       = []string{"workspaces", "packageExtensions"}
	npmManifestKeys = slices.Concat([]string{"overrides"}, npmUnread, npmSpecMaps)
	npmLockKeys     = []string{"lockfileVersion", "packages"}
	npmSourceKeys   = []string{"resolved", "integrity", "link"}
	npmEntryKeys    = slices.Concat(npmSourceKeys, []string{"inBundle", "hasShrinkwrap"}, npmManifestKeys)
)

const npmNamePattern = `(@[A-Za-z0-9~-][A-Za-z0-9._~-]*/)?[A-Za-z0-9~-][A-Za-z0-9._~-]*`

var (
	npmName     = regexp.MustCompile(`^` + npmNamePattern + `$`)
	npmFileName = regexp.MustCompile(`(?i)\.(?:tgz|tar.gz|tar)$`)
	npmLockPath = regexp.MustCompile(`^node_modules/` + npmNamePattern + `(/node_modules/` + npmNamePattern + `)*$`)
	npmRange    = regexp.MustCompile(`^(?:[0-9A-Za-z*](?:\.[0-9xX*])*|[+^~<>=| -])*$`)
	npmHost     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	npmSha512   = regexp.MustCompile(`^sha512-[A-Za-z0-9+/]{86}==$`)
	npmGitHosts = []string{"github.com", "gitlab.com", "bitbucket.org", "sr.ht"}
)

func plainNpmName(name string) bool {
	return npmName.MatchString(name) && !npmFileName.MatchString(name)
}

func npmNameProblem(what, name string) string {
	if plainNpmName(name) {
		return ""
	}
	return fmt.Sprintf("%s has the key %q, which is not a plain package name", what, name)
}

func npmSpecProblem(what, name, spec string) string {
	rng := spec
	if rest, ok := strings.CutPrefix(spec, "npm:"); ok {
		alias := rest
		rng = ""
		if i := strings.LastIndex(rest, "@"); i > 0 {
			alias, rng = rest[:i], rest[i+1:]
		}
		if !plainNpmName(alias) {
			rng = "/"
		}
	}
	if npmRange.MatchString(rng) {
		return ""
	}
	return fmt.Sprintf("%s gives %q the spec %q, which is not a registry version range or tag in a spelling the screen accepts, "+
		"or an npm: alias of one; npm could resolve it outside the lock", what, name, spec)
}

func npmSpec(raw json.RawMessage) (spec string, ok bool) {
	v := bytes.TrimSpace(raw)
	ok = len(v) > 0 && v[0] == '"' && json.Unmarshal(v, &spec) == nil
	return spec, ok
}

func given(raw json.RawMessage) ([]byte, bool) {
	v := bytes.TrimSpace(raw)
	return v, len(v) > 0 && string(v) != "null"
}

func npmSpecMapsProblem(what string, obj object) string {
	for _, key := range npmUnread {
		if _, set := given(obj[key]); set {
			return fmt.Sprintf("%s sets %q, whose dependencies the screen does not read", what, key)
		}
	}
	for _, key := range npmSpecMaps {
		where := what + " " + key
		m, p := npmMembers(where, obj[key])
		if p != "" {
			return p
		}
		for _, name := range kit.SortedKeys(m) {
			if p := npmNameProblem(where, name); p != "" {
				return p
			}
			spec, ok := npmSpec(m[name])
			if !ok {
				return fmt.Sprintf("%s gives %q a spec that is not a string", where, name)
			}
			if p := npmSpecProblem(where, name, spec); p != "" {
				return p
			}
		}
	}
	return npmOverridesProblem(what+" overrides", obj["overrides"])
}

func npmOverridesProblem(what string, raw json.RawMessage) string {
	m, p := npmMembers(what, raw)
	if p != "" {
		return p
	}
	for _, sel := range kit.SortedKeys(m) {
		if sel != "." {
			// A selector is a name, with a range after a second "@".
			at := strings.Index(sel[min(1, len(sel)):], "@") + 1
			name, own := sel, ""
			if at > 0 {
				name, own = sel[:at], sel[at+1:]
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
		spec, ok := npmSpec(v)
		if !ok {
			return fmt.Sprintf("%s gives %q a spec that is not a string", what, sel)
		}
		if ref, ok := strings.CutPrefix(spec, "$"); ok && plainNpmName(ref) {
			continue
		}
		if p := npmSpecProblem(what, sel, spec); p != "" {
			return p
		}
	}
	return ""
}

// npmMembers reads an object that may be missing.
func npmMembers(what string, raw json.RawMessage) (object, string) {
	v, set := given(raw)
	if !set {
		return nil, ""
	}
	if v[0] != '{' {
		return nil, what + " is not an object"
	}
	return npmObject(v, what, nil)
}

// npmObject reads an object that has no key twice, and none that is a screened key in another letter case.
// It is nil for a JSON null.
func npmObject(raw []byte, what string, screened []string) (object, string) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	invalid := func(err error) (object, string) { return nil, what + " is not valid JSON: " + err.Error() }
	tok, err := dec.Token()
	if err != nil {
		return invalid(err)
	}
	if tok == nil {
		return nil, ""
	}
	if tok != json.Delim('{') {
		return nil, what + " is not a JSON object"
	}
	m := object{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return invalid(err)
		}
		k, _ := key.(string)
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
			return invalid(err)
		}
		m[k] = v
	}
	return m, ""
}

// npmDocument reads a file that must hold one object.
func npmDocument(b []byte, what string, screened []string) (object, string) {
	if !utf8.Valid(b) || !json.Valid(b) {
		return nil, what + " is not valid JSON (or not valid UTF-8)"
	}
	return npmRequired(b, what, screened)
}

func npmRequired(b []byte, what string, screened []string) (object, string) {
	obj, p := npmObject(b, what, screened)
	if p == "" && obj == nil {
		p = what + " is not a JSON object"
	}
	return obj, p
}

func npmMember(obj object, key, what, kind string, v any) string {
	if raw, ok := obj[key]; ok && json.Unmarshal(raw, v) != nil {
		return fmt.Sprintf("%s has a %q that is not a %s", what, key, kind)
	}
	return ""
}

// npmSource is where a lock entry gets its package from.
type npmSource struct {
	resolved, integrity string
	link                bool
}

func readNpmSource(obj object, what string) (s npmSource, p string) {
	if p = npmMember(obj, "resolved", what, "string", &s.resolved); p == "" {
		p = npmMember(obj, "integrity", what, "string", &s.integrity)
	}
	if p == "" {
		p = npmMember(obj, "link", what, "boolean", &s.link)
	}
	return s, p
}

func npmEntryProblem(name string, raw json.RawMessage) string {
	what := "package-lock.json entry " + strconv.Quote(name)
	obj, p := npmRequired(raw, what, npmEntryKeys)
	if p != "" {
		return p
	}
	s, p := readNpmSource(obj, what)
	if p != "" {
		return p
	}
	shrinkwrap := false
	if p := npmMember(obj, "hasShrinkwrap", what, "boolean", &shrinkwrap); p != "" {
		return p
	}
	if name != "" {
		delete(obj, "workspaces") // npm reads it only at the root
	}
	if p := npmSpecMapsProblem(what, obj); p != "" || name == "" {
		return p
	}
	what = "package-lock.json entry " + name
	if s.link {
		return what + " is a link to a local directory; npm staging installs only registry tarballs"
	}
	if p := npmTarballProblem(what, s.resolved); p != "" {
		return p
	}
	if !npmSha512.MatchString(s.integrity) {
		return what + " has no sha512 integrity, so its cached tarball would be installed unchecked"
	}
	if shrinkwrap {
		return what + " sets hasShrinkwrap; npm would install the entries its own shrinkwrap lists, which the lock screen never sees"
	}
	return ""
}

func npmTarballProblem(what, resolved string) string {
	say := func(why string) string { return fmt.Sprintf("%s resolves to %q, %s", what, resolved, why) }
	notTarball := say("not an https tarball; npm staging installs only registry tarballs")
	rest, ok := strings.CutPrefix(resolved, "https://")
	host := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		host = rest[:i]
	}
	if !ok || strings.Contains(host, "@") {
		return notTarball
	}
	if !npmHost.MatchString(host) || strings.HasPrefix(host, "xn--") || strings.Contains(host, ".xn--") {
		return say("whose host is not a plain lowercase ASCII host name; npm staging installs only registry tarballs")
	}
	if strings.ContainsFunc(resolved, func(r rune) bool { return r <= ' ' || r > '~' || r == '\\' }) {
		return notTarball
	}
	u, err := url.Parse(resolved)
	if err != nil || u.Host != host || u.User != nil || strings.Contains(resolved, "#") || !strings.HasSuffix(u.Path, ".tgz") {
		return notTarball
	}
	for _, g := range npmGitHosts {
		if host == g || strings.HasSuffix(host, "."+g) {
			return say("a hosted git address npm would fetch with git; npm staging installs only registry tarballs")
		}
	}
	return ""
}

const attestedLock = "the attested package-lock.json"

func npmLockProblem(lock []byte) string {
	doc, p := npmDocument(lock, attestedLock, npmLockKeys)
	if p != "" {
		return p
	}
	version := 0
	if p := npmMember(doc, "lockfileVersion", attestedLock, "whole number", &version); p != "" {
		return p
	}
	if version != 2 && version != 3 {
		return fmt.Sprintf("%s is lockfileVersion %d; npm staging needs version 2 or 3", attestedLock, version)
	}
	const unseen = attestedLock + " has no packages map, so the lock screen cannot see what npm would install"
	raw, ok := doc["packages"]
	if !ok {
		return unseen
	}
	entries, p := npmObject(raw, attestedLock+" packages map", nil)
	if p != "" {
		return p
	}
	if entries == nil {
		return unseen
	}
	if _, ok := entries[""]; !ok {
		return attestedLock + " packages map has no root entry, so it is not a lock npm wrote and is not screened"
	}
	for _, name := range kit.SortedKeys(entries) {
		if name != "" && !npmLockPath.MatchString(name) {
			return "package-lock.json entry " + strconv.Quote(name) +
				" is not a node_modules path; npm staging installs only registry packages under node_modules"
		}
		if p := npmEntryProblem(name, entries[name]); p != "" {
			return p
		}
	}
	return ""
}

func npmManifestProblem(manifest []byte) string {
	const what = "the attested package.json"
	obj, p := npmDocument(manifest, what, npmManifestKeys)
	if p != "" {
		return p
	}
	return npmSpecMapsProblem(what, obj)
}

// npmParentCheck refuses a package that npm would take for a part of a larger project.
func npmParentCheck(home, pkg string) error {
	for dir := pkg; dir != "."; {
		dir = path.Dir(dir)
		name := path.Join(dir, "package.json")
		b, err := os.ReadFile(filepath.Join(home, filepath.FromSlash(name)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return kit.Unverifiable("cannot read "+name+", above npm staging package "+pkg, err)
		}
		obj, p := npmDocument(b, name+", above npm staging package "+pkg+",", []string{"workspaces"})
		if _, ok := obj["workspaces"]; ok && p == "" {
			p = name + " sets workspaces above npm staging package " + pkg + "; npm staging stages only a package that is its own npm project"
		}
		if p != "" {
			return kit.Refused(p)
		}
	}
	return nil
}

// npmInstalledProblem compares npm's own record of what it installed with the lock.
func npmInstalledProblem(dir string, lock []byte) string {
	const noRecord = "npm ci left no record of the tree it installed (node_modules/.package-lock.json), " +
		"so the installed tree cannot be checked against the attested lock"
	p := filepath.Join(dir, "node_modules", ".package-lock.json")
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
		return noRecord
	}
	b, err := os.ReadFile(p)
	if err != nil || !utf8.Valid(b) || !json.Valid(b) {
		return noRecord
	}
	installed, msg := npmPackages(b, "npm's record of the installed tree")
	if msg != "" {
		return msg
	}
	locked, msg := npmPackages(lock, attestedLock)
	if msg != "" {
		return msg
	}
	read := func(what string, raw json.RawMessage) (npmSource, string) {
		obj, p := npmRequired(raw, what, npmSourceKeys)
		if p != "" {
			return npmSource{}, p
		}
		return readNpmSource(obj, what)
	}
	for _, name := range kit.SortedKeys(installed) {
		if name == "" {
			continue
		}
		got, msg := read("npm's record of "+strconv.Quote(name), installed[name])
		if msg != "" {
			return msg
		}
		raw, ok := locked[name]
		if !ok {
			return fmt.Sprintf("npm installed %q, which the attested lock does not bind (it has no such entry)", name)
		}
		want, msg := read("package-lock.json entry "+strconv.Quote(name), raw)
		if msg != "" {
			return msg
		}
		if got.link || got.resolved != want.resolved || got.integrity != want.integrity {
			return fmt.Sprintf("npm installed %q from %q (%q), which the attested lock does not bind (it locks %q, %q)",
				name, got.resolved, got.integrity, want.resolved, want.integrity)
		}
	}
	return ""
}

func npmPackages(doc []byte, what string) (object, string) {
	top, p := npmRequired(doc, what, npmLockKeys)
	if p != "" {
		return nil, p
	}
	entries, p := npmObject(top["packages"], what+" packages map", nil)
	if p == "" && entries == nil {
		p = what + " has no packages map"
	}
	return entries, p
}
