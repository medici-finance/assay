package brief

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/statusgen/fact"
)

// NothingRun says why the checks of a job, though all of them pass, leave open whether the work does what it should; "" when they do not.
// One such check among others is fine: it is asked only whether any of them tells more. changed are the files of the change, added those
// that were not there before.
func NothingRun(checks []api.Check, changed, added []string) string {
	program := slices.IndexFunc(changed, func(p string) bool { return programs.MatchString(p) })
	var ids, own []string
	masked := false
	for _, c := range checks {
		switch {
		case takesFailure(c):
			masked = true
		case !onlyLooks(c.Run):
			return ""
		case bothSides(c, added):
			own = append(own, c.ID)
		}
		ids = append(ids, c.ID)
	}
	switch {
	case len(ids) == 0:
		return ""
	case masked:
		return "The checks (" + list(ids) + ") do not show that the work is right: what they expect of a test run is also met when the tests fail."
	case program >= 0:
		return "The checks (" + list(ids) + ") only read, list, format or compile files. None of them runs what the change does to " + changed[program] + "."
	case len(own) == len(ids):
		return "The checks (" + list(own) + ") compare only files with each other that this change wrote."
	}
	return ""
}

// programs are files with behaviour, which a look at their text does not show.
var programs = regexp.MustCompile(`(?i)\.(go|py|js|mjs|cjs|jsx|ts|tsx|sh|bash|bats|rb|rs|c|cc|cpp|h|hpp|java|kt|swift|cs|scala|php|pl|lua|ps1|sql)$`)

// onlyLooks: every command in run reads text, lists names, or checks the form of source. A command that is not known is taken for one
// that runs the work, so this errs on the side of not asking.
func onlyLooks(run string) bool {
	seen := false
	for _, words := range commands(run) {
		if len(words) == 0 {
			continue
		}
		seen = true
		if !looks(words) {
			return false
		}
	}
	return seen
}

var (
	readers = strings.Fields("cat head tail grep egrep fgrep rg test [ [[ ls wc cut sort uniq tr sed awk jq yq diff cmp comm sha256sum sha1sum md5sum shasum stat file find echo printf true false : " +
		"cd pwd basename dirname column nl tac paste read set exit export local mktemp rm mkdir tee sleep trap cp mv ln chmod touch umask continue break return shift statusgen " +
		"gofmt goimports shellcheck shfmt ruff black flake8 mypy prettier eslint tsc golangci-lint staticcheck yamllint markdownlint actionlint hadolint")
	// by program: the part of it that only looks
	partly = map[string]*regexp.Regexp{
		"go":      regexp.MustCompile(`^(-C \S+ )?(build|vet|list|fmt|mod|version|env)\b`),
		"git":     regexp.MustCompile(`^((-C|-c) \S+ |--no-pager )*(ls-files|ls-tree|diff|show|log|grep|status|cat-file|rev-parse|rev-list|merge-base)\b`),
		"python":  regexp.MustCompile(`^-m (py_compile|compileall)\b`),
		"python3": regexp.MustCompile(`^-m (py_compile|compileall)\b`),
		"node":    regexp.MustCompile(`^(--check|-c) `),
		"bash":    regexp.MustCompile(`^-n `),
		"sh":      regexp.MustCompile(`^-n `),
		"cargo":   regexp.MustCompile(`^(check|build|fmt|clippy)\b`),
	}
	prefixes = strings.Fields("! if then else elif while until do time command env { } exec")
	assigns  = regexp.MustCompile(`^[A-Za-z_]\w*\+?=`)
)

func looks(words []string) bool {
	for len(words) > 0 && (slices.Contains(prefixes, words[0]) || assigns.MatchString(words[0])) {
		words = words[1:]
	}
	if len(words) == 0 || slices.Contains([]string{"fi", "done", "for", "case", "esac", "in"}, words[0]) {
		return true
	}
	if words[0] == "xargs" {
		for words = words[1:]; len(words) > 0 && strings.HasPrefix(words[0], "-"); words = words[1:] {
		}
		return looks(words)
	}
	rest := strings.Join(words[1:], " ")
	if words[0] == "find" && strings.Contains(rest, "-exec") {
		return false
	}
	re := partly[words[0]]
	return slices.Contains(readers, words[0]) || re != nil && re.MatchString(rest)
}

