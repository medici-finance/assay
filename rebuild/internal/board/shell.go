package board

import (
	"cmp"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// word is one word or operator of a Verify command.
type word struct {
	text       string
	quoted, op bool
}

// command is one simple command of a line with the operators around it ("" at either end).
type command struct {
	words      []word
	prev, next string
}

// line is a Verify command split the way these checks read shell: words, `|`, `||`, `&&` and `;`.
type line struct {
	raw   string
	words []word
	parts []command // without empty commands
}

func readLine(s string) line {
	l := line{raw: s}
	var cur strings.Builder
	quoted, started := false, false
	flush := func() {
		if started {
			l.words = append(l.words, word{text: cur.String(), quoted: quoted})
			cur.Reset()
			quoted, started = false, false
		}
	}
	for i := 0; i < len(s); {
		rest := s[i:]
		op, width := "", 0
		for _, o := range [][2]string{{`\|\|`, "||"}, {`\||`, "||"}, {`\|`, "|"}, {"||", "||"}, {"|", "|"}, {";", ";"}, {"&&", "&&"}} {
			if strings.HasPrefix(rest, o[0]) {
				op, width = o[1], len(o[0])
				break
			}
		}
		switch c := s[i]; {
		case op != "":
			flush()
			l.words = append(l.words, word{text: op, op: true})
			i += width
		case c == ' ' || c == '\t' || c == '\n':
			flush()
			i++
		case c == '\'' || c == '"':
			started, quoted = true, true
			j := i + 1
			for j < len(s) && s[j] != c {
				if c == '"' && s[j] == '\\' && j+1 < len(s) {
					j++
				}
				j++
			}
			cur.WriteString(s[i+1 : min(j, len(s))])
			i = j + 1
		default:
			started = true
			cur.WriteByte(c)
			i++
		}
	}
	flush()
	var part command
	end := func(op string) {
		if len(part.words) > 0 {
			part.next = op
			l.parts = append(l.parts, part)
		}
		part = command{prev: op}
	}
	for _, w := range l.words {
		if w.op {
			end(w.text)
		} else {
			part.words = append(part.words, w)
		}
	}
	end("")
	return l
}

// body skips grouping and negation; negated is whether a `!` was among them.
func (c command) body() (words []word, negated bool) {
	words = c.words
	for len(words) > 0 && in(words[0].text, "{", "!", "(") {
		negated = negated || words[0].text == "!"
		words = words[1:]
	}
	return words, negated
}

var envAssignRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// argv drops leading variable assignments.
func (c command) argv() (out []string) {
	for _, w := range c.words {
		if len(out) > 0 || w.quoted || !envAssignRe.MatchString(w.text) {
			out = append(out, w.text)
		}
	}
	return out
}

func (c command) text() string { return strings.Join(c.argv(), " ") }

// grepUse is one grep in a line, with how it reads its patterns.
type grepUse struct {
	extended, perl, fixed, count bool
	negated, last                bool // last: its status is not piped onward
	patterns                     []string
}

func (l line) greps() (out []grepUse) {
	for _, c := range l.parts {
		words, negated := c.body()
		if len(words) == 0 || !in(words[0].text, "grep", "egrep", "fgrep", "ggrep") {
			continue
		}
		g := grepUse{extended: words[0].text == "egrep", fixed: words[0].text == "fgrep", negated: negated, last: c.next != "|"}
		var operands []string
		for j := 1; j < len(words); j++ {
			next := func() (s string, ok bool) {
				if j+1 < len(words) {
					j++
					return words[j].text, true
				}
				return "", false
			}
			w := words[j]
			switch {
			case !w.quoted && strings.HasPrefix(w.text, "--"):
				flag, val, given := strings.Cut(w.text[2:], "=")
				switch flag {
				case "extended-regexp":
					g.extended = true
				case "perl-regexp":
					g.perl = true
				case "fixed-strings":
					g.fixed = true
				case "count":
					g.count = true
				case "regexp":
					if !given {
						val, given = next()
					}
					if given {
						g.patterns = append(g.patterns, val)
					}
				case "file":
					if !given {
						next()
					}
				}
			case !w.quoted && strings.HasPrefix(w.text, "-") && len(w.text) > 1:
				for k, ch := range []byte(w.text[1:]) {
					g.extended = g.extended || ch == 'E'
					g.perl = g.perl || ch == 'P'
					g.fixed = g.fixed || ch == 'F'
					g.count = g.count || ch == 'c'
					if strings.IndexByte("efmABCdD", ch) < 0 {
						continue
					}
					arg := w.text[k+2:]
					if arg == "" {
						arg, _ = next()
					}
					if ch == 'e' {
						g.patterns = append(g.patterns, arg)
					}
					break
				}
			default:
				operands = append(operands, w.text)
			}
		}
		if len(g.patterns) == 0 && len(operands) > 0 {
			g.patterns = operands[:1]
		}
		out = append(out, g)
	}
	return out
}

// testSelector is a regular expression given to `go test`.
type testSelector struct{ flag, pattern string }

func (l line) testSelectors() (out []testSelector) {
	for _, c := range l.parts {
		words, _ := c.body()
		at := slices.IndexFunc(words, func(w word) bool { return w.text == "test" })
		if at < 1 || words[0].text != "go" {
			continue
		}
		for j := at + 1; j < len(words); j++ {
			if !strings.HasPrefix(words[j].text, "-") {
				continue
			}
			name, val, given := strings.Cut(strings.TrimLeft(words[j].text, "-"), "=")
			if !in(name, "run", "bench", "fuzz") || !given && j+1 >= len(words) {
				continue
			}
			if !given {
				j++
				val = words[j].text
			}
			out = append(out, testSelector{"-" + name, val})
		}
	}
	return out
}

// hasPipe looks for a pipe outside a bracket expression: an escaped one, or a bare one too.
func hasPipe(pattern string, bare bool) bool {
	inBracket := false
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; {
		case !inBracket && c == '[':
			inBracket = true
			j := i + 1
			if j < len(pattern) && pattern[j] == '^' {
				j++
			}
			if j < len(pattern) && pattern[j] == ']' {
				i = j
			}
		case inBracket && c == ']':
			inBracket = false
		case !inBracket && (bare && c == '|' || c == '\\' && i+1 < len(pattern) && pattern[i+1] == '|'):
			return true
		case c == '\\' && i+1 < len(pattern):
			i++
		}
	}
	return false
}

