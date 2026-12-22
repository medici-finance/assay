package main

import (
	"regexp"
	"strings"
)

// baseAbsent is the fail-first state of a row that could not run at base but
// whose pass structurally needs the PASS line of a Go test the base tree does
// not name (#7516 case 1). A Go test that does not exist cannot print its own
// `--- PASS:` line, so the row cannot pass at base whatever stopped it running
// there. The closure gate reads it as red; the base-binding checks still apply.
//
// It is never assigned to a row the base run produced a result for: only an
// `unproven` result is examined, and only when both checks below hold.
const baseAbsent = "absent"

// absentPassLineRe is the one grep pattern that ties a row's pass to one named
// test: `--- PASS: <name>` with at most the trailing space that keeps subtests out.
var absentPassLineRe = regexp.MustCompile(`^--- PASS: (Test[A-Za-z0-9_]*) ?$`)

// absentEnvOK is the environment a `go test` in the shape may set, and the
// values each may take. Any other key (GOFLAGS can carry -exec) or value (a
// GOWORK file of the row's choosing) keeps the row unproven.
var absentEnvOK = map[string]*regexp.Regexp{
	"GOWORK":      regexp.MustCompile(`^off$`),
	"CGO_ENABLED": regexp.MustCompile(`^[01]$`),
	"GOTOOLCHAIN": regexp.MustCompile(`^(?:local|auto|go1\.[0-9]+(?:\.[0-9]+)?)$`),
}

// absentPathRe is the character set of a `cd` or package operand.
var absentPathRe = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

// absentFlagBool and absentFlagValue are the two kinds of `go test` flag the
// shape allows.
const (
	absentFlagBool = iota + 1
	absentFlagValue
)

// absentGoTestFlags is the allow-list of `go test` flags, by name. A flag not
// named here keeps the row unproven, so a flag that lets something other than
// the tree's own tests write the output (`-exec`, `-toolexec`, `-ldflags`
// with `-extld`, `-gcflags`, `-vettool`), moves the build (`-C`, `-modfile`,
// `-overlay`) or is added to Go later is refused by default.
var absentGoTestFlags = map[string]int{
	"v": absentFlagBool, "short": absentFlagBool, "failfast": absentFlagBool,
	"json": absentFlagBool, "race": absentFlagBool,
	"run": absentFlagValue, "skip": absentFlagValue, "count": absentFlagValue,
	"timeout": absentFlagValue, "tags": absentFlagValue, "p": absentFlagValue,
	"parallel": absentFlagValue, "cpu": absentFlagValue, "shuffle": absentFlagValue,
}

// absentMktempRe is the one assignment the shape allows: a fresh, empty file.
var absentMktempRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=\$\(mktemp\)$`)

// absentAssignNameRe is the `NAME=` that may precede `$(mktemp)`.
var absentAssignNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=$`)

// absentRefRe is a whole double-quoted reference: `$NAME` or `${NAME}`.
var absentRefRe = regexp.MustCompile(`^\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)\})$`)

// absentTrapRe is the one trap action the shape allows: remove a mktemp file.
var absentTrapRe = regexp.MustCompile(`^rm -f "\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)\})"$`)

// absentWord is one word of a row command exactly as bash hands it to the
// program it runs. absentLex only builds a word whose parts are all literal,
// or one that is a single double-quoted variable reference and nothing else.
type absentWord struct {
	text   string // the argument bash passes; "$NAME" for a reference
	quoted bool   // some part of the word was quoted
	ref    string // NAME when the whole word is "$NAME" or "${NAME}"
	redir  bool   // a redirect: ">" (also written "1>") or "2>&1"
	subst  bool   // the word is NAME=$(mktemp); bash runs mktemp for it
}

// absentCmd is one simple command, with the subshell parentheses that open
// before it and close after it.
type absentCmd struct {
	words       []absentWord
	open, close int
}

// absentBare reports whether c means only itself in an unquoted bash word,
// wherever in the word it stands. Every other byte is shell syntax somewhere
// (a backslash escape, `#` comment, brace expansion, `$` and `$'…'`, `~`,
// globs, `!`, operators and redirects) or is not ASCII.
func absentBare(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		strings.IndexByte("_./:=,+-", c) >= 0
}