// commands splits a shell text into its simple commands, those of $(...) and of backticks too. Quotes are honoured and taken off.
func commands(run string) (out [][]string) {
	var words []string
	var word strings.Builder
	quoted := false // the word has a quoted part, so it is one even when empty
	endWord := func() {
		if word.Len() > 0 || quoted {
			words = append(words, word.String())
		}
		word.Reset()
		quoted = false
	}
	end := func() { endWord(); out = append(out, words); words = nil }
	rest := run
	inner := func(open string, stop byte) { // rest starts with open; what is up to stop is a script of its own
		depth, i := 1, len(open)
		for ; i < len(rest) && depth > 0; i++ {
			switch {
			case rest[i] == '\\':
				i++
			case rest[i] == stop:
				depth--
			case rest[i] == '(' && stop == ')':
				depth++
			}
		}
		i = min(i, len(rest))
		out = append(out, commands(strings.TrimSuffix(rest[len(open):i], string(stop)))...)
		word.WriteString("$()")
		rest = rest[i:]
	}
	double := false
	for rest != "" {
		c := rest[0]
		switch {
		case c == '\\' && len(rest) > 1:
			if rest[1] != '\n' {
				word.WriteByte(rest[1])
			}
			rest = rest[2:]
			continue
		case strings.HasPrefix(rest, "$(("): // a sum, no commands
			_, after, _ := strings.Cut(rest, "))")
			word.WriteString("$(())")
			rest = after
			continue
		case strings.HasPrefix(rest, "$("):
			inner("$(", ')')
			continue
		case c == '`':
			inner("`", '`')
			continue
		case c == '"':
			double, quoted = !double, true
		case double:
			word.WriteByte(c)
		case c == '\'':
			text, after, _ := strings.Cut(rest[1:], "'")
			word.WriteString(text)
			quoted = true
			rest = after
			continue
		case strings.IndexByte(" \t", c) >= 0:
			endWord()
		case c == '#' && word.Len() == 0 && !quoted:
			_, after, _ := strings.Cut(rest, "\n")
			end()
			rest = after
			continue
		case strings.IndexByte("&|", c) >= 0 && (strings.HasSuffix(word.String(), ">") || strings.HasPrefix(rest, "&>")): // a redirection
			word.WriteByte(c)
		case strings.IndexByte(";|&\n()", c) >= 0:
			end()
		default:
			word.WriteByte(c)
		}
		rest = rest[1:]
	}
	end()
	return out
}

// bothSides: the check compares two files, or a file with its checksum, and the change added both sides.
func bothSides(c api.Check, added []string) bool {
	is := func(p string) bool { return slices.Contains(added, path.Clean(p)) }
	if slices.ContainsFunc(c.Expect, func(x fact.Expect) bool { return x.Kind == "compare" && is(x.Path) && is(x.Value) }) {
		return true
	}
	for _, words := range commands(c.Run) {
		if len(words) == 0 {
			continue
		}
		names := slices.DeleteFunc(slices.Clone(words[1:]), func(w string) bool { return strings.HasPrefix(w, "-") })
		own := len(names) > 0 && !slices.ContainsFunc(names, func(n string) bool { return !is(n) })
		switch words[0] {
		case "diff", "cmp":
			if own && len(names) == 2 {
				return true
			}
		case "sha256sum", "sha1sum", "md5sum", "shasum":
			if own && slices.ContainsFunc(words, func(w string) bool { return w == "-c" || w == "--check" }) {
				return true
			}
		}
	}
	return false
}

// takesFailure: what the check wants to read is also met by the words of a failed run, and its command hides the exit that would tell.
func takesFailure(c api.Check) bool {
	hit := false
	for _, x := range c.Expect {
		switch {
		case x.Kind == "exit":
		case x.Op == "regex":
			re, err := regexp.Compile(x.Value)
			if err != nil || !slices.ContainsFunc(failures, re.MatchString) || !slices.ContainsFunc(passes, re.MatchString) {
				return false
			}
			hit = true
		default:
			return false
		}
	}
	return hit && hidesExit.MatchString(c.Run)
}

var (
	failures  = []string{"FAILED", "FAILED (failures=1)", "FAIL", "--- FAIL: TestX (0.00s)", "1 failed", "not ok 1 - x"}
	passes    = []string{"OK", "PASS", "--- PASS: TestX (0.00s)", "1 passed", "ok 1 - x"}
	hidesExit = regexp.MustCompile(`\|\||;|\n`)
)