// statusHidden is whether `|| true` or its like makes the line succeed.
func (l line) statusHidden() bool {
	for i, w := range l.words {
		if w.op && w.text == "||" && i+1 < len(l.words) && in(l.words[i+1].text, "true", "echo", ":") {
			return true
		}
	}
	return false
}

// endsInTee is whether the last pipeline ends in tee, whose status is always its own.
func (l line) endsInTee() bool {
	at := 0
	piped := false
	for i, w := range l.words {
		if w.op {
			at, piped = i+1, w.text == "|"
		}
	}
	return piped && at < len(l.words) && l.words[at].text == "tee"
}

func (l line) runsGoRun() bool {
	for i, w := range l.words {
		if i > 0 && w.text == "run" && !w.op && l.words[i-1].text == "go" && !l.words[i-1].quoted {
			return true
		}
	}
	return false
}

// grepBeforePipe names a grep whose output a later stage of the final pipeline reads.
func (l line) grepBeforePipe() string {
	for i, c := range l.parts {
		if slices.ContainsFunc(l.parts[i:], func(p command) bool { return p.next != "" && p.next != "|" }) || c.next != "|" {
			continue
		}
		words, negated := c.body()
		if negated && c.prev != "|" {
			return ""
		}
		if len(words) == 0 {
			continue
		}
		name := words[0].text
		if name == "git" {
			argv := make([]string, len(words))
			for i, w := range words {
				argv[i] = w.text
			}
			if verb := gitVerb(argv); len(verb) == 0 || verb[0] != "grep" {
				continue
			}
			name = "git grep"
		}
		if in(name, "grep", "egrep", "fgrep", "ggrep", "git grep") {
			return name
		}
	}
	return ""
}

// gitVerb is a git command line from its verb on.
func gitVerb(argv []string) []string {
	i := 1
	for ; i < len(argv) && strings.HasPrefix(argv[i], "-"); i++ {
		if argv[i] == "-C" || argv[i] == "-c" {
			i++
		}
	}
	return argv[min(i, len(argv)):]
}

