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
// GOWORK file of the row's choosing, an expansion) keeps the row unproven.
var absentEnvOK = map[string]*regexp.Regexp{
	"GOWORK":      regexp.MustCompile(`^off$`),
	"CGO_ENABLED": regexp.MustCompile(`^[01]$`),
	"GOTOOLCHAIN": regexp.MustCompile(`^(?:local|auto|go1\.[0-9]+(?:\.[0-9]+)?)$`),
}

// absentPathRe is the character set of a `cd` or package operand: no
// redirect, quote, glob, expansion or other shell syntax.
var absentPathRe = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

// absentExpandRe finds a shell parameter expansion (`$NAME`, `${…}`, `$1`,
// `$@`, …). A `$` at the end of a word or before `)`, `/` or `|` is literal, as
// in the `-run '^TestNew$'` selector.
var absentExpandRe = regexp.MustCompile(`\$[A-Za-z_{0-9@*#?!$-]`)

// absentGoTestFlagBad are the `go test` flags that let something other than
// the base tree's own tests write the output, or move the build elsewhere.
var absentGoTestFlagBad = []string{"-exec", "-toolexec", "-C", "-modfile", "-overlay", "-vettool", "-o"}

// absentGoTestValue are the `go test` flags whose value is the next word.
var absentGoTestValue = map[string]bool{"-run": true, "-skip": true, "-count": true, "-timeout": true,
	"-tags": true, "-p": true, "-parallel": true, "-cpu": true, "-shuffle": true}

// absentIdentRe is one shell variable name.
var absentIdentRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// absentMktempRe is the one assignment the shape allows: a fresh, empty file.
var absentMktempRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=\$\(mktemp\)$`)

// absentPassNames returns the Go test names whose `--- PASS: <name>` line cmd
// needs in order to pass, or nil when its shape does not prove that.
//
// The proof is deliberately narrow. Every operator is `&&` (so every simple
// command must succeed), and every simple command is one of: a `NAME=$(mktemp)`
// assignment, a `cd` to a relative path (absentInTreePath), `trap 'rm -f
// "$NAME"' 0|EXIT`, a `go test` whose only redirect writes a mktemp file and
// whose package operands are `.` or `./`-rooted, or a grep. A grep proves the
// need when it is not negated, takes only -F/-q/-s/-e/--, has the single
// pattern `--- PASS: <name>` and reads only a file that exactly one earlier
// `go test` wrote. Any other command, operator, redirect, flag or env value,
// and any `$` expansion other than a reference to a mktemp variable, returns
// nil: an unknown command could write the test into the tree, an `||` or `;`
// lets the row pass without the line, `-exec` lets a wrapper print it, and an
// import-path operand (`strings`, `example.com/x`) runs tests from outside the
// tree the scan reads.
func absentPassNames(cmd string) []string {
	if strings.ContainsAny(cmd, "`\n\r") || strings.Contains(cmd, "<(") || strings.Contains(cmd, ">(") ||
		strings.Count(cmd, "$(") != strings.Count(cmd, "=$(mktemp)") {
		return nil
	}
	toks := tokenizeCommand(cmd)
	for _, t := range toks {
		if t.op && t.text != "&&" {
			return nil
		}
		if !t.op && !t.quoted && strings.Contains(t.text, "&") && t.text != "2>&1" {
			return nil
		}
	}
	depth := 0
	mktemp := map[string]bool{} // assigned by $(mktemp)
	written := map[string]int{} // writes by a go test redirect
	var names []string
	for _, sc := range splitSimpleCommands(toks) {
		words := make([]shellTok, len(sc.toks))
		copy(words, sc.toks)
		for !words[0].quoted && strings.HasPrefix(words[0].text, "(") {
			words[0].text = strings.TrimPrefix(words[0].text, "(")
			depth++
		}
		last := &words[len(words)-1]
		for strings.HasSuffix(last.text, ")") && !strings.HasSuffix(last.text, "$(mktemp)") {
			last.text = strings.TrimSuffix(last.text, ")")
			depth--
		}
		if depth < 0 {
			return nil
		}
		if words[0].text == "" {
			words = words[1:]
		}
		if len(words) == 0 {
			return nil
		}
		// Leading environment assignments; only a mktemp assignment may stand alone.
		var env []string
		i := 0
		for i < len(words) && !words[i].quoted && envAssignRe.MatchString(words[i].text) {
			env = append(env, words[i].text)
			i++
		}
		if i == len(words) {
			if len(env) != 1 {
				return nil
			}
			m := absentMktempRe.FindStringSubmatch(env[0])
			if m == nil || mktemp[m[1]] {
				return nil
			}
			mktemp[m[1]] = true
			continue
		}
		args := words[i:]
		switch args[0].text {
		case "cd":
			if len(env) > 0 || len(args) != 2 || !absentInTreePath(args[1].text) {
				return nil
			}
		case "trap":
			if len(env) > 0 || len(args) != 3 || (args[2].text != "0" && args[2].text != "EXIT") {
				return nil
			}
			v, ok := strings.CutPrefix(args[1].text, "rm -f ")
			if !ok || !mktemp[absentVarRef(v)] {
				return nil
			}
		case "go":
			v, ok := absentGoTest(env, args)
			if !ok || !mktemp[v] || written[v] > 0 {
				return nil
			}
			written[v]++
		case "grep", "fgrep":
			if len(env) > 0 {
				return nil
			}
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
			for _, a := range args[1:] {
				if absentExpandRe.MatchString(a.text) && !mktemp[absentVarRef(a.text)] {
					return nil
				}
			}
		default:
			return nil
		}
	}
	if depth != 0 {
		return nil
	}
	return names
}

