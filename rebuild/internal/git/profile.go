package git

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	format "github.com/go-git/go-git/v5/plumbing/format/config"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// OpenPlain opens the repository that holds dir, if git itself would see no more in it than this package does; why
// says what git would treat in its own way.
func OpenPlain(dir string) (r *Repo, top, why string, err error) {
	for _, key := range []string{"GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM", "GIT_CONFIG_PARAMETERS", "GIT_SHALLOW_FILE"} {
		if _, set := os.LookupEnv(key); set {
			return nil, "", "native discovery/config/shallow environment profile", nil
		}
	}
	if _, set := os.LookupEnv("GIT_CONFIG_COUNT"); set && !plainConfigEnv() {
		return nil, "", "native discovery/config/shallow environment profile", nil
	}
	if dir, err = filepath.Abs(dir); err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return nil, "", "", err
	}
	info, err := os.Stat(dir)
	if err == nil && !info.IsDir() {
		err = errors.New("repository command context is not a directory")
	}
	if err == nil {
		top, err = kit.Toplevel(dir)
	}
	if err != nil {
		return nil, "", "", err
	}
	if why, err = crossesDevice(dir, top); err != nil || why != "" {
		return nil, "", why, err
	}
	r, why, err = openPlain(top)
	return r, top, why, err
}

// PlainRepository says whether dir lies in a repository that openPlain finds nothing odd in, and gives its root.
func PlainRepository(dir string) (top string, ok bool) {
	top, err := kit.Toplevel(dir)
	if err != nil {
		return "", false
	}
	_, why, err := openPlain(top)
	return top, err == nil && why == ""
}

func openPlain(top string) (r *Repo, why string, err error) {
	common, err := CommonDir(top)
	if err != nil {
		return nil, "", err
	}
	raw, err := os.ReadFile(filepath.Join(common, "config"))
	if err != nil {
		return nil, "", err
	}
	cfg, err := config.ReadConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, "", err
	}
	switch hash := strings.ToLower(strings.TrimSpace(cfg.Raw.Section("extensions").Option("objectformat"))); {
	case hash != "" && hash != "sha1" && hash != "sha256":
		return nil, "", fmt.Errorf("gitcore: unsupported object format %q", hash)
	case (hash == "sha256") != (len(plumbing.ZeroHash) == 32):
		return nil, "runtime repository hash format differs from go-git's build format", nil
	}
	if why = oddFormat(cfg); why != "" {
		return nil, why, nil
	}
	if r, err = Open(top); err != nil {
		return nil, "", err
	}
	if why = oddAlternates(filepath.Join(common, "objects", "info", "alternates")); why == "" {
		why, err = r.oddDiscovery(cfg)
	}
	if err == nil && why == "" {
		if _, err = os.Lstat(filepath.Join(common, "shallow")); err == nil {
			why = "shallow metadata is present; preserve native boundary grammar and history policy"
		} else if os.IsNotExist(err) {
			err = nil
		}
	}
	if err != nil || why != "" {
		return nil, why, err
	}
	return r, "", nil
}

func plainConfigEnv() bool {
	return configPairs("0") || configPairs("1", "core.quotePath", "false") || configPairs("2", "grep.patternType", "default", "grep.extendedRegexp", "false")
}

// crossesDevice looks for a file system boundary between dir and the root of its checkout, where git stops looking.
func crossesDevice(dir, top string) (why string, err error) {
	at, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	for dir != top {
		up := filepath.Dir(dir)
		if up == dir {
			return "", errors.New("filesystem observation did not reach canonical root")
		}
		next, err := os.Stat(up)
		if err != nil {
			return "", err
		}
		a, known := deviceOf(at)
		b, also := deviceOf(next)
		if !known || !also {
			return "filesystem boundary identity is unavailable on this platform; preserve native discovery", nil
		} else if a != b {
			return "filesystem boundary occurs before canonical root; preserve native discovery", nil
		}
		dir, at = up, next
	}
	return "", nil
}

func oddFormat(cfg *config.Config) string {
	version := cfg.Core.RepositoryFormatVersion
	if core := cfg.Raw.Section("core"); core.HasOption("repositoryformatversion") && core.Option("repositoryformatversion") == "" {
		return "explicit empty repository format uses native numeric configuration grammar"
	}
	if version != "" && version != "0" && version != "1" {
		return "declared repository format is outside the selected reader's support"
	}
	for _, option := range cfg.Raw.Section("extensions").Options {
		if name := strings.ToLower(option.Key); name != "noop" && name != "worktreeconfig" && (name != "noop-v1" || version != "1") {
			return fmt.Sprintf("repository extension %q requires native Git", name)
		}
	}
	return ""
}

// oddAlternates finds paths to other object stores that this package does not follow.
func oddAlternates(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	var odd []string
	for lines := bufio.NewScanner(f); lines.Scan(); {
		switch entry := strings.TrimSpace(lines.Text()); {
		case entry == "" || strings.HasPrefix(entry, "#"):
		case strings.HasPrefix(entry, `"`):
			odd = append(odd, "C-quoted alternate path")
		case !filepath.IsAbs(entry):
			odd = append(odd, "relative alternate path")
		}
	}
	return strings.Join(odd, "; ")
}

