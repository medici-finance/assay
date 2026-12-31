package writepolicy

import "strings"

// --- strict shell recognizer ---
//
// shParse reads a Bash command's whole text as a list of simple commands, or
// reports false. It is a recognizer, not a lexer that recovers: earlier guards
// that skipped over a construct they did not model were each tricked by a shell
// that ended the construct somewhere else (#4837 rounds 3 to 7). Here every byte
// of the text must be part of a form this file lists, in a spelling sh, dash,
// bash 3.2, bash 5 and zsh read the same way. One byte outside that and there is
// no answer, and callers keep the refusal they had.
//
// Not listed, so never read: backquotes, `$'…'`, `$"…"`, `${…}` other than
// `${name}` and `${name:-plain}`, arithmetic, a backslash outside double quotes other than a line
// continuation between words, `(` outside `$(…)`, functions, `case`, background
// `&`, `&>`, `>|`, `<<-`, brace and bracket expansion, arrays, `+=`, a carriage
// return or any other control byte, and a non-ASCII letter outside quotes.

// shSeg is one piece of a word.
type shSeg struct {
	lit    string // literal text with its quotes taken out
	quoted bool   // inside single or double quotes
	name   string // a variable, when not ""
	def    string // the text after `:-`, in `${name:-text}`
	hasDef bool
	sub    []shCmd
	isSub  bool // a command substitution holding sub
	tilde  bool // a leading unquoted `~`
	glob   bool // unquoted text holding `*` or `?`
}

type shWord struct {
	segs     []shSeg
	pos, end int // byte offsets in the text
}

// literal returns the word's text when nothing in it is expanded.
func (w shWord) literal() (string, bool) {
	var b strings.Builder
	for _, g := range w.segs {
		if g.name != "" || g.isSub || g.tilde || g.glob {
			return "", false
		}
		b.WriteString(g.lit)
	}
	return b.String(), true
}

// bare returns the word's text when it is written with no quote or expansion.
func (w shWord) bare() string {
	if len(w.segs) == 1 && !w.segs[0].quoted {
		s, _ := w.literal()
		return s
	}
	return ""
}

type shAssign struct {
	name  string
	value shWord
}

// shRedir is one redirection. For `<<` body holds the heredoc text; for a
// descriptor copy (`2>&1`) op is ">&" and target the descriptor.
type shRedir struct {
	op, fd string
	target shWord
	body   *string // a heredoc's body
}

// shCmd is one simple command, or the closing word of a compound one.
type shCmd struct {
	opens      []string // reserved words before it: if, then, do, {, !, …
	closes     string   // fi, done or }, when it is one of those
	assigns    []shAssign
	words      []shWord
	redirs     []shRedir
	join, next string // the operator before and after: "", ";", "&&", "||", "|"
}

const (
	shMaxText  = 256 << 10
	shMaxDepth = 3
)

type shParser struct {
	s       string
	i       int
	bad     bool
	depth   int
	within  bool    // inside a substitution that is itself in double quotes
	heredoc *string // the heredoc whose body starts at the next newline
	delim   string
	plain   bool // an unquoted delimiter: the body is expanded by the shell
}

// shParse returns the commands of s, and whether all of s was read.
func shParse(s string) ([]shCmd, bool) {
	if len(s) > shMaxText || !shBytes(s) {
		return nil, false
	}
	p := &shParser{s: s}
	cmds := p.list()
	if p.bad || p.i != len(s) || p.heredoc != nil || !shBalanced(cmds) {
		return nil, false
	}
	return cmds, true
}

// shBytes reports whether s holds only tab, newline, printable ASCII and other
// valid characters that no reader takes as a blank, a control or a direction mark.
func shBytes(s string) bool {
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r >= 0x20 && r <= 0x7e:
		case r <= 0xa0, r == 0xad, r == 0xfffd, r == 0xfeff, r == 0x1680, r == 0x3000,
			r >= 0x2000 && r <= 0x200f, r >= 0x2028 && r <= 0x202f, r >= 0x205f && r <= 0x206f,
			r >= 0xe000 && r <= 0xf8ff, r >= 0xe0000:
			return false
		}
	}
	return true
}

