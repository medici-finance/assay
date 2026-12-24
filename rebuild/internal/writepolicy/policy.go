// Package writepolicy decides whether a tool call would write where a session may not. It reads commands the way a
// shell would where that is cheap, and refuses where it cannot tell. It never runs anything.
package writepolicy

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// checkHumanOnly refuses writes to the claim file and the hooks configuration. tool gains the kind of write.
func (p *Policy) checkHumanOnly(tool, target string) (d Decision, kind string) {
	hit := func(path string) bool {
		switch {
		case p.Sentinel != "" && same(path, p.resolve(p.Sentinel)):
			d = ClaimFile
		case same(path, p.resolve(p.Hooks)):
			d = HooksFile
		}
		return d != Allowed
	}
	if tool != "Bash" {
		hit(p.resolveFrom(target, p.Cwd))
		return d, tool
	}
	name := p.findWrite(p.readShell(target), hit, false)
	return d, "Bash (" + name + ")"
}

// checkShared refuses writes to the shared checkout. applies is false for a command that has nothing to do with it.
func (p *Policy) checkShared(tool, target string) (d Decision, kind string, applies bool) {
	if tool != "Bash" {
		if p.shared(p.resolveFrom(target, p.Cwd)) {
			return SharedWrite, tool, true
		}
		return Allowed, "", false
	}
	if !slices.ContainsFunc(pathWords(target), func(w string) bool { return p.shared(p.resolveFrom(w, p.Cwd)) }) &&
		(p.Cwd == "" || !p.shared(p.resolve(p.Cwd))) {
		return Allowed, "", false
	}
	s := p.readShell(target)
	if p.entersShared(s) {
		return SharedWrite, "Bash (cd into the shared checkout)", true
	}
	if name := p.findWrite(s, p.shared, true); name != "" {
		return SharedWrite, "Bash (" + name + " targeting the shared checkout)", true
	}
	return Allowed, "", true
}

var reRedirects = regexp.MustCompile(`>+`)

// pathWords are the words of a command that look like paths, whatever quotes, = and > they sit between.
func pathWords(cmd string) (words []string) {
	for _, field := range strings.Fields(cmd) {
		for _, side := range strings.Split(field, "=") {
			for _, w := range reRedirects.Split(side, -1) {
				w = strings.TrimRight(bare(w), `;|&`)
				if strings.Contains(w, "/") && !strings.HasPrefix(w, "-") {
					words = append(words, w)
				}
			}
		}
	}
	return words
}

// call is one match of a write pattern: the command text from start to end.
type call struct {
	*shellText
	cwd        string // of the session
	start, end int
}

func (c call) args() string { return c.after(c.end) }

// here is what a command that writes to its working directory writes, or nil when that is unknown.
func (c call) here() []string {
	if c.cwdAt(c.start, c.cwd) == "" {
		return nil
	}
	return []string{"."}
}

// none: the call is known to write nothing. nil instead means that what it writes cannot be told.
var none = []string{}

// writers are the commands that write files, in the order they are looked for; the first that hits names the refusal.
var writers = []struct {
	name    string
	re      *regexp.Regexp
	targets func(call) []string
}{
	{"output redirection", regexp.MustCompile(`(^|[\s\w])(>{1,2})\s*[^&\s]`), func(c call) []string {
		words := operands(c.after(c.end - 1))
		return words[:min(1, len(words))]
	}},
	{"tee", regexp.MustCompile(`\btee\b`), func(c call) []string { return operands(c.args()) }},
	{"file mutation command", regexp.MustCompile("(^|[\\s;&|('\"/`])(cp|mv|rm|rmdir|mkdir|touch|truncate|ln|rsync|dd|install)\\b"), fileTargets},
	{"find -delete/-exec (file mutation)", regexp.MustCompile("(^|[\\s;&|('\"/`])find\\b"), findTargets},
	{"sed -i", regexp.MustCompile(`\bsed\s+(-\S+\s+)*-i`), func(c call) []string {
		if words := operands(c.args()); len(words) > 1 {
			return words[1:]
		}
		return nil
	}},
	{"mutating git subcommand", regexp.MustCompile(`\bgit\s+((-C|-c|--git-dir(=| )|--work-tree(=| ))\s*\S+\s+)*` +
		`(add|commit|checkout|switch|restore|clean|merge|rebase|reset|stash|cherry-pick|am|apply|mv|rm)([\s;&|)]|$)`), gitTargets},
	{"bugs-gc", regexp.MustCompile(`\bbugs-gc\b`), deskTargets},
	{"deskboard", regexp.MustCompile(`\bdeskboard\b`), deskTargets},
	{"opmetrics", regexp.MustCompile(`\bopmetrics\b`), deskTargets},
	{"statusgen (writes STATUS.md)", regexp.MustCompile(`\bstatusgen\b`), statusgenTargets},
	{"build tool (writes build output)", regexp.MustCompile(`\bbazel\s+build\b`), func(c call) []string {
		if !c.invoked(c.start, c.start+len("bazel")) {
			return none
		}
		return c.here()
	}},
}

