package outcome

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The keys of a receipt's inputs.
const (
	KeyTool     = "tool"
	KeyFile     = "file:"        // a file, or with a trailing slash a whole directory
	KeyBrief    = "brief:"       // a brief without its Evidence section
	KeyScope    = "scope:"       // which paths a declaration resolves to
	KeySource   = "repo-source:" // the commit another repository was read at
	KeyDeclared = "declared:"    // a path in a sibling repository that no commit is bound to
	Unbound     = "unbound"
)

// MaxPaths bounds one declared scope, maxWork the steps of resolving it.
const (
	MaxPaths = briefdoc.MaxScopePaths
	maxWork  = 32768
)

// Tree is the repository content a scope is resolved against.
type Tree interface {
	Kind(rel string) (string, error) // blob, tree, or "" when absent
	Read(rel string) ([]byte, error)
	List(rel string) ([]string, error) // every file below rel
}

// Scope is what a brief's declared paths resolve to.
type Scope struct {
	Files  []string
	Shapes map[string]string   // by input key, the digest of the paths and kinds a declaration names
	Dirs   map[string][]string // the files of each declared directory
}

func refusal(err error) error {
	if r, ok := err.(*briefdoc.Refusal); ok {
		return kit.Refused(r.Msg)
	}
	return err
}

// Declared lists the paths a brief declares, in this repository and in siblings of it.
func Declared(brief string) (local, siblings []string, err error) {
	paths, err := briefdoc.DeclaredFileLocations(brief)
	if err != nil {
		return nil, nil, refusal(err)
	}
	for _, p := range paths {
		if _, _, ok := briefdoc.SiblingDeclaration(p.Path); ok {
			siblings = append(siblings, p.Path)
		} else {
			local = append(local, p.Path)
		}
	}
	return local, siblings, nil
}

func isGlob(decl string) bool { return strings.ContainsAny(decl, "*?[") }

// ParseScopeKey reads the declaration out of a scope: key.
func ParseScopeKey(key string) (decl string, ok bool) {
	rest, found := strings.CutPrefix(key, KeyScope)
	decl, dir := strings.CutSuffix(rest, "/")
	if !found || dir && isGlob(decl) {
		return "", false
	}
	canonical, err := briefdoc.ExpandDeclaration(decl)
	return decl, err == nil && slices.Equal(canonical, []string{decl})
}

// DirDigest digests a directory by the names and digests of its files.
func DirDigest(files []string, digest func(string) (string, error)) (string, error) {
	var terms []string
	for _, f := range slices.Sorted(slices.Values(files)) {
		d, err := digest(f)
		if err != nil {
			return "", err
		}
		terms = append(terms, f+"\x00"+d)
	}
	return kit.Sha256Hex([]byte(strings.Join(terms, "\x00"))), nil
}

type resolver struct {
	Scope
	tree  Tree
	files map[string]bool
	work  int
}

func (r *resolver) spend(n int) error {
	if n > maxWork-r.work {
		return kit.Refused("refused: declared scope exceeds resolution work limit")
	}
	r.work += n
	return nil
}

// Resolve finds what the declarations name in tree.
func Resolve(declarations []string, tree Tree) (Scope, error) {
	r := resolver{Scope: Scope{Shapes: map[string]string{}, Dirs: map[string][]string{}}, tree: tree, files: map[string]bool{}}
	for _, decl := range declarations {
		if err := r.declaration(decl); err != nil {
			return r.Scope, err
		}
	}
	r.Files = kit.SortedKeys(r.files)
	return r.Scope, nil
}

func (r *resolver) declaration(decl string) error {
	if err := r.spend(1); err != nil {
		return err
	}
	canonical, err := briefdoc.ExpandDeclaration(decl)
	if err != nil {
		return refusal(err)
	}
	if !slices.Equal(canonical, []string{decl}) {
		return kit.Refused("refused: noncanonical input scope declaration")
	}
	if _, _, ok := briefdoc.SiblingDeclaration(decl); ok {
		return kit.Refusedf("refused: Context files: path %q names a sibling repository; it never resolves against this tree", decl)
	}
	paths := []string{decl}
	if isGlob(decl) {
		if paths, err = r.glob(decl); err != nil {
			return err
		}
	}
	key, shape := KeyScope+decl, []string(nil)
	for _, p := range paths {
		kind, err := r.path(p, &shape)
		if err != nil {
			return err
		}
		if kind == "tree" && !isGlob(decl) {
			key += "/"
		}
	}
	slices.Sort(shape)
	r.Shapes[key] = kit.Sha256Hex([]byte(strings.Join(shape, "\x00")))
	return nil
}