// absentLex reads cmd as bash will run it and returns its simple commands, or
// false when cmd holds anything outside a small grammar whose meaning in bash
// is fixed. That grammar is: words of absentBare bytes, '…' strings (literal
// in bash), "…" strings with no `$`, backquote, backslash or `!`, a whole
// "$NAME" or "${NAME}" word, the one substitution `NAME=$(mktemp)`, the
// redirects `>`, `1>` and `2>&1`, the operator `&&`, and `(`/`)` around whole
// commands. It refuses rather than models: what it returns is the argv bash
// passes, so no later check reads text bash would read differently.
func absentLex(cmd string) ([]absentCmd, bool) {
	var (
		cmds    []absentCmd
		cur     absentCmd
		w       absentWord
		b       strings.Builder
		started bool
		depth   int
		target  bool // a `>` waits for its target word
	)
	flush := func() {
		if started {
			target = false
			if w.ref == "" {
				w.text = b.String()
			}
			cur.words = append(cur.words, w)
		}
		w, started = absentWord{}, false
		b.Reset()
	}
	// boundary reports whether a word may end before cmd[i].
	boundary := func(i int) bool {
		return i >= len(cmd) || strings.IndexByte(" \t)&", cmd[i]) >= 0
	}
	for i := 0; i < len(cmd); {
		c := cmd[i]
		if cur.close > 0 && c != ' ' && c != '\t' && c != ')' && c != '&' {
			return nil, false // nothing follows a `)` but another `)` or `&&`
		}
		if target && !started && (c == '&' || c == ')' || c == '>') {
			return nil, false // a `>` with no target word
		}
		switch {
		case c == ' ' || c == '\t':
			flush()
			i++
		case c == '&':
			if i+1 >= len(cmd) || cmd[i+1] != '&' {
				return nil, false
			}
			flush()
			if len(cur.words) == 0 {
				return nil, false
			}
			cmds, cur = append(cmds, cur), absentCmd{}
			i += 2
		case c == '(':
			// `((` opens bash arithmetic, not two subshells.
			if started || len(cur.words) > 0 || (i+1 < len(cmd) && cmd[i+1] == '(') {
				return nil, false
			}
			cur.open++
			depth++
			i++
		case c == ')':
			flush()
			if len(cur.words) == 0 || depth == 0 {
				return nil, false
			}
			cur.close++
			depth--
			i++
		case c == '>':
			fd := b.String()
			if target || started && (w.quoted || (fd != "1" && fd != "2")) {
				return nil, false
			}
			w, started = absentWord{}, false
			b.Reset()
			if fd == "2" {
				if !strings.HasPrefix(cmd[i:], ">&1") || !boundary(i+3) {
					return nil, false
				}
				cur.words = append(cur.words, absentWord{text: "2>&1", redir: true})
				i += 3
				continue
			}
			if i+1 < len(cmd) && strings.IndexByte(">&|(", cmd[i+1]) >= 0 {
				return nil, false
			}
			cur.words = append(cur.words, absentWord{text: ">", redir: true})
			target = true
			i++
		case c == '\'':
			j := strings.IndexByte(cmd[i+1:], '\'')
			if j < 0 {
				return nil, false
			}
			b.WriteString(cmd[i+1 : i+1+j])
			started, w.quoted = true, true
			i += j + 2
		case c == '"':
			j := strings.IndexByte(cmd[i+1:], '"')
			if j < 0 {
				return nil, false
			}
			s, next := cmd[i+1:i+1+j], i+j+2
			if m := absentRefRe.FindStringSubmatch(s); m != nil {
				if started || !boundary(next) {
					return nil, false
				}
				w = absentWord{text: "$" + m[1] + m[2], quoted: true, ref: m[1] + m[2]}
				started = true
				flush()
				i = next
				continue
			}
			if strings.ContainsAny(s, "$`\\!") {
				return nil, false
			}
			b.WriteString(s)
			started, w.quoted = true, true
			i = next
		case c == '$':
			if w.quoted || !absentAssignNameRe.MatchString(b.String()) ||
				!strings.HasPrefix(cmd[i:], "$(mktemp)") || !boundary(i+len("$(mktemp)")) {
				return nil, false
			}
			b.WriteString("$(mktemp)")
			w.subst = true
			i += len("$(mktemp)")
		case absentBare(c):
			b.WriteByte(c)
			started = true
			i++
		default:
			return nil, false
		}
	}
	flush()
	if len(cur.words) == 0 || depth != 0 || target {
		return nil, false
	}
	return append(cmds, cur), true
}