// unquoted blanks quoted text, keeping offsets.
func unquoted(s string) string {
	b := []byte(s)
	for i := 0; i < len(b); i++ {
		q := b[i]
		if q != '\'' && q != '"' {
			continue
		}
		j := i + 1
		for j < len(b) && b[j] != q {
			if q == '"' && b[j] == '\\' && j+1 < len(b) {
				j++
			}
			j++
		}
		for k := i; k < min(j+1, len(b)); k++ {
			b[k] = ' '
		}
		i = j
	}
	return string(b)
}

func addOnce(list *[]string, s string) {
	if !slices.Contains(*list, s) {
		*list = append(*list, s)
	}
}

var (
	placeholderWordRe = regexp.MustCompile(`<[^<>()$\n]{1,60}>`)
	movingRefRe       = regexp.MustCompile(`^(?:refs/(?:remotes|heads)/)?(?:[A-Za-z0-9._-]+/)?(?:main|master|develop|trunk|HEAD)$`)
)

func (l line) placeholders() (out []string) {
	bare := unquoted(l.raw)
	for _, m := range placeholderWordRe.FindAllStringIndex(bare, -1) {
		heredoc := m[0] > 0 && bare[m[0]-1] == '<'
		if last := bare[m[1]-2]; !heredoc && last != ' ' && last != '\t' {
			addOnce(&out, bare[m[0]:m[1]])
		}
	}
	if strings.Contains(bare, "…") {
		addOnce(&out, "…")
	}
	for i := range bare {
		if strings.HasPrefix(bare[i:], "...") && (i == 0 || bare[i-1] != '/') {
			addOnce(&out, "...")
			break
		}
	}
	return out
}

func movingRef(s string) bool {
	return s != "HEAD" && !strings.ContainsAny(s, "$`") && movingRefRe.MatchString(s)
}

// movingBases are the refs a comparison is made against that move under it.
func (l line) movingBases() (out []string) {
	if slices.ContainsFunc(l.words, func(w word) bool { return !w.op && strings.Contains(w.text, "merge-base") }) {
		return nil
	}
	for i, w := range l.words {
		var refs []string
		switch {
		case w.op || w.quoted:
		case strings.HasPrefix(w.text, "-"):
			name, val, given := strings.Cut(strings.TrimLeft(w.text, "-"), "=")
			if !in(name, "base", "since", "from", "against", "baseline") {
				continue
			}
			if !given && i+1 < len(l.words) && !l.words[i+1].op {
				val = l.words[i+1].text
			}
			refs = []string{val}
		case strings.Contains(w.text, ".."):
			sep := ".."
			if strings.Contains(w.text, "...") {
				sep = "..."
			}
			from, to, _ := strings.Cut(w.text, sep)
			refs = []string{from, to}
		}
		for _, r := range refs {
			if movingRef(r) {
				addOnce(&out, r)
			}
		}
	}
	return out
}

// gnuOnly pairs what a macOS shell reads differently with what to write instead.
var gnuOnly = map[string]string{
	"`<(…)` process substitution":    "pipe instead (`sed … | grep -cE …`) — BSD `grep` reads `/dev/fd/N` as EMPTY, so the row returns 0 matches with the content plainly present (#650, measured on desk-hardening/06 rows 1,4,5,6,7)",
	"`grep -P`":                      "use `grep -E`; BSD `grep` has no `-P` and exits 2 with a usage error",
	"`sed -i` with no backup suffix": "write `sed -i ''` (BSD requires the suffix argument; GNU accepts `-i ''` too), or `sed … > tmp && mv tmp file`",
	"`date -d`":                      "use `date -j -f` or compute the date in the tool under test",
	"`date --date`":                  "use `date -j -f` or compute the date in the tool under test",
	"`stat -c`":                      "use `wc -c < file` for a size, or `stat -f` guarded by an OS check",
	"`stat --format`":                "use `wc -c < file` for a size, or `stat -f` guarded by an OS check",
	"`readlink -f`":                  "use `cd \"$(dirname x)\" && pwd -P`, or `python3 -c 'import os,sys;print(os.path.realpath(sys.argv[1]))'`",
	"`xargs -r`":                     "guard the pipeline instead (`[ -s list ] && xargs …`); BSD `xargs` skips an empty input already",
	"`xargs --no-run-if-empty`":      "guard the pipeline instead (`[ -s list ] && xargs …`); BSD `xargs` skips an empty input already",
	"`sort -V`":                      "sort the fields explicitly (`sort -t. -k1,1n -k2,2n -k3,3n`)",
	"`tac`":                          "use `tail -r` guarded by an OS check, or reverse in the tool under test",
	"`mapfile`/`readarray`":          "read the lines with a `while read` loop; these are bash 4+ builtins and macOS ships bash 3.2",
}

