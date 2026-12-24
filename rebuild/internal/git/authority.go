package git

import (
	"bytes"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/go-git/go-git/v5/config"
	format "github.com/go-git/go-git/v5/plumbing/format/config"
	"github.com/go-git/go-git/v5/plumbing/transport"
)

// NoAuthority says why this package cannot tell which URL git itself would take for origin.
type NoAuthority string

func (e NoAuthority) Error() string {
	return "repository origin authority is unavailable: " + string(e)
}

// OriginAuthority is the one URL git would fetch origin from, without userinfo, query or fragment. Unlike RemoteURLs it
// reads every file git would, and refuses when any could change the answer in a way this package does not follow.
func (r *Repo) OriginAuthority() (string, error) {
	raw, err := r.mergedConfig()
	if err != nil {
		return "", err
	}
	prefixes := map[string]bool{}
	for _, sub := range raw.Section("url").Subsections {
		values := sub.OptionAll("insteadOf")
		if len(values) == 0 {
			continue
		}
		if len(values) != 1 || values[0] == "" || prefixes[values[0]] {
			return "", NoAuthority("url rewrite is multi-valued or ambiguous")
		}
		prefixes[values[0]] = true
	}
	cfg, err := effectiveRemotes(raw)
	if err != nil {
		return "", NoAuthority("config is malformed")
	}
	remote := cfg.Remotes["origin"]
	if remote == nil || len(cfg.Raw.Section("remote").Subsection("origin").OptionAll("url")) != 1 {
		return "", NoAuthority("origin has no single fetch URL")
	}
	origin := bareURL(remote.URLs[0])
	if origin == "" {
		return "", NoAuthority("origin URL form is unsupported")
	}
	for _, rule := range cfg.URLs {
		if bareURL(rule.ApplyInsteadOf(origin)) != origin {
			return "", NoAuthority("an ambient rewrite changes the origin")
		}
	}
	return origin, nil
}

var scpAuthority = regexp.MustCompile(`^(?:[A-Za-z0-9._-]+@)?([A-Za-z0-9._-]+)$`)