func (p *shParser) fail() { p.bad = true; p.i = len(p.s) }

func (p *shParser) peek(t string) bool { return strings.HasPrefix(p.s[p.i:], t) }

// blanks steps past blanks and line continuations. A continuation counts only
// between words, with text after it: elsewhere a shell joins two words or, at the
// end of its input, drops it.
func (p *shParser) blanks() {
	for p.i < len(p.s) {
		switch {
		case p.s[p.i] == ' ' || p.s[p.i] == '\t':
			p.i++
		case p.peek("\\\n"):
			if p.i == 0 || p.i+2 >= len(p.s) || strings.IndexByte(" \t", p.s[p.i-1]) < 0 || p.s[p.i+2] == '\n' || p.s[p.i+2] == '\\' || p.s[p.i+2] == '#' {
				p.fail()
				return
			}
			p.i += 2
		default:
			return
		}
	}
}

// list reads commands to the end of the text, or to the `)` of a substitution.
func (p *shParser) list() []shCmd {
	var out []shCmd
	join, need := "", false
	sep := func(op string) {
		if len(out) == 0 || out[len(out)-1].next != "" {
			p.fail()
			return
		}
		out[len(out)-1].next, join, need = op, op, op != ";"
	}
	for !p.bad {
		p.blanks()
		if p.i >= len(p.s) {
			break
		}
		switch c := p.s[p.i]; {
		case c == ')' && p.depth > 0:
			if need || len(out) == 0 {
				p.fail()
			}
			return out
		case c == '#' && p.depth == 0:
			// A comment ends at the newline in every non-interactive shell.
			if n := strings.IndexByte(p.s[p.i:], '\n'); n >= 0 {
				p.i += n
			} else {
				p.i = len(p.s)
			}
		case c == '\n' && p.depth == 0:
			p.i++
			if p.heredoc != nil && !p.readHeredoc() {
				p.fail()
			}
			if !need && len(out) > 0 {
				out[len(out)-1].next, join = ";", ";"
			}
		case p.peek("&&") || p.peek("||"):
			op := p.s[p.i : p.i+2]
			p.i += 2
			sep(op)
		case c == '|':
			p.i++
			if p.i < len(p.s) && p.s[p.i] == '&' {
				p.fail()
			}
			sep("|")
		case c == ';':
			p.i++
			sep(";")
		case strings.IndexByte("&()", c) >= 0:
			p.fail()
		default:
			cmd := p.command()
			cmd.join = join
			if len(out) > 0 && out[len(out)-1].next == "" {
				p.fail()
			}
			out = append(out, cmd)
			need = false
		}
	}
	if need {
		p.fail()
	}
	return out
}

var (
	shOpeners = map[string]bool{"if": true, "while": true, "until": true, "then": true, "do": true, "else": true, "elif": true, "!": true, "{": true}
	shClosers = map[string]bool{"fi": true, "done": true, "}": true}
	// shUnread: words that start a form this file does not read.
	shUnread = map[string]bool{"case": true, "esac": true, "select": true, "function": true, "time": true,
		"coproc": true, "repeat": true, "foreach": true, "end": true, "always": true, "nocorrect": true, "noglob": true, "-": true}
)

