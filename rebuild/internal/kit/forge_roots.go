package kit

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const EnvRoots = "DESK_ROOTS"

// Root is where a repository is checked out.
type Root struct {
	Repo string `json:"repo"`
	Path string `json:"path"`
}

// Roots are the configured checkouts, sorted by repository.
func Roots() (out []Root, err error) {
	raw := strings.TrimSpace(os.Getenv(EnvRoots))
	if raw == "" {
		return slices.Clone(defaultRoots), nil
	}
	refuse := func(why string) ([]Root, error) { return nil, Refused("refused: " + EnvRoots + " " + why) }
	for spec := range strings.SplitSeq(raw, ",") {
		if spec = strings.TrimSpace(spec); spec == "" {
			continue
		}
		repo, path, _ := strings.Cut(spec, "=")
		repo, path = strings.TrimSpace(repo), strings.TrimSpace(path)
		switch {
		case repo == "" || path == "":
			return refuse("entry " + spec + " is not <owner>/<repo>=<path>")
		case !IsAllowedRepo(repo):
			return refuse("names repo " + repo + " which is outside the fixed set — the repo set is compiled in and cannot be widened by env")
		case slices.ContainsFunc(out, func(r Root) bool { return r.Repo == repo }):
			return refuse("names repo " + repo + " twice")
		}
		out = append(out, Root{repo, path})
	}
	if len(out) == 0 {
		return refuse("is set but names no roots")
	}
	slices.SortFunc(out, func(a, b Root) int { return strings.Compare(a.Repo, b.Repo) })
	return out, nil
}

// Resolve is the root's absolute path, once it is known to hold a board.
func (r Root) Resolve() (string, error) {
	abs, err := filepath.Abs(r.Path)
	if err != nil {
		return "", Unverifiable("cannot resolve root "+r.Path+" for repo "+r.Repo, err)
	}
	at := "root " + abs + " for repo " + r.Repo + " is not "
	info, err := os.Stat(abs)
	if err != nil {
		return "", Unverifiable(at+"readable (set "+EnvRoots+" to point at your checkouts)", err)
	}
	if !info.IsDir() {
		return "", Unverifiable(at+"a directory", nil)
	}
	if info, err := os.Stat(filepath.Join(abs, "docs", "streams")); err != nil || !info.IsDir() {
		return "", Unverifiable("root "+abs+" for repo "+r.Repo+" has no docs/streams/ — it is not a statusgen root", err)
	}
	return abs, nil
}

// RepoAtPath names the repository checked out at path; the working directory itself is never the answer.
func RepoAtPath(path string) (string, bool) {
	real := func(p string) string {
		abs, err := filepath.Abs(p)
		if err != nil {
			return ""
		}
		if r, err := filepath.EvalSymlinks(abs); err == nil {
			return r
		}
		return abs
	}
	roots, _ := Roots()
	target, here := real(path), real(".")
	for _, r := range roots {
		if at := real(r.Path); at != "" && at != here && at == target {
			return r.Repo, true
		}
	}
	return "", false
}

// RootFor is the configured checkout of a repository, or "".
func RootFor(repo string) string {
	roots, _ := Roots()
	for _, r := range roots {
		if r.Repo == repo {
			return r.Path
		}
	}
	return ""
}

var defaultRoots = []Root{{"example-org/tracker", "."}, {"medici-finance/assay", "../assay"}}
