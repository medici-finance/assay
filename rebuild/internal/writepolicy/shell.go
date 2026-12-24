package writepolicy

import (
	"path"
	"regexp"
	"strings"
)

// quoting is a text with a copy of the same length in which everything inside quotes is blanked.
type quoting struct {
	text, unquoted string
	inQuote        []bool // whether each byte lies in quotes that an earlier byte opened
}

func readQuotes(cmd string) quoting {
	b, inQuote := []byte(cmd), make([]bool, len(cmd))
	var quote byte
	for i := 0; i < len(cmd); i++ {
		inQuote[i] = quote != 0
		switch {
		case quote != 0 && closesQuote(cmd, i, quote):
			quote = 0
		case quote != 0:
			b[i] = ' '
		case opensComment(cmd, i):
			i = lineEnd(cmd, i) - 1
		case opensQuote(cmd, i):
			quote = cmd[i]
		}
	}
	return quoting{cmd, string(b), inQuote}
}

// before is the part of the simple command around i that precedes it.
func (q quoting) before(i int) string {
	for j := i - 1; j >= 0; j-- {
		if c := q.unquoted[j]; strings.IndexByte(";&|({", c) >= 0 || c == '\n' && !escaped(q.unquoted, j) {
			return q.text[j+1 : i]
		}
	}
	return q.text[:i]
}

// after is the part of the simple command around i that follows it.
func (q quoting) after(i int) string {
	for j := i; j < len(q.text); j++ {
		if c := q.unquoted[j]; strings.IndexByte(";&|)", c) >= 0 || c == '\n' && !escaped(q.unquoted, j) {
			return q.text[i:j]
		}
	}
	return q.text[i:]
}

// shellText is one command line. Patterns are matched on a blanked copy, and words are cut from the original.
type shellText struct {
	quoting
	// executable is the text without comments, heredoc bodies and quoted words, but with quoted commands
	// (sh -c '...') and with the substitutions that expand inside quotes and heredocs.
	executable string
	cds        []cdCall
	policy     *Policy // against which directories and variables are read
}

func (p *Policy) readShell(cmd string) *shellText {
	s := &shellText{quoting: readQuotes(cmd), policy: p}
	s.executable = blankQuoted(s.blankHeredocs())
	s.cds = s.findCds()
	return s
}

func lineEnd(s string, i int) int {
	if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
		return i + n
	}
	return len(s)
}

func escaped(s string, i int) bool {
	n := 0
	for i--; i >= 0 && s[i] == '\\'; i-- {
		n++
	}
	return n%2 == 1
}

func opensComment(s string, i int) bool {
	return s[i] == '#' && (i == 0 || strings.IndexByte(" \t\n", s[i-1]) >= 0)
}

func opensQuote(s string, i int) bool { return (s[i] == '\'' || s[i] == '"') && !escaped(s, i) }

func closesQuote(s string, i int, quote byte) bool {
	return s[i] == quote && !(quote == '"' && escaped(s, i))
}

// substitution follows $(...) and `...` through text whose own quoting does not apply inside them.
type substitution struct {
	depth int
	quote byte
	tick  bool
}

func (u *substitution) open() bool { return u.tick || u.depth > 0 }

func (u *substitution) step(s string, i int) {
	c := s[i]
	switch {
	case u.tick:
		u.tick = c != '`' || escaped(s, i)
	case u.quote != 0:
		if c == u.quote && !escaped(s, i) {
			u.quote = 0
		}
	case c == '\'' || c == '"':
		u.quote = c
	case c == '(':
		u.depth++
	case c == ')':
		u.depth--
	}
}

// begin reports how many bytes at i open a substitution, 0 when none does.
func (u *substitution) begin(s string, i, end int) int {
	switch {
	case s[i] == '$' && i+1 < end && s[i+1] == '(' && !escaped(s, i):
		*u = substitution{depth: 1}
		return 2
	case s[i] == '`' && !escaped(s, i):
		u.tick = true
		return 1
	}
	return 0
}

const shells = `(sh|bash|zsh|dash|ksh|ash)`