const urlMarks = `?#%@[]\`

// bareURL is a network URL without userinfo, query and fragment, or "" for any other form.
func bareURL(raw string) string {
	if strings.TrimSpace(raw) != raw {
		return ""
	}
	scheme, rest, whole := strings.Cut(raw, "://")
	authority, path, _ := strings.Cut(rest, "/")
	if !whole {
		host, path, _ := strings.Cut(raw, ":")
		if strings.Count(raw, ":") != 1 || !scpAuthority.MatchString(host) || strings.ContainsAny(path, urlMarks) {
			return ""
		}
		ep, err := transport.NewEndpoint(raw)
		if err != nil || ep.Protocol != "ssh" || ep.Host == "" {
			return ""
		}
		ep.User, ep.Password = "", ""
		raw = ep.String()
		_, rest, _ = strings.Cut(raw, "://")
	} else if strings.ContainsAny(authority, "?#") ||
		strings.EqualFold(scheme, "ssh") && (strings.Contains(authority, "%") || strings.Count(authority, "@") > 1) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || !slices.Contains([]string{"http", "https", "ssh"}, u.Scheme) {
		return ""
	}
	if _, path, _ = strings.Cut(rest, "/"); u.Scheme == "ssh" && strings.ContainsAny(path, urlMarks) {
		return ""
	}
	u.User, u.RawQuery, u.Fragment, u.ForceQuery = nil, "", "", false
	return u.String()
}

// mergedConfig reads the system, global, repository and worktree files as one, or refuses.
func (r *Repo) mergedConfig() (*format.Config, error) {
	if injectedConfig() {
		return nil, NoAuthority("injected configuration is outside the snapshot profile")
	}
	if os.Getenv("GIT_DIR")+os.Getenv("GIT_COMMON_DIR")+os.Getenv("GIT_WORK_TREE") != "" {
		return nil, NoAuthority("injected repository location is outside the snapshot profile")
	}
	var optional []string
	switch strings.ToLower(os.Getenv("GIT_CONFIG_NOSYSTEM")) {
	case "", "0", "false", "no", "off":
		paths, err := config.Paths(config.SystemScope)
		if err != nil {
			return nil, NoAuthority("system config scope is unknown")
		}
		if path, ok := os.LookupEnv("GIT_CONFIG_SYSTEM"); ok {
			paths = []string{path}
		}
		optional = paths
	case "1", "true", "yes", "on":
	default:
		return nil, NoAuthority("system config scope is unknown")
	}
	if path, ok := os.LookupEnv("GIT_CONFIG_GLOBAL"); ok {
		optional = append(optional, path)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, NoAuthority("global config scope is unknown")
		}
		xdg := os.Getenv("XDG_CONFIG_HOME")
		if xdg == "" {
			xdg = filepath.Join(home, ".config")
		}
		optional = append(optional, filepath.Join(xdg, "git", "config"), filepath.Join(home, ".gitconfig"))
	}
	merged := format.New()
	for _, path := range optional {
		if _, err := r.mergeConfig(merged, path, true); err != nil {
			return nil, err
		}
	}
	common, err := CommonDir(r.dir)
	if err != nil {
		return nil, NoAuthority("repository layout is unreadable")
	}
	own, err := r.mergeConfig(merged, filepath.Join(common, "config"), false)
	if err != nil {
		return nil, err
	}
	value, declared := "", false
	for _, section := range own.Sections {
		for _, option := range section.Options {
			if section.IsName("extensions") && option.IsKey("worktreeConfig") {
				value, declared = option.Value, true
			}
		}
	}
	switch strings.ToLower(value) {
	case "true", "yes", "on", "1":
		admin, err := gitDirOf(r.dir)
		if err != nil {
			return nil, NoAuthority("repository layout is unreadable")
		}
		_, err = r.mergeConfig(merged, filepath.Join(admin, "config.worktree"), true)
		return merged, err
	case "":
		if declared {
			return nil, NoAuthority("worktree config scope is ambiguous")
		}
	case "false", "no", "off", "0":
	default:
		return nil, NoAuthority("worktree config scope is unknown")
	}
	return merged, nil
}

func (r *Repo) mergeConfig(into *format.Config, path string, optional bool) (*format.Config, error) {
	if path == "" {
		return nil, NoAuthority("config path is unknown")
	}
	content, err := os.ReadFile(path)
	if optional && os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, NoAuthority("config file is unreadable")
	}
	one := format.New()
	if err := format.NewDecoder(bytes.NewReader(content)).Decode(one); err != nil {
		return nil, NoAuthority("config file is malformed")
	}
	if err := r.checkIncludes(one, path); err != nil {
		return nil, err
	}
	one.RemoveSection("include").RemoveSection("includeIf")
	var text bytes.Buffer
	if format.NewEncoder(&text).Encode(one) != nil || format.NewDecoder(&text).Decode(into) != nil {
		return nil, NoAuthority("config file is malformed")
	}
	return one, nil
}

// includes follows include directives only to prove that no file they reach touches a remote.
type includes struct {
	dirs    []string // spellings git may match a gitdir condition against
	branch  string   // "" on a detached HEAD
	known   bool     // whether branch is
	reading map[string]bool
}

func (r *Repo) checkIncludes(raw *format.Config, file string) error {
	if !raw.HasSection("include") && !raw.HasSection("includeIf") {
		return nil
	}
	unreadable := NoAuthority("repository layout is unreadable")
	admin, err := gitDirOf(r.dir)
	if err == nil {
		admin, err = filepath.Abs(admin)
	}
	if err != nil {
		return unreadable
	}
	physical, err := filepath.EvalSymlinks(admin)
	if err != nil {
		return unreadable
	}
	in := includes{dirs: []string{filepath.ToSlash(physical), filepath.ToSlash(admin)}, reading: map[string]bool{}}
	if pwd := os.Getenv("PWD"); filepath.IsAbs(pwd) {
		if real, err := filepath.EvalSymlinks(pwd); err == nil {
			if rel, err := filepath.Rel(real, physical); err == nil && filepath.IsLocal(rel) {
				in.dirs = append(in.dirs, filepath.ToSlash(filepath.Join(pwd, rel)))
			}
		}
	}
	in.branch, in.known = headBranch(admin)
	if canonical, err := filepath.EvalSymlinks(file); err == nil {
		in.reading[canonical] = true
	}
	return in.follow(raw, file, 0)
}

func headBranch(admin string) (name string, known bool) {
	head, err := os.ReadFile(filepath.Join(admin, "HEAD"))
	if err != nil {
		return "", false
	}
	target, symbolic := strings.CutPrefix(strings.TrimRight(string(head), "\r\n"), "ref: ")
	if !symbolic {
		return "", !strings.HasPrefix(string(head), "ref:")
	}
	name, ok := strings.CutPrefix(strings.TrimSpace(target), "refs/heads/")
	if !ok {
		return "", true
	}
	common, err := commonDirOf(admin)
	if name == "" || name == ".invalid" || err != nil {
		return "", false
	}
	if common == "" {
		common = admin
	}
	if ref, err := os.ReadFile(filepath.Join(common, "refs", "heads", filepath.FromSlash(name))); err == nil && bytes.HasPrefix(ref, []byte("ref:")) {
		return "", false
	}
	return name, true
}

func (in *includes) follow(raw *format.Config, file string, depth int) error {
	paths := raw.Section("include").OptionAll("path")
	for _, sub := range raw.Section("includeIf").Subsections {
		if in.mayApply(sub.Name) {
			paths = append(paths, sub.OptionAll("path")...)
		}
	}
	for _, path := range paths {
		if err := in.read(path, file, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// mayApply is false only for a condition that git certainly finds false.
func (in *includes) mayApply(condition string) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	kind, pattern, _ := strings.Cut(condition, ":")
	switch kind {
	case "onbranch":
		if !in.known {
			return true
		}
		if strings.HasSuffix(pattern, "/") {
			pattern += "**"
		}
		return in.branch != "" && mayMatch(pattern, in.branch, false)
	case "gitdir", "gitdir/i":
	default:
		return true
	}
	switch {
	case !strings.Contains(condition, ":"):
		return true
	case pattern == "~" || strings.HasPrefix(pattern, "~/"):
		home, err := filepath.EvalSymlinks(os.Getenv("HOME"))
		if os.Getenv("HOME") == "" || err != nil || !filepath.IsAbs(home) {
			return true
		}
		pattern = filepath.ToSlash(home) + pattern[1:]
	case strings.HasPrefix(pattern, "~") || strings.HasPrefix(pattern, "%(prefix)/") || strings.HasPrefix(pattern, "./"):
		return true
	}
	if !strings.HasPrefix(pattern, "/") {
		pattern = "**/" + pattern
	}
	if strings.HasSuffix(pattern, "/") {
		pattern += "**"
	}
	return slices.ContainsFunc(in.dirs, func(dir string) bool { return mayMatch(pattern, dir, true) })
}

var globPart = regexp.MustCompile(`\*+|\?|[^*?]+`)

// mayMatch is git's wildmatch, and true for a pattern or a text it does not model.
func mayMatch(pattern, text string, fold bool) bool {
	if strings.ContainsAny(pattern, `[\`) || strings.IndexFunc(pattern+text, func(c rune) bool { return c > 127 }) >= 0 {
		return true
	}
	expr := "^"
	if fold {
		expr = "(?i)^"
	}
	for at := 0; at < len(pattern); {
		part := globPart.FindString(pattern[at:])
		end := at + len(part)
		whole := len(part) >= 2 && (at == 0 || pattern[at-1] == '/')
		switch {
		case part[0] == '*' && whole && end == len(pattern):
			expr += ".*"
		case part[0] == '*' && whole && pattern[end] == '/':
			expr += "(?:.*/)?"
			end++
		case part[0] == '*':
			expr += "[^/]*"
		case part == "?":
			expr += "[^/]"
		default:
			expr += regexp.QuoteMeta(part)
		}
		at = end
	}
	re, err := regexp.Compile(expr + "$")
	return err != nil || re.MatchString(text)
}

func (in *includes) read(path, parent string, depth int) error {
	const deepest = 8
	switch home := os.Getenv("HOME"); {
	case depth > deepest:
		return NoAuthority("an include is nested too deeply")
	case home != "" && (path == "~" || strings.HasPrefix(path, "~/")):
		path = home + path[1:]
	case strings.HasPrefix(path, "~") || strings.HasPrefix(path, "%(prefix)/"):
		return NoAuthority("an include path is unsupported")
	}
	if !filepath.IsAbs(path) {
		path = parent[:strings.LastIndexAny(parent, "/"+string(filepath.Separator))+1] + path
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	if err != nil {
		return NoAuthority("an include is unreadable")
	}
	if !info.Mode().IsRegular() {
		return NoAuthority("an include is not a regular file")
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return NoAuthority("an include is unreadable")
	}
	if in.reading[canonical] {
		return NoAuthority("an include forms a cycle")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return NoAuthority("an include is unreadable")
	}
	raw := format.New()
	if err := format.NewDecoder(bytes.NewReader(content)).Decode(raw); err != nil {
		return NoAuthority("an include is malformed")
	}
	for _, section := range raw.Sections {
		name, _, _ := strings.Cut(strings.ToLower(section.Name), ".")
		if name == "remote" || name == "url" || name == "extensions" {
			return NoAuthority("an include may affect authority")
		}
	}
	in.reading[canonical] = true
	defer delete(in.reading, canonical)
	return in.follow(raw, path, depth)
}