// absentPassNames returns the Go test names whose `--- PASS: <name>` line cmd
// needs in order to pass, or nil when its shape does not prove that.
//
// The proof is deliberately narrow. cmd is read by absentLex, which refuses
// any shell syntax outside a small fixed grammar, so every check below sees
// the argv bash will pass. Every operator is `&&` (so every simple command
// must succeed), and every simple command is one of: a `NAME=$(mktemp)`
// assignment, a `cd` to a relative path (absentInTreePath), `trap 'rm -f
// "$NAME"' 0|EXIT`, a `go test` whose only redirect writes a mktemp file,
// whose package operands are `.` or `./`-rooted and whose flags are on the
// allow-list, or a grep. A grep proves the need when it is not negated,
// takes only -F/-q/-s/-e/--, has the single pattern `--- PASS: <name>` and
// reads only a file that exactly one earlier `go test` wrote. Any other
// command, operator, redirect, flag or env value, any shell syntax outside
// that grammar, and any reference other than to a mktemp variable assigned
// in the same or an enclosing subshell, returns nil: an unknown command could
// write the test into the tree, an `||`, `;` or `#` lets the row pass without
// the line, `-exec` lets a wrapper print it, and an import-path operand
// (`strings`, `example.com/x`) runs tests from outside the tree the scan
// reads.
func absentPassNames(cmd string) []string {
	cmds, ok := absentLex(unescapePipes(cmd))
	if !ok {
		return nil
	}
	depth := 0
	mktemp := map[string]int{}  // assigned by $(mktemp), at this subshell depth
	written := map[string]int{} // writes by a go test redirect
	var names []string
	for _, sc := range cmds {
		depth += sc.open
		words := sc.words
		for k, wd := range words {
			if _, ok := mktemp[wd.ref]; wd.ref != "" && !ok {
				return nil
			}
			if wd.subst && (k != 0 || len(words) != 1) {
				return nil // $(mktemp) only as the whole of a lone assignment
			}
		}
		// Leading environment assignments; only a mktemp assignment may stand alone.
		var env []string
		i := 0
		for i < len(words) && !words[i].quoted && !words[i].redir && envAssignRe.MatchString(words[i].text) {
			env = append(env, words[i].text)
			i++
		}
		if i == len(words) {
			if len(env) != 1 {
				return nil
			}
			m := absentMktempRe.FindStringSubmatch(env[0])
			if m == nil {
				return nil
			}
			if _, dup := mktemp[m[1]]; dup {
				return nil
			}
			mktemp[m[1]] = depth
		} else {
			args := words[i:]
			if args[0].quoted || args[0].redir {
				return nil
			}
			if args[0].text != "go" && (len(env) > 0 || absentHasRedir(args)) {
				return nil
			}
			switch args[0].text {
			case "cd":
				if len(args) != 2 || args[1].ref != "" || !absentInTreePath(args[1].text) {
					return nil
				}
			case "trap":
				if len(args) != 3 || (args[2].text != "0" && args[2].text != "EXIT") {
					return nil
				}
				m := absentTrapRe.FindStringSubmatch(args[1].text)
				if m == nil {
					return nil
				}
				if _, ok := mktemp[m[1]+m[2]]; !ok {
					return nil
				}
			case "go":
				v, ok := absentGoTest(env, args)
				if _, held := mktemp[v]; !ok || !held || written[v] > 0 {
					return nil
				}
				written[v]++
			case "grep", "fgrep":
				name, reads, ok := absentGrep(args)
				if !ok {
					return nil
				}
				if name != "" {
					if written[reads] != 1 {
						return nil
					}
					names = append(names, name)
				}
			default:
				return nil
			}
		}
		// A variable a subshell assigned is gone once the subshell closes.
		for ; sc.close > 0; sc.close-- {
			for v, d := range mktemp {
				if d >= depth {
					delete(mktemp, v)
					delete(written, v)
				}
			}
			depth--
		}
	}
	return names
}

// absentHasRedir reports whether any word is a redirect.
func absentHasRedir(ws []absentWord) bool {
	for _, w := range ws {
		if w.redir {
			return true
		}
	}
	return false
}

// absentInTreePath reports whether p is a relative path of plain path
// characters (absentPathRe) with no `..` component. A symlink in the tree
// that leads out of it is not modelled.
func absentInTreePath(p string) bool {
	if !absentPathRe.MatchString(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "-") {
		return false
	}
	for _, c := range strings.Split(p, "/") {
		if c == ".." {
			return false
		}
	}
	return true
}

// absentPkgOperand reports whether a `go test` package operand is a directory
// in the tree: `.` or `./`-rooted. Go reads any other operand (`strings`,
// `net/url`, `all`, `std`, `example.com/x/...`, a bare `sub`) as an import
// path, whose tests come from GOROOT or the module cache, not from the tree
// goNameHeld scans.
func absentPkgOperand(a string) bool {
	return (a == "." || strings.HasPrefix(a, "./")) && absentInTreePath(a)
}

// absentGoTestFlag looks one `go test` flag word up in absentGoTestFlags. It
// accepts `-name`, `--name`, `-name=value` and, for a boolean flag, only the
// values true and false. takesNext is set when the value is the next word.
func absentGoTestFlag(word string) (takesNext, ok bool) {
	name, val, hasVal := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-"), "=")
	switch absentGoTestFlags[name] {
	case absentFlagBool:
		return false, !hasVal || val == "true" || val == "false"
	case absentFlagValue:
		return !hasVal, true
	}
	return false, false
}