// command reads one simple command, up to the operator after it.
func (p *shParser) command() shCmd {
	var c shCmd
	for !p.bad {
		p.blanks()
		if p.i >= len(p.s) || strings.IndexByte("\n;&|)", p.s[p.i]) >= 0 || p.s[p.i] == '#' {
			break
		}
		if p.redirection(&c) {
			continue
		}
		if len(c.words) == 0 && len(c.redirs) == 0 && c.closes == "" {
			if len(c.assigns) == 0 {
				if t := p.token(); shOpeners[t] {
					c.opens = append(c.opens, t)
					p.i += len(t)
					if t != "!" {
						p.lines()
					}
					continue
				} else if shClosers[t] {
					if len(c.opens) > 0 {
						p.fail()
					}
					c.closes = t
					p.i += len(t)
					continue
				} else if shUnread[t] {
					p.fail()
					break
				}
			}
			if n := shNameLen(p.s[p.i:]); n > 0 && p.i+n < len(p.s) && p.s[p.i+n] == '=' {
				a := shAssign{name: p.s[p.i : p.i+n]}
				p.i += n + 1
				a.value = p.word(true)
				c.assigns = append(c.assigns, a)
				continue
			}
		}
		if c.closes != "" {
			p.fail()
			break
		}
		c.words = append(c.words, p.word(false))
	}
	return c
}

// lines steps past the blanks, comments and newlines that may follow a reserved word.
func (p *shParser) lines() {
	for !p.bad {
		p.blanks()
		if p.depth > 0 || p.heredoc != nil || p.i >= len(p.s) || p.s[p.i] != '\n' && p.s[p.i] != '#' {
			return
		}
		if n := strings.IndexByte(p.s[p.i:], '\n'); n >= 0 {
			p.i += n + 1
		} else {
			p.i = len(p.s)
		}
	}
}

// token returns the text up to the next blank or operator.
func (p *shParser) token() string {
	t := p.s[p.i:]
	if strings.HasPrefix(t, `\;`) && (len(t) == 2 || strings.IndexByte(" \t\n;|)", t[2]) >= 0) {
		return t[:2]
	}
	if n := strings.IndexAny(t, " \t\n;&|<>()"); n >= 0 {
		t = t[:n]
	}
	return t
}

// shWordByte reports whether c is itself, unquoted, in every shell; `*` and `?` are
// marked as patterns.
func shWordByte(c byte) bool { return shNameByte(c) || strings.IndexByte("-./:,@%+=*?", c) >= 0 }

func shNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z'
}

// shNameLen is the length of the variable name s starts with, or 0.
func shNameLen(s string) int {
	n := 0
	for n < len(s) && shNameByte(s[n]) && (n > 0 || s[n] > '9') {
		n++
	}
	return n
}

// redirection reads one redirection at p, if there is one.
func (p *shParser) redirection(c *shCmd) bool {
	j := p.i
	for j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
		j++
	}
	if j >= len(p.s) || p.s[j] != '<' && p.s[j] != '>' {
		return false
	}
	if j > p.i+1 {
		p.fail() // the shells differ on a descriptor above 9
		return true
	}
	r := shRedir{fd: p.s[p.i:j]}
	p.i = j
	switch {
	case p.peek("<<<"):
		r.op, p.i = "<<<", p.i+3
	case p.peek("<<"):
		p.i += 2
		p.blanks()
		quoted := p.i < len(p.s) && (p.s[p.i] == '\'' || p.s[p.i] == '"')
		w := p.word(false)
		d, ok := w.literal()
		if !ok || p.bad || p.depth > 0 || p.heredoc != nil || len(w.segs) != 1 || r.fd != "" ||
			d == "" || strings.Trim(d, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_") != "" {
			p.fail()
			return true
		}
		r.op, r.body = "<<", new(string)
		p.delim, p.plain, p.heredoc = d, !quoted, r.body
		c.redirs = append(c.redirs, r)
		return true
	case p.peek(">&") || p.peek("<&"):
		p.i += 2
		if r.fd == "0" || p.i >= len(p.s) || p.s[p.i] != '1' && p.s[p.i] != '2' || len(p.token()) != 1 {
			p.fail()
			return true
		}
		r.op, r.target = ">&", shWord{segs: []shSeg{{lit: p.s[p.i : p.i+1]}}}
		p.i++
		c.redirs = append(c.redirs, r)
		return true
	case p.peek(">>"):
		r.op, p.i = ">>", p.i+2
	case p.peek(">|") || p.peek("<>") || p.peek(">!"):
		p.fail()
		return true
	default:
		r.op, p.i = p.s[p.i:p.i+1], p.i+1
	}
	p.blanks()
	if p.i >= len(p.s) || strings.IndexByte("\n;&|<>()#!", p.s[p.i]) >= 0 {
		p.fail()
		return true
	}
	r.target = p.word(false)
	c.redirs = append(c.redirs, r)
	return true
}

