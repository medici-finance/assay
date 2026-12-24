package verifier

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// CheckoutsEnv lists checkouts besides the board roots, as <owner>/<repo>=<path>,...
const CheckoutsEnv = "DESK_CHECKOUTS"

func allowedFold(repo string) bool {
	return kit.IsAllowedRepo(repo) || slices.ContainsFunc(kit.AllowedRepos(), func(a string) bool { return strings.EqualFold(a, repo) })
}

// Checkout finds the local checkout of a repository: a board root, a listed checkout, or a sibling directory of near.
func Checkout(repo, near string) (string, error) {
	repo = strings.TrimSpace(repo)
	if !kit.ValidRepoSlug(repo) {
		return "", kit.Refused("refused: " + repo + " is not an owner/name slug")
	}
	if !allowedFold(repo) {
		return "", kit.Refused("refused: " + repo + " is outside the configured repository set")
	}
	same := func(r kit.Root) bool { return strings.EqualFold(r.Repo, repo) }
	roots, err := kit.Roots()
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(roots, same); i >= 0 {
		source := kit.EnvRoots
		if strings.TrimSpace(os.Getenv(kit.EnvRoots)) == "" {
			source = "compiled roots"
		}
		return proven(repo, roots[i].Path, source)
	}
	extra, err := listedCheckouts()
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(extra, same); i >= 0 {
		return proven(repo, extra[i].Path, CheckoutsEnv)
	}
	if abs, err := filepath.Abs(near); err == nil && strings.TrimSpace(near) != "" {
		sib := filepath.Join(filepath.Dir(abs), nameOf(repo))
		if info, err := os.Stat(sib); err == nil && info.IsDir() && sib != abs {
			return proven(repo, sib, "sibling checkout")
		}
	}
	return "", kit.Unverifiable("no local checkout is configured for "+repo+
		" (set "+CheckoutsEnv+" or "+kit.EnvRoots+" to <owner>/<repo>=<path>)", nil)
}

func proven(repo, path, source string) (string, error) {
	what := "the " + source + " checkout for " + repo
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", kit.Unverifiable(what+" is not a readable directory", err)
	}
	at, err := origin(path)
	if err != nil {
		return "", kit.Unverifiable("cannot read the origin of "+what, err)
	}
	if !strings.EqualFold(at, repo) {
		return "", kit.Refused("refused: " + what + " has the wrong origin (" + at + ")")
	}
	return path, nil
}

func listedCheckouts() (out []kit.Root, err error) {
	refuse := func(why string) ([]kit.Root, error) { return nil, kit.Refused("refused: " + CheckoutsEnv + " " + why) }
	for spec := range strings.SplitSeq(os.Getenv(CheckoutsEnv), ",") {
		if spec = strings.TrimSpace(spec); spec == "" {
			continue
		}
		repo, path, _ := strings.Cut(spec, "=")
		repo, path = strings.TrimSpace(repo), strings.TrimSpace(path)
		switch {
		case repo == "" || path == "":
			return refuse("entry " + spec + " is not <owner>/<repo>=<path>")
		case !allowedFold(repo):
			return refuse("names repo " + repo + " which is outside the fixed set — the repo set cannot be widened by env")
		case slices.ContainsFunc(out, func(r kit.Root) bool { return strings.EqualFold(r.Repo, repo) }):
			return refuse("names repo " + repo + " twice")
		}
		out = append(out, kit.Root{Repo: repo, Path: path})
	}
	return out, nil
}

// clean gives the commit of a checkout that holds exactly that commit.
func clean(root string) (commit string, err error) {
	if commit, err = git(root, "rev-parse", "HEAD"); err != nil {
		return "", err
	}
	if err = ownWorkTree(root); err == nil {
		err = CheckSourceTree(root, commit)
	}
	return commit, err
}

func checkIdentity(home, repo string) error {
	at, err := origin(home)
	if err != nil {
		return kit.Unverifiable("cannot establish verifier repository identity", err)
	}
	if !strings.EqualFold(at, repo) || !kit.IsAllowedRepo(repo) {
		return kit.Refused("verifier repository identity differs from its binding")
	}
	return nil
}

// Inputs reads what a receipt's inputs are now in the checkout at Root.
type Inputs struct{ Root, ToolVersion string }

func (in Inputs) Revision(key string) (string, bool) {
	kind, rest, _ := strings.Cut(key, ":")
	switch kind += ":"; {
	case key == outcome.KeyTool:
		return in.ToolVersion, strings.TrimSpace(in.ToolVersion) != ""
	case kind == outcome.KeySource:
		root, err := Checkout(rest, in.Root)
		if err == nil {
			_, root, err = locate(root)
		}
		if err != nil || checkIdentity(root, rest) != nil {
			return "", false
		}
		commit, err := clean(root)
		return commit, err == nil
	case kind == outcome.KeyFile && strings.HasSuffix(rest, "/"):
		return in.dir(strings.TrimSuffix(rest, "/"))
	case kind == outcome.KeyFile:
		return in.file(rest)
	case kind == outcome.KeyBrief:
		raw, err := in.content(rest, false)
		return outcome.BriefDigest(raw), err == nil && outcome.IsBriefPath(rest)
	case kind == outcome.KeyScope:
		decl, ok := outcome.ParseScopeKey(key)
		if !ok {
			return "", false
		}
		scope, err := outcome.Resolve([]string{decl}, tree(in.Root))
		for _, digest := range scope.Shapes {
			return digest, err == nil
		}
	}
	return "", false
}

