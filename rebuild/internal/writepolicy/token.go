package writepolicy

import (
	"regexp"
	"slices"
	"strings"
)

// ReadsForgeToken reports whether a command may read the stored login of the gh CLI. It refuses on the words of such
// a read, however they are quoted or escaped, and lets "gh ... status" through only as a listed read.
func ReadsForgeToken(cmd string) bool {
	for _, w := range []string{"auth", "token", "oauth_token", "git-credential"} {
		if hasWord(cmd, w, false) {
			return true
		}
	}
	return hasWord(cmd, "gh", true) && hasWord(maskFieldLists(cmd), "status", false) && !onlyListedReads(cmd)
}

func delimits(b byte) bool { return strings.IndexByte(" \t\r\n;&|()<>`{},", b) >= 0 }

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		c += 'a' - 'A'
	}
	return c
}

// hasWord looks for w in every reading of s: quotes and backslashes dropped, escapes decoded, any case. With command
// set, w also counts behind a slash or an assignment, and before .exe.
func hasWord(s, w string, command bool) bool {
	n := len(s)
	// Bit k of matched[p]: the first k letters of w can end at p.
	matched := make([]uint32, n+1)
	for p := 0; p <= n; p++ {
		if p == 0 || delimits(s[p-1]) || command && (s[p-1] == '/' || s[p-1] == '=') {
			matched[p] |= 1
		}
		breaks := false
		if p < n {
			escapedBreaks(s[p:], func(length int) {
				breaks = true
				matched[p+length] |= 1
			})
		}
		now := matched[p]
		if now>>len(w)&1 != 0 && (p == n || breaks || delimits(s[p]) ||
			command && strings.HasPrefix(strings.ToLower(s[p:min(p+4, n)]), ".exe")) {
			return true
		}
		if now == 0 || p == n {
			continue
		}
		if skip := filler(s[p:]); skip > 0 {
			matched[p+skip] |= now
		}
		for k := range len(w) {
			if now>>k&1 == 0 {
				continue
			}
			if lower(s[p]) == w[k] {
				matched[p+1] |= 2 << k
			}
			escapes(s[p:], func(length, value int) {
				if value < 0x80 && lower(byte(value)) == w[k] {
					matched[p+length] |= 2 << k
				}
			})
		}
	}
	return false
}

// filler is how many bytes at the start of s a shell drops: a quote, $ before a quote, a backslash, a joined line.
func filler(s string) int {
	next := ""
	if len(s) > 1 {
		next = s[1:2]
	}
	switch {
	case s[0] == '\\' && next == "\n":
		return 2
	case s[0] == '\'' || s[0] == '"' || s[0] == '\\' || s[0] == '$' && (next == "'" || next == `"`):
		return 1
	}
	return 0
}

// escapes gives every reading of a numeric escape at the start of s: its length and value.
func escapes(s string, f func(length, value int)) {
	if len(s) < 2 || s[0] != '\\' {
		return
	}
	try := func(skip, digits, base int) {
		value := 0
		for n := skip; n < min(skip+digits, len(s)); n++ {
			d := strings.IndexByte("0123456789abcdef", s[n]|0x20)
			if d < 0 || d >= base {
				return
			}
			value = value*base + d
			f(n+1, value)
		}
	}
	switch s[1] {
	case 'x':
		try(2, 2, 16)
	case 'u':
		try(2, 4, 16)
	case 'U':
		try(2, 8, 16)
	case '0':
		try(2, 3, 8)
		try(1, 3, 8)
	default:
		try(1, 3, 8)
	}
}

// escapedBreaks gives the length of every reading of an escape at the start of s that separates words.
func escapedBreaks(s string, f func(length int)) {
	if len(s) < 2 || s[0] != '\\' {
		return
	}
	if strings.IndexByte("\nntr", s[1]) >= 0 {
		f(2)
	} else if s[1] == 'c' && len(s) > 2 && strings.IndexByte("ijmIJM", s[2]) >= 0 {
		f(3)
	}
	escapes(s, func(length, value int) {
		if value < 0x80 && delimits(byte(value)) {
			f(length)
		}
	})
}