func (r *resolver) glob(decl string) ([]string, error) {
	all, err := r.tree.List(path.Dir(decl[:strings.IndexAny(decl, "*?[")] + "x"))
	if err != nil {
		return nil, kit.Unverifiable("cannot list declared glob "+decl, err)
	}
	if len(all) > MaxPaths {
		return nil, kit.Refused("refused: declared glob exceeds file limit")
	}
	if err := r.spend(len(all)); err != nil {
		return nil, err
	}
	pattern := decl
	if dir, recursive := strings.CutSuffix(decl, "/**"); recursive {
		pattern = dir + "/*"
	}
	candidates := map[string]bool{}
	for _, f := range all {
		for p := f; p != "." && p != "/"; p = path.Dir(p) {
			if err := r.spend(1); err != nil {
				return nil, err
			}
			candidates[p] = true
		}
	}
	var paths []string
	for _, p := range kit.SortedKeys(candidates) {
		if err := r.spend(1); err != nil {
			return nil, err
		}
		if matched, _ := path.Match(pattern, p); matched {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func (r *resolver) path(p string, shape *[]string) (kind string, err error) {
	if err := r.spend(1); err != nil {
		return "", err
	}
	if kind, err = r.tree.Kind(p); err != nil {
		return "", kit.Unverifiable("cannot resolve declared input "+p, err)
	}
	*shape = append(*shape, kind+":"+p)
	switch kind {
	case "":
	case "blob":
		r.files[p] = true
	case "tree":
		members, err := r.tree.List(p)
		if err != nil {
			return "", kit.Unverifiable("cannot list declared directory "+p, err)
		}
		if len(members) > MaxPaths {
			return "", kit.Refused("refused: declared directory exceeds file limit")
		}
		if err := r.spend(len(members)); err != nil {
			return "", err
		}
		slices.Sort(members)
		for _, f := range members {
			if !briefdoc.CanonicalRepoPath(f) || !strings.HasPrefix(f, p+"/") {
				return "", kit.Unverifiable("invalid declared directory member", nil)
			}
			r.files[f] = true
			*shape = append(*shape, "blob:"+f)
		}
		r.Dirs[p] = members
	default:
		return "", kit.Refused("refused: unsupported declared input kind " + kind + " for " + p)
	}
	if len(r.files) > MaxPaths {
		return "", kit.Refused("refused: declared input scope exceeds file limit")
	}
	return kind, nil
}

func repoName(repo string) string { _, name, _ := strings.Cut(repo, "/"); return name }

// NamesRepo reports whether a sibling declaration is about repo.
func NamesRepo(decl, repo string) bool {
	sibling, _, ok := briefdoc.SiblingDeclaration(decl)
	return ok && repoName(repo) != "" && strings.EqualFold(sibling, repoName(repo))
}

// CheckSiblings refuses inputs that leave a declared sibling path out. A run over several repositories binds each to
// one commit; a run over one marks it unbound.
func CheckSiblings(siblings []string, inputs map[string]string) error {
	crossRepo := false
	for k := range inputs {
		crossRepo = crossRepo || strings.HasPrefix(k, KeySource)
	}
	for _, k := range kit.SortedKeys(inputs) {
		decl, marker := strings.CutPrefix(k, KeyDeclared)
		if marker && (crossRepo || inputs[k] != Unbound || !slices.Contains(siblings, decl)) {
			return kit.Refusedf("refused: input %q is not an unbound sibling declaration of a single-repository run", k)
		}
	}
	for _, decl := range siblings {
		bound := 0
		for k, v := range inputs {
			if repo, source := strings.CutPrefix(k, KeySource); source && strings.TrimSpace(v) != "" && NamesRepo(decl, repo) {
				bound++
			}
		}
		name, _, _ := briefdoc.SiblingDeclaration(decl)
		if bound != 1 && (name == "" || crossRepo || inputs[KeyDeclared+decl] != Unbound) {
			return kit.Refused(fmt.Sprintf("refused: Context files: path %q names a sibling repository this run's cross-repository source does not bind", decl))
		}
	}
	return nil
}

// Uncovered lists the files of the scope that inputs has no digest for, not even through a declared directory.
func (s Scope) Uncovered(inputs map[string]string) []string {
	covered := map[string]bool{}
	for dir, files := range s.Dirs {
		for _, f := range files {
			covered[f] = covered[f] || has(inputs, KeyFile+dir+"/")
		}
	}
	return slices.DeleteFunc(slices.Clone(s.Files), func(f string) bool { return covered[f] || has(inputs, KeyFile+f) })
}

func has(m map[string]string, key string) bool {
	_, ok := m[key]
	return ok
}
