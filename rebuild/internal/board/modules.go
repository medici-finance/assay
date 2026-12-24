package board

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The image a container run uses has a cache of Go modules baked in. A row that stops because the tree needs a module
// the cache lacks has said nothing about the tree.

const (
	bakedRootsFile = "/usr/local/share/verify-runner/go-module-roots.txt"
	missingShown   = 3
	rerunElsewhere = "Re-run in the verify-runner image of a release whose %s go.mod and go.sum match the verified tree, normally the first release that contains the verified commit"
)

type moduleVersion struct{ path, version string }

// missingModule is a version the tree's go.mod under root asks for, and the ones the cache holds instead.
type missingModule struct {
	root string
	moduleVersion
	held []string
}

type missingModules []missingModule

func moduleRoots(text string) (roots []string) {
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			roots = append(roots, filepath.ToSlash(filepath.Clean(line)))
		}
	}
	return roots
}

func moduleCache() string {
	if dir := os.Getenv("GOMODCACHE"); dir != "" {
		return dir
	}
	if path := os.Getenv("GOPATH"); path != "" {
		return filepath.Join(filepath.SplitList(path)[0], "pkg", "mod")
	}
	return ""
}

func missingFromImage(root string) (missing missingModules) {
	baked, err := os.ReadFile(bakedRootsFile)
	cache := moduleCache()
	if err != nil || cache == "" {
		return nil
	}
	seen := map[moduleVersion]bool{}
	for _, dir := range moduleRoots(string(baked)) {
		text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), "go.mod"))
		if err != nil {
			continue
		}
		for _, m := range requiredModules(string(text)) {
			if !seen[m] && !m.cached(cache) {
				seen[m] = true
				missing = append(missing, missingModule{dir, m, m.held(cache)})
			}
		}
	}
	return missing
}

func (m moduleVersion) downloads(cache string) string {
	return filepath.Join(cache, "cache", "download", filepath.FromSlash(bangCase(m.path)), "@v")
}

func (m moduleVersion) cached(cache string) bool {
	file := filepath.Join(m.downloads(cache), bangCase(m.version))
	return exists(file+".mod") && (exists(file+".zip") || exists(filepath.Join(cache, filepath.FromSlash(bangCase(m.path))+"@"+bangCase(m.version))))
}

func (m moduleVersion) held(cache string) (versions []string) {
	entries, _ := os.ReadDir(m.downloads(cache))
	for _, e := range entries {
		if v, ok := strings.CutSuffix(e.Name(), ".zip"); ok {
			versions = append(versions, bangRe.ReplaceAllStringFunc(v, func(s string) string { return strings.ToUpper(s[1:]) }))
		}
	}
	slices.SortFunc(versions, compareVersions)
	return versions
}

var (
	bangRe    = regexp.MustCompile(`![a-z]`)
	capitalRe = regexp.MustCompile(`[A-Z]`)
)

// bangCase writes a module path as the cache spells it: A as !a.
func bangCase(s string) string {
	return capitalRe.ReplaceAllStringFunc(s, func(c string) string { return "!" + strings.ToLower(c) })
}

// requiredModules are what a go.mod needs from the cache: its requirements, with its replacements applied.
func requiredModules(text string) (needs []moduleVersion) {
	var required []moduleVersion
	replaced := map[string]moduleVersion{}
	block := ""
	for line := range strings.SplitSeq(text, "\n") {
		line, _, _ = strings.Cut(line, "//")
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		kind := block
		switch {
		case block != "" && f[0] == ")":
			block = ""
			continue
		case block != "":
		case !in(f[0], "require", "replace"):
			continue
		case len(f) == 2 && f[1] == "(":
			block = f[0]
			continue
		default:
			kind, f = f[0], f[1:]
		}
		for i := range f {
			f[i] = strings.Trim(f[i], "\"`")
		}
		if kind == "require" {
			if len(f) >= 2 {
				required = append(required, moduleVersion{f[0], f[1]})
			}
			continue
		}
		if at := slices.Index(f, "=>"); (at == 1 || at == 2) && at+1 < len(f) {
			to := moduleVersion{path: f[at+1]}
			if at+2 < len(f) {
				to.version = f[at+2]
			}
			replaced[strings.Join(f[:at], "@")] = to
		}
	}
	for _, m := range required {
		to, ok := replaced[m.path+"@"+m.version]
		if !ok {
			to, ok = replaced[m.path]
		}
		if !ok {
			to = m
		}
		if to.version != "" {
			needs = append(needs, to)
		}
	}
	return needs
}

func compareVersions(a, b string) int {
	an, apre := splitVersion(a)
	bn, bpre := splitVersion(b)
	if c := slices.Compare(an[:], bn[:]); c != 0 {
		return c
	}
	if (apre == "") != (bpre == "") {
		return cmp.Compare(bpre, apre) // a release is later than its previews
	}
	return cmp.Compare(apre, bpre)
}

func splitVersion(v string) (n [3]int, pre string) {
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "+")
	v, pre, _ = strings.Cut(v, "-")
	for i, p := range strings.SplitN(v, ".", 3) {
		n[i], _ = strconv.Atoi(p)
	}
	return n, pre
}

func (ms missingModules) cause() string {
	var named []string
	verb := "predates"
	for i, m := range ms {
		if len(m.held) == 0 || slices.ContainsFunc(m.held, func(v string) bool { return compareVersions(v, m.version) >= 0 }) {
			verb = "does not match"
		}
		if i < missingShown {
			held := strings.Join(m.held, ",")
			if held == "" {
				held = "none"
			}
			named = append(named, m.path+" "+m.version+" vs "+held)
		}
	}
	if len(ms) > missingShown {
		named = append(named, fmt.Sprintf("and %d more", len(ms)-missingShown))
	}
	return "image module cache " + verb + " go.sum (" + strings.Join(named, "; ") + ")"
}

func (ms missingModules) rerun() string {
	var roots []string
	for _, m := range ms {
		if !in(m.root, roots...) {
			roots = append(roots, m.root)
		}
	}
	return fmt.Sprintf(rerunElsewhere, strings.Join(roots, " and "))
}

// stopped is why a row that failed gave no verdict, or "".
func (ms missingModules) stopped(res rowResult) string {
	if res.unrun || res.exit == 0 || len(ms) == 0 {
		return ""
	}
	var named missingModules
	for _, m := range ms {
		p, v := regexp.QuoteMeta(m.path), regexp.QuoteMeta(m.version)
		inCache := regexp.QuoteMeta("cache/download/"+bangCase(m.path)+"/@v/"+bangCase(m.version)) + `\.`
		if regexp.MustCompile(`(?:` + p + `@` + v + `|downloading ` + p + ` ` + v + `)(?:[^0-9A-Za-z.+-]|$)|` + inCache).Match(res.output) {
			named = append(named, m)
		}
	}
	switch {
	case len(named) > 0:
		return named.cause() + ": the row stopped on module resolution before its check ran. " + named.rerun()
	case len(res.output) == 0:
		return ms.cause() + ": the row's output was not captured, so a stop on module resolution could be neither confirmed nor excluded. " + ms.rerun()
	}
	return ""
}
