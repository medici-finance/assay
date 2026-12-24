package writepolicy

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Policy is what a call is judged against. Judge one call with one Policy.
type Policy struct {
	SharedRoot string // the main checkout, which nobody but its owner may write
	ProjectDir string // where the session is homed
	Cwd        string // where the call runs, may be empty
	CwdTop     string // the checkout around Cwd, may be empty
	Sentinel   string // the file that carries a human's claim to the shared checkout
	Hooks      string // the desk hooks configuration
	Managed    *Admission

	unknown bool // something could not be told that a stricter reading does not let pass
}

const (
	onWindows = runtime.GOOS == "windows"
	separator = string(filepath.Separator)
)

// resolve follows symlinks as far as the path exists.
func (p *Policy) resolve(name string) string {
	name = filepath.Clean(name)
	for at, rest := name, ""; ; {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(at)
		if parent == at {
			p.unknown = p.unknown || onWindows || p.Managed != nil
			return name
		}
		at, rest = parent, filepath.Join(filepath.Base(at), rest)
	}
}

// identity is a path in the one spelling that two names of a file share.
func identity(name string) string {
	if onWindows {
		return filepath.Clean(foldWindows(name))
	}
	return name
}

// foldWindows removes what Windows does not tell apart: case, the two slashes and the long-path prefix.
func foldWindows(name string) string {
	name = strings.ToUpper(strings.ReplaceAll(name, "/", `\`))
	if share, ok := strings.CutPrefix(name, `\\?\UNC\`); ok {
		return `\\` + share
	}
	if local, ok := strings.CutPrefix(name, `\\?\`); ok && len(local) >= 3 && local[1:3] == `:\` {
		return local
	}
	return name
}

func same(a, b string) bool { return identity(a) == identity(b) }

func under(name, dir string) bool {
	name, dir = identity(name), identity(dir)
	return name == dir || strings.HasPrefix(name, strings.TrimSuffix(dir, separator)+separator)
}

func (p *Policy) worktrees() string { return filepath.Join(p.SharedRoot, ".claude", "worktrees") }

// shared reports whether a resolved path lies in the shared checkout and in none of its worktrees.
func (p *Policy) shared(path string) bool {
	return under(path, p.resolve(p.SharedRoot)) && !under(path, p.resolve(p.worktrees()))
}

// sharedHomed reports whether the session itself is homed in the shared checkout.
func (p *Policy) sharedHomed() bool {
	root := p.resolve(p.SharedRoot)
	return same(p.resolve(p.ProjectDir), root) && (p.CwdTop == "" || same(p.resolve(p.CwdTop), root)) && (p.Cwd == "" || p.shared(p.resolve(p.Cwd)))
}

// home is where the session may write.
func (p *Policy) home() string {
	root, worktrees := p.resolve(p.SharedRoot), p.resolve(p.worktrees())
	if !same(p.resolve(p.ProjectDir), root) {
		return p.ProjectDir
	}
	if p.CwdTop != "" && !same(p.resolve(p.CwdTop), root) {
		return p.CwdTop
	}
	if p.Cwd == "" {
		return p.ProjectDir
	}
	cwd := p.resolve(p.Cwd)
	if under(cwd, worktrees) && !same(cwd, worktrees) {
		below := strings.TrimPrefix(identity(cwd), identity(worktrees)+separator)
		names := strings.Split(cwd, separator) // as spelled by the session, which may differ in case
		return filepath.Join(p.worktrees(), names[len(names)-1-strings.Count(below, separator)])
	}
	if !under(cwd, root) {
		return p.Cwd
	}
	return p.ProjectDir
}

// expandHome expands a leading ~ or $HOME.
func expandHome(p string) (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return p, false
	}
	for _, prefix := range []string{"~", "$HOME"} {
		if p == prefix {
			return home, true
		}
		if rest, ok := strings.CutPrefix(p, prefix+"/"); ok {
			return filepath.Join(home, rest), true
		}
	}
	return p, false
}

// resolveFrom resolves a word of a command that runs in cwd.
func (p *Policy) resolveFrom(word, cwd string) string {
	name, expanded := expandHome(word)
	if !expanded && !filepath.IsAbs(name) && cwd != "" {
		name = filepath.Join(cwd, name)
	}
	return p.resolve(name)
}

var (
	reCd = regexp.MustCompile(`(?:^|[\s;&|('"])(cd|pushd)\s+(?:'([^']*)'|"([^"]*)"|([^\s;&|)]+))`)
	// reDirStack finds the commands that change directory in a way this package does not follow.
	reDirStack  = regexp.MustCompile(`(?:^|[\s;&|('"])(pushd|popd|dirs)\b`)
	reVariable  = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$|^\$([A-Za-z_][A-Za-z0-9_]*)$`)
	reAssigned  = regexp.MustCompile(`(?:^|[\s;&|(])([A-Za-z_][A-Za-z0-9_]*)=('[^']*'|"[^"]*"|[^\s;&|)]*)`)
	reEnv       = regexp.MustCompile(`(?:^|[\s;&|('"/])env\b`)
	workingDirs = []string{"$(pwd)", "`pwd`", "$PWD", "${PWD}"}
	// shellVars change under the shell's own hand, so the environment does not tell their value.
	shellVars = wordSet("OLDPWD _ RANDOM SECONDS LINENO REPLY PPID BASHPID SHLVL PIPESTATUS FUNCNAME SRANDOM")
)

// expand gives the value of the variable, ~ or $(pwd) that a path at pos starts with. It fails on what it cannot know.
func (s *shellText) expand(pos int, word, cwd string) (string, bool) {
	tail := ""
	for depth := 0; ; depth++ {
		word, _ = expandHome(word)
		head, rest := word, ""
		if i := strings.IndexByte(word, '/'); i >= 0 {
			head, rest = word[:i], word[i:]
		}
		if !strings.ContainsAny(head, "$`") {
			return word + tail, true
		}
		if depth > 4 {
			return "", false
		}
		tail = rest + tail
		if slices.Contains(workingDirs, head) {
			return cwd + tail, cwd != ""
		}
		m := reVariable.FindStringSubmatch(head)
		if m == nil {
			return "", false
		}
		name := m[1] + m[2]
		value, ok := s.assigned(pos, name)
		if !ok {
			if value = os.Getenv(name); value == "" || shellVars[name] {
				return "", false
			}
		}
		word = value
	}
}

// assigned is the last value given to a variable before pos.
func (s *shellText) assigned(pos int, name string) (value string, found bool) {
	for _, m := range reAssigned.FindAllStringSubmatchIndex(s.executable, -1) {
		if m[0] >= pos {
			break
		}
		if s.text[m[2]:m[3]] == name {
			value, found = bare(s.text[m[4]:m[5]]), true
		}
	}
	return value, found
}

type cdCall struct {
	at     int
	target string
	// followed: a plain cd that every later command of the line runs after, because only && joins them.
	followed bool
}

func (s *shellText) cdTarget(m []int) string {
	for g := 4; g <= 8; g += 2 {
		if m[g] >= 0 {
			return s.text[m[g]:m[g+1]]
		}
	}
	return ""
}

func (s *shellText) findCds() (calls []cdCall) {
	type separator struct {
		at  int
		and bool
	}
	var seps []separator
	depth, depths := 0, make([]int, len(s.text)+1)
	for i, c := range []byte(s.unquoted) {
		depths[i] = depth
		switch c {
		case '(', '{':
			depth++
		case ')', '}':
			depth = max(depth-1, 0)
		case '&':
			if depth == 0 && (i == 0 || s.unquoted[i-1] != '&') {
				seps = append(seps, separator{i, strings.HasPrefix(s.unquoted[i+1:], "&")})
			}
		case ';', '|', '\n':
			if depth == 0 {
				seps = append(seps, separator{i, false})
			}
		}
	}
	joined := func(at int) bool {
		for _, sep := range seps {
			if !sep.and || sep.at >= at {
				return sep.and
			}
		}
		return true
	}
	for _, m := range reCd.FindAllStringSubmatchIndex(s.unquoted, -1) {
		at := m[2]
		calls = append(calls, cdCall{at, s.cdTarget(m), s.text[at:m[3]] == "cd" && depths[at] == 0 && joined(at)})
	}
	for _, m := range reDirStack.FindAllStringIndex(s.unquoted, -1) {
		calls = append(calls, cdCall{at: m[0]})
	}
	slices.SortStableFunc(calls, func(a, b cdCall) int { return a.at - b.at })
	return calls
}

// cwdAt is where the command at pos runs, following the cds before it. When one cannot be followed it is start.
func (s *shellText) cwdAt(pos int, start string) string {
	cwd := start
	for _, cd := range s.cds {
		if cd.at >= pos {
			break
		}
		if !cd.followed || cd.target == "" || cd.target == "-" {
			return start
		}
		target, ok := s.expand(cd.at, cd.target, cwd)
		if !ok {
			s.policy.guessed()
			return start
		}
		if _, home := expandHome(target); !home && !filepath.IsAbs(target) && cwd == "" {
			return start
		}
		cwd = s.policy.resolveFrom(target, cwd)
	}
	return cwd
}

// entersShared reports whether the call changes into the shared checkout, with cd, pushd or env --chdir.
func (p *Policy) entersShared(s *shellText) bool {
	enters := func(target string, pos int) bool {
		t, ok := s.expand(pos, target, p.Cwd)
		if !ok {
			p.guessed()
		}
		return ok && p.shared(p.resolveFrom(t, p.Cwd))
	}
	for _, m := range reCd.FindAllStringSubmatchIndex(s.executable, -1) {
		if target := s.cdTarget(m); target != "" && enters(target, m[0]) {
			return true
		}
	}
	for _, m := range reEnv.FindAllStringIndex(s.text, -1) {
		words := strings.Fields(s.after(m[1]))
	args:
		for i := 0; i < len(words); i++ {
			w := bare(words[i])
			dir, inline := strings.CutPrefix(w, "--chdir=")
			switch {
			case inline:
				if enters(bare(dir), m[0]) {
					return true
				}
			case w == "-C" || w == "--chdir":
				if i++; i < len(words) && enters(bare(words[i]), m[0]) {
					return true
				}
			case w == "-u" || w == "-S" || w == "--split-string" || w == "--unset":
				i++
			case w == "" || strings.HasPrefix(w, "-") || strings.Contains(w, "="):
			default:
				break args
			}
		}
	}
	return false
}

// claimCovers reads a claim file: one checkout a line, or any checkout when it names none.
func (p *Policy) claimCovers(body string) bool {
	any := true
	for line := range strings.SplitSeq(body, "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if any = false; same(p.resolve(line), p.resolve(p.SharedRoot)) {
			return true
		}
	}
	return any
}