// absentVarRef returns NAME for `$NAME`, `${NAME}` (quoted or not), else "".
func absentVarRef(s string) string {
	s = strings.Trim(s, `"`)
	if strings.HasPrefix(s, "${") && strings.HasSuffix(s, "}") {
		s = "$" + s[2:len(s)-1]
	}
	if v, ok := strings.CutPrefix(s, "$"); ok && absentIdentRe.MatchString(v) {
		return v
	}
	return ""
}

// absentInTreePath reports whether p is a relative path of plain path
// characters (absentPathRe: no redirect, glob or expansion) with no `..`
// component. A symlink in the tree that leads out of it is not modelled.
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

// absentGoTest checks one `go test` simple command and returns the mktemp
// variable its single stdout redirect writes.
func absentGoTest(env []string, args []shellTok) (string, bool) {
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		if re := absentEnvOK[k]; re == nil || !re.MatchString(v) {
			return "", false
		}
	}
	if len(args) < 2 || args[1].text != "test" {
		return "", false
	}
	target := ""
	for j := 2; j < len(args); j++ {
		a := args[j].text
		switch {
		case a == "2>&1":
			continue
		case a == ">" || a == "1>":
			if target != "" || j+1 >= len(args) {
				return "", false
			}
			j++
			target = absentVarRef(args[j].text)
			if target == "" {
				return "", false
			}
			continue
		case strings.ContainsAny(a, "<>") || absentExpandRe.MatchString(a) || strings.HasPrefix(a, "~"):
			return "", false
		}
		for _, bad := range absentGoTestFlagBad {
			if a == bad || strings.HasPrefix(a, bad+"=") || a == "-"+bad || strings.HasPrefix(a, "-"+bad+"=") {
				return "", false
			}
		}
		if absentGoTestValue[a] {
			j++ // the flag's value: a selector, count or duration, never a package
			if j < len(args) && (strings.ContainsAny(args[j].text, "<>") || absentExpandRe.MatchString(args[j].text)) {
				return "", false
			}
			continue
		}
		if !strings.HasPrefix(a, "-") && !absentPkgOperand(a) {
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
func absentGrep(args []shellTok) (name, reads string, ok bool) {
	for _, a := range args {
		if !a.quoted && strings.ContainsAny(a.text, "<>") {
			return "", "", false
		}
	}
	var pats, operands []string
	strict := true // only -F/-q/-s/-e/-- and their long forms seen
	withE := false
	for j := 1; j < len(args); j++ {
		a := args[j].text
		switch {
		case a == "--":
			for _, r := range args[j+1:] {
				operands = append(operands, r.text)
			}
			j = len(args)
		case a == "-e":
			if j+1 >= len(args) {
				return "", "", false
			}
			j++
			pats, withE = append(pats, args[j].text), true
		case a == "-" || !strings.HasPrefix(a, "-"):
			operands = append(operands, a)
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
		pats, files = operands[:1], operands[1:]
	}
	if len(pats) == 1 {
		if m := absentPassLineRe.FindStringSubmatch(pats[0]); m != nil {
			if !strict || len(files) != 1 {
				return "", "", false
			}
			v := absentVarRef(files[0])
			if v == "" {
				return "", "", false
			}
			return m[1], v, true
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
// Any git error answers false, so the row stays unproven.
func absentAtBase(root, base, cmd string) bool {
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
