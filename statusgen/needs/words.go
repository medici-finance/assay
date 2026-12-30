package needs

import "strings"

// word is one word of a command as the shell would pass it on. live is the part of it in which
// variables count: everything outside single quotes. whole is text with the substitutions as they are
// written, of which the others have nothing.
type word struct {
	text, live, whole string
	tilde             bool // starts with an unquoted ~
}

// scanner splits a script into simple commands. It is no shell: it knows quotes, substitutions,
// here-documents and separators, which is what telling a call from a mention takes.
type scanner struct {
	s   string
	i   int
	out [][]word
	cut []int // where separators stand that no quote, bracket or substitution holds

	holes []string // words like <name>, which a reader should have filled in
	feeds bool     // a command reads another's output through <(...)
}

func commands(script string) [][]word {
	p := scanner{s: script}
	for p.i < len(p.s) {
		p.list(0)
	}
	return p.out
}

func (p *scanner) top(stop byte) {
	if stop == 0 {
		p.cut = append(p.cut, p.i)
	}
}

func (p *scanner) next(prefix string) bool { return strings.HasPrefix(p.s[p.i:], prefix) }

// list reads commands up to an unquoted stop, or to the end when stop is 0.
func (p *scanner) list(stop byte) {
	var cmd []word
	var w word
	var in bool // inside a word
	var docs []string
	add := func(s string, live bool) {
		in = true
		w.text += s
		w.whole += s
		if live {
			w.live += s
		}
	}
	substituted := func() bool {
		from := p.i
		is := p.substitution()
		w.whole += p.s[from:min(p.i, len(p.s))] // an open quote is read past the end
		return is
	}
	endWord := func() {
		if in {
			cmd = append(cmd, w)
		}
		w, in = word{}, false
	}
	end := func() {
		if endWord(); len(cmd) > 0 {
			p.out = append(p.out, cmd)
		}
		cmd = nil
	}
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case stop != 0 && c == stop:
			p.i++
			end()
			return
		case c == '\\' && p.i+1 < len(p.s):
			if p.s[p.i+1] != '\n' {
				add(p.s[p.i+1:p.i+2], false)
			}
			p.i += 2
		case c == '\'':
			n := strings.IndexByte(p.s[p.i+1:], '\'')
			if n < 0 {
				n = len(p.s) - p.i - 1
			}
			add(p.s[p.i+1:p.i+1+n], false)
			p.i = min(p.i+n+2, len(p.s))
		case c == '"':
			p.i++
			add("", true)
			for p.i < len(p.s) && p.s[p.i] != '"' {
				if p.s[p.i] == '\\' && p.i+1 < len(p.s) {
					p.i++
					if strings.IndexByte("$`\"\\\n", p.s[p.i]) < 0 {
						add(`\`, false) // here it quotes only those
					}
					add(p.s[p.i:p.i+1], false)
					p.i++
				} else if !substituted() {
					add(p.s[p.i:p.i+1], true)
					p.i++
				}
			}
			p.i++
		case substituted():
			in = true
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
			p.i++
		case c == '\n':
			end()
			p.top(stop)
			p.i++
			for _, d := range docs {
				p.skipDocument(d)
			}
			docs = nil
		case c == '#' && !in:
			if n := strings.IndexByte(p.s[p.i:], '\n'); n >= 0 {
				p.i += n
			} else {
				p.i = len(p.s)
			}
		case p.next("<<") && !p.next("<<<"):
			endWord()
			p.i += 2
			rest := strings.TrimLeft(p.s[p.i:], "- ")
			p.i = len(p.s) - len(rest)
			n := strings.IndexAny(rest, " \t\n;|&<>)")
			if n < 0 {
				n = len(rest)
			}
			docs = append(docs, strings.Trim(rest[:n], `'"\`))
			p.i += n
		case c == '&' && (p.i > 0 && strings.IndexByte("<>", p.s[p.i-1]) >= 0 || p.next("&>")):
			p.i++ // part of a redirection
		case c == '<' || c == '>':
			if h := p.hole(); h != "" {
				p.holes = append(p.holes, h)
			}
			p.feeds = p.feeds || p.next("<(")
			endWord()
			p.i++
		case c == '(':
			end()
			p.i++
			p.list(')')
		case c == ')': // the pattern of a case, which is no command
			w, in, cmd = word{}, false, nil
			p.i++
		case strings.IndexByte(";|&", c) >= 0:
			end()
			p.top(stop)
			p.i++
		default:
			w.tilde = w.tilde || c == '~' && !in
			add(p.s[p.i:p.i+1], true)
			p.i++
		}
	}
	end()
}

// substitution reads a $(...) or `...` here, whose commands run too.
func (p *scanner) substitution() bool {
	switch {
	case p.next("$(("):
		n := strings.Index(p.s[p.i:], "))")
		if n < 0 {
			n = len(p.s) - p.i - 2
		}
		p.i += n + 2
	case p.next("$("):
		p.i += 2
		p.list(')')
	case p.next("`"):
		n := strings.IndexByte(p.s[p.i+1:], '`')
		if n < 0 {
			n = len(p.s) - p.i - 1
		}
		sub := scanner{s: p.s[p.i+1 : p.i+1+n]}
		for sub.i < len(sub.s) {
			sub.list(0)
		}
		p.out, p.holes = append(p.out, sub.out...), append(p.holes, sub.holes...)
		p.feeds = p.feeds || sub.feeds
		p.i = min(p.i+n+2, len(p.s))
	default:
		return false
	}
	return true
}

// hole reads <words> here, unless it is two redirections, as in <in >out or <in>out.
func (p *scanner) hole() string {
	n := strings.IndexAny(p.s[p.i+1:], "<>()$\n")
	if n < 1 || n > 60 || p.s[p.i] != '<' || p.s[p.i+1+n] != '>' {
		return ""
	}
	in, after := p.s[p.i+1:p.i+1+n], p.s[p.i+n+2:]
	apart := p.i == 0 || strings.IndexByte(" \t\n;|&(0", p.s[p.i-1]) >= 0
	if strings.TrimSpace(in) != in || in[0] == '&' || apart && after != "" && strings.IndexByte(" \t\n;|&)", after[0]) < 0 {
		return ""
	}
	return "<" + in + ">"
}

func (p *scanner) skipDocument(end string) {
	for p.i < len(p.s) {
		line, _, more := strings.Cut(p.s[p.i:], "\n")
		if p.i += len(line); more {
			p.i++
		}
		if strings.TrimSpace(line) == end {
			return
		}
	}
}
