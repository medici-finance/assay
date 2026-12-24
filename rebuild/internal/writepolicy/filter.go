package writepolicy

import (
	"strings"
)

// ReadsOutsideGh reports whether a --jq or -q filter next to gh reads the environment or the clock, and not only the
// JSON it was given. It expands words the way a shell would, and follows commands into substitutions and quotes.
func ReadsOutsideGh(cmd string) bool {
	if !hasWord(cmd, "gh", true) {
		return false
	}
	f := filterScan{text: cmd, budget: 1<<16 + 8*len(cmd)}
	f.commands(cmd, 0, toEnd, 0)
	f.everyStart(cmd, 0)
	return f.found
}

const (
	maxNesting = 8
	// These bytes stand in a word for an expansion, whose value is unknown, and for the $ of $'...' and $"...".
	expanded     = "\x00"
	dollarQuoted = "\x01"
)

var dropStandIns = strings.NewReplacer(expanded, "", dollarQuoted, "")

// Where commands stops reading.
type stop int

const (
	toEnd stop = iota
	toParen
	oneFilter // after the first word, and the value of its flag
)

type filterScan struct {
	text   string
	found  bool
	budget int // of reading text again; when it is gone the whole text is judged as one filter
}

func (f *filterScan) spent() bool { return f.budget < 0 }

func (f *filterScan) spend(n int) bool {
	if !f.spent() {
		if f.budget -= n; f.spent() {
			f.found = f.found || readsOutside(f.text, false)
		}
	}
	return !f.spent()
}

// everyStart reads s again from every place a word could start, in case quoting was not what it seemed.
func (f *filterScan) everyStart(s string, depth int) {
	for p := 0; p < len(s) && !f.found && !f.spent(); p++ {
		if (p == 0 || strings.IndexByte(" \t\n;&|(", s[p-1]) >= 0) && strings.IndexByte("-'\"\\${", s[p]) >= 0 {
			f.spend(f.commands(s, p, oneFilter, depth) - p)
		}
	}
}

// commands reads commands from s[p:] and returns where it stopped.
func (f *filterScan) commands(s string, p int, until stop, depth int) int {
	if depth > maxNesting {
		f.found = f.found || readsOutside(s[min(p, len(s)):], false)
		return len(s)
	}
	parens := 0
	// value: the next word is a filter. plain: its flag was written without quotes or escapes.
	// again: after a redirection with "!" the word that follows may still be the target.
	value, plain, again, read := false, false, false, false
	for p < len(s) && !f.found {
		if until == oneFilter && read && !value {
			return p
		}
		c := s[p]
		switch {
		case c == ' ' || c == '\t':
			p++
		case strings.HasPrefix(s[p:], "\\\n"):
			p += 2
		case c == '<' || c == '>' || strings.HasPrefix(s[p:], "&>"):
			var bang bool
			p, bang = f.redirection(s, p, depth)
			again = again || bang
		case c == ')' && until == toParen && parens == 0:
			return p + 1
		case strings.IndexByte("\n;&|()", c) >= 0:
			if c == '(' {
				parens++
			} else if c == ')' {
				parens--
			}
			value, again = false, false
			p++
		default:
			w := f.word(s, p, depth)
			p, read = w.end, true
			if w.isDescriptor(s) {
				continue
			}
			wasValue := value
			if value {
				if w.quotes == 0 && strings.Trim(w.text, expanded) == "" {
					continue
				}
				value = again
				if w.brace || readsOutside(w.text, plain && w.plainFrom(0)) {
					f.found = true
					continue
				}
			}
			again = false
			filter, literal, next, isFlag := w.filterFlag()
			switch {
			case w.braceFlag():
				f.found = true
			case next:
				value, plain = true, w.quotes == 0 && w.exact
			case isFlag:
				f.found = readsOutside(filter, literal)
			case !wasValue:
				f.nested(w, depth)
			}
		}
	}
	return min(p, len(s))
}

// redirection reads an operator and its target. bang: "! " followed, which some shells read as part of the operator
// and others as the target.
func (f *filterScan) redirection(s string, p, depth int) (end int, bang bool) {
	for p < len(s) && strings.IndexByte("<>&|", s[p]) >= 0 {
		p++
	}
	if strings.HasPrefix(s[p:], "-") && strings.HasSuffix(s[:p], "<<") {
		p++
	}
	if bang = strings.HasPrefix(s[p:], "!"); bang {
		p++
	}
	if strings.HasPrefix(s[p:], "(") {
		return p, false
	}
	gap := p
	for p < len(s) {
		if s[p] == ' ' || s[p] == '\t' {
			p++
		} else if strings.HasPrefix(s[p:], "\\\n") {
			p += 2
		} else {
			break
		}
	}
	if p == len(s) || strings.IndexByte("\n;&|()<>", s[p]) >= 0 {
		return p, false
	}
	if bang && p > gap {
		return p, true
	}
	w := f.word(s, p, depth)
	f.nested(w, depth)
	return w.end, false
}

