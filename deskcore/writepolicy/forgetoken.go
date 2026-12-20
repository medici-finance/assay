package writepolicy

import (
	"regexp"
	"strings"
)

// --- ambient forge-credential read (#4821) ---
//
// forgeTokenRead reports whether a Bash command's text holds one of the gh
// CLI's token-read trigger words ANYWHERE. forgeListedReads is the one exception
// to the rest of this paragraph: it reads the raw text, splits it into commands
// and reads their first words, flags and operands, and it can clear the `status`
// and `gh` pair. Otherwise this does not parse the shell: no lexer, no command
// positions, no quoting or heredoc model. Its only other shell knowledge is the
// normalization below, and that keeps every reading it models rather than
// choosing one: a backslash sequence is read both as part of a word and as a
// word boundary (forgeBreaks), and any reading that completes a trigger word
// refuses unless forgeListedReads clears the pair. Prose that names a trigger word is
// refused too (an accepted false refusal: put that text in a file and pass
// -F <file> / --body-file <file> / a pattern file).
//
// The trigger (forgeTrigger) is a whole word `auth`, `token`, `oauth_token` or
// `git-credential`, matched without case, or the words `status` and `gh` both,
// unless every command in the text is a listed read (forgeListedReads).
// Before matching, the text is normalized the cheap way, in the same single
// pass: quotes, a `$` before a quote, backslashes and line continuations are
// dropped, and the escapes `$'…'`, `echo -e` and printf decode (`\xHH`,
// `\uHHHH`, `\UHHHHHHHH`, octal) are read as the byte they stand for. A word
// is delimited by the start or end of the text, blanks, shell operators,
// braces and commas (forgeDelim), and also by a backslash sequence that a
// shell, echo -e or printf may read as a boundary (forgeBreaks), so
// `GH_TOKEN`, `desktoken` and `--token-file` hold no trigger word.
//
// Cost: linear in the text's length (#9136). One pass per trigger word; a text
// holding the word `gh` also takes one pass to split and read its commands; and
// only a text where a `--json` field list would be masked takes the two regexp
// scans of forgeMaskFields, the most costly step per byte. No step rescans the
// text before each command or word.
func forgeTokenRead(raw string) bool { return forgeTrigger(raw) }

// forgeTriggerWords: the words of every gh token read the guard refuses
// (`gh auth token`, `gh auth status` printing the token, `gh auth
// git-credential`, `gh config get oauth_token`), plus `status` and `gh`, which
// trigger only together.
var forgeTriggerWords = []string{"auth", "token", "oauth_token", "git-credential", "status", "gh"}

// forgeTrigger reports whether s holds one of the trigger words as a whole
// word after normalization (forgeHasWord), or `status` and `gh` in a text that
// forgeListedReads does not clear. It over-approximates on purpose. A `status`
// that is only a field name in the `--json` list of a listed gh read does not
// count (forgeMaskFields, #8202); the four other words are matched on s as written.
// The `gh` pass runs first: it is one cheap pass, and a text without the word
// needs neither the mask nor the command split (#9136).
func forgeTrigger(s string) bool {
	for _, w := range forgeTriggerWords[:4] {
		if forgeHasWord(s, w, false) {
			return true
		}
	}
	return forgeHasWord(s, "gh", true) && forgeHasWord(forgeMaskFields(s), "status", false) && !forgeListedReads(s)
}