func (l line) gnuOnly(greps []grepUse) (out []string) {
	if strings.Contains(unquoted(l.raw), "<(") {
		addOnce(&out, "`<(…)` process substitution")
	}
	if slices.ContainsFunc(greps, func(g grepUse) bool { return g.perl }) {
		addOnce(&out, "`grep -P`")
	}
	for _, c := range l.parts {
		words, _ := c.body()
		if len(words) == 0 || words[0].quoted {
			continue
		}
		name := words[0].text[strings.LastIndex(words[0].text, "/")+1:]
		switch name {
		case "tac":
			addOnce(&out, "`tac`")
		case "mapfile", "readarray":
			addOnce(&out, "`mapfile`/`readarray`")
		case "sed":
			for j, w := range words[1:] {
				if w.quoted || !strings.HasPrefix(w.text, "-i") {
					continue
				}
				if w.text != "-i" || j+2 >= len(words) || words[j+2] != (word{quoted: true}) {
					addOnce(&out, "`sed -i` with no backup suffix")
				}
				break
			}
		}
		for _, w := range words[1:] {
			flag, _, _ := strings.Cut(w.text, "=")
			label := "`" + name + " " + flag + "`"
			if gnuOnly[label] != "" && !w.quoted && in(name, "date", "stat", "readlink", "xargs", "sort") {
				addOnce(&out, label)
			}
		}
	}
	return out
}

func alwaysSucceeds(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	return in(argv[0], "true", ":", "/bin/true", "/usr/bin/true", "echo", "printf") ||
		argv[0] == "exit" && (len(argv) == 1 || len(argv) == 2 && argv[1] == "0")
}

// triviallyGreen is why no change to the tree could make the line fail, or "".
func (l line) triviallyGreen(declared []declaredPath) string {
	last, n := l.parts[len(l.parts)-1], len(l.parts)
	if n > 1 && l.parts[n-2].next == "||" && alwaysSucceeds(last.argv()) &&
		!slices.ContainsFunc(l.greps(), func(g grepUse) bool { return g.count }) {
		return fmt.Sprintf("it ends in `|| %s`, which turns every failure of the command before it into a pass", last.text())
	}
	var whys []string
	for _, c := range l.parts {
		argv := c.argv()
		switch {
		case alwaysSucceeds(argv):
			whys = append(whys, "`"+c.text()+"` exits 0 unconditionally")
		case searchesLog(argv) && c.next != "|":
			whys = append(whys, "`git log --grep` exits 0 whether or not any commit matches")
		case existenceTest(argv, declared):
			whys = append(whys, "`"+c.text()+"` only checks that a file this brief adds exists, not what it holds")
		default:
			return ""
		}
	}
	return strings.Join(whys, "; ")
}

func searchesLog(argv []string) bool {
	if len(argv) < 2 || argv[0] != "git" {
		return false
	}
	verb := gitVerb(argv)
	return len(verb) > 0 && verb[0] == "log" &&
		slices.ContainsFunc(verb, func(a string) bool { return a == "--grep" || strings.HasPrefix(a, "--grep=") })
}

func existenceTest(argv []string, declared []declaredPath) bool {
	if len(argv) == 0 || !in(argv[0], "test", "[", "[[") {
		return false
	}
	args := argv[1:]
	if argv[0] != "test" {
		if len(args) == 0 || !in(args[len(args)-1], "]", "]]") {
			return false
		}
		args = args[:len(args)-1]
	}
	if len(args) != 2 || !in(args[0], "-e", "-f", "-d", "-s") {
		return false
	}
	p := barePath(args[1])
	return slices.ContainsFunc(declared, func(d declaredPath) bool { return p == d.path || d.glob && globMatch(d.path, p) })
}

