package needs

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// Blind says what in a script makes its answer independent of the work: a pattern that cannot match
// what it was written for, a placeholder nobody filled in, a comparison with a branch that moves.
// It names what can be told from the words alone, so a script without any may still prove nothing.
func Blind(script string) (why []string) {
	p := scanner{s: script}
	for p.i < len(p.s) {
		p.list(0)
	}
	say := func(format string, args ...any) {
		if s := fmt.Sprintf(format, args...); !slices.Contains(why, s) {
			why = append(why, s)
		}
	}
	for _, h := range p.holes {
		say("%s is a placeholder: put the value there", h)
	}
	for _, cmd := range p.out {
		name, args := called(cmd)
		name = path.Base(name)
		for _, s := range inner(name, args) {
			for _, w := range Blind(s) {
				say("%s", w)
			}
		}
		if name == "git" {
			for i, a := range args {
				if a.text == "grep" && (i == 0 || strings.HasPrefix(args[0].text, "-")) {
					name, args = "grep", args[i+1:]
					break
				}
			}
		}
		for _, pat := range patterns(name, args) {
			switch {
			case pat.basic && pipe(pat.text, true):
				say("%q is a basic pattern, in which | is an ordinary character, and \\| means \"or\" to some greps only: give each alternative its own -e, or use [|] for the character", pat.text)
			case !pat.basic && pipe(pat.text, false):
				say("in %q the \\| is the character itself and not \"or\": give each alternative its own -e, or use [|] for the character", pat.text)
			}
		}
		for i, a := range args {
			ends := strings.SplitN(strings.Replace(a.text, "...", "..", 1), "..", 2)
			if flag, value, given := strings.Cut(strings.TrimLeft(a.text, "-"), "="); strings.HasPrefix(a.text, "-") {
				if ends = nil; slices.Contains(bases, flag) {
					if !given && i+1 < len(args) {
						value = args[i+1].text
					}
					ends = []string{value}
				}
			} else if name != "git" || len(ends) < 2 {
				ends = nil
			}
			for _, ref := range ends {
				if moving(ref) {
					say("%s moves, so the answer changes without the work: use $(git merge-base %s HEAD), or a commit id", ref, ref)
				}
			}
		}
	}
	return why
}

// inner are the scripts that a command hands to another shell.
func inner(name string, args []word) (out []string) {
	if !slices.Contains([]string{"sh", "bash", "dash", "zsh", "eval"}, name) {
		return nil
	}
	for i, a := range args {
		if name == "eval" || i > 0 && strings.HasPrefix(args[i-1].text, "-") && strings.HasSuffix(args[i-1].text, "c") {
			out = append(out, a.text)
		}
	}
	return out
}

// bases are the options that name the other side of a comparison.
var bases = []string{"base", "since", "from", "against", "baseline"}

// moving reports the name of a branch. HEAD alone is the commit under test and stays.
func moving(ref string) bool {
	if ref == "HEAD" {
		return false
	}
	for _, p := range []string{"refs/remotes/", "refs/heads/"} {
		ref = strings.TrimPrefix(ref, p)
	}
	if remote, name, ok := strings.Cut(ref, "/"); ok && remote != "" && strings.Trim(remote, ".") != "" {
		ref = name
	}
	return slices.Contains([]string{"main", "master", "develop", "trunk", "HEAD"}, ref)
}

type pattern struct {
	text  string
	basic bool
}

// patterns are the regular expressions given to a grep, or to go test to choose tests with.
func patterns(name string, args []word) (out []pattern) {
	if name == "go" {
		for i, a := range args {
			flag, value, given := strings.Cut(strings.TrimLeft(a.text, "-"), "=")
			if !strings.HasPrefix(a.text, "-") || !slices.Contains([]string{"run", "bench", "fuzz", "skip"}, flag) {
				continue
			}
			if !given && i+1 < len(args) {
				value = args[i+1].text
			}
			out = append(out, pattern{text: value})
		}
		return out
	}
	if !slices.Contains([]string{"grep", "egrep", "fgrep", "ggrep"}, name) {
		return nil
	}
	basic, fixed, plain := name != "egrep", name == "fgrep", []string(nil)
	from := false // the patterns come from -e or from a file, so no operand is one
	add := func(s string) { out, from = append(out, pattern{text: s}), true }
	for i := 0; i < len(args); i++ {
		a := args[i].text
		next := func() string {
			if i++; i < len(args) {
				return args[i].text
			}
			return ""
		}
		long, value, given := strings.Cut(a, "=")
		switch {
		case a == "--":
			for i++; i < len(args); i++ {
				plain = append(plain, args[i].text)
			}
		case long == "--extended-regexp" || long == "--perl-regexp":
			basic = false
		case long == "--fixed-strings":
			fixed = true
		case long == "--regexp" && given:
			add(value)
		case long == "--regexp":
			add(next())
		case long == "--file":
			if from = true; !given {
				i++
			}
		case strings.HasPrefix(a, "--"):
		case strings.HasPrefix(a, "-") && len(a) > 1:
			for j, c := range a[1:] {
				switch c {
				case 'E', 'P':
					basic = false
				case 'F':
					fixed = true
				}
				if strings.ContainsRune("efmABCdD", c) {
					value := a[j+2:]
					if value == "" {
						value = next()
					}
					if c == 'e' {
						add(value)
					}
					from = from || c == 'f'
					break
				}
			}
		default:
			plain = append(plain, a)
		}
	}
	if !from && len(plain) > 0 {
		add(plain[0])
	}
	if fixed {
		return nil
	}
	for i := range out {
		out[i].basic = basic
	}
	return out
}

// pipe finds a \| in a regular expression, or with bare any |, outside a bracket expression.
func pipe(re string, bare bool) bool {
	for i := 0; i < len(re); i++ {
		switch re[i] {
		case '\\':
			if i++; i < len(re) && re[i] == '|' {
				return true
			}
		case '|':
			if bare {
				return true
			}
		case '[':
			from := i + 1
			from += len(re[from:]) - len(strings.TrimPrefix(re[from:], "^"))
			from += len(re[from:]) - len(strings.TrimPrefix(re[from:], "]"))
			n := strings.IndexByte(re[from:], ']')
			if n < 0 {
				return false
			}
			i = from + n
		}
	}
	return false
}