// readHeredoc steps past the body that starts at p: every line up to one that is
// the delimiter exactly. An unquoted delimiter's body may hold no byte the shell
// would expand.
func (p *shParser) readHeredoc() bool {
	out := p.heredoc
	p.heredoc = nil
	start := p.i
	for p.i < len(p.s) {
		line := p.s[p.i:]
		n := strings.IndexByte(line, '\n')
		if n >= 0 {
			line = line[:n]
		}
		if line == p.delim {
			*out = p.s[start:p.i]
			p.i += len(line)
			return !p.plain || !strings.ContainsAny(*out, "$`\\")
		}
		if n < 0 {
			return false
		}
		p.i += n + 1
	}
	return false
}

// word reads one word at p. In an assignment's value the word may be empty.
func (p *shParser) word(value bool) shWord {
	w := shWord{pos: p.i}
	lit := func(s string, quoted bool) {
		g := shSeg{lit: s, quoted: quoted, glob: !quoted && strings.ContainsAny(s, "*?")}
		if n := len(w.segs); n > 0 && !quoted && w.segs[n-1].name == "" && !w.segs[n-1].isSub && !w.segs[n-1].quoted && !w.segs[n-1].tilde {
			w.segs[n-1].lit += s
			w.segs[n-1].glob = w.segs[n-1].glob || g.glob
			return
		}
		w.segs = append(w.segs, g)
	}
	switch t := p.token(); t {
	case "=", "==", "!=", "!", "[", "]", "[[", "]]", "{}", `\;`:
		// `{}` and `\;`, each a word of its own, are find's and xargs' marks.
		if !value {
			p.i += len(t)
			lit(strings.TrimPrefix(t, `\`), t == `\;`)
			w.end = p.i
			return w
		}
	}
	for !p.bad && p.i < len(p.s) {
		switch c := p.s[p.i]; {
		case strings.IndexByte(" \t\n;&|<>()", c) >= 0:
			w.end = p.i
			if len(w.segs) == 0 && !value {
				p.fail()
			}
			return w
		case c == '\'':
			n := strings.IndexByte(p.s[p.i+1:], '\'')
			if n < 0 || !p.quotedText(p.s[p.i+1:p.i+1+n]) {
				p.fail()
				break
			}
			lit(p.s[p.i+1:p.i+1+n], true)
			if p.i += n + 2; p.i < len(p.s) && p.s[p.i] == '\'' {
				p.fail() // zsh's RC_QUOTES reads '' as a quote
			}
		case c == '"':
			p.i++
			p.double(&w)
		case c == '$':
			p.expansion(&w, false)
		case c == '~' && p.i == w.pos:
			if p.i+1 < len(p.s) && strings.IndexByte("/ \t\n;&|", p.s[p.i+1]) < 0 {
				p.fail()
				break
			}
			w.segs = append(w.segs, shSeg{tilde: true})
			p.i++
		case c == '~':
			// A revision such as HEAD~2.
			if p.i+1 >= len(p.s) || p.s[p.i+1] < '0' || p.s[p.i+1] > '9' || !shNameByte(p.s[p.i-1]) {
				p.fail()
				break
			}
			lit("~", false)
			p.i++
		case c == '^':
			// A revision such as HEAD^.
			if p.i == w.pos || p.i+1 < len(p.s) && strings.IndexByte(" \t\n;&|)", p.s[p.i+1]) < 0 {
				p.fail()
				break
			}
			lit("^", false)
			p.i++
		case c == '=' && p.i == w.pos:
			p.fail() // zsh reads =name as the path of a command
		case shWordByte(c):
			n := p.i + 1
			for n < len(p.s) && shWordByte(p.s[n]) {
				n++
			}
			lit(p.s[p.i:n], false)
			p.i = n
		default:
			p.fail()
		}
	}
	w.end = p.i
	if len(w.segs) == 0 && !value {
		p.fail()
	}
	return w
}

// quotedText reports whether quoted text may stand where p is. Beside a pending
// heredoc a newline would leave its body's start unclear, and inside a
// substitution bash 3.2 counts parentheses in places the others do not.
func (p *shParser) quotedText(t string) bool {
	if p.heredoc != nil && strings.Contains(t, "\n") {
		return false
	}
	if p.depth == 0 {
		return true
	}
	open := 0
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '(':
			open++
		case ')':
			if open--; open < 0 {
				return false
			}
		case '\n', '#':
			return false
		}
	}
	return open == 0
}

// double reads a double-quoted piece from just past its opening quote.
func (p *shParser) double(w *shWord) {
	var b strings.Builder
	before := len(w.segs)
	flush := func(end bool) {
		if b.Len() > 0 || end && len(w.segs) == before {
			w.segs = append(w.segs, shSeg{lit: b.String(), quoted: true})
			b.Reset()
		}
	}
	for !p.bad && p.i < len(p.s) {
		switch c := p.s[p.i]; {
		case c == '"':
			if !p.quotedText(b.String()) {
				p.fail()
				return
			}
			flush(true)
			p.i++
			return
		case c == '`':
			p.fail()
		case c == '\\':
			if p.i+1 >= len(p.s) || p.s[p.i+1] == '\n' {
				p.fail()
				return
			}
			if strings.IndexByte("\"\\$`", p.s[p.i+1]) >= 0 {
				if p.within {
					p.fail() // bash 3.2 takes the escape at the outer level
					return
				}
				b.WriteByte(p.s[p.i+1])
			} else {
				b.WriteString(p.s[p.i : p.i+2])
			}
			p.i += 2
		case c == '$' && p.i+1 < len(p.s) && strings.IndexByte("\" |)", p.s[p.i+1]) >= 0:
			b.WriteByte(c) // a `$` no shell expands, as at the end of a pattern
			p.i++
		case c == '$':
			if !p.quotedText(b.String()) {
				p.fail()
				return
			}
			flush(false)
			p.expansion(w, true)
		default:
			b.WriteByte(c)
			p.i++
		}
	}
	p.fail()
}

// expansion reads `$name`, `${name}`, `$?`, `$#`, `$$`, `$!` or `$(…)` at p.
func (p *shParser) expansion(w *shWord, quoted bool) {
	t := p.s[p.i+1:]
	switch {
	case t == "":
		p.fail()
	case strings.HasPrefix(t, "(("):
		p.fail()
	case t[0] == '(':
		if quoted && p.depth == 0 && p.messageBody(w) {
			return
		}
		if p.depth >= shMaxDepth || p.heredoc != nil {
			p.fail()
			return
		}
		within := p.within
		p.within = within || quoted
		p.depth++
		p.i += 2
		cmds := p.list()
		p.depth--
		p.within = within
		if p.bad || p.i >= len(p.s) || p.s[p.i] != ')' {
			p.fail()
			return
		}
		p.i++
		w.segs = append(w.segs, shSeg{isSub: true, sub: cmds, quoted: quoted})
	case t[0] == '{':
		n := shNameLen(t[1:])
		g, end := shSeg{name: t[1 : n+1], quoted: quoted}, n+1
		if n > 0 && strings.HasPrefix(t[end:], ":-") {
			for end += 2; end < len(t) && (shNameByte(t[end]) || strings.IndexByte("/.-", t[end]) >= 0); end++ {
			}
			g.def, g.hasDef = t[n+3:end], true
		}
		if n == 0 || end >= len(t) || t[end] != '}' {
			p.fail()
			return
		}
		w.segs = append(w.segs, g)
		p.i += end + 2
	case shNameLen(t) > 0:
		n := shNameLen(t)
		if n < len(t) && (t[n] == '[' || t[n] >= 0x80) {
			p.fail() // a subscript, or a letter zsh may read into the name
			return
		}
		if n < len(t) && t[n] == ':' && !quoted {
			p.fail() // a zsh modifier
			return
		}
		if n+1 < len(t) && t[n] == ':' && t[n+1] != ' ' && t[n+1] != '/' && t[n+1] != '"' {
			p.fail()
			return
		}
		w.segs = append(w.segs, shSeg{name: t[:n], quoted: quoted})
		p.i += n + 1
	case strings.IndexByte("?#$!", t[0]) >= 0:
		if len(t) > 1 && strings.IndexByte(" \t\n;\"", t[1]) < 0 {
			p.fail()
			return
		}
		w.segs = append(w.segs, shSeg{name: t[:1], quoted: quoted})
		p.i += 2
	default:
		p.fail()
	}
}

// messageBody reads the one heredoc form allowed inside a substitution, the
// message idiom `"$(cat <<'EOF' … EOF )"` with the body on its own lines. The
// body may hold none of the bytes over which bash 3.2 ends the substitution
// elsewhere.
func (p *shParser) messageBody(w *shWord) bool {
	const head = "$(cat <<'"
	if p.heredoc != nil || !p.peek(head) {
		return false
	}
	t := p.s[p.i+len(head):]
	n := shNameLen(t)
	if n == 0 || !strings.HasPrefix(t[n:], "'\n") {
		return false
	}
	delim, rest := t[:n], t[n+2:]
	end := strings.Index("\n"+rest, "\n"+delim+"\n)\"")
	if end < 0 {
		return false
	}
	body := rest[:end]
	if strings.ContainsAny(body, "'\"`\\$()#") || strings.Contains("\n"+body, "\n"+delim+"\n") {
		return false
	}
	w.segs = append(w.segs, shSeg{lit: body, quoted: true})
	p.i += len(head) + n + 2 + end + len(delim) + len("\n)")
	return true
}

// shBalanced reports whether the reserved words of cmds nest: if…then…fi,
// while…do…done, for…do…done and {…}, each closed by its own word.
func shBalanced(cmds []shCmd) bool {
	var st []string
	top := func(want string) bool { return len(st) > 0 && st[len(st)-1] == want }
	for _, c := range cmds {
		for i, o := range c.opens {
			switch o {
			case "if":
				st = append(st, "if")
			case "while", "until":
				st = append(st, "while")
			case "{":
				st = append(st, "{")
			case "then":
				if !top("if") {
					return false
				}
				st[len(st)-1] = "then"
			case "elif":
				if !top("then") {
					return false
				}
				st[len(st)-1] = "if"
			case "else":
				if !top("then") {
					return false
				}
				st[len(st)-1] = "else"
			case "do":
				if !top("while") {
					return false
				}
				st[len(st)-1] = "do"
			case "!":
				if i != len(c.opens)-1 || c.join == "|" {
					return false
				}
			}
		}
		if len(c.words) > 0 && c.words[0].bare() == "for" {
			st = append(st, "while")
		}
		switch c.closes {
		case "fi":
			if !top("then") && !top("else") {
				return false
			}
			st = st[:len(st)-1]
		case "done":
			if !top("do") {
				return false
			}
			st = st[:len(st)-1]
		case "}":
			if !top("{") {
				return false
			}
			st = st[:len(st)-1]
		}
		if c.closes == "" && len(c.words) == 0 && len(c.assigns) == 0 {
			return false // a reserved word or a redirection with no command
		}
	}
	return len(st) == 0
}