var (
	reSeparator = regexp.MustCompile(`[;&|\n][;&|\n \t]*`)
	// A role's own token may be minted into a variable and passed to one command.
	reMint       = regexp.MustCompile(`^(GH_TOKEN|TF?)=\$\(desktoken( [-A-Za-z0-9_ ./]+)?( 2>/dev/null)?\)$`)
	reMintBefore = regexp.MustCompile(`^[;\n \t]*$`)
	reMintAfter  = regexp.MustCompile(`^([;\n \t]*|&&[\n \t]*)$`)
	reMinted     = regexp.MustCompile(`^GH_TOKEN=\$\(cat "\$(TF?)"\)[ \t]+`)

	ghReads = []string{"pr view", "pr list", "pr checks", "run view", "run list", "issue view", "issue list"}
	ghFlags = wordSet(`--all --app --assignee --attempt --author --base --branch
		--comments --commit --created --draft --event --exit-status --fail-fast --head --interval
		--job --json --label --limit --log --log-failed --mention --milestone --required --search
		--state --status --type --user --verbose --watch --workflow
		-A -B -H -L -S -a -b -c -d -e -i -j -l -m -s -u -v`)
	reFieldPath = regexp.MustCompile(`^(\.[A-Za-z_][A-Za-z0-9_]*)+$`)
	reOwnerRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	ghChecked   = map[string]*regexp.Regexp{"--jq": reFieldPath, "-q": reFieldPath, "--repo": reOwnerRepo, "-R": reOwnerRepo}
	reWord      = regexp.MustCompile(`[^ \t]+`)
	rePlainWord = regexp.MustCompile(`^[A-Za-z0-9._,/@-]+$`)
	reVarName   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	reFieldList = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(,[A-Za-z_][A-Za-z0-9_]*)*$`)

	// filters may read the output of a listed read. values are the flags that take a number.
	filters = map[string]struct {
		flags    *regexp.Regexp
		operands int
		values   string
	}{
		"grep": {regexp.MustCompile(`^-[AaBCEFHchilnoqsvwx0-9]+$`), 1, "ABC"},
		"head": {regexp.MustCompile(`^-[nc0-9]+$`), 0, "nc"},
		"tail": {regexp.MustCompile(`^-[nc0-9]+$`), 0, "nc"},
		"wc":   {regexp.MustCompile(`^-[lwcm]+$`), 0, ""},
	}

	// Under any of these, a gh in the text may not be the gh CLI, or a word may come from somewhere else.
	reRedefines = regexp.MustCompile(`(^|[^A-Za-z0-9_./-])(alias|function|eval|source)([^A-Za-z0-9_./-]|$)` +
		`|(^|[;&|\n({]|[;&|\n({][ \t]+|^[ \t]+)\.[ \t\n]|(^|[^A-Za-z0-9_-])gh[ \t]*\(`)
	reWordFlows = regexp.MustCompile(`\$($|[^A-Za-z({]|\(\(|\{([^A-Za-z]|[A-Za-z][A-Za-z0-9_]*([^A-Za-z0-9_}]|$)))` +
		`|![^ \t\n=(]` +
		`|[A-Za-z0-9_]\[[^]]|(?i:functions|aliases|BASH_CMDS|BASH_COMMAND|ZSH_DEBUG_CMD)` +
		`|(^|[^A-Za-z0-9_./-])(declare|typeset|local|integer|float|let|fc|history|trap|hash|enable|autoload|zmodload|PATH|path|` +
		`FPATH|fpath)([^A-Za-z0-9_./-]|$)` +
		`|\([ \t]*\)|\(\(|\[\[|<<`)
)

// simple is one simple command of a line, without the token its role minted for it.
type simple struct {
	cmd string
	at  int
	// unminted: it takes its token from a variable that no earlier command filled from desktoken.
	unminted bool
	assigned []string // the variables minted before it
}

// simpleCommands splits at separators, quoted or not, and leaves out the commands that mint a role's token.
func simpleCommands(s string) (out []simple) {
	comment := strings.IndexByte(s, '#')
	var minted, assigned []string
	seps := append(append([][]int{{0, 0}}, reSeparator.FindAllStringIndex(s, -1)...), []int{len(s), len(s)})
	for i, before := range seps[:len(seps)-1] {
		start, after := before[1], seps[i+1]
		cmd := strings.TrimLeft(s[start:after[0]], " \t")
		at := after[0] - len(cmd)
		if cmd = strings.TrimRight(cmd, " \t"); cmd == "" {
			continue
		}
		if m := reMint.FindStringSubmatch(cmd); m != nil {
			assigned = append(assigned, m[1])
			if reMintBefore.MatchString(s[before[0]:start]) && reMintAfter.MatchString(s[after[0]:after[1]]) &&
				(comment < 0 || comment >= start) {
				minted = append(minted, m[1])
			}
			continue
		}
		c := simple{cmd: cmd, at: at, assigned: assigned}
		if m := reMinted.FindStringSubmatch(cmd); m != nil {
			c.unminted = !slices.Contains(minted, m[1])
			c.cmd, c.at = cmd[len(m[0]):], at+len(m[0])
		}
		out = append(out, c)
	}
	return out
}

func blank(r rune) bool { return r == ' ' || r == '\t' }

// quoteAfter is the quote that is open after c, when open was before it.
func quoteAfter(open, c byte) byte {
	switch {
	case c == open:
		return 0
	case open == 0 && (c == '"' || c == '\''):
		return c
	}
	return open
}

// maskFieldLists blanks the field lists of listed gh reads: "gh pr view --json status" does not ask for the login.
// It leaves everything as it is when the text could give a word another meaning.
func maskFieldLists(s string) string {
	b := []byte(s)
	masked := false
	var pos, depth int
	var open byte
	odd := false
	for _, c := range simpleCommands(s) {
		if c.unminted {
			continue
		}
		for ; pos < c.at; pos++ {
			odd = odd || s[pos] == '\\' || s[pos] == '#'
			if open == 0 && s[pos] == '(' {
				depth++
			} else if open == 0 && s[pos] == ')' {
				depth--
			}
			open = quoteAfter(open, s[pos])
		}
		if odd || open != 0 || depth > 0 {
			continue
		}
		words := reWord.FindAllStringIndex(c.cmd, -1)
		word := func(i int) string { return c.cmd[words[i][0]:words[i][1]] }
		if len(words) < 3 || word(0) != "gh" || !slices.Contains(ghReads, word(1)+" "+word(2)) {
			continue
		}
		at, quote := 0, byte(0)
		for i := 3; i < len(words); i++ {
			for ; at < words[i][0]; at++ {
				quote = quoteAfter(quote, c.cmd[at])
			}
			list, found := strings.CutPrefix(word(i), "--json=")
			end := words[i][1]
			if word(i) == "--json" && i+1 < len(words) {
				list, found, end = word(i+1), true, words[i+1][1]
			}
			if found && quote == 0 && fieldList(list) {
				masked = true
				copy(b[c.at+end-len(list):], strings.Repeat("_", len(list)))
			}
		}
	}
	if !masked || reRedefines.MatchString(s) || reWordFlows.MatchString(s) {
		return s
	}
	return string(b)
}

func fieldList(w string) bool {
	var open byte
	for i := range len(w) {
		open = quoteAfter(open, w[i])
	}
	return open == 0 && reFieldList.MatchString(unquote(w))
}

func unquote(w string) string {
	var open byte
	var out []byte
	for i := range len(w) {
		next := quoteAfter(open, w[i])
		if next == open {
			out = append(out, w[i])
		}
		open = next
	}
	return string(out)
}

// onlyListedReads reports whether every command of s is a read that never shows the login, or a filter of one.
func onlyListedReads(s string) bool {
	for _, c := range simpleCommands(s) {
		if c.unminted || strings.ContainsAny(c.cmd, "$`\\<>()") || quotesBlank(c.cmd) {
			return false
		}
		words := strings.FieldsFunc(c.cmd, blank)
		rest := func(n int) []string { return words[min(n, len(words)):] }
		first := strings.Join(words[:min(3, len(words))], " ")
		ok := false
		switch {
		case words[0] == "unset" && len(words) > 1:
			ok = !slices.ContainsFunc(rest(1), func(w string) bool {
				return !reVarName.MatchString(w) || w == "GH_CONFIG_DIR" || slices.Contains(c.assigned, w)
			})
		case words[0] == "git" && len(words) > 3 && words[1] == "-C":
			dir := unquote(words[2])
			ok = rePlainWord.MatchString(dir) && dir[0] != '-' && words[3] == "status"
		case words[0] == "git" && len(words) > 1:
			ok = words[1] == "status"
		case words[0] == "gh":
			ok = slices.Contains(ghReads, strings.TrimPrefix(first, "gh ")) && plainGhArgs(rest(3))
		default:
			ok = plainFilter(words[0], rest(1))
		}
		if !ok {
			return false
		}
	}
	return true
}

// quotesBlank reports a blank inside quotes, a quote left open, or two single quotes in a row, which some shells
// read as one quoted quote.
func quotesBlank(cmd string) bool {
	var open byte
	for i := range len(cmd) {
		next := quoteAfter(open, cmd[i])
		if open == '\'' && next == 0 && strings.HasPrefix(cmd[i+1:], "'") || open != 0 && blank(rune(cmd[i])) {
			return true
		}
		open = next
	}
	return open != 0
}

func plainGhArgs(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := unquote(args[i])
		if !strings.HasPrefix(a, "-") {
			if !rePlainWord.MatchString(a) {
				return false
			}
			continue
		}
		name, value, inline := strings.Cut(a, "=")
		if len(a) > 2 && a[1] != '-' && ghChecked[a[:2]] != nil {
			name, value, inline = a[:2], strings.TrimPrefix(a[2:], "="), true
		}
		if re := ghChecked[name]; re != nil {
			if !inline {
				if i++; i == len(args) {
					return false
				}
				value = unquote(args[i])
			}
			if !re.MatchString(value) {
				return false
			}
		} else if !ghFlags[name] || inline && !rePlainWord.MatchString(value) {
			return false
		}
	}
	return true
}

const digits = "0123456789"

func plainFilter(name string, args []string) bool {
	f, ok := filters[name]
	if !ok {
		return false
	}
	operands, wantsNumber := 0, false
	for _, raw := range args {
		var open byte
		for i := range len(raw) {
			if open = quoteAfter(open, raw[i]); open == 0 && (raw[i] == '^' || raw[i] == '#') {
				return false
			}
		}
		a := unquote(raw)
		switch {
		case strings.ContainsAny(a, "*?[]{}~"):
			return false
		case wantsNumber:
			if a == "" || strings.Trim(a, digits) != "" {
				return false
			}
			wantsNumber = false
		case strings.HasPrefix(a, "-"):
			if !f.flags.MatchString(a) {
				return false
			}
			if i := strings.IndexAny(a, f.values); i >= 0 {
				if strings.ContainsAny(a[:i], digits) || strings.Trim(a[i+1:], digits) != "" {
					return false
				}
				wantsNumber = i+1 == len(a)
			}
		default:
			operands++
		}
	}
	return !wantsNumber && operands <= f.operands
}