// nested reads the commands inside a word that was quoted or escaped.
func (f *filterScan) nested(w word, depth int) {
	if (w.quotes > 0 || !w.exact) && strings.ContainsAny(w.text, " \t\n;&|()<>`'\"\\$") && f.spend(len(w.text)) {
		f.commands(w.text, 0, toEnd, depth+1)
		f.everyStart(w.text, depth+1)
	}
}

type word struct {
	text   string
	end    int
	exact  bool // no escapes or $-quotes
	quotes int  // quoted parts
	first  int  // where in text the first of them starts, -1 without
	after  bool // something follows the last of them
	brace  bool // a brace expansion
}

// plainFrom reports whether text[at:] is one quoted string, or not quoted at all.
func (w word) plainFrom(at int) bool {
	return w.exact && (w.quotes == 0 || w.quotes == 1 && w.first == at && !w.after)
}

// isDescriptor recognises the 2 of 2>file and the {fd} of {fd}>file.
func (w word) isDescriptor(s string) bool {
	if w.quotes > 0 || !w.exact || w.end >= len(s) || s[w.end] != '<' && s[w.end] != '>' {
		return false
	}
	if n := len(w.text); n > 2 && w.text[0] == '{' && w.text[n-1] == '}' {
		return !strings.ContainsFunc(w.text[1:n-1], func(r rune) bool { return r >= 0x80 || !nameByte(byte(r)) }) &&
			(w.text[1] < '0' || w.text[1] > '9')
	}
	return strings.Trim(w.text, digits) == ""
}

// braceFlag reports a brace expansion that could produce a filter flag.
func (w word) braceFlag() bool {
	t := dropStandIns.Replace(w.text)
	return w.brace && (strings.HasPrefix(t, "-") || strings.HasPrefix(t, "{")) && strings.Contains(t, "-") &&
		(strings.Contains(t, "q") || strings.Contains(t, ".."))
}

// filterFlag reads --jq, -q or a cluster that ends in q. next: the filter is the next word.
func (w word) filterFlag() (filter string, literal, next, ok bool) {
	name := dropStandIns.Replace(w.text)
	at, ok := filterFlagEnd(name)
	if !ok || at == len(name) && !strings.HasSuffix(name, "=") {
		return "", false, ok, ok
	}
	if name == w.text {
		return w.text[at:], w.plainFrom(at), false, true
	}
	// The stand-ins moved the filter: count the other bytes up to it.
	for i, n := 0, 0; i < len(w.text); i++ {
		if n == at {
			return w.text[i:], false, false, true
		}
		if w.text[i] > dollarQuoted[0] {
			n++
		}
	}
	return "", false, false, true
}

func filterFlagEnd(w string) (at int, ok bool) {
	if strings.HasPrefix(w, "--") {
		return min(len("--jq="), len(w)), w == "--jq" || strings.HasPrefix(w, "--jq=")
	}
	if !strings.HasPrefix(w, "-") {
		return 0, false
	}
	for i := 1; i < len(w); i++ {
		if w[i] == 'q' {
			if strings.HasPrefix(w[i+1:], "=") {
				i++
			}
			return i + 1, true
		}
		if c := w[i] | 0x20; c < 'a' || c > 'z' {
			break
		}
	}
	return 0, false
}

func (f *filterScan) word(s string, p, depth int) word {
	var b strings.Builder
	w := word{exact: true, first: -1}
	quoted := func() {
		if w.first < 0 {
			w.first = b.Len()
		}
		w.quotes++
		w.after = false
	}
	opened, parted := false, false
	for p < len(s) {
		c := s[p]
		switch {
		case c == '\'':
			quoted()
			body, _, _ := strings.Cut(s[p+1:], "'")
			b.WriteString(body)
			p += len(body) + 2
		case strings.HasPrefix(s[p:], "$'"):
			quoted()
			w.exact = false
			b.WriteString(dollarQuoted)
			for p += 2; p < len(s) && s[p] != '\''; p++ {
				if s[p] == '\\' && p+1 < len(s) {
					p++
				}
				b.WriteByte(s[p])
			}
			p++
		case strings.HasPrefix(s[p:], `$"`):
			w.exact = false
			b.WriteString(dollarQuoted)
			p++
		case c == '"':
			quoted()
			p = f.doubleQuoted(&b, s, p+1, depth)
		case c == '\\':
			w.exact = false
			if p+1 < len(s) && s[p+1] != '\n' {
				b.WriteByte(s[p+1])
				w.after = w.quotes > 0
			}
			p += 2
		case expands(s[p:]):
			w.after = w.quotes > 0
			b.WriteString(expanded)
			p = f.expansion(s, p, false, depth)
		case strings.IndexByte(" \t\n;&|()<>", c) >= 0:
			w.text, w.end = b.String(), p
			return w
		default:
			switch {
			case c == '{':
				opened = true
			case opened && (c == ',' || strings.HasPrefix(s[p:], "..")):
				parted = true
			case parted && c == '}':
				w.brace = true
			}
			b.WriteByte(c)
			w.after = w.quotes > 0
			p++
		}
	}
	w.text, w.end = b.String(), len(s)
	return w
}