// findWrite names the first write whose target hits. With unknown set, a write to somewhere unknown is one too.
func (p *Policy) findWrite(s *shellText, hit func(string) bool, unknown bool) string {
	for _, w := range writers {
		for _, m := range w.re.FindAllStringIndex(s.executable, -1) {
			targets := w.targets(call{s, p.Cwd, m[0], m[1]})
			if targets == nil {
				if p.guessed(); unknown {
					return w.name
				}
			}
			cwd := s.cwdAt(m[0], p.Cwd)
			for _, t := range targets {
				if known, ok := s.expand(m[0], t, cwd); ok {
					t = known
				} else {
					p.guessed()
				}
				if hit(p.resolveFrom(t, cwd)) {
					return w.name
				}
			}
		}
	}
	return ""
}

// splitWords splits at blanks and drops quotes. A quote that never closes runs to the end.
func splitWords(s string) (words []string) {
	var word strings.Builder
	var quote rune
	flush := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	for _, c := range s {
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote == 0 && (c == ' ' || c == '\t' || c == '\n'):
			flush()
		default:
			word.WriteRune(c)
		}
	}
	flush()
	return words
}

// operands are the words that are not flags, or nil without any.
func operands(s string) (out []string) {
	for _, w := range splitWords(s) {
		if w = strings.TrimRight(w, "`"); w != "" && !strings.HasPrefix(w, "-") {
			out = append(out, w)
		}
	}
	return out
}

func ends(c byte) bool { return strings.IndexByte(" \t\n;&|)('\"`", c) >= 0 }

func (s *shellText) wordStart(i int) int {
	for i > 0 && !ends(s.text[i-1]) {
		i--
	}
	return i
}

// invoked reports whether the name at start:end is the command being run, and not an argument of another one.
func (s *shellText) invoked(start, end int) bool {
	if end < len(s.text) && !ends(s.text[end]) {
		return false
	}
	at := s.wordStart(start)
	if at > 0 && (s.text[at-1] == '\'' || s.text[at-1] == '"') && reShellC.MatchString(s.text[:at-1]) {
		return true
	}
	words := strings.Fields(s.before(at))
	for i := 0; i < len(words); i++ {
		w := bare(words[i])
		if w == "" || reAssignment.MatchString(w) || strings.HasPrefix(w, "-") {
			continue
		}
		if !wrappers[path.Base(w)] {
			return path.Base(w) == "go" && slices.Contains(words[i+1:], "run")
		}
		if path.Base(w) == "timeout" { // its duration is no command either
			for i++; i < len(words) && strings.HasPrefix(bare(words[i]), "-"); i++ {
			}
		}
	}
	return true
}

func gitTargets(c call) []string {
	end := c.end
	if ends(c.text[end-1]) {
		end--
	}
	words := strings.Fields(c.text[c.start:end])
	if gitReadsOnly(bare(words[len(words)-1]), strings.Fields(c.after(end))) {
		return none
	}
	var dirs []string
	for i := 0; i < len(words); i++ {
		w := bare(words[i])
		name, value, inline := strings.Cut(w, "=")
		switch {
		case inline && (name == "--git-dir" || name == "--work-tree"):
			dirs = append(dirs, bare(value))
		case w == "-C" || w == "--git-dir" || w == "--work-tree":
			if i++; i < len(words) {
				dirs = append(dirs, bare(words[i]))
			}
		case w == "-c":
			i++
		}
	}
	if len(dirs) > 0 {
		return dirs
	}
	return c.here()
}

func gitReadsOnly(sub string, args []string) bool {
	has := func(is func(string) bool) bool { return slices.ContainsFunc(args, is) }
	if has(func(a string) bool { return a == "--help" || a == "-h" }) {
		return true
	}
	switch sub {
	case "stash":
		return len(args) > 0 && (args[0] == "list" || args[0] == "show")
	case "clean":
		return has(func(a string) bool {
			return a == "--dry-run" || len(a) > 1 && a[0] == '-' && a[1] != '-' && strings.Contains(a, "n")
		})
	case "apply":
		return slices.Contains(args, "--check")
	}
	return false
}