var (
	reShellName  = regexp.MustCompile(`^([^\s;&|()]*/)?` + shells + `$`)
	reShellC     = regexp.MustCompile(`(^|[\s;&|(])(([^\s;&|()]*/)?` + shells + `\s+(-\S+\s+)*-[a-zA-Z]*c|eval)\s+$`)
	reHeredoc    = regexp.MustCompile(`<<-?\s*(['"]?)([A-Za-z_][A-Za-z0-9_]*)['"]?`)
	reAssignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
)

// blankHeredocs blanks heredoc bodies, but not one a shell reads, nor substitutions under an unquoted delimiter.
func (s *shellText) blankHeredocs() string {
	cmd := s.text
	blank := make([]bool, len(cmd))
	keep := make([]bool, len(cmd))
	for _, m := range reHeredoc.FindAllStringSubmatchIndex(cmd, -1) {
		line := strings.LastIndexByte(cmd[:m[0]], '\n') + 1
		if s.inQuote[m[0]] || s.commentBefore(line, m[0]) {
			continue
		}
		if words := strings.Fields(cmd[line:m[0]]); len(words) > 0 && reShellName.MatchString(bare(words[0])) {
			continue
		}
		start := lineEnd(cmd, m[1]) + 1
		if start > len(cmd) {
			continue
		}
		end := start
		for end < len(cmd) && strings.TrimSpace(cmd[end:lineEnd(cmd, end)]) != cmd[m[4]:m[5]] {
			end = min(lineEnd(cmd, end)+1, len(cmd))
		}
		var u substitution
		for i := start; i < end; i++ {
			blank[i] = true
			if quoted := m[3] > m[2]; quoted {
				continue
			}
			if u.open() {
				keep[i] = true
				u.step(cmd, i)
			} else if n := u.begin(cmd, i, end); n > 0 {
				keep[i] = true
				if n == 2 {
					i++
					blank[i], keep[i] = true, true
				}
			}
		}
	}
	b := []byte(cmd)
	for i := range b {
		if blank[i] && !keep[i] && b[i] != '\n' {
			b[i] = ' '
		}
	}
	return string(b)
}

func (s *shellText) commentBefore(line, i int) bool {
	for j := line; j < i; j++ {
		if s.unquoted[j] == '#' && (j == line || s.unquoted[j-1] == ' ' || s.unquoted[j-1] == '\t') {
			return true
		}
	}
	return false
}

// blankQuoted blanks comments and quoted text, except a quoted command and the substitutions in double quotes.
func blankQuoted(cmd string) string {
	b, quotes := []byte(cmd), readQuotes(cmd)
	var quote byte
	var u substitution
	keep, start := false, 0
	for i := 0; i < len(cmd); i++ {
		switch {
		case u.open():
			u.step(cmd, i)
		case quote != 0:
			if quote == '"' {
				if n := u.begin(cmd, i, len(cmd)); n > 0 {
					i += n - 1
					continue
				}
			}
			if closesQuote(cmd, i, quote) {
				quote = 0
			} else if !keep && cmd[i] != '\n' {
				b[i] = ' '
			}
		case opensComment(cmd, i):
			for end := lineEnd(cmd, i); i < end; i++ {
				b[i] = ' '
			}
			i--
		case opensQuote(cmd, i):
			quote, start = cmd[i], i
			keep = reShellC.MatchString(cmd[:i]) || startsCommand(quotes.before(i))
		}
	}
	if quote != 0 && !keep { // never closed: not a quotation after all
		copy(b[start:], cmd[start:])
	}
	return string(b)
}

var wrappers = wordSet("env nohup time command exec sudo nice stdbuf timeout xargs caffeinate arch setsid ionice")

func wordSet(s string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(s) {
		set[w] = true
	}
	return set
}

// bare drops the quotes around a word.
func bare(word string) string { return strings.Trim(word, `"'`) }

// startsCommand reports whether a command's words so far are only assignments, wrappers and flags.
func startsCommand(words string) bool {
	for _, w := range strings.Fields(words) {
		if w = bare(w); w != "" && !reAssignment.MatchString(w) && !wrappers[path.Base(w)] && !strings.HasPrefix(w, "-") {
			return false
		}
	}
	return true
}