func (f *filterScan) doubleQuoted(b *strings.Builder, s string, p, depth int) int {
	for p < len(s) {
		switch {
		case s[p] == '"':
			return p + 1
		case strings.HasPrefix(s[p:], "\\\n"):
			p += 2
		case s[p] == '\\' && p+1 < len(s) && strings.IndexByte("\"\\$`", s[p+1]) >= 0:
			b.WriteByte(s[p+1])
			p += 2
		case expands(s[p:]):
			b.WriteString(expanded)
			p = f.expansion(s, p, true, depth)
		default:
			b.WriteByte(s[p])
			p++
		}
	}
	return p
}

func expands(s string) bool {
	return s[0] == '`' || s[0] == '$' && len(s) > 1 && (nameByte(s[1]) || strings.IndexByte("({?!#*@-$", s[1]) >= 0)
}

// expansion reads the commands of the expansion at p and returns where it ends.
func (f *filterScan) expansion(s string, p int, inDouble bool, depth int) int {
	if s[p] == '`' {
		var body strings.Builder
		for p++; p < len(s) && s[p] != '`'; p++ {
			if s[p] == '\\' && p+1 < len(s) && strings.IndexByte("`\\$", s[p+1]) >= 0 {
				p++
			}
			body.WriteByte(s[p])
		}
		f.commands(body.String(), 0, toEnd, depth+1)
		return p + 1
	}
	c := s[p+1]
	p += 2
	switch {
	case c == '(':
		return f.commands(s, p, toParen, depth+1)
	case c == '{':
		return f.parameter(s, p, inDouble, depth)
	case nameByte(c) && (c < '0' || c > '9'):
		for p < len(s) && nameByte(s[p]) {
			p++
		}
	}
	return p
}

// parameter reads up to the brace that closes ${...}.
func (f *filterScan) parameter(s string, p int, inDouble bool, depth int) int {
	quoted := false
	for open := 1; p < len(s) && open > 0; {
		switch c := s[p]; {
		case c == '\\':
			p++
		case c == '`' || strings.HasPrefix(s[p:], "$("):
			p = f.expansion(s, p, false, depth)
			continue
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '\'' && !inDouble:
			body, _, closed := strings.Cut(s[p+1:], "'")
			if !closed {
				return len(s)
			}
			p += len(body) + 1
		case c == '{':
			open++
		case c == '}':
			open--
		}
		p++
	}
	return p
}

// readsOutside reports whether a jq filter names env, $ENV, now, localtime or strflocaltime. With literal set, text
// inside its strings does not count.
func readsOutside(filter string, literal bool) bool {
	var outer []int // the paren depths of the strings around an interpolation
	depth, inString := 0, false
	for i := 0; i < len(filter); i++ {
		c := filter[i]
		switch {
		case inString && c == '\\':
			i++
			if strings.HasPrefix(filter[i:], "(") {
				outer, depth, inString = append(outer, depth), 0, false
			}
		case inString:
			inString = c != '"'
		case literal && (c == '\\' || c == '#'):
			return readsOutside(filter, false)
		case literal && c == '"':
			inString = true
		case literal && c == '(':
			depth++
		case literal && c == ')':
			if n := len(outer); depth == 0 && n > 0 {
				depth, outer, inString = outer[n-1], outer[:n-1], true
			} else {
				depth--
			}
		case nameByte(c) && (c < '0' || c > '9'):
			start := i
			for i+1 < len(filter) && nameByte(filter[i+1]) {
				i++
			}
			if outsideName(filter[:start], filter[start:i+1]) {
				return true
			}
		}
	}
	return false
}

func nameByte(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c|0x20 && c|0x20 <= 'z'
}

func outsideName(before, name string) bool {
	switch {
	case strings.HasSuffix(before, "$"):
		return name == "ENV"
	case strings.HasSuffix(before, dollarQuoted) && name == "ENV":
		return true
	case strings.HasSuffix(before, ".") && !strings.HasSuffix(before, ".."):
		return false
	}
	return name == "env" || name == "now" || name == "localtime" || name == "strflocaltime"
}