func (r *Repo) oddDiscovery(cfg *config.Config) (why string, err error) {
	if hasInclude(cfg) {
		if why := r.oddInclude(cfg.Raw); why != "" {
			return "native discovery config includes are not merged by the selected reader (" + why + ")", nil
		}
	}
	if cfg.Core.IsBare {
		return "repository declares core.bare", nil
	}
	if cfg.Core.Worktree != "" {
		return "repository declares core.worktree", nil
	}
	scoped, _, why, err := r.worktreeConfig(cfg)
	if err != nil || why != "" || scoped == nil {
		return why, err
	}
	if core := scoped.Raw.Section("core"); core.HasOption("bare") || core.HasOption("worktree") {
		return "worktree-scoped discovery declaration requires native effective config", nil
	}
	return "", nil
}

// oddInclude admits the one use of included config that changes nothing here: a CI checkout keeping its credential for
// this git directory in a file of its own.
func (r *Repo) oddInclude(raw *format.Config) string {
	if runtime.GOOS == "windows" {
		return "include conditions are not modelled on this platform"
	}
	names, err := r.gitDirNames()
	if err != nil {
		return "the git directory an include condition names could not be resolved"
	}
	matched := false
	for _, section := range raw.Sections {
		if section.IsName("include") {
			return "an unconditional include"
		}
		if !section.IsName("includeIf") {
			continue
		}
		if len(section.Options) != 0 {
			return "an includeIf key without a condition"
		}
		for _, sub := range section.Subsections {
			dir, literal := strings.CutPrefix(sub.Name, "gitdir:")
			dir, linked := strings.CutSuffix(dir, "/worktrees/*")
			if !literal || dir == "/" || !cleanAbsolute(dir) || strings.ContainsAny(dir, `*?[\`) {
				return "an include condition other than a literal gitdir path"
			}
			if len(sub.Options) == 0 {
				return "an includeIf entry without a path"
			}
			for _, option := range sub.Options {
				if !option.IsKey("path") {
					return "an includeIf entry carries a key other than path"
				}
				if !cleanAbsolute(option.Value) {
					return "an include path is not a clean absolute path"
				}
			}
			if !slices.ContainsFunc(names, func(name string) bool { return mayName(dir, linked, name) }) {
				continue
			}
			for _, option := range sub.Options {
				if why := credentialFile(option.Value); why != "" {
					return why
				}
			}
			matched = true
		}
	}
	if !matched {
		return "no include condition names this repository"
	}
	return ""
}

func cleanAbsolute(p string) bool { return strings.HasPrefix(p, "/") && path.Clean(p) == p }

// gitDirNames are the spellings of the git directory that git may hold a condition against.
func (r *Repo) gitDirNames() ([]string, error) {
	admin, err := gitDirOf(r.dir)
	if err == nil {
		admin, err = filepath.Abs(admin)
	}
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(admin)
	if err != nil {
		return nil, err
	}
	names := []string{filepath.ToSlash(real), filepath.ToSlash(admin)}
	if pwd := os.Getenv("PWD"); filepath.IsAbs(pwd) {
		if at, err := filepath.EvalSymlinks(pwd); err == nil {
			if rel, err := filepath.Rel(at, real); err == nil && filepath.IsLocal(rel) {
				names = append(names, filepath.ToSlash(filepath.Join(pwd, rel)))
			}
		}
	}
	return names, nil
}

func mayName(dir string, linked bool, name string) bool {
	if strings.ContainsFunc(dir+name, func(c rune) bool { return c > 127 }) {
		return true
	}
	if !linked {
		return strings.EqualFold(name, dir)
	}
	at := strings.LastIndex(name, "/") + 1
	return strings.EqualFold(name[:at], dir+"/worktrees/")
}

var (
	credentialSectionRe = regexp.MustCompile(`^\[http "[^"\\\x00-\x20\x7f]+"\]$`)
	credentialLineRe    = regexp.MustCompile(`^\textraheader = [^"\\#;\x00-\x1f\x7f]*$`)
)

// credentialFile says why a file is not one that holds http.<url>.extraheader lines and nothing else.
func credentialFile(target string) string {
	const limit, unread = 4 << 10, "an include target is missing or unreadable"
	before, err := os.Lstat(target)
	if err != nil {
		return unread
	}
	if !before.Mode().IsRegular() {
		return "an include target is not a plain file"
	}
	f, err := os.Open(target)
	if err != nil {
		return unread
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(before, opened) {
		return "an include target changed while it was read"
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	defer clear(data)
	if err != nil {
		return unread
	}
	if len(data) > limit {
		return "an include target is larger than a credential file"
	}
	const other = "an include target holds config other than http.<url>.extraheader"
	text, whole := bytes.CutSuffix(data, []byte("\n"))
	section, keys := false, 0
	for line := range bytes.SplitSeq(text, []byte("\n")) {
		if credentialSectionRe.Match(line) {
			section = true
		} else if section && credentialLineRe.Match(line) {
			keys++
		} else {
			return other
		}
	}
	if !whole || keys == 0 {
		return other
	}
	return ""
}
