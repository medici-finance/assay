package git

import (
	"bytes"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/config"
	format "github.com/go-git/go-git/v5/plumbing/format/config"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// PlainRepository is whether dir lies in a repository that holds nothing a reader could take differently than git does:
// no unknown format or extension, include, bare or moved worktree, odd alternate or shallow history. top is its root.
func PlainRepository(dir string) (top string, ok bool) {
	top, err := kit.Toplevel(dir)
	if err != nil {
		return "", false
	}
	common, err := CommonDir(top)
	if err != nil {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(common, "config"))
	if err != nil {
		return "", false
	}
	cfg, err := config.ReadConfig(bytes.NewReader(raw))
	if err != nil || !plainFormat(cfg) || cfg.Core.IsBare || cfg.Core.Worktree != "" || hasInclude(cfg) && !credentialIncludes(top, cfg.Raw) {
		return "", false
	}
	r := &Repo{dir: top}
	scoped, _, why, err := r.worktreeConfig(cfg)
	if err != nil || why != "" {
		return "", false
	}
	if scoped != nil && (scoped.Raw.Section("core").HasOption("bare") || scoped.Raw.Section("core").HasOption("worktree")) {
		return "", false
	}
	_, err = os.Lstat(filepath.Join(common, "shallow"))
	return top, os.IsNotExist(err) && plainAlternates(filepath.Join(common, "objects", "info", "alternates"))
}

func plainFormat(cfg *config.Config) bool {
	version := string(cfg.Core.RepositoryFormatVersion)
	if !slices.Contains([]string{"", "0", "1"}, version) || version == "" && cfg.Raw.Section("core").HasOption("repositoryformatversion") {
		return false
	}
	return !slices.ContainsFunc(cfg.Raw.Section("extensions").Options, func(o *format.Option) bool {
		name := strings.ToLower(o.Key)
		return name != "noop" && name != "worktreeconfig" && !(name == "noop-v1" && version == "1")
	})
}

// plainAlternates refuses quoted and relative paths; a store that is missing shows when an object is.
func plainAlternates(file string) bool {
	raw, _ := os.ReadFile(file)
	return !slices.ContainsFunc(strings.Split(string(raw), "\n"), func(line string) bool {
		line = strings.TrimSpace(line)
		return line != "" && !strings.HasPrefix(line, "#") && !filepath.IsAbs(line)
	})
}

// actions/checkout includes a file that holds only a credential header; no other include is let through.

const credentialFileLimit = 4 << 10

var (
	credentialHeaderRe = regexp.MustCompile(`^\[http "[^"\\\x00-\x20\x7f]+"\]$`)
	credentialValueRe  = regexp.MustCompile(`^\textraheader = [^"\\#;\x00-\x1f\x7f]*$`)
)

func credentialIncludes(top string, raw *format.Config) bool {
	if runtime.GOOS == "windows" {
		return false // conditions there are not followed
	}
	gitDirs, err := gitDirNames(top)
	if err != nil {
		return false
	}
	matched := false
	for _, section := range raw.Sections {
		if section.IsName("include") || section.IsName("includeIf") && len(section.Options) != 0 {
			return false
		}
		if !section.IsName("includeIf") {
			continue
		}
		for _, sub := range section.Subsections {
			dir, isDir := strings.CutPrefix(sub.Name, "gitdir:")
			dir, worktrees := strings.CutSuffix(dir, "/worktrees/*")
			odd := func(o *format.Option) bool { return !o.IsKey("path") || !cleanAbsolute(o.Value) }
			if !isDir || dir == "/" || !cleanAbsolute(dir) || strings.ContainsAny(dir, `*?[\`) || len(sub.Options) == 0 || slices.ContainsFunc(sub.Options, odd) {
				return false
			}
			if !mayName(dir, worktrees, gitDirs) {
				continue
			}
			if slices.ContainsFunc(sub.Options, func(o *format.Option) bool { return !onlyCredential(o.Value) }) {
				return false
			}
			matched = true
		}
	}
	return matched
}

func cleanAbsolute(p string) bool { return strings.HasPrefix(p, "/") && path.Clean(p) == p }

// mayName is whether a condition on dir could hold for one of the names of the git directory.
func mayName(dir string, worktrees bool, gitDirs []string) bool {
	ascii := func(s string) bool { return !strings.ContainsFunc(s, func(r rune) bool { return r > 127 }) }
	return !ascii(dir) || slices.ContainsFunc(gitDirs, func(name string) bool {
		if !ascii(name) || !worktrees {
			return !ascii(name) || strings.EqualFold(name, dir)
		}
		prefix := dir + "/worktrees/"
		return len(name) >= len(prefix) && strings.EqualFold(name[:len(prefix)], prefix) && !strings.Contains(name[len(prefix):], "/")
	})
}

// onlyCredential is whether a file holds http.<url>.extraheader settings and nothing else.
func onlyCredential(file string) bool {
	before, err := os.Lstat(file)
	if err != nil || !before.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(before, opened) {
		return false
	}
	text, err := io.ReadAll(io.LimitReader(f, credentialFileLimit+1))
	defer clear(text)
	if err != nil || len(text) > credentialFileLimit || !bytes.HasSuffix(text, []byte("\n")) {
		return false
	}
	header, keys := false, 0
	for line := range bytes.SplitSeq(text[:len(text)-1], []byte("\n")) {
		switch {
		case credentialHeaderRe.Match(line):
			header = true
		case header && credentialValueRe.Match(line):
			keys++
		default:
			return false
		}
	}
	return keys > 0
}

// gitDirNames are the spellings under which a condition may know the git directory: its real path, its absolute one and
// the one through $PWD.
func gitDirNames(top string) ([]string, error) {
	dir, err := gitDirOf(top)
	if err == nil {
		dir, err = filepath.Abs(dir)
	}
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	names := []string{filepath.ToSlash(real), filepath.ToSlash(dir)}
	if pwd := os.Getenv("PWD"); filepath.IsAbs(pwd) {
		if at, err := filepath.EvalSymlinks(pwd); err == nil {
			if rel, err := filepath.Rel(at, real); err == nil && filepath.IsLocal(rel) {
				names = append(names, filepath.ToSlash(filepath.Join(pwd, rel)))
			}
		}
	}
	return names, nil
}