func statusgenTargets(c call) []string {
	if !c.invoked(c.start, c.end) {
		return none
	}
	words := strings.Fields(c.args())
	root := -1
	for i := range words {
		words[i] = bare(words[i])
		if words[i] == "--lint" || words[i] == "--check" || words[i] == "--dry-run" {
			return none
		}
		if root < 0 && (words[i] == "--root" || strings.HasPrefix(words[i], "--root=")) {
			root = i
		}
	}
	if root < 0 {
		return c.here()
	}
	if value, inline := strings.CutPrefix(words[root], "--root="); inline {
		return []string{bare(value)}
	}
	if root+1 < len(words) {
		return words[root+1 : root+2]
	}
	return nil
}

func fileTargets(c call) []string {
	rest := c.args()
	words := operands(rest)
	start := c.wordStart(c.end - 1)
	if c.runByFind(start) {
		words = slices.DeleteFunc(words, func(w string) bool {
			return w == "+" || w == ";" || w == `\;` || w == `\` || strings.Contains(w, "{}")
		})
		if len(words) == 0 {
			return none
		}
	}
	flags := strings.Fields(rest)
	for i := range flags {
		flags[i] = bare(flags[i])
	}
	switch filepath.Base(bare(c.text[start:c.end])) {
	case "cp", "rsync", "install", "ln": // these write only their last operand
	default:
		return words
	}
	if slices.Contains(flags, "--remove-source-files") {
		return words
	}
	for i, f := range flags {
		dir, inline := strings.CutPrefix(f, "--target-directory=")
		if (f == "-t" || f == "--target-directory") && i+1 < len(flags) {
			dir, inline = flags[i+1], true
		}
		if inline {
			if dir = bare(dir); dir != "" {
				return []string{dir}
			}
			break
		}
	}
	return words[max(len(words)-1, 0):]
}

// runByFind reports whether the word at i follows find's -exec or one of its siblings.
func (s *shellText) runByFind(i int) bool {
	for i > 0 && (s.text[i-1] == ' ' || s.text[i-1] == '\t') {
		i--
	}
	if i == 0 {
		return false
	}
	return slices.Contains([]string{"-exec", "-execdir", "-ok", "-okdir"}, bare(s.text[s.wordStart(i-1):i]))
}

func findTargets(c call) []string {
	words := strings.Fields(c.args())
	for i := range words {
		words[i] = bare(words[i])
	}
	if !slices.ContainsFunc(words, func(w string) bool {
		return w == "-delete" || strings.HasPrefix(w, "-exec") || strings.HasPrefix(w, "-ok")
	}) {
		return none
	}
	var roots []string
	for _, w := range words {
		if w == "" || w == "-H" || w == "-L" || w == "-P" || strings.HasPrefix(w, "-D") || strings.HasPrefix(w, "-O") {
			continue
		}
		if strings.HasPrefix(w, "-") || w == "(" || w == `\(` || w == "!" || w == `\!` {
			break
		}
		roots = append(roots, strings.TrimRight(w, "`"))
	}
	if len(roots) == 0 {
		return c.here()
	}
	return roots
}

var (
	// deskValueFlags take the next argument.
	deskValueFlags = wordSet("root out feedback-out date desk-tools gh-fixture gh-json now transcripts trend tz " +
		"review-observation min-age-hours merge-now-threshold unreviewed-threshold rate-floor tier")
	trueWords = wordSet("1 t T TRUE true True")
	// deskDryFlags is the flag that makes a tool print instead of write.
	deskDryFlags = map[string]string{"bugs-gc": "dry-run", "opmetrics": "stdout"}
)

// deskTargets reads the flags of our own report tools the way the flag package would.
func deskTargets(c call) []string {
	if !c.invoked(c.start, c.end) {
		return none
	}
	tool := c.text[c.start:c.end]
	args := splitWords(strings.ReplaceAll(c.args(), "\\\n", ""))
	values, dry := map[string]string{}, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || tool == "bugs-gc" && !strings.HasPrefix(arg, "-") {
			break
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		key, value, assigned := strings.Cut(strings.TrimPrefix(arg[1:], "-"), "=")
		switch {
		case key == "help" || key == "h":
			if !assigned || value == "true" {
				return none
			}
		case key != "" && key == deskDryFlags[tool]:
			dry = !assigned || trueWords[value]
		case deskValueFlags[key]:
			if !assigned {
				if i++; i >= len(args) {
					return nil
				}
				value = args[i]
			}
			values[key] = value
		}
	}
	switch {
	case dry:
		return none
	case tool == "deskboard":
		return slices.DeleteFunc([]string{values["out"], values["feedback-out"]}, func(f string) bool { return f == "" })
	case values["root"] != "":
		return []string{values["root"]}
	case tool == "bugs-gc":
		return c.here()
	}
	return none
}
