package board

import (
	"regexp"
	"slices"
	"strings"
)

// An admitted run takes variables away from its rows, so a row that reads one it never sets would be decided on an
// empty value. This finds out whether a command sets what it reads. It is a coarse lexer: in doubt the answer is no.

type bindKind int

const (
	bindShell    bindKind = iota // seen by the rest of the same shell
	bindExported                 // seen by child shells too
	bindPrefix                   // seen only by the one command it stands before
)

type setting struct {
	name     string
	kind     bindKind
	from, to int
	quote    int // the quoted child shell it was made in, or -1
}

func (b setting) covers(at, quote int) bool {
	switch {
	case at < b.from:
		return false
	case b.kind == bindExported:
		return true
	case b.kind == bindPrefix:
		return at < b.to && quote >= 0
	}
	return quote == b.quote
}

type quoted [2]int

func inSpan(spans []quoted, at int) int {
	return slices.IndexFunc(spans, func(s quoted) bool { return s[0] <= at && at < s[1] })
}

var (
	varRefRe    = regexp.MustCompile(`(?i:\$env:)([A-Za-z_][A-Za-z0-9_]*)|\$\{?[#!]?([A-Za-z_][A-Za-z0-9_]*)|%([A-Za-z_][A-Za-z0-9_]*)%`)
	assignRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	shellBlanks = " \t"
)

// bindsItself is whether every read of name in a command comes after the command set it, or has a default.
func bindsItself(command, name string) bool {
	all, quotes := bindings(command)
	own := slices.DeleteFunc(all, func(b setting) bool { return b.name != name })
	reads := 0
	for _, m := range varRefRe.FindAllStringSubmatchIndex(command, -1) {
		start, end := m[0], m[1]
		if m[4] < 0 {
			ref := command[start:end] // $env:NAME or %NAME%
			if strings.EqualFold(strings.Trim(ref[strings.LastIndex(ref, ":")+1:], "%"), name) {
				return false
			}
			continue
		}
		if command[m[4]:m[5]] != name {
			continue
		}
		reads++
		quote := inSpan(quotes, start)
		if strings.HasPrefix(command[start:], "${") && !strings.ContainsRune("#!", rune(command[start+2])) {
			if assigns, after, ok := defaultValue(command, end); ok {
				if assigns && !escaped(command, start) && inSpan(passing(command, quotes), start) < 0 {
					own = append(own, setting{name: name, from: after, quote: quote})
				}
				continue
			}
		}
		if !slices.ContainsFunc(own, func(b setting) bool { return b.covers(start, quote) }) {
			return false
		}
	}
	return reads > 0
}

// defaultValue reads the `:-x}` or `:=x}` after a name, which must give a value.
func defaultValue(command string, at int) (assigns bool, after int, ok bool) {
	op := at
	if strings.HasPrefix(command[op:], ":") {
		op++
	}
	if op >= len(command) || !in(command[op:op+1], "-", "=") {
		return false, 0, false
	}
	depth := 1
	for i := op + 1; i < len(command); i++ {
		switch command[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return command[op] == '=', i + 1, strings.Trim(command[op+1:i], "\"' \t") != ""
			}
		}
	}
	return false, 0, false
}

func escaped(command string, at int) bool {
	before := command[:at]
	return (len(before)-len(strings.TrimRight(before, `\`)))%2 == 1
}

// passing are the places where an assignment is lost at once: substitutions, subshells, pipelines and background jobs.
func passing(command string, quotes []quoted) []quoted {
	spans := passingIn(command, 0, len(command))
	for _, q := range quotes {
		spans = append(spans, passingIn(command, q[0]+1, q[1])...)
	}
	return spans
}

func passingIn(command string, lo, hi int) (spans []quoted) {
	start, piped := lo, false
	end := func(i int, lost bool) {
		if piped || lost {
			spans = append(spans, quoted{start, i})
		}
	}
	next := func(i int) byte {
		if i < hi {
			return command[i]
		}
		return 0
	}
	for i := lo; i < hi; {
		switch c := command[i]; c {
		case '\\':
			i += 2
		case '\'', '"':
			e, ok := quoteEnd(command, i)
			if !ok || e > hi {
				return append(spans, quoted{i, hi})
			}
			for k := i + 1; c == '"' && k < e-1; k++ {
				switch {
				case command[k] == '\\':
					k++
				case command[k] == '`' || command[k] == '(' && command[k-1] == '$':
					m := substitutionEnd(command, k, e-1)
					spans = append(spans, quoted{k, m})
					k = m - 1
				}
			}
			i = e
		case '`', '(':
			m := substitutionEnd(command, i, hi)
			spans = append(spans, quoted{i, m})
			i = m
		case '#':
			if i == lo || startsWord(command, i) {
				i = lineEnd(command, i, hi)
			} else {
				i++
			}
		case ';', '\n':
			end(i, false)
			i++
			start, piped = i, false
		case '&':
			both := next(i+1) == '&'
			if !both && (i > lo && command[i-1] == '>' || next(i+1) == '>') {
				i++
				continue
			}
			end(i, !both)
			if i++; both {
				i++
			}
			start, piped = i, false
		case '|':
			or := next(i+1) == '|'
			if or || next(i+1) == '&' {
				i++
			}
			end(i, !or)
			i++
			start, piped = i, true
		default:
			i++
		}
	}
	end(hi, false)
	return spans
}