var (
	// forgeFieldList: a `--json` value as gh reads it, field names joined by commas.
	forgeFieldList = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(,[A-Za-z_][A-Za-z0-9_]*)*$`)
	// forgeRedefines: a word that can define a shell function or alias named gh, or
	// run text that does (alias, function, eval, source, and `.` where a command
	// starts), or `gh` before `(`. A field list is masked only in a text holding
	// none of them, so the gh that runs is the program, not a function that passes
	// the list on as a subcommand.
	forgeRedefines = regexp.MustCompile(`(^|[^A-Za-z0-9_./-])(alias|function|eval|source)([^A-Za-z0-9_./-]|$)|(^|[;&|\n({]|[;&|\n({][ \t]+|^[ \t]+)\.[ \t\n]|(^|[^A-Za-z0-9_-])gh[ \t]*\(`)
	// forgeWordFlows: a way the shell could carry a word of one command to another,
	// put another program or function behind the name gh, or hold text shaped like a
	// command as data (F-1 on #8202). A field list is masked only in a text holding none:
	//   - `$` other than `$name`, `${name}` or `$(`: the last argument (`$_`), a
	//     positional or special parameter, indirection, flags, arithmetic;
	//   - `!` before a word: history expansion;
	//   - a name, nameref or special array: a subscript, `functions`, `aliases`,
	//     `BASH_CMDS`, `BASH_COMMAND`, `ZSH_DEBUG_CMD`, `declare`, `typeset`, `local`,
	//     `integer`, `float`, `let`, `fc`, `history`;
	//   - a function of any name (`()`), `trap`, and what resolves the name gh: a
	//     `PATH`, `path`, `FPATH` or `fpath` word, `hash`, `enable`, `autoload`, `zmodload`;
	//   - arithmetic or a conditional, `((` and `[[`, which can run what a value names;
	//   - a heredoc or here-string, `<<`, whose body is data.
	forgeWordFlows = regexp.MustCompile(`\$($|[^A-Za-z({]|\(\(|\{([^A-Za-z]|[A-Za-z][A-Za-z0-9_]*([^A-Za-z0-9_}]|$)))` +
		`|![^ \t\n=(]` +
		`|[A-Za-z0-9_]\[[^]]|(?i:functions|aliases|BASH_CMDS|BASH_COMMAND|ZSH_DEBUG_CMD)` +
		`|(^|[^A-Za-z0-9_./-])(declare|typeset|local|integer|float|let|fc|history|trap|hash|enable|autoload|zmodload|PATH|path|FPATH|fpath)([^A-Za-z0-9_./-]|$)` +
		`|\([ \t]*\)|\(\(|\[\[|<<`)
)

// forgeMaskFields returns s with the `--json` field list of each listed gh read
// overwritten by `_`, so a field named `status` is not read as the word (#8202).
// A piece qualifies only when its first three words are `gh` and a forgeGhReads
// pair, spelled literally, after at most a `GH_TOKEN=$(cat "$T")` prefix whose
// variable a role mint earlier in s assigned in the way forgeListedReads requires.
// Those pairs are gh's own commands and cannot be an alias, so no word after them
// can turn the call into `gh auth status`: a field list there is data. A value is
// masked only when it holds nothing but letters, digits, `_`, commas and quotes and
// reads as a field list once unquoted, as `--json V` or `--json=V`. Nothing is
// masked after a backslash or inside a quote left open before the flag, since the
// split at forgeSeparator ignores quotes and the piece may then be part of another
// command's quoted word. Nothing is masked in a text that could give `gh` another
// meaning first (forgeRedefines), or that could carry a word of the list to
// another command or hold a command-shaped line as data (forgeWordFlows). Nothing
// is masked after a `#`, which can hide a closing `)`, or inside a `(` left open
// before the piece, where the piece may be an array element. Only the `status`
// check reads the result.
//
// The work stays linear (#9136): the checks on the text before a piece, and on
// the piece before a `--json` word, read a running forgePrefix rather than
// rescanning from the start, and the two regexp gates run once, only when a
// field list would be masked; a text that matches either is returned as written.
func forgeMaskFields(s string) string {
	var b []byte
	minted, assigned := map[string]bool{}, map[string]bool{}
	hash := strings.IndexByte(s, '#')
	pre := forgePrefix{s: s}
	for _, p := range forgePieces(s) {
		if p.mint(hash, minted, assigned) {
			continue
		}
		c, off := p.cmd, p.off
		if m := forgeRoleEnv.FindStringSubmatch(c); m != nil {
			if !minted[m[1]] {
				continue
			}
			c, off = c[len(m[0]):], off+len(m[0])
		}
		if pre.at(off); pre.esc || pre.quote != 0 || pre.depth > 0 {
			continue
		}
		w := forgeWordSpans(c)
		if len(w) < 3 || c[w[0][0]:w[0][1]] != "gh" || !forgeGhReads[c[w[1][0]:w[1][1]]+" "+c[w[2][0]:w[2][1]]] {
			continue
		}
		in := forgePrefix{s: c}
		for i := 3; i < len(w); i++ {
			word, vs, ve := c[w[i][0]:w[i][1]], -1, -1
			switch {
			case word == "--json" && i+1 < len(w):
				vs, ve = w[i+1][0], w[i+1][1]
			case strings.HasPrefix(word, "--json="):
				vs, ve = w[i][0]+len("--json="), w[i][1]
			}
			if vs < 0 {
				continue
			}
			if in.at(w[i][0]); in.quote != 0 || !forgeFieldValue(c[vs:ve]) {
				continue
			}
			if b == nil {
				b = []byte(s)
			}
			for k := off + vs; k < off+ve; k++ {
				b[k] = '_'
			}
		}
	}
	if b == nil || forgeRedefines.MatchString(s) || forgeWordFlows.MatchString(s) {
		return s
	}
	return string(b)
}

// forgePrefix reads s from its start up to a position that only moves forward
// (at), so a check on every prefix costs one pass in all. After at(n) it holds
// what forgeQuoteOpen and the paren count below report for s[:n]: quote, the
// quote left open (0 for none); depth, how many more `(` than `)` were read
// outside quotes; and esc, whether a `\` or `#` was read.
type forgePrefix struct {
	s     string
	n     int
	quote byte
	depth int
	esc   bool
}

// at advances the reading to s[:n]; n is never below an earlier n.
func (p *forgePrefix) at(n int) {
	for ; p.n < n; p.n++ {
		c := p.s[p.n]
		if c == '\\' || c == '#' {
			p.esc = true
		}
		if p.quote == 0 && c == '(' {
			p.depth++
		}
		if p.quote == 0 && c == ')' {
			p.depth--
		}
		p.quote = forgeQuoteStep(p.quote, c)
	}
}

// forgeFieldValue reports whether v, a raw word, is a literal --json field list:
// only letters, digits, `_`, commas and quote bytes, and a forgeFieldList once
// read as the shell reads it.
func forgeFieldValue(v string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && strings.IndexByte(`_,'"`, c) < 0 {
			return false
		}
	}
	return !forgeQuoteOpen(v) && forgeFieldList.MatchString(forgeUnquote(v))
}

// forgeQuoteOpen reports whether t, read with no backslash in it, ends inside a
// quoted span.
func forgeQuoteOpen(t string) bool {
	var open byte
	for i := 0; i < len(t); i++ {
		open = forgeQuoteStep(open, t[i])
	}
	return open != 0
}

// forgeQuoteStep returns the quote left open after byte c, given the quote open
// before it (0 for none): a quote outside a span opens one, and the same quote
// closes it.
func forgeQuoteStep(open, c byte) byte {
	switch {
	case open == 0 && (c == '"' || c == '\''):
		return c
	case c == open:
		return 0
	}
	return open
}

// forgeWordSpans returns the start and end of each blank-separated word in c.
func forgeWordSpans(c string) [][2]int {
	var spans [][2]int
	start := -1
	for i := 0; i <= len(c); i++ {
		blank := i == len(c) || c[i] == ' ' || c[i] == '\t'
		switch {
		case blank && start >= 0:
			spans = append(spans, [2]int{start, i})
			start = -1
		case !blank && start < 0:
			start = i
		}
	}
	return spans
}

// forgePiece is one command of a text split at forgeSeparator: cmd trimmed of
// blanks, off its offset in the text, start the offset of the untrimmed piece,
// and before and after the separators around it.
type forgePiece struct {
	cmd, before, after string
	start, off         int
}

// forgePieces splits s at forgeSeparator, dropping empty pieces.
func forgePieces(s string) []forgePiece {
	var out []forgePiece
	seps := forgeSeparator.FindAllStringIndex(s, -1)
	for i := 0; i <= len(seps); i++ {
		start, end, before, after := 0, len(s), "", ""
		if i > 0 {
			start, before = seps[i-1][1], s[seps[i-1][0]:seps[i-1][1]]
		}
		if i < len(seps) {
			end, after = seps[i][0], s[seps[i][0]:seps[i][1]]
		}
		raw := s[start:end]
		c := strings.TrimLeft(raw, " \t")
		off := start + len(raw) - len(c)
		c = strings.TrimRight(c, " \t")
		if c == "" {
			continue
		}
		out = append(out, forgePiece{cmd: c, before: before, after: after, start: start, off: off})
	}
	return out
}

// mint reports whether the piece is a role mint (forgeRoleMint). If so it records
// the variable in assigned, and in minted when the mint is sure to run in this
// shell before the next command: only `;` or a newline before it, `;`, a newline
// or `&&` after it, and no `#` earlier in the text that could comment it out.
// hash is the offset of the text's first `#`, or -1 for none, found once per
// text so a mint costs no rescan of the text before it (#9136).
func (p forgePiece) mint(hash int, minted, assigned map[string]bool) bool {
	m := forgeRoleMint.FindStringSubmatch(p.cmd)
	if m == nil {
		return false
	}
	assigned[m[1]] = true
	if forgeMintBefore.MatchString(p.before) && forgeMintAfter.MatchString(p.after) && (hash < 0 || hash >= p.start) {
		minted[m[1]] = true
	}
	return true
}

// forgeGhReads: the gh reads that clear `status`. Each is a pair, because a gh
// alias can sit under a command (`gh alias set 'issue mine' …`) but cannot
// replace one of these, even written straight into gh's config (checked against
// gh 2.102.0). `gh <one word>` and `gh api <path>` could be an alias, so neither
// clears. Their arguments stay on forgeGhFlags, and only literal field paths clear.
var forgeGhReads = map[string]bool{
	"pr view": true, "pr list": true, "pr checks": true,
	"run view": true, "run list": true,
	"issue view": true, "issue list": true,
}

// forgeGhFlags: the flags of the forgeGhReads pairs that clear, spelled exactly
// (gh 2.102.0's own flag lists). Off this list: --web and -w, which start a
// configured program, --template and -t, and any short flag with an attached value
// or in a cluster, since a cluster can end in a flag that takes a value. -R and -q
// are in forgeGhChecked. A flag that takes a value on one pair and none on another
// (-a) cannot hide a flag behind it: every word starting `-` is checked here.
var forgeGhFlags = func() map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(`--all --app --assignee --attempt --author --base --branch
		--comments --commit --created --draft --event --exit-status --fail-fast --head --interval
		--job --json --label --limit --log --log-failed --mention --milestone --required --search
		--state --status --type --user --verbose --watch --workflow
		-A -B -H -L -S -a -b -c -d -e -i -j -l -m -s -u -v`) {
		m[f] = true
	}
	return m
}()

// forgeGhChecked: the flags whose value must match a pattern, in any spelling
// (`--jq x`, `--jq=x`, `-q x`, `-q=x`, `-qx`). A jq value clears only as a literal
// field path (`.status`, `.a.b`); a repo clears only as OWNER/REPO, no host. Every
// byte these patterns and forgeGhWord accept reads the same before and after shell
// expansion, so the value checked here is the value gh receives.
var forgeGhChecked = map[string]*regexp.Regexp{
	"--jq": forgeFieldPath, "-q": forgeFieldPath,
	"--repo": forgeOwnerRepo, "-R": forgeOwnerRepo,
}

var (
	forgeFieldPath = regexp.MustCompile(`^(\.[A-Za-z_][A-Za-z0-9_]*)+$`)
	forgeOwnerRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	// forgeGhWord: any other word on a listed read, so no URL naming another host.
	forgeGhWord = regexp.MustCompile(`^[A-Za-z0-9._,/@-]+$`)
)

// forgeFilters: the output filters that clear, with the flags each may take and
// how many operands: grep's pattern, none for the rest, so none opens a file.
// values holds the flags that take a count (forgeFlagValue).
var forgeFilters = map[string]struct {
	flags    *regexp.Regexp
	operands int
	values   string
}{
	"grep": {regexp.MustCompile(`^-[AaBCEFHchilnoqsvwx0-9]+$`), 1, "ABC"},
	"head": {regexp.MustCompile(`^-[nc0-9]+$`), 0, "nc"},
	"tail": {regexp.MustCompile(`^-[nc0-9]+$`), 0, "nc"},
	"wc":   {regexp.MustCompile(`^-[lwcm]+$`), 0, ""},
}

var (
	// forgeRoleEnv: the role credential for one command, from the file variable the
	// role mint assigned earlier in the same text (forgeListedReads checks that).
	forgeRoleEnv = regexp.MustCompile(`^GH_TOKEN=\$\(cat "\$(TF?)"\)[ \t]+`)
	// forgeRoleMint: the sanctioned mint, assigned to GH_TOKEN or to the file variable
	// forgeRoleEnv reads, and to no name that a shell or gh gives a meaning.
	forgeRoleMint = regexp.MustCompile(`^(GH_TOKEN|TF?)=\$\(desktoken( [-A-Za-z0-9_ ./]+)?( 2>/dev/null)?\)$`)
	// forgeSeparator: what ends a command, with the blanks around the next one.
	forgeSeparator = regexp.MustCompile(`[;&|\n][;&|\n \t]*`)
	// forgeMintBefore and forgeMintAfter: the separators on each side of a mint that
	// always runs it in this shell, so the next command sees what it assigned.
	forgeMintBefore = regexp.MustCompile(`^[;\n \t]*$`)
	forgeMintAfter  = regexp.MustCompile(`^([;\n \t]*|&&[\n \t]*)$`)
)

// forgeListedReads reports whether every command in s is one listed read:
// `git status` or `git -C <literal dir> status`, `unset` of variable names other
// than GH_CONFIG_DIR and a name an earlier role mint assigned, a forgeGhReads pair, a forgeFilters filter, or the role mint, spelled literally. It decides only for the `status` and `gh` pair, and anything
// else refuses, as that pair did before #5046: a computed word, an alias, another
// program, a wrapper, a redirection. Quotes play no part in the split, so they cannot
// hide a command: a shell ends a command only at a byte split on here, so every command
// it runs starts a piece checked here. A quoted separator costs a false refusal,
// and so does a quoted blank (forgeQuotedBlank), which words here would misread.
// Inside a piece, each word is read as the shell reads it (forgeUnquote).
// A GH_TOKEN prefix clears only after a mint of its variable that is sure to run:
// one no earlier `#` could comment out and no separator could skip or fork.
// assigned holds every name an earlier mint assigns, sure to run or not, so no
// `unset` can empty it before a GH_TOKEN prefix reads it.
func forgeListedReads(s string) bool {
	minted, assigned := map[string]bool{}, map[string]bool{}
	hash := strings.IndexByte(s, '#')
	for _, p := range forgePieces(s) {
		if p.mint(hash, minted, assigned) {
			continue
		}
		c := p.cmd
		if m := forgeRoleEnv.FindStringSubmatch(c); m != nil {
			if !minted[m[1]] {
				return false
			}
			c = c[len(m[0]):]
		}
		if strings.ContainsAny(c, "$`\\<>()") || forgeQuotedBlank(c) {
			return false
		}
		f := strings.FieldsFunc(c, func(r rune) bool { return r == ' ' || r == '\t' })
		switch {
		case len(f) >= 2 && f[0] == "git" && f[1] == "status":
		case len(f) >= 4 && f[0] == "git" && f[1] == "-C" && forgeGitDir(f[2]) && f[3] == "status":
		case len(f) >= 2 && f[0] == "unset" && forgeVarNames(f[1:], assigned):
		case len(f) >= 3 && f[0] == "gh" && forgeGhReads[f[1]+" "+f[2]] && forgeGhArgs(f[3:]):
		case len(f) >= 1 && forgeFilterArgs(f[0], f[1:]):
		default:
			return false
		}
	}
	return true
}

// forgeVarName: a shell variable name, the only operand `unset` may take here.
var forgeVarName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// forgeGitDir reports whether w, the one operand of `git -C`, is a literal path:
// a forgeGhWord as the shell reads it, not starting `-`: only letters, digits and
// `._,/@-`, so no `$`, `~`, glob, brace or `=` reaches here, so git receives the word checked.
func forgeGitDir(w string) bool {
	d := forgeUnquote(w)
	return forgeGhWord.MatchString(d) && d[0] != '-'
}

// forgeVarNames reports whether every word is a variable name, written without
// quotes: `unset` of names only removes them, and no flag (`-f`, `-v`), array
// element or computed name clears. Two kinds of name refuse (#6578 ruling):
// GH_CONFIG_DIR, whose removal points gh at the stored login, and a name in
// minted, an earlier role mint's variable, whose removal leaves the GH_TOKEN
// prefix empty so gh falls back to that login.
func forgeVarNames(words []string, minted map[string]bool) bool {
	for _, w := range words {
		if !forgeVarName.MatchString(w) || w == "GH_CONFIG_DIR" || minted[w] {
			return false
		}
	}
	return true
}

// forgeQuotedBlank reports whether a quote in c is left open or holds a blank, or
// whether a single-quoted span closes against another `'`, which zsh's RC_QUOTES reads
// as a literal quote in the span.
// c holds no backslash here, so a quote byte opens or closes a span unless it sits
// inside a span of the other kind, where it is a literal byte. Words are
// split on blanks without modeling quotes, so `grep "x -A" 123` would otherwise
// read as a flag and a count where the shell sees a pattern and a file.
func forgeQuotedBlank(c string) bool {
	var open rune
	for i, r := range c {
		switch {
		case open == 0 && (r == '"' || r == '\''):
			open = r
		case r == open:
			if r == '\'' && strings.HasPrefix(c[i+1:], "'") {
				return true
			}
			open = 0
		case open != 0 && (r == ' ' || r == '\t'):
			return true
		}
	}
	return open != 0
}

// forgeGhArgs reports whether every argument of a listed gh read is a listed flag
// or a plain word. A flag in forgeGhChecked must carry a matching value. It does
// not track which other flags take a value, and needs not to: a word starting `-`
// is checked wherever it sits, so a value position cannot hide a flag.
func forgeGhArgs(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := forgeUnquote(args[i])
		name, val, hasVal := strings.Cut(a, "=")
		if len(a) > 2 && a[0] == '-' && a[1] != '-' && forgeGhChecked[a[:2]] != nil {
			name, val, hasVal = a[:2], strings.TrimPrefix(a[2:], "="), true
		}
		if !strings.HasPrefix(a, "-") {
			if !forgeGhWord.MatchString(a) {
				return false
			}
			continue
		}
		if re := forgeGhChecked[name]; re != nil {
			if !hasVal {
				if i++; i == len(args) {
					return false
				}
				val = forgeUnquote(args[i])
			}
			if !re.MatchString(val) {
				return false
			}
			continue
		}
		if !forgeGhFlags[name] || hasVal && !forgeGhWord.MatchString(val) {
			return false
		}
	}
	return true
}

// forgeFilterArgs reports whether name is a listed filter and args stay inside
// its flags and operand count. A word forgeUnquotedExpands flags refuses. The word
// is read next as the shell reads it (forgeUnquote), so `"-r"` reads as a flag, and
// a glob byte refuses, quoted or not, since it may expand to more operands. A number
// is a count only straight after a flag that takes one (`head -n 5`, `grep -A 3`);
// anywhere else it is an operand, since `head 123` opens a file named 123.
func forgeFilterArgs(name string, args []string) bool {
	flt, ok := forgeFilters[name]
	if !ok {
		return false
	}
	operands, value := 0, false
	for _, a := range args {
		if forgeUnquotedExpands(a) {
			return false
		}
		a = forgeUnquote(a)
		switch {
		case strings.ContainsAny(a, "*?[]{}~"):
			return false
		case value:
			if a == "" || strings.Trim(a, forgeDigits) != "" {
				return false
			}
			value = false
		case strings.HasPrefix(a, "-"):
			next, ok := forgeFlagValue(a[1:], flt.values)
			if !flt.flags.MatchString(a) || !ok {
				return false
			}
			value = next
		default:
			operands++
		}
	}
	return !value && operands <= flt.operands
}

// forgeUnquotedExpands reports whether a word holds `^` or `#` outside quotes, the
// glob bytes of a shell's extended globbing, which would widen a word to file names.
// The word holds no backslash and no quoted blank here (forgeListedReads), so a
// quote byte opens or closes a span unless it sits inside one of the other kind, and
// each span ends inside this word.
func forgeUnquotedExpands(a string) bool {
	var open rune
	for _, r := range a {
		switch {
		case open == 0 && (r == '"' || r == '\''):
			open = r
		case r == open:
			open = 0
		case open == 0 && strings.ContainsRune("^#", r):
			return true
		}
	}
	return false
}

// forgeUnquote reads a word as the shell does: a quote outside a span opens one, the
// same quote closes it, and a quote of the other kind inside a span stays in the
// word. Every matcher check on a word reads this value, since it is what the program
// receives. The word holds no backslash here (forgeListedReads).
func forgeUnquote(a string) string {
	var open byte
	b := make([]byte, 0, len(a))
	for i := 0; i < len(a); i++ {
		switch c := a[i]; {
		case open == 0 && (c == '"' || c == '\''):
			open = c
		case c == open:
			open = 0
		default:
			b = append(b, c)
		}
	}
	return string(b)
}

const forgeDigits = "0123456789"

// forgeFlagValue reads a flag cluster for a flag in values. next says the count
// is the following argument; ok is false for a spelling read two ways by
// different tools: a number before the flag (`-5c 123` reads file 123 under some
// head and tail builds) or anything but a number after it (`-n5c`).
func forgeFlagValue(cluster, values string) (next, ok bool) {
	i := strings.IndexAny(cluster, values)
	if i < 0 {
		return false, true
	}
	if strings.ContainsAny(cluster[:i], forgeDigits) || strings.Trim(cluster[i+1:], forgeDigits) != "" {
		return false, false
	}
	return i+1 == len(cluster), true
}

// forgeDelim reports whether b may end a shell word (blanks and operators),
// or split one by brace expansion.
func forgeDelim(b byte) bool { return strings.IndexByte(" \t\r\n;&|()<>`{},", b) >= 0 }

// forgeFiller is how many bytes at p normalization drops from a word: a
// quote, a `$` before one, a backslash, or a backslash and newline (a line
// continuation); 0 for any other byte.
func forgeFiller(s string, p int) int {
	switch {
	case s[p] == '\'' || s[p] == '"':
		return 1
	case s[p] == '$' && p+1 < len(s) && (s[p+1] == '\'' || s[p+1] == '"'):
		return 1
	case s[p] == '\\' && p+1 < len(s) && s[p+1] == '\n':
		return 2
	case s[p] == '\\':
		return 1
	}
	return 0
}

// forgeBreaks calls f(m) for each length m of a backslash sequence at p that
// a shell, echo -e or printf may read as a word boundary. forgeFiller drops
// the same bytes as part of a word, so both readings are kept:
//   - a line continuation: a shell joins it mid-input but drops it at the end
//     of its input (the last body line of a quoted heredoc fed to a shell),
//     which ends the word there;
//   - an escape that decodes to a blank or a newline: `\n`, `\t`, `\r`, the
//     control escapes `\cI`, `\cJ`, `\cM`, or a numeric escape (forgeEscapes)
//     whose byte is a forgeDelim byte.
func forgeBreaks(s string, p int, f func(m int)) {
	if s[p] != '\\' || p+1 >= len(s) {
		return
	}
	switch s[p+1] {
	case '\n', 'n', 't', 'r':
		f(2)
	case 'c':
		if p+2 < len(s) && strings.IndexByte("ijmIJM", s[p+2]) >= 0 {
			f(3)
		}
	}
	forgeEscapes(s, p, func(m, v int) {
		if v < 0x80 && forgeDelim(byte(v)) {
			f(m)
		}
	})
}

// forgeEscapes lists, for a backslash at p, each escape the shells or
// echo -e / printf may decode there (`\xHH`, `\uHHHH`, `\UHHHHHHHH`, `\NNN`,
// `\0NNN`, with fewer digits too) as its length and the byte it stands for.
func forgeEscapes(s string, p int, f func(n int, v int)) {
	try := func(skip, max, base int) {
		v := 0
		for n := 1; n <= max && p+skip+n <= len(s); n++ {
			d := strings.IndexByte("0123456789abcdef", s[p+skip+n-1]|0x20)
			if d < 0 || d >= base {
				return
			}
			v = v*base + d
			f(skip+n, v)
		}
	}
	if p+1 >= len(s) {
		return
	}
	switch s[p+1] {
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

// forgeHasWord reports whether s may hold w as a whole word once quotes,
// backslashes and line continuations are dropped and escapes decoded
// (case-insensitively). A word starts at the start of s, after a forgeDelim
// byte or after a forgeBreaks sequence, and ends at either; cmd also allows
// a command path (`/x/gh`, zsh `=gh`) and a `.exe` suffix. One pass over s: the set of prefixes of w matched so
// far is kept per position.
func forgeHasWord(s, w string, cmd bool) bool {
	n, full := len(s), uint32(1)<<len(w)
	act := make([]uint32, n+1)
	for p := 0; p <= n; p++ {
		if p == 0 || forgeDelim(s[p-1]) || cmd && (s[p-1] == '/' || s[p-1] == '=') {
			act[p] |= 1
		}
		brk := false
		if p < n {
			forgeBreaks(s, p, func(m int) { brk, act[p+m] = true, act[p+m]|1 })
		}
		a := act[p]
		if a == 0 {
			continue
		}
		if a&full != 0 && (p == n || brk || forgeDelim(s[p]) || cmd && strings.HasPrefix(strings.ToLower(s[p:min(p+4, n)]), ".exe")) {
			return true
		}
		if p == n {
			continue
		}
		if f := forgeFiller(s, p); f > 0 {
			act[p+f] |= a
		}
		c := s[p]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		for k := 0; k < len(w); k++ {
			if a&(1<<k) == 0 {
				continue
			}
			if c == w[k] {
				act[p+1] |= 1 << (k + 1)
			}
			if s[p] == '\\' {
				forgeEscapes(s, p, func(m, v int) {
					if 'A' <= v && v <= 'Z' {
						v += 'a' - 'A'
					}
					if v == int(w[k]) {
						act[p+m] |= 1 << (k + 1)
					}
				})
			}
		}
	}
	return false
}