func (in Inputs) dir(dir string) (string, bool) {
	t := tree(in.Root)
	if kind, err := t.Kind(dir); !briefdoc.CanonicalRepoPath(dir) || err != nil || kind != "tree" {
		return "", false
	}
	files, err := t.List(dir)
	if err != nil {
		return "", false
	}
	digest, err := outcome.DirDigest(files, func(f string) (string, error) {
		if d, ok := in.file(f); ok && briefdoc.CanonicalRepoPath(f) && strings.HasPrefix(f, dir+"/") {
			return d, nil
		}
		return "", errors.New("unreadable directory member")
	})
	return digest, err == nil
}

func (in Inputs) file(rel string) (string, bool) {
	raw, err := in.content(rel, true)
	return kit.Sha256Hex(raw), err == nil
}

// content reads a file, or where a link leads.
func (in Inputs) content(rel string, links bool) ([]byte, error) {
	full, err := tree(in.Root).path(rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return os.ReadFile(full)
	}
	if !links {
		return nil, errors.New("a link")
	}
	to, err := os.Readlink(full)
	return []byte(to), err
}

var scopeDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// CheckScope fails when the receipt does not cover everything its brief declares now.
func (in Inputs) CheckScope(r outcome.Receipt) error {
	stream, number, err := outcome.SplitBrief(r.Brief)
	if err != nil {
		return errors.New("cannot identify the brief for scope completeness")
	}
	brief := ""
	for k := range r.Inputs {
		if strings.HasPrefix(k, "file:docs/streams/"+stream+"/brief-"+number+"-") && strings.HasSuffix(k, ".md") {
			if brief != "" {
				return errors.New("ambiguous brief input scope")
			}
			brief = strings.TrimPrefix(k, outcome.KeyFile)
		}
	}
	if brief == "" {
		return errors.New("missing brief input for scope completeness")
	}
	full, err := tree(in.Root).path(brief)
	if err != nil {
		return err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("brief scope is not a plain file")
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return err
	}
	local, siblings, err := outcome.Declared(string(raw))
	if err != nil {
		return err
	}
	for _, k := range kit.SortedKeys(r.Inputs) {
		if strings.HasPrefix(k, outcome.KeyScope) && !scopeDigest.MatchString(r.Inputs[k]) {
			return fmt.Errorf("%s value is not a scope digest", k)
		}
		if strings.HasPrefix(k, outcome.KeyFile) && strings.HasSuffix(k, "/") && !scopeDigest.MatchString(r.Inputs[k]) {
			return fmt.Errorf("%s value is not a directory digest", k)
		}
	}
	for _, decl := range local {
		plain := r.Inputs[outcome.KeyScope+decl] != ""
		dir := r.Inputs[outcome.KeyScope+decl+"/"] != "" && !strings.ContainsAny(decl, "*?[")
		if plain && dir {
			return fmt.Errorf("ambiguous scope key for %s: both scope:%s and scope:%s/ are present", decl, decl, decl)
		}
		if !plain && !dir {
			return fmt.Errorf("missing declared scope %s; fresh admission and observation required", decl)
		}
	}
	return outcome.CheckSiblings(siblings, r.Inputs)
}

// tree is a checkout as the files lie on disk.
type tree string

// path refuses a path that leaves the checkout, also through a linked directory.
func (t tree) path(rel string) (string, error) {
	full := string(t)
	if rel == "." {
		return full, nil
	}
	if !briefdoc.CanonicalRepoPath(rel) {
		return "", errors.New("invalid scope path")
	}
	for i, part := range strings.Split(rel, "/") {
		if i > 0 {
			info, err := os.Lstat(full)
			if err != nil && !os.IsNotExist(err) {
				return "", err
			}
			if err == nil && info.Mode()&os.ModeSymlink != 0 {
				return "", errors.New("input ancestor is a symlink")
			}
		}
		full = filepath.Join(full, part)
	}
	return full, nil
}

func (t tree) Kind(rel string) (string, error) {
	full, err := t.path(rel)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(full)
	switch {
	case os.IsNotExist(err):
		return "", nil
	case err != nil:
		return "", err
	case info.IsDir():
		return "tree", nil
	case info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0:
		return "blob", nil
	}
	return "", errors.New("unsupported input kind")
}

func (t tree) Read(string) ([]byte, error) {
	return nil, errors.New("scope reader does not read file content")
}

func (t tree) List(rel string) (out []string, err error) {
	full, err := t.path(rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("scope prefix is not a directory")
	}
	err = filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		name, err := filepath.Rel(string(t), p)
		if err != nil {
			return err
		}
		if out = append(out, filepath.ToSlash(name)); len(out) > outcome.MaxPaths {
			return errors.New("scope enumeration exceeds file limit")
		}
		return nil
	})
	return out, err
}