func startsWord(command string, i int) bool {
	return i == 0 || strings.IndexByte(" \t;&|()\n", command[i-1]) >= 0
}

func lineEnd(command string, i, hi int) int {
	if nl := strings.IndexByte(command[i:hi], '\n'); nl >= 0 {
		return i + nl
	}
	return hi
}

// quoteEnd is just past the quote that closes the one at i.
func quoteEnd(command string, i int) (int, bool) {
	if command[i] != '"' {
		e := strings.IndexByte(command[i+1:], command[i])
		return i + e + 2, e >= 0
	}
	for i++; i < len(command); i++ {
		switch command[i] {
		case '\\':
			i++
		case '"':
			return i + 1, true
		}
	}
	return 0, false
}

func substitutionEnd(command string, at, hi int) int {
	if command[at] == '`' {
		if e, ok := quoteEnd(command, at); ok && e <= hi {
			return e
		}
		return hi
	}
	depth := 0
	for i := at; i < hi; i++ {
		switch command[i] {
		case '\\':
			i++
		case '\'', '"':
			e, ok := quoteEnd(command, i)
			if !ok || e > hi {
				return hi
			}
			i = e - 1
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return hi
}

// bindings are the assignments at the head of a command's simple commands, and its quoted child shells.
func bindings(command string) (all []setting, quotes []quoted) {
	depth, start, assigning := 0, true, true
	for i := 0; i < len(command); {
		if start {
			i = skipBlanks(command, i)
			if start = false; i >= len(command) {
				break
			}
			if depth == 0 && assigning {
				if next, found := headBindings(command, i); next > i {
					all = append(all, found...)
					i = next
					continue
				}
			}
		}
		switch c := command[i]; c {
		case '\\':
			i++
		case '\'', '"', '`':
			e, ok := quoteEnd(command, i)
			if !ok {
				if c == '\'' {
					quotes = append(quotes, quoted{i, len(command)})
				}
				return all, quotes
			}
			if c == '\'' {
				quotes = append(quotes, quoted{i, e})
			}
			i = e - 1
		case '#':
			if startsWord(command, i) {
				i = lineEnd(command, i, len(command))
				start, assigning = true, true
			}
		case ';', '\n':
			start, assigning = true, true
		case '&', '|':
			start, assigning = true, c == '&'
			if i+1 < len(command) && command[i+1] == c {
				i++
			}
		case '(':
			depth++
			start = true
		case ')':
			depth = max(depth-1, 0)
		}
		i++
	}
	return all, quotes
}

// headBindings reads `A=1 B=2`, `export A=1` or `env A=1` at the head of a command.
func headBindings(command string, i int) (int, []setting) {
	j, export, env := i, false, false
	for _, word := range []string{"export", "env"} {
		if rest, ok := strings.CutPrefix(command[i:], word); ok && rest != "" && strings.Contains(shellBlanks, rest[:1]) {
			export, env = word == "export", word == "env"
			j = skipBlanks(command, i+len(word))
		}
	}
	var found []setting
	for {
		m := assignRe.FindString(command[j:])
		if m == "" {
			break
		}
		end, ok := wordEnd(command, j+len(m))
		if !ok {
			return i, nil
		}
		found = append(found, setting{name: m[:len(m)-1], from: end, quote: -1})
		j = skipBlanks(command, end)
	}
	if len(found) == 0 {
		return i, nil
	}
	end, lasts := commandEnd(command, j)
	prefix := env || !export && end > j
	if !prefix && !lasts {
		return j, nil
	}
	for k := range found {
		switch b := &found[k]; {
		case prefix:
			b.kind, b.to = bindPrefix, end
		case export:
			b.kind = bindExported
		}
	}
	return j, found
}

// commandEnd is where a simple command ends, and whether what it set lasts beyond it.
func commandEnd(command string, i int) (int, bool) {
	for i < len(command) {
		switch command[i] {
		case ' ', '\t':
			i++
			continue
		case ';', '\n':
			return i, true
		case '&':
			return i, i+1 < len(command) && command[i+1] == '&'
		case '|', ')':
			return i, false
		case '#':
			if strings.Contains(shellBlanks, command[i-1:i]) {
				return i, true
			}
		}
		e, ok := wordEnd(command, i)
		if !ok {
			return len(command), false
		}
		i = max(e, i+1)
	}
	return i, true
}

func wordEnd(command string, i int) (int, bool) {
	depth := 0
	for i < len(command) {
		switch c := command[i]; c {
		case '\\':
			i++
		case '\'', '`', '"':
			e, ok := quoteEnd(command, i)
			if !ok {
				return 0, false
			}
			i = e - 1
		case '(', '{':
			depth++
		case ')', '}':
			if depth == 0 && c == ')' {
				return i, true
			}
			depth = max(depth-1, 0)
		case ' ', '\t', ';', '&', '|', '\n', '<', '>':
			if depth == 0 {
				return i, true
			}
		}
		i++
	}
	return min(i, len(command)), depth == 0
}

func skipBlanks(command string, i int) int {
	return len(command) - len(strings.TrimLeft(command[i:], shellBlanks))
}