// quiet is whether a command's exit status is itself the assertion.
func (c command) quiet() bool {
	argv := c.argv()
	if len(argv) > 0 && argv[0] == "!" {
		argv = argv[1:]
	}
	if len(argv) == 0 {
		return false
	}
	has := func(short string, long ...string) bool {
		return slices.ContainsFunc(argv[1:], func(a string) bool {
			return in(a, long...) || short != "" && strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, short)
		})
	}
	switch argv[0] {
	case "test", "[", "[[":
		return true
	case "grep", "egrep", "fgrep":
		return has("q", "--quiet", "--silent")
	case "cmp":
		return has("s", "--silent", "--quiet")
	case "git":
		return len(argv) > 1 && argv[1] == "diff" && has("", "--quiet", "--exit-code")
	}
	return false
}

// unpinnedConsumers is why a `--consumers` command does not check one delivery against its base.
func (l line) unpinnedConsumers(expect string) string {
	detached := map[string]bool{}
	for _, c := range l.parts {
		argv := c.argv()
		if len(argv) == 0 || argv[0] == "echo" || argv[0] == "printf" {
			continue
		}
		if filepath.Base(argv[0]) == "git" {
			root, at := ".", slices.Index(argv, "--detach")
			for i, w := range argv[:len(argv)-1] {
				if w == "-C" {
					root = argv[i+1]
				}
			}
			if slices.Contains(argv, "checkout") && at >= 0 && at+1 < len(argv) && argv[at+1] != "" {
				detached[root] = true
			}
		}
		flags := map[string]string{"--root": "."}
		for i, w := range argv {
			for _, f := range []string{"--base", "--delivery", "--brief", "--root"} {
				if val, ok := strings.CutPrefix(w, f+"="); ok {
					flags[f] = val
				}
				if w == f && i+1 < len(argv) && !strings.HasPrefix(argv[i+1], "--") {
					flags[f] = argv[i+1]
				}
			}
		}
		switch {
		case !slices.Contains(argv, "--consumers"):
		case flags["--base"] == "":
			return "consumer command has no explicit --base (the default becomes HEAD on merged main)"
		case flags["--delivery"] != "" && flags["--brief"] == "":
			return "delivery command has no named --brief"
		case flags["--delivery"] == "" && !strings.Contains(strings.ToLower(expect), "pre-merge") && !detached[cmp.Or(flags["--root"], ".")]:
			return "consumer command has no immutable delivery snapshot (a fixed base alone still reads the latest tree and inherited claims)"
		}
	}
	return ""
}

// declaredPath is one path of a brief's `files:` line; dir is the fixed directory a glob starts with.
type declaredPath struct {
	path, dir string
	glob      bool
}

func declaredPaths(raw []string) (out []declaredPath) {
	for _, r := range raw {
		d := declaredPath{path: barePath(r)}
		if d.path == "" {
			continue
		}
		if i := strings.IndexAny(d.path, "*?[<{"); i >= 0 {
			d.glob = true
			d.dir = d.path[:max(strings.LastIndex(d.path[:i], "/"), 0)]
		}
		out = append(out, d)
	}
	return out
}

func barePath(s string) string {
	s = strings.Trim(strings.TrimSpace(s), "`'\"")
	if strings.HasPrefix(s, "-") {
		_, s, _ = strings.Cut(s, "=")
	}
	for strings.HasPrefix(s, "./") {
		s = s[2:]
	}
	if rest, ok := strings.CutPrefix(s, "../"); ok {
		if _, below, ok := strings.Cut(rest, "/"); ok {
			s = below
		}
	}
	if s != "..." {
		s = strings.TrimSuffix(s, "/...")
	}
	return strings.TrimSuffix(s, "/")
}

func globMatch(pattern, name string) bool {
	ok, err := path.Match(pattern, name)
	return err == nil && ok
}

func (d declaredPath) namedBy(p string) bool {
	under := func(a, dir string) bool { return dir != "" && dir != "." && strings.HasPrefix(a, dir+"/") }
	switch {
	case p == "" || p == ".":
		return false
	case p == "...":
		return strings.HasSuffix(d.path, ".go")
	case d.glob:
		return globMatch(d.path, p) || d.dir != "" && (p == d.dir || under(p, d.dir) || under(d.dir, p))
	case p == d.path || under(d.path, p) || under(p, d.path),
		strings.Contains(p, "/") && p[0] != '/' && strings.Contains("/"+d.path+"/", "/"+p+"/"),
		strings.ContainsAny(p, "*?[") && globMatch(p, d.path):
		return true
	}
	base := path.Base(d.path)
	return strings.Contains(base, ".") && path.Base(p) == base
}