// absentGoTest checks one `go test` simple command and returns the mktemp
// variable its single stdout redirect writes.
func absentGoTest(env []string, args []absentWord) (string, bool) {
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		if re := absentEnvOK[k]; re == nil || !re.MatchString(v) {
			return "", false
		}
	}
	if len(args) < 2 || args[1].redir || args[1].text != "test" {
		return "", false
	}
	target := ""
	for j := 2; j < len(args); j++ {
		a := args[j]
		switch {
		case a.redir && a.text == "2>&1":
		case a.redir:
			if target != "" || j+1 >= len(args) || args[j+1].ref == "" {
				return "", false
			}
			j++
			target = args[j].ref
		case a.ref != "":
			return "", false // a reference is neither a flag nor a package
		case strings.HasPrefix(a.text, "-") && a.text != "-":
			takesNext, ok := absentGoTestFlag(a.text)
			if !ok {
				return "", false
			}
			if takesNext {
				j++ // the flag's value: a selector, count or duration, never a package
				if j >= len(args) || args[j].redir {
					return "", false
				}
			}
		case !absentPkgOperand(a.text):
			return "", false
		}
	}
	return target, target != ""
}

// absentGrep checks one grep simple command. It returns the test name and the
// variable read when the grep is the PASS-line proof; ok with name "" for any
// other grep, which writes nothing (in an `&&` chain an extra condition only
// narrows when the row passes). Operands follow grep's own rule: with any -e,
// every operand is a file; without one, the first operand is the pattern.
func absentGrep(args []absentWord) (name, reads string, ok bool) {
	var pats []string
	var operands []absentWord
	strict := true // only -F/-q/-s/-e/-- and their long forms seen
	withE := false
	for j := 1; j < len(args); j++ {
		a := args[j].text
		switch {
		case args[j].ref != "":
			operands = append(operands, args[j])
		case a == "--":
			operands = append(operands, args[j+1:]...)
			j = len(args)
		case a == "-e":
			if j+1 >= len(args) {
				return "", "", false
			}
			j++
			pats, withE = append(pats, args[j].text), true
		case a == "-" || !strings.HasPrefix(a, "-"):
			operands = append(operands, args[j])
		case a == "--fixed-strings" || a == "--quiet" || a == "--silent":
		case strings.HasPrefix(a, "--") || strings.Trim(a[1:], "Fqs") != "":
			strict = false
		}
	}
	files := operands
	if !withE {
		if len(operands) == 0 {
			return "", "", false
		}
		pats, files = []string{operands[0].text}, operands[1:]
	}
	if len(pats) == 1 {
		if m := absentPassLineRe.FindStringSubmatch(pats[0]); m != nil {
			if !strict || len(files) != 1 || files[0].ref == "" {
				return "", "", false
			}
			return m[1], files[0].ref, true
		}
	}
	for _, p := range pats {
		if strings.Contains(p, "--- PASS") {
			return "", "", false
		}
	}
	return "", "", true
}

// goNameHeld reports whether any .go file in rev's tree contains name as a
// substring (a prefix match on a test name, so TestX is "held" when TestXY
// exists — the conservative reading). Only files under root's own directory
// are read, as `git grep` run there would. The read goes through the gitcore
// adapter and launches no git; ok is false when the adapter could not answer
// (a read error, or a repository profile it hands to native git), so the row
// stays unproven.
func goNameHeld(root, rev, name string) (held, ok bool) {
	g := gitCoreFor(root)
	if g.repo == nil {
		return false, false
	}
	files, err := g.repo.Files(rev)
	if err != nil {
		return false, false
	}
	for _, f := range files {
		if !strings.HasPrefix(f, g.prefix) || !strings.HasSuffix(f, ".go") {
			continue
		}
		body, err := g.repo.FileAt(rev, f)
		if err != nil {
			return false, false
		}
		if strings.Contains(body, name) {
			return true, true
		}
	}
	return false, true
}

// absentAtBase reports whether a row that could not run at base is proven red
// there: its command needs a named test's PASS line (absentPassNames), no .go
// file at base names that test, and some .go file at root's HEAD does (the
// positive control: the row is about a test the change adds, not a misspelling).
// Any git error answers false, so the row stays unproven. Only a row bash runs
// (shell "" or sh) is examined: absentLex models bash, not cmd or pwsh.
func absentAtBase(root, base, shell, cmd string) bool {
	if shell != "" && shell != rowShellSh {
		return false
	}
	names := absentPassNames(cmd)
	if len(names) == 0 {
		return false
	}
	for _, n := range names {
		atBase, ok := goNameHeld(root, base, n)
		if !ok || atBase {
			continue
		}
		if atHead, ok := goNameHeld(root, "HEAD", n); ok && atHead {
			return true
		}
	}
	return false
}
